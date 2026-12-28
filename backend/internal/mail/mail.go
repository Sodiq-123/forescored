// Package mail sends plain-text emails (password resets and invites) over SMTP.
package mail

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Sender struct {
	Host, Port, User, Pass, From string // From may carry a name: Forescored <noreply@example.com>

	timeout time.Duration // for a whole message, so a stuck server can't hold Send for ever

	// For tests: how to connect, and which certificates to accept (nil: the system's).
	dial  func(network, addr string) (net.Conn, error)
	roots *x509.CertPool
}

// New returns nil when SMTP isn't configured; Enabled is nil-safe.
func New(host, port, user, pass, from string) *Sender {
	if host == "" || from == "" {
		return nil
	}
	return &Sender{Host: host, Port: port, User: user, Pass: pass, From: from, timeout: time.Minute,
		dial: (&net.Dialer{Timeout: 15 * time.Second}).Dial}
}

func (s *Sender) Enabled() bool { return s != nil }

// Check connects and sets up encryption the way Send does, then hangs up. It
// sends no password and no mail.
func (s *Sender) Check() error {
	c, err := s.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Quit()
}

// local reports whether the mail server is on this machine, where an
// unencrypted connection never touches the network.
func (s *Sender) local() bool {
	ip := net.ParseIP(s.Host)
	return strings.EqualFold(s.Host, "localhost") || ip != nil && ip.IsLoopback()
}

// connect opens a connection that is safe to send mail and passwords over.
// Port 465 uses TLS from the start and other ports upgrade with STARTTLS; the
// certificate must be valid for the host. Only a server on this machine may
// go without.
func (s *Sender) connect() (*smtp.Client, error) {
	conn, err := s.dial("tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return nil, fmt.Errorf("connect to the SMTP server: %w", err)
	}
	c, err := s.secure(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SMTP server %s: %w", s.Host, err)
	}
	return c, nil
}

func (s *Sender) secure(conn net.Conn) (*smtp.Client, error) {
	if err := conn.SetDeadline(time.Now().Add(s.timeout)); err != nil {
		return nil, err
	}
	conf := &tls.Config{ServerName: s.Host, RootCAs: s.roots}
	if s.Port == "465" {
		tc := tls.Client(conn, conf)
		if err := tc.Handshake(); err != nil {
			return nil, fmt.Errorf("no secure connection: %w", err)
		}
		return smtp.NewClient(tc, s.Host)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return nil, err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(conf); err != nil {
			return nil, fmt.Errorf("no secure connection: %w", err)
		}
	} else if !s.local() {
		return nil, errors.New("it doesn't offer encryption (STARTTLS), so nothing was sent; use a port that does (usually 587, or 465)")
	}
	return c, nil
}

// Send delivers one message.
func (s *Sender) Send(to, subject, body string) error {
	if s == nil {
		return fmt.Errorf("email is not configured (set SMTP_HOST and SMTP_FROM)")
	}
	for _, v := range []string{to, subject} {
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("invalid header value")
		}
	}
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM %q is not an email address: %w", s.From, err)
	}
	c, err := s.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Pass, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	msg := "From: " + from.String() + "\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nDate: " + time.Now().Format(time.RFC1123Z) +
		"\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
