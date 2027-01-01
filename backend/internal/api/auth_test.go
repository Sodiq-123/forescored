package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t, base, &http.Client{Jar: jar}}
}

// do sends a request (with the anti-forgery header unless noCSRF) and
// decodes the JSON reply into out.
func (c *client) do(method, path string, body any, out any, noCSRF ...bool) int {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if len(noCSRF) == 0 {
		req.Header.Set(csrfHeader, csrfValue)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

// newTestServer serves the API with everything that needs the network or
// market data left out.
func newTestServer(t *testing.T, st *store.Store) http.Handler {
	t.Helper()
	return newTestServerWithMail(t, st, nil)
}

func newTestServerWithMail(t *testing.T, st *store.Store, mailer *mail.Sender) http.Handler {
	t.Helper()
	cfg := Config{
		Signup: "invite", SetupCode: "first-account-code", AppURL: "http://oracle.test",
		DefaultWatch: []string{"SPY"}, MemberResearch: 2, MemberAIRuns: 10,
	}
	var jobs sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); jobs.Wait() })
	background := func(task func(context.Context)) { jobs.Go(func() { task(ctx) }) }
	return NewServer(slog.New(slog.DiscardHandler), cfg, background, st, mailer, nil, nil, &tracker.Tracker{Store: st}, nil, nil, nil, nil,
		&journal.Service{Store: st}, &learn.Service{Store: st}, nil, nil, nil, nil)
}

