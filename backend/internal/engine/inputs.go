package engine

import (
	"context"
	"math"
	"slices"
	"sort"
	"sync"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/say"
)

// prepared is everything derived from data before modelling.
type prepared struct {
	asOf      string // replay date; "" when analysing today
	ser       *market.Series
	full      *market.Series // untruncated history (replays: what happened next)
	class     market.AssetClass
	benchmark string
	mat       *features.Matrix
	events    []earnings.Event
	covered   bool              // symbol is within the earnings calendar's coverage
	checkedTo string            // the last day up to which its reports are known; "" when nothing ahead is
	planned   *earnings.Planned // its next report as listed by Alpha Vantage; nil in replays
	warnings  []string
	final     bool // the last bar's close can't change any more
}

// prepare loads the asset, its benchmark, macro series, crypto sentiment and
// earnings history, and builds the feature matrix. Context failures degrade
// the analysis (with a warning) but never block it.
//
// asOf (YYYY-MM-DD, optional) replays the past: the asset's history is cut at
// that date, so every model trains only on what was known then. External
// series need no cutting because every feature is causal (each row only reads
// data dated on or before it). Earnings results published later are hidden.
//
// onClose drops a bar that is still in progress, so that what comes out rests on
// closes that can't change any more.
func (e *Engine) prepare(ctx context.Context, symbol string, force bool, asOf string, onClose bool) (*prepared, error) {
	ser, err := e.Market.Series(ctx, symbol, force)
	if err != nil {
		return nil, err
	}
	full := ser
	if asOf != "" {
		cut := sort.Search(len(ser.Bars), func(i int) bool { return ser.Bars[i].Date > asOf })
		if cut == 0 {
			return nil, say.Errorf("%s has no prices from %s or earlier. Its first are from %s.", symbol, longDay(asOf), longDay(ser.Bars[0].Date))
		}
		trunc := *ser
		trunc.Bars = ser.Bars[:cut:cut]
		trunc.Meta.Price = trunc.Bars[cut-1].Close
		ser = &trunc
	}
	if i := ser.LastFinal(); onClose && i < len(ser.Bars)-1 {
		trunc := *ser
		trunc.Bars = ser.Bars[: i+1 : i+1]
		if i >= 0 {
			trunc.Meta.Price = trunc.Bars[i].Close
		}
		ser = &trunc
	}
	if len(ser.Bars) < 300 {
		return nil, tooFew(symbol, len(ser.Bars), asOf)
	}
	p := &prepared{asOf: asOf, ser: ser, full: full, class: ser.Meta.Class, final: onClose || ser.Final(len(ser.Bars)-1)}
	if p.class == market.ClassUnknown && market.IsCrypto(symbol) {
		p.class = market.ClassCrypto
		ser.Meta.Class = p.class
	}
	in := features.Inputs{Asset: ser, Macro: map[string]*market.Series{}}
	p.benchmark = market.Benchmark(symbol, p.class)
	var wg sync.WaitGroup
	var mu sync.Mutex
	fetch := func(sym string, assign func(*market.Series)) {
		defer wg.Done()
		s, err := e.Market.Series(ctx, sym, false)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			e.Log.Warn("input left out", "symbol", symbol, "input", sym, "err", err)
			p.warnings = append(p.warnings, "Some of the market prices we compare it with couldn't be fetched, so they were left out.")
			return
		}
		assign(s)
	}
	if p.benchmark != symbol {
		wg.Add(1)
		go fetch(p.benchmark, func(s *market.Series) { in.Benchmark = s })
	}
	for _, sym := range []string{"^VIX", "^TNX", "DX-Y.NYB", "^VIX3M", "^SKEW", "^VVIX"} {
		if sym == symbol {
			continue
		}
		wg.Add(1)
		go fetch(sym, func(s *market.Series) { in.Macro[sym] = s })
	}
	if p.class == market.ClassCrypto {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fg, err := e.Market.FearGreed(ctx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				p.warnings = append(p.warnings, fearGreedMissing)
				e.Log.Warn("fear and greed index", "err", err)
				return
			}
			in.FearGreed = fg
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			fd, err := e.Market.Funding(ctx, symbol)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				p.warnings = append(p.warnings, fundingMissing)
				return
			}
			in.Funding = fd
		}()
	}
	wg.Wait()
	sort.Strings(p.warnings) // the fetches finish in any order
	p.warnings = slices.Compact(p.warnings)
	// A cancelled run fails every fetch above. Those are normally survivable, so
	// without this it would go on to produce a forecast missing most inputs.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if e.Earnings != nil && p.class == market.ClassEquity {
		evs, covered := e.Earnings.Events(ctx, symbol)
		if asOf != "" {
			hideLaterResults(evs, asOf)
		}
		p.events, p.covered = evs, covered
		if covered {
			p.checkedTo = e.Earnings.CheckedTo(ctx, ser.Bars[len(ser.Bars)-1].Date, calendarDays)
			if asOf == "" {
				p.planned = e.Earnings.Planned(ctx, symbol)
			}
		}
		if from := e.Earnings.CoveredFrom(); covered && from != "" {
			ei := &features.EarningsInput{CoveredFrom: from}
			for _, ev := range evs {
				ei.Events = append(ei.Events, features.EarningsEvent{Date: ev.Date, Time: ev.Time, Surprise: ev.SurprisePct})
			}
			in.Earnings = ei
		}
	}
	p.mat = features.Build(in)
	return p, nil
}

// hideLaterResults blanks what wasn't public at the close of asOf: results of
// later reports, their final consensus, and reports made that same evening.
// A same-day report with unknown timing is hidden too, as it may have come
// after the close.
func hideLaterResults(evs []earnings.Event, asOf string) {
	for i := range evs {
		ev := &evs[i]
		if ev.Date > asOf || (ev.Date == asOf && ev.Time != "pre") {
			ev.EPS, ev.Forecast, ev.SurprisePct, ev.Upcoming = math.NaN(), math.NaN(), math.NaN(), true
		}
	}
}

// MatrixSource adapts prepare for the pooled-model trainer.
func (e *Engine) MatrixSource(ctx context.Context, symbol string) (*features.Matrix, *market.Series, error) {
	p, err := e.prepare(ctx, symbol, false, "", false)
	if err != nil {
		return nil, nil, err
	}
	return p.mat, p.ser, nil
}
