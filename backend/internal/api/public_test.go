package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/store"
)

type requestRow struct {
	ID        int64
	Email     string
	CreatedAt time.Time
	InvitedAt *time.Time
}

func ask(c *client, email string, out any) int {
	c.t.Helper()
	return c.do("POST", "/api/invite-requests", map[string]string{"email": email}, out)
}

func TestInviteRequestToSignup(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	admin := owner(t, ts.URL)
	anon := newClient(t, ts.URL)

	if code := anon.do("POST", "/api/invite-requests", map[string]string{"email": "a@example.com"}, nil, true); code != 403 {
		t.Errorf("no anti-forgery header: %d", code)
	}
	// New, repeated and registered addresses all get the same reply.
	for _, e := range []string{"new@example.com", "NEW@example.com", "owner@example.com"} {
		var reply map[string]any
		if code := ask(anon, e, &reply); code != 200 || len(reply) != 1 || reply["ok"] != true {
			t.Errorf("%s: %d %v", e, code, reply)
		}
	}
	for _, e := range []string{"", "nonsense", "a@b", "A <a@example.com>"} {
		var reply struct {
			Error    string
			Problems map[string]string
		}
		if code := ask(anon, e, &reply); code != 400 || reply.Problems["email"] != "enter a valid email address" {
			t.Errorf("%q: %d %+v", e, code, reply)
		}
	}

	var rows []requestRow
	if code := admin.do("GET", "/api/admin/invite-requests", nil, &rows); code != 200 || len(rows) != 1 || rows[0].Email != "new@example.com" || rows[0].CreatedAt.IsZero() || rows[0].InvitedAt != nil {
		t.Fatalf("list: %d %+v", code, rows)
	}

	// Without email set up, the admin passes the link on. Each ask makes a new one.
	path := fmt.Sprintf("/api/admin/invite-requests/%d/invite", rows[0].ID)
	var first, second struct {
		Link    string
		Emailed bool
	}
	if code := admin.do("POST", path, nil, &first); code != 200 || first.Emailed {
		t.Fatalf("invite: %d %+v", code, first)
	}
	admin.do("POST", path, nil, &second)
	invite, ok := strings.CutPrefix(second.Link, "http://oracle.test/signup?invite=")
	if !ok || invite == "" || second.Link == first.Link {
		t.Fatalf("links: %q %q", first.Link, second.Link)
	}
	admin.do("GET", "/api/admin/invite-requests", nil, &rows)
	if len(rows) != 1 || rows[0].InvitedAt == nil {
		t.Errorf("not marked invited: %+v", rows)
	}
	var invites []store.Invite
	admin.do("GET", "/api/admin/invites", nil, &invites)
	for _, i := range invites {
		if days := time.Until(i.ExpiresAt).Hours() / 24; i.MaxUses != 1 || i.Role != "member" || days < 13.9 || days > 14.1 || strings.Contains(i.Note, "@") {
			t.Errorf("invite: %+v", i)
		}
	}

	member := newClient(t, ts.URL)
	var me struct{ User struct{ Role string } }
	if code := member.do("POST", "/api/auth/signup", map[string]string{"email": "new@example.com", "password": "another long one", "invite": invite}, &me); code != 200 || me.User.Role != "member" {
		t.Fatalf("sign-up with the link: %d %+v", code, me)
	}
	admin.do("GET", "/api/admin/invite-requests", nil, &rows)
	if len(rows) != 0 {
		t.Errorf("request outlived the sign-up: %+v", rows)
	}
	if code := newClient(t, ts.URL).do("POST", "/api/auth/signup", map[string]string{"email": "x@example.com", "password": "another long one", "invite": invite}, nil); code != 403 {
		t.Errorf("link used twice: %d", code)
	}

	// Members and strangers can't see or answer requests.
	for _, x := range [][2]string{{"GET", "/api/admin/invite-requests"}, {"POST", path}, {"DELETE", "/api/admin/invite-requests/1"}} {
		if code := member.do(x[0], x[1], nil, nil); code != 403 {
			t.Errorf("member %s %s: %d", x[0], x[1], code)
		}
		if code := anon.do(x[0], x[1], nil, nil); code != 401 {
			t.Errorf("signed out %s %s: %d", x[0], x[1], code)
		}
	}

	ask(anon, "unwanted@example.com", nil)
	admin.do("GET", "/api/admin/invite-requests", nil, &rows)
	if len(rows) != 1 {
		t.Fatalf("list: %+v", rows)
	}
	path = fmt.Sprintf("/api/admin/invite-requests/%d", rows[0].ID)
	if code := admin.do("DELETE", path, nil, nil); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if code := admin.do("DELETE", path, nil, nil); code != 404 {
		t.Errorf("delete again: %d", code)
	}
	if code := admin.do("POST", path+"/invite", nil, nil); code != 404 {
		t.Errorf("invite a deleted request: %d", code)
	}
}