func TestAccountsEndToEnd(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()

	anon := newClient(t, ts.URL)
	if code := anon.do("GET", "/api/watchlist", nil, nil); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	var cfg map[string]any
	anon.do("GET", "/api/auth/config", nil, &cfg)
	if cfg["needsSetup"] != true || cfg["signup"] != "invite" {
		t.Errorf("config: %v", cfg)
	}

	// The first account needs the code from the server log.
	owner := newClient(t, ts.URL)
	signup := map[string]string{"email": "owner@example.com", "name": "Owner", "password": "a long passphrase", "invite": "first-account-code"}
	if code := owner.do("POST", "/api/auth/signup", signup, nil, true); code != 403 {
		t.Errorf("no anti-forgery header: %d", code)
	}
	if code := owner.do("POST", "/api/auth/signup", map[string]string{"email": "x@example.com", "password": "a long passphrase", "invite": "guess"}, nil); code != 403 {
		t.Errorf("wrong setup code: %d", code)
	}
	var me struct {
		User     struct{ Role string }
		Settings struct{ Horizon string }
	}
	if code := owner.do("POST", "/api/auth/signup", signup, &me); code != 200 || me.User.Role != "admin" {
		t.Fatalf("bootstrap: %d %+v", code, me)
	}
	if code := anon.do("POST", "/api/auth/signup", signup, nil); code != 403 {
		t.Errorf("setup code reused: %d", code)
	}

	// Members join with an invite; admin-only routes refuse them.
	var inv struct{ Code, Link string }
	if code := owner.do("POST", "/api/admin/invites", map[string]any{"note": "testers", "maxUses": 5, "days": 7}, &inv); code != 200 || inv.Code == "" {
		t.Fatalf("invite: %d %+v", code, inv)
	}
	if inv.Link != "http://oracle.test/signup?invite="+inv.Code {
		t.Errorf("link: %s", inv.Link)
	}
	member := newClient(t, ts.URL)
	if code := member.do("POST", "/api/auth/signup", map[string]string{"email": "m@example.com", "password": "short", "invite": inv.Code}, nil); code != 400 {
		t.Errorf("weak password: %d", code)
	}
	if code := member.do("POST", "/api/auth/signup", map[string]string{"email": "m@example.com", "password": "another long one", "invite": inv.Code}, &me); code != 200 || me.User.Role != "member" {
		t.Fatalf("member sign-up: %d %+v", code, me)
	}
	for _, path := range []string{"/api/run-all", "/api/scan", "/api/models/train", "/api/admin/invites"} {
		if code := member.do("POST", path, map[string]any{}, nil); code != 403 {
			t.Errorf("member POST %s: %d", path, code)
		}
	}
	if code := member.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Errorf("member lists users: %d", code)
	}

	// Finishing setup fills an empty watchlist from the stated interests.
	var saved struct{ Starter []string }
	if code := member.do("PUT", "/api/profile", map[string]any{"interests": []string{"funds"}, "horizon": "1y", "status": "done",
		"quizAnswers": map[string]int{"pe": 1}}, &saved); code != 200 || len(saved.Starter) != 2 {
		t.Fatalf("profile: %d %+v", code, saved)
	}
	var wl []struct{ Symbol string }
	member.do("GET", "/api/watchlist", nil, &wl)
	if len(wl) != 2 || wl[0].Symbol != "SPY" {
		t.Errorf("member watchlist: %+v", wl)
	}
	owner.do("GET", "/api/watchlist", nil, &wl)
	if len(wl) != 0 {
		t.Errorf("owner sees the member's watchlist: %+v", wl)
	}
	member.do("GET", "/api/auth/me", nil, &me)
	if me.Settings.Horizon != "1y" {
		t.Errorf("settings: %+v", me)
	}

	// Look and feel, and the Today screen.
	if code := member.do("PUT", "/api/account/prefs", map[string]string{"theme": "neon", "accent": "teal"}, nil); code != 400 {
		t.Errorf("bad theme: %d", code)
	}
	if code := member.do("PUT", "/api/account/prefs", map[string]string{"theme": "dark", "accent": "plum"}, nil); code != 200 {
		t.Errorf("save prefs: %d", code)
	}
	var withPrefs struct {
		Prefs struct{ Theme, Accent string }
	}
	member.do("GET", "/api/auth/me", nil, &withPrefs)
	if withPrefs.Prefs.Theme != "dark" || withPrefs.Prefs.Accent != "plum" {
		t.Errorf("prefs in me: %+v", withPrefs)
	}
	var td struct {
		Lines []any
		Rows  []struct{ Symbol string }
		Step  *struct {
			ID      string
			Skipped bool
		}
	}
	if code := member.do("GET", "/api/today", nil, &td); code != 200 || len(td.Rows) != 2 || len(td.Lines) != 1 {
		t.Fatalf("today with starter funds still being analysed: %d %+v", code, td)
	}
	// The owner's list is empty, so the suggestion is to add something.
	if code := owner.do("GET", "/api/today", nil, &td); code != 200 || td.Step == nil || td.Step.ID != "watch:first" {
		t.Fatalf("today (empty list): %d %+v", code, td)
	}
	first := td.Step.ID
	if code := owner.do("POST", "/api/today/step", map[string]string{"id": first, "action": "later"}, nil); code != 400 {
		t.Errorf("bad step action: %d", code)
	}
	owner.do("POST", "/api/today/step", map[string]string{"id": first, "action": "skip"}, nil)
	owner.do("GET", "/api/today", nil, &td)
	if td.Step == nil || td.Step.ID != first || !td.Step.Skipped {
		t.Errorf("after skip: %+v", td.Step)
	}
	owner.do("POST", "/api/today/step", map[string]string{"id": first, "action": "undo"}, nil)
	owner.do("GET", "/api/today", nil, &td)
	if td.Step == nil || td.Step.Skipped {
		t.Errorf("after undo: %+v", td.Step)
	}

	// Sign-in: wrong passwords are limited per account.
	other := newClient(t, ts.URL)
	codes := []int{}
	for range 9 {
		codes = append(codes, other.do("POST", "/api/auth/login", map[string]string{"email": "m@example.com", "password": "wrong password"}, nil))
	}
	if codes[0] != 401 || codes[8] != 429 {
		t.Errorf("login attempts: %v", codes)
	}
	if code := other.do("POST", "/api/auth/login", map[string]string{"email": "nobody@example.com", "password": "whatever it is"}, nil); code != 401 {
		t.Errorf("unknown email: %d", code)
	}

	// Signing out ends the session on the server, not just the cookie.
	if code := owner.do("POST", "/api/auth/login", map[string]string{"email": "OWNER@example.com", "password": "a long passphrase"}, nil); code != 200 {
		t.Errorf("login (email case-insensitive): %d", code)
	}
	member.do("POST", "/api/auth/logout", nil, nil)
	if code := member.do("GET", "/api/watchlist", nil, nil); code != 401 {
		t.Errorf("after logout: %d", code)
	}

	// Removing the last admin is refused.
	var users []struct {
		ID   int64
		Role string
	}
	owner.do("GET", "/api/admin/users", nil, &users)
	if len(users) != 2 {
		t.Fatalf("users: %+v", users)
	}
	if code := owner.do("PUT", "/api/admin/users/1", map[string]any{"role": "member"}, nil); code != 409 {
		t.Errorf("demote last admin: %d", code)
	}
}

// owner signs up the first account and returns its signed-in client.
func owner(t *testing.T, base string) *client {
	t.Helper()
	c := newClient(t, base)
	req := map[string]string{"email": "owner@example.com", "password": "a long passphrase", "invite": "first-account-code"}
	if code := c.do("POST", "/api/auth/signup", req, nil); code != 200 {
		t.Fatalf("first sign-up: %d", code)
	}
	return c
}

