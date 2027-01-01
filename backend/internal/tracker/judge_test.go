package tracker

import (
	"testing"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func first(ps []store.Prediction) []store.Prediction {
	for i := range ps {
		ps[i].Method = 1
	}
	return ps
}

func TestVerdicts(t *testing.T) {
	even := func(a, i int) bool { return (i+a)%2 == 0 }
	often := func(a, i int) bool { return (i+a)%5 != 0 } // 80% of the time
	for _, c := range []struct {
		what    string
		ps      []store.Prediction
		verdict string
	}{
		{"few separate weeks", live(60, 40, 5, "1w", 0.8, often), Early},
		{"enough, and clearly better", live(60, 60, 1, "1d", 0.8, often), Better},
		{"enough, and no lead", live(60, 60, 1, "1d", 0.6, even), Level},
		{"replaced before it showed anything", first(live(60, 40, 5, "1w", 0.6, even)), Level},
	} {
		var got *HorizonRecord
		for _, m := range judge(c.ps, nil) {
			if len(m.Horizons) > 0 {
				got = &m.Horizons[0]
			}
		}
		if got == nil || got.Chances.Verdict != c.verdict {
			t.Errorf("%s: %+v, want %s", c.what, got, c.verdict)
			continue
		}
		if early := got.Chances.Verdict == Early; early != (got.Chances.MoreDays > 0) {
			t.Errorf("%s: %d more days", c.what, got.Chances.MoreDays)
		}
	}
}

// Each method is judged on its own forecasts only, and the one in use is listed
// before it has any.
func TestMethodsStayApart(t *testing.T) {
	up := func(int, int) bool { return true }
	a, b := live(2, 30, 1, "1d", 0.6, up), first(live(3, 30, 1, "1d", 0.4, up))
	ms := judge(append(a, b...), a[:4])
	if len(ms) != 2 || ms[0].Method != engine.Method || !ms[0].InUse || ms[1].Method != 1 || ms[1].InUse {
		t.Fatalf("%+v", ms)
	}
	if n, o := ms[0].Horizons[0].Chances.N, ms[0].Horizons[0].Open; n != 60 || o != 4 || ms[1].Horizons[0].Chances.N != 90 || ms[1].Horizons[0].Right.Ours != 0 {
		t.Errorf("mixed up: %+v and %+v", ms[0].Horizons[0], ms[1].Horizons[0])
	}
	if ms[0].Horizons[0].Right != nil {
		t.Error("forecasts without a call can't be right or wrong")
	}
	if none := judge(nil, nil); len(none) != 1 || !none[0].InUse || none[0].Since != "" {
		t.Errorf("%+v", none)
	}
}

func TestRangeIsScored(t *testing.T) {
	ps := live(20, 200, 1, "1d", 0.55, func(a, i int) bool { return (a+i)%5 != 0 })
	lo, hi := -0.005, 0.02 // the rises end inside, the falls outside: 80%
	for i := range ps {
		ps[i].P10, ps[i].P90 = &lo, &hi
	}
	if r := judge(ps, nil)[0].Horizons[0].Range; r.N != 4000 || r.Inside != 0.8 || r.Verdict != Holds {
		t.Errorf("%+v", r)
	}
	hi = 0.005 // now nothing does
	if r := judge(ps, nil)[0].Horizons[0].Range; r.Inside != 0 || r.Verdict != TooNarrow {
		t.Errorf("%+v", r)
	}
	if r := judge(ps[:10], nil)[0].Horizons[0].Range; r.Verdict != Early || r.MoreDays == 0 {
		t.Errorf("%+v", r)
	}
}

func TestCoverage(t *testing.T) {
	var days []store.ForecastDay
	add := func(day, sym string, made bool) {
		days = append(days, store.ForecastDay{Symbol: sym, Day: day, Made: made})
	}
	add("2027-01-08", "AAPL", true) // a Friday
	add("2027-01-08", "BTC-USD", true)
	add("2027-01-08", "SPY", false)
	add("2027-01-09", "BTC-USD", true) // coins trade at weekends
	add("2027-01-09", "ZZZ", false)    // not public
	c := coverage(days)
	if c.Since != "2027-01-08" || c.Current != 2 || len(c.Days) != 2 || c.Days[0] != (CoverageDay{"2027-01-08", 2, 3}) || c.Days[1] != (CoverageDay{"2027-01-09", 1, 1}) {
		t.Errorf("%+v", c)
	}
	add("2027-01-11", "SPY", true) // Apple has no Monday forecast yet
	if c := coverage(days); c.Current != 2 {
		t.Errorf("current %d, want Bitcoin and SPY", c.Current)
	}
}