func TestInviteRequestsAreLimited(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	var n int
	var mu sync.Mutex
	got := atOnce(15, func() int {
		mu.Lock()
		n++
		email := fmt.Sprintf("p%d@example.com", n)
		mu.Unlock()
		return ask(newClient(t, ts.URL), email, nil)
	})
	if got[200] != 10 || got[429] != 5 {
		t.Errorf("replies: %v", got)
	}
}

func TestFullWaitingListRefusesEveryoneAlike(t *testing.T) {
	st := store.OpenTest(t)
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	owner(t, ts.URL)
	if _, err := st.DB().Exec(`INSERT INTO invite_requests(email) SELECT 'p' || n || '@example.com' FROM generate_series(1, $1::int) n`, store.MaxInviteRequests); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"new@example.com", "p1@example.com", "owner@example.com"} {
		var reply struct{ Error string }
		if code := ask(newClient(t, ts.URL), e, &reply); code != 503 || !strings.Contains(reply.Error, "waiting list is full") {
			t.Errorf("%s: %d %q", e, code, reply.Error)
		}
	}
}

// smtpServer accepts mail, or refuses every recipient, and returns what it was sent.
func smtpServer(t *testing.T, refuse bool) (*mail.Sender, func() string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got strings.Builder
	var wg sync.WaitGroup
	serve := func(c net.Conn) {
		defer c.Close()
		say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		say("220 test")
		data := false
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			l := sc.Text()
			mu.Lock()
			got.WriteString(l + "\n")
			mu.Unlock()
			switch {
			case data:
				if l == "." {
					data = false
					say("250 queued")
				}
			case refuse && strings.HasPrefix(l, "RCPT"):
				say("550 no such person " + l)
			case strings.HasPrefix(l, "DATA"):
				data = true
				say("354 go")
			case strings.HasPrefix(l, "QUIT"):
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}
	wg.Go(func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			serve(c)
		}
	})
	t.Cleanup(func() { ln.Close(); wg.Wait() })
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	return mail.New(host, port, "", "", "Forescored <noreply@example.com>"), func() string {
		mu.Lock()
		defer mu.Unlock()
		return got.String()
	}
}

func TestInviteIsEmailed(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		st := store.OpenTest(t)
		mailer, sent := smtpServer(t, refuse)
		ts := httptest.NewServer(newTestServerWithMail(t, st, mailer))
		admin := owner(t, ts.URL)
		ask(newClient(t, ts.URL), "someone@example.com", nil)
		var rows []requestRow
		admin.do("GET", "/api/admin/invite-requests", nil, &rows)
		var res struct {
			Link    string
			Emailed bool
		}
		code := admin.do("POST", fmt.Sprintf("/api/admin/invite-requests/%d/invite", rows[0].ID), nil, &res)
		if code != 200 || res.Link == "" || res.Emailed == refuse {
			t.Errorf("refused %v: %d %+v", refuse, code, res)
		}
		if !refuse && (!strings.Contains(sent(), "RCPT TO:<someone@example.com>") || !strings.Contains(sent(), res.Link)) {
			t.Errorf("email: %s", sent())
		}
		ts.Close()
	}
}

func TestInviteRequestsKeepAddressesOutOfTheLog(t *testing.T) {
	st := store.OpenTest(t)
	mailer, _ := smtpServer(t, true)
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	ctx := context.Background()
	if err := st.AddInviteRequest(ctx, "someone@example.com"); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateAccount(ctx, store.Signup{Email: "admin@example.com", PasswordHash: "x", Bootstrap: true})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/admin/invite-requests/1/invite", nil)
	r.SetPathValue("id", "1")
	w := httptest.NewRecorder()
	handleInviteRequester(log, Config{}, st, mailer).ServeHTTP(w, r.WithContext(auth.WithUser(ctx, u)))
	if w.Code != 200 || !strings.Contains(buf.String(), "invite email not sent") || strings.Contains(buf.String(), "someone") {
		t.Errorf("%d, log: %s", w.Code, buf.String())
	}
}

