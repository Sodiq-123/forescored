package plain

import (
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/model"
)

// The reader's "now", fixed so dates read the same in any year.
var asRead = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

func horizon(key, status, signal string, p, base, acc, baseAcc float64) engine.HorizonForecast {
	h := engine.HorizonForecast{Key: key, Bars: map[string]int{"1d": 1, "1w": 5, "1m": 21, "1y": 252}[key], TargetDate: "2026-12-16", Available: true,
		PUp: p, BaseRate: base, Status: status, Signal: signal, PLogistic: 0.61, PAnalogs: 0.40}
	h.Validation.Ensemble = model.Metrics{N: 3386, Accuracy: acc, BaseAccuracy: baseAcc, UpRate: 0.65, BrierSkill: -0.0044, AUC: 0.501}
	h.Analogs.K, h.Analogs.UpRate, h.Analogs.MedianReturn = 64, 0.33, -0.055
	h.Drivers = []engine.Driver{
		{Label: "3-month return", Z: -1.9, Text: "Past 3 months -28.5% — far below normal."},
		{Label: "OBV", Z: 2.1, Text: "On-balance volume shows net selling over 20 days (-0.63) — far below normal for this asset."},
		{Label: "1-month return", Z: -2.9, Text: "Past month -28.4% — far below normal for this asset (-2.9σ). The model learned this has had little effect."},
	}
	return h
}

func report(hs ...engine.HorizonForecast) *engine.Report {
	return &engine.Report{Name: "NVIDIA Corporation", Symbol: "NVDA", Horizons: hs}
}

func TestNoEdgeMonth(t *testing.T) {
	a := explainAt(report(horizon("1m", "no_edge", "NO EDGE", 0.647, 0.619, 0.630, 0.632)), "beginner", asRead)[0]
	if a.Say != "Too close to call for the next month." {
		t.Errorf("say = %q", a.Say)
	}
	if !strings.HasPrefix(a.More, "65% chance it's higher by 16 Dec, about the usual 62%.") || !strings.Contains(a.More, "mostly followed by falls") {
		t.Errorf("more = %q", a.More)
	}
	if a.Tested != "not_proven" || a.TestLabel != "Not proven" || a.Tests != 3386 || a.GuessWord != "up" {
		t.Errorf("tested = %+v", a)
	}
	leads := []string{}
	for _, r := range a.Reasons {
		leads = append(leads, r.Lead)
	}
	want := []string{"No proven edge.", "Days like today leaned lower.", "Most unusual right now.", "The two models disagree.", "News barely moves this forecast."}
	if strings.Join(leads, "|") != strings.Join(want, "|") || a.Shown != 3 {
		t.Errorf("leads = %v, shown %d", leads, a.Shown)
	}
	if got := a.Reasons[0].Text; got != " In 3,386 past tests on NVIDIA this method was right 63.0% of the time; always guessing “up” was right 63.2%." {
		t.Errorf("tests text = %q", got)
	}
	if got := a.Reasons[2].Text; got != " Past month -28.4%, far below normal for this asset." {
		t.Errorf("standout = %q (should pick the largest |z| and drop σ for beginners)", got)
	}
}

func TestAdvancedKeepsNumbers(t *testing.T) {
	a := explainAt(report(horizon("1m", "no_edge", "NO EDGE", 0.647, 0.619, 0.630, 0.632)), "advanced", asRead)[0]
	if !strings.Contains(a.Reasons[0].Text, "0.4% further from what happened than guessing's did, and it gave a rise a higher chance than a fall 50% of the time") || !strings.Contains(a.Reasons[2].Text, "(-2.9σ)") {
		t.Errorf("advanced reasons = %+v", a.Reasons[:3])
	}
}

func TestYearWhereGuessingWins(t *testing.T) {
	h := horizon("1y", "no_edge", "NO EDGE", 0.845, 0.804, 0.634, 0.845)
	h.TargetDate = "2027-11-04"
	a := explainAt(report(h), "beginner", asRead)[0]
	if a.Say != "Usually higher a year on, and this model can't add to that." || !strings.Contains(a.More, "guessing “up” beat this model") || !strings.Contains(a.More, "by 4 Nov 2027") {
		t.Errorf("year: %q / %q", a.Say, a.More)
	}
}

