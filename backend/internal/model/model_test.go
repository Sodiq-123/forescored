package model

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
)

// synth builds a price series whose daily returns follow
// r_t = phi * r_{t-1} + sigma * e_t. phi = 0 is a pure random walk.
func synth(n int, phi float64, seed uint64) *market.Series {
	rng := rand.New(rand.NewPCG(seed, seed*7+1))
	s := &market.Series{Meta: market.Meta{Symbol: "SYN", Class: market.ClassEquity}}
	price, prev := 100.0, 0.0
	d := time.Date(1995, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		r := phi*prev + 0.012*rng.NormFloat64()
		prev = r
		o := price
		price *= math.Exp(r)
		hi := math.Max(o, price) * (1 + 0.004*math.Abs(rng.NormFloat64()))
		lo := math.Min(o, price) * (1 - 0.004*math.Abs(rng.NormFloat64()))
		s.Bars = append(s.Bars, market.Bar{Date: d.Format("2006-01-02"), Open: o, High: hi, Low: lo, Close: price, Volume: 1e6 * (1 + rng.Float64())})
		d = d.AddDate(0, 0, 1)
		for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, 1)
		}
	}
	return s
}

func TestLogisticRecoversSignal(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	var Z [][]float64
	var y []float64
	for i := 0; i < 4000; i++ {
		x := []float64{rng.NormFloat64(), rng.NormFloat64()}
		p := sigmoid(1.5*x[0] - 0.0*x[1])
		yi := 0.0
		if rng.Float64() < p {
			yi = 1
		}
		Z, y = append(Z, x), append(y, yi)
	}
	m, err := FitLogistic(Z, y, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(m.W[0]-1.5) > 0.2 || math.Abs(m.W[1]) > 0.15 {
		t.Fatalf("bad coefficients %v", m.W)
	}
}

// On a pure random walk there is nothing to predict. The validation must
// not report a statistically significant edge — if it did, every "edge" it
// reports on real data would be suspect.
func TestNoFalseEdgeOnRandomWalk(t *testing.T) {
	falsePositives := 0
	for seed := uint64(1); seed <= 4; seed++ {
		m := features.Build(features.Inputs{Asset: synth(3500, 0, seed)})
		res, err := Run(m, 1, 252, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		e := res.Validation.Ensemble
		t.Logf("seed %d: acc=%.3f base=%.3f bss=%.4f auc=%.3f p=%.3f", seed, e.Accuracy, e.BaseAccuracy, e.BrierSkill, e.AUC, e.PValue)
		if e.BrierSkill > 0.005 && e.PValue < 0.01 {
			falsePositives++
		}
	}
	if falsePositives > 0 {
		t.Fatalf("model claimed a significant edge on %d random walks", falsePositives)
	}
}

// With genuine short-term mean reversion planted, the validation must find it.
func TestFindsRealSignal(t *testing.T) {
	m := features.Build(features.Inputs{Asset: synth(3500, -0.25, 9)})
	res, err := Run(m, 1, 252, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	e := res.Validation.Ensemble
	t.Logf("acc=%.3f bss=%.4f auc=%.3f p=%.4f", e.Accuracy, e.BrierSkill, e.AUC, e.PValue)
	if e.AUC < 0.56 || e.BrierSkill <= 0 || e.PValue > 0.01 {
		t.Fatalf("failed to detect planted signal: %+v", e)
	}
	if res.Live == nil || res.Live.PCalibrated <= 0 || res.Live.PCalibrated >= 1 {
		t.Fatalf("bad live forecast: %+v", res.Live)
	}
}

func TestPurgedTrainingRows(t *testing.T) {
	ds := &Dataset{Idx: make([]int, 100)}
	for i := range ds.Idx {
		ds.Idx[i] = i + 300
	}
	rows := trainRows(ds, 50, 5, 1000)
	if last := ds.Idx[rows[len(rows)-1]]; last+5 > ds.Idx[50] {
		t.Fatalf("training label window overlaps test bar: %d+5 > %d", last, ds.Idx[50])
	}
}

// A short, overlapping test span can be all "up"; that is not proof that the
// next one is certain.
func TestPlattNeverCertainFromOneClass(t *testing.T) {
	preds, y := make([]float64, 60), make([]float64, 60)
	for i := range preds {
		preds[i], y[i] = 0.55+0.001*float64(i), 1
	}
	if p := FitPlatt(preds, y, 60).Apply(0.6); math.Abs(p-0.6) > 1e-9 {
		t.Errorf("all-up history: 0.60 calibrated to %.4f, want it unchanged", p)
	}
}

func TestAUCTies(t *testing.T) {
	// Pairs: 0.5>0.2 win, 0.5=0.5 half, 0.9 beats both.
	if got := AUC([]float64{0.2, 0.5, 0.5, 0.9}, []float64{0, 0, 1, 1}); got != 3.5/4 {
		t.Errorf("AUC = %v, want 0.875", got)
	}
}

// A model with no skill must look significant about as often as the p-value
// says, even when year-long outcomes overlap almost completely.
func TestPValueHoldsWithOverlappingOutcomes(t *testing.T) {
	for _, c := range []struct{ n, h int }{{3000, 1}, {3000, 21}, {7000, 252}} {
		const runs = 200
		lucky := 0
		for seed := range uint64(runs) {
			rng := rand.New(rand.NewPCG(seed, uint64(c.h)))
			price := make([]float64, c.n+c.h)
			for i := 1; i < len(price); i++ {
				price[i] = price[i-1] + rng.NormFloat64()
			}
			p, y, base, at := make([]float64, c.n), make([]float64, c.n), make([]float64, c.n), make([]int, c.n)
			lean := 0.0
			for i := range p {
				lean = 0.95*lean + rng.NormFloat64()
				p[i], base[i], at[i] = 0.5+0.01*lean, 0.55, i
				if price[i+c.h] > price[i] {
					y[i] = 1
				}
			}
			if pairedP(p, y, base, at, c.h) < 0.10 {
				lucky++
			}
		}
		if share := float64(lucky) / runs; share > 0.17 || share < 0.04 {
			t.Errorf("horizon %d: %.0f%% of skill-free models reach p < 0.10", c.h, 100*share)
		}
	}
}

func TestPairedPValue(t *testing.T) {
	// 1,000 days on which the outcome alternates and the baseline says "up".
	// The model says "down" on the given days.
	score := func(horizon, copies int, down ...int) float64 {
		var p, y, base []float64
		var at []int
		says := map[int]float64{}
		for _, d := range down {
			says[d] = 0.4
		}
		for i := range 1000 {
			for range copies {
				v := 0.6
				if s, ok := says[i]; ok {
					v = s
				}
				p, y, base, at = append(p, v), append(y, float64(i%2)), append(base, 0.6), append(at, i)
			}
		}
		return pairedP(p, y, base, at, horizon)
	}
	if got := score(1, 1); got != 0.5 {
		t.Errorf("a model identical to the baseline: p = %v, want 0.5", got)
	}
	if got := score(1, 1, 100, 300, 500); got < 0.1 { // three lucky coin flips: 1 in 8
		t.Errorf("right on all of only 3 disagreements: p = %.3f", got)
	}
	if got := score(1, 1, 101, 301, 501); got < 0.8 {
		t.Errorf("wrong on every disagreement: p = %.3f", got)
	}
	// 80 assets on one day are one day.
	if one, many := score(1, 1, 100, 300, 500, 700), score(1, 80, 100, 300, 500, 700); math.Abs(one-many) > 1e-9 {
		t.Errorf("copies of the same forecast changed p from %.4f to %.4f", one, many)
	}
	// Four disagreements within one horizon are one piece of evidence.
	if got := score(100, 1, 200, 202, 204, 206); got < 0.5 {
		t.Errorf("one overlapping period: p = %.3f, want 0.5", got)
	}
	// Against exact values of the t distribution.
	for _, c := range []struct{ t, df, want float64 }{{6.314, 1, 0.05}, {1.812, 10, 0.05}, {2.764, 10, 0.01}, {-1.812, 10, 0.95}} {
		if got := tUpper(c.t, c.df); math.Abs(got-c.want) > 0.01 {
			t.Errorf("t = %v with %v degrees of freedom: %.4f, want %.4f", c.t, c.df, got, c.want)
		}
	}
}

// Thousands of overlapping forecasts can still cover only a few separate
// periods, which is too little to calibrate on.
func TestPlattNeedsIndependentPeriods(t *testing.T) {
	var preds, y []float64
	for i := range 4000 {
		preds, y = append(preds, 0.7), append(y, float64(i%2))
	}
	if c := FitPlatt(preds, y, MinPeriods-1); c.Fitted || math.Abs(c.Apply(0.7)-0.7) > 1e-9 {
		t.Errorf("calibrated on %d periods: %+v", MinPeriods-1, c)
	}
	if c := FitPlatt(preds, y, MinPeriods); !c.Fitted || math.Abs(c.Apply(0.7)-0.5) > 0.01 {
		t.Errorf("70%% forecasts that came true half the time became %.3f", c.Apply(0.7))
	}
}
