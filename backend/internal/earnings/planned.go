package earnings

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Planned dates: Alpha Vantage's free list of every US company's next expected
// report, about three months ahead, in one download. It doesn't say which dates
// the company has confirmed, and a company missing from it may still report. So
// a planned date is a better guess than last year's date, and no more than that:
// it never counts as having checked.
//
// The free key is licensed for one person's private use (see docs/HOSTING.md).

// plannedEvery is how often the list is asked for. The free key allows 25
// requests a day; one is enough.
const plannedEvery = 20 * time.Hour

// plannedMin is the fewest companies a whole list has (it has over 2,000).
// Fewer means a cut-off or changed answer, which mustn't replace a good one.
const plannedMin = 500

// Planned is a company's next report as listed on a day.
type Planned struct {
	Date   string // YYYY-MM-DD
	Time   string // "pre" | "after" | "unknown"
	Listed string // the day the list was downloaded
}

// refreshPlanned downloads the list, unless there is no key or the stored one is recent.
func (s *Service) refreshPlanned(ctx context.Context) error {
	if s.PlannedKey == "" {
		return nil
	}
	var at sql.NullTime
	if err := s.db.QueryRowContext(ctx, `SELECT max(listed_at) FROM earnings_planned`).Scan(&at); err != nil {
		return err
	}
	if at.Valid && time.Since(at.Time) < plannedEvery {
		return nil
	}
	body, err := s.http.Get(ctx, "https://www.alphavantage.co/query?function=EARNINGS_CALENDAR&horizon=3month&apikey="+url.QueryEscape(s.PlannedKey), nil)
	if err != nil {
		return s.hideKey(err)
	}
	list, err := parsePlanned(body)
	if err != nil {
		return s.hideKey(err)
	}
	return s.savePlanned(ctx, list)
}

// hideKey keeps the key, which is part of the address, out of logs and pages.
func (s *Service) hideKey(err error) error {
	msg := strings.NewReplacer(url.QueryEscape(s.PlannedKey), "[key]", s.PlannedKey, "[key]").Replace(err.Error())
	return errors.New("alpha vantage: " + msg)
}

// parsePlanned reads the list, keeping each company's earliest date. Alpha
// Vantage reports its own failures (a wrong key, too many requests) as HTTP 200
// with a message instead of the list.
func parsePlanned(body []byte) (map[string]Planned, error) {
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("unreadable list: %.200s", body)
	}
	col := map[string]int{}
	for i, name := range rows[0] {
		col[strings.TrimSpace(name)] = i
	}
	sym, ok1 := col["symbol"]
	date, ok2 := col["reportDate"]
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("no list: %.200s", body)
	}
	tod, timed := col["timeOfTheDay"]
	out := map[string]Planned{}
	for _, row := range rows[1:] {
		if len(row) <= max(sym, date) {
			continue
		}
		p := Planned{Date: row[date], Time: "unknown"}
		if _, err := time.Parse(time.DateOnly, p.Date); err != nil {
			continue
		}
		if timed && len(row) > tod {
			switch row[tod] {
			case "pre-market":
				p.Time = "pre"
			case "post-market":
				p.Time = "after"
			}
		}
		// Share classes are written BRK.B, as at Nasdaq, or BRK-B.
		name := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(row[sym])), "-", ".")
		if old, seen := out[name]; name != "" && (!seen || p.Date < old.Date) {
			out[name] = p
		}
	}
	if len(out) < plannedMin {
		return nil, fmt.Errorf("the list has only %d companies, so it was not used", len(out))
	}
	return out, nil
}

// savePlanned replaces the stored list.
func (s *Service) savePlanned(ctx context.Context, list map[string]Planned) error {
	var syms, dates, times []string
	for sym, p := range list {
		syms, dates, times = append(syms, sym), append(dates, p.Date), append(times, p.Time)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM earnings_planned`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO earnings_planned(symbol, date, time, listed_at)
		SELECT s, d::date, t, $4 FROM unnest($1::text[], $2::text[], $3::text[]) AS x(s, d, t)`, syms, dates, times, time.Now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

// Planned returns a company's next report as Alpha Vantage lists it, or nil if
// it isn't listed, or the list is too old to go by.
func (s *Service) Planned(ctx context.Context, yahoo string) *Planned {
	sym, ok := NasdaqSymbol(yahoo)
	if !ok || s.PlannedKey == "" { // without the key, its data is no longer shown either
		return nil
	}
	var p Planned
	var at time.Time
	err := s.db.QueryRowContext(ctx, `SELECT date::text, time, listed_at FROM earnings_planned WHERE symbol = $1`, sym).Scan(&p.Date, &p.Time, &at)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.log.Warn("read planned earnings", "symbol", sym, "err", err)
		}
		return nil
	}
	if time.Since(at) > freshFor {
		return nil
	}
	p.Listed = at.UTC().Format(time.DateOnly)
	return &p
}
