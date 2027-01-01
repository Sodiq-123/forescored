package tracker

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// live makes n weekdays of forecasts for some assets. up says whether asset a
// rose over the stretch that starts on day i.
func live(assets, n, bars int, horizon string, p float64, up func(a, i int) bool) []store.Prediction {
	date := func(i int) string { return time.Date(2027, 1, 4+i/5*7+i%5, 0, 0, 0, 0, time.UTC).Format(time.DateOnly) }
	base := 0.55
	var out []store.Prediction
	for a := range assets {
		for i := range n {
			r, exit := -0.01, date(i+bars)
			if up(a, i) {
				r = 0.01
			}
			out = append(out, store.Prediction{Symbol: fmt.Sprint("S", a), Class: "equity", Horizon: horizon, Bars: bars, AsOf: date(i), CreatedAt: date(i) + "T22:00:00Z",
				PUp: p, RealizedReturn: &r, ExitDate: &exit, BaseRate: &base, Method: engine.Method})
		}
	}
	return out
}

func TestDrift(t *testing.T) {
	// Confident of a rise while the asset fell 80% of days.
	fell := func(_, i int) bool { return i%10 < 2 }
	bad, _ := computeDrift(live(1, 120, 1, "1d", 0.75, fell))
	if d := bad["S0|1d"]; d == nil || d.N != 120 || d.Periods != 120 || d.Group != "" {
		t.Fatalf("one asset a day ahead: %+v", d)
	}
	if d := bad["stocks and funds|1d"]; d == nil || d.Group != "stocks and funds" {
		t.Errorf("its class: %+v", d)
	}
	// Confident and right most of the time.
	if good, _ := computeDrift(live(1, 120, 1, "1d", 0.65, func(_, i int) bool { return i%10 < 7 })); len(good) != 0 {
		t.Errorf("unexpected drift %+v", good)
	}
	// A week and a month ahead are judged by class, and only over enough separate
	// weeks and months, however many forecasts there are.
	for _, c := range []struct {
		horizon    string
		bars, n    int
		assets     int
		switchedTo bool
	}{{"1w", 5, 60, 60, false}, {"1w", 5, 220, 60, true}, {"1m", 21, 220, 60, false}, {"1m", 21, 900, 60, true}, {"1y", 252, 900, 60, false}} {
		got, _ := computeDrift(live(c.assets, c.n, c.bars, c.horizon, 0.75, func(a, i int) bool { return (i/c.bars+a)%5 == 0 }))
		if (got["stocks and funds|"+c.horizon] != nil) != c.switchedTo {
			t.Errorf("%s ahead, %d days: %+v", c.horizon, c.n, got)
		}
		for k := range got {
			if strings.HasPrefix(k, "S") {
				t.Errorf("%s judged alone", k)
			}
		}
	}
}

// What an earlier method got wrong doesn't count against the one in use.
func TestDriftIgnoresEarlierMethods(t *testing.T) {
	ps := live(1, 120, 1, "1d", 0.75, func(_, i int) bool { return i%10 < 2 })
	for i := range ps {
		ps[i].Method = engine.Method - 1
	}
	if got, _ := computeDrift(ps); len(got) != 0 {
		t.Errorf("judged on method %d: %+v", engine.Method-1, got)
	}
}

func TestDriftOfAClassCoversItsAssets(t *testing.T) {
	tr := &Tracker{}
	tr.drift.m = map[string]*engine.Drift{"crypto|1w": {Group: "crypto", N: 5}, "AAPL|1d": {N: 7}}
	if d := tr.Drift("BTC-USD", "1w"); d == nil || d.Group != "crypto" {
		t.Errorf("a coin should take its class's: %+v", d)
	}
	if tr.Drift("AAPL", "1w") != nil || tr.Drift("BTC-USD", "1d") != nil || tr.Drift("AAPL", "1d") == nil {
		t.Error("wrong asset or horizon")
	}
	if rows := tr.Drifting(); len(rows) != 2 || rows[0].Symbol != "AAPL" || rows[1].Symbol != "" || rows[1].Group != "crypto" {
		t.Errorf("rows %+v", rows)
	}
}
