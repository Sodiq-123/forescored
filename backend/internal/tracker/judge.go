package tracker

import (
	"math"
	"slices"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/evidence"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// The verdicts, by a rule fixed on 31 Dec 2026, before the methods now in use had
// a scored forecast:
//
//   - Better: the error score of its chances beats that of always giving the
//     asset's usual rate, by more than luck explains (the whole range of the gain
//     is above zero), over at least evidence.MinPeriods separate periods.
//   - Early: fewer separate periods than that.
//   - Level: enough of them, and no such lead. A method that has been replaced is
//     also level when it never showed a lead: more time won't come.
//
// The share right is shown beside it but doesn't decide: chances can name the
// likelier side a little more often and still be worse chances.
const (
	Better = "better"
	Level  = "level"
	Early  = "early"

	// For the range that should hold four outcomes in five.
	Holds     = "holds"
	TooNarrow = "narrow"
	TooWide   = "wide"
)

const (
	confidence = 0.05 // how often a range may miss, over all the days anyone looks
	inRange    = 0.80
	rangeSlack = 0.05 // the share inside must be known this closely before the range is said to hold
)

// spans are the horizons in calendar days, and perPeriod how many days one more
// separate period takes.
var (
	spans     = map[string]int{"1d": 1, "1w": 7, "1m": 30, "1y": 365}
	perPeriod = map[string]float64{"1d": 1.4, "1w": 7, "1m": 30.5, "1y": 365}
	horizons  = []string{"1d", "1w", "1m", "1y"}
)

// MethodRecord is what one method's scored forecasts amount to.
type MethodRecord struct {
	Method   int             `json:"method"`
	InUse    bool            `json:"inUse"`
	Since    string          `json:"since"` // day its first forecast was made
	Horizons []HorizonRecord `json:"horizons"`
}

// HorizonRecord judges a method's forecasts for one distance ahead.
type HorizonRecord struct {
	Horizon string       `json:"horizon"`
	Open    int          `json:"open"`
	Chances *Judged      `json:"chances,omitempty"` // of a rise; nil before any is scored
	Right   *Lead        `json:"right,omitempty"`   // of those that said up or down
	Size    *Judged      `json:"size,omitempty"`    // of a bigger (method 2) or a big (since method 3) move
	SizeHit *Lead        `json:"sizeRight,omitempty"`
	Warned  *Lead        `json:"warned,omitempty"` // how often a big move followed a warning, against any day
	Range   *RangeRecord `json:"range,omitempty"`
}

// Lead compares the forecasts with guessing. Low to High is what the lead could
// be, given how little separate evidence there is.
type Lead struct {
	N     int     `json:"n"`
	Ours  float64 `json:"ours"`
	Guess float64 `json:"guess"`
	Lead  float64 `json:"lead"` // above zero is better than guessing
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
}

// Judged is a lead in error score, as a share of what guessing scores, and what
// follows from it.
type Judged struct {
	Lead
	Days     int    `json:"days"`
	Periods  int    `json:"periods"` // separate ones: they don't overlap in time
	Verdict  string `json:"verdict"`
	MoreDays int    `json:"moreDays"` // calendar days until it can be judged at all
	// ShowDays is about how many more would prove the lead seen so far, if it
	// lasts. 0 when there is no lead or it is proven.
	ShowDays int `json:"showDays"`
}

// RangeRecord says how often the price ended inside the range meant for four
// outcomes in five.
type RangeRecord struct {
	N        int     `json:"n"`
	Periods  int     `json:"periods"`
	Inside   float64 `json:"inside"`
	Low      float64 `json:"low"`
	High     float64 `json:"high"`
	Verdict  string  `json:"verdict"`
	MoreDays int     `json:"moreDays"`
}

// judge gives each method's record, the newest first. The method in use is there
// even before its first forecast.
func judge(res, open []store.Prediction) []MethodRecord {
	type key struct {
		method  int
		horizon string
	}
	scored, waiting, since := map[key][]store.Prediction{}, map[key]int{}, map[int]string{engine.Method: ""}
	see := func(p store.Prediction) key {
		m := max(1, p.Method)
		if day := p.CreatedAt[:len(time.DateOnly)]; since[m] == "" || day < since[m] {
			since[m] = day
		}
		return key{m, p.Horizon}
	}
	for _, p := range res {
		if p.RealizedReturn != nil && p.ExitDate != nil {
			k := see(p)
			scored[k] = append(scored[k], p)
		}
	}
	for _, p := range open {
		waiting[see(p)]++
	}
	out := []MethodRecord{}
	for m, day := range since {
		r := MethodRecord{Method: m, InUse: m == engine.Method, Since: day, Horizons: []HorizonRecord{}}
		for _, h := range horizons {
			if k := (key{m, h}); len(scored[k])+waiting[k] > 0 {
				r.Horizons = append(r.Horizons, judgeHorizon(h, scored[k], waiting[k], r.InUse))
			}
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b MethodRecord) int { return b.Method - a.Method })
	return out
}

func judgeHorizon(h string, ps []store.Prediction, open int, inUse bool) HorizonRecord {
	r := HorizonRecord{Horizon: h, Open: open}
	var chances, hits, sizes, sizeHits, warned, ranges pairs
	for _, p := range ps {
		y, b := b2f(*p.RealizedReturn > 0), usualRate(p)
		chances.add(p, sq(p.PUp-y), sq(b-y))
		if p.Method < 2 || engine.Called(p.Signal) { // later methods often make no call, which can't be right or wrong
			hits.add(p, b2f(right(p.Signal, p.PUp, *p.RealizedReturn)), b2f((b > 0.5) == (y == 1)))
		}
		if c, ok := sizeCallOf(p); ok {
			y := b2f(c.passed)
			sizes.add(p, sq(c.chance-y), sq(c.base-y))
			switch {
			case p.Method < 3:
				sizeHits.add(p, b2f((c.chance > 0.5) == c.passed), b2f((c.base > 0.5) == c.passed))
			case c.warned:
				warned.add(p, y, c.base)
			}
		}
		if in, ok := insideRange(p); ok {
			ranges.add(p, b2f(in), 0)
		}
	}
	r.Chances, r.Size = chances.judged(h, inUse), sizes.judged(h, inUse)
	r.Right, r.SizeHit, r.Warned = hits.lead(h), sizeHits.lead(h), warned.lead(h)
	if ranges.n() > 0 {
		e := evidence.Mean(ranges.points, spans[h], confidence)
		g := RangeRecord{N: e.N, Periods: e.Periods, Inside: e.Mean, Low: max(0, e.Low), High: min(1, e.High), Verdict: Early, MoreDays: moreDays(h, e.Periods)}
		switch {
		case g.MoreDays > 0:
		case e.High < inRange:
			g.Verdict = TooNarrow
		case e.Low > inRange:
			g.Verdict = TooWide
		case e.High-e.Low <= 2*rangeSlack:
			g.Verdict = Holds
		}
		r.Range = &g
	}
	return r
}

// pairs collects what forecasts scored and what guessing scored on the same moves.
type pairs struct {
	points      []evidence.Point
	ours, guess float64
}

func (s *pairs) n() int { return len(s.points) }

func (s *pairs) add(p store.Prediction, ours, guess float64) {
	s.points = append(s.points, point(p, ours-guess))
	s.ours += ours
	s.guess += guess
}

func point(p store.Prediction, x float64) evidence.Point {
	from, _ := time.Parse(time.DateOnly, p.AsOf)
	to, _ := time.Parse(time.DateOnly, *p.ExitDate)
	return evidence.Point{From: from, To: to, X: x}
}

// lead is for shares right, where more is better.
func (s *pairs) lead(h string) *Lead {
	if s.n() == 0 {
		return nil
	}
	n := float64(s.n())
	e := evidence.Mean(s.points, spans[h], confidence)
	return &Lead{N: e.N, Ours: s.ours / n, Guess: s.guess / n, Lead: e.Mean, Low: max(-1, e.Low), High: min(1, e.High)}
}

// judged is for error scores, where less is better.
func (s *pairs) judged(h string, inUse bool) *Judged {
	if s.n() == 0 {
		return nil
	}
	n := float64(s.n())
	e := evidence.Mean(s.points, spans[h], confidence)
	j := Judged{Days: e.Days, Periods: e.Periods, MoreDays: moreDays(h, e.Periods), Verdict: Level}
	j.N, j.Ours, j.Guess = e.N, s.ours/n, s.guess/n
	if j.Guess > 0 {
		j.Lead.Lead, j.Low, j.High = -e.Mean/j.Guess, -e.High/j.Guess, -e.Low/j.Guess
	}
	switch {
	case j.MoreDays == 0 && j.Low > 0:
		j.Verdict = Better
	case !inUse:
		j.MoreDays = 0
	case j.MoreDays > 0:
		j.Verdict = Early
	}
	if inUse && j.Verdict != Better && j.Lead.Lead > 0 {
		// The range narrows with the square root of the time.
		more := float64(e.Periods) * (sq((j.High-j.Low)/2/j.Lead.Lead) - 1) * perPeriod[h]
		j.ShowDays = max(j.MoreDays, int(math.Ceil(min(more, 1e6))))
	}
	return &j
}

func moreDays(h string, periods int) int {
	return int(math.Ceil(float64(max(0, evidence.MinPeriods-periods)) * perPeriod[h]))
}

// usualRate is the asset's usual rate as known when the forecast was made; 50%
// for rows saved before that was recorded.
func usualRate(p store.Prediction) float64 {
	if p.BaseRate != nil {
		return *p.BaseRate
	}
	return 0.5
}

// insideRange says whether the price ended within the range given; ok is false
// without one.
func insideRange(p store.Prediction) (in, ok bool) {
	if p.P10 == nil || p.P90 == nil || p.RealizedReturn == nil {
		return false, false
	}
	return *p.RealizedReturn >= *p.P10 && *p.RealizedReturn <= *p.P90, true
}

func sq(x float64) float64 { return x * x }
