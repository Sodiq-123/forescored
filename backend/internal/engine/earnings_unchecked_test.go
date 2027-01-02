package engine

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

func company(checkedTo string, evs ...earnings.Event) (*prepared, string) {
	dates := weekdaysFrom("2022-01-03", 500)
	return &prepared{covered: true, class: market.ClassEquity, checkedTo: checkedTo, events: evs, mat: &features.Matrix{Dates: dates, Close: flat(len(dates))}}, dates[len(dates)-1]
}

func dated(date string) earnings.Event {
	return earnings.Event{Date: date, Time: "after", EPS: math.NaN(), Forecast: math.NaN(), SurprisePct: math.NaN()}
}

// No report on record says that none is due only up to the day we checked to.
func TestNoRowIsNotNoReport(t *testing.T) {
	p, last := company("")
	month := func(info EarningsInfo) *HorizonForecast {
		hf := &HorizonForecast{Bars: 21, TargetDate: addDays(last, 30), Size: &SizeView{}, Range: &RangeView{Shown: true, Note: "Held 80%."}}
		applyEarnings(hf, info, 1)
		return hf
	}
	for _, c := range []struct {
		name, checkedTo, says string
		covered               bool
	}{
		{"never checked", "", "We couldn't check whether an earnings report is due", true},
		{"checked part of the way", addDays(last, 10), "We could only check for earnings reports up to", true},
		{"checked past the end", addDays(last, 45), "", true},
		{"not in the calendar", "", "We have no earnings dates for this company", false},
	} {
		p.checkedTo, p.covered = c.checkedTo, c.covered
		info := buildEarnings(p, "2010-01-01")
		hf := month(info)
		if hf.EarningsUnchecked != (c.says != "") || hf.Size.Unchecked != hf.EarningsUnchecked || !strings.HasPrefix(hf.EarningsNote, c.says) {
			t.Errorf("%s: unchecked %v, %q", c.name, hf.EarningsUnchecked, hf.EarningsNote)
		}
		// A range is quoted with its record only as far as the record fits. That
		// of a company we never have dates for was made without them too.
		if caveat := strings.Contains(hf.Range.Note, "This time we couldn't check"); caveat != (c.says != "" && c.covered) {
			t.Errorf("%s: range note %q", c.name, hf.Range.Note)
		}
	}
	p.class = market.ClassETF
	if hf := month(buildEarnings(p, "")); hf.EarningsUnchecked {
		t.Error("funds don't report earnings")
	}
}

func TestStaleDateIsOnlyAnEstimate(t *testing.T) {
	p, last := company("")
	ev := dated(addDays(last, 7))
	ev.Stale, ev.Listed = true, addDays(last, -35)
	p.events = []earnings.Event{ev}
	info := buildEarnings(p, "2010-01-01")
	if n := info.Next; n == nil || !n.Estimated || n.ListedOn != ev.Listed {
		t.Fatalf("next = %+v", n)
	}
	hf := &HorizonForecast{Bars: 21, TargetDate: addDays(last, 30), Range: &RangeView{}}
	applyEarnings(hf, info, 1.4)
	if !hf.EarningsUnchecked || !hf.EarningsInside || !strings.Contains(hf.EarningsNote, "It may have moved") || !strings.Contains(hf.EarningsNote, "40% wider") || strings.Contains(hf.EarningsNote, "is due before then, on") {
		t.Errorf("%+v", hf)
	}
	year := &HorizonForecast{Bars: 252, TargetDate: addDays(last, 365)}
	if applyEarnings(year, info, 1); year.EarningsUnchecked || year.EarningsNote != "A year holds about four earnings reports." {
		t.Errorf("a year ahead: %+v", year)
	}
	// Once passed, it is no proof that a report came out.
	ev.Date = addDays(last, -14)
	p.events = []earnings.Event{ev}
	if info := buildEarnings(p, "2010-01-01"); len(info.History) != 0 {
		t.Errorf("history: %+v", info.History)
	}
}

