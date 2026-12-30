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

func TestTargetDate(t *testing.T) {
	// A year of weekdays minus ten holidays, as on the NYSE.
	var dates []string
	for i, d := range weekdaysFrom("2024-01-01", 700) {
		if i%26 != 0 {
			dates = append(dates, d)
		}
	}
	last, _ := time.Parse("2006-01-02", dates[len(dates)-1])
	got, _ := time.Parse("2006-01-02", targetDate(dates, 252, market.ClassEquity))
	if days := got.Sub(last).Hours() / 24; days < 362 || days > 369 {
		t.Errorf("252 trading days = %.0f calendar days, want about a year", days)
	}
	if got := targetDate([]string{"2026-12-18"}, 1, market.ClassEquity); got != "2026-12-21" {
		t.Errorf("a bar after Friday = %s", got)
	}
	if got := targetDate([]string{"2026-12-18"}, 7, market.ClassCrypto); got != "2026-12-25" {
		t.Errorf("crypto week = %s", got)
	}
}

func TestRiskPlanLevelsStraddlePrice(t *testing.T) {
	up := map[string]float64{"p05": -0.02, "p10": 0.03, "p25": 0.1, "p50": 0.2, "p75": 0.3, "p90": 0.4, "p95": 0.5}
	if rp := riskPlan(100, 0.8, up, nil, "BUY"); rp.StopLoss >= 100 || rp.StopLoss == 0 {
		t.Errorf("stop %.2f is not below the entry", rp.StopLoss)
	}
	up["p05"] = 0.01
	if rp := riskPlan(100, 0.8, up, nil, "BUY"); rp.StopLoss != 0 || rp.RewardRisk != 0 || !strings.Contains(rp.Note, "No poor-case price is given") {
		t.Errorf("no percentile is below the price, yet: %+v", rp)
	}
	down := map[string]float64{"p05": -0.5, "p10": -0.4, "p75": -0.01, "p90": 0.02, "p95": 0.05}
	if rp := riskPlan(100, 0.2, down, nil, "SELL"); rp.TakeProfit <= 100 {
		t.Errorf("target %.2f is not above the entry", rp.TakeProfit)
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
		if _, _, got := classify(proven, c.p, c.base); got != c.want {
			t.Errorf("%.0f%% against a usual %.0f%%: %s, want %s", 100*c.p, 100*c.base, got, c.want)
		}
	}
	weak := proven
	weak.Ensemble.PValue = 0.4
	if _, _, got := classify(weak, 0.70, 0.68); got != "HOLD" {
		t.Errorf("weak evidence, barely above the usual rate: %s", got)
	}
	if line := yardstick(&HorizonForecast{PUp: 0.62, BaseRate: 0.75}); !strings.Contains(line, "-13.0 pp") || !strings.Contains(line, "count as a lean down") {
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
	outcomes := []float64{-0.04, -0.02, -0.01, 0, 0.01, 0.02, 0.04}
	size := func(factor float64) RiskPlan {
		x := widen(outcomes, factor)
		return riskPlan(100, 0.55, model.Quantiles(x), x, "BUY")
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
		told := strings.Contains(strings.Join(h.Why, "\n"), "not calibrated")
		if few := n < model.MinPeriods; !h.Available || few != told || few && math.Abs(h.PModel-h.PRaw) > 1e-12 {
			t.Errorf("%s: %d periods, raw %.4f, shown %.4f, told %v, available %v", h.Key, n, h.PRaw, h.PModel, told, h.Available)
		}
	}
}

// News is noted beside a forecast but doesn't move it, and evidence short of a
// passed test makes no call.
func TestNewsAndWeakEvidenceMoveNothing(t *testing.T) {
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
	weak := model.Validation{Ensemble: model.Metrics{BrierSkill: 0.01, AUC: 0.55, PValue: 0.4, NEffective: 100}}
	if st, _, sig := classify(weak, 0.8, 0.5); st != "weak" || Called(sig) || sig != "HOLD" {
		t.Errorf("weak evidence: %s %s", st, sig)
	}
}
