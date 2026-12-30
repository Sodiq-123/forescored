package pooled

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
)

// Size models answer "will the move be bigger than usual for this asset?",
// whichever way it goes. Which way prices go is close to unpredictable, but
// calm and rough spells last, so how far they go is not. "Usual" is the
// asset's middle move over the same stretch in the past year, so by
// construction about half of all moves are bigger.

// sizeLabels names the inputs, all read from closing prices alone.
var sizeLabels = []string{
	"Past week's swings against the year's",
	"Past month's swings against the year's",
	"Past quarter's swings against the year's",
	"Latest day's move against the year's",
	"Usual move against the year's swings",
}

// usualInput is the input the yardstick may use.
const usualInput = 4

// SizeModel is a size-of-move model for one pool and horizon.
type SizeModel struct {
	Pool       string        `json:"pool"`
	Horizon    string        `json:"horizon"`
	Bars       int           `json:"bars"`
	Labels     []string      `json:"labels"`
	Folds      []Fold        `json:"folds"`
	Final      Fold          `json:"final"`
	Guess      Fold          `json:"guess"` // the yardstick: see TrainSize
	Lambda     float64       `json:"lambda"`
	Assets     int           `json:"assets"`
	Rows       int           `json:"rows"`
	Validation model.Metrics `json:"validation"`
	TestFrom   string        `json:"testFrom"`
	TestTo     string        `json:"testTo"`
	TrainedAt  time.Time     `json:"trainedAt"`
}

// Skilled reports whether the model may be used to make a call. It asks for
// more than the direction models do to join a blend, because here the model's
// word is the whole forecast.
func (m *SizeModel) Skilled() bool {
	v := m.Validation
	return v.BrierSkill > 0 && v.PValue < 0.05 && v.AUC >= 0.52 && v.NEffective >= model.MinPeriods
}

// sizeInputs reads a price history for size forecasts over h bars.
type sizeInputs struct {
	lc, sum, sq []float64 // log closes, and running sums of the daily changes and their squares
	h, year     int
}

func newSizeInputs(closes []float64, h, year int) *sizeInputs {
	s := &sizeInputs{h: h, year: year, lc: make([]float64, len(closes)), sum: make([]float64, len(closes)), sq: make([]float64, len(closes))}
	for i, c := range closes {
		s.lc[i] = math.Log(c) // a price of 0 or less spoils the days that use it; see at
		if i > 0 {
			r := s.lc[i] - s.lc[i-1]
			if math.IsNaN(r) || math.IsInf(r, 0) {
				r = 0
			}
			s.sum[i], s.sq[i] = s.sum[i-1]+r, s.sq[i-1]+r*r
		}
	}
	return s
}

// swing is the standard deviation of the last w daily changes up to bar t.
func (s *sizeInputs) swing(t, w int) float64 {
	n := float64(w)
	m := (s.sum[t] - s.sum[t-w]) / n
	return math.Sqrt(math.Max(0, (s.sq[t]-s.sq[t-w])/n-m*m)) + 1e-9
}

// at returns the inputs at bar t and the asset's usual move (absolute log
// return over h bars). Both use prices up to t only.
func (s *sizeInputs) at(t int) (x []float64, usual float64, ok bool) {
	if t < s.year+s.h || t >= len(s.lc) {
		return nil, 0, false
	}
	past := make([]float64, 0, s.year)
	for i := t - s.year + 1; i <= t; i++ {
		past = append(past, math.Abs(s.lc[i]-s.lc[i-s.h]))
	}
	usual = model.Quantile(past, 0.5)
	if !(usual > 0) || math.IsInf(usual, 0) {
		return nil, 0, false
	}
	y := s.swing(t, s.year)
	x = []float64{
		math.Log(s.swing(t, 5) / y), math.Log(s.swing(t, 21) / y), math.Log(s.swing(t, 63) / y),
		math.Log(math.Abs(s.lc[t]-s.lc[t-1])/y + 0.05),
		math.Log(usual/(y*math.Sqrt(float64(s.h))) + 1e-3),
	}
	for i, v := range x {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, 0, false
		}
		x[i] = math.Max(-zClip, math.Min(zClip, v))
	}
	return x, usual, true
}

