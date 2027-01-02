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
}

// splitMethods picks out the first method's forecasts and those made by the
// current rules. Methods in between are only in Record.Methods.
func splitMethods(ps []store.Prediction) (first, now []store.Prediction) {
	for _, p := range ps {
		switch {
		case p.Method >= engine.Method:
			now = append(now, p)
		case p.Method <= 1:
			first = append(first, p)
		}
	}
	return first, now
}

func currentRecord(res, open []store.Prediction) CurrentRecord {
	c := CurrentRecord{Method: engine.Method, Total: len(res), Open: len(open)}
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
	for _, list := range [2][]store.Prediction{res, open} {
		for _, p := range list {
			if day := p.CreatedAt[:10]; c.Since == "" || day < c.Since {
				c.Since = day
			}
		}
	}
	return c
}

// sizeCall is a tested forecast of how far the price would move, and how it
// turned out. Method 2 gave the chance of a move bigger than the asset's middle
// one; since method 3 it's the chance of a big one, and the app warns when that
// chance is high enough.
type sizeCall struct {
	chance, base float64 // base is what guessing gives
	limit        float64 // the move asked about, as an absolute log return
	warned       bool    // the app said to expect a bigger move than usual
	passed       bool    // the move went beyond the limit
}

// sizeCallOf returns the size forecast of a scored prediction; ok is false
// without a tested one.
func sizeCallOf(p store.Prediction) (c sizeCall, ok bool) {
	if c, ok = sizeForecast(p); !ok || p.RealizedReturn == nil {
		return c, false
	}
	c.passed = math.Abs(math.Log1p(*p.RealizedReturn)) > c.limit
	return c, true
}

// sizeForecast is the same before the outcome is known.
func sizeForecast(p store.Prediction) (c sizeCall, ok bool) {
	z := p.Size()
	if z == nil || !z.Tested {
		return c, false
	}
	c = sizeCall{chance: z.PBigger, base: z.Base, limit: z.Usual, warned: z.Bigger}
	if z.Limit > 0 {
		if p.BigBase == nil {
			return c, false
		}
		c.chance, c.base, c.limit = z.PBig, *p.BigBase, z.Limit
	}
	return c, true
}
