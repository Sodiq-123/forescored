package evidence

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// A panel of assets forecast every trading day, scored against their base rate.
// Outcomes share a common factor (assets move together) and overlap in time.
type panel struct {
	assets, bars, days int
	together           float64 // share of each asset's daily variance that is common
	off                float64 // typical distance of the forecast from the base rate
	worth              float64 // where the truth lies: 0 at the base rate, 1 at the forecast, 0.5 equally far from both
	breaks             int     // from this day on worth is 0; 0 for never
}

func (p panel) span() int { return map[int]int{1: 1, 5: 7, 21: 30}[p.bars] }

// losses gives each forecast's error score minus the base rate's: above zero, the
// base rate did better.
func (p panel) losses(rng *rand.Rand) []Point {
	date := func(i int) time.Time { return time.Date(2020, 1, 6+i/5*7+i%5, 0, 0, 0, 0, time.UTC) }
	common := make([]float64, p.days+p.bars)
	for i := range common {
		common[i] = rng.NormFloat64()
	}
	shared := make([]float64, p.days) // half of what moves the forecasts is common to them all
	ar := func(out []float64) {
		out[0] = rng.NormFloat64()
		for i := 1; i < len(out); i++ {
			out[i] = 0.95*out[i-1] + math.Sqrt(1-0.95*0.95)*rng.NormFloat64()
		}
	}
	ar(shared)
	ps := make([]Point, 0, p.assets*p.days)
	own, r := make([]float64, p.days), make([]float64, p.days+p.bars)
	const base = 0.53
	for range p.assets {
		ar(own)
		for i := range r {
			r[i] = math.Sqrt(p.together)*common[i] + math.Sqrt(1-p.together)*rng.NormFloat64()
		}
		var z float64
		for i := range p.bars {
			z += r[i]
		}
		for i := range p.days {
			said := min(0.95, max(0.05, base+p.off*(shared[i]+own[i])/math.Sqrt2))
			truth := base + p.worth*(said-base)
			if p.breaks > 0 && i >= p.breaks {
				truth = base
			}
			y := 0.0
			if 0.5*math.Erfc(-z/math.Sqrt(float64(p.bars))/math.Sqrt2) < truth {
				y = 1
			}
			ps = append(ps, Point{date(i), date(i + p.bars), (said-y)*(said-y) - (base-y)*(base-y)})
			z += r[i+p.bars] - r[i]
		}
	}
	return ps
}

// watch looks at the record every few days, as the page and the drift monitor do,
// and gives the first day the range leaves zero upwards or downwards; -1 if never.
func (p panel) watch(ps []Point, alpha float64, window int) (up, down int) {
	up, down = -1, -1
	days := make([]day, p.days)
	for i, pt := range ps {
		d := &days[i%p.days]
		d.at = int(pt.From.Unix() / 86400)
		d.n++
		d.x += pt.X
	}
	for d := max(20, p.bars); d <= p.days; d += 5 {
		from := 0
		if window > 0 {
			from = max(0, d-window)
		}
		to := max(from, d-p.bars) // forecasts scored by day d
		n := (to - from + p.bars - 1) / p.bars
		if n < MinPeriods {
			continue
		}
		e := estimate(days[from:to], n, p.span(), alpha)
		if up < 0 && e.Low > 0 {
			up = d
		}
		if down < 0 && e.High < 0 {
			down = d
		}
	}
	return up, down
}

