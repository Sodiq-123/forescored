package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/news"
)

func TestReportsAndPredictions(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	rep := &engine.Report{Symbol: "AAPL", AsOf: "2024-01-02", Headline: "h", GeneratedAt: time.Now().UTC(), UsedLLM: true,
		Horizons: []engine.HorizonForecast{
			{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 0.6, Signal: "BUY", Status: "validated"},
			{Key: "1y", Available: false},
		}}
	if err := st.SaveReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	if rep.ID == 0 {
		t.Fatal("report id not set")
	}
	got, err := st.LatestReport(ctx, "aapl")
	if err != nil || got.ID != rep.ID || got.Horizons[0].Signal != "BUY" {
		t.Fatalf("latest report: %+v %v", got, err)
	}
	hist, _ := st.ReportHistory(ctx, "AAPL", 5)
	if len(hist) != 1 || hist[0].AsOf != "2024-01-02" || len(hist[0].CreatedAt) != 20 {
		t.Fatalf("history: %+v", hist)
	}
	due, err := st.DuePredictions(ctx, "2024-01-05")
	if err != nil || len(due) != 1 || !due[0].UsedLLM || due[0].TargetDate != "2024-01-03" {
		t.Fatalf("due: %+v %v", due, err)
	}
	if err := st.ResolvePrediction(ctx, due[0].ID, "2024-01-03", 0.02); err != nil {
		t.Fatal(err)
	}
	res, _ := st.ResolvedPredictions(ctx)
	if len(res) != 1 || *res[0].ExitDate != "2024-01-03" || *res[0].RealizedReturn != 0.02 {
		t.Fatalf("resolved: %+v", res)
	}
}

func TestWatchlistScansJudgmentsUsage(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	u := testUser(t, st, "a@example.com")
	_ = st.AddWatch(ctx, u, "btc-usd")
	_ = st.AddWatch(ctx, u, "BTC-USD") // duplicate ignored
	if wl, _ := st.Watchlist(ctx, u); len(wl) != 1 || wl[0] != "BTC-USD" {
		t.Fatalf("watchlist: %v", wl)
	}
	u2 := testUser(t, st, "b@example.com")
	_ = st.AddWatch(ctx, u2, "BTC-USD")
	_ = st.AddWatch(ctx, u2, "SPY")
	if c, err := st.WatchCounts(ctx); err != nil || c["BTC-USD"] != 2 || c["SPY"] != 1 {
		t.Fatalf("watch counts: %v %v", c, err)
	}
	_ = st.RemoveWatch(ctx, u2, "BTC-USD")
	_ = st.RemoveWatch(ctx, u2, "SPY")
	sr := &engine.ScanResult{Horizon: "1w", Scanned: 3}
	if err := st.SaveScan(ctx, sr); err != nil || sr.ID == 0 {
		t.Fatalf("scan: %v id=%d", err, sr.ID)
	}
	if got, err := st.LatestScan(ctx); err != nil || got.Scanned != 3 {
		t.Fatalf("latest scan: %+v %v", got, err)
	}
	j := news.Judgment{ID: "a1", Relevance: 0.7, Direction: 0.4, Impact: "high", Horizon: "days", Reasoning: "r"}
	_ = st.SaveJudgments(ctx, "X", "claude-opus-5-5", []news.Judgment{j})
	j.Direction = -0.2
	_ = st.SaveJudgments(ctx, "X", "claude-opus-5-5", []news.Judgment{j}) // upsert
	if js, _ := st.LoadJudgments(ctx, "x"); js["a1"].Direction != -0.2 {
		t.Fatalf("judgments: %+v", js)
	}
	_ = st.RecordUsage(ctx, "X", news.Usage{Model: "claude-opus-5-5", Input: 100, Output: 50, Batch: true, CostUSD: 0.5})
	if u, err := st.UsageSummary(ctx); err != nil || u.Calls30 != 1 || u.TodayUSD != 0.5 || u.BatchShare30 != 1 {
		t.Fatalf("usage: %+v %v", u, err)
	}
}

