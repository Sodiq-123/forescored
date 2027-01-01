package store

import (
	"context"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
)

// JudgedTest is a direction test with its standing, and when it was judged.
type JudgedTest struct {
	engine.Test
	engine.Standing
	At time.Time
}

// DirectionTests loads every test kept that today's method ran.
func (s *Store) DirectionTests(ctx context.Context) ([]JudgedTest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, horizon, as_of::text, skill, auc, p, periods, status, q, family, judged_at FROM direction_tests WHERE method = $1 ORDER BY symbol, horizon`, engine.Method)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JudgedTest
	for rows.Next() {
		var t JudgedTest
		if err := rows.Scan(&t.Symbol, &t.Horizon, &t.AsOf, &t.Skill, &t.AUC, &t.P, &t.Periods, &t.Status, &t.Q, &t.Family, &t.At); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveDirectionTests replaces the tests given, all or none.
func (s *Store) SaveDirectionTests(ctx context.Context, tests []JudgedTest) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tests {
		if _, err := tx.ExecContext(ctx, `INSERT INTO direction_tests (symbol, horizon, as_of, skill, auc, p, periods, status, q, family, judged_at, method)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (symbol, horizon) DO UPDATE SET as_of=excluded.as_of, skill=excluded.skill, auc=excluded.auc, p=excluded.p,
			periods=excluded.periods, status=excluded.status, q=excluded.q, family=excluded.family, judged_at=excluded.judged_at, method=excluded.method`,
			t.Symbol, t.Horizon, t.AsOf, t.Skill, t.AUC, t.P, t.Periods, t.Status, t.Q, t.Family, t.At, engine.Method); err != nil {
			return err
		}
	}
	return tx.Commit()
}
