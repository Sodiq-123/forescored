package store

import (
	"context"
	"time"
)

// ForecastDay is one public asset on one of its trading days.
type ForecastDay struct {
	Symbol string
	Day    string
	Made   bool
}

// RecordForecastDay notes that an asset's forecast from a day's close was made,
// or with a zero time that it was missed and why. The first note stands: a day
// once missed can't be filled in afterwards.
func (s *Store) RecordForecastDay(ctx context.Context, symbol, day string, made time.Time, reason string) error {
	var at *time.Time
	if !made.IsZero() {
		at = &made
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO forecast_days(symbol, day, made_at, reason) VALUES($1, $2, $3, $4) ON CONFLICT DO NOTHING`, symbol, day, at, reason)
	return err
}

// LastForecastDays returns each asset's latest day on record.
func (s *Store) LastForecastDays(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, max(day)::text FROM forecast_days GROUP BY symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var sym, day string
		if err := rows.Scan(&sym, &day); err != nil {
			return nil, err
		}
		out[sym] = day
	}
	return out, rows.Err()
}

// ForecastDays returns every asset's days, oldest first.
func (s *Store) ForecastDays(ctx context.Context) ([]ForecastDay, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, day::text, made_at IS NOT NULL FROM forecast_days ORDER BY day, symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ForecastDay
	for rows.Next() {
		var d ForecastDay
		if err := rows.Scan(&d.Symbol, &d.Day, &d.Made); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
