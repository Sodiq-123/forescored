package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/plain"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// reportView is a report plus its plain-words reading for this person.
type reportView struct {
	*engine.Report
	Plain []plain.Answer `json:"plain"`
}

// viewReport words the report for the person's level. Without a readable
// profile it uses the middle one.
func viewReport(ctx context.Context, log *slog.Logger, st *store.Store, uid int64, rep *engine.Report) reportView {
	level := "intermediate"
	if p, err := st.Profile(ctx, uid); err != nil {
		log.Warn("report wording level", "err", err)
	} else {
		level = p.Settings().Level
	}
	return reportView{Report: rep, Plain: plain.Explain(rep, level)}
}

func handleSearch(log *slog.Logger, eng *engine.Engine) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" {
			respond(log, w, r, http.StatusOK, []any{})
			return
		}
		res, err := eng.Market.Search(r.Context(), q)
		if err != nil {
			// Search is a convenience; let the user type a raw symbol instead.
			log.Warn("symbol search", "err", err)
			res = nil
		}
		respond(log, w, r, http.StatusOK, market.VerifyMemeResults(q, res))
	})
}

func handleReport(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rep, err := st.LatestReport(r.Context(), r.PathValue("symbol"))
		if errors.Is(err, store.ErrNotFound) {
			respondError(log, w, r, http.StatusNotFound, "no report yet")
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, viewReport(r.Context(), log, st, uid(r), rep))
	})
}

func handleReportByID(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		rep, err := st.Report(r.Context(), id)
		if err != nil {
			storeError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, viewReport(r.Context(), log, st, uid(r), rep))
	})
}

func handleReportHistory(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, err := st.ReportHistory(r.Context(), r.PathValue("symbol"), 60)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, h)
	})
}

// handleReportRun analyses a symbol now. Members get a daily number of
// AI-assisted refreshes; after that the analysis runs on the built-in news
// scoring.
func handleReportRun(log *slog.Logger, cfg Config, st *store.Store, eng *engine.Engine, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		opt := engine.Options{Force: q.Get("force") == "1", UseLLM: q.Get("llm") != "0"}
		if !allowHeavy(log, w, r, lim) {
			return
		}
		if opt.UseLLM && eng.Analyst != nil {
			used, limit, err := allowance(r.Context(), cfg, st, user(r), aiReport)
			if err != nil {
				serverError(log, w, r, err)
				return
			}
			if limit >= 0 && used >= limit {
				opt.UseLLM = false
				w.Header().Set("X-AI-Allowance", "used")
			}
		}
		rep, err := eng.Analyze(r.Context(), r.PathValue("symbol"), opt)
		if err != nil {
			respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if opt.UseLLM && rep.UsedLLM && !user(r).Admin() {
			if err := st.CountAction(r.Context(), uid(r), aiReport); err != nil {
				log.Error("count AI report", "err", err)
			}
		}
		// The analysis is still worth showing if it can't be saved.
		if err := st.SaveReport(r.Context(), rep); err != nil {
			log.Error("save report", "err", err)
		}
		respond(log, w, r, http.StatusOK, viewReport(r.Context(), log, st, uid(r), rep))
	})
}

// handleReplay re-runs the analysis as of a past date. Replays are never
// saved, so they can't contaminate the live track record.
func handleReplay(log *slog.Logger, st *store.Store, eng *engine.Engine, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		date := r.URL.Query().Get("date")
		if !isDate(date) {
			respondError(log, w, r, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		if !allowHeavy(log, w, r, lim) {
			return
		}
		rep, err := eng.Analyze(r.Context(), r.PathValue("symbol"), engine.Options{AsOf: date})
		if err != nil {
			respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		respond(log, w, r, http.StatusOK, viewReport(r.Context(), log, st, uid(r), rep))
	})
}

// maxReplays caps one series of replays.
const maxReplays = 40

// handleReplaySeries replays a symbol every `every` calendar days between
// from and to and summarises how the calls turned out.
func handleReplaySeries(log *slog.Logger, eng *engine.Engine, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		every, err := strconv.Atoi(q.Get("every"))
		if err != nil || every < 1 {
			every = 30
		}
		dates, err := replayDates(q.Get("from"), q.Get("to"), every)
		if err != nil {
			respondError(log, w, r, http.StatusBadRequest, err.Error())
			return
		}
		if !allowHeavy(log, w, r, lim) {
			return
		}
		respond(log, w, r, http.StatusOK, eng.ReplayMany(r.Context(), r.PathValue("symbol"), dates))
	})
}

func replayDates(from, to string, every int) ([]string, error) {
	start, err1 := time.Parse(time.DateOnly, from)
	end, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || !start.Before(end) {
		return nil, errors.New("from and to must be YYYY-MM-DD with from < to")
	}
	if n := int(end.Sub(start).Hours()/24)/every + 1; n > maxReplays {
		return nil, fmt.Errorf("%d dates requested; the maximum is %d (increase the step)", n, maxReplays)
	}
	var dates []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, every) {
		dates = append(dates, d.Format(time.DateOnly))
	}
	return dates, nil
}
