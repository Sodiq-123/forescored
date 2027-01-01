// Package store persists everything the app keeps in PostgreSQL: reports,
// individual predictions (for the live track record), the watchlist, scans,
// earnings history, Claude's headline judgments and usage, the price-history
// cache and the trained cross-asset models.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/sodiq/financial-market/backend/internal/engine"
)

type Store struct {
	db *sql.DB
}

// Open connects (e.g. postgres://localhost:5432/market_oracle?sslmode=disable)
// and applies the schema.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// DB exposes the connection for packages that query their own tables (earnings).
func (s *Store) DB() *sql.DB { return s.db }

func now() time.Time { return time.Now().UTC() }

// tsText renders a TIMESTAMPTZ column as an RFC 3339 UTC string.
func tsText(col string) string {
	return "to_char(" + col + ` AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`
}

// ------------------------------------------------------------------ watchlist

// MaxWatch caps each person's watchlist: every symbol on any list is
// re-analysed at each scheduled run.
const MaxWatch = 60

var ErrWatchFull = fmt.Errorf("your watchlist is full (%d items); remove something first", MaxWatch)

// Watchlist returns a person's assets (not tokens), oldest first.
func (s *Store) Watchlist(ctx context.Context, uid int64) ([]string, error) {
	return s.symbols(ctx, `SELECT symbol FROM watchlist WHERE user_id = $1 AND kind = 'asset' ORDER BY added_at, symbol`, uid)
}

// activeWatch leaves out the watchlists of switched-off accounts, so scheduled
// runs don't spend money on them. Items from before accounts existed have no
// owner yet and still count.
const activeWatch = `(user_id IS NULL OR user_id IN (SELECT id FROM users WHERE NOT disabled))`

// AllWatched returns every asset on an active person's watchlist (for scheduled runs).
func (s *Store) AllWatched(ctx context.Context) ([]string, error) {
	return s.symbols(ctx, `SELECT symbol FROM watchlist WHERE kind = 'asset' AND `+activeWatch+` GROUP BY symbol ORDER BY min(added_at), symbol`)
}

// WatchCounts returns how many active people watch each asset (for choosing
// which symbols the scheduled run sends to the AI analyst).
func (s *Store) WatchCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, count(DISTINCT coalesce(user_id, 0)) FROM watchlist
		WHERE kind = 'asset' AND `+activeWatch+` GROUP BY symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var sym string
		var n int
		if err := rows.Scan(&sym, &n); err != nil {
			return nil, err
		}
		out[sym] = n
	}
	return out, rows.Err()
}

func (s *Store) symbols(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// forUser runs f in a transaction that holds the person's row, so checks and
// writes about one person that must agree can't interleave.
func (s *Store) forUser(ctx context.Context, uid int64, f func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE`, uid).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AddWatch(ctx context.Context, uid int64, symbol string) error {
	return s.addWatch(ctx, uid, strings.ToUpper(symbol), "asset", "")
}

func (s *Store) AddWatchToken(ctx context.Context, uid int64, address, chain string) error {
	return s.addWatch(ctx, uid, address, "token", chain)
}

func (s *Store) addWatch(ctx context.Context, uid int64, symbol, kind, chain string) error {
	return s.forUser(ctx, uid, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO watchlist(user_id, symbol, kind, chain, added_at) VALUES($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, symbol) DO NOTHING`, uid, symbol, kind, chain, now())
		if err != nil {
			return err
		}
		if added, _ := res.RowsAffected(); added == 0 {
			return nil // already on the list
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM watchlist WHERE user_id = $1`, uid).Scan(&n); err != nil {
			return err
		}
		if n > MaxWatch {
			return ErrWatchFull // rolls the insert back
		}
		return nil
	})
}

// RemoveWatch removes an asset symbol or a token address (addresses are
// case-sensitive on Solana, so tokens match exactly).
func (s *Store) RemoveWatch(ctx context.Context, uid int64, symbol string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM watchlist WHERE user_id = $1 AND ((kind = 'asset' AND symbol = upper($2)) OR (kind = 'token' AND symbol = $2))`, uid, symbol)
	return err
}

// WatchToken is a DEX token on the watchlist.
type WatchToken struct {
	Address string `json:"address"`
	Chain   string `json:"chain"`
	AddedAt string `json:"addedAt"`
}

// WatchTokens returns a person's tokens; AllWatchTokens every active person's (once each).
func (s *Store) WatchTokens(ctx context.Context, uid int64) ([]WatchToken, error) {
	return s.watchTokens(ctx, `SELECT symbol, chain, `+tsText("added_at")+` FROM watchlist WHERE user_id = $1 AND kind = 'token' ORDER BY added_at, symbol`, uid)
}