func TestPriceCacheAndModels(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	c := st.PriceCache()
	ser := &market.Series{Meta: market.Meta{Symbol: "^GSPC", Provider: "yahoo"}, FetchedAt: time.Now().Add(-time.Hour),
		Bars: []market.Bar{{Date: "2024-01-02", Close: 1}, {Date: "2024-01-03", Close: 2}}}
	if err := c.Put("^GSPC", ser); err != nil {
		t.Fatal(err)
	}
	if got, fresh := c.Get("^GSPC", 2*time.Hour); !fresh || len(got.Bars) != 2 || got.Meta.Provider != "yahoo" {
		t.Fatalf("fresh get: %+v %v", got, fresh)
	}
	if got, fresh := c.Get("^GSPC", 30*time.Minute); fresh || got == nil {
		t.Fatal("stale series must come back with fresh=false")
	}
	if _, ok := c.Get("NOPE", time.Hour); ok {
		t.Fatal("missing symbol must miss")
	}
	if err := st.SaveModel(ctx, "dir-equity-1d", "dir", time.Now(), map[string]any{"pool": "equity", "horizon": "1d"}); err != nil {
		t.Fatal(err)
	}
	if m, err := st.LoadModels(ctx); err != nil || len(m["dir"]) != 1 {
		t.Fatalf("models: %v %v", m, err)
	}
}

func TestWatchTokens(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	addr := "pumpCmXqMfrsAkQ5r49WcJnRayYRqmXz6ae8H7H9Dfn"
	u := testUser(t, st, "a@example.com")
	if err := st.AddWatch(ctx, u, "pump"); err != nil { // the NYSE stock
		t.Fatal(err)
	}
	if err := st.AddWatchToken(ctx, u, addr, "solana"); err != nil {
		t.Fatal(err)
	}
	syms, _ := st.Watchlist(ctx, u)
	if len(syms) != 1 || syms[0] != "PUMP" {
		t.Errorf("assets: %v", syms)
	}
	ts, _ := st.WatchTokens(ctx, u)
	if len(ts) != 1 || ts[0].Address != addr {
		t.Fatalf("tokens: %+v (case must be kept)", ts)
	}
	if err := st.RemoveWatch(ctx, u, addr); err != nil {
		t.Fatal(err)
	}
	ts, _ = st.WatchTokens(ctx, u)
	syms, _ = st.Watchlist(ctx, u)
	if len(ts) != 0 || len(syms) != 1 {
		t.Errorf("remove token only: tokens %v assets %v", ts, syms)
	}
}

func TestPredictionsResolveOnce(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	rep := &engine.Report{Symbol: "AAPL", AsOf: "2024-01-02", GeneratedAt: time.Now().UTC(),
		Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true}}}
	if err := st.SaveReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	due, err := st.DuePredictions(ctx, "2024-01-05")
	if err != nil || len(due) != 1 {
		t.Fatalf("due: %+v %v", due, err)
	}
	for _, r := range []float64{0.02, -0.5} {
		if err := st.ResolvePrediction(ctx, due[0].ID, "2024-01-03", r); err != nil {
			t.Fatal(err)
		}
	}
	if res, _ := st.ResolvedPredictions(ctx); len(res) != 1 || *res[0].RealizedReturn != 0.02 {
		t.Errorf("a resolved prediction was rewritten: %+v", res)
	}
}

