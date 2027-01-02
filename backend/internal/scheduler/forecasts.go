package scheduler

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// The track record's own forecasts: every public asset, once for each of its
// trading days, from that day's final close.
//
// They don't belong to the scheduled runs. Those retrain the models, analyse
// watchlists and scan first, which takes an hour, and a run whose time passes
// while the app is off doesn't happen. Instead each asset has its own next time,
// checked against the wall clock: when its day closes, soon after start-up when
// one is still owed, and again later when it failed.
const (
	settle       = 15 * time.Minute // after a day ends, before its close is asked for
	recheck      = time.Hour        // when a weekday brought no new close: a holiday, or a slow provider
	firstRetry   = 5 * time.Minute  // after a failure; doubled each time, up to lastRetry
	lastRetry    = 15 * time.Minute // a laptop may be awake for no longer than this
	modelsWait   = 2 * time.Hour    // how long a new install's forecasts wait for its first training
	minHistory   = 300              // days of prices the engine needs before it forecasts
	forecastJobs = 2                // assets worked on at once: each already fits its horizons side by side
)

// owed is what the forecaster remembers about one asset between passes. It is
// only a timetable: what has been made is in the database.
type owed struct {
	next  time.Time
	fails int
}

// KeepForecasting makes each asset's daily forecast as its day closes, until ctx
// is cancelled.
func (s *Scheduler) KeepForecasting(ctx context.Context) {
	tick := s.tick
	if tick <= 0 {
		tick = 30 * time.Second
	}
	start := s.now()
	due := map[string]*owed{}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		// A forecast made without the pooled models would stand for the day, so a
		// new install waits for its first training, but not for ever.
		if !s.untrained() || s.now().Sub(start) > modelsWait {
			s.forecastDue(ctx, due)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Scheduler) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now().Round(0) // the wall clock alone: Go's other clock stops while a Mac sleeps, and waits would too
}

func (s *Scheduler) untrained() bool {
	const never = 10 * 365 * 24 * time.Hour
	return s.Pooled != nil && s.Pooled.Age() > never
}

// forecastDue makes every forecast whose time has come. Each is saved as soon as
// it's done, so a pass that is cut off goes on where it stopped.
func (s *Scheduler) forecastDue(ctx context.Context, due map[string]*owed) {
	syms := tracker.PublicAssets()
	// Watched assets outside the public list get the same daily forecast, for
	// the members' own record.
	watched, err := s.Store.AllWatched(ctx)
	if err != nil {
		s.Log.Warn("daily forecasts: only the public assets", "err", err)
	}
	for _, sym := range watched {
		if !tracker.IsPublic(sym) {
			syms = append(syms, sym)
		}
	}
	var now []string
	for _, sym := range syms {
		if due[sym] == nil {
			due[sym] = &owed{}
		}
		if !s.now().Before(due[sym].next) {
			now = append(now, sym)
		}
	}
	if len(now) == 0 {
		return
	}
	last, err := s.Store.LastForecastDays(ctx)
	if err != nil {
		s.Log.Warn("daily forecasts postponed", "err", err)
		return
	}
	s.refreshShared(ctx)
	began := time.Now()
	var made, failed int
	var mu sync.Mutex
	var wg sync.WaitGroup
	queue := make(chan string)
	for range forecastJobs {
		wg.Go(func() {
			for sym := range queue {
				did, next, err := s.forecastDay(ctx, sym, last[sym])
				if ctx.Err() != nil {
					return
				}
				mu.Lock()
				o := due[sym]
				if err != nil {
					failed++
					o.next = s.now().Add(min(lastRetry, firstRetry<<min(o.fails, 10)))
					o.fails++
					s.Log.Warn("no daily forecast yet", "symbol", sym, "try_again", o.next.Format(time.RFC3339), "err", err)
				} else {
					o.next, o.fails = next, 0
				}
				if did {
					made++
				}
				mu.Unlock()
			}
		})
	}
feed:
	for _, sym := range now {
		select {
		case queue <- sym:
		case <-ctx.Done():
			break feed
		}
	}
	close(queue)
	wg.Wait()
	if ctx.Err() != nil {
		s.Log.Info("daily forecasts interrupted; they go on at the next start", "made", made)
		return
	}
	if made+failed > 0 {
		s.Log.Info("daily forecasts", "made", made, "failed", failed, "checked", len(now), "took", time.Since(began).Round(time.Second).String())
	}
	if made > 0 { // a new close also decides earlier forecasts
		if _, err := s.Tracker.Resolve(ctx); err != nil {
			s.Log.Warn("scoring after the daily forecasts", "err", err)
		}
		// Statuses must not wait for a scheduled run, which may not happen.
		if s.Standings != nil {
			if err := s.Standings.JudgeAll(ctx); err != nil {
				s.Log.Warn("judging the direction tests", "err", err)
			}
		}
	}
}

// shared are the prices many assets' forecasts read besides their own (see
// Engine.prepare). BTC-USD is what other coins are measured against.
var shared = []string{"^VIX", "^TNX", "DX-Y.NYB", "^VIX3M", "^SKEW", "^VVIX", "^GSPC", "^IXIC", "BTC-USD"}

