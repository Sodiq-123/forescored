package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/alert"
	"github.com/sodiq/financial-market/backend/internal/api"
	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/config"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/research"
	"github.com/sodiq/financial-market/backend/internal/scheduler"
	"github.com/sodiq/financial-market/backend/internal/standing"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/token"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

const (
	upcomingDays = 45               // how far ahead to keep the earnings calendar
	drainTime    = 10 * time.Second // for requests, then for background jobs, at shutdown
)

// serve runs the API, the scheduler and the background jobs until ctx ends.
func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	st *store.Store,
	mkt *market.Service,
	eng *engine.Engine,
	trainer *pooled.Trainer,
	fund *fundamentals.Service,
	strat *strategies.Service,
	standings *standing.Keeper,
) error {
	// Take the port first: if another copy is running, stop before starting
	// any jobs.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	// Background jobs stop when serving does, whatever ended it.
	jobCtx, stopJobs := context.WithCancel(ctx)
	defer stopJobs()
	var jobs sync.WaitGroup
	background := func(task func(context.Context)) { jobs.Go(func() { task(jobCtx) }) }

	trk := &tracker.Tracker{Store: st, Market: mkt, Log: log}
	if err := trk.RefreshDrift(ctx); err != nil {
		log.Warn("drift monitor", "err", err)
	}
	eng.Monitor = trk
	scanner := &engine.Scanner{Engine: eng}
	tokens := token.NewService()
	tokens.Registry = token.NewRegistry(cfg.CoinGeckoKey, st)
	tokens.Prices = closesFrom{mkt}
	jr := &journal.Service{Store: st, Market: mkt, Tokens: tokens}
	alerts := alert.New(cfg.TelegramToken, cfg.TelegramChat, cfg.AppURL, st, log)
	sched := &scheduler.Scheduler{
		Engine: eng, Scanner: scanner, Store: st, Tracker: trk, Standings: standings, Log: log,
		Times: cfg.RunTimes, TZ: cfg.Timezone, Scan: cfg.ScanOnSchedule,
		Universes: cfg.ScanUniverses, Horizon: cfg.ScanHorizon,
		Earnings: eng.Earnings, Pooled: trainer, Retrain: cfg.RetrainAfter,
		Alerts: alerts, Journal: jr, Tokens: tokens, AILimit: cfg.ScheduledAI,
	}
	rs := research.New(cfg.AnthropicKey, cfg.LLMModel)
	if rs != nil {
		rs.Store, rs.Tokens, rs.CoinGeckoKey, rs.Budget, rs.Log = st, tokens, cfg.CoinGeckoKey, cfg.ResearchBudget, log
		rs.Assets, rs.Go = st.LatestReport, background
	}
	strat.Go = background
	lrn := &learn.Service{
		Store: st, BaseCtx: jobCtx,
		Bars: func(ctx context.Context, sym string) (*market.Series, error) { return mkt.Series(ctx, sym, false) },
		Fees: func(ctx context.Context, uid int64, kind, sym string) float64 {
			set, err := jr.Settings(ctx, uid)
			if err != nil {
				log.Warn("practice fees: using the defaults", "err", err)
			}
			return set.FeeRate(kind, sym)
		},
		PastView: func(ctx context.Context, sym, day string) (learn.AppSaid, error) { return pastView(ctx, eng, sym, day) },
	}

	apiCfg := api.Config{
		Signup:         cfg.Signup,
		SecureCookie:   strings.HasPrefix(cfg.AppURL, "https://"),
		TrustedProxies: cfg.TrustedProxies,
		AppURL:         cfg.AppURL,
		DefaultWatch:   cfg.DefaultWatch,
		MemberAIRuns:   cfg.MemberAIRuns,
		MemberResearch: cfg.MemberResearch,
	}
	if dir, err := os.Stat(cfg.FrontendDir); err == nil && dir.IsDir() {
		apiCfg.FrontendDir = cfg.FrontendDir
	} else {
		log.Warn("no built frontend; serving the API only", "dir", cfg.FrontendDir)
	}
	if apiCfg.SetupCode, err = setupCode(ctx, log, cfg, st); err != nil {
		return err
	}

	// Say now, not at the first forgotten password, if email can't be sent
	// safely. The rest of the app works without it, so this doesn't stop the start.
	mailer := mail.New(cfg.SMTP.Host, cfg.SMTP.Port, cfg.SMTP.User, cfg.SMTP.Pass, cfg.SMTP.From)
	if mailer.Enabled() {
		background(func(context.Context) {
			if err := mailer.Check(); err != nil {
				log.Error("password-reset emails won't be sent until this is fixed", "err", err)
			}
		})
	}

	srv := api.NewServer(
		log,
		apiCfg,
		background,
		st,
		mailer,
		eng,
		scanner,
		trk,
		sched,
		trainer,
		eng.Earnings,
		tokens,
		jr,
		lrn,
		alerts,
		rs,
		fund,
		strat,
	)
	if cfg.BackgroundJobs {
		background(sched.Start)
		background(sched.KeepForecasting)
		background(func(ctx context.Context) { catchUp(ctx, log, cfg, eng, trainer) })
	}
	log.Info("listening", "addr", ln.Addr().String(), "llm", eng.Analyst != nil, "schedule", cfg.RunTimes, "alerts", alerts.Enabled(), "tz", cfg.Timezone.String())
	err = serveHTTP(ctx, log, ln, srv)

	stopJobs()
	done := make(chan struct{})
	go func() { jobs.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(drainTime):
		log.Warn("some background jobs were still running at shutdown")
	}
	return err
}

