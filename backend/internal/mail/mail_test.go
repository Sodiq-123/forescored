package mail

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve accepts one connection and hands it to f.
func serve(t *testing.T, f func(net.Conn)) *Sender {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		f(c)
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	return New(host, port, "", "", "Forescored <noreply@example.com>")
}

// smtpServer speaks just enough SMTP and reports every line it was sent.
func smtpServer(lines chan<- string) func(net.Conn) {
	return func(c net.Conn) {
		defer close(lines)
		say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		say("220 test")
		data := false
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			l := sc.Text()
			lines <- l
			switch {
			case data:
				if l == "." {
					data = false
					say("250 queued")
				}
			case strings.HasPrefix(l, "DATA"):
				data = true
				say("354 go")
			case strings.HasPrefix(l, "AUTH"):
				say("235 signed in")
			case strings.HasPrefix(l, "QUIT"):
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}
}

func TestSend(t *testing.T) {
	lines := make(chan string, 100)
	s := serve(t, smtpServer(lines))
	if err := s.Send("me@example.com", "Reset", "one\n.two"); err != nil {
		t.Fatal(err)
	}
	var got []string
	for l := range lines {
		got = append(got, l)
	}
	all := "\n" + strings.Join(got, "\n") + "\n"
	for _, want := range []string{
		"\nMAIL FROM:<noreply@example.com>", "\nRCPT TO:<me@example.com>\n",
		"\nFrom: \"Forescored\" <noreply@example.com>\n", "\nSubject: Reset\n", "\n\none\n..two\n.\n",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:%s", want, all)
		}
	}
}

func TestSendRefusesHeaderInjection(t *testing.T) {
	s := New("127.0.0.1", "1", "", "", "a@example.com")
	for _, v := range [][2]string{{"me@example.com\r\nBcc: x@example.com", "s"}, {"me@example.com", "s\nBcc: x@example.com"}} {
		if err := s.Send(v[0], v[1], "b"); err == nil || !strings.Contains(err.Error(), "invalid header") {
			t.Errorf("%q: %v", v, err)
		}
	}
}

// remote makes the test server look like it is on another machine.
func remote(s *Sender) *Sender {
	addr := net.JoinHostPort(s.Host, s.Port)
	s.Host = "example.com"
	s.dial = func(network, _ string) (net.Conn, error) { return net.Dial(network, addr) }
	return s
}

func TestRemoteServerWithoutEncryptionGetsNothing(t *testing.T) {
	for _, user := range []string{"", "u"} {
		lines := make(chan string, 100)
		s := remote(serve(t, smtpServer(lines)))
		s.User, s.Pass = user, "secret"
		if err := s.Send("me@example.com", "s", "b"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
			t.Errorf("user %q: got %v", user, err)
		}
		for l := range lines {
			if !strings.HasPrefix(l, "EHLO") {
				t.Errorf("user %q: sent %q in clear", user, l)
			}
		}
	}
}

func TestLocalServerMayGoWithoutEncryption(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "::1": true,
		"example.com": false, "localhost.example.com": false, "10.0.0.5": false, "0.0.0.0": false,
	} {
		if got := (&Sender{Host: host}).local(); got != want {
			t.Errorf("%s: %v", host, got)
		}
	}
	lines := make(chan string, 100)
	s := serve(t, smtpServer(lines))
	s.User, s.Pass = "u", "secret"
	if err := s.Send("me@example.com", "s", "b"); err != nil {
		t.Error(err)
	}
}

// tlsServer offers encryption (from the start, or through STARTTLS) and then
// behaves like smtpServer. Its certificate is for example.com.
func tlsServer(cert tls.Certificate, fromStart bool, lines chan<- string) func(net.Conn) {
	return func(c net.Conn) {
		if !fromStart {
			in := bufio.NewReader(c)
			_, _ = c.Write([]byte("220 test\r\n"))
			_, _ = in.ReadString('\n') // EHLO
			_, _ = c.Write([]byte("250-test\r\n250 STARTTLS\r\n"))
			_, _ = in.ReadString('\n') // STARTTLS
			_, _ = c.Write([]byte("220 go\r\n"))
		}
		tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
		if tc.Handshake() != nil {
			close(lines)
			return
		}
		if fromStart {
			smtpServer(lines)(tc)
			return
		}
		smtpServer(lines)(&noGreeting{Conn: tc})
	}
}

// noGreeting drops the first write: after STARTTLS a server doesn't greet again.
type noGreeting struct {
	net.Conn
	greeted bool
}

func (c *noGreeting) Write(b []byte) (int, error) {
	if !c.greeted {
		c.greeted = true
		return len(b), nil
	}
	return c.Conn.Write(b)
}

func TestSendOverTLSChecksTheCertificate(t *testing.T) {
	web := httptest.NewTLSServer(nil) // only for its certificate
	defer web.Close()
	trusted := x509.NewCertPool()
	trusted.AddCert(web.Certificate())
	for _, c := range []struct {
		name  string
		port  string
		host  string
		roots *x509.CertPool
		ok    bool
	}{
		{"STARTTLS", "587", "example.com", trusted, true},
		{"TLS from the start", "465", "example.com", trusted, true},
		{"STARTTLS, unknown issuer", "587", "example.com", nil, false},
		{"TLS, unknown issuer", "465", "example.com", nil, false},
		{"STARTTLS, another host's certificate", "587", "mail.test", trusted, false},
		{"TLS, another host's certificate", "465", "mail.test", trusted, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines := make(chan string, 100)
			s := remote(serve(t, tlsServer(web.TLS.Certificates[0], c.port == "465", lines)))
			s.Host, s.Port, s.roots = c.host, c.port, c.roots
			err := s.Send("me@example.com", "s", "b")
			if (err == nil) != c.ok {
				t.Errorf("got %v", err)
			}
			if err != nil && !strings.Contains(err.Error(), "certificate") {
				t.Errorf("unclear message: %v", err)
			}
			sent := 0
			for range lines {
				sent++
			}
			if (sent > 0) != c.ok {
				t.Errorf("%d lines sent", sent)
			}
		})
	}
}

func TestCheckSendsNoMail(t *testing.T) {
	lines := make(chan string, 100)
	s := serve(t, smtpServer(lines))
	s.User, s.Pass = "u", "secret"
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	for l := range lines {
		if !strings.HasPrefix(l, "EHLO") && l != "QUIT" {
			t.Errorf("sent %q", l)
		}
	}
}

func TestSendGivesUpOnASilentServer(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	s := serve(t, func(net.Conn) { <-release })
	s.timeout = 50 * time.Millisecond
	done := make(chan error, 1)
	go func() { done <- s.Send("me@example.com", "s", "b") }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("expected a timeout")
		}
	case <-time.After(5 * time.Second):
		t.Error("Send is still waiting on a server that never answers")
	}
}
