package auth

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordHashing(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash format: %s", h)
	}
	if !VerifyPassword("correct horse battery", h) || VerifyPassword("correct horse batterY", h) {
		t.Error("verify")
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Error("same hash twice: salt not random")
	}
	for _, bad := range []string{"", "$argon2id$v=19$m=1,t=1,p=1$$", "$bcrypt$x", "$argon2id$v=19$m=999999999,t=2,p=1$c2FsdA$a2V5"} {
		if VerifyPassword("x", bad) {
			t.Errorf("accepted malformed hash %q", bad)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	cases := map[string]bool{
		"short":                  false,
		"Password123":            false, // common, any case
		"me@example.com":         false, // the email itself
		"a long passphrase here": true,
		strings.Repeat("x", 129): false,
	}
	for pw, ok := range cases {
		if err := CheckPassword(pw, "me@example.com"); (err == nil) != ok {
			t.Errorf("%q: %v", pw, err)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, 50*time.Millisecond)
	for i, want := range []bool{true, true, false} {
		if ok, _ := l.Allow("k"); ok != want {
			t.Errorf("attempt %d: %v", i+1, ok)
		}
	}
	if ok, _ := l.Allow("other"); !ok {
		t.Error("keys must be independent")
	}
	time.Sleep(60 * time.Millisecond)
	if b, _ := l.Blocked("k"); b {
		t.Error("window did not slide")
	}
	l.Add("k")
	l.Add("k")
	l.Reset("k")
	if b, _ := l.Blocked("k"); b {
		t.Error("reset")
	}
}

func TestTokens(t *testing.T) {
	a, ha, _ := NewToken()
	b, _, _ := NewToken()
	if a == b || len(a) < 40 || string(HashToken(a)) != string(ha) {
		t.Errorf("tokens: %q %q", a, b)
	}
}

func TestLimiterAllowsExactlyMaxAtOnce(t *testing.T) {
	for range 200 {
		l := NewLimiter(3, time.Hour)
		var ok atomic.Int32
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(func() {
				if yes, _ := l.Allow("k"); yes {
					ok.Add(1)
				}
			})
		}
		wg.Wait()
		if n := ok.Load(); n != 3 {
			t.Fatalf("%d events allowed, want 3", n)
		}
	}
}

func TestLimiterForgetsOldKeys(t *testing.T) {
	l := NewLimiter(2, 20*time.Millisecond)
	for i := range 1000 {
		l.Add(fmt.Sprint(i))
	}
	time.Sleep(30 * time.Millisecond)
	l.Add("new")
	if n := len(l.hits); n != 1 {
		t.Errorf("%d keys kept after their window passed", n)
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name    string
		proxies int
		xff     []string
		want    string
	}{
		{"no proxy ignores the header", 0, []string{"9.9.9.9"}, "10.0.0.1"},
		{"one proxy", 1, []string{"203.0.113.7"}, "203.0.113.7"},
		{"one proxy, forged entry first", 1, []string{"1.2.3.4, 203.0.113.7"}, "203.0.113.7"},
		{"one proxy, forged separate header", 1, []string{"1.2.3.4", "203.0.113.7"}, "203.0.113.7"},
		{"two proxies", 2, []string{"203.0.113.7, 10.0.0.2"}, "203.0.113.7"},
		{"two proxies, separate headers", 2, []string{"203.0.113.7", "10.0.0.2"}, "203.0.113.7"},
		{"two proxies, forged entries first", 2, []string{"1.2.3.4, 5.6.7.8, 203.0.113.7, 10.0.0.2"}, "203.0.113.7"},
		{"two proxies, too few entries", 2, []string{"1.2.3.4"}, "10.0.0.1"},
		{"two proxies, the caller's entry is junk", 2, []string{"1.2.3.4, unknown, 10.0.0.2"}, "10.0.0.1"},
		{"with a port", 1, []string{"203.0.113.7:5555"}, "203.0.113.7"},
		{"IPv6", 1, []string{"2001:DB8:0::1"}, "2001:db8::1"},
		{"IPv6 in brackets", 1, []string{"[2001:db8::1]"}, "2001:db8::1"},
		{"IPv6 with a port", 1, []string{"[2001:db8::1]:443"}, "2001:db8::1"},
		{"IPv4 written as IPv6", 1, []string{"::ffff:203.0.113.7"}, "203.0.113.7"},
		{"not an address", 1, []string{"junk"}, "10.0.0.1"},
		{"empty last entry", 1, []string{"1.2.3.4,"}, "10.0.0.1"},
		{"no header", 1, nil, "10.0.0.1"},
	}
	for _, c := range cases {
		r := &http.Request{RemoteAddr: "10.0.0.1:4000", Header: http.Header{"X-Forwarded-For": c.xff}}
		if got := ClientIP(r, c.proxies); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLimiterUndo(t *testing.T) {
	l := NewLimiter(1, time.Minute)
	for range 3 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("an undone event still counts")
		}
		l.Undo("a")
	}
	l.Undo("a") // nothing left to take back
	l.Allow("a")
	if ok, _ := l.Allow("a"); ok {
		t.Error("limit gone after undo")
	}
}
