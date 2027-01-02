// Package earnings maintains a local database of company earnings reports
// (date, timing, EPS, consensus and surprise) built from Nasdaq's public
// earnings calendar, and answers per-symbol questions from it.
//
// Nasdaq's calendar is queried one day at a time. A background backfill walks
// backwards from the near future to a configured start date (default 2010),
// newest first, and remembers which days are done so it resumes after a
// restart. Coverage is US-listed companies, including ADRs.
package earnings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

// Event is one earnings report.
type Event struct {
	Symbol      string  `json:"symbol"`
	Date        string  `json:"date"` // report date YYYY-MM-DD
	Time        string  `json:"time"` // "pre" | "after" | "unknown"
	EPS         float64 `json:"eps"`  // NaN until reported
	Forecast    float64 `json:"forecast"`
	SurprisePct float64 `json:"surprisePct"` // NaN until reported / unknown
	Fiscal      string  `json:"fiscal"`
	Upcoming    bool    `json:"upcoming"`

	Listed string `json:"-"` // the day Nasdaq was last asked about this date
	Stale  bool   `json:"-"` // that was too long before the date to rely on it
}

// freshFor is how long a downloaded day of the calendar is believed. Companies
// set and move their dates in the weeks before a report.
const freshFor = 7 * 24 * time.Hour

// stale reports whether a day of the calendar, downloaded at `at`, was
// downloaded too early to rely on: over a week ago, or for a day that has
// passed, over a week before it.
func stale(day string, at, now time.Time) bool {
	d, err := time.Parse("2006-01-02", day)
	if err != nil {
		return true
	}
	if d.After(now) {
		d = now
	}
	return at.Before(d.Add(-freshFor))
}

// Tables (earnings, earnings_days) are created by the store's schema.

type getter interface {
	Get(ctx context.Context, url string, headers map[string]string) ([]byte, error)
}

type Service struct {
	db   *sql.DB
	http getter
	log  *slog.Logger
	from string // backfill start date

	PlannedKey string // Alpha Vantage's free key; "" means no planned dates

	mu   sync.Mutex
	prog Progress
}

// Progress describes the backfill.
type Progress struct {
	Running     bool   `json:"running"`
	DaysDone    int    `json:"daysDone"`
	DaysTotal   int    `json:"daysTotal"`
	CoveredFrom string `json:"coveredFrom"` // earliest date with unbroken coverage up to today
	Events      int    `json:"events"`
	LastError   string `json:"lastError,omitempty"`
}

func New(db *sql.DB, from string, log *slog.Logger) (*Service, error) {
	if from == "" {
		from = "2010-01-01"
	}
	s := &Service{db: db, http: market.NewPoliteClient(600 * time.Millisecond), log: log, from: from}
	s.refreshProgress(context.Background())
	return s, nil
}

func (s *Service) Progress() Progress {
	if s == nil {
		return Progress{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prog
}

// NasdaqSymbol maps a Yahoo-style ticker to Nasdaq's (BRK-B → BRK.B).
// Non-US listings (with an exchange suffix) have no coverage.
func NasdaqSymbol(yahoo string) (string, bool) {
	s := strings.ToUpper(yahoo)
	if strings.ContainsAny(s, "^=") || market.IsCrypto(s) || strings.Contains(s, ".") {
		return "", false
	}
	return strings.ReplaceAll(s, "-", "."), true
}

// -------------------------------------------------------------- fetching

type nasdaqResp struct {
	Data struct {
		Rows []map[string]string `json:"rows"`
	} `json:"data"`
	Status struct {
		Code int `json:"rCode"`
	} `json:"status"`
}

func (s *Service) fetchDay(ctx context.Context, day string) ([]Event, error) {
	body, err := s.http.Get(ctx, "https://api.nasdaq.com/api/calendar/earnings?date="+day, map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var r nasdaqResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("nasdaq decode: %w", err)
	}
	// Nasdaq reports its own failures as HTTP 200 with a status inside. Taking
	// one for a day without reports would erase the day and mark it done.
	if c := r.Status.Code; c != 0 && c != 200 {
		return nil, fmt.Errorf("nasdaq calendar %s: status %d", day, c)
	}
	upcoming := day >= time.Now().UTC().Format("2006-01-02")
	var out []Event
	for _, row := range r.Data.Rows {
		sym := strings.TrimSpace(row["symbol"])
		if sym == "" {
			continue
		}
		t := "unknown"
		switch row["time"] {
		case "time-pre-market":
			t = "pre"
		case "time-after-hours":
			t = "after"
		}
		out = append(out, Event{
			Symbol: sym, Date: day, Time: t,
			EPS: money(row["eps"]), Forecast: money(row["epsForecast"]), SurprisePct: num(row["surprise"]),
			Fiscal: row["fiscalQuarterEnding"], Upcoming: upcoming,
		})
	}
	return out, nil
}

func money(s string) float64 {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "(") || strings.HasPrefix(s, "-")
	s = strings.NewReplacer("$", "", "(", "", ")", "", ",", "", "-", "").Replace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	if neg {
		v = -v
	}
	return v
}

func num(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(s, ",", "")), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

func nullable(x float64) any {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return x
}

func (s *Service) saveDay(ctx context.Context, day string, evs []Event) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Upcoming days are re-fetched, and companies move dates: replace the day.
	if _, err := tx.ExecContext(ctx, `DELETE FROM earnings WHERE date = $1`, day); err != nil {
		return err
	}
	for _, e := range evs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO earnings(symbol, date, time, eps, forecast, surprise, fiscal) VALUES($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (symbol, date) DO UPDATE SET time = EXCLUDED.time, eps = EXCLUDED.eps, forecast = EXCLUDED.forecast,
			  surprise = EXCLUDED.surprise, fiscal = EXCLUDED.fiscal`,
			e.Symbol, e.Date, e.Time, nullable(e.EPS), nullable(e.Forecast), nullable(e.SurprisePct), e.Fiscal); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO earnings_days(date, fetched_at, rows) VALUES($1,$2,$3)
		ON CONFLICT (date) DO UPDATE SET fetched_at = EXCLUDED.fetched_at, rows = EXCLUDED.rows`, day, time.Now().UTC(), len(evs)); err != nil {
		return err
	}
	return tx.Commit()
}