func TestPublicTrackRecord(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	made := time.Date(2024, 1, 2, 22, 0, 0, 0, time.UTC)
	if err := st.SaveReport(ctx, &engine.Report{OnClose: true, Symbol: "AAPL", AsOf: "2024-01-02", GeneratedAt: made, Price: 98765.25, Headline: "secret headline",
		Horizons: []engine.HorizonForecast{
			{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 0.4, Signal: "SELL", Status: "validated"},
			{Key: "1w", Bars: 5, TargetDate: "2024-01-09", Available: true, PUp: 0.5, Signal: "NO EDGE", Status: "no_edge"},
			{Key: "1y", Bars: 252, TargetDate: "2099-01-01", Available: true, PUp: 0.7, Signal: "PENDING BUY", Status: "validated"},
		}}); err != nil {
		t.Fatal(err)
	}
	due, err := st.DuePredictions(ctx, "2024-12-31")
	if err != nil || len(due) != 2 {
		t.Fatalf("due: %+v %v", due, err)
	}
	for _, p := range due {
		if err := st.ResolvePrediction(ctx, p.ID, p.TargetDate, -0.02); err != nil {
			t.Fatal(err)
		}
	}

	get := func(path string) (string, string, string) {
		t.Helper()
		res, err := newClient(t, ts.URL).c.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %d %v", path, res.StatusCode, err)
		}
		return string(b), res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition")
	}

	page, _, _ := get("/api/public/track-record")
	var rec map[string]any
	if err := json.Unmarshal([]byte(page), &rec); err != nil {
		t.Fatal(err)
	}
	// Exactly the agreed fields: a new one has to be allowed here on purpose.
	fields := func(m map[string]any) string { return strings.Join(slices.Sorted(maps.Keys(m)), " ") }
	if got := fields(rec); got != "assets byHorizon counted coverage current lastScored methods noEdge open overall recent since total" {
		t.Errorf("fields: %s", got)
	}
	recent := rec["recent"].([]any)
	if len(recent) != 2 {
		t.Fatalf("recent: %v", recent)
	}
	for _, x := range recent {
		if got := fields(x.(map[string]any)); got != "called horizon madeOn method pUp return right scoredOn signal status symbol" {
			t.Errorf("forecast fields: %s", got)
		}
	}
	if rec["total"] != 2.0 || rec["open"] != 1.0 || rec["noEdge"] != 1.0 || rec["since"] != "2024-01-02" || rec["lastScored"] != "2024-01-09" {
		t.Errorf("record: %s", page)
	}

	file, ctype, disp := get("/api/public/track-record.csv")
	if !strings.HasPrefix(ctype, "text/csv") || !strings.Contains(disp, `"forescored-track-record.csv"`) {
		t.Errorf("csv headers: %q %q", ctype, disp)
	}
	lines, err := csv.NewReader(strings.NewReader(file)).ReadAll()
	if err != nil || len(lines) != 3 {
		t.Fatalf("csv: %v %v", lines, err)
	}
	for i, want := range []string{
		"symbol,horizon,madeOn,scoredOn,signal,status,pUp,return,right,method,called,sizeChance,sizeLimit,sizeWarned,sizePassed,class,asOf,usualRate,sizeBase,low,high,insideRange,onClose",
		"AAPL,1w,2024-01-02,2024-01-09,NO EDGE,no_edge,0.5,-0.02,true,1,false,,,,,,2024-01-02,0,,,,,true",
		"AAPL,1d,2024-01-02,2024-01-03,SELL,validated,0.4,-0.02,true,1,true,,,,,,2024-01-02,0,,,,,true",
	} {
		if got := strings.Join(lines[i], ","); got != want {
			t.Errorf("csv line %d: %s, want %s", i, got, want)
		}
	}
	for _, leak := range []string{"98765", "PENDING", "2099", "secret"} {
		if strings.Contains(page+file, leak) {
			t.Errorf("%q is public", leak)
		}
	}

	// The full record still needs an account, and the public one is limited.
	anon := newClient(t, ts.URL)
	if code := anon.do("GET", "/api/track-record", nil, nil); code != 401 {
		t.Errorf("full record signed out: %d", code)
	}
	if got := atOnce(70, func() int { return anon.do("GET", "/api/public/track-record", nil, nil) }); got[429] != 12 || got[200] != 58 {
		t.Errorf("limit, shared by the page and the file: %v", got)
	}
}
