package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/profile"
	"github.com/sodiq/financial-market/backend/internal/store"
)

type accountRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"` // empty keeps the current one
	Password string `json:"password"`
}

func (q accountRequest) Valid(context.Context) map[string]string {
	problems := map[string]string{}
	if q.Email != "" {
		if err := checkEmail(q.Email); err != nil {
			problems["email"] = err.Error()
		}
	}
	if err := checkName(q.Name); err != nil {
		problems["name"] = err.Error()
	}
	return problems
}

func handleAccountUpdate(log *slog.Logger, st *store.Store, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := validBody[accountRequest](log, w, r)
		if !ok {
			return
		}
		u := user(r)
		if req.Email == "" {
			req.Email = u.Email
		}
		// Changing the sign-in email needs the password, so a borrowed session
		// can't take over the account.
		if store.NormEmail(req.Email) != u.Email &&
			!confirmPassword(log, w, r, st, lim, req.Password, "Enter your current password to change your email.") {
			return
		}
		err := st.UpdateAccount(r.Context(), u.ID, req.Name, req.Email)
		if errors.Is(err, store.ErrEmailTaken) {
			respondError(log, w, r, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		updated, err := st.User(r.Context(), u.ID)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respondMe(log, w, r, st, updated)
	})
}

// confirmPassword checks the signed-in person's password before a sensitive
// change, replying with wrong and returning false when it doesn't match.
// Guesses are limited, so a borrowed session can't be used to find it.
func confirmPassword(log *slog.Logger, w http.ResponseWriter, r *http.Request, st *store.Store, lim *limits, pw, wrong string) bool {
	key := fmt.Sprint(uid(r))
	if ok, wait := lim.password.Allow(key); !ok { // counted first; see handleLogin
		tooMany(log, w, r, "Too many wrong passwords.", wait)
		return false
	}
	hash, err := st.PasswordHash(r.Context(), uid(r))
	if err != nil {
		serverError(log, w, r, err)
		return false
	}
	if len(pw) > 4*auth.MaxPassword || !auth.VerifyPassword(pw, hash) {
		respondError(log, w, r, http.StatusForbidden, wrong)
		return false
	}
	lim.password.Reset(key)
	return true
}

func handlePasswordChange(log *slog.Logger, st *store.Store, lim *limits) http.Handler {
	type request struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok || !confirmPassword(log, w, r, st, lim, req.Current, "Your current password isn't right.") {
			return
		}
		if err := auth.CheckPassword(req.New, user(r).Email); err != nil {
			respondError(log, w, r, http.StatusBadRequest, err.Error())
			return
		}
		hash, err := auth.HashPassword(req.New)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		// Every other device is signed out; this one stays signed in.
		if err := st.SetPassword(r.Context(), uid(r), hash, auth.HashToken(auth.SessionToken(r))); err != nil {
			serverError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

func handlePrefsSave(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := body[store.Prefs](log, w, r)
		if !ok {
			return
		}
		if !slices.Contains(store.Themes, p.Theme) || !slices.Contains(store.Accents, p.Accent) {
			respondError(log, w, r, http.StatusBadRequest, "Pick a theme (auto, light or dark) and one of the listed accent colours.")
			return
		}
		if err := st.SavePrefs(r.Context(), uid(r), p); err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, p)
	})
}

func handleSessions(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ss, err := st.Sessions(r.Context(), uid(r), auth.HashToken(auth.SessionToken(r)))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, ss)
	})
}

func handleSessionRevoke(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		if err := st.RevokeSession(r.Context(), uid(r), id, auth.HashToken(auth.SessionToken(r))); err != nil {
			storeError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

// handleAccountExport sends everything stored about the person as one JSON
// download. If any part can't be read it fails, so an export is never
// missing something without saying so.
func handleAccountExport(log *slog.Logger, st *store.Store, jr *journal.Service, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out, err := accountExport(r.Context(), st, jr, lrn, user(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="forescored-my-data.json"`)
		respond(log, w, r, http.StatusOK, out)
	})
}

func accountExport(ctx context.Context, st *store.Store, jr *journal.Service, lrn *learn.Service, u *auth.User) (map[string]any, error) {
	p, err := st.Profile(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export profile: %w", err)
	}
	assets, err := st.Watchlist(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export watchlist: %w", err)
	}
	tokens, err := st.WatchTokens(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export tokens: %w", err)
	}
	positions, err := st.Positions(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export journal: %w", err)
	}
	settings, err := jr.Settings(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export journal settings: %w", err)
	}
	sessions, err := st.Sessions(ctx, u.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("export sessions: %w", err)
	}
	prefs, err := st.Prefs(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export look: %w", err)
	}
	steps, err := st.Steps(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("export suggestions: %w", err)
	}
	learned, err := learnedExport(ctx, st, lrn, u.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"exportedAt":  time.Now().UTC(),
		"account":     u,
		"profile":     p,
		"whatItDoes":  p.Effects(),
		"watchlist":   map[string]any{"assets": assets, "tokens": tokens},
		"journal":     map[string]any{"settings": settings, "positions": positions},
		"sessions":    sessions,
		"look":        prefs,
		"suggestions": steps,
		"learned":     learned,
	}, nil
}

func handleAccountDelete(log *slog.Logger, cfg Config, st *store.Store, lim *limits) http.Handler {
	type request struct {
		Password string `json:"password"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok || !confirmPassword(log, w, r, st, lim, req.Password, "Your password isn't right.") {
			return
		}
		err := st.DeleteUser(r.Context(), uid(r))
		if errors.Is(err, store.ErrLastAdmin) {
			respondError(log, w, r, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		auth.ClearSessionCookie(w, cfg.SecureCookie)
		respondOK(log, w, r)
	})
}

// ------------------------------------------------------------------- profile

func handleQuiz(log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(log, w, r, http.StatusOK, profile.Questions)
	})
}

func handleProfile(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := st.Profile(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"profile": p, "settings": p.Settings(), "effects": p.Effects()})
	})
}

