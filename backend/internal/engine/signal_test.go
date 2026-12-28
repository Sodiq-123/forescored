package engine

import (
	"strings"
	"testing"
)

func TestSignalText(t *testing.T) {
	seen := map[string]string{}
	for code := range signalText {
		text := SignalText(code)
		if other, dup := seen[text]; dup {
			t.Errorf("%s and %s both read %q", code, other, text)
		}
		seen[text] = code
		if l := strings.ToLower(text); strings.Contains(l, "buy") || strings.Contains(l, "sell") || strings.Contains(l, "hold") {
			t.Errorf("%s reads as advice: %q", code, text)
		}
	}
	if got := SignalText("BUY"); got != "Leans up" {
		t.Errorf("BUY reads %q", got)
	}
	if got := SignalText("LEAN DOWN"); got != "Weak lean down" {
		t.Errorf("a weak lean must say it is weak, got %q", got)
	}
	if got := SignalText("none"); got != "none" {
		t.Errorf("an unknown code should be left alone, got %q", got)
	}
	r := &Report{Horizons: []HorizonForecast{{Key: "1w", Label: "Next week", Available: true, Signal: "BUY", Status: "validated", PUp: 0.6}}}
	if h, n := headline(r), templateNarrative(r, false); h != "1w: Leans up (60.0% up)" || !strings.HasPrefix(n[strings.Index(n, "Next week"):], "Next week: leans up, with a 60.0% chance") {
		t.Errorf("headline %q, narrative %q", h, n)
	}
}
