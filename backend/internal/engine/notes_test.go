package engine

import (
	"slices"
	"strings"
	"testing"
)

// Reports saved by earlier versions hold errors meant for the server's log. A
// person reading one sees none of that, however it was worded.
func TestOldReportsAreReadInPlainWords(t *testing.T) {
	r := &Report{
		Narrative: "Prices moved little. Set ANTHROPIC_API_KEY to get a written summary.",
		Warnings: []string{
			"ANTHROPIC_API_KEY not set: headlines were scored with a word list.",
			"Inputs skipped for insufficient history: vix_term, hy_oas",
			"Crypto Fear & Greed unavailable: Get \"https://api.example.com/fng\": EOF",
			"Something new: http 503 from https://example.com/x",
			"Something else new: api 400 {\"type\":\"error\"}",
			"The last day is still trading.",
		},
		Horizons: []HorizonForecast{{Key: "1y", Reason: "panic at https://example.com"}, {Key: "1m", Reason: "Not enough history."}},
	}
	r.News.Error = "Claude analysis failed: 400 credit balance is too low (Request-ID: req_0aB, Workspace-ID: wrkspc_1)"
	r.CleanNotes()
	all := strings.Join(append(slices.Clone(r.Warnings), r.News.Error, r.Narrative, r.Horizons[0].Reason), "\n")
	for _, bad := range []string{"ANTHROPIC", "API_KEY", "http", "req_", "wrkspc_", "credit", "{", "vix_term", "EOF"} {
		if strings.Contains(all, bad) {
			t.Errorf("%q is shown in:\n%s", bad, all)
		}
	}
	if want := []string{leftOut, fearGreedMissing, somethingMissing, "The last day is still trading."}; !slices.Equal(r.Warnings, want) {
		t.Errorf("notes = %q", r.Warnings)
	}
	if r.Narrative != "Prices moved little." || r.News.Error != aiFailed || r.Horizons[1].Reason != "Not enough history." {
		t.Errorf("%q, %q, %q", r.Narrative, r.News.Error, r.Horizons[1].Reason)
	}
}
