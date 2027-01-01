// Package strategies runs the evidence tests for two popular approaches
// across the S&P 500 (point in time) and keeps today's screen:
//   - "stronger business, lower price" (fundamentals improved while the
//     stock fell from its high), from SEC filings;
//   - buying at the 0.618 Fibonacci retracement, against nearby
//     non-Fibonacci levels.
package strategies

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/levels"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
)

type KV interface {
	Setting(ctx context.Context, key string, v any) (bool, error)
	SetSetting(ctx context.Context, key string, v any) error
}

type Service struct {
	Market *market.Service
	Fund   *fundamentals.Service
	Pooled *pooled.Trainer
	Store  KV
	Log    *slog.Logger

	// Go runs a task in the background with a context that ends when the
	// server stops. Nil starts a plain goroutine.
	Go func(task func(ctx context.Context))

	mu   sync.Mutex
	prog Progress
}

type Progress struct {
	Running   bool      `json:"running"`
	Stage     string    `json:"stage"`
	Done      int       `json:"done"`
	Total     int       `json:"total"`
	LastRun   time.Time `json:"lastRun"`
	LastError string    `json:"lastError,omitempty"`
}

// ScreenRow is a stock matching the pattern today.
type ScreenRow struct {
	Symbol string                   `json:"symbol"`
	Name   string                   `json:"name"`
	Cmp    *fundamentals.Comparison `json:"cmp"`
}

// rules numbers how the tests decide a status. Raise it when they change:
// results by older rules aren't shown until the tests have been run again.
const rules = 1

type Results struct {
	Rules       int                    `json:"rules"`
	At          time.Time              `json:"at"`
	Value       *fundamentals.Backtest `json:"value"`
	Levels      *levels.Test           `json:"levels"`
	Screen      []ScreenRow            `json:"screen"`
	Evaluated   int                    `json:"evaluated"` // stocks evaluable today
	PriceStocks int                    `json:"priceStocks"`
	FundStocks  int                    `json:"fundStocks"`
	Missing     int                    `json:"missing"` // former or current members with no SEC data or prices
}

const resultsKey = "strategy_results"

func (s *Service) Progress() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prog
}

func (s *Service) set(f func(*Progress)) {
	s.mu.Lock()
	f(&s.prog)
	s.mu.Unlock()
}

func (s *Service) Results(ctx context.Context) *Results {
	var r Results
	ok, err := s.Store.Setting(ctx, resultsKey, &r)
	if err != nil {
		s.Log.Warn("load strategy results", "err", err)
	}
	if err != nil || !ok || max(1, r.Rules) != rules { // the first rules weren't numbered
		return nil
	}
	return &r
}

// Start runs the tests in the background.
func (s *Service) Start() error {
	s.mu.Lock()
	if s.prog.Running {
		s.mu.Unlock()
		return fmt.Errorf("already running")
	}
	s.prog = Progress{Running: true, Stage: "starting", LastRun: s.prog.LastRun}
	s.mu.Unlock()
	background := s.Go
	if background == nil {
		background = func(task func(context.Context)) { go task(context.Background()) }
	}
	background(func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Hour)
		defer cancel()
		if _, err := s.run(ctx); err != nil {
			s.Log.Warn("strategy tests failed", "err", err)
			s.set(func(p *Progress) { p.LastError = err.Error() })
		}
	})
	return nil
}

// Run runs the tests synchronously (CLI).
func (s *Service) Run(ctx context.Context) (*Results, error) {
	s.mu.Lock()
	if s.prog.Running {
		s.mu.Unlock()
		return nil, fmt.Errorf("already running")
	}
	s.prog = Progress{Running: true, Stage: "starting"}
	s.mu.Unlock()
	return s.run(ctx)
}

