package today

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/plain"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/token"
)

var now = time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)

func rep(name string, chg float64, earnings string) *engine.Report {
	r := &engine.Report{Name: name, Price: 100, Change1d: chg, GeneratedAt: now.Add(-2 * time.Hour)}
	for _, k := range Horizons {
		r.Horizons = append(r.Horizons, engine.HorizonForecast{Key: k, Available: true, PUp: 0.55, BaseRate: 0.53, Status: "no_edge", Signal: "NO EDGE",
			ReturnRange: map[string]float64{"p10": -0.05, "p50": 0.01, "p90": 0.07}})
	}
	if earnings != "" {
		r.Earnings = engine.EarningsInfo{Next: &engine.EarningsNext{Date: earnings}, Reactions: 67, AvgAbsMove: 0.061, NormalMove: 0.02}
	}
	return r
}

func base() Input {
	return Input{
		Now: now, Level: "beginner", Horizon: "1m", Profile: "done",
		Assets: []Asset{
			{Symbol: "NVDA", Report: rep("NVIDIA Corporation", -0.008, "2026-11-18")},
			{Symbol: "AAPL", Report: rep("Apple Inc.", 0.015, "")},
			{Symbol: "SPY", Report: rep("State Street SPDR S&P 500 ETF Trust", -0.004, "")},
		},
		Tokens: []token.Brief{{Address: "pumpaddr", Symbol: "PUMP", Verdict: "Very high risk", Change24h: -0.05, Top10: 0.6}},
		Steps:  map[string]StepState{},
	}
}

func TestBriefingLines(t *testing.T) {
	got := Build(base())
	if got.Title != "Today at a glance" {
		t.Errorf("title without a previous visit = %q", got.Title)
	}
	tags := []string{}
	for _, l := range got.Lines {
		tags = append(tags, l.Tag)
	}
	if strings.Join(tags, ",") != "EARNINGS,RISK,MOVES,SIGNALS" {
		t.Fatalf("tags = %v", tags)
	}
	l := got.Lines
	if l[0].Strong != "NVIDIA reports tomorrow." || !strings.Contains(l[0].Text, "67 reports") || !strings.Contains(l[0].Text, "6.1%") {
		t.Errorf("earnings line = %+v", l[0])
	}
	if l[1].Strong != "PUMP fell 5% and still rates very high risk." || !strings.Contains(l[1].Text, "60%") {
		t.Errorf("risk line = %+v", l[1])
	}
	if l[2].Text != "Apple rose 1.5% on the last trading day. Everything else moved less than 1%." {
		t.Errorf("moves line = %q", l[2].Text)
	}
	if !strings.HasPrefix(l[3].Text, "We can't say which way") {
		t.Errorf("signals line = %q", l[3].Text)
	}
	seen := now.Add(-48 * time.Hour)
	in := base()
	in.LastSeen = &seen
	if Build(in).Title != "Since you last looked" {
		t.Error("title with a previous visit")
	}
}

func TestAdvancedVoice(t *testing.T) {
	in := base()
	in.Level = "advanced"
	l := Build(in).Lines
	if !strings.Contains(l[0].Text, "±6.1%") || !strings.Contains(l[0].Text, "ordinary") {
		t.Errorf("advanced earnings text = %q", l[0].Text)
	}
	if l[3].Text != "No direction forecast on your list passed its test, at any distance." {
		t.Errorf("advanced signals text = %q", l[3].Text)
	}
}

func TestStaleDataLine(t *testing.T) {
	in := base()
	for i := range in.Assets {
		in.Assets[i].Report.GeneratedAt = now.Add(-19 * 24 * time.Hour)
	}
	l := Build(in).Lines
	last := l[len(l)-1]
	if last.Tag != "DATA" || !strings.Contains(last.Text, "29 October") {
		t.Errorf("stale line = %+v", last)
	}
}