func (s *Store) AllWatchTokens(ctx context.Context) ([]WatchToken, error) {
	return s.watchTokens(ctx, `SELECT symbol, min(chain), `+tsText("min(added_at)")+` FROM watchlist WHERE kind = 'token' AND `+activeWatch+` GROUP BY symbol ORDER BY min(added_at), symbol`)
}

func (s *Store) watchTokens(ctx context.Context, q string, args ...any) ([]WatchToken, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchToken
	for rows.Next() {
		var t WatchToken
		if err := rows.Scan(&t.Address, &t.Chain, &t.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// -------------------------------------------------------------------- reports

// SaveReport stores the full report and one prediction row per available
// horizon. Predictions are immutable once written: the track record must be
// exactly what the system said at the time.
func (s *Store) SaveReport(ctx context.Context, r *engine.Report) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT nextval(pg_get_serial_sequence('reports', 'id'))`).Scan(&id); err != nil {
		return err
	}
	r.ID = id
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO reports(id, symbol, created_at, as_of, headline, body) VALUES($1,$2,$3,$4,$5,$6)`,
		id, r.Symbol, r.GeneratedAt, r.AsOf, r.Headline, body); err != nil {
		return err
	}
	if err := insertPredictions(ctx, tx, &id, r); err != nil {
		return err
	}
	return tx.Commit()
}

// SavePredictions stores a report's forecasts for the track record without the
// report itself, which is far larger. Horizons already forecast by the same
// method from the same day's close are skipped: only the first of a day counts.
func (s *Store) SavePredictions(ctx context.Context, r *engine.Report) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertPredictions(ctx, tx, nil, r); err != nil {
		return err
	}
	return tx.Commit()
}