func TestExpectedReport(t *testing.T) {
	last := "2026-12-30"
	for _, c := range []struct {
		name, want string
		dates      []string
	}{
		{"last year's date, same weekday", "2027-01-12", []string{"2026-01-13", "2026-04-14", "2026-10-13"}},
		{"this quarter's came early", "2027-04-13", []string{"2026-01-05", "2026-04-14", "2026-12-29"}},
		{"it should be out by now", "", []string{"2025-12-23", "2026-03-24", "2026-09-29"}},
		{"nothing to go by", "", nil},
	} {
		var evs []earnings.Event
		for _, d := range c.dates {
			evs = append(evs, dated(d))
		}
		if got := expectedReport(evs, last); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Nasdaq's fresh answer beats last year's date, both when it lists a report and when it lists none.
func TestFresherSourceWins(t *testing.T) {
	p, last := company("")
	was, listed := dated(addDays(last, 10-364)), dated(addDays(last, 14))
	p.events = []earnings.Event{was}
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || !n.Estimated || n.Date != addDays(last, 10) || n.ListedOn != "" {
		t.Errorf("alone, last year's date counts: %+v", n)
	}
	p.checkedTo = addDays(last, 45)
	if n := buildEarnings(p, "2010-01-01").Next; n != nil {
		t.Errorf("nothing is listed there: %+v", n)
	}
	p.events = append(p.events, listed)
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.Estimated || n.Date != listed.Date {
		t.Errorf("the listed date wins: %+v", n)
	}
}

// A date Alpha Vantage lists beats older sources, but never counts as checked.
func TestPlannedDateIsABetterEstimate(t *testing.T) {
	p, last := company("")
	p.events = []earnings.Event{dated(addDays(last, 10-364))}
	p.planned = &earnings.Planned{Date: addDays(last, 14), Time: "unknown", Listed: last}
	info := buildEarnings(p, "2010-01-01")
	if n := info.Next; n == nil || !n.Planned || !n.Estimated || n.Date != addDays(last, 14) || n.ListedOn != last {
		t.Errorf("it beats last year's date: %+v", n)
	}
	hf := HorizonForecast{Key: "1m", Bars: 21, TargetDate: addDays(last, 30)}
	applyEarnings(&hf, info, 1)
	if !hf.EarningsUnchecked || !hf.EarningsInside || !strings.Contains(hf.EarningsNote, "Alpha Vantage expects") {
		t.Errorf("a report is expected inside, unconfirmed: %+v", hf)
	}
	stale := dated(addDays(last, 7))
	stale.Stale, stale.Listed = true, addDays(last, -30)
	p.events = append(p.events, stale)
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || !n.Planned {
		t.Errorf("it beats an old Nasdaq listing: %+v", n)
	}
	p.events[1].Stale = false
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.Planned || n.Estimated {
		t.Errorf("a fresh Nasdaq listing beats it: %+v", n)
	}
	p.events, p.checkedTo = p.events[:1], addDays(last, 45)
	if n := buildEarnings(p, "2010-01-01").Next; n != nil {
		t.Errorf("Nasdaq checked that day and lists nothing: %+v", n)
	}
	p.checkedTo, p.planned.Date = "", addDays(last, -1)
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.Planned {
		t.Errorf("a date that has passed is no use: %+v", n)
	}
}

func TestSizeLineQuotesItsOwnStrength(t *testing.T) {
	z := &SizeView{Tested: true, Limit: 0.05, PBig: 0.25, Unchecked: true, Record: &pooled.WarnRecord{Follows: 0.41, Normal: 0.2}}
	hf := &HorizonForecast{Size: z}
	if s := sizeLine(hf); strings.Contains(s, "came true") || !strings.Contains(s, "couldn't confirm the date of its next earnings report") {
		t.Errorf("no warning, so no record: %s", s)
	}
	z.PBig, z.Bigger = 0.31, true
	if s := sizeLine(hf); strings.Contains(s, "41%") || strings.Contains(s, "came true") {
		t.Errorf("the average of every warning was quoted: %s", s)
	}
	due := true
	z.Like = &pooled.WarnBand{From: 0.30, To: 0.35, N: 500, Follows: 0.29, Report: &due}
	if s := sizeLine(hf); !strings.Contains(s, "31% chance") || !strings.Contains(s, "warnings about this strong, with an earnings report probably due, came true 29%") {
		t.Error(s)
	}
	z.Like.Outside = true
	if s := sizeLine(hf); !strings.Contains(s, "warnings about this strong on other large US shares, with an earnings report probably due, came true 29%") {
		t.Errorf("whose record it is: %s", s)
	}
	z.Tested, hf.SizeNote = false, "It costs under $5."
	if s := sizeLine(hf); !strings.Contains(s, hf.SizeNote) || strings.Contains(s, "31%") {
		t.Errorf("untested, so no chance: %s", s)
	}
}

// Bitcoin's 29.8% was shown as 30% beside "we write it from 30%", unwritten.
func TestJustShortOfAWarning(t *testing.T) {
	for p, want := range map[float64]string{0.2979: "29.7%", 0.29999: "29.9%", 0.30: "30%", 0.294: "29%", 0.304: "30%"} {
		if got := (&SizeView{PBig: p}).Chance(); got != want {
			t.Errorf("%v: %s, want %s", p, got, want)
		}
	}
}

func TestHowOftenFollowsTheRecord(t *testing.T) {
	r := func(held, below float64) *vol.Range {
		rec := vol.Record{N: 300, Separate: 60, From: "2010-01-01", Held: held, HeldLow: held - 0.1, HeldHigh: held + 0.1, Below: below}
		return &vol.Range{Record: rec, Reports: &rec, Quantiles: map[string]float64{"p10": -0.1, "p90": 0.1}}
	}
	// A company whose own reports held 88% may not say better than all of them since 2022.
	v := viewRange("1m", r(0.88, 0.05))
	if !v.Shown || v.Often != 0.758 || howOften(v.Often) != "about 3 times in 4" || !strings.Contains(v.Note, "since 2022, it was 76%") {
		t.Errorf("%+v", v)
	}
	if v.HighHolds > 0.88 || v.LowHolds > 0.89 {
		t.Errorf("the edges still claim nine in ten: %+v", v)
	}
	if v := viewRange("1m", r(0.74, 0.13)); v.Often != 0.74 || strings.Contains(v.Note, "2022") {
		t.Errorf("its own worse record counts: %+v", v)
	}
	plain := r(0.8, 0.1)
	plain.Reports = nil
	if v := viewRange("1w", plain); v.Often != 0.8 || math.Abs(v.HighHolds-0.9) > 1e-9 || howOften(v.Often) != "8 times in 10" {
		t.Errorf("without a report: %+v", v)
	}
	// Widened for a warning, the record is that of such days, not of every day.
	warned := r(0.9, 0.04)
	warned.Reports, warned.Warned = nil, 1.15
	if v := viewRange("1d", warned); v.Often != sinceWarnings.held || v.LowHolds != 1-sinceWarnings.below || !strings.Contains(v.Note, "15% wider") {
		t.Errorf("with a warning: %+v", v)
	}
	if got := howOften(0.9); got != "about 9 times in 10" { // a year ahead
		t.Error(got)
	}
}

func TestRequalify(t *testing.T) {
	saved := func(method int) *Report {
		return &Report{Method: method, Headline: "1d: BUY", Ranks: []pooled.SymbolRank{{Status: "validated"}},
			Horizons: []HorizonForecast{{Key: "1d", Available: true, PUp: 0.6, Status: "validated", Signal: "BUY", Conviction: 40, Risk: RiskPlan{SuggestedSize: 0.1},
				Standing: Standing{Status: "validated"}, Size: &SizeView{Usual: 0.02, Tested: true, Bigger: true, PBigger: 0.7, Base: 0.5}}}}
	}
	old := saved(2)
	old.Requalify()
	h := old.Horizons[0]
	if h.Status != "no_edge" || h.Standing.Status != "no_edge" || Called(h.Signal) || h.Risk.SuggestedSize != 0 || h.Size.SaysBigger() || h.SizeNote == "" || strings.Contains(old.Headline, "BUY") {
		t.Errorf("an older method's pass still shows: %+v", h)
	}
	if h.PUp != 0.6 || h.Size.Usual != 0.02 {
		t.Errorf("its numbers changed: %+v", h)
	}
	now := saved(Method)
	now.Requalify()
	if now.Horizons[0].Status != "validated" || !now.Horizons[0].Size.Tested {
		t.Errorf("today's method lost its pass: %+v", now.Horizons[0])
	}
	if len(old.Ranks)+len(now.Ranks) != 0 {
		t.Error("a ranking judged by older rules still shows")
	}
}

func TestWarningsReadTheEstimate(t *testing.T) {
	dates := []string{"2026-01-13", "2026-10-13"}
	if got := withNext(dates, &EarningsNext{Date: "2027-01-12"}); !slices.Equal(got, []string{"2026-01-13", "2026-10-13", "2027-01-12"}) {
		t.Error(got)
	}
	if got := withNext(dates, &EarningsNext{Date: "2026-10-13"}); len(got) != 2 {
		t.Error(got)
	}
}
