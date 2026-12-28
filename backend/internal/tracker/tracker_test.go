package tracker

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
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
	rep := &engine.Report{Symbol: "X", Class: "equity", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now(),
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
	rep := &engine.Report{Symbol: "X", Class: "crypto", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now(),
		Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 0.6, PModel: 0.4, Signal: "BUY", Status: "validated"}}}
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
	rep := &engine.Report{Symbol: "X", Class: "equity", AsOf: "2024-01-02", Price: 100, GeneratedAt: time.Now()}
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