// serveHTTP serves until ctx ends, then lets requests in progress finish.
func serveHTTP(ctx context.Context, log *slog.Logger, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      8 * time.Minute, // LLM-assisted analyses can take a couple of minutes
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	log.Info("shutting down")
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), drainTime)
	defer cancel()
	if err := srv.Shutdown(drain); errors.Is(err, context.DeadlineExceeded) {
		log.Warn("some requests were cut off at shutdown")
		return srv.Close()
	} else if err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// setupCode returns the one-time code that creates the first account, or
// nothing once an account exists. It is only ever shown in the server log.
func setupCode(ctx context.Context, log *slog.Logger, cfg config.Config, st *store.Store) (string, error) {
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return "", err
	}
	code, _, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	log.Warn("no accounts yet: create the admin account at " + cfg.AppURL + "/signup?invite=" + code)
	return code, nil
}

// catchUp trains the models if they are missing or old, and downloads the
// earnings history (resuming where it left off). The calendar can take hours or
// not answer at all, and the day's forecasts wait for the models, so only a new
// install, which has no history to train on yet, downloads first.
func catchUp(ctx context.Context, log *slog.Logger, cfg config.Config, eng *engine.Engine, trainer *pooled.Trainer) {
	train := func() {
		if ctx.Err() == nil && trainer.Age() > cfg.RetrainAfter {
			if err := trainer.Train(ctx); err != nil {
				log.Warn("initial model training failed", "err", err)
			}
		}
	}
	if eng.Earnings == nil || eng.Earnings.Progress().Events > 0 {
		train()
	}
	if eng.Earnings != nil {
		if err := eng.Earnings.RefreshUpcoming(ctx, upcomingDays); err != nil {
			log.Warn("upcoming earnings", "err", err)
		}
		if err := eng.Earnings.Backfill(ctx); err != nil {
			log.Warn("earnings backfill incomplete; it resumes on next start", "err", err)
		}
	}
	train()
}

// pastView is what the app said on a past day: the month-ahead forecast of a
// replay (trained only on data up to that day, never saved).
func pastView(ctx context.Context, eng *engine.Engine, sym, day string) (learn.AppSaid, error) {
	rep, err := eng.Analyze(ctx, sym, engine.Options{AsOf: day, NoNews: true})
	if err != nil {
		return learn.AppSaid{}, err
	}
	for _, h := range rep.Horizons {
		if h.Key == "1m" {
			return learn.AppSaidFrom(h.Available, h.Signal, h.Status, h.PUp, h.BaseRate), nil
		}
	}
	return learn.AppSaidFrom(false, "", "", 0, 0), nil
}

// closesFrom adapts the market service to token.PriceSource.
type closesFrom struct{ m *market.Service }

func (c closesFrom) DailyCloses(ctx context.Context, symbol string) ([]string, []float64, error) {
	ser, err := c.m.Series(ctx, symbol, false)
	if err != nil {
		return nil, nil, err
	}
	d := make([]string, len(ser.Bars))
	v := make([]float64, len(ser.Bars))
	for i, b := range ser.Bars {
		d[i], v[i] = b.Date, b.Close
	}
	return d, v, nil
}
