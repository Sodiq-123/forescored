package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/news"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

func weekdaysFrom(start string, n int) []string {
	d, _ := time.Parse("2006-01-02", start)
	var out []string
	for ; len(out) < n; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d.Format("2006-01-02"))
		}
	}
	return out
}

func flat(n int) []float64 {
	c := make([]float64, n)
	for i := range c {
		c[i] = 100
	}
	return c
}

func TestHideLaterResults(t *testing.T) {
	ev := func(date, timing string) earnings.Event {
		return earnings.Event{Date: date, Time: timing, EPS: 1, Forecast: 0.9, SurprisePct: 11}
	}
	evs := []earnings.Event{ev("2024-01-31", "after"), ev("2024-02-01", "pre"), ev("2024-02-01", "after"), ev("2024-02-01", "unknown"), ev("2024-02-02", "pre")}
	hideLaterResults(evs, "2024-02-01")
	for i, hidden := range []bool{false, false, true, true, true} {
		e := evs[i]
		if math.IsNaN(e.EPS) != hidden || math.IsNaN(e.SurprisePct) != hidden || math.IsNaN(e.Forecast) != hidden {
			t.Errorf("%s %s: %+v, hidden should be %v", e.Date, e.Time, e, hidden)
		}
	}
}

// A replay must see the report that was coming up then (and widen its range
// for it), never one from the real calendar years later.
func TestReplayNextEarnings(t *testing.T) {
	dates := weekdaysFrom("2022-01-03", 500)
	last := dates[len(dates)-1]
	next := addDays(last, 7)
	p := &prepared{asOf: last, covered: true, mat: &features.Matrix{Dates: dates, Close: flat(len(dates))},
		events: []earnings.Event{
			{Date: next, Time: "after", EPS: math.NaN(), Forecast: math.NaN(), SurprisePct: math.NaN()},
			{Date: "2099-01-05", Time: "after", EPS: math.NaN(), Forecast: math.NaN(), SurprisePct: math.NaN()},
		}}
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.Date != next || n.BarsAway != 6 {
		t.Errorf("next = %+v, want %s, 6 bars away", n, next)
	}
	p.events = p.events[1:]
	if n := buildEarnings(p, "2010-01-01").Next; n != nil {
		t.Errorf("replay announced a report from the distant future: %+v", n)
	}
}

// The morning after an after-hours report, the coming bar holds the jump even
// though the report is dated yesterday and its result is out.
func TestLastNightsReportIsStillAhead(t *testing.T) {
	dates := weekdaysFrom("2022-01-03", 500)
	p := &prepared{covered: true, mat: &features.Matrix{Dates: dates, Close: flat(len(dates))},
		events: []earnings.Event{{Date: dates[len(dates)-1], Time: "after", EPS: 1.2, Forecast: 1, SurprisePct: 20}}}
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.BarsAway != 1 {
		t.Errorf("next = %+v, want one bar away", n)
	}
}

// The market is shut on New Year's Day, so a report on Monday 4 January comes in
// the very next session after 31 December.
func TestReportAfterAHolidayIsOneSessionAway(t *testing.T) {
	var dates []string
	for _, d := range weekdaysFrom("2025-01-01", 522) {
		if d <= "2026-12-31" {
			dates = append(dates, d)
		}
	}
	p := &prepared{covered: true, mat: &features.Matrix{Dates: dates, Close: flat(len(dates))},
		events: []earnings.Event{{Date: "2027-01-04", Time: "pre", EPS: math.NaN(), Forecast: math.NaN(), SurprisePct: math.NaN()}}}
	if n := buildEarnings(p, "2010-01-01").Next; n == nil || n.BarsAway != 1 {
		t.Errorf("next = %+v, want one session away", n)
	}
}

