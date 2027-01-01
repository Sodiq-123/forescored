// Package tracker resolves past predictions against what actually happened
// and summarises the live (true out-of-sample) track record.
package tracker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/store"
)

type Tracker struct {
	Store  *store.Store
	Market *market.Service
	Log    *slog.Logger

	drift  driftCache
	public publicCache
}

// Resolve scores every prediction whose horizon has elapsed, once the exit
// day's close is final. Returns the number resolved.
func (t *Tracker) Resolve(ctx context.Context) (int, error) {
	due, err := t.Store.DuePredictions(ctx, time.Now().UTC().Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	bySym := map[string][]store.Prediction{}
	for _, p := range due {
		bySym[p.Symbol] = append(bySym[p.Symbol], p)
	}
	n := 0
	var failed []error
	for sym, preds := range bySym {
		ser, err := t.Market.Series(ctx, sym, false)
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		if err != nil {
			t.Log.Warn("resolve: no data", "symbol", sym, "err", err)
			continue
		}
		for _, p := range preds {
			exit, r, ok := outcome(ser, p)
			if !ok {
				continue // horizon not complete in the data yet
			}
			if err := t.Store.ResolvePrediction(ctx, p.ID, exit, r); err != nil {
				failed = append(failed, fmt.Errorf("store the outcome of prediction %d: %w", p.ID, err))
				continue
			}
			n++
		}
	}
	if err := t.RefreshDrift(ctx); err != nil {
		t.Log.Warn("drift refresh", "err", err)
	}
	return n, errors.Join(failed...)
}

// outcome is how a forecast turned out: the day its horizon ended and the
// return to that day's close. ok is false while either close isn't known.
func outcome(ser *market.Series, p store.Prediction) (exit string, r float64, ok bool) {
	// Locate the bar the prediction was made on (last bar ≤ as_of).
	i := sort.Search(len(ser.Bars), func(k int) bool { return ser.Bars[k].Date > p.AsOf }) - 1
	if i < 0 || i+p.Bars >= len(ser.Bars) || !ser.Final(i) || !ser.Final(i+p.Bars) {
		return "", 0, false
	}
	// A coin trades every day, so its horizon ends on a known one. With a day
	// missing from the prices, counting bars would end on another.
	if p.Class == string(market.ClassCrypto) {
		d, err := time.Parse(time.DateOnly, p.AsOf)
		if err != nil || ser.Bars[i].Date != p.AsOf || ser.Bars[i+p.Bars].Date != d.AddDate(0, 0, p.Bars).Format(time.DateOnly) {
			return "", 0, false
		}
	}
	// Both prices from the current (consistently adjusted) series.
	return ser.Bars[i+p.Bars].Date, ser.Bars[i+p.Bars].Close/ser.Bars[i].Close - 1, true
}

type Stats struct {
	N         int     `json:"n"`
	HitRate   float64 `json:"hitRate"`
	Brier     float64 `json:"brier"`
	AvgReturn float64 `json:"avgReturn"` // average realised return in the signal's direction, over BUY and SELL signals only
	BaseRate  float64 `json:"baseRate"`  // share of periods that were up
	BaseBrier float64 `json:"baseBrier"` // Brier of always giving the usual rate known at the time (50% where none was saved)
}

// counted says which forecasts the record is made of.
const counted = "Each asset and horizon counts once per trading day, using the first forecast made from that day's closing price, so running the analysis again can't replace a bad call. Until 31 December 2026 a forecast could also be made while the day was still trading."

// Record is the live track record. Methods judges every method on its own.
// Forecasts made by the current rules are also in Current; everything from Total
// to ByStatus covers the first method only.
type Record struct {
	Counted     string             `json:"counted"` // which forecasts count
	Methods     []MethodRecord     `json:"methods"` // newest first
	Current     CurrentRecord      `json:"current"`
	Total       int                `json:"total"`
	Open        int                `json:"open"`
	Overall     Stats              `json:"overall"`
	ByHorizon   map[string]Stats   `json:"byHorizon"`
	BySignal    map[string]Stats   `json:"bySignal"`
	ByStatus    map[string]Stats   `json:"byStatus"`
	ModelOnly   Stats              `json:"modelOnly"` // every method: the model's chance without news
	WithNews    Stats              `json:"withNews"`  // every method: the same with the news counted, whether or not it was used
	Calibration []model.Bucket     `json:"calibration"`
	Recent      []store.Prediction `json:"recent"`
	Drift       []DriftRow         `json:"drift"` // symbols/horizons demoted by live monitoring
	Pending     []store.Prediction `json:"pending"`
}

// pendingShown caps the list of open predictions sent to the page (not the count).
const pendingShown = 200

func (t *Tracker) Summary(ctx context.Context) (*Record, error) {
	rec, _, err := t.summarise(ctx, nil)
	return rec, err
}

// summarise returns the record and every scored forecast it was made from. With
// only set, no other asset counts.
func (t *Tracker) summarise(ctx context.Context, only map[string]bool) (*Record, []store.Prediction, error) {
	res, err := t.Store.ResolvedPredictions(ctx)
	if err != nil {
		return nil, nil, err
	}
	open, err := t.Store.OpenPredictions(ctx, math.MaxInt32)
	if err != nil {
		return nil, nil, err
	}
	if only != nil {
		other := func(p store.Prediction) bool { return !only[p.Symbol] }
		res, open = slices.DeleteFunc(res, other), slices.DeleteFunc(open, other)
	}
	first, now := splitMethods(res)
	firstOpen, nowOpen := splitMethods(open)
	rec := &Record{Counted: counted, Methods: judge(res, open), Current: currentRecord(now, nowOpen), Total: len(first), Open: len(firstOpen), Pending: open[:min(len(open), pendingShown)]}
	group := func(key func(store.Prediction) string, prob func(store.Prediction) float64) map[string]Stats {
		acc := map[string][]store.Prediction{}
		for _, p := range first {
			acc[key(p)] = append(acc[key(p)], p)
		}
		out := map[string]Stats{}
		for k, ps := range acc {
			out[k] = stats(ps, prob)
		}
		return out
	}
	final := func(p store.Prediction) float64 { return p.PUp }
	rec.Overall = stats(first, final)
	rec.ByHorizon = group(func(p store.Prediction) string { return p.Horizon }, final)
	rec.BySignal = group(func(p store.Prediction) string { return p.Signal }, final)
	rec.ByStatus = group(func(p store.Prediction) string { return p.Status }, final)
	// Both as plain up-or-down calls: under method 1 the signal included the
	// news, and under method 2 it doesn't.
	quant := make([]store.Prediction, len(res))
	for i, p := range res {
		p.Signal = ""
		quant[i] = p
	}
	rec.ModelOnly = stats(quant, func(p store.Prediction) float64 { return p.PModel })
	rec.WithNews = stats(quant, func(p store.Prediction) float64 { return p.PModel + p.NewsShift })

	var pr, y, ret []float64
	for _, p := range res {
		if p.RealizedReturn == nil {
			continue
		}
		pr = append(pr, p.PUp)
		r := *p.RealizedReturn
		y = append(y, b2f(r > 0))
		ret = append(ret, math.Log1p(r))
	}
	rec.Calibration = model.Calibration(pr, y, ret)
	rec.Drift = t.Drifting()
	if len(res) > 100 {
		rec.Recent = res[:100]
	} else {
		rec.Recent = res
	}
	return rec, res, nil
}

func stats(ps []store.Prediction, prob func(store.Prediction) float64) Stats {
	var s Stats
	var hit, brier, usual, ret, up, calls float64
	for _, p := range ps {
		if p.RealizedReturn == nil {
			continue
		}
		r := *p.RealizedReturn
		y := b2f(r > 0)
		pu := prob(p)
		s.N++
		up += y
		brier += (pu - y) * (pu - y)
		b := 0.5
		if p.BaseRate != nil {
			b = *p.BaseRate
		}
		usual += (b - y) * (b - y)
		hit += b2f(right(p.Signal, pu, r))
		switch {
		case strings.Contains(p.Signal, "BUY"):
			ret += r
			calls++
		case strings.Contains(p.Signal, "SELL"):
			ret -= r
			calls++
		}
	}
	if s.N > 0 {
		n := float64(s.N)
		s.HitRate, s.Brier, s.BaseBrier, s.BaseRate = hit/n, brier/n, usual/n, up/n
	}
	if calls > 0 {
		s.AvgReturn = ret / calls
	}
	return s
}

// right says whether a forecast was a hit: a BUY that rose, a SELL that
// didn't, or without either, a probability on the side it went.
func right(signal string, pUp, r float64) bool {
	switch {
	case strings.Contains(signal, "BUY"):
		return r > 0
	case strings.Contains(signal, "SELL"):
		return r <= 0
	default:
		return (pUp > 0.5) == (r > 0)
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
