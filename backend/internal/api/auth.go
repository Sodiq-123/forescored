package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func handleAuthConfig(log *slog.Logger, cfg Config, st *store.Store, mailer *mail.Sender) http.Handler {
	type response struct {
		Signup     string `json:"signup"`
		Email      bool   `json:"email"`
		NeedsSetup bool   `json:"needsSetup"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := st.CountUsers(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, response{Signup: cfg.Signup, Email: mailer.Enabled(), NeedsSetup: n == 0})
	})
}

// isSetupCode compares in constant time. An empty setup code matches nothing.
func isSetupCode(cfg Config, code string) bool {
	return cfg.SetupCode != "" && subtle.ConstantTimeCompare([]byte(code), []byte(cfg.SetupCode)) == 1
}

func handleInviteCheck(log *slog.Logger, cfg Config, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		n, err := st.CountUsers(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		ok := false
		switch {
		case n == 0:
			ok = isSetupCode(cfg, code)
		case code != "":
			if ok, err = st.InviteValid(r.Context(), auth.HashToken(code)); err != nil {
				serverError(log, w, r, err)
				return
			}
		}
		respond(log, w, r, http.StatusOK, map[string]bool{"valid": ok})
	})
}

func checkEmail(e string) error {
	e = strings.TrimSpace(e)
	a, err := netmail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 || !strings.Contains(e[strings.LastIndex(e, "@"):], ".") {
		return errors.New("enter a valid email address")
	}
	return nil
}

func checkName(n string) error {
	if utf8.RuneCountInString(strings.TrimSpace(n)) > 80 {
		return errors.New("keep the name under 80 characters")
	}
	return nil
}

type signupRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Invite   string `json:"invite"`
}

func (q signupRequest) Valid(context.Context) map[string]string {
	problems := map[string]string{}
	if err := checkEmail(q.Email); err != nil {
		problems["email"] = err.Error()
	}
	if err := checkName(q.Name); err != nil {
		problems["name"] = err.Error()
	}
	if err := auth.CheckPassword(q.Password, q.Email); err != nil {
		problems["password"] = err.Error()
	}
	return problems
}

// handleSignup creates an account and signs it in. The first account needs
// the setup code, which only someone who can read this server's log has;
// that account becomes the admin and takes over the existing watchlist and
// journal. Whether it exists yet is read from the database each time.
func handleSignup(log *slog.Logger, cfg Config, st *store.Store, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := lim.signupIP.Allow(auth.ClientIP(r, cfg.TrustedProxies)); !ok {
			tooMany(log, w, r, "Too many sign-ups from this network.", wait)
			return
		}
		req, ok := validBody[signupRequest](log, w, r)
		if !ok {
			return
		}
		n, err := st.CountUsers(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		p := store.Signup{Email: req.Email, Name: req.Name}
		code := strings.TrimSpace(req.Invite)
		switch {
		case n == 0:
			if !isSetupCode(cfg, code) {
				respondError(log, w, r, http.StatusForbidden, "The first account needs the setup code printed in the server log.")
				return
			}
			p.Bootstrap = true
		case code != "":
			p.InviteHash = auth.HashToken(code)
		case cfg.Signup != "open":
			respondError(log, w, r, http.StatusForbidden, "Sign-up needs an invite code from an admin.")
			return
		}
		if p.PasswordHash, err = auth.HashPassword(req.Password); err != nil {
			serverError(log, w, r, err)
			return
		}
		u, err := st.CreateAccount(r.Context(), p)
		switch {
		case errors.Is(err, store.ErrEmailTaken):
			respondError(log, w, r, http.StatusConflict, "An account with this email already exists. Sign in instead, or reset the password.")
			return
		case errors.Is(err, store.ErrInviteInvalid), errors.Is(err, store.ErrBootstrapUsed):
			respondError(log, w, r, http.StatusForbidden, err.Error())
			return
		case err != nil:
			serverError(log, w, r, err)
			return
		}
		if p.Bootstrap {
			log.Info("first account created; it is the admin and owns the existing watchlist and journal", "id", u.ID)
		}
		if err := startSession(w, r, cfg, st, u, p.PasswordHash); err != nil {
			serverError(log, w, r, err)
			return
		}
		respondMe(log, w, r, st, u)
	})
}

func startSession(w http.ResponseWriter, r *http.Request, cfg Config, st *store.Store, u *auth.User, passwordHash string) error {
	tok, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := st.CreateSession(r.Context(), hash, u.ID, passwordHash, r.UserAgent(), auth.ClientIP(r, cfg.TrustedProxies)); err != nil {
		return err
	}
	if err := st.TouchLogin(r.Context(), u.ID); err != nil {
		return err
	}
	auth.SetSessionCookie(w, tok, cfg.SecureCookie)
	return nil
}

// badLogin doesn't say which of the two was wrong, so the sign-in form can't
// be used to find out who has an account. The server log records the reason.
const badLogin = "That email and password don't match an account. Check the email for typos, and use the eye button to check the password."

// maskEmail keeps enough of an address to recognise it in the log.
func maskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	if at < 1 {
		return "?"
	}
	keep := min(3, at)
	return e[:keep] + strings.Repeat("*", at-keep) + e[at:]
}

func handleLogin(log *slog.Logger, cfg Config, st *store.Store, lim *limits) http.Handler {
	type request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		ip, email := auth.ClientIP(r, cfg.TrustedProxies), store.NormEmail(req.Email)
		// Count the attempt before checking it, so many at once can't slip
		// past the limits together. A right password takes the count back.
		if ok, wait := lim.loginIP.Allow(ip); !ok {
			tooMany(log, w, r, "Too many failed sign-in attempts.", wait)
			return
		}
		if ok, wait := lim.loginEmail.Allow(email); !ok {
			tooMany(log, w, r, "Too many failed sign-in attempts.", wait)
			return
		}
		fail := func(reason string) {
			log.Warn("sign-in failed", "reason", reason, "email", maskEmail(email), "ip", ip)
			respondError(log, w, r, http.StatusUnauthorized, badLogin)
		}
		if len(req.Password) > 4*auth.MaxPassword {
			fail("password too long")
			return
		}
		u, hash, disabled, err := st.Credentials(r.Context(), email)
		if errors.Is(err, store.ErrNotFound) {
			auth.SpendVerifyTime(req.Password)
			fail("no account with this email")
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		if !auth.VerifyPassword(req.Password, hash) {
			fail("wrong password")
			return
		}
		lim.loginIP.Undo(ip)
		lim.loginEmail.Reset(email)
		if disabled {
			respondError(log, w, r, http.StatusForbidden, "This account has been switched off by an admin.")
			return
		}
		err = startSession(w, r, cfg, st, u, hash)
		if errors.Is(err, store.ErrNotFound) { // the password was reset while we checked it
			respondError(log, w, r, http.StatusUnauthorized, badLogin)
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respondMe(log, w, r, st, u)
	})
}

func handleLogout(log *slog.Logger, cfg Config, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tok := auth.SessionToken(r); tok != "" {
			if err := st.DeleteSession(r.Context(), auth.HashToken(tok)); err != nil && !errors.Is(err, store.ErrNotFound) {
				// Don't claim to have signed out while the session still works.
				serverError(log, w, r, err)
				return
			}
		}
		auth.ClearSessionCookie(w, cfg.SecureCookie)
		respondOK(log, w, r)
	})
}

func handleMe(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respondMe(log, w, r, st, user(r))
	})
}

// respondMe sends the user with their profile and what it changes.
func respondMe(log *slog.Logger, w http.ResponseWriter, r *http.Request, st *store.Store, u *auth.User) {
	p, err := st.Profile(r.Context(), u.ID)
	if err != nil {
		serverError(log, w, r, err)
		return
	}
	prefs, err := st.Prefs(r.Context(), u.ID)
	if err != nil {
		serverError(log, w, r, err)
		return
	}
	respond(log, w, r, http.StatusOK, map[string]any{"user": u, "profile": p, "settings": p.Settings(), "prefs": prefs})
}

// handleForgot emails a reset link. The reply is the same whether or not the
// email has an account, so it can't be used to find out who is registered.
func handleForgot(log *slog.Logger, cfg Config, st *store.Store, mailer *mail.Sender, lim *limits, background Background) http.Handler {
	type request struct {
		Email string `json:"email"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := lim.forgotIP.Allow(auth.ClientIP(r, cfg.TrustedProxies)); !ok {
			tooMany(log, w, r, "Too many reset requests from this network.", wait)
			return
		}
		req, ok := body[request](log, w, r)
		if !ok {
			return
		}
		email := store.NormEmail(req.Email)
		if mailer.Enabled() && email != "" {
			if ok, _ := lim.forgotEmail.Allow(email); ok {
				background(func(ctx context.Context) {
					if err := sendResetEmail(ctx, cfg, st, mailer, email); err != nil {
						log.Warn("reset email not sent", "err", err)
					}
				})
			}
		}
		respond(log, w, r, http.StatusOK, map[string]bool{"ok": true, "email": mailer.Enabled()})
	})
}