func insertPredictions(ctx context.Context, tx *sql.Tx, reportID *int64, r *engine.Report) error {
	for _, h := range r.Horizons {
		if !h.Available {
			continue
		}
		var bigger, usual, base, pBig, bigMove, bigBase *float64
		var tested *bool
		if z := h.Size; z != nil {
			usual, tested = &z.Usual, &z.Tested
			if z.Limit > 0 && z.Record != nil {
				pBig, bigMove, bigBase = &z.PBig, &z.Limit, &z.Record.Normal
			} else {
				bigger, base = &z.PBigger, &z.Base
			}
		}
		var low, high *float64
		if lo, ok := h.ReturnRange["p10"]; ok {
			hi := h.ReturnRange["p90"]
			low, high = &lo, &hi
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO predictions(report_id, symbol, class, horizon, bars, created_at, as_of, target_date, price,
			p_up, p_model, news_shift, signal, status, conviction, expected_return, used_llm, base_rate, method, p_bigger, usual_move, bigger_base, size_tested, p10, p90, on_close, p_big, big_move, big_base)
			SELECT $1::bigint,$2::text,$3,$4::text,$5,$6,$7::date,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19::integer,$20,$21,$22,$23,$24,$25,$26::boolean,$27,$28,$29
			WHERE $1::bigint IS NOT NULL OR NOT EXISTS (SELECT 1 FROM predictions
				WHERE symbol = $2::text AND horizon = $4::text AND as_of = $7::date AND method = $19::integer AND on_close = $26::boolean)`,
			reportID, r.Symbol, r.Class, h.Key, h.Bars, r.GeneratedAt, r.AsOf, h.TargetDate, r.Price,
			h.PUp, h.PModel, h.NewsShift, h.Signal, h.Status, h.Conviction, h.ExpectedReturn, r.UsedLLM, h.BaseRate, max(1, r.Method),
			bigger, usual, base, tested, low, high, r.OnClose, pBig, bigMove, bigBase); err != nil {
			return err
		}
	}
	return nil
}

// ForecastFrom reports whether the method already has a forecast for a symbol
// made from the given day's final close.
func (s *Store) ForecastFrom(ctx context.Context, symbol, asOf string, method int) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM predictions WHERE symbol = $1 AND as_of = $2 AND method = $3 AND on_close)`, symbol, asOf, method).Scan(&ok)
	return ok, err
}

func (s *Store) LatestReport(ctx context.Context, symbol string) (*engine.Report, error) {
	return s.reportWhere(ctx, `symbol = $1 ORDER BY id DESC LIMIT 1`, strings.ToUpper(symbol))
}

func (s *Store) Report(ctx context.Context, id int64) (*engine.Report, error) {
	return s.reportWhere(ctx, `id = $1`, id)
}

var ErrNotFound = errors.New("not found")

func (s *Store) reportWhere(ctx context.Context, where string, args ...any) (*engine.Report, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT body FROM reports WHERE `+where, args...).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var r engine.Report
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	r.Requalify()
	return &r, nil
}

type ReportMeta struct {
	ID        int64  `json:"id"`
	Symbol    string `json:"symbol"`
	CreatedAt string `json:"createdAt"`
	AsOf      string `json:"asOf"`
	Headline  string `json:"headline"`
}

func (s *Store) ReportHistory(ctx context.Context, symbol string, limit int) ([]ReportMeta, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, symbol, `+tsText("created_at")+`, as_of::text, headline FROM reports WHERE symbol = $1 ORDER BY id DESC LIMIT $2`, strings.ToUpper(symbol), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportMeta
	for rows.Next() {
		var m ReportMeta
		if err := rows.Scan(&m.ID, &m.Symbol, &m.CreatedAt, &m.AsOf, &m.Headline); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ----------------------------------------------------------------- predictions

type Prediction struct {
	ID             int64    `json:"id"`
	ReportID       int64    `json:"reportId"` // 0 when made only for the track record
	Symbol         string   `json:"symbol"`
	Class          string   `json:"class"`
	Horizon        string   `json:"horizon"`
	Bars           int      `json:"bars"`
	CreatedAt      string   `json:"createdAt"`
	AsOf           string   `json:"asOf"`
	TargetDate     string   `json:"targetDate"`
	Price          float64  `json:"price"`
	PUp            float64  `json:"pUp"`
	PModel         float64  `json:"pModel"`
	NewsShift      float64  `json:"newsShift"`
	Signal         string   `json:"signal"`
	Status         string   `json:"status"`
	Conviction     int      `json:"conviction"`
	ExpectedReturn float64  `json:"expectedReturn"`
	UsedLLM        bool     `json:"usedLlm"`
	Resolved       bool     `json:"resolved"`
	ExitDate       *string  `json:"exitDate,omitempty"`
	RealizedReturn *float64 `json:"realizedReturn,omitempty"`
	BaseRate       *float64 `json:"baseRate,omitempty"` // historical up-rate the model knew when forecasting
	Method         int      `json:"method"`             // engine.Method at the time

	// The size-of-move forecast; nil without one. Method 2 gave the chance of a
	// move above UsualMove, later ones that of a move above BigMove.
	PBigger    *float64 `json:"pBigger,omitempty"`
	UsualMove  *float64 `json:"usualMove,omitempty"` // absolute log return
	BiggerBase *float64 `json:"biggerBase,omitempty"`
	SizeTested *bool    `json:"sizeTested,omitempty"`
	// The range four outcomes in five should fall in, as returns; nil before it was saved.
	P10     *float64 `json:"p10,omitempty"`
	P90     *float64 `json:"p90,omitempty"`
	OnClose *bool    `json:"onClose,omitempty"` // made from a final close; nil where it wasn't recorded

	// The forecast of a big move (method 3).
	PBig    *float64 `json:"pBig,omitempty"`
	BigMove *float64 `json:"bigMove,omitempty"` // absolute log return
	BigBase *float64 `json:"bigBase,omitempty"` // how often a move that big follows any day
}

// Size is the size-of-move forecast as it was made, or nil without one.
func (p Prediction) Size() *engine.SizeView {
	if p.UsualMove == nil || p.SizeTested == nil {
		return nil
	}
	s := &engine.SizeView{Usual: *p.UsualMove, Tested: *p.SizeTested}
	switch {
	case p.PBig != nil && p.BigMove != nil:
		s.PBig, s.Limit = *p.PBig, *p.BigMove
	case p.PBigger != nil && p.BiggerBase != nil:
		s.PBigger, s.Base = *p.PBigger, *p.BiggerBase
	default:
		return nil
	}
	s.Bigger = s.SaysBigger()
	return s
}

var predCols = `id, coalesce(report_id, 0), symbol, class, horizon, bars, ` + tsText("created_at") + `, as_of::text, target_date::text, price, p_up, p_model, news_shift,
	signal, status, conviction, expected_return, used_llm, resolved, exit_date::text, realized_return, base_rate, method, p_bigger, usual_move, bigger_base, size_tested, p10, p90, on_close, p_big, big_move, big_base`

func scanPred(rows *sql.Rows) (Prediction, error) {
	var p Prediction
	err := rows.Scan(&p.ID, &p.ReportID, &p.Symbol, &p.Class, &p.Horizon, &p.Bars, &p.CreatedAt, &p.AsOf, &p.TargetDate, &p.Price,
		&p.PUp, &p.PModel, &p.NewsShift, &p.Signal, &p.Status, &p.Conviction, &p.ExpectedReturn, &p.UsedLLM, &p.Resolved, &p.ExitDate, &p.RealizedReturn, &p.BaseRate,
		&p.Method, &p.PBigger, &p.UsualMove, &p.BiggerBase, &p.SizeTested, &p.P10, &p.P90, &p.OnClose, &p.PBig, &p.BigMove, &p.BigBase)
	return p, err
}

func (s *Store) queryPreds(ctx context.Context, q string, args ...any) ([]Prediction, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+predCols+` FROM predictions `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Prediction
	for rows.Next() {
		p, err := scanPred(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DuePredictions returns unresolved predictions whose target date has passed.
func (s *Store) DuePredictions(ctx context.Context, today string) ([]Prediction, error) {
	return s.queryPreds(ctx, `WHERE NOT resolved AND target_date <= $1 ORDER BY symbol`, today)
}

// ResolvePrediction records how a prediction turned out. The first result
// stands: resolving it again changes nothing. Only CorrectOutcomes, run by hand
// through -rescore, replaces it.
func (s *Store) ResolvePrediction(ctx context.Context, id int64, exitDate string, realized float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE predictions SET resolved = true, resolved_at = $1, exit_date = $2, realized_return = $3 WHERE id = $4 AND NOT resolved`, now(), exitDate, realized, id)
	return err
}

// firstOfDay keeps one forecast per symbol, horizon, price day and method: the
// first one made from the day's final close. Running the analysis again on the
// same prices is no new evidence, and a rerun must not replace a call that looks
// bad. One made while the day was still trading is left out: it is scored from a
// close it hadn't seen. Older rows don't say, so they count as they always did.
const firstOfDay = `id IN (SELECT DISTINCT ON (symbol, horizon, as_of, method) id FROM predictions
	WHERE on_close IS NOT FALSE ORDER BY symbol, horizon, as_of, method, created_at, id)`

// ResolvedPredictions returns the scored forecasts that count in the track
// record (see firstOfDay), newest first.
func (s *Store) ResolvedPredictions(ctx context.Context) ([]Prediction, error) {
	return s.queryPreds(ctx, `WHERE resolved AND `+firstOfDay+` ORDER BY created_at DESC, id DESC`)
}

// LatestScored returns the newest scored day-ahead forecast for each symbol
// that has one, counting the same forecasts as the track record.
func (s *Store) LatestScored(ctx context.Context, symbols []string) ([]Prediction, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	return s.queryPreds(ctx, `WHERE id IN (
		SELECT DISTINCT ON (symbol) id FROM predictions
		WHERE resolved AND horizon = '1d' AND symbol = ANY($1) AND `+firstOfDay+`
		ORDER BY symbol, exit_date DESC, as_of DESC)`, symbols)
}

// MarkedTo returns, by symbol and horizon, the latest day whose forecast has
// been marked.
func (s *Store) MarkedTo(ctx context.Context, symbols []string) (map[string]map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT symbol, horizon, max(as_of)::text FROM predictions
		WHERE resolved AND realized_return IS NOT NULL AND symbol = ANY($1) GROUP BY symbol, horizon`, symbols)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]string{}
	for rows.Next() {
		var symbol, horizon, asOf string
		if err := rows.Scan(&symbol, &horizon, &asOf); err != nil {
			return nil, err
		}
		if out[symbol] == nil {
			out[symbol] = map[string]string{}
		}
		out[symbol][horizon] = asOf
	}
	return out, rows.Err()
}

// OpenPredictions returns the forecasts that will count once they are scored.
func (s *Store) OpenPredictions(ctx context.Context, limit int) ([]Prediction, error) {
	return s.queryPreds(ctx, `WHERE NOT resolved AND `+firstOfDay+` ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
}

// AllResolvedPredictions returns every scored forecast, repeats included.
func (s *Store) AllResolvedPredictions(ctx context.Context) ([]Prediction, error) {
	return s.queryPreds(ctx, `WHERE resolved ORDER BY symbol, as_of, id`)
}

// Outcome is how one forecast turned out.
type Outcome struct {
	ID       int64
	ExitDate string
	Return   float64
}

// CorrectOutcomes replaces the outcomes of forecasts that were already scored:
// all of them, or none if any fails. The forecasts themselves never change.
func (s *Store) CorrectOutcomes(ctx context.Context, outcomes []Outcome) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, o := range outcomes {
		if _, err := tx.ExecContext(ctx, `UPDATE predictions SET exit_date = $1, realized_return = $2 WHERE id = $3 AND resolved`, o.ExitDate, o.Return, o.ID); err != nil {
			return fmt.Errorf("correct the outcome of prediction %d: %w", o.ID, err)
		}
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------- scans

func (s *Store) SaveScan(ctx context.Context, r *engine.ScanResult) error {
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.db.QueryRowContext(ctx, `INSERT INTO scans(created_at, body) VALUES($1, $2) RETURNING id`, now(), body).Scan(&r.ID)
}

// LatestScan returns the last scan, unless an older method made it.
func (s *Store) LatestScan(ctx context.Context) (*engine.ScanResult, error) {
	var body []byte
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id, body FROM scans ORDER BY id DESC LIMIT 1`).Scan(&id, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var r engine.ScanResult
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	if r.Method < engine.Method { // its "passed" rows were tested by easier rules
		return nil, ErrNotFound
	}
	r.ID = id
	return &r, nil
}