func TestTargetDate(t *testing.T) {
	// A year of weekdays minus ten holidays, as on the NYSE.
	var dates []string
	for i, d := range weekdaysFrom("2024-01-01", 700) {
		if i%26 != 0 {
			dates = append(dates, d)
		}
	}
	last, _ := time.Parse("2006-01-02", dates[len(dates)-1])
	got, _ := time.Parse("2006-01-02", targetDate(dates, 252, market.VenueOf("SAP.DE", market.ClassEquity), time.Time{}))
	if days := got.Sub(last).Hours() / 24; days < 362 || days > 369 {
		t.Errorf("252 trading days = %.0f calendar days, want about a year", days)
	}
	stock, coin := market.VenueOf("AAPL", market.ClassEquity), market.VenueOf("BTC-USD", market.ClassCrypto)
	if got := targetDate(dates, 252, stock, time.Time{}); !stock.Open(got) || stock.Between(dates[len(dates)-1], got) != 252 {
		t.Errorf("252 trading days in New York = %s", got)
	}
	if got := targetDate([]string{"2026-12-31"}, 1, stock, time.Time{}); got != "2027-01-04" {
		t.Errorf("the day after New Year's Eve = %s", got)
	}
	if got := targetDate([]string{"2026-12-18"}, 1, stock, time.Time{}); got != "2026-12-21" {
		t.Errorf("a bar after Friday = %s", got)
	}
	if got := targetDate([]string{"2026-12-18"}, 7, coin, time.Time{}); got != "2026-12-25" {
		t.Errorf("crypto week = %s", got)
	}
}

func shownRange(lo, hi, gain, loss float64) (*HorizonForecast, *vol.Range) {
	hf := &HorizonForecast{PUp: 0.55, Signal: "BUY", Range: &RangeView{Shown: true}}
	return hf, &vol.Range{Quantiles: map[string]float64{"p10": lo, "p90": hi}, Gain: gain, Loss: loss}
}

func TestRiskPlanLevelsStraddlePrice(t *testing.T) {
	hf, r := shownRange(0.03, 0.4, 0.2, 0.05)
	if rp := riskPlan(100, hf, r); rp.StopLoss != 0 || !strings.Contains(rp.Note, "No poor-case price is given") {
		t.Errorf("the poor case is above the price, yet: %+v", rp)
	}
	hf, r = shownRange(-0.4, -0.01, 0.05, 0.2)
	if rp := riskPlan(100, hf, r); rp.TakeProfit != 0 || rp.StopLoss >= 100 {
		t.Errorf("the good case is below the price, yet: %+v", rp)
	}
	hf.Range.Shown = false
	if rp := riskPlan(100, hf, r); rp.StopLoss != 0 || rp.SuggestedSize != 0 || rp.OnePctSize != 0 {
		t.Errorf("levels from a range we don't show: %+v", rp)
	}
}

// A range is shown only with a record that backs it.
func TestRangeNeedsARecord(t *testing.T) {
	rec := func(held float64, n int, lo, hi float64) vol.Record {
		return vol.Record{N: 1000, Separate: n, Held: held, HeldLow: lo, HeldHigh: hi, From: "2004-05-06"}
	}
	for _, c := range []struct {
		name  string
		rec   vol.Record
		hi    float64
		shown bool
		says  string
	}{
		{"holds", rec(0.79, 500, 0.75, 0.83), 0.1, true, "held 79% of the time"},
		{"few periods", rec(0.88, 40, 0.75, 0.95), 0.1, true, "only 40 separate years, so the true figure could be anywhere from 75% to 95%"},
		{"too few", rec(0.80, 8, 0.5, 0.95), 0.1, false, "only be tested on 8 separate years"},
		{"misses", rec(0.63, 100, 0.53, 0.72), 0.1, false, "held 63% of the time, too far"},
		{"far off, though few periods can't rule 80% out", rec(0.65, 20, 0.43, 0.82), 0.1, false, "too far"},
		{"useless", rec(0.80, 100, 0.7, 0.87), 2.1, false, "18% below today's price to 717% above it, too wide"},
		{"untested", vol.Record{}, 0.1, false, "isn't enough price history"},
	} {
		v := viewRange("1y", &vol.Range{Record: c.rec, Quantiles: map[string]float64{"p10": -0.2, "p90": c.hi}})
		if v.Shown != c.shown || !strings.Contains(v.Note, c.says) {
			t.Errorf("%s: shown %v, %q", c.name, v.Shown, v.Note)
		}
	}
}

