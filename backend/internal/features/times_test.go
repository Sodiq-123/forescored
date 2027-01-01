package features

import (
	"testing"
	"time"
)

// Nearly every report on record lacks its time of day. Counting the two days
// around it put reports out before the market opens on the wrong night.
func TestSettleTimes(t *testing.T) {
	var dates []string
	var closes []float64
	price := 100.0
	for i := range 400 {
		dates = append(dates, time.Date(2024, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
		if i%60 == 30 { // the price moves on the day of the report
			price *= 1.1
		}
		closes = append(closes, price)
	}
	var evs []EarningsEvent
	for i := 30; i < 400; i += 60 {
		evs = append(evs, EarningsEvent{Date: dates[i], Time: "unknown"})
	}
	evs = append(evs, EarningsEvent{Date: "2025-03-01"}) // still to come
	got := SettleTimes(dates, closes, evs)
	for i, ev := range got {
		if want := map[bool]string{true: "unknown", false: "pre"}[i < 4]; ev.Time != want {
			t.Errorf("report %d: %s, want %s", i, ev.Time, want)
		}
	}
	// A day's shift in the dates turns them into reports after the close.
	for i := range evs {
		if k := 29 + 60*i; k < len(dates) {
			evs[i].Date = dates[k]
		}
	}
	if got := SettleTimes(dates, closes, evs); got[len(got)-1].Time != "after" {
		t.Errorf("the next one is %s", got[len(got)-1].Time)
	}
	evs[5].Time = "pre"
	if SettleTimes(dates, closes, evs)[5].Time != "pre" || evs[6].Time == "after" {
		t.Error("a time on record was changed, or the caller's list was")
	}
}
