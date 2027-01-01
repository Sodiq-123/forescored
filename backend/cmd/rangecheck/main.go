// Command rangecheck measures the price ranges the app shows, on every asset of
// the public record, by walking each one's history a day at a time.
//
// It compares four ways of making them. The choice was settled before looking
// at later data: among those whose interval score (width plus a penalty for
// every miss) is within 1% of the best on forecasts that ended before 2022,
// take the one that came closest to holding 80%, averaged over each class of
// asset and horizon. What it did from 2022 on is then the honest figure.
//
// "rangecheck warnings" measures instead the days with a warning or a report
// inside, on shares outside the public record too (see warnings.go).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sync"

	"github.com/sodiq/financial-market/backend/internal/config"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

const (
	designFrom = "2007-01-01"
	testFrom   = "2022-01-01"
	workers    = 3
)

var ways = []struct {
	name  string
	rules vol.Rules
}{
	{"63-day", vol.Rules{Reports: true}},
	{"63-day, adjusting", vol.Rules{Reports: true, Online: true}},
	{"HAR", vol.Rules{Reports: true, HAR: true}},
	{"HAR, adjusting", vol.Rules{Reports: true, HAR: true, Online: true}},
	{"in use", vol.InUse},
	{"in use, no reports", vol.Rules{HAR: vol.InUse.HAR, Online: vol.InUse.Online}},
}

type key struct {
	way, class, horizon, period string
	report                      bool
}

type tally struct{ n, held, below, width, score float64 }

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer) error {
	getenv, err := config.DotEnv(os.LookupEnv, ".env", "../.env")
	if err != nil {
		return err
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if warnedOnly() {
		return showWarned(ctx, out, st)
	}

	var mu sync.Mutex
	sums, last := map[key]*tally{}, map[string]*vol.Range{}
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for _, sym := range tracker.PublicAssets() {
		a, err := load(ctx, st, sym)
		if err != nil {
			return err
		}
		if a == nil {
			fmt.Fprintf(os.Stderr, "%s: no stored prices\n", sym)
			continue
		}
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			mine, ranges := measure(a)
			mu.Lock()
			defer mu.Unlock()
			for k, t := range mine {
				sum := sums[k]
				if sum == nil {
					sum = &tally{}
					sums[k] = sum
				}
				sum.add(*t)
			}
			for h, r := range ranges {
				last[sym+" "+h] = r
			}
			fmt.Fprint(os.Stderr, ".")
		})
	}
	wg.Wait()
	fmt.Fprintln(os.Stderr)
	show(out, sums)
	showReports(out, sums)
	records(out, last)
	return nil
}

func (t *tally) add(o tally) {
	t.n, t.held, t.below, t.width, t.score = t.n+o.n, t.held+o.held, t.below+o.below, t.width+o.width, t.score+o.score
}

type asset struct {
	class  market.AssetClass
	bars   vol.Bars
	reacts []vol.Reaction

	ser     *market.Series // for the warnings
	reports []string       // every earnings date
	pool    bool
}

