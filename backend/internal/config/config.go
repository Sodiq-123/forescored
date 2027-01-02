// Package config reads the settings from environment variables. It never
// touches the real environment itself: the caller passes a lookup function,
// normally DotEnv(os.LookupEnv, ".env").
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr           string
	DataDir        string // only used by -import-sqlite (old file storage)
	DatabaseURL    string
	FrontendDir    string
	AnthropicKey   string
	LLMModel       string
	LLMEffort      string
	TwelveDataKey  string
	PlannedKey     string // Alpha Vantage, for the dates of coming earnings reports
	CoinGeckoKey   string
	BackgroundJobs bool     // the scheduler, history download and first training; off in tests
	RunTimes       []string // "HH:MM" local times for the scheduled run
	Timezone       *time.Location
	ScanOnSchedule bool
	ScanUniverses  []string
	ScanHorizon    string
	CacheMaxAge    time.Duration
	DefaultWatch   []string
	EarningsFrom   string // backfill earnings history from this date ("off" disables)
	PooledYears    int
	RetrainAfter   time.Duration
	TelegramToken  string  // bot token from @BotFather; empty disables alerts
	TelegramChat   string  // chat id to send alerts to
	AppURL         string  // base URL used in alert links
	ResearchBudget float64 // monthly USD cap for on-demand research reports
	SECUserAgent   string  // SEC EDGAR asks for "Name contact@email"

	// Accounts
	Signup         string // "invite" (an admin's invite code is needed) or "open"
	TrustedProxies int    // your own reverse proxies in front of the server; 0 ignores X-Forwarded-For
	SMTP           SMTP   // for password-reset emails; empty = admins create reset links
	MemberAIRuns   int    // AI-assisted report refreshes per member per day
	MemberResearch int    // research reports per member per calendar month
	ScheduledAI    int    // symbols per scheduled run sent to the AI analyst (owner's first, then most watched); 0 = all
}

type SMTP struct {
	Host, Port, User, Pass, From string
}

// Load reads every setting. A setting that is present but unusable is an
// error, so a typo can't quietly fall back to the default.
func Load(getenv func(string) string) (Config, error) {
	e := &env{getenv: getenv}
	cfg := Config{
		Addr:           e.str("ADDR", ":8080"),
		DataDir:        e.str("DATA_DIR", "./data"),
		DatabaseURL:    e.str("DATABASE_URL", "postgres://localhost:5432/market_oracle?sslmode=disable"),
		FrontendDir:    e.str("FRONTEND_DIR", "../frontend/dist"),
		AnthropicKey:   e.str("ANTHROPIC_API_KEY", ""),
		LLMModel:       e.str("LLM_MODEL", "claude-opus-5-5"),
		LLMEffort:      e.str("LLM_EFFORT", "high"),
		TwelveDataKey:  e.str("TWELVEDATA_API_KEY", ""),
		CoinGeckoKey:   e.str("COINGECKO_API_KEY", ""),
		PlannedKey:     e.str("ALPHAVANTAGE_API_KEY", ""),
		TelegramToken:  e.str("TELEGRAM_BOT_TOKEN", ""),
		TelegramChat:   e.str("TELEGRAM_CHAT_ID", ""),
		AppURL:         strings.TrimRight(e.str("APP_URL", "http://localhost:8080"), "/"),
		ResearchBudget: e.float("RESEARCH_BUDGET_USD", 25),
		SECUserAgent:   e.str("SEC_USER_AGENT", ""),
		Signup:         e.oneOf("SIGNUP", "invite", "open"),
		TrustedProxies: e.proxies(),
		SMTP: SMTP{
			Host: e.str("SMTP_HOST", ""), Port: e.str("SMTP_PORT", "587"), User: e.str("SMTP_USER", ""),
			Pass: e.str("SMTP_PASSWORD", ""), From: e.str("SMTP_FROM", ""),
		},
		MemberAIRuns:   e.int("MEMBER_AI_RUNS_PER_DAY", 10, 0),
		MemberResearch: e.int("MEMBER_RESEARCH_PER_MONTH", 2, 0),
		ScheduledAI:    e.int("SCHEDULED_AI_LIMIT", 40, 0),
		BackgroundJobs: e.bool("BACKGROUND_JOBS", true),
		RunTimes:       e.times("RUN_TIMES", "07:30,19:30"),
		Timezone:       e.zone("TIMEZONE", "Local"),
		ScanOnSchedule: e.bool("SCAN_ON_SCHEDULE", true),
		ScanUniverses:  list(e.str("SCAN_UNIVERSES", "us_large_caps,global,crypto")),
		ScanHorizon:    e.str("SCAN_HORIZON", "1w"),
		CacheMaxAge:    e.duration("CACHE_MAX_AGE", 3*time.Hour),
		DefaultWatch:   list(e.str("DEFAULT_WATCHLIST", "SPY,AAPL,NVDA,BTC-USD,ETH-USD")),
		EarningsFrom:   e.str("EARNINGS_FROM", "2010-01-01"),
		PooledYears:    e.int("POOLED_YEARS", 16, 1),
		RetrainAfter:   e.duration("RETRAIN_AFTER", 20*time.Hour),
	}
	return cfg, errors.Join(e.errs...)
}