// TrainSize fits a pooled size model and tests it walk-forward: each block of
// dates is forecast by a model that saw only outcomes known before it.
func TrainSize(ctx context.Context, pool string, h market.Horizon, assets []*Asset, cfg DirConfig) (*SizeModel, error) {
	windowStart := addYears(time.Now().UTC().Format("2006-01-02"), -cfg.Years)
	stride := max(1, h.Bars/5)
	var rows []row
	for ai, a := range assets {
		in := newSizeInputs(a.Close, h.Bars, int(market.BarsPerYear(a.Class)))
		for t := sort.SearchStrings(a.Dates, windowStart); t+h.Bars < len(a.Dates); t += stride {
			x, usual, ok := in.at(t)
			move := math.Abs(in.lc[min(t+h.Bars, len(in.lc)-1)] - in.lc[t])
			if !ok || math.IsNaN(move) {
				continue
			}
			y := 0.0
			if move > usual {
				y = 1
			}
			rows = append(rows, row{asset: ai, t: t, date: a.Dates[t], labelEnd: a.Dates[t+h.Bars], x: x, y: y})
		}
	}
	dates := uniqueDates(rows)
	if len(rows) < 2000 || len(dates) < 400 {
		return nil, errors.New("not enough pooled history")
	}
	blocks := dateBlocks(dates, sort.SearchStrings(dates, addYears(dates[0], cfg.MinYears)), cfg.Blocks)
	if len(blocks) == 0 {
		return nil, errors.New("not enough pooled history for validation")
	}
	m := &SizeModel{Pool: pool, Horizon: h.Key, Bars: h.Bars, Labels: sizeLabels, Assets: len(assets), Rows: len(rows),
		TestFrom: blocks[0][0], TestTo: blocks[len(blocks)-1][1], TrainedAt: time.Now().UTC()}
	m.Lambda = chooseLambda(rows, m.TestFrom)
	// The yardstick is a guess that knows how "usual" was measured but nothing
	// about how calm or rough things are now. A year is a small sample, so when
	// its middle move came out low by luck, more moves than half beat it: saying
	// so takes no skill, and mustn't count as any.
	guess := make([]row, len(rows))
	for i, r := range rows {
		r.x = r.x[usualInput:]
		guess[i] = r
	}
	calendar := tradingDays(assets)
	var p, y, base []float64
	var day []int
	for _, b := range blocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		known := func(r *row) bool { return r.labelEnd <= b[0] }
		f, _, err := fitRows(rows, known, m.Lambda)
		if err != nil {
			return nil, err
		}
		g, _, err := fitRows(guess, known, m.Lambda)
		if err != nil {
			return nil, err
		}
		f.From, f.To = b[0], b[1]
		m.Folds = append(m.Folds, *f)
		for i := range rows {
			if r := &rows[i]; r.date >= b[0] && r.date <= b[1] {
				p, y, base, day = append(p, f.Prob(r.x)), append(y, r.y), append(base, g.Prob(guess[i].x)), append(day, calendar[r.date])
			}
		}
	}
	m.Validation = model.ComputeMetricsN(p, y, base, day, h.Bars, independentPeriods(assets, m.TestFrom, m.TestTo, h.Bars))
	all := func(*row) bool { return true }
	final, _, err := fitRows(rows, all, m.Lambda)
	if err != nil {
		return nil, err
	}
	g, _, err := fitRows(guess, all, m.Lambda)
	if err != nil {
		return nil, err
	}
	m.Final, m.Guess = *final, *g
	m.Final.From = m.TestTo
	return m, nil
}

// Forecast is today's chance of a bigger move than usual, the yardstick's
// guess at it, and what usual is. ok is false when the history is too short.
func (m *SizeModel) Forecast(closes []float64, class market.AssetClass) (p, guess, usual float64, ok bool) {
	x, usual, ok := newSizeInputs(closes, m.Bars, int(market.BarsPerYear(class))).at(len(closes) - 1)
	if !ok || len(x) != len(m.Final.W) || len(m.Guess.W) != 1 {
		return 0, 0, 0, false
	}
	return m.Final.Prob(x), m.Guess.Prob(x[usualInput:]), usual, true
}

// SizeFor returns the size model for an asset class and horizon key, or nil.
func (t *Trainer) SizeFor(class market.AssetClass, horizon string) *SizeModel {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.size[PoolFor(class)+"/"+horizon]
}