func TestValidatedAndWeak(t *testing.T) {
	cases := []struct {
		status, signal string
		p, base        float64
		want           string
	}{
		{"validated", "BUY", 0.70, 0.55, "Likely higher for the next week."},
		{"validated", "STRONG SELL", 0.35, 0.55, "Likely lower for the next week."},
		{"validated", "SELL", 0.62, 0.75, "A weaker chance of a rise than usual for the next week."},
		{"validated", "BUY", 0.45, 0.35, "A better chance of a rise than usual for the next week."},
		{"validated", "HOLD", 0.56, 0.55, "No clear lean for the next week."},
		{"weak", "LEAN BUY", 0.62, 0.55, "Leaning higher for the next week, but the evidence is weak."},
		{"weak", "HOLD", 0.56, 0.55, "Too close to call for the next week."},
	}
	for _, c := range cases {
		a := explainAt(report(horizon("1w", c.status, c.signal, c.p, c.base, 0.6, 0.55)), "beginner", asRead)[0]
		if a.Say != c.want {
			t.Errorf("%s %s: %q, want %q", c.status, c.signal, a.Say, c.want)
		}
	}
	a := explainAt(report(horizon("1w", "validated", "BUY", 0.70, 0.55, 0.6, 0.55)), "beginner", asRead)[0]
	if !strings.Contains(a.More, "above the usual 55%") || a.TestLabel != "Passed its test" || a.Reasons[0].Lead != "Passed its test on past prices." || !strings.Contains(a.Reasons[0].Text, "not a promise") {
		t.Errorf("validated: %+v", a)
	}
}

// 3,386 month-ahead tests a day apart aren't 3,386 separate months.
func TestOverlappingTestsAreSaid(t *testing.T) {
	h := horizon("1m", "no_edge", "NO EDGE", 0.6, 0.6, 0.6, 0.6)
	h.Validation.Ensemble.NEffective = 161
	if got := explainAt(report(h), "beginner", asRead)[0].Reasons[0].Text; !strings.Contains(got, "amount to about 161 separate months") {
		t.Errorf("tests text = %q", got)
	}
	h.Validation.Ensemble.NEffective = 3386
	if got := explainAt(report(h), "beginner", asRead)[0].Reasons[0].Text; strings.Contains(got, "overlap") {
		t.Errorf("tests that don't overlap: %q", got)
	}
}

func TestYearOfAShareCountsDividends(t *testing.T) {
	rep := report(horizon("1y", "no_edge", "NO EDGE", 0.7, 0.7, 0.7, 0.7))
	for class, want := range map[string]bool{"equity": true, "etf": true, "crypto": false, "index": false} {
		rep.Class = class
		if got := strings.Contains(explainAt(rep, "beginner", asRead)[0].More, "dividends count"); got != want {
			t.Errorf("%s: says dividends count = %v", class, got)
		}
	}
}

func TestEarningsAndOptions(t *testing.T) {
	h := horizon("1d", "no_edge", "NO EDGE", 0.54, 0.527, 0.514, 0.529)
	h.EarningsInside = true
	h.Options = &engine.OptionsView{Expiry: "2026-11-18", ImpliedMove: 0.082, ModelMove: 0.103}
	rep := report(h)
	rep.Earnings = engine.EarningsInfo{Reactions: 67, AvgAbsMove: 0.062, NormalMove: 0.018, Next: &engine.EarningsNext{Date: "2026-11-17"}}
	a := explainAt(rep, "beginner", asRead)[0]
	if !strings.Contains(a.More, "at the next close") || !strings.Contains(a.More, "NVIDIA's earnings report on 17 Nov makes this less predictable") {
		t.Errorf("more = %q", a.More)
	}
	found := map[string]bool{}
	for _, r := range a.Reasons {
		found[r.Lead] = true
	}
	if !found["Earnings widen the range."] || !found["Options traders expect a similar size of move."] {
		t.Errorf("reasons = %+v", a.Reasons)
	}
}

