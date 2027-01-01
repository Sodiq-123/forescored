package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/say"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// learnError replies to a failed learning or practice call: 400 for a bad
// request, 409 when it no longer applies, 404 for a missing row.
func learnError(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, learn.ErrInvalid):
		respondError(log, w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, learn.ErrAnswer), errors.Is(err, learn.ErrPractice), errors.Is(err, store.ErrWatchFull):
		respondError(log, w, r, http.StatusConflict, err.Error())
	default:
		storeError(log, w, r, err)
	}
}

// handleLearnEvent records something the person did (an asset visit, a
// watchlist view, the technical detail opened). Nothing is kept while
// learning is paused.
func handleLearnEvent(log *slog.Logger, lrn *learn.Service) http.Handler {
	type request struct {
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		if err := lrn.Record(r.Context(), uid(r), req.Kind, req.Subject); err != nil {
			learnError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

// handleSuggestion returns today's suggestion (null if there isn't one).
func handleSuggestion(log *slog.Logger, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := lrn.Current(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"suggestion": s})
	})
}

func handleSuggestionAnswer(log *slog.Logger, lrn *learn.Service) http.Handler {
	type request struct {
		Answer string `json:"answer"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		s, err := lrn.Answer(r.Context(), uid(r), id, req.Answer)
		if err != nil {
			learnError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, s)
	})
}

func handleLearned(log *slog.Logger, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o, err := lrn.Overview(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, o)
	})
}

func handleLearnPrefs(log *slog.Logger, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[store.LearnPrefs](log, w, r)
		if !ok {
			return
		}
		if err := lrn.SetPrefs(r.Context(), uid(r), req); err != nil {
			learnError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

func handleLearnForget(log *slog.Logger, lrn *learn.Service) http.Handler {
	type request struct {
		What string `json:"what"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		if err := lrn.Forget(r.Context(), uid(r), req.What); err != nil {
			learnError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

// handleLearnExport downloads everything the app has learned about the person.
func handleLearnExport(log *slog.Logger, st *store.Store, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x, err := learnedExport(r.Context(), st, lrn, uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="forescored-what-it-learned.json"`)
		respond(log, w, r, http.StatusOK, map[string]any{
			"exportedAt": time.Now().UTC(), "learned": x["overview"], "events": x["events"], "practice": x["practice"],
		})
	})
}

func learnedExport(ctx context.Context, st *store.Store, lrn *learn.Service, uid int64) (map[string]any, error) {
	overview, err := lrn.Overview(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("export what was learned: %w", err)
	}
	events, err := st.Events(ctx, uid, time.Time{})
	if err != nil {
		return nil, fmt.Errorf("export events: %w", err)
	}
	rounds, err := lrn.PracticeExport(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("export practice: %w", err)
	}
	return map[string]any{"overview": overview, "events": events, "practice": rounds}, nil
}

// handleReminders returns "Worth a look" lines for a trade being planned.
func handleReminders(log *slog.Logger, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set, err := lrn.Reminders(r.Context(), uid(r), r.URL.Query().Get("symbol"))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, set)
	})
}

func handleReminderAnswer(log *slog.Logger, lrn *learn.Service) http.Handler {
	type request struct {
		Class  string `json:"class"`
		Answer string `json:"answer"`
		Title  string `json:"title"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		if err := lrn.AnswerReminder(r.Context(), uid(r), req.Class, req.Answer, req.Title); err != nil {
			learnError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

// handlePractice returns the practice page: the current set of rounds, the
// round waiting for a decision, or the summary once the set is done.
func handlePractice(log *slog.Logger, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := lrn.Practice(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, p)
	})
}

// handlePracticeStart prepares a new set of rounds (or returns the
// unfinished one). Working out what the app said on each day is a past-day
// analysis, so a set counts as heavy work.
func handlePracticeStart(log *slog.Logger, lrn *learn.Service, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowHeavy(log, w, r, lim) {
			return
		}
		p, err := lrn.StartPractice(r.Context(), uid(r))
		if err != nil {
			log.Warn("practice set", "err", err)
			respondError(log, w, r, http.StatusUnprocessableEntity, say.Words(err, "We couldn't get the prices for practice rounds. Try again in a minute."))
			return
		}
		respond(log, w, r, http.StatusOK, p)
	})
}

func handlePracticeDecide(log *slog.Logger, lrn *learn.Service) http.Handler {
	type request struct {
		Call   string  `json:"call"`
		Stop   float64 `json:"stop"`
		Target float64 `json:"target"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		round, err := lrn.DecideRound(r.Context(), uid(r), id, req.Call, req.Stop, req.Target)
		if err != nil {
			learnError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, round)
	})
}