func weekdays(from, to time.Time) []string {
	var out []string
	for d := to; !d.Before(from); d = d.AddDate(0, 0, -1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d.Format("2006-01-02"))
		}
	}
	return out // newest first
}

// RefreshUpcoming re-fetches the next `ahead` days and the last week (dates
// move and results arrive). Cheap: ~45 requests. The day's forecasts wait for it,
// so it gives up after upcomingLimit, having asked for the earliest days first.
func (s *Service) RefreshUpcoming(ctx context.Context, ahead int) error {
	ctx, cancel := context.WithTimeout(ctx, upcomingLimit)
	defer cancel()
	planned := s.refreshPlanned(ctx) // first: it is one request, and Nasdaq may use up the time
	now := time.Now().UTC()
	days := weekdays(now.AddDate(0, 0, -7), now.AddDate(0, 0, ahead))
	slices.Reverse(days)
	return errors.Join(planned, s.fetchDays(ctx, days, 3, func() {}))
}

// upcomingLimit is a var so a test can shorten it.
var upcomingLimit = 2 * time.Minute

// settledAfter is how long after a report date its results are complete. A day
// last fetched before that (as an upcoming date, say) has gaps.
const settledAfter = 3 * 24 * time.Hour

// Backfill fetches every weekday from today back to the configured start date
// that hasn't been fetched since its results came in. Safe to call repeatedly; it resumes.
func (s *Service) Backfill(ctx context.Context) error {
	s.mu.Lock()
	if s.prog.Running {
		s.mu.Unlock()
		return nil
	}
	s.prog.Running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.prog.Running = false
		s.mu.Unlock()
		s.refreshProgress(context.Background())
	}()
	from, err := time.Parse("2006-01-02", s.from)
	if err != nil {
		return err
	}
	fetched, err := s.fetchedDays(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	var todo []string
	all := weekdays(from, now)
	for _, d := range all {
		at, ok := fetched[d]
		day, _ := time.Parse("2006-01-02", d)
		settled := day.Add(settledAfter)
		// RefreshUpcoming looks after days that haven't settled yet.
		if !ok || (at.Before(settled) && now.After(settled)) {
			todo = append(todo, d)
		}
	}
	s.mu.Lock()
	s.prog.DaysTotal, s.prog.DaysDone, s.prog.LastError = len(all), len(all)-len(todo), ""
	s.mu.Unlock()
	return s.fetchDays(ctx, todo, 3, func() {
		s.mu.Lock()
		s.prog.DaysDone++
		s.mu.Unlock()
	})
}