// atOnce sends n copies of a request together and counts the replies by code.
func atOnce(n int, send func() int) map[int]int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	got := map[int]int{}
	for range n {
		wg.Go(func() {
			code := send()
			mu.Lock()
			got[code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	return got
}

// Guesses sent together must not slip past the limit before any is counted.
func TestPasswordGuessesAreLimited(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	c := owner(t, ts.URL)

	got := atOnce(20, func() int {
		return newClient(t, ts.URL).do("POST", "/api/auth/login", map[string]string{"email": "owner@example.com", "password": "guess guess guess"}, nil)
	})
	if got[401] != 8 || got[429] != 12 {
		t.Errorf("sign-in guesses: %v", got)
	}
	// A borrowed session can't be used to guess either, on any route that asks.
	got = atOnce(20, func() int {
		return c.do("POST", "/api/account/delete", map[string]string{"password": "guess guess guess"}, nil)
	})
	if got[403] != 8 || got[429] != 12 {
		t.Errorf("delete-account guesses: %v", got)
	}
	if code := c.do("PUT", "/api/account", map[string]string{"email": "new@example.com", "password": "a long passphrase"}, nil); code != 429 {
		t.Errorf("email change shares the limit: %d", code)
	}
}

func TestSigningInOftenIsFine(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	c := owner(t, ts.URL)
	for i := range 10 { // more than the limit on failures
		if code := c.do("POST", "/api/auth/login", map[string]string{"email": "owner@example.com", "password": "a long passphrase"}, nil); code != 200 {
			t.Fatalf("sign-in %d: %d", i+1, code)
		}
	}
}

// An active session is extended in the database, so its cookie must be too.
func TestSessionCookieIsExtended(t *testing.T) {
	st := store.OpenTest(t)
	h := newTestServer(t, st)
	ts := httptest.NewServer(h)
	defer ts.Close()
	c := owner(t, ts.URL)
	if _, err := st.DB().Exec(`UPDATE sessions SET last_seen_at = now() - interval '2 hours'`); err != nil {
		t.Fatal(err)
	}
	res, err := c.c.Get(ts.URL + "/api/auth/me")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || len(res.Cookies()) != 1 || res.Cookies()[0].MaxAge <= 0 {
		t.Errorf("status %d, cookies %v", res.StatusCode, res.Cookies())
	}
}

func TestBadRequestsSayWhatIsWrong(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	c := owner(t, ts.URL)
	for _, x := range []struct {
		method, path string
		body         any
		code         int
		says         string
	}{
		{"POST", "/api/journal", map[string]any{"symbol": " ", "openedAt": "4 Jan"}, 400, "Say how much to buy"},
		{"POST", "/api/journal/9/close", map[string]any{"exit": 5, "date": "tomorrow"}, 404, "couldn't find that"},
		{"POST", "/api/journal/9/close", nil, 404, "couldn't find that"},
		{"DELETE", "/api/journal/abc", nil, 404, "couldn't find that"},
		{"POST", "/api/learn/event", map[string]any{"kind": "nonsense"}, 400, ""},
		{"POST", "/api/admin/invites", map[string]any{"maxUses": 0, "days": 365}, 400, "between 1 and 90 days; uses must be"},
		{"GET", "/api/nope", nil, 404, "couldn't find that"},
	} {
		var reply struct{ Error string }
		if code := c.do(x.method, x.path, x.body, &reply); code != x.code || reply.Error == "" || !strings.Contains(reply.Error, x.says) {
			t.Errorf("%s %s: %d %q", x.method, x.path, code, reply.Error)
		}
	}
}

// Failures inside the server are logged, not shown.
func TestServerErrorsHideDetails(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	c := owner(t, ts.URL)
	if _, err := st.DB().Exec(`ALTER TABLE watchlist RENAME TO gone`); err != nil {
		t.Fatal(err)
	}
	var reply struct{ Error string }
	if code := c.do("GET", "/api/watchlist", nil, &reply); code != 500 || reply.Error == "" || strings.Contains(reply.Error, "watchlist") {
		t.Errorf("%d %q", code, reply.Error)
	}
	// A download with a part missing would look complete, so it fails instead.
	if code := c.do("GET", "/api/account/export", nil, nil); code != 500 {
		t.Errorf("export without the watchlist: %d", code)
	}
}

func TestReplayDates(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	if d, err := replayDates("2026-01-01", "2026-03-02", 30, now); err != nil || len(d) != 3 || d[2] != "2026-03-02" {
		t.Errorf("%v %v", d, err)
	}
	for _, bad := range [][2]string{{"2026-03-01", "2026-01-01"}, {"x", "2026-01-01"}, {"0001-01-01", "2026-12-30"}, {"2026-12-01", "2031-01-01"}, {"2026-12-01", "2026-12-31"}} {
		if d, err := replayDates(bad[0], bad[1], 1, now); err == nil {
			t.Errorf("%v accepted: %d dates", bad, len(d))
		}
	}
}
