package engine

import (
	"math"
	"testing"
)

// Pins the calibrated widening (see cmd/earncheck): variance of the horizon
// plus the full rms of past reactions.
func TestApplyEarningsWidening(t *testing.T) {
	info := EarningsInfo{Reactions: 60, RMSMove: 0.078, Next: &EarningsNext{Date: "2026-11-18", BarsAway: 1}}
	for _, bars := range []int{1, 21} {
		hf := &HorizonForecast{Bars: bars}
		got := applyEarnings(hf, info, 0.033)
		want := math.Sqrt(1 + 0.078*0.078/(0.033*0.033*float64(bars)))
		if math.Abs(got-want) > 1e-9 || !hf.EarningsInside {
			t.Errorf("bars %d: widened ×%.3f, want ×%.3f (inside=%v)", bars, got, want, hf.EarningsInside)
		}
	}
	far := info
	far.Next = &EarningsNext{Date: "2026-12-20", BarsAway: 25}
	if got := applyEarnings(&HorizonForecast{Bars: 21}, far, 0.033); got != 1 {
		t.Errorf("report outside the horizon changed the range: ×%v", got)
	}
}
