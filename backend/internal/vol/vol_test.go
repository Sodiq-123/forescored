package vol

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

// simulate makes prices whose swings cluster (garch) or don't.
func simulate(n int, garch bool, seed uint64) Bars {
	rng := rand.New(rand.NewPCG(seed, 1))
	b := Bars{Dates: make([]string, n), Open: make([]float64, n), High: make([]float64, n), Low: make([]float64, n), Close: make([]float64, n)}
	v, r, c := 0.0001, 0.0, 100.0 // 1% days
	for i := range n {
		if garch {
			v = 0.000002 + 0.10*r*r + 0.88*v
		}
		b.Open[i] = c
		r = math.Sqrt(v) * rng.NormFloat64()
		c *= math.Exp(r)
		b.Dates[i], b.Close[i], b.High[i], b.Low[i] = "2020-01-01", c, math.Max(b.Open[i], c), math.Min(b.Open[i], c)
	}
	return b
}

func TestForecastBeatsLastQuarterOnClusteredVolatility(t *testing.T) {
	b := simulate(6000, true, 7)
	for _, h := range []int{1, 5, 21} {
		r := RangeFor(b, h, 252, nil, InUse)
		if o := r.Outlook; o.Loss >= o.NaiveLoss {
			t.Errorf("h=%d: loss %.4f, against %.4f for the last 63 days", h, o.Loss, o.NaiveLoss)
		}
		if c := r.Record; math.Abs(c.Held-0.8) > 0.04 || c.TouchLow < c.Below || h > 1 && c.TouchLow == c.Below {
			t.Errorf("h=%d: held %.3f, ended below %.3f, touched %.3f", h, c.Held, c.Below, c.TouchLow)
		}
	}
	if o := RangeFor(simulate(6000, false, 3), 5, 252, nil, InUse).Outlook; math.Abs(o.Daily-0.01) > 0.0015 {
		t.Errorf("steady 1%% days forecast as %.4f", o.Daily)
	}
}

// The range shown today must be the very thing the record is about: what the
// walk gave for a day must be what the app would have shown on that day.
func TestTheRangeShownIsTheOneTested(t *testing.T) {
	b := simulate(3000, true, 5)
	reacts := []Reaction{}
	for i := 60; i < 3000; i += 63 {
		reacts = append(reacts, Reaction{i - 1, i})
	}
	_, days := Walk(b, 21, 252, reacts, InUse)
	reports := 0
	for _, d := range days {
		if d.T%97 != 0 && d.T != 2999 {
			continue
		}
		n := d.T + 1
		then := Bars{b.Dates[:n], b.Open[:n], b.High[:n], b.Low[:n], b.Close[:n]}
		r := RangeFor(then, 21, 252, reacts, InUse)
		if math.Abs(r.Quantiles["p10"]-d.Lo) > 1e-12 || math.Abs(r.Quantiles["p90"]-d.Hi) > 1e-12 || (r.Widened > 1) != d.Report {
			t.Fatalf("bar %d: shown %.4f to %.4f (×%.2f), tested %.4f to %.4f (report %v)", d.T, r.Quantiles["p10"], r.Quantiles["p90"], r.Widened, d.Lo, d.Hi, d.Report)
		}
		if d.Report {
			reports++
			if d.T > 1500 && r.Reports == nil || r.Reports != nil && r.Reports.N > r.Record.N {
				t.Errorf("bar %d: no record for days with a report", d.T)
			}
		}
	}
	if reports == 0 {
		t.Fatal("no day with a report was checked")
	}
}

// Prices that turn wilder than the forecast expects must push the edges out.
func TestEdgesMoveAfterMisses(t *testing.T) {
	tail := 0.10
	for range 50 {
		tail = nudge(tail, true, 1)
	}
	if tail != 0.01 {
		t.Errorf("after 50 misses in a row the edge aims at %.3f", tail)
	}
	for range 9 {
		tail = nudge(tail, false, 1)
	}
	if tail = nudge(tail, true, 1); math.Abs(tail-0.01) > 1e-9 {
		t.Errorf("one miss in ten should leave the edge where it was, at 0.01: %.4f", tail)
	}
	last := math.Inf(-1)
	for _, p := range []float64{0.05, 0.10, 0.25, 0.50, 0.75, 0.90, 0.95} {
		if s := shift(p, 0.25, 0.01); s <= last {
			t.Errorf("the %.0fth percentile crossed the one below it", 100*p)
		} else {
			last = s
		}
	}
}

func TestStopsFillWorseAfterAGap(t *testing.T) {
	b := Bars{Dates: []string{"a", "b", "c"}, Close: []float64{100, 80, 95}, Open: []float64{100, 85, 85}, High: []float64{100, 90, 95}, Low: []float64{100, 78, 85}}
	day := Day{T: 0, Lo: math.Log(0.9), Hi: math.Log(1.1), Known: true, Return: math.Log(0.95)}
	want := Record{N: 1, Separate: 1, Held: 1, From: "a", To: "c", TouchLow: 1, Slipped: 1}
	got := score(b, []Day{day}, 2, false)
	got.HeldLow, got.HeldHigh = 0, 0
	if !reflect.DeepEqual(got, want) {
		t.Errorf("it ended inside, after opening at 85 with the edge at 90: %+v", got)
	}
}

func TestShortHistory(t *testing.T) {
	if RangeFor(simulate(500, true, 1), 5, 252, nil, InUse) != nil {
		t.Error("expected no range from two years of prices")
	}
}

// Past reactions were counted at their average, and ranges with a report inside
// held too seldom at every distance.
func TestReportsCountForMoreThanTheirAverage(t *testing.T) {
	b := simulate(2500, true, 9)
	reacts := []Reaction{}
	for i := 60; i < 2500; i += 63 {
		reacts = append(reacts, Reaction{i - 1, i})
	}
	plain := InUse
	plain.Extra = false
	for h, wider := range map[int]bool{1: true, 5: true, 21: true} {
		_, now := Walk(b, h, 252, reacts, InUse)
		_, before := Walk(b, h, 252, reacts, plain)
		sum := func(days []Day, report bool) (s float64) {
			for _, d := range days {
				if d.Report == report {
					s += d.Hi - d.Lo
				}
			}
			return s
		}
		if got := sum(now, true) > sum(before, true)*1.0001; got != wider {
			t.Errorf("%d days ahead, wider with a report: %v, want %v", h, got, wider)
		}
	}
}

// The app warned of a rough day and then gave the range of an ordinary one.
func TestAWarningWidensTheRange(t *testing.T) {
	b := simulate(2500, true, 9)
	calm, r := RangeFor(b, 1, 252, nil, InUse), RangeFor(b, 1, 252, nil, InUse)
	r.Warn(0.5)
	by := math.Sqrt(1 + warnExtra*0.3)
	for k, q := range calm.Quantiles {
		if math.Abs(r.Quantiles[k]-by*q) > 1e-12 {
			t.Errorf("%s: %v, want %v times %v", k, r.Quantiles[k], by, q)
		}
	}
	if r.Gain <= calm.Gain || r.Loss <= calm.Loss || math.Abs(r.Sigma-by*calm.Sigma) > 1e-12 {
		t.Errorf("what is read off the range didn't follow: %+v, was %+v", r, calm)
	}
	wide := *r
	if r.Warn(0.5); r.Sigma != wide.Sigma {
		t.Error("widened twice for one warning")
	}
	report := RangeFor(b, 1, 252, nil, InUse)
	report.Widened = 1.5
	if report.Warn(0.5); report.Sigma != calm.Sigma {
		t.Error("a report has widened it already")
	}
}
