package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/news"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/say"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

// pending is an analysis whose quantitative part is done and whose news
// judgment may still be on its way (synchronously or in a batch).
type pending struct {
	t0      time.Time
	opt     Options
	rep     *Report
	ser     *market.Series
	mat     *features.Matrix
	arts    []news.Article
	results []*model.Result
	newArts []news.Article // headlines Claude has not judged before
	options []market.Expiry
	full    *market.Series
	ranges  []*vol.Range // by horizon
}

type Engine struct {
	Market   *market.Service
	News     *news.Collector
	Analyst  *news.Analyst     // nil when no API key
	Memory   news.Memory       // judgment reuse + usage log; nil disables both
	Earnings *earnings.Service // nil disables earnings features
	Pooled   *pooled.Trainer   // nil disables cross-asset models
	Monitor  DriftMonitor      // live-record drift checks; nil disables
	Judge    Judge             // counts every asset's test; nil judges each alone, strictly
	Config   model.Config
	Log      *slog.Logger
}

// DriftMonitor reports symbols and horizons whose live forecasts, or those of the
// symbol's whole class, have been worse than the base rate (see tracker.Tracker).
type DriftMonitor interface {
	Drift(symbol, horizon string) *Drift
}

type Options struct {
	Force  bool // refetch prices even if cached
	UseLLM bool // run the Claude news analyst (if configured)
	NoNews bool // skip news entirely (fast scans)
	// OnClose leaves out a trading day still in progress. The track record's own
	// forecasts use it: one made from half a day's price can't be scored fairly.
	OnClose bool
	AsOf    string // replay as of this past date (YYYY-MM-DD); "" = today
}