// In a replay the cross-asset inputs shown must be those of the fold that made
// the forecast, not of the final model trained on later data.
func TestUseFoldExplainsWithFold(t *testing.T) {
	ap := &pooled.DirApplied{OOS: []float64{0.5, 0.6}, Live: 0.9,
		Model:   &pooled.DirModel{Keys: []string{"a", "b"}, Folds: []pooled.Fold{{From: "2020-01-01", To: "2020-12-31", W: []float64{0.1, -0.5}}}},
		Drivers: []pooled.Contribution{{Key: "a", Z: 1, Weight: 9, Contribution: 9}, {Key: "b", Z: 1, Weight: 2, Contribution: 2}}}
	useFold(ap, "2020-06-01")
	if d := ap.Drivers[0]; ap.Live != 0.6 || d.Key != "b" || d.Weight != -0.5 || math.Abs(d.ProbImpact+0.12) > 1e-12 {
		t.Errorf("live %v, drivers %+v", ap.Live, ap.Drivers)
	}
}

func TestDescribeReadsLogReturnsAsReturns(t *testing.T) {
	if got := describe("ret_21", 0.1); got != "Past month +10.5%" {
		t.Errorf("got %q", got)
	}
	if got := describe("rel_strength_63", math.Log(2)); got != "Outperformed its benchmark by 100.0% over 3 months" {
		t.Errorf("doubling against the benchmark reads %q", got)
	}
}

func TestTopReasonSupportsSignal(t *testing.T) {
	h := HorizonForecast{Key: "1w", Available: true, Signal: "BUY", Status: "validated",
		Drivers: []Driver{{Text: "argues against", ProbImpact: -0.05}, {Text: "argues for", ProbImpact: 0.03}}}
	if got := toScanItem(&Report{Horizons: []HorizonForecast{h}}, "1w").TopReason; got != "argues for" {
		t.Errorf("a BUY explained by %q", got)
	}
}

func testEngine(t *testing.T, series map[string]*market.Series) *Engine {
	t.Helper()
	cache, err := market.NewDiskCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Engine{Market: market.NewServiceWithProviders(cache, time.Hour, log, fakeProvider{series: series}), News: news.NewCollector(), Config: model.DefaultConfig(), Log: log}
}

// Cancelling a scan must not yield a ranking of the symbols done so far, nor a
// report built after its inputs failed to load.
func TestCancelledScanReturnsError(t *testing.T) {
	e := testEngine(t, map[string]*market.Series{"AAA": gen("AAA", 1200, 0, 0.01, 1, market.ClassEquity)})
	ctx, cancel := context.WithCancel(context.Background())
	s := &Scanner{Engine: e}
	res, err := s.Run(ctx, nil, []string{" aaa ", "AAA", "", "BBB"}, "1d", func(*Report) { cancel() })
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Errorf("got %+v, %v", res, err)
	}
	if p := s.Progress(); p.Running || p.Total != 2 {
		t.Errorf("progress = %+v, want 2 distinct symbols and not running", p)
	}
	if rep, err := e.Analyze(ctx, "AAA", Options{NoNews: true}); err == nil {
		t.Errorf("a cancelled analysis produced a report: %s", rep.Headline)
	}
}

// Nothing after the replay date may change a replay: scramble the future of
// every series and the forecast must come out bit for bit the same.
func TestReplayIgnoresFuture(t *testing.T) {
	run := func(scramble bool) string {
		set := map[string]*market.Series{
			"TEST": gen("TEST", 1500, 0.0003, 0.015, 7, market.ClassEquity), "^GSPC": gen("^GSPC", 1500, 0.0003, 0.01, 2, market.ClassIndex),
			"^VIX": gen("^VIX", 1500, 0, 0.05, 3, market.ClassIndex), "^TNX": gen("^TNX", 1500, 0, 0.02, 4, market.ClassIndex)}
		asOf := set["TEST"].Bars[1300].Date
		if scramble {
			for _, s := range set {
				for i := range s.Bars {
					if s.Bars[i].Date > asOf {
						s.Bars[i].Close *= 3 + math.Sin(float64(i))
						s.Bars[i].High *= 9
					}
				}
			}
		}
		rep, err := testEngine(t, set).Analyze(context.Background(), "TEST", Options{AsOf: asOf})
		if err != nil {
			t.Fatal(err)
		}
		rep.Replay, rep.ElapsedMs, rep.GeneratedAt = nil, 0, time.Time{}
		b, err := json.Marshal(rep)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	a, b := run(false), run(true)
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			t.Fatalf("prices after the replay date changed the replay:\n%s\n%s", a[max(0, i-200):min(len(a), i+60)], b[max(0, i-200):min(len(b), i+60)])
		}
	}
	if len(a) != len(b) {
		t.Fatal("prices after the replay date changed the replay's length")
	}
}

