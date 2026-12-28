package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/config"
	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// printResetLink lets a locked-out admin back in. Whoever can run it can
// already read the database, so it grants nothing new.
func printResetLink(ctx context.Context, stdout io.Writer, cfg config.Config, st *store.Store, email string) error {
	u, _, _, err := st.Credentials(ctx, email)
	if err != nil {
		return fmt.Errorf("find the account with that email: %w", err)
	}
	tok, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := st.CreateReset(ctx, hash, u.ID, time.Hour); err != nil {
		return err
	}
	fmt.Fprintln(stdout, cfg.AppURL+"/reset?token="+tok)
	return nil
}

// rescore corrects forecasts that were scored before their last day had closed.
func rescore(ctx context.Context, stdout io.Writer, st *store.Store, apply bool) error {
	res, err := tracker.Rescore(ctx, st, st.PriceCache())
	if err != nil {
		return err
	}
	printRescoring(stdout, res)
	if len(res.Changed) == 0 {
		return nil
	}
	if !apply {
		fmt.Fprintln(stdout, "Nothing was saved. Run again with -rescore -apply to save these outcomes.")
		return nil
	}
	outcomes := make([]store.Outcome, len(res.Changed))
	for i, c := range res.Changed {
		outcomes[i] = c.New
	}
	if err := st.CorrectOutcomes(ctx, outcomes); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Saved %d corrected outcomes. A running server uses them on the track record at once, and in its drift check from its next scheduled run.\n", len(outcomes))
	return nil
}

func backfillEarnings(ctx context.Context, stdout io.Writer, log *slog.Logger, earn *earnings.Service) error {
	if earn == nil {
		return errors.New("earnings disabled (EARNINGS_FROM=off)")
	}
	stop := every(ctx, 30*time.Second, func() {
		p := earn.Progress()
		log.Info("earnings backfill", "days", p.DaysDone, "of", p.DaysTotal, "events", p.Events, "coveredFrom", p.CoveredFrom, "lastError", p.LastError)
	})
	defer stop()
	if err := earn.RefreshUpcoming(ctx, upcomingDays); err != nil {
		log.Warn("upcoming earnings", "err", err)
	}
	if err := earn.Backfill(ctx); err != nil {
		return fmt.Errorf("backfill incomplete (run it again to resume): %w", err)
	}
	p := earn.Progress()
	fmt.Fprintf(stdout, "earnings: %d reports, covered from %s (%d/%d days)\n", p.Events, p.CoveredFrom, p.DaysDone, p.DaysTotal)
	return nil
}

func testStrategies(ctx context.Context, stdout io.Writer, log *slog.Logger, strat *strategies.Service) error {
	start := time.Now()
	stop := every(ctx, 30*time.Second, func() {
		if p := strat.Progress(); p.Running {
			log.Info("strategy tests", "stage", p.Stage, "done", p.Done, "of", p.Total)
		}
	})
	defer stop()
	res, err := strat.Run(ctx)
	if err != nil {
		return err
	}
	printStrategies(stdout, res, time.Since(start))
	return nil
}

func trainModels(ctx context.Context, stdout io.Writer, trainer *pooled.Trainer, train func(context.Context) error) error {
	start := time.Now()
	if err := train(ctx); err != nil {
		return err
	}
	printModels(stdout, trainer, time.Since(start))
	return nil
}

// every calls report at each interval until stop is called or ctx ends.
func every(ctx context.Context, interval time.Duration, report func()) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				report()
			}
		}
	}()
	return cancel
}
