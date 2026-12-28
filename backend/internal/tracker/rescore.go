package tracker

import (
	"context"
	"math"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// Correction is a scored forecast whose outcome comes out differently from the
// prices stored now.
type Correction struct {
	store.Prediction // as scored, with the old outcome
	New              store.Outcome
}

// Flips reports whether the forecast turns from a rise to a fall or back.
func (c Correction) Flips() bool {
	return (c.New.Return > 0) != (*c.RealizedReturn > 0)
}

// Rescoring compares every stored outcome with a fresh one.
type Rescoring struct {
	Checked int // forecasts with an outcome to check
	Changed []Correction
	NoData  int // no stored prices, or none reaching the horizon's final close: left alone
}

// rounding is the largest difference in return put down to a provider's rounding.
const rounding = 0.0001

// Rescore works out the outcome of every scored forecast again, with the code
// that scores new ones. Forecasts used to be scored on their due day before
// the close. It reads stored prices only, so it never calls a provider, and it
// writes nothing: see store.CorrectOutcomes.
func Rescore(ctx context.Context, st *store.Store, prices market.Cache) (*Rescoring, error) {
	preds, err := st.AllResolvedPredictions(ctx)
	if err != nil {
		return nil, err
	}
	res := &Rescoring{}
	var ser *market.Series
	loaded := ""
	for _, p := range preds { // ordered by symbol
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p.RealizedReturn == nil {
			continue
		}
		res.Checked++
		if p.Symbol != loaded {
			loaded = p.Symbol
			ser, _ = prices.Get(p.Symbol, 0)
			if ser != nil && market.Coarse(ser) {
				ser = nil // too rounded to score with, as in market.Service
			}
		}
		if ser == nil {
			res.NoData++
			continue
		}
		exit, r, ok := outcome(ser, p)
		if !ok {
			res.NoData++
			continue
		}
		c := Correction{Prediction: p, New: store.Outcome{ID: p.ID, ExitDate: exit, Return: r}}
		sameDay := p.ExitDate != nil && *p.ExitDate == exit
		if !sameDay || c.Flips() || math.Abs(r-*p.RealizedReturn) > rounding {
			res.Changed = append(res.Changed, c)
		}
	}
	return res, nil
}