// fetchedDays returns when each stored day was last downloaded.
func (s *Service) fetchedDays(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT date::text, fetched_at FROM earnings_days`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var d string
		var at time.Time
		if err := rows.Scan(&d, &at); err != nil {
			return nil, err
		}
		out[d] = at
	}
	return out, rows.Err()
}

// fetchDays downloads and stores days, calling done after each success.
func (s *Service) fetchDays(ctx context.Context, days []string, workers int, done func()) error {
	ch := make(chan string)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex
	fails := 0
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for day := range ch {
				evs, err := s.fetchDay(ctx, day)
				if err == nil {
					err = s.saveDay(ctx, day, evs)
				}
				errMu.Lock()
				if err != nil {
					fails++
					if firstErr == nil {
						firstErr = err
					}
					s.mu.Lock()
					s.prog.LastError = fmt.Sprintf("%s: %v", day, err)
					s.mu.Unlock()
				} else {
					done()
				}
				errMu.Unlock()
			}
		}()
	}
	for i, d := range days {
		if ctx.Err() != nil {
			break
		}
		// Stop early if the provider is clearly refusing us; resume later.
		errMu.Lock()
		f := fails
		errMu.Unlock()
		if f > 25 && f > i/4 {
			break
		}
		ch <- d
		if i%100 == 99 {
			s.refreshProgress(ctx)
		}
	}
	close(ch)
	wg.Wait()
	return firstErr
}

// refreshProgress recomputes the unbroken coverage window: the earliest
// date D such that every weekday from D to today has been fetched.
func (s *Service) refreshProgress(ctx context.Context) {
	done, err := s.fetchedDays(ctx)
	if err != nil {
		s.log.Warn("earnings coverage not refreshed", "err", err)
		return // a partial list would look like lost coverage
	}
	covered := ""
	from, _ := time.Parse("2006-01-02", s.from)
	// Allow a few missing days (exchange holidays sometimes fail) inside the window.
	misses := 0
	for _, d := range weekdays(from, time.Now().UTC()) {
		if _, ok := done[d]; ok {
			covered = d
			continue
		}
		misses++
		if misses > 15 {
			break
		}
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM earnings`).Scan(&n); err != nil {
		s.log.Warn("count earnings", "err", err)
		return
	}
	s.mu.Lock()
	s.prog.CoveredFrom, s.prog.Events = covered, n
	s.mu.Unlock()
}

// CoveredFrom returns the earliest date of unbroken coverage ("" if none).
func (s *Service) CoveredFrom() string {
	if s == nil {
		return ""
	}
	return s.Progress().CoveredFrom
}

// -------------------------------------------------------------- queries

// CheckedTo returns the last day up to which every company's reports are known,
// from `from` and at most `days` days on, or "" if not even the first is. A day
// that was never downloaded, or too long ago, ends it: no report on record
// there doesn't mean that none is due.
func (s *Service) CheckedTo(ctx context.Context, from string, days int) string {
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return ""
	}
	got, err := s.fetchedDays(ctx)
	if err != nil {
		s.log.Warn("read earnings days", "err", err)
		return ""
	}
	to, now := "", time.Now().UTC()
	all := weekdays(start, start.AddDate(0, 0, days))
	for _, d := range slices.Backward(all) {
		if at, ok := got[d]; !ok || stale(d, at, now) {
			break
		}
		to = d
	}
	return to
}

// Events returns every known report for a Yahoo symbol, oldest first, and
// whether the symbol is in Nasdaq's coverage at all. If they can't be read it
// says "not covered": "covered, no reports" would be a false input to models.
func (s *Service) Events(ctx context.Context, yahoo string) ([]Event, bool) {
	sym, ok := NasdaqSymbol(yahoo)
	if !ok {
		return nil, false
	}
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, date::text, time, eps, forecast, surprise, fiscal, fetched_at
		FROM earnings LEFT JOIN earnings_days USING (date) WHERE symbol = $1 ORDER BY date`, sym)
	if err != nil {
		s.log.Warn("read earnings", "symbol", sym, "err", err)
		return nil, false
	}
	defer rows.Close()
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	var out []Event
	for rows.Next() {
		var e Event
		var eps, fc, sp sql.NullFloat64
		var fiscal sql.NullString
		var at sql.NullTime
		if err := rows.Scan(&e.Symbol, &e.Date, &e.Time, &eps, &fc, &sp, &fiscal, &at); err != nil {
			s.log.Warn("read earnings", "symbol", sym, "err", err)
			return nil, false
		}
		e.EPS, e.Forecast, e.SurprisePct = nf(eps), nf(fc), nf(sp)
		e.Fiscal = fiscal.String
		e.Upcoming = e.Date >= today && math.IsNaN(e.EPS)
		if e.Stale = !at.Valid || stale(e.Date, at.Time, now); at.Valid {
			e.Listed = at.Time.UTC().Format("2006-01-02")
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		s.log.Warn("read earnings", "symbol", sym, "err", err)
		return nil, false
	}
	return out, true
}

func nf(x sql.NullFloat64) float64 {
	if x.Valid {
		return x.Float64
	}
	return math.NaN()
}
