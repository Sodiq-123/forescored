package tracker

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

const (
	publicTTL    = time.Minute // how long a computed public record is reused
	publicRecent = 30          // forecasts listed on the page; the CSV has them all
)

// PublicRecord is the part of the track record anyone may see: publicAssets
// only, because the rest would show what members follow. It has no
// price levels, report ids or forecasts still open beyond their count.
type PublicRecord struct {
	Counted    string           `json:"counted"`
	Current    CurrentRecord    `json:"current"` // the method in use; the figures below cover the one before it
	Assets     int              `json:"assets"`  // how many assets the record covers, scored yet or not
	Total      int              `json:"total"`
	Open       int              `json:"open"`
	Since      string           `json:"since"`      // when the first method's earliest scored forecast was made; "" before any is scored
	LastScored string           `json:"lastScored"` // the latest day one of them was scored on
	Overall    Stats            `json:"overall"`
	ByHorizon  map[string]Stats `json:"byHorizon"`
	NoEdge     int              `json:"noEdge"` // scored forecasts where the model said it had no edge
	Recent     []PublicForecast `json:"recent"`

	Scored []PublicForecast `json:"-"` // every scored forecast that counts, for the CSV
}

// PublicForecast is one scored forecast.
type PublicForecast struct {
	Symbol   string  `json:"symbol"`
	Horizon  string  `json:"horizon"`
	MadeOn   string  `json:"madeOn"`   // UTC
	ScoredOn string  `json:"scoredOn"` // the day whose close decided it
	Signal   string  `json:"signal"`
	Status   string  `json:"status"`
	PUp      float64 `json:"pUp"`
	Return   float64 `json:"return"`
	Right    bool    `json:"right"`
	Method   int     `json:"method"`
	Called   bool    `json:"called"` // it said up or down; the current method does so only with a tested model

	// The size-of-move forecast, when a tested model made one.
	PBigger   *float64 `json:"pBigger,omitempty"`
	UsualMove *float64 `json:"usualMove,omitempty"` // as a share of the price
	SizeRight *bool    `json:"sizeRight,omitempty"`
}

type publicCache struct {
	mu  sync.Mutex
	rec *PublicRecord
	at  time.Time
}

// Public returns the public record, at most publicTTL old. Callers share the
// result, so they must not change it.
func (t *Tracker) Public(ctx context.Context) (*PublicRecord, error) {
	// Held while computing, so many callers at once cost one computation.
	t.public.mu.Lock()
	defer t.public.mu.Unlock()
	if t.public.rec != nil && time.Since(t.public.at) < publicTTL {
		return t.public.rec, nil
	}
	// Others are waiting for this too, so it goes on if this caller leaves.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	rec, res, err := t.summarise(ctx, publicAssets)
	if err != nil {
		return nil, err
	}
	t.public.rec, t.public.at = publicRecord(rec, res), time.Now()
	return t.public.rec, nil
}

func publicRecord(rec *Record, res []store.Prediction) *PublicRecord {
	out := &PublicRecord{Counted: rec.Counted, Current: rec.Current, Assets: len(publicAssets), Total: rec.Total, Open: rec.Open, Overall: rec.Overall, ByHorizon: rec.ByHorizon,
		NoEdge: rec.ByStatus["no_edge"].N, Scored: make([]PublicForecast, 0, len(res))}
	for _, p := range res {
		if p.RealizedReturn == nil || p.ExitDate == nil {
			continue
		}
		f := PublicForecast{Symbol: p.Symbol, Horizon: p.Horizon, MadeOn: p.CreatedAt[:len(time.DateOnly)], ScoredOn: *p.ExitDate,
			Signal: p.Signal, Status: p.Status, PUp: p.PUp, Return: *p.RealizedReturn, Right: right(p.Signal, p.PUp, *p.RealizedReturn),
			Method: p.Method, Called: engine.Called(p.Signal)}
		if sized(p) {
			usual, ok := math.Expm1(*p.UsualMove), (*p.PBigger > 0.5) == wasBigger(p)
			f.PBigger, f.UsualMove, f.SizeRight = p.PBigger, &usual, &ok
		}
		out.Scored = append(out.Scored, f)
		if p.Method >= engine.Method {
			continue
		}
		if out.Since == "" || f.MadeOn < out.Since {
			out.Since = f.MadeOn
		}
		out.LastScored = max(out.LastScored, f.ScoredOn)
	}
	// Stable, so forecasts scored on the same day stay newest made first.
	sort.SliceStable(out.Scored, func(i, j int) bool { return out.Scored[i].ScoredOn > out.Scored[j].ScoredOn })
	out.Recent = out.Scored[:min(len(out.Scored), publicRecent)]
	return out
}