// handleProfileSave stores the answers. Quiz answers, when sent, are graded
// here and the right answers returned with explanations. Finishing (or
// skipping) setup with an empty watchlist fills it with a starter list.
func handleProfileSave(log *slog.Logger, cfg Config, st *store.Store, eng *engine.Engine, background Background) http.Handler {
	type request struct {
		profile.Profile
		QuizAnswers map[string]int `json:"quizAnswers"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, id := r.Context(), uid(r)
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		old, err := st.Profile(ctx, id)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		p := req.Profile
		p.Quiz = old.Quiz
		if req.QuizAnswers != nil {
			if p.Quiz, err = profile.Grade(req.QuizAnswers); err != nil {
				respondError(log, w, r, http.StatusBadRequest, err.Error())
				return
			}
		}
		if p.Status == "" {
			p.Status = old.Status
		}
		if err := p.Validate(); err != nil {
			respondError(log, w, r, http.StatusBadRequest, err.Error())
			return
		}
		if err := st.SaveProfile(ctx, id, &p); err != nil {
			serverError(log, w, r, err)
			return
		}
		out := map[string]any{"profile": p, "settings": p.Settings(), "effects": p.Effects()}
		if req.QuizAnswers != nil {
			out["correct"] = profile.Correct()
		}
		if p.Status != "" && old.Status == "" {
			added, err := fillWatchlist(ctx, st, id, p.StarterWatchlist(cfg.DefaultWatch))
			if err != nil {
				serverError(log, w, r, err)
				return
			}
			if len(added) > 0 {
				out["starter"] = added
				background(func(ctx context.Context) { analyseMissing(ctx, log, st, eng, added) })
			}
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

// fillWatchlist adds the symbols if the person's watchlist is empty, and
// returns the ones it added.
func fillWatchlist(ctx context.Context, st *store.Store, uid int64, starter []string) ([]string, error) {
	assets, err := st.Watchlist(ctx, uid)
	if err != nil {
		return nil, err
	}
	tokens, err := st.WatchTokens(ctx, uid)
	if err != nil {
		return nil, err
	}
	if len(assets) > 0 || len(tokens) > 0 {
		return nil, nil
	}
	for _, sym := range starter {
		if err := st.AddWatch(ctx, uid, sym); err != nil {
			return nil, err
		}
	}
	return starter, nil
}

// analyseMissing runs a first analysis (without the AI analyst, so it costs
// nothing) for symbols nobody has analysed yet; the scheduled run adds the
// AI news reading later.
func analyseMissing(ctx context.Context, log *slog.Logger, st *store.Store, eng *engine.Engine, syms []string) {
	if eng == nil {
		return
	}
	for _, sym := range syms {
		if ctx.Err() != nil {
			return
		}
		if _, err := st.LatestReport(ctx, sym); !errors.Is(err, store.ErrNotFound) {
			continue
		}
		rep, err := eng.Analyze(ctx, sym, engine.Options{})
		if err != nil {
			log.Warn("starter analysis", "symbol", sym, "err", err)
			continue
		}
		if err := st.SaveReport(ctx, rep); err != nil {
			log.Warn("save starter report", "symbol", sym, "err", err)
		}
	}
}

// ---------------------------------------------------------------- allowances

// What a member can use up. Admins have no limits.
const (
	aiReport       = "ai_report" // per day
	researchReport = "research"  // per calendar month
)

// allowance reports how much of an allowance is used; limit is -1 for none.
func allowance(ctx context.Context, cfg Config, st *store.Store, u *auth.User, kind string) (used, limit int, err error) {
	if u.Admin() {
		return 0, -1, nil
	}
	now := time.Now().UTC()
	since, limit := now.Add(-24*time.Hour), cfg.MemberAIRuns
	if kind == researchReport {
		since, limit = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), cfg.MemberResearch
	}
	used, err = st.ActionsSince(ctx, u.ID, kind, since)
	return used, limit, err
}
