package engine

import (
	"strings"
	"testing"
)

func TestReportInsideTheHorizon(t *testing.T) {
	info := EarningsInfo{Covered: true, Next: &EarningsNext{Date: "2026-11-18", BarsAway: 3}}
	hf := &HorizonForecast{Bars: 5, Signal: "STRONG BUY"}
	applyEarnings(hf, info, 1.4)
	if !hf.EarningsInside || hf.Signal != "BUY" || !strings.Contains(hf.EarningsNote, "40% wider") {
		t.Errorf("a report in three days: %+v", hf)
	}
	hf = &HorizonForecast{Bars: 1, Signal: "STRONG BUY"}
	if applyEarnings(hf, info, 1); hf.EarningsInside || hf.Signal != "STRONG BUY" {
		t.Errorf("a report after the horizon changed it: %+v", hf)
	}
}