func run(p panel, alpha float64, window, sims int) (up, down float64, when []int) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := range 3 {
		wg.Go(func() {
			for i := w; i < sims; i += 3 {
				rng := rand.New(rand.NewPCG(uint64(i), 7))
				u, d := p.watch(p.losses(rng), alpha, window)
				mu.Lock()
				if u >= 0 {
					up++
					when = append(when, u)
				}
				if d >= 0 {
					down++
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return up / float64(sims), down / float64(sims), when
}

// Forecasts exactly as good as the base rate must not be called better or worse,
// even when somebody looks every week for years.
func TestLuckIsNotCalledSkill(t *testing.T) {
	for _, p := range []panel{
		{assets: 60, bars: 1, days: 750, together: 0.35, off: 0.05, worth: 0.5},
		{assets: 60, bars: 5, days: 750, together: 0.35, off: 0.05, worth: 0.5},
		{assets: 1, bars: 1, days: 750, off: 0.05, worth: 0.5},
	} {
		if up, down, _ := run(p, 0.05, 0, 90); up+down > 0.09 {
			t.Errorf("%+v: called worse in %.0f%% and better in %.0f%% of runs", p, 100*up, 100*down)
		}
	}
}

func TestRealDifferencesAreFound(t *testing.T) {
	p := panel{assets: 60, bars: 1, days: 750, together: 0.35, off: 0.15, worth: 0} // confident and useless
	if up, _, _ := run(p, 0.05, 0, 30); up < 0.9 {
		t.Errorf("found in %.0f%% of runs", 100*up)
	}
}

func TestPeriodsDontOverlap(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	var ps []Point
	for d := 1; d <= 15; d++ {
		for range 50 { // assets
			ps = append(ps, Point{day(d), day(d + 7), 1})
		}
	}
	if e := Mean(ps, 7, 0.05); e.N != 750 || e.Days != 15 || e.Periods != 3 || e.Mean != 1 {
		t.Errorf("%+v", e)
	}
	if e := Mean(nil, 7, 0.05); e.Periods != 0 || e.N != 0 {
		t.Errorf("empty: %+v", e)
	}
}

// The rates quoted in DECISIONS.md: SIMULATE=1 go test -run Rates -v ./internal/evidence
func TestRates(t *testing.T) {
	if os.Getenv("SIMULATE") == "" {
		t.Skip("set SIMULATE=1")
	}
	const year, sims = 250, 600
	for _, h := range []struct{ bars, assets, window int }{{1, 1, 2 * year}, {1, 16, 2 * year}, {1, 64, 2 * year}, {5, 16, 3 * year}, {5, 64, 3 * year}, {21, 16, 5 * year}, {21, 64, 5 * year}} {
		alpha := 0.05
		if h.assets == 1 {
			alpha = 0.01
		}
		for _, c := range []struct {
			what       string
			off, worth float64
			breaks     int
		}{
			{"as good as the base rate", 0.05, 0.5, 0}, {"as good as the base rate", 0.15, 0.5, 0},
			{"useless, 2 points off", 0.02, 0, 0}, {"useless, 5 points off", 0.05, 0, 0}, {"useless, 10 points off", 0.10, 0, 0}, {"useless, 15 points off", 0.15, 0, 0},
			{"right for 2 years, then useless, 10 points off", 0.10, 1, 2 * year},
		} {
			for _, window := range []int{0, h.window} {
				p := panel{h.assets, h.bars, 8 * year, 0.35, c.off, c.worth, c.breaks}
				if h.assets == 16 {
					p.together = 0.6 // coins
				}
				up, down, when := run(p, alpha, window, sims)
				slices.Sort(when)
				typical := "never in most runs"
				if len(when)*2 > sims {
					typical = fmt.Sprintf("typically after %.1f years", float64(when[sims/2]-c.breaks)/year)
				}
				t.Logf("%2d bars, %2d assets, window %4d, %s: worse %.1f%%, better %.1f%% in 8 years; %s", h.bars, h.assets, window, c.what, 100*up, 100*down, typical)
			}
		}
	}
}

// Even far below MinPeriods, where nothing is judged, the range drawn must
// usually hold the truth.
func TestRangeWithFewPeriods(t *testing.T) {
	for _, c := range []struct{ bars, days int }{{5, 15}, {5, 30}, {21, 60}, {21, 120}, {1, 6}} {
		missed, sims := 0, 1000
		for i := range sims {
			ps := panel{assets: 20, bars: c.bars, days: c.days, together: 0.4, off: 0.05, worth: 0.5}
			if e := Mean(ps.losses(rand.New(rand.NewPCG(uint64(i), 3))), ps.span(), 0.05); e.Low > 0 || e.High < 0 {
				missed++
			}
		}
		if missed > sims/20 {
			t.Errorf("%d bars over %d days: missed in %d of %d", c.bars, c.days, missed, sims)
		}
	}
}
