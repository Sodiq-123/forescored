package engine

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

func good(p float64) Test {
	return Test{Symbol: "AAA", Horizon: "1d", Skill: 0.01, AUC: 0.55, P: p, Periods: 500}
}

func among(t Test, others int) []Test {
	all := []Test{t}
	for i := range others {
		o := good((float64(i) + 0.5) / float64(others))
		o.Symbol = fmt.Sprint("X", i)
		all = append(all, o)
	}
	return all
}

func never(Test) string { return "" }

// A result that would pass on its own is weak evidence once the others count.
func TestATestIsJudgedAmongAllTheOthers(t *testing.T) {
	for _, c := range []struct {
		p    float64
		want string
	}{{0.0001, "validated"}, {0.005, "weak"}, {0.08, "weak"}, {0.3, "no_edge"}} {
		s := JudgeFamily(among(good(c.p), 300), never)[0]
		if s.Status != c.want || s.Family != 301 {
			t.Errorf("p=%v among 301 tests: %+v, want %s", c.p, s, c.want)
		}
		if alone := JudgeAlone(good(c.p), 301); alone.Q < s.Q-1e-12 {
			t.Errorf("p=%v: judged alone it is q=%.3f, more lenient than q=%.3f with the family known", c.p, alone.Q, s.Q)
		}
	}
	few := good(0.00001)
	few.Periods = 19
	if s := JudgeFamily(among(few, 10), never)[0]; s.Status != "no_edge" || s.Family != 10 {
		t.Errorf("19 separate periods can't prove anything, nor count: %+v", s)
	}
}

// Evidence drifting a little either side of the line must not flip the badge.
func TestAStatusOutlastsNoise(t *testing.T) {
	flips := func(remember bool) int {
		rng := rand.New(rand.NewPCG(1, 2))
		was, n := "", 0
		for day := range 250 {
			lookup := never
			if remember {
				lookup = func(Test) string { return was }
			}
			x := good(0.10 / 301 * math.Exp(0.25*rng.NormFloat64()))
			if s := JudgeFamily(among(x, 300), lookup)[0]; s.Status != was {
				if was = s.Status; day > 0 {
					n++
				}
			}
		}
		return n
	}
	if loose, steady := flips(false), flips(true); loose < 50 || steady > 1 {
		t.Errorf("the status changed %d times in a year, and %d times without the second line", steady, loose)
	}
	gone := good(0.4)
	if s := JudgeFamily(among(gone, 300), func(Test) string { return "validated" })[0]; s.Status != "no_edge" {
		t.Errorf("evidence that has clearly gone still counts: %+v", s)
	}
}
