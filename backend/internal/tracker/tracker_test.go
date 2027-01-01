package tracker

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/store"
)

type fixed struct{ s *market.Series }

func (f fixed) Name() string                                          { return "fixed" }
func (f fixed) Fetch(context.Context, string) (*market.Series, error) { return f.s, nil }

func TestResolveAndSummarise(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := store.OpenTest(t)

	// A BUY made on 2024-01-02 for 2 bars; the price then rises 10%.
	ser := &market.Series{Meta: market.Meta{Symbol: "X"}, FetchedAt: time.Now(), Bars: []market.Bar{
		{Date: "2024-01-01", Close: 90}, {Date: "2024-01-02", Close: 100}, {Date: "2024-01-03", Close: 105}, {Date: "2024-01-04", Close: 110},
	}}
	rep := &engine.Report{OnClose: true, Symbol: "X", Class: "equity", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now(),
		Horizons: []engine.HorizonForecast{{Key: "2d", Bars: 2, TargetDate: "2024-01-04", Available: true, PUp: 0.6, PModel: 0.58, Signal: "BUY", Status: "validated"}}}
	if err := st.SaveReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	cache, _ := market.NewDiskCache(filepath.Join(dir, "c"))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tr := &Tracker{Store: st, Market: market.NewServiceWithProviders(cache, time.Hour, log, fixed{ser}), Log: log}
	n, err := tr.Resolve(ctx)
	if err != nil || n != 1 {
		t.Fatalf("resolve: n=%d err=%v", n, err)
	}
	rec, err := tr.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Overall.N != 1 || rec.Overall.HitRate != 1 || rec.Overall.AvgReturn < 0.099 || rec.Overall.AvgReturn > 0.101 {
		t.Fatalf("bad summary: %+v", rec.Overall)
	}
}

