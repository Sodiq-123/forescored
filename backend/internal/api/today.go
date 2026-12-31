package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/today"
	"github.com/sodiq/financial-market/backend/internal/token"
)

// handleToday is the home screen: briefing, one suggested step, and ranges.
func handleToday(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		in, err := todayInput(r.Context(), st, uid(r), now)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		// Other pages use the same rows. Only opening Today itself counts as looking.
		if r.URL.Query().Get("open") == "1" {
			if in.LastSeen, err = st.MarkSeen(r.Context(), uid(r), now, 30*time.Minute); err != nil {
				serverError(log, w, r, err)
				return
			}
		}
		respond(log, w, r, http.StatusOK, today.Build(in))
	})
}

func todayInput(ctx context.Context, st *store.Store, uid int64, now time.Time) (today.Input, error) {
	prof, err := st.Profile(ctx, uid)
	if err != nil {
		return today.Input{}, err
	}
	set := prof.Settings()
	in := today.Input{Now: now, Level: set.Level, Horizon: set.Horizon, Profile: prof.Status, Steps: map[string]today.StepState{}}

	syms, err := st.Watchlist(ctx, uid)
	if err != nil {
		return in, err
	}
	for _, sym := range syms {
		rep, err := st.LatestReport(ctx, sym)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return in, err
		}
		in.Assets = append(in.Assets, today.Asset{Symbol: sym, Report: rep}) // rep is nil until the first analysis
	}

	scored, err := st.LatestScored(ctx, syms)
	if err != nil {
		return in, err
	}
	for _, p := range scored {
		if p.RealizedReturn == nil || p.ExitDate == nil {
			continue
		}
		s := today.Scored{Symbol: p.Symbol, Signal: p.Signal, Date: *p.ExitDate, Method: p.Method, PUp: p.PUp, Return: *p.RealizedReturn}
		if p.PBigger != nil && p.UsualMove != nil && p.BiggerBase != nil && p.SizeTested != nil {
			s.Size = &engine.SizeView{PBigger: *p.PBigger, Usual: *p.UsualMove, Base: *p.BiggerBase, Tested: *p.SizeTested}
		}
		in.Scored = append(in.Scored, s)
	}

	tokens, err := tokenBriefs(ctx, st, uid)
	if err != nil {
		return in, err
	}
	for _, t := range tokens {
		b := token.Brief{Address: t.Address, Chain: t.Chain, Symbol: t.Address[:min(6, len(t.Address))] + "…"}
		if t.Brief != nil {
			b = *t.Brief
		}
		in.Tokens = append(in.Tokens, b)
	}

	positions, err := st.Positions(ctx, uid)
	if err != nil {
		return in, err
	}
	for _, p := range positions {
		if p.ClosedAt == nil {
			in.Open = append(in.Open, today.Position{ID: p.ID, Symbol: p.Symbol, HasStop: p.Stop != nil})
		}
	}

	states, err := st.StepStates(ctx, uid, today.DayStart(now))
	if err != nil {
		return in, err
	}
	for k, v := range states {
		in.Steps[k] = today.StepState{Done: v.Done, SkippedToday: v.SkippedToday}
	}
	return in, nil
}

type stepRequest struct {
	ID     string `json:"id"`
	Action string `json:"action"` // done, skip (not today) or undo (take back today's skip)
}

func (q stepRequest) Valid(context.Context) map[string]string {
	if q.ID == "" || len(q.ID) > 200 || !slices.Contains([]string{"done", "skip", "undo"}, q.Action) {
		return map[string]string{"action": "Send an id and an action: done, skip or undo."}
	}
	return nil
}

// handleTodayStep records what the person did with the suggestion.
func handleTodayStep(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := validBody[stepRequest](log, w, r)
		if !ok {
			return
		}
		if err := st.StepAction(r.Context(), uid(r), req.ID, req.Action, today.DayStart(time.Now())); err != nil {
			serverError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}
