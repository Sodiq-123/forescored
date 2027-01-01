package engine

import (
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

// Settle brings a report's dates up to now. It is called each time one is read:
// a saved report can't know that its days have since gone by.
//
// The one rule on when a forecast has run out: its target day has closed at its
// exchange, or it has been marked. marked holds, by horizon, the latest day whose
// forecast for this asset has been marked. EndsAt lets a page that stays open
// apply the same rule by its own clock.
func (r *Report) Settle(now time.Time, marked map[string]string) {
	v := market.VenueOf(r.Symbol, market.AssetClass(r.Class))
	r.DaysSure = v.Sure()
	for i := range r.Horizons {
		h := &r.Horizons[i]
		// Reports saved before holidays were known name days nobody traded on.
		if h.Bars > 0 && r.AsOf != "" && (h.TargetDate == "" || r.DaysSure) {
			h.TargetDate = v.After(r.AsOf, h.Bars, r.PricesAt)
		}
		if ends := v.ClosesAt(h.TargetDate); !ends.IsZero() {
			h.EndsAt = &ends
			h.RunOut = !now.Before(ends)
		}
		if m := marked[h.Key]; m != "" && r.AsOf != "" && m >= r.AsOf {
			h.RunOut = true
		}
	}
}

// RunOut is the same rule for a forecast that isn't part of a report: made on
// asOf, for bars trading days ahead.
func RunOut(symbol string, class market.AssetClass, asOf string, bars int, now time.Time) (ends time.Time, out bool) {
	v := market.VenueOf(symbol, class)
	ends = v.ClosesAt(v.After(asOf, bars, time.Time{}))
	return ends, !ends.IsZero() && !now.Before(ends)
}