func TestLatestScored(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	for i, d := range []string{"2024-01-02", "2024-01-03", "2024-01-04"} { // the last one isn't scored
		for _, sym := range []string{"AAPL", "SPY"} {
			if err := st.SaveReport(ctx, &engine.Report{Symbol: sym, AsOf: d, GeneratedAt: time.Now().UTC(), Horizons: []engine.HorizonForecast{
				{Key: "1d", Bars: 1, TargetDate: d, Available: true}, {Key: "1w", Bars: 5, TargetDate: d, Available: true}}}); err != nil {
				t.Fatal(err)
			}
		}
		if i == 2 {
			break
		}
		due, err := st.DuePredictions(ctx, "2024-01-09")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range due {
			if err := st.ResolvePrediction(ctx, p.ID, []string{"2024-01-03", "2024-01-04"}[i], float64(i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := st.LatestScored(ctx, []string{"AAPL", "NVDA"})
	if err != nil || len(got) != 1 || got[0].Symbol != "AAPL" || got[0].Horizon != "1d" || *got[0].ExitDate != "2024-01-04" {
		t.Errorf("latest scored = %+v (%v)", got, err)
	}
	if got, err := st.LatestScored(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("no symbols = %+v (%v)", got, err)
	}
}

// Rerunning an analysis on the same prices must not replace a bad call or count
// it twice, whichever of the two is scored first.
func TestFirstForecastOfADayCounts(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	made := time.Date(2024, 1, 2, 22, 0, 0, 0, time.UTC)
	save := func(asOf string, at time.Time, pUp float64) {
		t.Helper()
		if err := st.SaveReport(ctx, &engine.Report{Symbol: "AAPL", AsOf: asOf, GeneratedAt: at,
			Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: pUp}, {Key: "1w", Bars: 5, TargetDate: "2024-01-09", Available: true, PUp: pUp}}}); err != nil {
			t.Fatal(err)
		}
	}
	save("2024-01-02", made, 0.6)
	save("2024-01-02", made.Add(12*time.Hour), 0.3)
	save("2024-01-03", made.Add(24*time.Hour), 0.7)
	if open, err := st.OpenPredictions(ctx, 100); err != nil || len(open) != 4 {
		t.Fatalf("open: %d (%v), want 4", len(open), err)
	}
	due, err := st.DuePredictions(ctx, "2024-01-05")
	if err != nil || len(due) != 3 {
		t.Fatalf("every forecast is still scored: %d (%v), want 3", len(due), err)
	}
	for _, p := range due {
		if p.PUp == 0.6 {
			continue // the first one is scored last
		}
		if err := st.ResolvePrediction(ctx, p.ID, "2024-01-03", -0.01); err != nil {
			t.Fatal(err)
		}
	}
	if res, _ := st.ResolvedPredictions(ctx); len(res) != 1 || res[0].PUp != 0.7 {
		t.Errorf("the rerun stood in for an unscored first forecast: %+v", res)
	}
	for _, p := range due {
		if err := st.ResolvePrediction(ctx, p.ID, "2024-01-03", -0.01); err != nil {
			t.Fatal(err)
		}
	}
	if res, _ := st.ResolvedPredictions(ctx); len(res) != 2 || res[1].PUp != 0.6 {
		t.Errorf("want the first forecast of each day, got %+v", res)
	}
	if all, _ := st.AllResolvedPredictions(ctx); len(all) != 3 {
		t.Errorf("%d rows kept, want 3", len(all))
	}
}

func TestWatchlistCapHoldsUnderConcurrency(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	u := testUser(t, st, "a@example.com")
	for i := range MaxWatch - 1 {
		if err := st.AddWatch(ctx, u, fmt.Sprintf("S%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	releaseWrites(t, st, "watchlist")
	errs := together(20, func(i int) error { return st.AddWatch(ctx, u, fmt.Sprintf("NEW%d", i)) })
	added := 0
	for _, err := range errs {
		if err == nil {
			added++
		} else if !errors.Is(err, ErrWatchFull) {
			t.Error(err)
		}
	}
	if wl, _ := st.Watchlist(ctx, u); len(wl) != MaxWatch || added != 1 {
		t.Errorf("%d items and %d adds succeeded, want %d and 1", len(wl), added, MaxWatch)
	}
	if err := st.AddWatch(ctx, u, "S0"); err != nil {
		t.Errorf("re-adding a watched symbol to a full list: %v", err)
	}
}

func TestEventsCountOnceUnderConcurrency(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	u := testUser(t, st, "a@example.com")
	at := time.Now()
	releaseWrites(t, st, "user_events")
	for _, err := range together(20, func(int) error { _, err := st.AddEvent(ctx, u, "visit", "AAPL", at); return err }) {
		if err != nil {
			t.Error(err)
		}
	}
	if ev, _ := st.Events(ctx, u, at.Add(-time.Hour)); len(ev) != 1 {
		t.Errorf("one visit was recorded %d times", len(ev))
	}
}

func TestUsageSummaryReportsFailure(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	for at, cost := range map[time.Duration]float64{0: 1, 3 * 24 * time.Hour: 2, 20 * 24 * time.Hour: 4, 40 * 24 * time.Hour: 8} {
		if _, err := st.db.Exec(`INSERT INTO llm_usage(at, symbol, model, batch, input, cache_write, cache_read, output, cost_usd)
			VALUES($1,'X','m',false,10,0,0,5,$2)`, now().Add(-at), cost); err != nil {
			t.Fatal(err)
		}
	}
	u, err := st.UsageSummary(ctx)
	if err != nil || u.TodayUSD != 1 || u.Last7USD != 3 || u.Last30USD != 7 || u.Calls30 != 3 || u.AvgInput != 10 {
		t.Errorf("usage: %+v %v", u, err)
	}
}

func TestTokenReportLookupUsesAnIndex(t *testing.T) {
	st := OpenTest(t)
	tx, err := st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(`EXPLAIN SELECT body FROM token_reports WHERE lower(address) = lower('0xAB') AND created_at > now() ORDER BY id DESC LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if !strings.Contains(plan.String(), "Index Cond: (lower(address)") {
		t.Errorf("token report lookup scans every report:\n%s", plan.String())
	}
}

// releaseWrites holds back writes to a table for a moment, so that calls
// started meanwhile reach their write together.
func releaseWrites(t *testing.T, st *Store, table string) {
	t.Helper()
	tx, err := st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`LOCK TABLE ` + table + ` IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { tx.Rollback() })
}

// together runs f n times at once and returns the errors.
func together(n int, f func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = f(i)
		})
	}
	close(start)
	wg.Wait()
	return errs
}

// Forecasts for the track record are kept without a report, and never beside
// one already made from the same day's prices.
func TestSavePredictionsOncePerDay(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	rep := func(day string, pUp float64) *engine.Report {
		return &engine.Report{Symbol: "SPY", AsOf: day, GeneratedAt: time.Now().UTC(), Method: engine.Method, Horizons: []engine.HorizonForecast{
			{Key: "1d", Bars: 1, TargetDate: "2024-01-09", Available: true, PUp: pUp, Signal: "HOLD", Status: "weak", Size: &engine.SizeView{Usual: 0.01, PBigger: 0.6, Base: 0.5, Tested: true}}}}
	}
	for _, r := range []*engine.Report{rep("2024-01-02", 0.6), rep("2024-01-02", 0.9), rep("2024-01-03", 0.7)} {
		if err := st.SavePredictions(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	open, err := st.OpenPredictions(ctx, 10)
	if err != nil || len(open) != 2 {
		t.Fatalf("open: %+v %v", open, err)
	}
	p := open[1]
	if p.PUp != 0.6 || p.ReportID != 0 || p.Method != engine.Method || p.PBigger == nil || *p.PBigger != 0.6 || !*p.SizeTested {
		t.Errorf("first forecast of the day: %+v", p)
	}
	if ok, err := st.ForecastFrom(ctx, "SPY", "2024-01-03"); err != nil || !ok {
		t.Errorf("forecast from the 3rd: %v %v", ok, err)
	}
	if ok, _ := st.ForecastFrom(ctx, "SPY", "2024-01-04"); ok {
		t.Error("no forecast was made from the 4th")
	}
	if _, err := st.LatestReport(ctx, "SPY"); !errors.Is(err, ErrNotFound) {
		t.Errorf("there should be no report: %v", err)
	}
}
