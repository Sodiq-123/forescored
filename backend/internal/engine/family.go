package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/sodiq/financial-market/backend/internal/model"
)

// Test is the walk-forward test of whether a model beats guessing at the
// direction of one asset over one horizon.
type Test struct {
	Symbol, Horizon string
	AsOf            string // last price it used
	Skill           float64
	AUC             float64
	P               float64 // chance of doing this much better by luck
	Periods         int     // separate stretches tested on
}

func testOf(symbol, horizon, asOf string, v model.Validation) Test {
	e := v.Ensemble
	return Test{Symbol: symbol, Horizon: horizon, AsOf: asOf, Skill: e.BrierSkill, AUC: e.AUC, P: e.PValue, Periods: e.NEffective}
}

// Countable reports whether a test has enough separate periods to judge. One
// that hasn't can never pass, so it isn't counted among the tests run either.
func (t Test) Countable() bool { return t.Periods >= model.MinPeriods }

// Standing is how a test stands once all the others are counted.
type Standing struct {
	Status string  `json:"status"` // validated | weak | no_edge
	Q      float64 `json:"q"`      // expected share of flukes among the tests that did at least this well; 1 when not countable
	Family int     `json:"family"` // tests counted
}

// Judge keeps the tests of every asset of the public record, and says where
// each asset stands among them (see package standing).
type Judge interface {
	// Standing judges a test against that family, and against itself too when
	// it isn't part of it. It holds until the family is judged again.
	Standing(t Test) Standing
	// Record keeps the results of an analysis for the next judging.
	Record(tests []Test)
	// Size is how many tests the family has.
	Size() int
}

// With 400 tests, dozens look good by luck alone, so a test is judged by the
// false discovery rate over the whole family (Benjamini and Hochberg): of the
// tests called proven, at most one in ten should be a fluke.
//
// A test close to the line would pass one day and fail the next on nothing but
// one more day of prices. So the line to get in is stricter than the line to
// stay in: a status is only lost when the evidence has clearly gone, not when
// it wobbles. The same two lines, without counting the other tests, separate
// weak evidence from none.
type bar struct{ skill, auc, luck float64 }

var (
	enter = bar{skill: 0, auc: 0.52, luck: 0.10}
	stay  = bar{skill: -0.001, auc: 0.51, luck: 0.20}
)

func (b bar) cleared(t Test, luck float64) bool {
	return t.Skill > b.skill && t.AUC >= b.auc && luck < b.luck
}

// standing places a test whose false discovery rate is q, given the status it
// had ("" for none).
func (t Test) standing(q float64, was string) string {
	if !t.Countable() {
		return "no_edge"
	}
	proven, weak := enter, enter
	switch was {
	case "validated":
		proven, weak = stay, stay
	case "weak":
		weak = stay
	}
	switch {
	case proven.cleared(t, q):
		return "validated"
	case weak.cleared(t, t.P):
		return "weak"
	}
	return "no_edge"
}

// JudgeFamily judges tests together. was gives the status each had before.
func JudgeFamily(tests []Test, was func(Test) string) []Standing {
	var ps []float64
	for _, t := range tests {
		if t.Countable() {
			ps = append(ps, t.P)
		}
	}
	qs := discoveryRates(ps)
	out, k := make([]Standing, len(tests)), 0
	for i, t := range tests {
		q := 1.0
		if t.Countable() {
			q = qs[k]
			k++
		}
		out[i] = Standing{Status: t.standing(q, was(t)), Q: q, Family: len(ps)}
	}
	return out
}

// JudgeAlone judges a test whose family isn't known, as in a replay: only its
// size is. Passing takes a result that would pass whatever the others were
// (Bonferroni), so it is never more lenient than judging them together.
func JudgeAlone(t Test, family int) Standing {
	q := 1.0
	if t.Countable() {
		q = math.Min(1, t.P*float64(max(1, family)))
	}
	return Standing{Status: t.standing(q, ""), Q: q, Family: family}
}

// discoveryRates gives each p-value the lowest false discovery rate at which
// it would count as a discovery (the Benjamini-Hochberg adjusted p-value).
func discoveryRates(ps []float64) []float64 {
	order := make([]int, len(ps))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return ps[order[a]] < ps[order[b]] })
	out, low := make([]float64, len(ps)), 1.0
	for k := len(order) - 1; k >= 0; k-- {
		low = math.Min(low, ps[order[k]]*float64(len(ps))/float64(k+1))
		out[order[k]] = low
	}
	return out
}

// assumedFamily is the family's size when nobody keeps it: 106 public assets
// over three horizons, the yearly one having too few separate periods for most.
const assumedFamily = 320

func (e *Engine) standing(t Test, replay bool) Standing {
	switch {
	case e.Judge == nil:
		return JudgeAlone(t, assumedFamily)
	case replay:
		return JudgeAlone(t, e.Judge.Size())
	}
	return e.Judge.Standing(t)
}

// note explains a standing in plain words.
func (s Standing) note(t Test, replay bool) string {
	among := fmt.Sprintf("We run %d such tests, one for each asset and horizon", s.Family)
	switch {
	case !t.Countable():
		return fmt.Sprintf("There are only %d separate periods this long to test on. We want at least %d, so this can't count as proven.", t.Periods, model.MinPeriods)
	case s.Status == "validated":
		return fmt.Sprintf("Beat guessing on past days it hadn't seen, by more than luck is likely to give even after counting all %d tests we run, one for each asset and horizon. That is no promise.", s.Family)
	case s.Status == "weak" && replay:
		return among + ". Only this one can be repeated for a past date, so it has to be good enough whatever the others showed, and it isn't. That's not enough to call a direction."
	case s.Status == "weak":
		return among + ", and with that many a few always look this good by luck. That's not enough to call a direction."
	case t.Skill > 0:
		return "It did slightly better than guessing on past days it hadn't seen, but no more than luck explains. No direction is called."
	}
	return "Did not beat guessing on past days it hadn't seen: always giving the usual chance would have come closer. The chance is shown so you can see it, not to act on."
}

// signalFor maps a probability to a signal. Only a proven model makes a call.
//
// The signal measures p from base, this asset's usual rate of rising over the
// horizon, not from 50%: when three years in four end higher, a 70% forecast is
// a poor one. It must also be on that side of 50%, because nobody should sell
// what will more likely rise than fall.
func signalFor(status string, p, base float64) string {
	edge := p - base
	if edge*(p-0.5) < 0 || p == 0.5 {
		edge = 0
	}
	switch {
	case status == "no_edge":
		return "NO EDGE"
	case status != "validated":
		// Weak evidence makes no call. Replays showed weak "BUY"s were mostly
		// the base rate in disguise (BTC 1-year: right 21% of 14 times).
		return "HOLD"
	case edge >= 0.10:
		return "STRONG BUY"
	case edge >= 0.04:
		return "BUY"
	case edge <= -0.10:
		return "STRONG SELL"
	case edge <= -0.04:
		return "SELL"
	}
	return "HOLD"
}
