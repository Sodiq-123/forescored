package tracker

import (
	"math"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// CurrentRecord is the record of the method in use now, kept apart from
// forecasts made by the rules before it so neither can flatter the other.
type CurrentRecord struct {
	Method int    `json:"method"`
	Since  string `json:"since"` // day its first forecast was made; "" before any
	Total  int    `json:"total"`
	Open   int    `json:"open"`
	// A forecast calls up or down only when a tested model backs it. The rest
	// only give a chance, so what matters for them is Brier against BaseBrier.
	Calls  Stats `json:"calls"`
	NoCall Stats `json:"noCall"`

	Size          SizeStats            `json:"size"`
	SizeByHorizon map[string]SizeStats `json:"sizeByHorizon"`
}

// SizeStats scores the forecasts of a bigger or smaller move than usual, from
// models that had beaten guessing when they made them.
type SizeStats struct {
	N         int     `json:"n"`
	Open      int     `json:"open"`
	HitRate   float64 `json:"hitRate"`
	Guess     float64 `json:"guess"` // how often a guess that ignored current conditions was right
	Brier     float64 `json:"brier"`
	BaseBrier float64 `json:"baseBrier"` // Brier of that guess
	Bigger    float64 `json:"bigger"`    // share of moves that were bigger
	SureN     int     `json:"sureN"`     // forecasts at least 10 points from 50%
	SureHit   float64 `json:"sureHit"`
}

// splitMethods separates the forecasts made by the current rules from the rest.
func splitMethods(ps []store.Prediction) (old, now []store.Prediction) {
	for _, p := range ps {
		if p.Method >= engine.Method {
			now = append(now, p)
		} else {
			old = append(old, p)
		}
	}
	return old, now
}

func currentRecord(res, open []store.Prediction) CurrentRecord {
	c := CurrentRecord{Method: engine.Method, Total: len(res), Open: len(open), SizeByHorizon: map[string]SizeStats{}}
	var calls, rest []store.Prediction
	for _, p := range res {
		if engine.Called(p.Signal) {
			calls = append(calls, p)
		} else {
			rest = append(rest, p)
		}
	}
	final := func(p store.Prediction) float64 { return p.PUp }
	c.Calls, c.NoCall = stats(calls, final), stats(rest, final)
	byH := map[string][2][]store.Prediction{}
	for i, list := range [2][]store.Prediction{res, open} {
		for _, p := range list {
			if day := p.CreatedAt[:10]; c.Since == "" || day < c.Since {
				c.Since = day
			}
			g := byH[p.Horizon]
			g[i] = append(g[i], p)
			byH[p.Horizon] = g
		}
	}
	c.Size = sizeStats(res, open)
	for h, g := range byH {
		if s := sizeStats(g[0], g[1]); s.N+s.Open > 0 {
			c.SizeByHorizon[h] = s
		}
	}
	return c
}

// sized reports whether a forecast called the size of the move.
func sized(p store.Prediction) bool {
	return p.PBigger != nil && p.UsualMove != nil && p.SizeTested != nil && *p.SizeTested
}

// wasBigger says whether the price moved more than usual, whichever way.
func wasBigger(p store.Prediction) bool {
	return math.Abs(math.Log1p(*p.RealizedReturn)) > *p.UsualMove
}

func sizeStats(res, open []store.Prediction) SizeStats {
	var s SizeStats
	for _, p := range open {
		if sized(p) {
			s.Open++
		}
	}
	for _, p := range res {
		if !sized(p) || p.RealizedReturn == nil {
			continue
		}
		y, pb, base := b2f(wasBigger(p)), *p.PBigger, 0.5
		if p.BiggerBase != nil {
			base = *p.BiggerBase
		}
		hit := b2f((pb > 0.5) == (y == 1))
		s.N++
		s.HitRate += hit
		s.Guess += b2f((base > 0.5) == (y == 1))
		s.Brier += (pb - y) * (pb - y)
		s.BaseBrier += (base - y) * (base - y)
		s.Bigger += y
		if math.Abs(pb-0.5) >= 0.1 {
			s.SureN++
			s.SureHit += hit
		}
	}
	if n := float64(s.N); n > 0 {
		s.HitRate, s.Guess, s.Brier, s.BaseBrier, s.Bigger = s.HitRate/n, s.Guess/n, s.Brier/n, s.BaseBrier/n, s.Bigger/n
	}
	if s.SureN > 0 {
		s.SureHit /= float64(s.SureN)
	}
	return s
}
