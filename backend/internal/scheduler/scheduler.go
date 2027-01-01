// Package scheduler runs the watchlist analysis, prediction resolution and
// opportunity scan at fixed local times each day, and the track record's daily
// forecasts as each asset's trading day closes.
package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/alert"
	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/standing"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type Scheduler struct {
	Engine    *engine.Engine
	Scanner   *engine.Scanner
	Store     *store.Store
	Tracker   *tracker.Tracker
	Standings *standing.Keeper // optional: judges every asset's test together
	Log       *slog.Logger
	Times     []string
	TZ        *time.Location
	Scan      bool
	Universes []string
	Horizon   string
	Earnings  *earnings.Service // optional
	Pooled    *pooled.Trainer   // optional
	Retrain   time.Duration     // retrain pooled models when older than this
	Alerts    *alert.Notifier   // optional (nil-safe)
	Journal   *journal.Service  // optional: checked for stops and targets
	Tokens    *token.Service    // optional: watched DEX tokens are re-checked each run
	AILimit   int               // symbols per run sent to the AI analyst; 0 means all

	// Test hooks (nil or zero in normal use).
	clock func() time.Time
	tick  time.Duration
	run   func(ctx context.Context, withScan bool)

	mu      sync.Mutex
	running bool
	LastRun time.Time
	LastErr string
}

type Status struct {
	Running bool      `json:"running"`
	LastRun time.Time `json:"lastRun"`
	LastErr string    `json:"lastErr,omitempty"`
	NextRun time.Time `json:"nextRun"`
	Times   []string  `json:"times"`
}

func (s *Scheduler) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Running: s.running, LastRun: s.LastRun, LastErr: s.LastErr, NextRun: s.next(time.Now()), Times: s.Times}
}

func (s *Scheduler) next(from time.Time) time.Time {
	from = from.In(s.TZ)
	var best time.Time
	for _, hm := range s.Times {
		t, err := time.ParseInLocation("15:04", hm, s.TZ)
		if err != nil {
			continue
		}
		c := time.Date(from.Year(), from.Month(), from.Day(), t.Hour(), t.Minute(), 0, 0, s.TZ)
		if !c.After(from) {
			// Built from the date again, not c plus a day: when the clocks
			// skip over a slot, c is an hour off.
			c = time.Date(from.Year(), from.Month(), from.Day()+1, t.Hour(), t.Minute(), 0, 0, s.TZ)
		}
		if best.IsZero() || c.Before(best) {
			best = c
		}
	}
	return best
}

// Start blocks until ctx is cancelled.
//
// It checks the wall clock every tick instead of sleeping until the next run:
// on macOS a sleeping computer pauses Go's timers, so a timer set for 07:30
// at 22:30 the night before fires hours late (or not that day at all). A run
// missed while the computer slept happens as soon as it wakes.
func (s *Scheduler) Start(ctx context.Context) {
	now, tick, run := s.clock, s.tick, s.run
	if now == nil {
		now = time.Now
	}
	if tick <= 0 {
		tick = 30 * time.Second
	}
	if run == nil {
		run = s.RunNow
	}
	n := s.next(now())
	if n.IsZero() {
		s.Log.Warn("scheduler: no valid RUN_TIMES configured")
		return
	}
	s.Log.Info("scheduler: next run", "at", n.Format(time.RFC1123))
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			at := now()
			if at.Before(n) {
				continue
			}
			if late := at.Sub(n); late > 2*time.Minute {
				s.Log.Info("scheduler: catching up a run missed while the computer slept", "due", n.Format(time.RFC1123), "late", late.Round(time.Minute).String())
			}
			run(ctx, s.Scan)
			n = s.next(now())
			s.Log.Info("scheduler: next run", "at", n.Format(time.RFC1123))
		}
	}
}

