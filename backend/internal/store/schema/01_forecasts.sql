-- Forecasts: every analysis, each horizon's prediction (resolved later for the
-- live track record), scanner results, alerts already sent and the trained
-- cross-asset models.

CREATE TABLE IF NOT EXISTS reports (
  id         BIGSERIAL PRIMARY KEY,
  symbol     TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  as_of      DATE NOT NULL,
  headline   TEXT NOT NULL,
  body       JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS reports_symbol ON reports(symbol, id DESC);

CREATE TABLE IF NOT EXISTS predictions (
  id              BIGSERIAL PRIMARY KEY,
  report_id       BIGINT NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
  symbol          TEXT NOT NULL,
  class           TEXT NOT NULL,
  horizon         TEXT NOT NULL,
  bars            INTEGER NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL,
  as_of           DATE NOT NULL,
  target_date     DATE NOT NULL,
  price           DOUBLE PRECISION NOT NULL,
  p_up            DOUBLE PRECISION NOT NULL,
  p_model         DOUBLE PRECISION NOT NULL,
  news_shift      DOUBLE PRECISION NOT NULL,
  signal          TEXT NOT NULL,
  status          TEXT NOT NULL,
  conviction      INTEGER NOT NULL,
  expected_return DOUBLE PRECISION NOT NULL,
  used_llm        BOOLEAN NOT NULL,
  resolved        BOOLEAN NOT NULL DEFAULT false,
  resolved_at     TIMESTAMPTZ,
  exit_date       DATE,
  realized_return DOUBLE PRECISION
);
CREATE INDEX IF NOT EXISTS predictions_open ON predictions(resolved, target_date);
CREATE INDEX IF NOT EXISTS predictions_symbol ON predictions(symbol, created_at);
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS base_rate DOUBLE PRECISION;
-- The rules a forecast was made by (engine.Method); every row from before this
-- column is method 1.
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS method INTEGER NOT NULL DEFAULT 1;
-- The forecast of a bigger move than usual: its chance, the usual move
-- (absolute log return), the chance a guess that ignores current conditions gives,
-- and whether the model had beaten that guess. NULL without such a forecast.
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS p_bigger DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS usual_move DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS bigger_base DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS size_tested BOOLEAN;
-- From method 3 the forecast is of a big move instead: its chance, how big (absolute
-- log return; more than four in five of the past year's), and how often one follows
-- any day. usual_move and size_tested keep their meaning; p_bigger and bigger_base
-- are NULL.
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS p_big DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS big_move DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS big_base DOUBLE PRECISION;
-- Forecasts made only for the track record have no report.
ALTER TABLE predictions ALTER COLUMN report_id DROP NOT NULL;
-- The range four outcomes in five should fall in, as returns. NULL before it was saved.
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS p10 DOUBLE PRECISION;
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS p90 DOUBLE PRECISION;
-- Whether the last price used was a day's final close. A forecast made while that
-- day was still trading is kept but not scored in the track record; NULL (from
-- before this column) counts as it always did.
ALTER TABLE predictions ADD COLUMN IF NOT EXISTS on_close BOOLEAN;

-- Each public asset's trading days: was a forecast made in time? A row never
-- changes once written, so a missed day stays missed.
CREATE TABLE IF NOT EXISTS forecast_days (
  symbol  TEXT NOT NULL,
  day     DATE NOT NULL,
  made_at TIMESTAMPTZ,
  reason  TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(symbol, day)
);

CREATE TABLE IF NOT EXISTS scans (
  id         BIGSERIAL PRIMARY KEY,
  created_at TIMESTAMPTZ NOT NULL,
  body       JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS alerts_sent (
  key     TEXT PRIMARY KEY,
  sent_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS pooled_models (
  name       TEXT PRIMARY KEY,
  kind       TEXT NOT NULL,
  trained_at TIMESTAMPTZ NOT NULL,
  body       JSONB NOT NULL
);

-- Every asset's test of whether a model beats guessing at its direction, one
-- per horizon, and how it stands once all of them are counted (package
-- standing). The numbers are replaced by each analysis; the status only when
-- the whole family is judged, after the daily run.
CREATE TABLE IF NOT EXISTS direction_tests (
  symbol    TEXT NOT NULL,
  horizon   TEXT NOT NULL,
  as_of     DATE NOT NULL, -- last price the test used
  skill     DOUBLE PRECISION NOT NULL,
  auc       DOUBLE PRECISION NOT NULL,
  p         DOUBLE PRECISION NOT NULL,
  periods   INTEGER NOT NULL,
  status    TEXT NOT NULL,
  q         DOUBLE PRECISION NOT NULL,
  family    INTEGER NOT NULL,
  judged_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (symbol, horizon)
);
-- The rules the test was run by. A test by older rules says nothing about today's.
ALTER TABLE direction_tests ADD COLUMN IF NOT EXISTS method INTEGER NOT NULL DEFAULT 3;