// Weekly returns a symbol's weekly bars.
func Weekly(ser *market.Series) []levels.Bar {
	n := len(ser.Bars)
	d, o, h, l, c := make([]string, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for i, b := range ser.Bars {
		d[i], o[i], h[i], l[i], c[i] = b.Date, b.Open, b.High, b.Low, b.Close
	}
	return levels.Weekly(d, o, h, l, c)
}

// PricesOf converts a series to daily closes.
func PricesOf(ser *market.Series) fundamentals.Prices {
	p := fundamentals.Prices{Dates: make([]string, len(ser.Bars)), Closes: make([]float64, len(ser.Bars))}
	for i, b := range ser.Bars {
		p.Dates[i], p.Closes[i] = b.Date, b.Close
	}
	return p
}

// inIndexNow reports whether sym belongs on today's screen: an index member
// that still trades. A company acquired while in the index was a member on its
// last price date, but that date may be years ago.
func inIndexNow(m pooled.Membership, sym, lastPrice, today string) bool {
	t, err := time.Parse("2006-01-02", today)
	if err != nil || lastPrice < t.AddDate(0, 0, -10).Format("2006-01-02") {
		return false
	}
	return m.MemberOn(sym, today)
}

func (s *Service) run(ctx context.Context) (*Results, error) {
	defer s.set(func(p *Progress) { p.Running = false; p.Stage = ""; p.LastRun = time.Now() })
	s.set(func(p *Progress) { p.Stage = "loading S&P 500 membership" })
	members, err := s.Pooled.SP500(ctx)
	if err != nil {
		return nil, fmt.Errorf("S&P 500 membership: %w", err)
	}
	from := "2012-01-01" // SEC XBRL data is complete from about 2011
	syms := members.SymbolsSince(from)
	sort.Strings(syms)
	s.set(func(p *Progress) {
		p.Total = len(syms)
		p.Stage = "loading prices and SEC filings (first run downloads ~500 companies; about 10–20 minutes)"
	})

	res := &Results{Rules: rules, At: time.Now().UTC()}
	var weekly [][]levels.Bar
	var items []fundamentals.Item
	today := time.Now().UTC().Format("2006-01-02")
	for _, sym := range syms {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.set(func(p *Progress) { p.Done++ })
		ser, err := s.Market.Series(ctx, sym, false)
		if err != nil || len(ser.Bars) < 300 {
			res.Missing++
			continue
		}
		prices := PricesOf(ser)
		member := func(d string) bool { return d >= from && members.MemberOn(sym, d) }
		if pooled.WrongCompany(prices.Dates, prices.Closes, member) {
			s.Log.Warn("strategy tests: prices belong to another company that took over the ticker", "symbol", sym)
			res.Missing++
			continue
		}
		res.PriceStocks++
		weekly = append(weekly, Weekly(ser))
		c, err := s.Fund.Get(ctx, sym, false)
		if err != nil {
			if !errors.Is(err, fundamentals.ErrNoFilings) {
				s.Log.Warn("strategy tests: no SEC data", "symbol", sym, "err", err)
			}
			res.Missing++
			continue
		}
		res.FundStocks++
		items = append(items, fundamentals.Item{Company: c, Prices: prices, Member: member})
		if inIndexNow(members, sym, prices.Dates[len(prices.Dates)-1], today) {
			if cmp := fundamentals.Compare(c, prices, len(prices.Dates)-1, fundamentals.DefaultRules); cmp != nil {
				res.Evaluated++
				if cmp.Signal {
					res.Screen = append(res.Screen, ScreenRow{Symbol: sym, Name: c.Name, Cmp: cmp})
				}
			}
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no stock had both prices and SEC data (%d tried); keeping the previous results", len(syms))
	}
	sort.Slice(res.Screen, func(i, j int) bool { return res.Screen[i].Cmp.FromPeak < res.Screen[j].Cmp.FromPeak })

	s.set(func(p *Progress) { p.Stage = "testing chart levels" })
	res.Levels = levels.RunTest(weekly)
	s.set(func(p *Progress) { p.Stage = "testing the stronger-business, lower-price pattern" })
	res.Value = fundamentals.RunBacktest(items, fundamentals.DefaultRules, from)
	res.Value.Notes = append(res.Value.Notes,
		fmt.Sprintf("%d of %d stocks that were in the S&P 500 since 2012 had both prices and SEC data; %d were missing (often delisted or acquired companies, so so these results lean towards the survivors and look better than a real investor's would).",
			res.FundStocks, len(syms), len(syms)-res.FundStocks),
		"Figures only count from the trading day after they were filed with the SEC. The average stock is every index member with prices and SEC data on each date. Prices are split- and dividend-adjusted; no trading costs are deducted.")
	if err := s.Store.SetSetting(ctx, resultsKey, res); err != nil {
		return nil, err
	}
	return res, nil
}
