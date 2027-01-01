package tracker

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/evidence"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// A forecast is switched off when its live record is worse than always giving the
// base rate by more than luck explains, at any of the daily looks (see
// evidence.Mean). The figures come from evidence.TestRates; DECISIONS.md has them.
//
// One asset alone says little, so its own check covers only a day ahead, where
// separate results come fastest, and catches only gross errors. The assets of a
// class are also judged together, for a day, a week and a month ahead: that finds
// a method that has stopped working years sooner. A year ahead can't be judged
// live: 20 separate years would be needed.
//
// Only the method in use is judged. Its predecessors' mistakes aren't its own.
const (
	driftAsset = 0.01 // how often one asset may be switched off by luck: about 100 are watched
	driftGroup = 0.05 // and one class
)

// driftWindow is how far back each check looks, in days, so that good years long
// ago can't hide a method that stopped working.
var driftWindow = map[string]int{"1d": 2 * 365, "1w": 3 * 365, "1m": 5 * 365}

type driftCache struct {
	mu     sync.RWMutex
	m      map[string]*engine.Drift
	groups map[string]string // symbol → group
}

func driftKey(who, horizon string) string { return who + "|" + horizon }

// Drift implements engine.DriftMonitor. It returns nil unless the live record of
// this symbol, or of its class together, is worse than always forecasting the
// base rate.
func (t *Tracker) Drift(symbol, horizon string) *engine.Drift {
	t.drift.mu.RLock()
	defer t.drift.mu.RUnlock()
	group, ok := t.drift.groups[symbol]
	if !ok {
		group = driftGroupOf(symbol, "")
	}
	for _, who := range []string{symbol, group} {
		if d := t.drift.m[driftKey(who, horizon)]; d != nil {
			c := *d
			return &c
		}
	}
	return nil
}

// Drifting lists everything switched off (for the track record page).
func (t *Tracker) Drifting() []DriftRow {
	t.drift.mu.RLock()
	defer t.drift.mu.RUnlock()
	out := []DriftRow{}
	for k, d := range t.drift.m {
		i := strings.LastIndexByte(k, '|')
		row := DriftRow{Symbol: k[:i], Horizon: k[i+1:], Drift: *d}
		if d.Group != "" {
			row.Symbol = ""
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Symbol+out[i].Horizon < out[j].Symbol+out[j].Horizon
	})
	return out
}

// DriftRow is a switched-off forecast: of one symbol, or with Symbol "" of Group.
type DriftRow struct {
	Symbol  string `json:"symbol"`
	Horizon string `json:"horizon"`
	engine.Drift
}

// RefreshDrift recomputes the drift table from resolved predictions.
func (t *Tracker) RefreshDrift(ctx context.Context) error {
	res, err := t.Store.ResolvedPredictions(ctx)
	if err != nil {
		return err
	}
	m, groups := computeDrift(res)
	t.drift.mu.Lock()
	t.drift.m, t.drift.groups = m, groups
	t.drift.mu.Unlock()
	return nil
}

// driftGroupOf names the assets a symbol is judged with; "" for none. class may
// be unknown ("").
func driftGroupOf(symbol, class string) string {
	switch market.AssetClass(class) {
	case market.ClassEquity, market.ClassETF:
		return "stocks and funds"
	case market.ClassCrypto:
		return "crypto"
	case market.ClassFuture:
		return "commodities"
	case "", market.ClassUnknown:
	default:
		return ""
	}
	switch {
	case market.IsCrypto(symbol):
		return "crypto"
	case strings.HasSuffix(symbol, "=F"):
		return "commodities"
	case strings.HasPrefix(symbol, "^"):
		return ""
	}
	return "stocks and funds"
}

// computeDrift expects at most one forecast per symbol, horizon, day and method,
// as the store returns them.
func computeDrift(res []store.Prediction) (map[string]*engine.Drift, map[string]string) {
	type pool struct {
		ps      []store.Prediction
		group   string
		horizon string
	}
	pools, groups := map[string]*pool{}, map[string]string{}
	put := func(who, group string, p store.Prediction) {
		k := driftKey(who, p.Horizon)
		if pools[k] == nil {
			pools[k] = &pool{group: group, horizon: p.Horizon}
		}
		pools[k].ps = append(pools[k].ps, p)
	}
	for _, p := range res {
		if p.Method != engine.Method || p.RealizedReturn == nil || p.ExitDate == nil || driftWindow[p.Horizon] == 0 {
			continue
		}
		group := driftGroupOf(p.Symbol, p.Class)
		groups[p.Symbol] = group
		if group != "" {
			put(group, group, p)
		}
		if p.Horizon == "1d" {
			put(p.Symbol, "", p)
		}
	}
	out := map[string]*engine.Drift{}
	for k, pl := range pools {
		alpha := driftAsset
		if pl.group != "" {
			alpha = driftGroup
		}
		if d := drifted(pl.ps, pl.horizon, alpha); d != nil {
			d.Group = pl.group
			out[k] = d
		}
	}
	return out, groups
}

// drifted judges one record, or returns nil when it isn't clearly worse than the
// base rate.
func drifted(ps []store.Prediction, horizon string, alpha float64) *engine.Drift {
	last := ""
	for _, p := range ps {
		last = max(last, p.AsOf)
	}
	end, err := time.Parse(time.DateOnly, last)
	if err != nil {
		return nil
	}
	from := end.AddDate(0, 0, -driftWindow[horizon]).Format(time.DateOnly)
	d := engine.Drift{FirstAsOf: last, LastAsOf: last}
	var worse pairs
	assets := map[string]bool{}
	for _, p := range ps {
		if p.AsOf < from {
			continue
		}
		y := b2f(*p.RealizedReturn > 0)
		worse.add(p, sq(p.PUp-y), sq(usualRate(p)-y))
		d.HitRate += b2f((p.PUp > 0.5) == (y == 1))
		d.FirstAsOf = min(d.FirstAsOf, p.AsOf)
		assets[p.Symbol] = true
	}
	e := evidence.Mean(worse.points, spans[horizon], alpha)
	if e.Periods < evidence.MinPeriods || e.Low <= 0 {
		return nil
	}
	n := float64(e.N)
	d.N, d.Periods, d.Assets = e.N, e.Periods, len(assets)
	d.Brier, d.BaseBrier, d.HitRate = worse.ours/n, worse.guess/n, d.HitRate/n
	return &d
}
