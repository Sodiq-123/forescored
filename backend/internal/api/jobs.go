package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/scheduler"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// startGrace gives a job just handed to the background time to mark itself
// running, so the reply shows it. Each job refuses to run twice by itself.
const startGrace = 100 * time.Millisecond

func handleUniverses(log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, engine.Universes)
	})
}

func handleScanStart(log *slog.Logger, st *store.Store, scanner *engine.Scanner, background Background) http.Handler {
	type request struct {
		Universes []string `json:"universes"`
		Symbols   []string `json:"symbols"`
		Horizon   string   `json:"horizon"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeOptional[request](r)
		if err != nil {
			respondError(log, w, r, http.StatusBadRequest, "invalid request")
			return
		}
		if req.Horizon == "" {
			req.Horizon = "1w"
		}
		if len(req.Universes) == 0 && len(req.Symbols) == 0 {
			req.Universes = []string{"us_large_caps", "crypto"}
		}
		if scanner.Progress().Running {
			respondError(log, w, r, http.StatusConflict, engine.ErrScanRunning.Error())
			return
		}
		background(func(ctx context.Context) {
			res, err := scanner.Run(ctx, req.Universes, req.Symbols, req.Horizon, func(rep *engine.Report) {
				if err := st.SaveReport(ctx, rep); err != nil {
					log.Error("save scanned report", "symbol", rep.Symbol, "err", err)
				}
			})
			if err != nil {
				log.Warn("scan failed", "err", err)
				return
			}
			if err := st.SaveScan(ctx, res); err != nil {
				log.Error("save scan", "err", err)
			}
		})
		time.Sleep(startGrace)
		respond(log, w, r, http.StatusAccepted, scanner.Progress())
	})
}

func handleScanProgress(log *slog.Logger, scanner *engine.Scanner) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, scanner.Progress())
	})
}

func handleScanLatest(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := st.LatestScan(r.Context())
		if errors.Is(err, store.ErrNotFound) {
			respondError(log, w, r, http.StatusNotFound, "no scan yet")
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		presentScan(res, time.Now())
		respond(log, w, r, http.StatusOK, res)
	})
}

func handleTrackRecord(log *slog.Logger, trk *tracker.Tracker) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec, err := trk.Summary(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, rec)
	})
}

func handleResolve(log *slog.Logger, trk *tracker.Tracker) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := trk.Resolve(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]int{"resolved": n})
	})
}

func handleRunAll(log *slog.Logger, sched *scheduler.Scheduler, background Background) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scan := r.URL.Query().Get("scan") == "1"
		background(func(ctx context.Context) { sched.RunNow(ctx, scan) })
		respond(log, w, r, http.StatusAccepted, map[string]string{"ok": "started"})
	})
}

func handleModels(log *slog.Logger, models *pooled.Trainer, earn *earnings.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, map[string]any{
			"direction": models.DirSummaries(),
			"training":  trainingProgress(models),
			"earnings":  earningsProgress(earn),
		})
	})
}

func handleRankings(log *slog.Logger, models *pooled.Trainer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, presentRankings(models.Rankings(), time.Now()))
	})
}

func handleTrain(log *slog.Logger, models *pooled.Trainer, background Background) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if models.Progress().Running {
			respondError(log, w, r, http.StatusConflict, "The models are already training.")
			return
		}
		background(func(ctx context.Context) {
			if err := models.Train(ctx); err != nil {
				log.Warn("training failed", "err", err)
			}
		})
		time.Sleep(startGrace)
		respond(log, w, r, http.StatusAccepted, trainingProgress(models))
	})
}

func handleBackfill(log *slog.Logger, earn *earnings.Service, background Background) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if earn == nil {
			respondError(log, w, r, http.StatusConflict, "Earnings history is switched off on this server.")
			return
		}
		background(func(ctx context.Context) {
			if err := earn.Backfill(ctx); err != nil {
				log.Warn("earnings backfill", "err", err)
			}
		})
		time.Sleep(startGrace)
		respond(log, w, r, http.StatusAccepted, earningsProgress(earn))
	})
}

func handleStrategies(log *slog.Logger, strat *strategies.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, map[string]any{"progress": testsProgress(strat), "results": strat.Results(r.Context())})
	})
}

func handleStrategyRun(log *slog.Logger, strat *strategies.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := strat.Start(); err != nil {
			respondError(log, w, r, http.StatusConflict, "These tests are already running.")
			return
		}
		respond(log, w, r, http.StatusAccepted, testsProgress(strat))
	})
}