// openTracker saves a next-day forecast for X made on 2024-01-02 and returns
// a tracker reading prices from ser.
func openTracker(t *testing.T, ser *market.Series) *Tracker {
	t.Helper()
	st := store.OpenTest(t)
	rep := &engine.Report{OnClose: true, Symbol: "X", Class: "crypto", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now(),
		Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 0.6, PModel: 0.4, NewsShift: 0.2, Signal: "BUY", Status: "validated"}}}
	if err := st.SaveReport(context.Background(), rep); err != nil {
		t.Fatal(err)
	}
	cache, err := market.NewDiskCache(filepath.Join(t.TempDir(), "c"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Tracker{Store: st, Market: market.NewServiceWithProviders(cache, time.Hour, log, fixed{ser}), Log: log}
}

func TestResolveWaitsForTheClose(t *testing.T) {
	ctx := context.Background()
	ser := &market.Series{Meta: market.Meta{Symbol: "X", Timezone: "America/New_York"}, Bars: []market.Bar{
		{Date: "2024-01-02", Close: 100}, {Date: "2024-01-03", Close: 104}}}
	// 02:00 UTC on the 4th is still the evening of the 3rd in New York, so
	// for this exchange the day isn't over.
	ser.FetchedAt = time.Date(2024, 1, 4, 2, 0, 0, 0, time.UTC)
	tr := openTracker(t, ser)
	if n, err := tr.Resolve(ctx); err != nil || n != 0 {
		t.Fatalf("scored a day still in progress: n=%d err=%v", n, err)
	}
	// The day then closes lower, turning a hit into a miss.
	ser.Bars[1].Close = 95
	ser.FetchedAt = time.Date(2024, 1, 4, 12, 0, 0, 0, time.UTC)
	if n, err := tr.Resolve(ctx); err != nil || n != 1 {
		t.Fatalf("resolve after the close: n=%d err=%v", n, err)
	}
	rec, err := tr.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r := rec.Recent[0].RealizedReturn; r == nil || *r > -0.049 {
		t.Fatalf("should be scored on the final close (-5%%), got %v", r)
	}
	// The BUY came from the news shift; the model alone (40%) said down and was right.
	if rec.WithNews.HitRate != 0 || rec.ModelOnly.HitRate != 1 {
		t.Errorf("model without news should be judged on its own call: with %v, without %v", rec.WithNews.HitRate, rec.ModelOnly.HitRate)
	}
}

func TestSummaryCountsEveryOpenForecast(t *testing.T) {
	ctx := context.Background()
	st := store.OpenTest(t)
	rep := &engine.Report{OnClose: true, Symbol: "X", Class: "equity", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now()}
	for i := range pendingShown + 5 {
		rep.Horizons = append(rep.Horizons, engine.HorizonForecast{Key: fmt.Sprint(i), Bars: 1, TargetDate: "2099-01-01", Available: true, PUp: 0.5, PModel: 0.5, Signal: "HOLD", Status: "weak"})
	}
	if err := st.SaveReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	rec, err := (&Tracker{Store: st}).Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Open != pendingShown+5 || len(rec.Pending) != pendingShown {
		t.Errorf("open %d (want %d), listed %d", rec.Open, pendingShown+5, len(rec.Pending))
	}
}

func TestAvgReturnCountsOnlyCalls(t *testing.T) {
	up := 0.10
	ps := []store.Prediction{{Signal: "BUY", PUp: 0.6, RealizedReturn: &up}, {Signal: "NO EDGE", PUp: 0.5, RealizedReturn: &up}}
	if s := stats(ps, func(p store.Prediction) float64 { return p.PUp }); s.N != 2 || s.AvgReturn != 0.10 {
		t.Errorf("one BUY that made 10%% should average 10%%, got %+v", s)
	}
}

// Forecasts made by the current rules are scored apart from earlier ones, a
// probability without a tested model behind it is no call, and moves are
// judged against the asset's usual one whichever way they go.
func TestCurrentMethodIsScoredApart(t *testing.T) {
	ctx := context.Background()
	st := store.OpenTest(t)
	tested, untested := true, false
	size := func(p float64, ok bool) *engine.SizeView {
		return &engine.SizeView{Usual: 0.02, Limit: 0.04, PBig: p, Tested: ok, Record: &pooled.WarnRecord{Normal: 0.2}}
	}
	save := func(day string, method int, hs ...engine.HorizonForecast) {
		t.Helper()
		for i := range hs {
			hs[i].Bars, hs[i].TargetDate, hs[i].Available = 1, "2024-02-01", true
		}
		if err := st.SavePredictions(ctx, &engine.Report{OnClose: true, Symbol: "SPY", AsOf: day, GeneratedAt: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), Method: method, Horizons: hs}); err != nil {
			t.Fatal(err)
		}
	}
	save("2024-01-01", 0, engine.HorizonForecast{Key: "1d", PUp: 0.6, BaseRate: 0.5, Signal: "LEAN UP", Status: "weak"})
	save("2024-01-02", engine.Method,
		engine.HorizonForecast{Key: "1d", PUp: 0.6, BaseRate: 0.5, Signal: "BUY", Status: "validated", Size: size(0.65, tested)},
		engine.HorizonForecast{Key: "1w", PUp: 0.6, BaseRate: 0.5, Signal: "HOLD", Status: "weak", Size: size(0.25, tested)},
		engine.HorizonForecast{Key: "1m", PUp: 0.4, BaseRate: 0.5, Signal: "NO EDGE", Status: "no_edge", Size: size(0.9, untested)})
	due, err := st.DuePredictions(ctx, "2024-03-01")
	if err != nil || len(due) != 4 {
		t.Fatalf("due: %+v %v", due, err)
	}
	for _, p := range due {
		if err := st.ResolvePrediction(ctx, p.ID, "2024-02-01", -0.05); err != nil { // a big fall
			t.Fatal(err)
		}
	}
	rec, err := (&Tracker{Store: st}).Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c := rec.Current
	if rec.Total != 1 || rec.Overall.N != 1 || c.Total != 3 || c.Calls.N != 1 || c.NoCall.N != 2 || c.Calls.HitRate != 0 || c.NoCall.BaseBrier != 0.25 {
		t.Errorf("methods or calls mixed up: first %+v, current %+v", rec.Overall, c)
	}
	// The 1-day warning was right though the price fell; the 1-week forecast gave
	// no warning; the untested one doesn't count.
	hs := rec.Methods[0].Horizons
	if len(hs) != 3 || hs[0].Warned == nil || hs[0].Warned.Ours != 1 || hs[0].Warned.Guess != 0.2 || hs[0].SizeHit != nil || hs[1].Size == nil || hs[1].Warned != nil || hs[2].Size != nil {
		t.Errorf("size: %+v", hs)
	}
}

// With a day missing from a coin's prices, the next one isn't the result.
func TestCoinResultNeedsItsOwnDay(t *testing.T) {
	bar := func(d string, c float64) market.Bar { return market.Bar{Date: d, Close: c} }
	ser := &market.Series{FetchedAt: time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC), Bars: []market.Bar{bar("2026-12-01", 100), bar("2026-12-03", 90), bar("2026-12-04", 80)}}
	p := store.Prediction{Class: "crypto", AsOf: "2026-12-01", Bars: 1}
	if day, _, ok := outcome(ser, p); ok {
		t.Errorf("marked on %s", day)
	}
	p.Class = "equity" // a share may have had a holiday
	if day, _, ok := outcome(ser, p); !ok || day != "2026-12-03" {
		t.Errorf("a share: %s %v", day, ok)
	}
	ser.Bars = slices.Insert(ser.Bars, 1, bar("2026-12-02", 110))
	p.Class = "crypto"
	if day, r, ok := outcome(ser, p); !ok || day != "2026-12-02" || math.Abs(r-0.1) > 1e-9 {
		t.Errorf("once the day is there: %s %v %v", day, r, ok)
	}
}
