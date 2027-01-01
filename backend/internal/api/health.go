package api

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/sodiq/financial-market/backend/internal/alert"
	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/scheduler"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// handleHealthz says whether the server can do its job, which needs the
// database. Hosting platforms and tests poll it.
func handleHealthz(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := st.DB().PingContext(r.Context()); err != nil {
			log.Error("health check: database", "err", err)
			respondError(log, w, r, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		respondOK(log, w, r)
	})
}

// handleStatus is what the UI polls to show running jobs.
func handleStatus(log *slog.Logger, eng *engine.Engine, scanner *engine.Scanner, sched *scheduler.Scheduler,
	models *pooled.Trainer, earn *earnings.Service, alerts *alert.Notifier) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		model := ""
		if eng.Analyst != nil {
			model = eng.Analyst.Model()
		}
		respond(log, w, r, http.StatusOK, map[string]any{
			"ok":        true,
			"admin":     user(r).Admin(),
			"llm":       eng.Analyst != nil,
			"llmModel":  model,
			"alerts":    alerts.Enabled(),
			"scheduler": sched.Status(),
			"scan":      scanner.Progress(),
			"training":  trainingProgress(models),
			"earnings":  earningsProgress(earn),
			"time":      time.Now(),
		})
	})
}

func handleNoSuchRoute(log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respondError(log, w, r, http.StatusNotFound, "We couldn't find that.")
	})
}

// handleFrontend serves the built React app from dir. Paths that aren't
// files get index.html, because the app does its own routing.
func handleFrontend(dir string) http.Handler {
	if dir == "" {
		return http.NotFoundHandler()
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}
