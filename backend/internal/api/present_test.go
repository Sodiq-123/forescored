package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// provider knows AAPL at 100, says others don't exist, and can be down.
type provider struct{ down bool }

func (p *provider) Name() string { return "yahoo" }
func (p *provider) Fetch(_ context.Context, symbol string) (*market.Series, error) {
	switch {
	case p.down:
		return nil, errors.New("Get https://prices.example.com/v8?key=SECRET: connection refused")
	case symbol != "AAPL":
		return nil, market.ErrNotFound
	}
	return &market.Series{Meta: market.Meta{Symbol: symbol, Provider: "yahoo"}, FetchedAt: time.Now(), Bars: []market.Bar{{Date: "2026-12-30", Close: 100}}}, nil
}

// withPrices serves the API with prices from p.
func withPrices(t *testing.T, st *store.Store, p *provider) *client {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	cache, _ := market.NewDiskCache(t.TempDir())
	prices := market.NewServiceWithProviders(cache, time.Hour, log, p)
	cfg := Config{Signup: "invite", SetupCode: "first-account-code", AppURL: "http://oracle.test", MemberResearch: 2, MemberAIRuns: 10}
	var jobs sync.WaitGroup
	t.Cleanup(jobs.Wait)
	ts := httptest.NewServer(NewServer(log, cfg, func(task func(context.Context)) { jobs.Go(func() { task(t.Context()) }) }, st, nil,
		&engine.Engine{Market: prices, Log: log}, nil, &tracker.Tracker{Store: st}, nil, nil, nil, nil,
		&journal.Service{Store: st, Market: prices}, &learn.Service{Store: st}, nil, nil, nil, nil))
	t.Cleanup(ts.Close)
	return owner(t, ts.URL)
}

func TestTradesThatCantBe(t *testing.T) {
	c := withPrices(t, store.OpenTest(t), &provider{})
	type m = map[string]any
	for _, x := range []struct {
		trade m
		code  int
		says  string
	}{
		{m{"openedAt": "2030-01-01"}, 400, "hasn't come yet"},
		{m{"openedAt": "yesterday"}, 400, "Write the day like"},
		{m{"stop": -5}, 400, "stop has to be above zero"},
		{m{"entry": 0}, 400, "bought at has to be above zero"},
		{m{"target": 0}, 400, "target has to be above zero"},
		{m{"target": 90}, 400, "target has to be above the price"},
		{m{"stop": 100}, 400, "stop has to be below the price"},
		{m{"entry": 50, "target": 90}, 200, ""}, // measured from the price paid, not today's
		{m{"entry": 50, "stop": 60}, 400, "stop has to be below the price"},
		{m{"quantity": -1}, 400, "above zero"},
		{m{"symbol": "ZZZQQ"}, 404, "We don't know the symbol ZZZQQ."},
		{m{"openedAt": "2026-12-01"}, 400, "price you bought at that day"}, // today's price isn't that day's
		{m{"entry": 100, "stop": 90, "target": 120, "openedAt": "2026-12-01"}, 200, ""},
	} {
		req := m{"symbol": "AAPL", "quantity": 1}
		for k, v := range x.trade {
			req[k] = v
		}
		var reply struct {
			Error string
			ID    int64
		}
		if code := c.do("POST", "/api/journal", req, &reply); code != x.code || !strings.Contains(reply.Error, x.says) {
			t.Errorf("%v: %d %q", x.trade, code, reply.Error)
		}
	}

	var sum journal.Summary
	c.do("GET", "/api/journal", nil, &sum)
	var path string
	for _, r := range sum.Open {
		if r.OpenedAt == "2026-12-01" {
			path = "/api/journal/" + strconv.FormatInt(r.ID, 10) + "/close"
		}
	}
	for _, x := range []struct {
		req  m
		code int
		says string
	}{
		{m{"exit": -3}, 400, "sold at has to be above zero"},
		{m{"exit": 0}, 400, "sold at has to be above zero"},
		{m{"date": "2026-11-30"}, 400, "can't sell before the day you bought"},
		{m{"date": "2031-01-01"}, 400, "hasn't come yet"},
		{m{"date": "soon"}, 400, "Write the day like"},
		{m{"date": "2026-12-30"}, 400, "price you sold at that day"},
		{m{"exit": 110, "date": "2026-12-30"}, 200, ""},
		{m{"exit": 120}, 404, "couldn't find that"}, // closed already
	} {
		var reply struct{ Error string }
		if code := c.do("POST", path, x.req, &reply); code != x.code || !strings.Contains(reply.Error, x.says) {
			t.Errorf("close %v: %d %q", x.req, code, reply.Error)
		}
	}
}