// Analyze runs a complete analysis synchronously.
func (e *Engine) Analyze(ctx context.Context, symbol string, opt Options) (*Report, error) {
	p, err := e.begin(ctx, symbol, opt)
	if err != nil {
		return nil, err
	}
	var an *news.Analysis
	var llmErr error
	if req, ok := e.llmRequest(ctx, p); ok {
		lctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		var u news.Usage
		an, u, llmErr = e.Analyst.Analyze(lctx, req)
		cancel()
		e.recordUsage(ctx, p.rep.Symbol, u)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.finish(ctx, p, an, llmErr)
	return p.rep, nil
}

// BatchItem is one symbol's result from AnalyzeBatch.
type BatchItem struct {
	Symbol string
	Report *Report
	Err    error
}

// AnalyzeBatch analyses several symbols with every Claude call sent as one
// Message Batch (half price). For scheduled runs, where nobody is waiting.
// If the batch cannot be submitted or doesn't finish in time, the affected
// symbols fall back to synchronous calls so no analysis loses its news
// judgment.
func (e *Engine) AnalyzeBatch(ctx context.Context, symbols []string, opt Options) []BatchItem {
	items := make([]BatchItem, len(symbols))
	ps := make([]*pending, len(symbols))
	reqs := map[string]news.AnalysisRequest{}
	for i, sym := range symbols {
		items[i].Symbol = sym
		p, err := e.begin(ctx, sym, opt)
		if err != nil {
			items[i].Err = err
			continue
		}
		ps[i] = p
		if req, ok := e.llmRequest(ctx, p); ok {
			reqs[p.rep.Symbol] = req
		}
	}
	var outcomes map[string]news.BatchOutcome
	if len(reqs) > 0 {
		var err error
		outcomes, err = e.Analyst.RunBatch(ctx, reqs, 30*time.Second, 3*time.Hour)
		if err != nil {
			e.Log.Warn("batch analysis failed; falling back to synchronous calls", "err", err)
		}
	}
	for i, p := range ps {
		if p == nil {
			continue
		}
		var an *news.Analysis
		var llmErr error
		if req, ok := reqs[p.rep.Symbol]; ok {
			o, done := outcomes[p.rep.Symbol]
			if done {
				e.recordUsage(ctx, p.rep.Symbol, o.Usage)
			}
			if done && o.Err == nil {
				an = o.Analysis
			} else {
				lctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				var u news.Usage
				an, u, llmErr = e.Analyst.Analyze(lctx, req)
				cancel()
				e.recordUsage(ctx, p.rep.Symbol, u)
			}
		}
		if err := ctx.Err(); err != nil {
			items[i].Err = err
			continue
		}
		e.finish(ctx, p, an, llmErr)
		items[i].Report = p.rep
	}
	return items
}

func (e *Engine) recordUsage(ctx context.Context, symbol string, u news.Usage) {
	if e.Memory == nil || u.Model == "" {
		return
	}
	// The tokens are already paid for, so a cancelled run still logs them.
	if err := e.Memory.RecordUsage(context.WithoutCancel(ctx), symbol, u); err != nil {
		e.Log.Warn("record llm usage", "err", err)
	}
}

// llmRequest applies judgments remembered from earlier runs and builds the
// request for the rest. ok=false when the analyst is off or there is no news.
func (e *Engine) llmRequest(ctx context.Context, p *pending) (news.AnalysisRequest, bool) {
	if !p.opt.UseLLM || e.Analyst == nil || len(p.arts) == 0 {
		return news.AnalysisRequest{}, false
	}
	known := map[string]news.Judgment{}
	if e.Memory != nil {
		if k, err := e.Memory.LoadJudgments(ctx, p.rep.Symbol); err == nil {
			known = k
		} else {
			e.Log.Warn("load judgments; every headline will be judged again", "symbol", p.rep.Symbol, "err", err)
		}
	}
	req := news.AnalysisRequest{Symbol: p.rep.Symbol, Name: p.rep.Name, QuantSummary: quantSummary(p.rep)}
	var reused []news.Judgment
	for _, a := range p.arts {
		if j, ok := known[a.ID]; ok {
			reused = append(reused, j)
		} else {
			req.New = append(req.New, a)
		}
	}
	(&news.Analysis{Articles: reused}).Apply(p.arts)
	for _, a := range p.arts {
		if a.ScoredBy == "llm" {
			req.Known = append(req.Known, a)
		}
	}
	p.newArts = req.New
	return req, true
}

// begin does everything except the Claude call and the final assembly.
func (e *Engine) begin(ctx context.Context, symbol string, opt Options) (*pending, error) {
	t0 := time.Now()
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if opt.AsOf != "" {
		opt.NoNews = true // no historical news archive; option chains are live-only too
	}
	prep, err := e.prepare(ctx, symbol, opt.Force, opt.AsOf, opt.OnClose)
	if err != nil {
		return nil, err
	}
	if ended := prep.ser.Meta.Ended; ended != "" && opt.AsOf == "" {
		return nil, say.Errorf("%s stopped trading on %s, so there is nothing to forecast.", symbol, longDay(ended))
	}
	ser, class, mat := prep.ser, prep.class, prep.mat
	venue := market.VenueOf(ser.Meta.Symbol, class)
	rep := &Report{
		Symbol: ser.Meta.Symbol, Name: ser.Meta.Name, Class: string(class), Currency: ser.Meta.Currency,
		Exchange: ser.Meta.Exchange, Provider: ser.Meta.Provider, GeneratedAt: time.Now().UTC(), Method: Method,
		OnClose: prep.final,
		AsOf:    ser.Last().Date, DaysSure: venue.Sure(), HistoryFrom: ser.Bars[0].Date, HistoryBars: len(ser.Bars),
		Benchmark: prep.benchmark, Warnings: prep.warnings,
	}
	if opt.AsOf == "" { // a replay doesn't know what came later
		rep.PricesAt = ser.FetchedAt.UTC()
	}
	if rep.Name == "" {
		rep.Name = rep.Symbol
	}
	rep.Price = ser.Last().Close
	if n := len(ser.Bars); n > 1 {
		rep.Change1d = ser.Bars[n-1].Close/ser.Bars[n-2].Close - 1
	}
	// News and the option chain are collected concurrently with model fitting.
	var arts []news.Article
	var opts []market.Expiry
	newsDone := make(chan struct{})
	go func() {
		defer close(newsDone)
		if opt.NoNews {
			return
		}
		if class == market.ClassEquity || class == market.ClassETF {
			octx, ocancel := context.WithTimeout(ctx, 20*time.Second)
			var oerr error
			opts, oerr = e.Market.OptionsImplied(octx, symbol, rep.Price)
			ocancel()
			if oerr != nil && !errors.Is(oerr, market.ErrNotFound) {
				e.Log.Warn("option chain unavailable", "symbol", symbol, "err", oerr)
			}
		}
		nctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		arts = e.News.Collect(nctx, news.Request{Symbol: symbol, Name: rep.Name, AssetType: string(class)})
		news.ScoreLexicon(arts, symbol, rep.Name)
	}()
	coveredFrom := ""
	if e.Earnings != nil {
		coveredFrom = e.Earnings.CoveredFrom()
	}
	rep.Earnings = buildEarnings(prep, coveredFrom)
	if e.Pooled != nil && opt.AsOf == "" {
		rep.Ranks = e.Pooled.RanksFor(rep.Symbol)
	}
	for _, d := range mat.Defs {
		rep.Features.Used = append(rep.Features.Used, d.Label)
	}
	rep.Features.Dropped = mat.Dropped

	// Fit every horizon in parallel.
	hs := market.HorizonsFor(class)
	results := make([]*model.Result, len(hs))
	cross := make([]*pooled.DirApplied, len(hs))
	skilled := func(m *pooled.DirModel) bool {
		if opt.AsOf != "" {
			return m.SkilledAsOf(rep.AsOf)
		}
		return m.Skilled()
	}
	if e.Pooled != nil {
		for i, h := range hs {
			if dm := e.Pooled.DirFor(class, h.Key); dm != nil {
				cross[i] = pooled.ApplyDir(dm, rep.Symbol, class, mat)
				if opt.AsOf != "" {
					// The final model saw the future; use the walk-forward fold
					// that covers the replay date instead.
					useFold(cross[i], rep.AsOf)
				}
			}
		}
	}
	errs := make([]error, len(hs))
	ranges, bars := make([]*vol.Range, len(hs)), barsOf(ser)
	var hwg sync.WaitGroup
	for i, h := range hs {
		hwg.Add(1)
		go func(i int, h market.Horizon) {
			defer hwg.Done()
			var ext *model.External
			if cross[i] != nil && skilled(cross[i].Model) {
				ext = &model.External{OOS: cross[i].OOS, Live: cross[i].Live}
			}
			results[i], errs[i] = model.RunWith(mat, h.Bars, market.BarsPerYear(class), e.Config, ext)
			if errs[i] == nil {
				ranges[i] = rangeFor(bars, h, class, rep.Earnings)
			}
		}(i, h)
	}
	hwg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	last := len(mat.Close) - 1
	horizonBars := map[string]int{}
	for i, h := range hs {
		hf := HorizonForecast{Key: h.Key, Label: h.Label, Bars: h.Bars, TargetDate: targetDate(mat.Dates, h.Bars, venue, rep.PricesAt)}
		res := results[i]
		switch {
		case errors.Is(errs[i], model.ErrTooShort):
			hf.Reason = tooShort(h, class, mat, e.Config)
		case errs[i] != nil:
			e.Log.Error("horizon not forecast", "symbol", rep.Symbol, "horizon", h.Key, "err", errs[i])
			hf.Reason = "Something went wrong with this one, so there's no forecast this time."
		case res.Live == nil:
			hf.Reason = "The latest prices are incomplete, so there's no forecast this time."
		default:
			hf.Available = true
			horizonBars[h.Key] = h.Bars
			e.fillQuant(&hf, res, mat, last)
			if ap := cross[i]; ap != nil {
				record, testTo := &ap.Model.Validation, ap.Model.TestTo
				if opt.AsOf != "" {
					record, testTo = nil, ""
					if f := ap.Model.RecordAsOf(rep.AsOf); f != nil {
						record, testTo = f.Record, f.To
					}
				}
				fillCross(&hf, ap, res, skilled(ap.Model), record, testTo)
			}
		}
		rep.Horizons = append(rep.Horizons, hf)
	}
	rep.Indicators = readings(mat, rep.Price)
	rep.Evidence = conditionalEvidence(mat, horizonBars)
	rep.Chart = chart(ser, mat, 750)

	<-newsDone
	rep.Options = opts
	return &pending{t0: t0, opt: opt, rep: rep, ser: ser, full: prep.full, mat: mat, arts: arts, results: results, options: opts, ranges: ranges}, nil
}

// finish merges the news judgment (an may be nil), notes what the news would
// change and finalises every signal.
func (e *Engine) finish(ctx context.Context, p *pending, an *news.Analysis, llmErr error) {
	rep, arts, mat := p.rep, p.arts, p.mat
	rep.News = NewsSection{ScoredBy: "none", Articles: arts, Aggregates: map[string]news.Aggregate{}}
	if len(arts) > 0 {
		rep.News.ScoredBy = "lexicon"
	}
	switch {
	case an != nil:
		an.Apply(arts)
		rep.News.ScoredBy = "llm"
		rep.UsedLLM, rep.LLMModel = true, an.Model
		rep.Narrative = an.Narrative
		rep.BullCase, rep.BearCase, rep.Catalysts, rep.Risks = an.BullCase, an.BearCase, an.Catalysts, an.Risks
		if e.Memory != nil && len(an.Articles) > 0 {
			newIDs := map[string]bool{}
			for _, a := range p.newArts {
				newIDs[a.ID] = true
			}
			var fresh []news.Judgment
			for _, j := range an.Articles {
				if newIDs[j.ID] {
					fresh = append(fresh, j)
				}
			}
			if err := e.Memory.SaveJudgments(ctx, rep.Symbol, an.Model, fresh); err != nil {
				e.Log.Warn("save judgments", "err", err)
			}
		}
	case llmErr != nil:
		rep.News.Error = aiFailed
		e.Log.Warn("llm analysis failed", "symbol", rep.Symbol, "err", llmErr)
	}

	// News is measured but doesn't move the forecast: in the live record it made
	// forecasts slightly worse. The shift is saved so the record keeps testing it.
	now := time.Now()
	var tests []Test
	warn := e.warnInput(ctx, p)
	for i := range rep.Horizons {
		hf := &rep.Horizons[i]
		agg := news.AggregateFor(arts, hf.Key, now)
		if hf.Available {
			final := sigmoid(logit(hf.PModel) + agg.LogitShift)
			agg.ProbShift = final - hf.PModel
			hf.PUp, hf.NewsShift = hf.PModel, agg.ProbShift
			if p.opt.AsOf == "" { // the models have seen what followed a past day
				hf.Size, hf.SizeNote = e.sizeView(warn, hf)
			}
			if rng := p.ranges[i]; rng != nil && warnWidens(hf, mat.Class) {
				rng.Warn(hf.Size.PBig)
			}
			var drift *Drift
			if e.Monitor != nil && p.opt.AsOf == "" {
				drift = e.Monitor.Drift(rep.Symbol, hf.Key)
			}
			t := testOf(rep.Symbol, hf.Key, rep.AsOf, hf.Validation)
			tests = append(tests, t)
			e.finalise(hf, rep, t, p.ranges[i], drift, p.opt.AsOf != "")
			if hf.Options = optionsView(p.options, hf, rep.AsOf); hf.Options != nil {
				hf.Why = append(hf.Why, optionsLine(hf))
			}
		}
		rep.News.Aggregates[hf.Key] = agg
	}
	if e.Judge != nil && p.opt.AsOf == "" {
		e.Judge.Record(tests)
	}
	if rep.Narrative == "" {
		rep.Narrative = templateNarrative(rep)
	}
	rep.Headline = headline(rep)
	if p.opt.AsOf != "" {
		rep.Replay = buildReplay(p.full, rep)
	} else {
		rep.Warnings = append(rep.Warnings, dataWarnings(rep, p.ser, mat)...)
	}
	rep.ElapsedMs = time.Since(p.t0).Milliseconds()
}

func (e *Engine) fillQuant(hf *HorizonForecast, res *model.Result, mat *features.Matrix, last int) {
	lv := res.Live
	hf.PLogistic, hf.PAnalogs, hf.PRaw, hf.PModel, hf.BaseRate = lv.PLogistic, lv.PAnalogs, lv.PRaw, lv.PCalibrated, lv.BaseRate
	hf.PUp = lv.PCalibrated
	hf.Validation = res.Validation
	if !res.Platt.Fitted {
		hf.CalibrationNote = uncalibrated(res.Validation.Ensemble.NEffective)
	}
	hf.Drivers, hf.GroupImpact = buildDrivers(mat, lv, hf.Label)

	nb := lv.Neighbors
	scale := mat.VolDaily[last] * math.Sqrt(float64(hf.Bars))
	as := AnalogSummary{K: len(nb)}
	rets := make([]float64, len(nb))
	maxD := 0.0
	for _, n := range nb {
		maxD = math.Max(maxD, n.Distance)
	}
	for i, n := range nb {
		rets[i] = math.Exp(n.RetNorm*scale) - 1
		as.UpRate += n.Y
		as.MeanReturn += rets[i]
	}
	if len(nb) > 0 {
		as.UpRate /= float64(len(nb))
		as.MeanReturn /= float64(len(nb))
		as.MedianReturn = model.Quantile(rets, 0.5)
	}
	for i := 0; i < min(12, len(nb)); i++ {
		sim := 1.0
		if maxD > 0 {
			sim = 1 - nb[i].Distance/(maxD*1.25)
		}
		as.Examples = append(as.Examples, Analog{Date: mat.Dates[nb[i].Index], Similarity: sim, Return: math.Exp(nb[i].Ret) - 1})
	}
	hf.Analogs = as
}

func (e *Engine) finalise(hf *HorizonForecast, rep *Report, t Test, rng *vol.Range, drift *Drift, replay bool) {
	hf.Standing = e.standing(t, replay)
	hf.Status, hf.StatusNote = hf.Standing.Status, hf.Standing.note(t, replay)
	hf.Signal = signalFor(hf.Status, hf.PUp, hf.BaseRate)
	if drift != nil {
		d := *drift
		hf.Drift = &d
		if hf.Status != "no_edge" {
			d.Demoted = true
			whose := "live forecasts"
			if d.Group != "" {
				whose = fmt.Sprintf("live forecasts for %s, %d assets together,", d.Group, d.Assets)
			}
			passed := "Its test on past prices was passed"
			if hf.Status == "weak" {
				passed = "It leaned the right way on past prices"
			}
			hf.StatusNote = fmt.Sprintf("%s, but %s have since done worse than guessing (%d from %s to %s), so we no longer count it.",
				passed, whose, d.N, d.FirstAsOf, d.LastAsOf)
			hf.Status, hf.Signal = "no_edge", "NO EDGE"
		}
	}
	applyRange(hf, rep.Price, rng)
	// Direction and size must agree: a rise that is likelier than a fall is
	// no buy when the falls are bigger.
	if rng != nil {
		payoff := hf.PUp*rng.Gain - (1-hf.PUp)*rng.Loss
		if strings.Contains(hf.Signal, "BUY") && payoff <= 0 {
			hf.Signal = "HOLD"
			hf.StatusNote += " No lean up is called, because the falls have been bigger than the rises."
		} else if strings.Contains(hf.Signal, "SELL") && payoff >= 0 {
			hf.Signal = "HOLD"
			hf.StatusNote += " No lean down is called, because the rises have been bigger than the falls."
		}
	}
	widened := 1.0
	if rng != nil {
		widened = rng.Widened
	}
	applyEarnings(hf, rep.Earnings, widened)
	hf.TrackAtConf = trackAt(hf.Validation, hf.PRaw)
	hf.Conviction, hf.ConvictionParts = conviction(hf.Status, hf.PUp, hf.BaseRate, hf.TrackAtConf, hf.Validation, hf.PLogistic, hf.PAnalogs)
	hf.Risk = riskPlan(rep.Price, hf, rng)
	if hf.EarningsInside && hf.Bars <= 5 && hf.Risk.SuggestedSize > 0 {
		hf.Risk.SuggestedSize /= 2
		hf.Risk.Note += " Halved because an earnings report falls inside the horizon."
	}
	hf.Why = whyChain(hf)
}

// uncalibrated tells the reader that a probability is the models' raw output.
func uncalibrated(periods int) string {
	why := "past outcomes were too one-sided to check it against"
	if periods < model.MinPeriods {
		why = fmt.Sprintf("there are only %d separate periods this long to check it against, and it takes at least %d", periods, model.MinPeriods)
	}
	return "This chance is a rough figure: " + why + ". Nothing shows that forecasts like it come true as often as they say."
}

// yardstick explains how the signal reads the probability.
func yardstick(hf *HorizonForecast) string {
	gap := hf.PUp - hf.BaseRate
	s := fmt.Sprintf("We go by the distance from its usual chance, not from 50%%. This one is %s.", points(gap))
	switch {
	case gap <= -0.04 && hf.PUp >= 0.5:
		s += " A rise is less likely than usual but no less likely than a fall, so that isn't a lean down."
	case gap >= 0.04 && hf.PUp <= 0.5:
		s += " A rise is more likely than usual but no more likely than a fall, so that isn't a lean up."
	}
	return s
}

// points words a difference between two chances.
func points(gap float64) string {
	switch {
	case gap >= 0.0005:
		return fmt.Sprintf("%.1f points above it", 100*gap)
	case gap <= -0.0005:
		return fmt.Sprintf("%.1f points below it", -100*gap)
	}
	return "right on it"
}

var (
	ahead      = map[string]string{"1d": "a day", "1w": "a week", "1m": "a month", "1y": "a year"}
	standingAs = map[string]string{"validated": "Passed its test", "weak": "Weak evidence", "no_edge": "Not proven"}
)

func whyChain(hf *HorizonForecast) []string {
	v := hf.Validation
	e := v.Ensemble
	span := ahead[hf.Key]
	var w []string
	w = append(w, fmt.Sprintf("The forecast: a %s chance that the price ends higher %s from now (%s). It usually does %s of the time. Our call: %s.",
		pctu(hf.PUp), span, hf.TargetDate, pctu(hf.BaseRate), SignalText(hf.Signal)))
	w = append(w, yardstick(hf))
	if hf.CalibrationNote != "" {
		w = append(w, hf.CalibrationNote)
	}
	w = append(w, fmt.Sprintf("How it did in testing: %s forecasts from %s to %s, each made knowing only what was known that day. Many overlap, so they amount to about %s separate periods. It was right %s of the time. Always guessing the usual direction was right %s.",
		whole(e.N), v.TestFrom, v.TestTo, whole(e.NEffective), pctu(e.Accuracy), pctu(e.BaseAccuracy)))
	w = append(w, standingAs[hf.Status]+": "+hf.StatusNote)
	if t := hf.TrackAtConf; t != nil && t.MinEdge > 0 {
		w = append(w, fmt.Sprintf("On the %s past days when it was at least this sure, it was right %s of the time.", whole(t.N), pctu(t.Accuracy)))
	}
	var pos, neg []string
	for _, d := range hf.Drivers {
		if len(pos) < 3 && d.ProbImpact > 0.002 {
			pos = append(pos, fmt.Sprintf("%s (%s)", d.Label, pp(d.ProbImpact)))
		}
		if len(neg) < 3 && d.ProbImpact < -0.002 {
			neg = append(neg, fmt.Sprintf("%s (%s)", d.Label, pp(d.ProbImpact)))
		}
	}
	if len(pos) > 0 {
		w = append(w, "What raises the chance most: "+strings.Join(pos, "; ")+".")
	}
	if len(neg) > 0 {
		w = append(w, "What lowers it most: "+strings.Join(neg, "; ")+".")
	}
	a := hf.Analogs
	w = append(w, fmt.Sprintf("%s: of the %d past days most like today, %s were higher %s later. The middle result was %s.",
		similarDays, a.K, pctu(a.UpRate), span, pct(a.MedianReturn)))
	models := fmt.Sprintf("What the models say: the one that weighs up the inputs says %s, and the one that looks for similar days says %s", pctu(hf.PLogistic), pctu(hf.PAnalogs))
	switch ca := hf.CrossAsset; {
	case ca != nil && hf.PCross != nil:
		models += fmt.Sprintf(". A third, trained on %d assets, says %s; in testing it was right %s of the time against %s for guessing. Averaged", ca.Assets, pctu(*hf.PCross), pctu(ca.Overall.Accuracy), pctu(ca.Overall.BaseAccuracy))
	case (hf.PLogistic > hf.BaseRate) != (hf.PAnalogs > hf.BaseRate):
		models += ". They disagree on whether that's above or below its usual chance. Averaged"
	default:
		models += ". Averaged"
	}
	if hf.CalibrationNote == "" {
		models += " and corrected for how such forecasts turned out before"
	}
	w = append(w, models+fmt.Sprintf(", that's %s.", pctu(hf.PModel)))
	if ca := hf.CrossAsset; ca != nil && !ca.Used {
		w = append(w, fmt.Sprintf("A model trained on %d assets says %s. It hasn't beaten guessing in testing, so it isn't used.", ca.Assets, pctu(ca.P)))
	}
	if math.Abs(hf.NewsShift) >= 0.001 {
		w = append(w, fmt.Sprintf("The news isn't part of this forecast. Counting it would add %s, but doing so hasn't made forecasts better.", pp(hf.NewsShift)))
	} else {
		w = append(w, "The news isn't part of this forecast, and counting it would hardly change it.")
	}
	if hf.Size != nil || hf.SizeNote != "" {
		w = append(w, sizeLine(hf))
	}
	if hf.EarningsNote != "" {
		w = append(w, hf.EarningsNote)
	}
	if hf.Range.Shown {
		w = append(w, fmt.Sprintf("The price range: %s we expect it to end between %s and %s, and %s on average. %s",
			howOften(hf.Range.Often), pct(hf.ReturnRange["p10"]), pct(hf.ReturnRange["p90"]), pct(hf.ExpectedReturn), hf.Range.Note))
	} else {
		w = append(w, hf.Range.Note)
	}
	if hf.Vol != nil {
		w = append(w, hf.Vol.Note)
	}
	return w
}

// similarDays starts the line about them, which a scan quotes on its own.
const similarDays = "Similar days"

// whole writes a count with commas.
func whole(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return num(float64(n))
}

func headline(r *Report) string {
	var parts []string
	for _, h := range r.Horizons {
		if h.Available {
			parts = append(parts, fmt.Sprintf("%s: %s (%s up)", h.Key, SignalText(h.Signal), pctu(h.PUp)))
		}
	}
	return strings.Join(parts, " · ")
}

func templateNarrative(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s) last traded at %s %s (%s on the day).\n\n", r.Name, r.Symbol, num(r.Price), r.Currency, pct(r.Change1d))
	for _, h := range r.Horizons {
		if !h.Available {
			continue
		}
		fmt.Fprintf(&b, "%s: %s, with a %s chance of a higher price. ", h.Label, strings.ToLower(SignalText(h.Signal)), pctu(h.PUp))
		switch h.Status {
		case "validated":
			fmt.Fprintf(&b, "This forecast passed its test on past prices, which is no promise. ")
		case "weak":
			fmt.Fprintf(&b, "The evidence is weak and may be luck, so no direction is called. ")
		default:
			fmt.Fprintf(&b, "It did no better than guessing here, so go by how often it usually rises (%s). ", pctu(h.BaseRate))
		}
		if len(h.GroupImpact) > 0 {
			g := h.GroupImpact[0]
			fmt.Fprintf(&b, "The biggest influence is %s (%s).", strings.ToLower(g.Group), pp(g.ProbImpact))
		}
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

func quantSummary(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Price %.6g %s (1d %s). Class %s. Benchmark %s. History %d bars from %s.\n", r.Price, r.Currency, pct(r.Change1d), r.Class, r.Benchmark, r.HistoryBars, r.HistoryFrom)
	for _, h := range r.Horizons {
		if !h.Available {
			fmt.Fprintf(&b, "\n[%s] unavailable: %s\n", h.Label, h.Reason)
			continue
		}
		e := h.Validation.Ensemble
		fmt.Fprintf(&b, "\n[%s, %d bars] P(up) model=%.1f%% (base rate %.1f%%). OOS hit %.1f%% vs baseline %.1f%%, Brier skill %+.2f%%, AUC %.3f, n_eff=%d.\n",
			h.Label, h.Bars, 100*h.PModel, 100*h.BaseRate, 100*e.Accuracy, 100*e.BaseAccuracy, 100*e.BrierSkill, e.AUC, e.NEffective)
		if h.CalibrationNote != "" {
			fmt.Fprintf(&b, "  %s\n", h.CalibrationNote)
		}
		for i, d := range h.Drivers {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&b, "  driver: %s → %s\n", describe(d.Key, d.Value), pp(d.ProbImpact))
		}
		fmt.Fprintf(&b, "  analogs: %.0f%% of %d similar setups rose; median %s.\n", 100*h.Analogs.UpRate, h.Analogs.K, pct(h.Analogs.MedianReturn))
	}
	if n := r.Earnings.Next; n == nil || n.Estimated {
		fmt.Fprintf(&b, "\nNext earnings: %s\n", r.Earnings.Note)
	} else {
		fmt.Fprintf(&b, "\nNext earnings: %s (%s), %d bars away. Past reports moved the stock ±%.1f%% on average vs ±%.1f%% on a normal day; EPS beat rate %.0f%%.\n",
			n.Date, timingLabel(n.Time), n.BarsAway, 100*r.Earnings.AvgAbsMove, 100*r.Earnings.NormalMove, 100*r.Earnings.BeatRate)
	}
	for _, rk := range r.Ranks {
		fmt.Fprintf(&b, "Cross-asset ranking (%s, %s): #%d of %d, P(beat median)=%.1f%%, model status %s.\n", rk.Universe, rk.Horizon, rk.Item.Rank, rk.Item.Of, 100*rk.Item.POutperform, rk.Status)
	}
	b.WriteString("\nKey readings:\n")
	for _, ir := range r.Indicators {
		fmt.Fprintf(&b, "  %s: %s (%s)\n", ir.Name, ir.Display, ir.Signal)
	}
	return b.String()
}

func dataWarnings(r *Report, ser *market.Series, mat *features.Matrix) []string {
	var w []string
	if last, err := time.Parse("2006-01-02", r.AsOf); err == nil {
		limit := 5 * 24 * time.Hour
		if r.Class == string(market.ClassCrypto) {
			limit = 2 * 24 * time.Hour
		}
		if time.Since(last) > limit {
			w = append(w, fmt.Sprintf("The latest price is from %s, so it may be out of date.", r.AsOf))
		}
	}
	if time.Since(ser.FetchedAt) > 12*time.Hour {
		w = append(w, "We couldn't get newer prices, so these are the last ones we have.")
	}
	if r.Provider == "nasdaq" {
		w = append(w, nasdaqPrices)
	}
	if r.Provider == "coingecko" {
		w = append(w, coingeckoPrices)
	}
	if len(mat.Dropped) > 0 {
		w = append(w, leftOut)
	}
	tested := slices.ContainsFunc(r.Horizons, func(h HorizonForecast) bool { return h.Available })
	if tested && r.HistoryBars < 1500 {
		w = append(w, fmt.Sprintf("There are only %d days of prices, so the test results are rough.", r.HistoryBars))
	}
	return w
}

func chart(ser *market.Series, mat *features.Matrix, n int) Chart {
	start := max(0, len(ser.Bars)-n)
	var c Chart
	for i := start; i < len(ser.Bars); i++ {
		b := ser.Bars[i]
		c.Dates = append(c.Dates, b.Date)
		c.Open, c.High, c.Low, c.Close, c.Volume = append(c.Open, b.Open), append(c.High, b.High), append(c.Low, b.Low), append(c.Close, b.Close), append(c.Volume, b.Volume)
		c.SMA50 = append(c.SMA50, NullFloat(mat.Raw["sma50"][i]))
		c.SMA200 = append(c.SMA200, NullFloat(mat.Raw["sma200"][i]))
	}
	return c
}

// targetDate is the day a horizon resolves on, bars trading days after the last
// of dates; seen is when the prices were fetched. Where holidays aren't known they
// still add up to about two weeks over a year, so a long horizon there takes as
// many days as the last such stretch of this asset's bars.
func targetDate(dates []string, bars int, v market.Venue, seen time.Time) string {
	last := len(dates) - 1
	if last < 0 {
		return ""
	}
	if !v.Sure() && bars > 63 && last >= bars {
		d, err1 := time.Parse(time.DateOnly, dates[last])
		from, err2 := time.Parse(time.DateOnly, dates[last-bars])
		if err1 == nil && err2 == nil {
			before := d.Add(d.Sub(from)).AddDate(0, 0, -1).Format(time.DateOnly)
			return v.After(before, 1, time.Time{})
		}
	}
	return v.After(dates[last], bars, seen)
}

func sigmoid(z float64) float64 { return 1 / (1 + math.Exp(-z)) }
func logit(p float64) float64 {
	p = math.Max(1e-6, math.Min(1-1e-6, p))
	return math.Log(p / (1 - p))
}

// SortByOpportunity orders reports for the scanner: validated long signals
// first, by conviction then expected return.
func SortByOpportunity(items []ScanItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].ExpectedReturn > items[j].ExpectedReturn
	})
}

