package engine

import (
	"slices"

	"github.com/sodiq/financial-market/backend/internal/pooled"
)

const olderMethod = "This was made by an older method, whose tests were easier to pass, so it doesn't count as proven. Refresh it to test it again."

// Outdated reports whether the analysis was made by an older method than today's.
func (r *Report) Outdated() bool { return r.Method < Method }

// Requalify takes back what a saved analysis said had passed a test, when the
// test has been replaced by a stricter one since. Its chances and numbers stay
// as they were made: only the claims about them go. The track record is kept
// apart from this, by method, and doesn't change.
func (r *Report) Requalify() {
	r.Ranks = slices.DeleteFunc(r.Ranks, func(k pooled.SymbolRank) bool { return !k.Current() })
	if !r.Outdated() {
		return
	}
	for i := range r.Horizons {
		h := &r.Horizons[i]
		if h.Status == "validated" {
			h.Status, h.Standing.Status, h.Signal, h.StatusNote = "no_edge", "no_edge", "NO EDGE", olderMethod
			h.Conviction, h.Why = 0, []string{olderMethod}
			h.Risk.SuggestedSize = 0
		}
		if h.Size != nil { // the usual size of its moves still holds
			h.Size = &SizeView{Usual: h.Size.Usual}
			h.SizeNote = "This was made by an older method. Refresh it for a forecast of the size of the move."
		}
	}
	r.Headline = headline(r)
}