func TestReplayOnlyGoesBack(t *testing.T) {
	c := withPrices(t, store.OpenTest(t), &provider{})
	for path, says := range map[string]string{
		"/api/replay/AAPL?date=2031-01-01":                                "Pick a day before today",
		"/api/replay/AAPL?date=" + time.Now().UTC().Format(time.DateOnly): "Pick a day before today",
		"/api/replay/AAPL?date=soon":                                      "Pick a day, written like",
		"/api/replay/AAPL/series?from=2026-01-01&to=2031-01-01&every=365": "Pick a day before today",
		"/api/replay/AAPL/series?from=2026-02-01&to=2026-01-01&every=30":  "first before the second",
	} {
		var reply struct{ Error string }
		if code := c.do("POST", path, nil, &reply); code != 400 || !strings.Contains(reply.Error, says) {
			t.Errorf("%s: %d %q", path, code, reply.Error)
		}
	}
}

// A symbol is refused only when a provider says it doesn't exist. Whatever goes
// wrong, the person reads a sentence and the log gets the rest.
func TestFollowingAndUnknownSymbols(t *testing.T) {
	p := &provider{}
	c := withPrices(t, store.OpenTest(t), p)
	var reply struct{ Error string }
	add := func(sym string) int {
		reply.Error = ""
		return c.do("POST", "/api/watchlist", map[string]string{"symbol": sym}, &reply)
	}
	if code := add("ZZZQQQ"); code != 422 || reply.Error != "We don't know the symbol ZZZQQQ. Check the spelling, or search by name." {
		t.Errorf("unknown: %d %q", code, reply.Error)
	}
	if code := add("not a symbol!"); code != 400 || !strings.Contains(reply.Error, "doesn't look like a symbol") {
		t.Errorf("nonsense: %d %q", code, reply.Error)
	}
	if code := add("aapl"); code != 200 {
		t.Errorf("AAPL: %d %q", code, reply.Error)
	}
	p.down = true
	if code := add("MSFT"); code != 200 {
		t.Errorf("providers down must not block: %d %q", code, reply.Error)
	}
	if code := c.do("GET", "/api/quote?symbol=MSFT", nil, &reply); code != 422 || reply.Error != "We can't get prices for MSFT right now. Try again in a few minutes." {
		t.Errorf("a failed provider: %d %q", code, reply.Error)
	}
}

// The watchlist, Today and the asset page all read whether a forecast has run
// out from the same rule, and an old report's errors stay in the log.
func TestRunOutForecastsOnEveryPage(t *testing.T) {
	st := store.OpenTest(t)
	c := withPrices(t, st, &provider{})
	rep := &engine.Report{Symbol: "AAPL", Class: "equity", AsOf: "2020-12-29", GeneratedAt: time.Now(), Warnings: []string{"ANTHROPIC_API_KEY not set"},
		Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, Available: true, TargetDate: "2020-12-30"}, {Key: "1y", Bars: 5000, Available: true, TargetDate: "2040-01-02"}}}
	if err := st.SaveReport(t.Context(), rep); err != nil {
		t.Fatal(err)
	}
	if code := c.do("POST", "/api/watchlist", map[string]string{"symbol": "AAPL"}, nil); code != 200 {
		t.Fatalf("follow: %d", code)
	}
	type horizon struct {
		Key    string
		RunOut bool
	}
	check := func(page string, hs []horizon) {
		t.Helper()
		got := map[string]bool{}
		for _, h := range hs {
			got[h.Key] = h.RunOut
		}
		if !got["1d"] || got["1y"] {
			t.Errorf("%s: %+v", page, hs)
		}
	}
	var list []struct{ Horizons []horizon }
	c.do("GET", "/api/watchlist", nil, &list)
	var day struct {
		Rows []struct{ Ranges []horizon }
	}
	c.do("GET", "/api/today", nil, &day)
	var one struct {
		Horizons []horizon
		Warnings []string
	}
	c.do("GET", "/api/report/AAPL", nil, &one)
	if len(list) != 1 || len(day.Rows) != 1 {
		t.Fatalf("%d on the watchlist, %d on Today", len(list), len(day.Rows))
	}
	check("watchlist", list[0].Horizons)
	check("Today", day.Rows[0].Ranges)
	check("the asset page", one.Horizons)
	if len(one.Warnings) != 0 {
		t.Errorf("notes: %q", one.Warnings)
	}
}

func TestScansAndRankingsRunOut(t *testing.T) {
	started := time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)
	scan := func() *engine.ScanResult {
		return &engine.ScanResult{Horizon: "1d", StartedAt: started, Buys: []engine.ScanItem{{Symbol: "AAPL", Class: "equity"}}, Failed: []engine.ScanItem{{Symbol: "X", Class: "equity", Error: "https://example.com: EOF"}}}
	}
	for now, out := range map[time.Time]bool{
		time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC): false,
		time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC): true, // New York closed
	} {
		s := scan()
		presentScan(s, now)
		if s.Buys[0].RunOut != out || s.Buys[0].AsOf != "2026-12-29" || s.Failed[0].Error != "" {
			t.Errorf("scan at %s: %+v %+v", now, s.Buys[0], s.Failed[0])
		}
		if r := presentRankings([]*pooled.RankModel{{Universe: "equity", AsOf: "2026-12-29", Bars: 1}}, now)[0]; r.RunOut != out {
			t.Errorf("ranking at %s: %+v", now, r)
		}
	}
}