// refreshShared makes sure no forecast reads one of them as it stood hours
// before the close. A failure costs what it always does: the older copy, or a
// forecast without that input.
func (s *Scheduler) refreshShared(ctx context.Context) {
	for _, sym := range shared {
		if ser, err := s.Engine.Market.Series(ctx, sym, false); err != nil || s.now().Sub(ser.FetchedAt) > settle {
			_, _ = s.Engine.Market.Series(ctx, sym, true)
		}
	}
}

// forecastDay forecasts one asset from its latest final close, unless that is
// done, and notes the days that went by without one. last is its latest day on
// record, "" before the first. It returns when to look at the asset again.
func (s *Scheduler) forecastDay(ctx context.Context, sym, last string) (made bool, next time.Time, err error) {
	began := time.Now()
	ser, err := s.Engine.Market.Series(ctx, sym, false)
	if err != nil {
		return false, next, err
	}
	now := s.now()
	want := lastClosed(ser, now)
	if ser.Meta.Ended != "" || len(ser.Bars) < minHistory {
		return false, now.Add(24 * time.Hour), nil
	}
	if last >= want { // done; a restart shouldn't cost a download for each asset
		return false, nextClose(ser, now), nil
	}
	// The cached copy may be from before the day closed, or before the next one opened.
	if i := ser.LastFinal(); i < 0 || ser.Bars[i].Date < want || now.Sub(ser.FetchedAt) > settle {
		if ser, err = s.Engine.Market.Series(ctx, sym, true); err != nil {
			return false, next, err
		}
		if ser.FetchedAt.Before(began) {
			return false, next, errors.New("no provider answered; only older prices are stored")
		}
	}
	i := ser.LastFinal()
	if i < 0 {
		return false, next, errors.New("no final close yet")
	}
	day := ser.Bars[i].Date
	next = nextClose(ser, now)
	if day < want {
		next = earlier(next, now.Add(recheck))
	}
	public := tracker.IsPublic(sym)
	note := func(day string, at time.Time, reason string) error {
		if !public {
			return nil
		}
		return s.Store.RecordForecastDay(ctx, sym, day, at, reason)
	}
	if last != "" {
		for k := i - 1; k >= 0 && ser.Bars[k].Date > last; k-- {
			if err := note(ser.Bars[k].Date, time.Time{}, "the app wasn't running or had no prices"); err != nil {
				return false, next, err
			}
		}
		if last >= day {
			return false, next, nil
		}
	}
	done, err := s.Store.ForecastFrom(ctx, sym, day, engine.Method)
	if err != nil {
		return false, next, err
	}
	if done {
		return false, next, note(day, now, "")
	}
	if late(ser, now, day) {
		// Never back-dated. Before an asset's first day there's nothing to miss.
		if last == "" {
			return false, next, nil
		}
		return false, next, note(day, time.Time{}, "too late: the next day was under way")
	}
	rep, err := s.Engine.Analyze(ctx, sym, engine.Options{NoNews: true, OnClose: true})
	if err != nil {
		return false, next, err
	}
	if rep.AsOf != day {
		return false, next, fmt.Errorf("the forecast came from %s, not %s", rep.AsOf, day)
	}
	if !slices.ContainsFunc(rep.Horizons, func(h engine.HorizonForecast) bool { return h.Available }) {
		return false, next, errors.New("no horizon could be forecast")
	}
	if err := s.Store.SavePredictions(ctx, rep); err != nil {
		return false, next, err
	}
	return true, next, note(day, rep.GeneratedAt, "")
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// trades reports whether an asset can trade on a day of the week. Exchange
// holidays aren't known; the prices show them.
func trades(ser *market.Series, d time.Time) bool {
	return ser.Meta.Class == market.ClassCrypto || (d.Weekday() != time.Saturday && d.Weekday() != time.Sunday)
}

func midnight(t time.Time, days int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+days, 0, 0, 0, 0, t.Location())
}

// lastClosed is the latest day that should have a final close by now.
func lastClosed(ser *market.Series, now time.Time) string {
	d := midnight(now.In(ser.Location()).Add(-settle), -1)
	for !trades(ser, d) {
		d = midnight(d, -1)
	}
	return d.Format(time.DateOnly)
}

// nextClose is when the next day's close can be asked for.
func nextClose(ser *market.Series, now time.Time) time.Time {
	d := midnight(now.In(ser.Location()).Add(-settle), 0)
	for !trades(ser, d) {
		d = midnight(d, 1)
	}
	return midnight(d, 1).Add(settle)
}

// late reports whether it's too late to forecast from a day's close, because too
// much of the next day has already happened. Stocks and funds: once it has
// opened. Coins and commodities trade around the clock, so there is no opening to
// beat; they have until midday at the exchange.
func late(ser *market.Series, now time.Time, day string) bool {
	loc := ser.Location()
	d, err := time.ParseInLocation(time.DateOnly, day, loc)
	if err != nil {
		return true
	}
	next := midnight(d, 1)
	if ser.Meta.Class != market.ClassCrypto {
		// The next trading day may be days away; it has begun when it has a price.
		if ser.Last().Date <= day {
			return false
		}
		if ser.Meta.Class != market.ClassFuture {
			return true
		}
		if next, err = time.ParseInLocation(time.DateOnly, ser.Last().Date, loc); err != nil {
			return true
		}
	}
	return !now.Before(time.Date(next.Year(), next.Month(), next.Day(), 12, 0, 0, 0, loc))
}
