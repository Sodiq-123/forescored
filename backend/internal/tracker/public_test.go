package tracker

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func TestRightAgreesWithStats(t *testing.T) {
	for _, sig := range []string{"STRONG BUY", "BUY", "SELL", "STRONG SELL", "HOLD", "NO EDGE", ""} {
		for _, pu := range []float64{0.4, 0.5, 0.6} {
			for _, r := range []float64{-0.1, 0, 0.1} {
				s := stats([]store.Prediction{{Signal: sig, PUp: pu, RealizedReturn: &r}}, func(p store.Prediction) float64 { return p.PUp })
				if right(sig, pu, r) != (s.HitRate == 1) {
					t.Errorf("%q p=%v r=%v: right %v, hit rate %v", sig, pu, r, right(sig, pu, r), s.HitRate)
				}
			}
		}
	}
	if !right("SELL", 0.6, -0.1) || right("BUY", 0.4, -0.1) || !right("NO EDGE", 0.4, -0.1) {
		t.Error("the signal decides; without one, the probability does")
	}
}

func TestPublicRecord(t *testing.T) {
	ctx := context.Background()
	st := store.OpenTest(t)
	tr := &Tracker{Store: st}
	empty, err := (&Tracker{Store: st}).Public(ctx)
	if err != nil || empty.Since != "" || empty.LastScored != "" || empty.Recent == nil || empty.ByHorizon == nil {
		t.Fatalf("nothing scored yet: %+v %v", empty, err)
	}

	made := time.Date(2024, 1, 2, 22, 0, 0, 0, time.UTC)
	sym := "SPY"
	save := func(day int, at time.Time, key, target, signal, status string, pUp float64) {
		t.Helper()
		if err := st.SaveReport(ctx, &engine.Report{OnClose: true, Symbol: sym, AsOf: made.AddDate(0, 0, day).Format(time.DateOnly), GeneratedAt: at, Price: 123.45,
			Horizons: []engine.HorizonForecast{{Key: key, Bars: 1, TargetDate: target, Available: true, PUp: pUp, Signal: signal, Status: status}}}); err != nil {
			t.Fatal(err)
		}
	}
	save(0, made, "1w", "2024-01-09", "SELL", "validated", 0.4)
	save(0, made.Add(time.Hour), "1w", "2024-01-09", "BUY", "validated", 0.9) // a rerun: doesn't count
	for d := range 35 {
		at := made.AddDate(0, 0, d)
		save(d, at, "1d", at.AddDate(0, 0, 1).Format(time.DateOnly), "NO EDGE", "no_edge", 0.55)
	}
	save(0, made, "1m", "2099-01-01", "BUY", "validated", 0.6) // still open
	sym = "IREN"                                               // one member's own pick: scored and open, but never public
	save(0, made, "1w", "2024-01-09", "BUY", "validated", 0.6)
	save(0, made, "1m", "2099-01-01", "BUY", "validated", 0.6)
	due, err := st.DuePredictions(ctx, "2024-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range due {
		if err := st.ResolvePrediction(ctx, p.ID, p.TargetDate, -0.02); err != nil {
			t.Fatal(err)
		}
	}

	// Everyone at once shares one computation.
	recs := make([]*PublicRecord, 8)
	var wg sync.WaitGroup
	for i := range recs {
		wg.Go(func() { recs[i], _ = tr.Public(ctx) })
	}
	wg.Wait()
	rec := recs[0]
	for _, r := range recs {
		if r == nil || r != rec {
			t.Fatal("computed more than once")
		}
	}
	if rec.Total != 36 || rec.Open != 1 || rec.NoEdge != 35 || rec.Overall.N != 36 || rec.ByHorizon["1w"].N != 1 {
		t.Errorf("counts: %+v", rec)
	}
	if rec.Since != "2024-01-02" || rec.LastScored != "2024-02-06" {
		t.Errorf("since %s, last scored %s", rec.Since, rec.LastScored)
	}
	if len(rec.Recent) != publicRecent || len(rec.Scored) != 36 || rec.Recent[0].ScoredOn != rec.LastScored {
		t.Errorf("recent %d, scored %d, first %+v", len(rec.Recent), len(rec.Scored), rec.Recent[0])
	}
	if full, err := tr.Summary(ctx); err != nil || full.Total != 37 || full.Open != 2 {
		t.Errorf("the record in the app covers everything: %+v %v", full, err)
	}
	hits := 0
	for i, f := range rec.Scored {
		if f.Symbol != "SPY" {
			t.Errorf("%s is not on the public list", f.Symbol)
		}
		if i > 0 && f.ScoredOn > rec.Scored[i-1].ScoredOn {
			t.Errorf("not newest scored first at %d", i)
		}
		if f.Horizon == "1w" && (f.Signal != "SELL" || !f.Right || f.MadeOn != "2024-01-02" || f.Return != -0.02) {
			t.Errorf("the first forecast of the day, a SELL that fell: %+v", f)
		}
		if f.Right {
			hits++
		}
	}
	if got := float64(hits) / 36; got != rec.Overall.HitRate {
		t.Errorf("the rows say %v right, the total %v", got, rec.Overall.HitRate)
	}

	// Once the minute is up it is computed again.
	tr.public.at = time.Now().Add(-publicTTL)
	if again, err := tr.Public(ctx); err != nil || again == rec {
		t.Errorf("stale record kept: %v", err)
	}
}

// One reader leaving must not fail the others waiting on the same record.
func TestPublicSurvivesACallerLeaving(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Tracker{Store: store.OpenTest(t)}).Public(ctx); err != nil {
		t.Error(err)
	}
}