// env reads typed settings, collecting every problem so they can all be
// fixed in one go.
type env struct {
	getenv func(string) string
	errs   []error
}

func (e *env) str(k, def string) string {
	if v := strings.TrimSpace(e.getenv(k)); v != "" {
		return v
	}
	return def
}

func (e *env) bad(k, want string) {
	e.errs = append(e.errs, fmt.Errorf("%s must be %s", k, want))
}

func (e *env) bool(k string, def bool) bool {
	b, err := strconv.ParseBool(e.str(k, strconv.FormatBool(def)))
	if err != nil {
		e.bad(k, "true or false")
	}
	return b
}

func (e *env) int(k string, def, least int) int {
	n, err := strconv.Atoi(e.str(k, strconv.Itoa(def)))
	if err != nil || n < least {
		e.bad(k, fmt.Sprintf("a whole number, %d or more", least))
	}
	return n
}

// proxies is how many reverse proxies to trust. TRUST_PROXY=true is the older
// way to say one; TRUSTED_PROXIES wins when both are set.
func (e *env) proxies() int {
	def := 0
	if e.bool("TRUST_PROXY", false) {
		def = 1
	}
	return e.int("TRUSTED_PROXIES", def, 0)
}

func (e *env) float(k string, def float64) float64 {
	x, err := strconv.ParseFloat(e.str(k, fmt.Sprint(def)), 64)
	if err != nil || !(x >= 0) { // also refuses NaN
		e.bad(k, "a number, 0 or more")
	}
	return x
}

func (e *env) duration(k string, def time.Duration) time.Duration {
	d, err := time.ParseDuration(e.str(k, def.String()))
	if err != nil || d < 0 {
		e.bad(k, "a length of time like 3h or 45m")
	}
	return d
}

func (e *env) zone(k, def string) *time.Location {
	tz, err := time.LoadLocation(e.str(k, def))
	if err != nil {
		e.bad(k, "a time zone like Africa/Lagos, or Local")
	}
	return tz
}

func (e *env) times(k, def string) []string {
	out := list(e.str(k, def))
	for _, t := range out {
		if _, err := time.Parse("15:04", t); err != nil {
			e.bad(k, "24-hour times like 07:30,19:30")
			break
		}
	}
	return out
}

// oneOf returns the setting, which must be one of the choices (the first is
// the default).
func (e *env) oneOf(k string, choices ...string) string {
	v := e.str(k, choices[0])
	if !slices.Contains(choices, v) {
		e.bad(k, strings.Join(choices, " or "))
	}
	return v
}

func list(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// DotEnv returns a lookup that falls back to KEY=VALUE files for variables
// the environment doesn't have. A variable set to nothing counts as set, so
// `ANTHROPIC_API_KEY= ./market-oracle` runs without the key in .env. Earlier
// files win; a file that doesn't exist is skipped.
func DotEnv(lookup func(string) (string, bool), files ...string) (func(string) string, error) {
	vars := map[string]string{}
	for _, path := range files {
		if err := readDotEnv(path, vars); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
	}
	return func(k string) string {
		if v, ok := lookup(k); ok {
			return v
		}
		return vars[k]
	}, nil
}

func readDotEnv(path string, vars map[string]string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, seen := vars[k]; !seen {
			vars[k] = v
		}
	}
	return sc.Err()
}