// RunNow performs a full cycle. It is safe to call concurrently; a second
// call while one is running returns immediately.
func (s *Scheduler) RunNow(ctx context.Context, withScan bool) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.LastRun = time.Now()
		s.mu.Unlock()
	}()

	// An admin reads this on the watchlist; what exactly went wrong is in the log.
	var lastErr string
	failed := func(what string, err error) {
		s.Log.Warn("scheduled run: couldn't "+what, "err", err)
		lastErr = "It couldn't " + what + ". The server's log says why."
	}
	if n, err := s.Tracker.Resolve(ctx); err != nil {
		failed("mark the forecasts that were due", err)
	} else {
		s.Log.Info("resolved predictions", "count", n)
		s.Alerts.Drift(ctx, s.Tracker.Drifting())
	}
	if s.Earnings != nil {
		if err := s.Earnings.RefreshUpcoming(ctx, 45); err != nil {
			s.Log.Warn("earnings refresh failed", "err", err)
		}
	}
	// Retrain cross-asset models before analysing, so today's analyses use them.
	if s.Pooled != nil {
		if err := s.Pooled.Refresh(ctx, s.Retrain); err != nil {
			failed("train the models", err)
		}
	}
	// Every active person's watchlist is analysed; Telegram alerts (configured by the
	// server's owner) only cover the owner's own watchlist and journal.
	syms, err := s.Store.AllWatched(ctx)
	if err != nil {
		failed("read the watchlists", err)
	}
	owner, ownerErr := s.Store.OwnerID(ctx)
	ownerSyms := map[string]bool{}
	if ownerErr == nil {
		mine, _ := s.Store.Watchlist(ctx, owner)
		for _, sym := range mine {
			ownerSyms[sym] = true
		}
		toks, _ := s.Store.WatchTokens(ctx, owner)
		for _, t := range toks {
			ownerSyms[t.Address] = true
		}
	}
	// Claude's cost grows with everyone's watchlists combined, so only the
	// owner's symbols and then the most-watched get the AI analyst; the rest
	// are scored with the news lexicon. Nobody waits on the scheduled run, so
	// the Claude calls go through the Batch API at half price (with a
	// synchronous fallback inside).
	counts, _ := s.Store.WatchCounts(ctx)
	withAI, without := SplitAI(syms, ownerSyms, counts, s.AILimit)
	if len(without) > 0 {
		s.Log.Info("scheduled AI analysis capped", "with_ai", len(withAI), "lexicon_only", len(without), "limit", s.AILimit)
	}
	items := s.Engine.AnalyzeBatch(ctx, withAI, engine.Options{Force: true, UseLLM: true})
	if len(without) > 0 {
		items = append(items, s.Engine.AnalyzeBatch(ctx, without, engine.Options{Force: true})...)
	}
	for _, it := range items {
		if it.Err != nil {
			failed("analyse "+it.Symbol, it.Err)
			continue
		}
		prev, _ := s.Store.LatestReport(ctx, it.Symbol)
		if err := s.Store.SaveReport(ctx, it.Report); err != nil {
			failed("save the analysis of "+it.Symbol, err)
		}
		if ownerSyms[it.Symbol] {
			s.Alerts.SignalChanges(ctx, prev, it.Report)
		}
		s.Log.Info("analysed", "symbol", it.Symbol, "headline", it.Report.Headline, "ms", it.Report.ElapsedMs)
	}
	if withScan {
		res, err := s.Scanner.Run(ctx, s.Universes, syms, s.Horizon, nil)
		if err == nil {
			err = s.Store.SaveScan(ctx, res)
		}
		if err != nil && !errors.Is(err, engine.ErrScanRunning) {
			failed("finish the scan", err)
		}
	}
	// The statuses judged here are the ones forecasts carry until they are judged
	// again, which the daily forecasts also do (see forecastDue).
	if s.Standings != nil {
		if err := s.Standings.JudgeAll(ctx); err != nil {
			failed("judge the direction tests", err)
		}
	}
	if s.Tokens != nil {
		ts, err := s.Store.AllWatchTokens(ctx)
		if err != nil {
			failed("read the watched coins", err)
		}
		for _, t := range ts {
			if ctx.Err() != nil {
				break
			}
			prev, _ := s.Store.LatestTokenReport(ctx, t.Address, 365*24*time.Hour)
			rep, err := s.Tokens.Report(ctx, t.Address)
			if err != nil {
				s.Log.Warn("token re-check failed", "address", t.Address, "err", err)
				continue
			}
			if rep.ContractUnchecked && prev != nil {
				rep.Remember(prev)
			}
			// A report made while the contract check was down doesn't replace a
			// complete one: the next run would compare against it and announce
			// every known danger as new.
			if !rep.ContractUnchecked || prev == nil || prev.ContractUnchecked {
				if err := s.Store.SaveTokenReport(ctx, rep); err != nil {
					failed("save a coin's check", err)
				}
			}
			if ownerSyms[t.Address] {
				s.Alerts.TokenChanges(ctx, prev, rep)
			}
			s.Log.Info("token re-checked", "symbol", rep.Symbol, "verdict", rep.Verdict, "score", rep.RiskScore)
		}
	}
	if s.Journal != nil && s.Alerts.Enabled() && ownerErr == nil {
		if sum, err := s.Journal.Summary(ctx, owner); err == nil {
			s.Alerts.Journal(ctx, sum)
		}
	}
	if err := s.Store.PurgeExpired(ctx); err != nil {
		s.Log.Warn("purging expired sessions", "err", err)
	}
	s.mu.Lock()
	s.LastErr = lastErr
	s.mu.Unlock()
}

// SplitAI chooses which watched symbols get the AI analyst on a scheduled
// run: the owner's own first, then the most-watched, ties in the order they
// were first added (syms' order). A limit of 0 or less sends every symbol.
func SplitAI(syms []string, owner map[string]bool, watchers map[string]int, limit int) (withAI, without []string) {
	if limit <= 0 || len(syms) <= limit {
		return syms, nil
	}
	ranked := slices.Clone(syms)
	slices.SortStableFunc(ranked, func(a, b string) int {
		if owner[a] != owner[b] {
			if owner[a] {
				return -1
			}
			return 1
		}
		return watchers[b] - watchers[a]
	})
	pick := map[string]bool{}
	for _, sym := range ranked[:limit] {
		pick[sym] = true
	}
	for _, sym := range syms { // keep the original order within each group
		if pick[sym] {
			withAI = append(withAI, sym)
		} else {
			without = append(without, sym)
		}
	}
	return withAI, without
}