func TestStandoutDropsRawReadingForBeginners(t *testing.T) {
	h := horizon("1m", "no_edge", "NO EDGE", 0.6, 0.6, 0.6, 0.6)
	h.Drivers = h.Drivers[1:2] // only the OBV driver
	if got := explainAt(report(h), "beginner", asRead)[0].Reasons[2].Text; got != " On-balance volume shows net selling over 20 days, far below normal for this asset." {
		t.Errorf("standout = %q", got)
	}
	h.Key, h.Bars, h.EarningsInside = "1y", 252, true
	rep := report(h)
	rep.Earnings = engine.EarningsInfo{Reactions: 67, AvgAbsMove: 0.062, NormalMove: 0.018, Next: &engine.EarningsNext{Date: "2026-11-17"}}
	for _, r := range explainAt(rep, "beginner", asRead)[0].Reasons {
		if r.Lead == "Earnings widen the range." {
			t.Error("a single report shouldn't be a headline reason for the one-year view")
		}
	}
}

func TestUnavailableSkipped(t *testing.T) {
	h := horizon("1y", "", "", 0, 0, 0, 0)
	h.Available = false
	if got := explainAt(report(h), "beginner", asRead); len(got) != 0 {
		t.Errorf("unavailable horizon explained: %+v", got)
	}
}

// "Always guessing" is scored on the outcome that was common in training. If
// prices then rose 48% of the time and that guess was right 48%, it said up.
func TestGuessWordMatchesItsScore(t *testing.T) {
	h := horizon("1w", "no_edge", "NO EDGE", 0.5, 0.52, 0.5, 0.48)
	h.Validation.Ensemble.UpRate = 0.48
	if a := explainAt(report(h), "beginner", asRead)[0]; a.GuessWord != "up" {
		t.Errorf("guess word %q; always guessing down was right 52%%, not 48%%", a.GuessWord)
	}
	h.Validation.Ensemble.BaseAccuracy = 0.52
	if a := explainAt(report(h), "beginner", asRead)[0]; a.GuessWord != "down" {
		t.Errorf("guess word %q", a.GuessWord)
	}
}

// 70% likely to rise isn't "leaning lower" just because 80% is usual.
func TestBelowUsualIsNotLower(t *testing.T) {
	a := explainAt(report(horizon("1y", "weak", "LEAN UP", 0.70, 0.80, 0.6, 0.6)), "beginner", asRead)[0]
	if a.Say != "A weaker chance of a rise than usual for the next year, but the evidence is weak." {
		t.Errorf("say = %q", a.Say)
	}
}

func TestOptionsMoveIsToTheTargetDate(t *testing.T) {
	h := horizon("1m", "no_edge", "NO EDGE", 0.5, 0.5, 0.5, 0.5)
	h.Options = &engine.OptionsView{Expiry: "2027-01-15", ImpliedMove: 0.08, ModelMove: 0.08}
	rep := report(h)
	rep.Replay = &engine.ReplayInfo{}
	var all string
	for _, r := range explainAt(rep, "beginner", asRead)[0].Reasons {
		all += r.Lead + r.Text + "\n"
	}
	if !strings.Contains(all, "±8.0% by 16 Dec;") {
		t.Errorf("the implied move is scaled to the target date, not the expiry: %s", all)
	}
	if !strings.Contains(all, "News isn't part of a replay.") || strings.Contains(all, "barely moves") {
		t.Errorf("a replay has no news to judge: %s", all)
	}
}

func TestUncalibratedForecastIsCalledRough(t *testing.T) {
	h := engine.HorizonForecast{Key: "1y", Bars: 252, TargetDate: "2027-12-16", Available: true, Status: "weak", PUp: 0.7, BaseRate: 0.7}
	rough := func() bool {
		return strings.Contains(Explain(&engine.Report{Symbol: "X", Horizons: []engine.HorizonForecast{h}}, "beginner")[0].More, "treat it as a rough figure")
	}
	if rough() {
		t.Error("a calibrated forecast is called rough")
	}
	h.CalibrationNote = "This probability is not calibrated."
	if !rough() {
		t.Error("the reader isn't told the forecast is uncalibrated")
	}
}
