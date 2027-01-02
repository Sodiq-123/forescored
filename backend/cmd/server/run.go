package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sodiq/financial-market/backend/internal/config"
	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/news"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/standing"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// options are the command-line flags. At most one job runs; with none the
// server starts.
type options struct {
	analyze       string
	noLLM         bool
	train         bool
	trainMeme     bool
	strategyTests bool
	backfill      bool
	importDir     string
	resetFor      string
	rescore       bool
	refetch       bool
	fingerprints  string
	apply         bool
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.analyze, "analyze", "", "analyse one symbol, print the headline and reasoning, and exit")
	fs.BoolVar(&o.noLLM, "no-llm", false, "with -analyze: skip the Claude news analyst")
	fs.BoolVar(&o.train, "train", false, "train the cross-asset direction and ranking models, print results, and exit")
	fs.BoolVar(&o.strategyTests, "strategy-tests", false, "download SEC filings for the S&P 500, test the stronger-business/lower-price pattern and the Fibonacci levels, print results, and exit")
	fs.BoolVar(&o.trainMeme, "train-meme", false, "train only the meme-coin ranking, print results, and exit")
	fs.BoolVar(&o.backfill, "backfill", false, "download the earnings history (resumable), and exit")
	fs.StringVar(&o.importDir, "import-sqlite", "", "copy data from the old SQLite/file storage in this data folder (e.g. ./data) into Postgres, and exit")
	fs.StringVar(&o.resetFor, "reset-link", "", "print a one-hour password reset link for this account's email, and exit (for a locked-out admin)")
	fs.BoolVar(&o.rescore, "rescore", false, "work out the outcome of every scored forecast again from stored prices, print what would change, and exit; nothing is written without -apply")
	fs.BoolVar(&o.refetch, "refetch", false, "list cached price histories that may join two providers at different levels or lost most of their bars, and exit; nothing is downloaded or changed without -apply")
	fs.StringVar(&o.fingerprints, "fingerprints", "", "write the fingerprints of the public forecasts still open to this folder (../record), to publish before their results, and exit")
	fs.BoolVar(&o.apply, "apply", false, "with -rescore: save the corrected outcomes; with -refetch: download the listed histories again and replace the sound ones")
	if err := fs.Parse(args[1:]); err != nil {
		return o, err
	}
	if o.apply && !o.rescore && !o.refetch {
		return o, errors.New("-apply only works together with -rescore or -refetch")
	}
	return o, nil
}

// run is the whole program. Everything it takes from the outside world is an
// argument, so tests can start as many copies as they like side by side. It
// returns when the work is done, ctx is cancelled or the process is asked to
// stop.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	log := slog.New(slog.NewTextHandler(stdout, nil))

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open the Postgres database at %s (check DATABASE_URL): %w", redact(cfg.DatabaseURL), err)
	}
	defer st.Close()

	// Jobs that only need the database.
	switch {
	case opts.resetFor != "":
		return printResetLink(ctx, stdout, cfg, st, opts.resetFor)
	case opts.rescore:
		return rescore(ctx, stdout, st, opts.apply)
	case opts.fingerprints != "":
		return writeFingerprints(ctx, stdout, &tracker.Tracker{Store: st, Log: log}, opts.fingerprints, time.Now())
	case opts.importDir != "":
		return importSQLite(ctx, st, opts.importDir, log, stdout)
	}

	mkt := market.NewService(st.PriceCache(), cfg.CacheMaxAge, cfg.TwelveDataKey, cfg.CoinGeckoKey, log)
	if opts.refetch {
		return refetchPrices(ctx, stdout, st.PriceCache(), mkt, opts.apply)
	}
	eng := &engine.Engine{
		Market:  mkt,
		News:    news.NewCollector(),
		Analyst: news.NewAnalyst(cfg.AnthropicKey, cfg.LLMModel, cfg.LLMEffort),
		Config:  model.DefaultConfig(),
		Log:     log,
		Memory:  st,
	}
	if cfg.EarningsFrom != "off" {
		if eng.Earnings, err = earnings.New(st.DB(), cfg.EarningsFrom, log); err != nil {
			return fmt.Errorf("earnings history: %w", err)
		}
		eng.Earnings.PlannedKey = cfg.PlannedKey
	}
	trainer := pooled.NewTrainer(eng.MatrixSource, st, engine.Universes, log)
	trainer.Warn = eng
	trainer.Config.Years = cfg.PooledYears
	eng.Pooled = trainer
	standings := &standing.Keeper{Store: st, Family: tracker.PublicAssets(), Log: log}
	if err := standings.Load(ctx); err != nil {
		log.Warn("direction tests", "err", err)
	}
	eng.Judge = standings
	fund := fundamentals.NewService(st, cfg.SECUserAgent)
	strat := &strategies.Service{Market: mkt, Fund: fund, Pooled: trainer, Store: st, Log: log}

	switch {
	case opts.backfill:
		return backfillEarnings(ctx, stdout, log, eng.Earnings)
	case opts.strategyTests:
		return testStrategies(ctx, stdout, log, strat)
	case opts.trainMeme:
		return trainModels(ctx, stdout, trainer, trainer.TrainMeme)
	case opts.train:
		return trainModels(ctx, stdout, trainer, trainer.Train)
	case opts.analyze != "":
		rep, err := eng.Analyze(ctx, opts.analyze, engine.Options{UseLLM: !opts.noLLM})
		if err != nil {
			return err
		}
		printReport(stdout, rep)
		return nil
	}
	return serve(ctx, log, cfg, st, mkt, eng, trainer, fund, strat, standings)
}
