package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"sync"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

// showWarned measures the ranges of shares and funds on days with a warning, and
// with a report inside, for the pool the warnings learn from and for the other
// S&P 500 members since 2008. The extra width a warning gives was chosen on the
// pool's days before December 2022; those from 2023 on are the check.
func showWarned(ctx context.Context, out io.Writer, st *store.Store) error {
	var pool, others []string
	for _, u := range []string{"us_large_caps", "global", "international"} {
		pool = append(pool, engine.Universes[u]...)
	}
	members, err := savedMembers(ctx, st)
	if err != nil {
		return err
	}
	for _, s := range members.SymbolsSince("2008-01-01") {
		if !slices.Contains(pool, s) {
			others = append(others, s)
		}
	}
	mkt := map[string]*market.Series{}
	for _, s := range pooled.WarnSymbols {
		a, err := load(ctx, st, s)
		if err != nil {
			return err
		}
		if a == nil {
			return fmt.Errorf("no stored prices for %s", s)
		}
		mkt[s] = a.ser
	}
	assets := map[string]*asset{}
	inputs := func(syms []string, member bool) (ins []pooled.WarnInput, err error) {
		for _, s := range syms {
			a, err := load(ctx, st, s)
			if err != nil {
				return nil, err
			}
			if a == nil || len(a.bars.Close) < 300 || member && a.class != market.ClassEquity ||
				member && pooled.WrongCompany(a.bars.Dates, a.bars.Close, func(d string) bool { return members.MemberOn(s, d) }) {
				continue
			}
			a.ser.Meta.Symbol, a.pool = s, !member
			assets[s] = a
			ins = append(ins, pooled.WarnInput{Meta: a.ser.Meta, Bars: a.ser.Bars, Reports: a.reports, Market: mkt})
		}
		return ins, nil
	}
	mine, err := inputs(pool, false)
	if err != nil {
		return err
	}
	rest, err := inputs(others, true)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nSHARES AND FUNDS ON DAYS WITH A WARNING, OR A REPORT INSIDE")
	for _, h := range market.HorizonsFor(market.ClassEquity) {
		if h.Bars >= 252 {
			continue
		}
		days, err := pooled.WarnHistory(ctx, pooled.PoolEquity, h, mine, rest, "2013-01-01")
		if err != nil {
			return err
		}
		chance := map[string]map[string]float64{}
		for _, d := range days {
			if chance[d.Symbol] == nil {
				chance[d.Symbol] = map[string]float64{}
			}
			chance[d.Symbol][d.Date] = d.P
		}
		report(out, h, warnedDays(assets, chance, h))
	}
	return nil
}

func savedMembers(ctx context.Context, st *store.Store) (pooled.Membership, error) {
	var body []byte
	if err := st.DB().QueryRowContext(ctx, `SELECT body FROM pooled_models WHERE name = 'sp500-membership'`).Scan(&body); err != nil {
		return nil, fmt.Errorf("the list of S&P 500 members is saved when the models are trained: %w", err)
	}
	var m pooled.Membership
	return m, json.Unmarshal(body, &m)
}

// months holds what happened in each calendar month: days near each other, and
// of different assets on one day, aren't separate evidence.
type months map[string]*tally

func warnedDays(assets map[string]*asset, chance map[string]map[string]float64, h market.Horizon) map[string]months {
	out := map[string]months{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for s, a := range assets {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			_, days := vol.Walk(a.bars, h.Bars, int(market.BarsPerYear(a.class)), a.reacts, vol.InUse)
			mine := map[string]months{}
			for _, d := range days {
				date := a.bars.Dates[d.T]
				p, ok := chance[s][date]
				if !ok || !d.Known {
					continue
				}
				period := "since 2023"
				switch {
				case date < "2022-12-01":
					period = "before"
				case date < "2023-01-01":
					continue
				}
				who := "others"
				if a.pool {
					who = "pool"
				}
				add := func(kind string, stretch float64) {
					k := fmt.Sprintf("%-6s %-10s %-24s", who, period, kind)
					if mine[k] == nil {
						mine[k] = months{}
					}
					if mine[k][date[:7]] == nil {
						mine[k][date[:7]] = &tally{}
					}
					t := tally{n: 1}
					if d.Return < stretch*d.Lo {
						t.below = 1
					} else if d.Return <= stretch*d.Hi {
						t.held = 1
					}
					mine[k][date[:7]].add(t)
				}
				warned := p >= pooled.WarnAt
				switch {
				case d.Report:
					add("report inside", 1)
				case warned:
					add("warning", 1)
					if p >= 0.5 {
						add("warning, 50% and up", 1)
					}
					if h.Key == "1d" { // the only distance it widens, see engine/ranges.go
						add("warning, widened", vol.WarnStretch(p))
						if p >= 0.5 {
							add("warning, 50%+, widened", vol.WarnStretch(p))
						}
					}
				default:
					add("neither", 1)
				}
				if d.Report && date >= testFrom {
					period = "since 2022"
					add("report inside", 1)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			for k, ms := range mine {
				if out[k] == nil {
					out[k] = months{}
				}
				for m, t := range ms {
					if out[k][m] == nil {
						out[k][m] = &tally{}
					}
					out[k][m].add(*t)
				}
			}
		})
	}
	wg.Wait()
	return out
}

func report(out io.Writer, h market.Horizon, sums map[string]months) {
	var keys []string
	for k := range sums {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		var all tally
		for _, t := range sums[k] {
			all.add(*t)
		}
		held, spread := all.held/all.n, 0.0
		for _, t := range sums[k] {
			spread += math.Pow(t.held-held*t.n, 2)
		}
		n := float64(len(sums[k]))
		margin := 1.96 * math.Sqrt(spread*n/math.Max(1, n-1)) / all.n
		fmt.Fprintf(out, "%s %s held %.1f%% (±%.1f)  below %.1f%%  %.0f days in %.0f months\n", h.Key, k, 100*held, 100*margin, 100*all.below/all.n, all.n, n)
	}
}

// warnedOnly skips the comparison of rules, which takes longer.
func warnedOnly() bool { return len(os.Args) > 1 && os.Args[1] == "warnings" }