// useFold replaces the final cross-asset model, which was trained on data
// after the replay date, with the walk-forward fold covering that date: for the
// forecast and for the inputs shown to explain it.
func useFold(ap *pooled.DirApplied, asOf string) {
	ap.Live = ap.OOS[len(ap.OOS)-1]
	for _, f := range ap.Model.Folds {
		if asOf < f.From || asOf > f.To {
			continue
		}
		weight := make(map[string]float64, len(f.W))
		for j, k := range ap.Model.Keys {
			weight[k] = f.W[j]
		}
		for i := range ap.Drivers {
			d := &ap.Drivers[i]
			d.Weight = weight[d.Key]
			d.Contribution = d.Weight * d.Z
			d.ProbImpact = ap.Live * (1 - ap.Live) * d.Contribution
		}
		sort.Slice(ap.Drivers, func(i, j int) bool {
			return math.Abs(ap.Drivers[i].Contribution) > math.Abs(ap.Drivers[j].Contribution)
		})
		return
	}
}

// fillCross describes the cross-asset model's part in a forecast. record is
// its out-of-sample record as known at the forecast date; with none there is
// nothing to judge it by, so it is left out.
func fillCross(hf *HorizonForecast, ap *pooled.DirApplied, res *model.Result, used bool, record *model.Metrics, testTo string) {
	if record == nil || math.IsNaN(ap.Live) {
		return
	}
	p := ap.Live
	if used {
		hf.PCross = &p
	}
	m := ap.Model
	ca := &CrossAssetInfo{Pool: m.Pool, Used: used, Assets: len(m.Assets), InSample: ap.InSample, P: p, Overall: *record,
		OnAsset: res.Validation.External, TestFrom: m.TestFrom, TestTo: testTo, TrainedAt: m.TrainedAt}
	for i, d := range ap.Drivers {
		if i >= 12 {
			break
		}
		ca.Drivers = append(ca.Drivers, d)
	}
	hf.CrossAsset = ca
}