func TestEarningsStepDependsOnHolding(t *testing.T) {
	s := Build(base()).Step
	if s == nil || s.ID != "earnings:NVDA:2026-11-18" || s.Title != "See how NVIDIA usually moves after its reports." || !strings.HasPrefix(s.Body, "It reports tomorrow. Over its last 67") || !strings.HasSuffix(s.Link, "#earnings") {
		t.Fatalf("not held: %+v", s)
	}
	in := base()
	in.Open = []Position{{ID: 4, Symbol: "NVDA"}}
	s = Build(in).Step
	if !strings.HasPrefix(s.Title, "Set a plan for your NVIDIA position before its report tomorrow") || s.Link != "/journal" {
		t.Errorf("held without stop: %+v", s)
	}
	in.Open[0].HasStop = true
	if s = Build(in).Step; !strings.HasPrefix(s.Title, "Check your NVIDIA plan") {
		t.Errorf("held with stop: %+v", s)
	}
}

func TestSkipAndDone(t *testing.T) {
	in := base()
	in.Steps["earnings:NVDA:2026-11-18"] = StepState{SkippedToday: true}
	s := Build(in).Step
	if s == nil || s.ID != "earnings:NVDA:2026-11-18" || !s.Skipped {
		t.Fatalf("a skipped step should come back marked, not be replaced: %+v", s)
	}
	in.Steps["earnings:NVDA:2026-11-18"] = StepState{Done: true}
	s = Build(in).Step
	if s == nil || s.ID != "learn:no-signal" {
		t.Fatalf("after done, the next suggestion should show: %+v", s)
	}
	in.Steps["learn:no-signal"] = StepState{Done: true}
	if s = Build(in).Step; s != nil {
		t.Errorf("nothing left should mean no step, got %+v", s)
	}
}

func TestEmptyWatchlist(t *testing.T) {
	got := Build(Input{Now: now, Level: "beginner", Profile: "done", Steps: map[string]StepState{}})
	if got.Step == nil || got.Step.ID != "watch:first" {
		t.Errorf("step = %+v", got.Step)
	}
	if len(got.Lines) != 0 || got.Rows == nil || got.Tokens == nil || got.Lines == nil {
		t.Errorf("an empty list should give empty, non-nil sections: %+v", got)
	}
}

func TestEarningsWindow(t *testing.T) {
	in := base()
	in.Assets[0].Report.Earnings.Next.Date = "2026-11-21" // Saturday, 4 days out
	got := Build(in)
	if got.Lines[0].Strong != "NVIDIA reports on Saturday." {
		t.Errorf("4 days out should be in the briefing: %+v", got.Lines[0])
	}
	if got.Step != nil && strings.HasPrefix(got.Step.ID, "earnings:") {
		t.Errorf("4 days out is too early for the step: %+v", got.Step)
	}
	in.Assets[0].Report.Earnings.Next.Date = "2026-11-16"
	if Build(in).Lines[0].Tag == "EARNINGS" {
		t.Error("past dates should be ignored")
	}
}

func TestRowsAndTokens(t *testing.T) {
	in := base()
	in.Assets = append(in.Assets, Asset{Symbol: "NEW"})
	got := Build(in)
	if len(got.Rows) != 4 || got.Rows[3].Analysed || len(got.Rows[0].Ranges) != 4 {
		t.Fatalf("rows = %+v", got.Rows)
	}
	if l := got.Lines[len(got.Lines)-1]; l.Tag != "NEW" || l.Text != "NEW hasn't been analysed yet. It takes a minute or two after adding." {
		t.Errorf("waiting line = %+v", l)
	}
	r := got.Rows[0].Ranges[2]
	if r.Key != "1m" || r.P10 != -0.05 || r.P90 != 0.07 || r.Base != 0.53 || r.Verdict != "No edge over the usual" {
		t.Errorf("range = %+v", r)
	}
	if got.Rows[0].Name != "NVIDIA" || got.Rows[1].Name != "Apple" || got.Rows[2].Name != "SPY" {
		t.Errorf("short names = %q, %q", got.Rows[0].Name, got.Rows[1].Name)
	}
	if tk := got.Tokens[0]; tk.Level != 4 || tk.Label != "Very high risk" {
		t.Errorf("token = %+v", tk)
	}
}

