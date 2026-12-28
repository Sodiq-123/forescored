package main

import (
	"fmt"
	"io"
	"math"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

func printReport(w io.Writer, r *engine.Report) {
	fmt.Fprintf(w, "\n%s (%s) %.6g %s — as of %s via %s, %d bars since %s, %dms\n", r.Name, r.Symbol, r.Price, r.Currency, r.AsOf, r.Provider, r.HistoryBars, r.HistoryFrom, r.ElapsedMs)
	fmt.Fprintln(w, r.Headline)
	for _, h := range r.Horizons {
		fmt.Fprintf(w, "\n== %s ==\n", h.Label)
		if !h.Available {
			fmt.Fprintln(w, "  unavailable:", h.Reason)
			continue
		}
		for _, line := range h.Why {
			fmt.Fprintln(w, "  •", line)
		}
	}
	fmt.Fprintf(w, "\nNews: %d articles scored by %s\n", len(r.News.Articles), r.News.ScoredBy)
	for _, warning := range r.Warnings {
		fmt.Fprintln(w, "⚠", warning)
	}
	fmt.Fprintln(w, "\n"+r.Narrative)
}

func printModels(w io.Writer, t *pooled.Trainer, took time.Duration) {
	fmt.Fprintf(w, "\nTrained in %s\n\nCROSS-ASSET DIRECTION MODELS (out-of-sample)\n", took.Round(time.Second))
	fmt.Fprintf(w, "%-12s %-3s %6s %8s %9s %8s %7s %7s %6s  %s\n", "pool", "h", "assets", "hit", "naive", "brierSk", "auc", "p", "n_eff", "test")
	for _, d := range t.DirSummaries() {
		fmt.Fprintf(w, "%-12s %-3s %6d %7.1f%% %8.1f%% %+7.2f%% %7.3f %7.3f %6d  %s..%s\n", d.Pool, d.Horizon, d.Assets, 100*d.Accuracy, 100*d.BaseAcc, 100*d.BrierSkill, d.AUC, d.PValue, d.NEff, d.TestFrom, d.TestTo)
	}
	fmt.Fprintf(w, "\nRANKING MODELS (out-of-sample, top fifth vs equal-weight universe, after costs)\n")
	fmt.Fprintf(w, "%-12s %-3s %6s %7s %6s %7s %9s %9s %9s  %s\n", "universe", "h", "assets", "IC", "t", "hit", "topExcess", "CAGR", "benchCAGR", "status")
	for _, m := range t.Rankings() {
		v := m.Validation
		fmt.Fprintf(w, "%-12s %-3s %6d %7.3f %6.2f %6.1f%% %+8.2f%% %+8.1f%% %+8.1f%%  %s\n", m.Universe, m.Horizon, len(m.Assets), v.MeanIC, v.ICTStat, 100*v.HitRate, 100*v.TopExcess, 100*v.Strategy.CAGR, 100*v.Strategy.BenchCAGR, v.Status)
		for i, it := range m.Live {
			if i >= 5 {
				break
			}
			fmt.Fprintf(w, "      #%d %-10s P(beat median)=%.1f%%\n", it.Rank, it.Symbol, 100*it.POutperform)
		}
	}
	if p := t.Progress(); len(p.Failed) > 0 {
		fmt.Fprintf(w, "\nCould not load: %v\n", p.Failed)
	}
}

func printRescoring(w io.Writer, r *tracker.Rescoring) {
	flips := 0
	for _, c := range r.Changed {
		was, mark := "?", ""
		if c.ExitDate != nil {
			was = *c.ExitDate
		}
		if c.Flips() {
			flips++
			mark = "  up/down flips"
		}
		fmt.Fprintf(w, "#%-6d %-10s %-3s made on %s: %s %+.2f%% -> %s %+.2f%%%s\n", c.ID, c.Symbol, c.Horizon, c.AsOf,
			was, 100*(*c.RealizedReturn), c.New.ExitDate, 100*c.New.Return, mark)
	}
	fmt.Fprintf(w, "\n%d scored forecasts: %d outcomes change (%d of them flip between up and down), %d stay, %d left alone because the stored prices don't cover them.\n",
		r.Checked, len(r.Changed), flips, r.Checked-len(r.Changed)-r.NoData, r.NoData)
}

func printStrategies(w io.Writer, r *strategies.Results, took time.Duration) {
	fmt.Fprintf(w, "\nStrategy tests done in %s (%d stocks with prices, %d with SEC data, %d missing)\n", took.Round(time.Second), r.PriceStocks, r.FundStocks, r.Missing)
	if v := r.Value; v != nil {
		fmt.Fprintf(w, "\nSTRONGER BUSINESS, LOWER PRICE  %s..%s, %d stocks, %d months: %s\n", v.From, v.To, v.Stocks, v.Months, v.Status)
		for _, g := range []string{"signal", "dip_only", "all"} {
			s := v.Groups[g]
			fmt.Fprintf(w, "  %-9s n=%6d  excess 6m %+6.2f%%  excess 12m %+6.2f%%  beat universe 12m %4.1f%%  fell 20%%+ in 12m %4.1f%%\n", g, s.N, 100*s.Excess6m, 100*s.Excess12m, 100*s.Hit12m, 100*s.Trap12m)
		}
		for name, p := range map[string]fundamentals.Portfolio{"pattern portfolio": v.Portfolio, "dip-only portfolio": v.DipOnly} {
			fmt.Fprintf(w, "  %-18s months %3d  mean excess %+5.2f%%/mo  t %5.2f  hit %4.1f%%  CAGR %+5.1f%% vs %+5.1f%%  maxDD %5.1f%% vs %5.1f%%\n",
				name, p.Months, 100*p.MeanExcess, p.TStat, 100*p.HitRate, 100*p.CAGR, 100*p.BenchCAGR, 100*p.MaxDrawdown, 100*p.BenchMaxDD)
		}
	}
	if l := r.Levels; l != nil {
		fmt.Fprintf(w, "\nFIBONACCI LEVELS  %d stocks, %s..%s, break-even bounce rate %.1f%%: %s (z=%.2f)\n", l.Stocks, l.From, l.To, 100*l.BreakEven, l.Status, l.Z)
		for _, s := range l.Levels {
			fib := ""
			if s.Fib {
				fib = "fib"
			}
			fmt.Fprintf(w, "  %.3f %-3s touches %5d  bounce %5.1f%%  expectancy %+5.2fR  13w %+5.2f%%  26w %+5.2f%%\n", s.Ratio, fib, s.Touches, 100*s.BounceRate, s.Expectancy, 100*s.Avg13w, 100*s.Avg26w)
		}
	}
	fmt.Fprintf(w, "\nSCREEN TODAY: %d of %d current members match\n", len(r.Screen), r.Evaluated)
	for i, row := range r.Screen {
		if i >= 25 {
			break
		}
		c := row.Cmp
		opIncome := "not reported"
		if !math.IsNaN(c.OpIncomeChange) {
			opIncome = fmt.Sprintf("%+5.0f%%", 100*c.OpIncomeChange)
		}
		fmt.Fprintf(w, "  %-6s %-32.32s %+5.0f%% from %s high  revenue %+5.0f%%  op income %s\n", row.Symbol, row.Name, 100*c.FromPeak, c.PeakDate, 100*c.RevenueChange, opIncome)
	}
}
