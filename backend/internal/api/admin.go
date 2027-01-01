package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sodiq/financial-market/backend/internal/alert"
	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func handleUsers(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		us, err := st.Users(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, us)
	})
}

const badRole = "role must be admin or member"

func isRole(s string) bool { return s == auth.RoleAdmin || s == auth.RoleMember }

// userChange sets a person's role, or switches their account off or on.
type userChange struct {
	Role     *string `json:"role"`
	Disabled *bool   `json:"disabled"`
}

func (q userChange) Valid(context.Context) map[string]string {
	switch {
	case q.Role == nil && q.Disabled == nil:
		return map[string]string{"role": "nothing to change"}
	case q.Role != nil && q.Disabled != nil:
		return map[string]string{"role": "change the role or switch the account off, one at a time"}
	case q.Role != nil && !isRole(*q.Role):
		return map[string]string{"role": badRole}
	}
	return nil
}

func handleUserUpdate(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		req, ok := validBody[userChange](log, w, r)
		if !ok {
			return
		}
		if req.Role != nil {
			respondAdmin(log, w, r, st.SetRole(r.Context(), id, *req.Role))
			return
		}
		respondAdmin(log, w, r, st.SetDisabled(r.Context(), id, *req.Disabled))
	})
}

func handleUserDelete(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		if id == uid(r) {
			respondError(log, w, r, http.StatusBadRequest, "delete your own account from the About you page")
			return
		}
		respondAdmin(log, w, r, st.DeleteUser(r.Context(), id))
	})
}

func respondAdmin(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrLastAdmin):
		respondError(log, w, r, http.StatusConflict, err.Error())
	case err != nil:
		storeError(log, w, r, err)
	default:
		respondOK(log, w, r)
	}
}

// handleUserResetLink makes a one-day reset link to pass on by hand (for
// servers without email).
func handleUserResetLink(log *slog.Logger, cfg Config, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		if _, err := st.User(r.Context(), id); err != nil {
			storeError(log, w, r, err)
			return
		}
		link, err := resetLink(r.Context(), cfg, st, id, 24*time.Hour)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]string{"link": link})
	})
}

func handleInvites(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inv, err := st.Invites(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, inv)
	})
}

type inviteRequest struct {
	Note    string `json:"note"`
	MaxUses int    `json:"maxUses"`
	Days    int    `json:"days"`
	Role    string `json:"role"` // empty means member
}

func (q inviteRequest) Valid(context.Context) map[string]string {
	problems := map[string]string{}
	if q.MaxUses < 1 || q.MaxUses > 1000 {
		problems["maxUses"] = "uses must be between 1 and 1000"
	}
	if q.Days < 1 || q.Days > 90 {
		problems["days"] = "the invite must last between 1 and 90 days"
	}
	if q.Role != "" && !isRole(q.Role) {
		problems["role"] = badRole
	}
	if utf8.RuneCountInString(strings.TrimSpace(q.Note)) > 200 {
		problems["note"] = "keep the note under 200 characters"
	}
	return problems
}

// handleInviteCreate returns the code once; only its hash is stored.
func handleInviteCreate(log *slog.Logger, cfg Config, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := validBody[inviteRequest](log, w, r)
		if !ok {
			return
		}
		if req.Role == "" {
			req.Role = auth.RoleMember
		}
		code, hash, err := auth.NewToken()
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		id, err := st.CreateInvite(r.Context(), hash, req.Note, req.Role, req.MaxUses, time.Now().AddDate(0, 0, req.Days), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"id": id, "code": code, "link": inviteLink(cfg, code)})
	})
}

func inviteLink(cfg Config, code string) string { return cfg.AppURL + "/signup?invite=" + code }

func handleInviteRevoke(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		respondAdmin(log, w, r, st.RevokeInvite(r.Context(), id))
	})
}

func handleLLMUsage(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := st.UsageSummary(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, u)
	})
}

func handleAlertTest(log *slog.Logger, alerts *alert.Notifier) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := alerts.Send(r.Context(), "✅ Forescored alerts are working."); err != nil {
			log.Warn("test alert", "err", err)
			respondError(log, w, r, http.StatusUnprocessableEntity, "The message didn't go out. Check the Telegram settings on the server; its log says what went wrong.")
			return
		}
		respondOK(log, w, r)
	})
}
