package features

import "math"

// SettleTimes fills in the time of day of reports whose time isn't on record,
// which is nearly all before 2026. Companies keep to one: so if the price has
// moved more on the day of the past reports than on the day after, they come
// out before the market opens, else after it closes. Each is read only off the
// reports before it, up to eight, and stays unknown with fewer than four.
//
// dates and closes are the asset's trading days; evs must be oldest first.
func SettleTimes(dates []string, closes []float64, evs []EarningsEvent) []EarningsEvent {
	const most, least = 8, 4
	move := func(i int) float64 { return math.Abs(math.Log(closes[i] / closes[i-1])) }
	out := append([]EarningsEvent(nil), evs...)
	var same, next []float64 // the moves on the day of each past report, and the day after
	for i, ev := range evs {
		if n := len(same); ev.Time != "pre" && ev.Time != "after" && n >= least {
			from := max(0, n-most)
			out[i].Time = "after"
			if sum(same[from:]) >= sum(next[from:]) {
				out[i].Time = "pre"
			}
		}
		if b, r, ok := ReactionBars(dates, EarningsEvent{Date: ev.Date, Time: "pre"}); ok && r+1 < len(dates) {
			if s, x := move(r), move(r+1); b >= 0 && !math.IsNaN(s+x) && !math.IsInf(s+x, 0) {
				same, next = append(same, s), append(next, x)
			}
		}
	}
	return out
}

func sum(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t
}
