package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/store"
)

// output is a buffer the program and the test can use at the same time.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// start runs the real program on its own database schema and port, and
// returns its address and output. It stops when the test ends.
func start(t *testing.T) (base string, out *output) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	dbURL := store.TestDatabaseURL(t)
	getenv := func(k string) string {
		switch k {
		case "ADDR":
			return addr
		case "DATABASE_URL":
			return dbURL
		case "APP_URL":
			return "http://" + addr
		case "EARNINGS_FROM":
			return "off"
		case "BACKGROUND_JOBS":
			return "false" // no downloads or training
		default:
			return ""
		}
	}
	out = &output{}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx, []string{"server"}, getenv, out, out) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-stopped:
			if err != nil {
				t.Errorf("run returned: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("run did not stop after its context was cancelled")
		}
	})
	base = "http://" + addr
	if err := waitForReady(ctx, 10*time.Second, base+"/healthz"); err != nil {
		t.Fatalf("%v; output:\n%s", err, out)
	}
	return base, out
}

// waitForReady polls endpoint until it answers 200 OK, ctx is cancelled or
// the timeout passes.
func waitForReady(ctx context.Context, timeout time.Duration, endpoint string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("server not ready: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// call sends JSON with the anti-forgery header and returns the reply.
func call(t *testing.T, c *http.Client, method, url string, body any) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Requested-With", "market-oracle")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

func TestFirstRun(t *testing.T) {
	t.Parallel()
	base, out := start(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}

	if code, _ := call(t, c, "GET", base+"/api/watchlist", nil); code != 401 {
		t.Errorf("signed out: %d", code)
	}
	m := regexp.MustCompile(`signup\?invite=([^"\s]+)`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no setup code in the log:\n%s", out)
	}
	signup := struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Invite   string `json:"invite"`
	}{"owner@example.com", "a long passphrase", m[1]}
	if code, body := call(t, c, "POST", base+"/api/auth/signup", signup); code != 200 || !strings.Contains(body, `"role":"admin"`) {
		t.Fatalf("first sign-up: %d %s", code, body)
	}
	if code, body := call(t, c, "GET", base+"/api/watchlist", nil); code != 200 {
		t.Errorf("signed in: %d %s", code, body)
	}
	if code, body := call(t, c, "GET", base+"/api/status", nil); code != 200 || !strings.Contains(body, `"ok":true`) {
		t.Errorf("status: %d %s", code, body)
	}
	// Switched off, this once crashed the whole server.
	if code, _ := call(t, c, "POST", base+"/api/earnings/backfill", nil); code != 409 {
		t.Errorf("backfill with earnings off: %d", code)
	}
	if code, body := call(t, c, "GET", base+"/api/nope", nil); code != 404 || !strings.Contains(body, `"error"`) {
		t.Errorf("unknown route: %d %s", code, body)
	}
}

func TestRunReportsBadSettingsAndFlags(t *testing.T) {
	t.Parallel()
	bad := func(k string) string { return map[string]string{"SIGNUP": "opne"}[k] }
	if err := run(t.Context(), []string{"server"}, bad, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "SIGNUP") {
		t.Errorf("bad setting: %v", err)
	}
	if err := run(t.Context(), []string{"server", "-nope"}, bad, io.Discard, io.Discard); err == nil {
		t.Error("unknown flag accepted")
	}
}

// A request in progress when the server is told to stop still gets its reply.
func TestShutdownFinishesRequests(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stop()
		time.Sleep(200 * time.Millisecond)
		fmt.Fprint(w, "finished")
	})
	stopped := make(chan error, 1)
	go func() { stopped <- serveHTTP(ctx, slog.New(slog.DiscardHandler), ln, h) }()
	res, err := http.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); string(b) != "finished" {
		t.Errorf("got %q", b)
	}
	if err := <-stopped; err != nil {
		t.Error(err)
	}
}

func TestRedact(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"postgres://me:hunter2@localhost/db", "postgres://me:hunter2@local host:x/db"} {
		if got := redact(raw); strings.Contains(got, "hunter2") {
			t.Errorf("password shown: %s", got)
		}
	}
}