func TestEarningsTiming(t *testing.T) {
	in := base()
	in.Assets[0].Report.Earnings.Next.Time = "after"
	got := Build(in)
	if got.Lines[0].Strong != "NVIDIA reports tomorrow, after the market closes." || !strings.HasPrefix(got.Step.Body, "It reports tomorrow, after the market closes. ") {
		t.Errorf("timing: %q / %q", got.Lines[0].Strong, got.Step.Body)
	}
}

func TestShortNames(t *testing.T) {
	for in, want := range map[string]string{"Bitcoin USD": "Bitcoin", "NVIDIA Corporation": "NVIDIA", "Apple Inc.": "Apple", "Alphabet Inc. Class A": "Alphabet Inc. Class A", "State Street SPDR S&P 500 ETF Trust": "X"} {
		if got := plain.Short(in, "X"); got != want {
			t.Errorf("shortName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTokenDropStep(t *testing.T) {
	in := base()
	in.Assets = nil
	in.Tokens[0].Change24h = -0.22
	s := Build(in).Step
	if s == nil || s.ID != "token-drop:pumpaddr:2026-11-17" || !strings.Contains(s.Body, "22%") {
		t.Errorf("step = %+v", s)
	}
}

func TestMovesDontHideOthers(t *testing.T) {
	in := base()
	in.Assets = []Asset{{Symbol: "A", Report: rep("Aco Inc.", 0.05, "")}, {Symbol: "B", Report: rep("Bco Inc.", -0.04, "")}, {Symbol: "C", Report: rep("Cco Inc.", 0.03, "")}}
	l, _ := moves(in.Assets)
	if l.Text != "Aco rose 5%, Bco fell 4% on the last trading day. 1 more moved 1% or more." {
		t.Errorf("a 3%% move was hidden: %q", l.Text)
	}
}

func TestMixedSignals(t *testing.T) {
	in := base()
	set := func(i int, sig string) {
		in.Assets[i].Report.Horizons[0].Status, in.Assets[i].Report.Horizons[0].Signal = "validated", sig
	}
	set(0, "BUY")
	line := func() Line {
		for _, l := range Build(in).Lines {
			if l.Tag == "SIGNALS" {
				return l
			}
		}
		return Line{}
	}
	if l := line(); l.Tone != "up" || l.Text != "NVIDIA: a lean up for the next trading day, from a model that passed its test." {
		t.Errorf("one buy: %+v", l)
	}
	set(0, "STRONG SELL")
	if l := line(); l.Tone != "down" || l.Text != "NVIDIA: a strong lean down for the next trading day, from a model that passed its test." {
		t.Errorf("one strong sell: %+v", l)
	}
	set(0, "BUY")
	set(1, "SELL")
	if l := line(); l.Tone != "muted" {
		t.Errorf("a buy and a sell shouldn't be coloured as one direction: %+v", l)
	}
}

func TestStopStepNamesTokens(t *testing.T) {
	addr := "7GCihgDB8fe6KNjn2MYtkzZcRjQy3t9GHdC8uHYmW2hr"
	in := base()
	in.Assets = nil
	in.Open = []Position{{ID: 1, Symbol: addr}}
	if s := Build(in).Step; s.Title != "Add a stop to your 7GCihg… trade." {
		t.Errorf("unwatched token: %q", s.Title)
	}
	in.Tokens[0].Address = addr
	if s := Build(in).Step; s.Title != "Add a stop to your PUMP trade." {
		t.Errorf("watched token: %q", s.Title)
	}
}

func TestRowCarriesClosesAndSize(t *testing.T) {
	r := rep("NVIDIA Corporation", -0.039, "")
	r.Class, r.AsOf = "stock", "2026-11-16"
	for i := range 40 {
		r.Chart.Dates = append(r.Chart.Dates, "d")
		r.Chart.Close = append(r.Chart.Close, float64(i))
	}
	r.Horizons[0].Size = &engine.SizeView{PBigger: 0.61, Base: 0.51, Tested: true}
	r.Horizons[1].Size = &engine.SizeView{PBigger: 0.60, Base: 0.51, Tested: true}
	r.Horizons[2].Size = &engine.SizeView{PBigger: 0.90, Base: 0.51}
	got := Build(Input{Now: now, Assets: []Asset{{Symbol: "NVDA", Report: r}}}).Rows[0]
	if len(got.Closes) != 30 || got.Closes[0].Price != 10 || got.Closes[29].Price != 39 || got.Class != "stock" || got.AsOf != "2026-11-16" {
		t.Errorf("row = %+v", got)
	}
	// Ten points above usual is said, less isn't, and an untested model says nothing.
	for i, want := range []bool{true, false, false, false} {
		if got.Ranges[i].Bigger != want {
			t.Errorf("%s: bigger = %v, want %v", got.Ranges[i].Key, got.Ranges[i].Bigger, want)
		}
	}
}

func TestMarked(t *testing.T) {
	big := &engine.SizeView{PBigger: 0.77, Base: 0.51, Usual: 0.016, Tested: true}
	dull := &engine.SizeView{PBigger: 0.53, Base: 0.51, Usual: 0.016, Tested: true}
	for name, c := range map[string]struct {
		in   Scored
		want Marked
	}{
		"first method leans up, fell":      {Scored{Method: 1, Signal: "NO EDGE", PUp: 0.53, Return: -0.04}, Marked{Said: "up", Chance: 0.53}},
		"first method leans down, fell":    {Scored{Method: 1, Signal: "NO EDGE", PUp: 0.4, Return: -0.04}, Marked{Said: "down", Chance: 0.6, Right: true}},
		"calls up, rose":                   {Scored{Method: 2, Signal: "BUY", PUp: 0.6, Return: 0.01, Size: big}, Marked{Said: "up", Chance: 0.6, Right: true}},
		"calls down though 1 method, rose": {Scored{Method: 1, Signal: "SELL", PUp: 0.4, Return: 0.01}, Marked{Said: "down", Chance: 0.6}},
		"bigger, was":                      {Scored{Method: 2, Signal: "NO EDGE", PUp: 0.6, Return: -0.04, Size: big}, Marked{Said: "bigger", Chance: 0.77, Right: true}},
		"bigger, was calm":                 {Scored{Method: 2, Signal: "NO EDGE", PUp: 0.6, Return: 0.004, Size: big}, Marked{Said: "bigger", Chance: 0.77}},
		"said nothing":                     {Scored{Method: 2, Signal: "NO EDGE", PUp: 0.6, Return: 0.004, Size: dull}, Marked{}},
	} {
		c.in.Symbol, c.in.Date = "NVDA", "2026-11-16"
		c.want.Symbol, c.want.Name, c.want.Date, c.want.Return = "NVDA", "NVDA", c.in.Date, c.in.Return
		got := marked(Input{Now: now, Assets: []Asset{{Symbol: "NVDA"}, {Symbol: "SPY"}}, Scored: []Scored{c.in}})
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	old := Input{Now: now, Assets: []Asset{{Symbol: "NVDA"}}, Scored: []Scored{{Symbol: "NVDA", Date: "2026-11-01"}}}
	if got := marked(old); got == nil || len(got) != 0 {
		t.Errorf("an old result = %+v, want an empty list", got)
	}
}

// A verdict this page doesn't know must never read as the mildest one.
func TestUnknownVerdictIsNotMild(t *testing.T) {
	for v, want := range map[string]int{"": 0, "Something new": 0, "Not fully checked": 2, "Fewer warning signs (still a high-risk asset class)": 1, "Very high risk": 4} {
		if got, words := riskLevel(v); got != want || (want != 1 && strings.Contains(words, "Fewer")) {
			t.Errorf("%q reads as %d, %q", v, got, words)
		}
	}
}

func TestBigMoves(t *testing.T) {
	record := &pooled.WarnRecord{Follows: 0.43, Normal: 0.2}
	warn := func(p float64, tested bool) *engine.SizeView {
		return &engine.SizeView{Usual: 0.01, Limit: 0.05, PBig: p, Tested: tested, Record: record}
	}
	asset := func(sym, target string, sizes ...*engine.SizeView) Asset {
		r := rep(sym, 0, "")
		for i := range r.Horizons {
			r.Horizons[i].TargetDate, r.Horizons[i].Size = target, nil
			if i < len(sizes) {
				r.Horizons[i].Size = sizes[i]
			}
		}
		return Asset{Symbol: sym, Report: r}
	}
	day := now.Format(time.DateOnly)
	reports := asset("REPORTS", day, nil, warn(0.62, true))
	due := true
	reports.Report.Horizons[1].Size.Like = &pooled.WarnBand{From: 0.5, To: 1, Follows: 0.61, Report: &due}
	reports.Report.Earnings.Next = &engine.EarningsNext{Date: day}
	over := asset("OVER", day, warn(0.9, true))
	over.Report.Horizons[0].RunOut = true
	got := Build(Input{Now: now, Assets: []Asset{
		asset("LIKELY", day, warn(0.35, true), warn(0.7, true)),
		asset("CALM", day, warn(0.29, true)),
		asset("UNTESTED", day, warn(0.9, false)),
		over,
		asset("OLD-METHOD", day, &engine.SizeView{PBigger: 0.9, Base: 0.5, Tested: true}),
		{Symbol: "WAITING"},
		reports,
	}}).BigMoves
	if len(got) != 2 || got[0].Symbol != "REPORTS" || got[0].Report != day || got[1].Symbol != "LIKELY" || got[1].Horizon != "1d" || got[1].Report != "" {
		t.Fatalf("warnings: %+v", got)
	}
	if b := got[1]; b.Chance != 0.35 || b.Follows != 0 || b.Normal != 0.2 || math.Abs(b.Limit-math.Expm1(0.05)) > 1e-12 {
		t.Errorf("one with no record of its strength must not quote the average of all: %+v", b)
	}
	if b := got[0]; b.Follows != 0.61 || b.LikeFrom != 0.5 || b.LikeTo != 1 || b.LikeReport == nil || !*b.LikeReport {
		t.Errorf("its record: %+v", b)
	}
}

// A forecast that has run out is no reason to act, and shows as over.
func TestARunOutForecastIsNoSignal(t *testing.T) {
	in := base()
	in.Horizon = "1d"
	h := &in.Assets[0].Report.Horizons[0]
	h.Status, h.Signal, h.PUp = "validated", "BUY", 0.7
	h.Size = &engine.SizeView{Usual: 0.01, Limit: 0.05, PBig: 0.9, Tested: true, Record: &pooled.WarnRecord{Follows: 0.43, Normal: 0.2}}
	says := func() bool {
		for _, l := range Build(in).Lines {
			if strings.Contains(l.Strong+l.Text, "passed its test") {
				return true
			}
		}
		return false
	}
	if !says() || !Build(in).Rows[0].Ranges[0].Bigger {
		t.Fatal("a live signal isn't mentioned")
	}
	h.RunOut = true
	if g := Build(in).Rows[0].Ranges[0]; says() || !g.RunOut || g.Bigger {
		t.Errorf("a run-out forecast still counts: %+v", g)
	}
}

// A date nobody confirmed is no news of a report, and no date is no all-clear.
func TestSaysWhenReportsWereNotChecked(t *testing.T) {
	in := base()
	e := &in.Assets[0].Report.Earnings
	e.Covered, e.Next.Estimated = true, true
	for _, c := range []struct {
		checkedTo string
		says      bool
	}{{"", true}, {"2026-11-20", true}, {"2027-01-01", false}} {
		e.CheckedTo = c.checkedTo
		var got []string
		for _, l := range Build(in).Lines {
			if l.Tag == "EARNINGS" {
				got = append(got, l.Strong)
			}
		}
		if want := "We couldn't check whether NVIDIA will report in the next week."; c.says != (len(got) == 1 && got[0] == want) || !c.says && len(got) > 0 {
			t.Errorf("checked to %q: %q", c.checkedTo, got)
		}
	}
	if s := Build(in).Step; s != nil && strings.HasPrefix(s.ID, "earnings:") {
		t.Errorf("a step rests on an unconfirmed date: %+v", s)
	}
}