func sendResetEmail(ctx context.Context, cfg Config, st *store.Store, mailer *mail.Sender, email string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	u, _, disabled, err := st.Credentials(ctx, email)
	if errors.Is(err, store.ErrNotFound) || disabled {
		return nil
	}
	if err != nil {
		return err
	}
	link, err := resetLink(ctx, cfg, st, u.ID, time.Hour)
	if err != nil {
		return err
	}
	return mailer.Send(u.Email, "Reset your Forescored password",
		"Someone (hopefully you) asked to reset the password for your Forescored account.\n\n"+
			"Choose a new password here (the link works once, for one hour):\n"+link+
			"\n\nIf you didn't ask, ignore this email: your password stays the same.")
}

func resetLink(ctx context.Context, cfg Config, st *store.Store, uid int64, ttl time.Duration) (string, error) {
	tok, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	if err := st.CreateReset(ctx, hash, uid, ttl); err != nil {
		return "", err
	}
	return cfg.AppURL + "/reset?token=" + tok, nil
}

type resetRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (q resetRequest) Valid(context.Context) map[string]string {
	if err := auth.CheckPassword(q.Password, ""); err != nil {
		return map[string]string{"password": err.Error()}
	}
	return nil
}

func handleReset(log *slog.Logger, cfg Config, st *store.Store, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := lim.resetIP.Allow(auth.ClientIP(r, cfg.TrustedProxies)); !ok {
			tooMany(log, w, r, "Too many attempts.", wait)
			return
		}
		req, ok := validBody[resetRequest](log, w, r)
		if !ok {
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		_, err = st.UseReset(r.Context(), auth.HashToken(strings.TrimSpace(req.Token)), hash)
		if errors.Is(err, store.ErrResetInvalid) {
			respondError(log, w, r, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}