func load(ctx context.Context, st *store.Store, sym string) (*asset, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT meta, bars FROM price_series WHERE symbol = $1`, sym)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var ser market.Series
	var meta, bars []byte
	if err := rows.Scan(&meta, &bars); err != nil {
		return nil, err
	}
	rows.Close()
	if err := json.Unmarshal(meta, &ser.Meta); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(bars, &ser.Bars); err != nil {
		return nil, err
	}
	a := &asset{class: ser.Meta.Class, ser: &ser}
	if a.class == market.ClassUnknown && market.IsCrypto(sym) {
		a.class = market.ClassCrypto
	}
	for _, b := range ser.Bars {
		a.bars.Dates = append(a.bars.Dates, b.Date)
		a.bars.Open, a.bars.High = append(a.bars.Open, b.Open), append(a.bars.High, b.High)
		a.bars.Low, a.bars.Close = append(a.bars.Low, b.Low), append(a.bars.Close, b.Close)
	}
	evs, err := st.DB().QueryContext(ctx, `SELECT date::text, time FROM earnings WHERE symbol = $1 ORDER BY date`, sym)
	if err != nil {
		return nil, err
	}
	defer evs.Close()
	var reports []features.EarningsEvent
	for evs.Next() {
		var ev features.EarningsEvent
		if err := evs.Scan(&ev.Date, &ev.Time); err != nil {
			return nil, err
		}
		reports, a.reports = append(reports, ev), append(a.reports, ev.Date)
	}
	for _, ev := range features.SettleTimes(a.bars.Dates, a.bars.Close, reports) {
		if before, after, ok := features.ReactionBars(a.bars.Dates, ev); ok {
			a.reacts = append(a.reacts, vol.Reaction{Before: before, After: after})
		}
	}
	return a, evs.Err()
}

func measure(a *asset) (map[key]*tally, map[string]*vol.Range) {
	sums, ranges := map[key]*tally{}, map[string]*vol.Range{}
	for _, h := range market.HorizonsFor(a.class) {
		var reports []vol.Day                                     // the first way's days, which say when a report was near
		unit := spread(a.bars.Close) * math.Sqrt(float64(h.Bars)) // makes assets comparable
		for _, w := range ways {
			r, days := vol.Walk(a.bars, h.Bars, int(market.BarsPerYear(a.class)), a.reacts, w.rules)
			if r == nil {
				continue
			}
			if reports == nil {
				reports = days
			}
			if w.rules == vol.InUse {
				ranges[h.Key] = r
			}
			for i, d := range days {
				if !d.Known {
					continue
				}
				made, ended := a.bars.Dates[d.T], a.bars.Dates[d.T+h.Bars]
				period := "test"
				switch {
				case made < designFrom || made < testFrom && ended >= testFrom:
					continue
				case made < testFrom:
					period = "design"
				}
				t := tally{n: 1, width: (d.Hi - d.Lo) / unit}
				miss := math.Max(0, math.Max(d.Lo-d.Return, d.Return-d.Hi)) / unit
				t.score = t.width + 10*miss
				if miss == 0 {
					t.held = 1
				}
				if d.Return < d.Lo {
					t.below = 1
				}
				for _, report := range []bool{false, true} {
					if report && !reports[i].Report {
						continue
					}
					k := key{w.name, string(a.class), h.Key, period, report}
					if sums[k] == nil {
						sums[k] = &tally{}
					}
					sums[k].add(t)
				}
			}
		}
	}
	return sums, ranges
}

func spread(c []float64) float64 {
	var sum float64
	for i := 1; i < len(c); i++ {
		r := math.Log(c[i] / c[i-1])
		sum += r * r
	}
	return math.Sqrt(sum / float64(len(c)-1))
}

func show(out io.Writer, sums map[key]*tally) {
	classes, horizons := []string{"equity", "etf", "future", "crypto"}, []string{"1d", "1w", "1m", "1y"}
	for _, period := range []string{"design", "test"} {
		fmt.Fprintf(out, "\n%s\n%-20s", map[string]string{"design": "ENDED BEFORE 2022 (used to choose)", "test": "MADE FROM 2022 ON (not used to choose)"}[period], "")
		for _, h := range horizons {
			for _, c := range classes {
				fmt.Fprintf(out, " %9s", h+" "+c[:3])
			}
		}
		fmt.Fprintln(out, "   avg miss  score")
		for _, w := range ways {
			fmt.Fprintf(out, "%-20s", w.name)
			var off, score, cells float64
			for _, h := range horizons {
				for _, c := range classes {
					t, base := sums[key{w.name, c, h, period, false}], sums[key{ways[0].name, c, h, period, false}]
					if t == nil {
						fmt.Fprintf(out, " %9s", "-")
						continue
					}
					ratio := t.score / t.n / (base.score / base.n)
					fmt.Fprintf(out, " %4.1f/%4.2f", 100*t.held/t.n, ratio)
					if h != "1y" { // too few separate years to choose by
						off += math.Abs(t.held/t.n - 0.80)
						score += ratio
						cells++
					}
				}
			}
			fmt.Fprintf(out, "   %6.2f   %.4f\n", 100*off/cells, score/cells)
		}
	}
}

// showReports compares widening for a report with not doing so, on the days
// that had one inside the horizon.
func showReports(out io.Writer, sums map[key]*tally) {
	fmt.Fprintln(out, "\nSTOCKS WITH A REPORT INSIDE THE HORIZON")
	for _, period := range []string{"design", "test"} {
		for _, h := range []string{"1d", "1w", "1m"} {
			for _, way := range []string{"in use", "HAR, adjusting", "in use, no reports"} {
				if t := sums[key{way, "equity", h, period, true}]; t != nil {
					fmt.Fprintf(out, "%-7s %s  %-20s %7.0f days  held %.1f%%  below %.1f%%  score %.3f\n", period, h, way, t.n, 100*t.held/t.n, 100*t.below/t.n, t.score/t.n)
				}
			}
		}
	}
}

func records(out io.Writer, last map[string]*vol.Range) {
	fmt.Fprintln(out, "\nTODAY'S RANGES AND THEIR RECORDS")
	for _, sym := range tracker.PublicAssets() {
		for _, h := range []string{"1d", "1w", "1m", "1y"} {
			r := last[sym+" "+h]
			if r == nil {
				continue
			}
			q, c := r.Quantiles, r.Record
			fmt.Fprintf(out, "%-8s %s  %+6.1f%% %+6.1f%% %+6.1f%%  held %.1f%% (%.0f-%.0f) sep %d from %s  below %.1f touched %.1f/%.1f slipped %.1f\n", sym, h,
				100*math.Expm1(q["p10"]), 100*math.Expm1(q["p50"]), 100*math.Expm1(q["p90"]), 100*c.Held, 100*c.HeldLow, 100*c.HeldHigh, c.Separate, c.From, 100*c.Below, 100*c.TouchLow, 100*c.TouchHigh, 100*c.Slipped)
		}
	}
}