type savedModel struct{ m *pooled.DirModel }

func (s savedModel) SaveModel(context.Context, string, string, time.Time, any) error { return nil }
func (s savedModel) LoadModels(context.Context) (map[string][][]byte, error) {
	b, err := json.Marshal(s.m)
	return map[string][][]byte{"dir": {b}}, err
}

// The cross-asset model may join a replay only on results known by its date,
// even if it later proved itself.
func TestReplayJudgesCrossAssetModelAsOf(t *testing.T) {
	ser := gen("TEST", 1500, 0.0003, 0.015, 7, market.ClassEquity)
	day := func(i int) string { return ser.Bars[i].Date }
	skilled := model.Metrics{N: 500, BrierSkill: 0.02, PValue: 0.01}
	unproven := model.Metrics{N: 200, BrierSkill: -0.02, PValue: 0.6}
	e := testEngine(t, map[string]*market.Series{"TEST": ser})
	e.Pooled = pooled.NewTrainer(nil, savedModel{&pooled.DirModel{Pool: pooled.PoolEquity, Horizon: "1w", Bars: 5, Keys: []string{"ret_5"}, Labels: []string{"1-week return"},
		Validation: skilled, Final: pooled.Fold{W: []float64{0.1}}, Folds: []pooled.Fold{
			{From: day(900), To: day(1099), W: []float64{0.1}, KnownBy: day(1104), Record: &unproven},
			{From: day(1100), To: day(1299), W: []float64{0.1}, KnownBy: day(1304), Record: &skilled},
			{From: day(1300), To: day(1499), W: []float64{0.1}},
		}}}, nil, e.Log)
	for _, c := range []struct {
		bar         int
		shown, used bool
	}{{1050, false, false}, {1250, true, false}, {1400, true, true}} {
		rep, err := e.Analyze(t.Context(), "TEST", Options{AsOf: day(c.bar), NoNews: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range rep.Horizons {
			if h.Key != "1w" {
				continue
			}
			ca := h.CrossAsset
			if (ca != nil) != c.shown || (h.PCross != nil) != c.used || ca != nil && ca.Used != c.used {
				t.Errorf("replay at bar %d: shown %v, blended %v; want %v, %v", c.bar, ca != nil, h.PCross != nil, c.shown, c.used)
			}
			if c.shown && !c.used && ca != nil && ca.Overall.N != unproven.N {
				t.Errorf("replay at bar %d quotes a later record: %+v", c.bar, ca.Overall)
			}
		}
	}
}

var proven = model.Validation{Ensemble: model.Metrics{BrierSkill: 0.01, AUC: 0.55, PValue: 0.01, NEffective: 500, BaseAccuracy: 0.6}}

// A forecast is a signal only when it differs from how often the asset rises
// anyway, and only in the direction it is likelier to go.
func TestSignalsAreMeasuredFromTheBaseRate(t *testing.T) {
	for _, c := range []struct {
		p, base float64
		want    string
	}{
		{0.62, 0.50, "STRONG BUY"},
		{0.62, 0.57, "BUY"},
		{0.62, 0.61, "HOLD"}, // a rise as likely as ever
		{0.62, 0.75, "HOLD"}, // worse than usual, yet a rise is likelier than a fall
		{0.45, 0.55, "STRONG SELL"},
		{0.45, 0.50, "SELL"},
		{0.45, 0.40, "HOLD"}, // better than usual, yet a fall is likelier
	} {
		if got := signalFor("validated", c.p, c.base); got != c.want {
			t.Errorf("%.0f%% against a usual %.0f%%: %s, want %s", 100*c.p, 100*c.base, got, c.want)
		}
	}
	if got := signalFor("weak", 0.90, 0.50); Called(got) {
		t.Errorf("weak evidence called %s", got)
	}
	if line := yardstick(&HorizonForecast{PUp: 0.62, BaseRate: 0.75}); !strings.Contains(line, "13.0 points below") || !strings.Contains(line, "isn't a lean down") {
		t.Errorf("explained as %q", line)
	}
}

func TestConvictionIgnoresWhatGuessingAchieves(t *testing.T) {
	// Right 60% of the time where always guessing is right 60%.
	track := &model.ConfidenceRow{Accuracy: 0.60}
	if _, parts := conviction("validated", 0.6, 0.6, track, proven, 0.6, 0.6); parts["edge"] != 0 || parts["trackRecord"] != 0 {
		t.Errorf("credit for the base rate: %v", parts)
	}
}

// Stop, target and position size must come from the same widened range.
func TestKellyShrinksWithTheRangeShown(t *testing.T) {
	size := func(wider float64) RiskPlan {
		hf, r := shownRange(-0.03*wider, 0.03*wider, 0.02*wider, 0.02*wider)
		return riskPlan(100, hf, r)
	}
	calm, wild := size(1), size(2)
	if calm.KellyFraction <= 0 || math.Abs(calm.KellyFraction/wild.KellyFraction-2) > 0.2 {
		t.Errorf("twice the range should about halve full Kelly: %.2f then %.2f", calm.KellyFraction, wild.KellyFraction)
	}
	if wild.StopLoss >= calm.StopLoss {
		t.Errorf("stop %.2f did not widen from %.2f", wild.StopLoss, calm.StopLoss)
	}
}

// A yearly forecast from eleven years of prices rests on a handful of separate
// years: too few to calibrate, and the reader must be told.
func TestUncalibratedForecastSaysSo(t *testing.T) {
	e := testEngine(t, map[string]*market.Series{"AAA": gen("AAA", 2800, 0.0003, 0.01, 1, market.ClassEquity)})
	rep, err := e.Analyze(t.Context(), "AAA", Options{NoNews: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range rep.Horizons {
		n := h.Validation.Ensemble.NEffective
		told := strings.Contains(strings.Join(h.Why, "\n"), "rough figure")
		if few := n < model.MinPeriods; !h.Available || few != told || few && math.Abs(h.PModel-h.PRaw) > 1e-12 {
			t.Errorf("%s: %d periods, raw %.4f, shown %.4f, told %v, available %v", h.Key, n, h.PRaw, h.PModel, told, h.Available)
		}
	}
}

// News is noted beside a forecast but doesn't move it.
func TestNewsMovesNothing(t *testing.T) {
	e := testEngine(t, map[string]*market.Series{"TEST": gen("TEST", 1500, 0.0003, 0.015, 1, market.ClassEquity)})
	p, err := e.begin(t.Context(), "TEST", Options{NoNews: true})
	if err != nil {
		t.Fatal(err)
	}
	p.arts = []news.Article{{ID: "a", Title: "profits soar", Published: time.Now(), Relevance: 1, Direction: 1, Impact: "high", ScoredBy: "llm"}}
	e.finish(t.Context(), p, nil, nil)
	if h := p.rep.Horizons[0]; h.NewsShift <= 0 || h.PUp != h.PModel || p.rep.Method != Method {
		t.Errorf("news shift %v, chance %v, model %v, method %d", h.NewsShift, h.PUp, h.PModel, p.rep.Method)
	}
}

func TestNoWordOnTestResultsWithoutATest(t *testing.T) {
	r := &Report{HistoryBars: 697, Horizons: []HorizonForecast{{Key: "1d"}, {Key: "1w"}}}
	ser, mat := &market.Series{FetchedAt: time.Now()}, &features.Matrix{}
	if w := dataWarnings(r, ser, mat); len(w) != 0 {
		t.Errorf("no horizon was tested, yet: %q", w)
	}
	r.Horizons[0].Available = true
	if w := dataWarnings(r, ser, mat); len(w) != 1 {
		t.Errorf("a short test should come with a warning, got %q", w)
	}
}