// optionsView reads the options-implied move to a horizon's target date from
// the first expiry on or after it (scaled back by √time when the expiry is
// later), and the model's own expected absolute move for comparison.
func optionsView(exps []market.Expiry, hf *HorizonForecast, asOf string) *OptionsView {
	if len(exps) == 0 || hf.TargetDate == "" || hf.Vol == nil {
		return nil
	}
	start, err1 := time.Parse("2006-01-02", asOf)
	target, err2 := time.Parse("2006-01-02", hf.TargetDate)
	if err1 != nil || err2 != nil {
		return nil
	}
	for _, e := range exps {
		exp, err := time.Parse("2006-01-02", e.Date)
		if err != nil || exp.Before(target) {
			continue
		}
		if exp.Sub(target) > 60*24*time.Hour {
			return nil // nearest listed expiry is too far beyond the horizon
		}
		scale := math.Sqrt(target.Sub(start).Hours() / math.Max(1, exp.Sub(start).Hours()))
		// The typical absolute move is about 0.8 σ.
		return &OptionsView{Expiry: e.Date, ImpliedMove: e.ImpliedMove * scale, ImpliedVol: e.ImpliedVol, ModelMove: 0.8 * hf.Vol.Over}
	}
	return nil
}

func optionsLine(hf *HorizonForecast) string {
	o := hf.Options
	cmp := "about the same as"
	switch {
	case o.ModelMove > 1.25*o.ImpliedMove:
		cmp = "wider than"
	case o.ModelMove < 0.8*o.ImpliedMove:
		cmp = "narrower than"
	}
	return fmt.Sprintf("The options market expects a move of about ±%s by %s. Our figure, ±%s, is %s that.",
		pctu(o.ImpliedMove), hf.TargetDate, pctu(o.ModelMove), cmp)
}
