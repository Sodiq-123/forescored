package api

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// csrfHeader must accompany every state-changing API call. Browsers only let
// a page set a custom header on requests to its own site (anything else
// needs a CORS preflight, which this server never grants), so a hostile page
// can't submit a request using a signed-in person's cookie.
const (
	csrfHeader = "X-Requested-With"
	csrfValue  = "market-oracle"
)

func requireCSRFHeader(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if !reads && r.Header.Get(csrfHeader) != csrfValue {
			respondError(log, w, r, http.StatusForbidden, "missing "+csrfHeader+" header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin") // reset and invite links carry tokens
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// logRequests logs API calls, except the ones the UI polls. Only the path is
// logged: query strings can carry invite codes.
func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/scan/progress" && r.URL.Path != "/api/status" {
			log.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.code, "ms", time.Since(start).Milliseconds())
		}
	})
}

// statusWriter remembers the response code for the request log.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// newSignedIn returns middleware that requires a valid session and puts its
// user on the request context.
func newSignedIn(log *slog.Logger, st *store.Store, secureCookie bool) func(h http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := auth.SessionToken(r)
			if tok == "" {
				respondError(log, w, r, http.StatusUnauthorized, "please sign in")
				return
			}
			u, extended, err := st.SessionUser(r.Context(), auth.HashToken(tok))
			if errors.Is(err, store.ErrNotFound) {
				auth.ClearSessionCookie(w, secureCookie)
				respondError(log, w, r, http.StatusUnauthorized, "your session has ended; please sign in again")
				return
			}
			if err != nil {
				serverError(log, w, r, err)
				return
			}
			if extended {
				auth.SetSessionCookie(w, tok, secureCookie)
			}
			h.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), u)))
		})
	}
}

// newAdminOnly returns middleware for routes only admins may use. It goes
// inside signedIn.
func newAdminOnly(log *slog.Logger) func(h http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !user(r).Admin() {
				respondError(log, w, r, http.StatusForbidden, "only an admin can do this")
				return
			}
			h.ServeHTTP(w, r)
		})
	}
}

// user is the signed-in person; only routes behind signedIn have one.
func user(r *http.Request) *auth.User { return auth.UserFrom(r.Context()) }
func uid(r *http.Request) int64       { return user(r).ID }

// limits are the rate limits. They are kept in memory: a restart clears
// them, and each server process counts separately.
type limits struct {
	loginIP, loginEmail   *auth.Limiter // failed sign-ins per address and per account
	password              *auth.Limiter // wrong current passwords per signed-in person
	signupIP, resetIP     *auth.Limiter
	forgotIP, forgotEmail *auth.Limiter
	askIP                 *auth.Limiter // requests for an invite
	publicIP              *auth.Limiter // reads of the public track record
	heavy                 *auth.Limiter // analyses per member
}

func newLimits() *limits {
	return &limits{
		loginIP:     auth.NewLimiter(30, 15*time.Minute),
		loginEmail:  auth.NewLimiter(8, 15*time.Minute),
		password:    auth.NewLimiter(8, 15*time.Minute),
		signupIP:    auth.NewLimiter(10, time.Hour),
		resetIP:     auth.NewLimiter(20, time.Hour),
		forgotIP:    auth.NewLimiter(10, time.Hour),
		forgotEmail: auth.NewLimiter(3, time.Hour),
		askIP:       auth.NewLimiter(10, time.Hour),
		publicIP:    auth.NewLimiter(60, time.Minute),
		heavy:       auth.NewLimiter(40, 10*time.Minute),
	}
}

// allowHeavy counts one costly analysis against a member's limit, replying
// 429 and returning false when it is used up.
func allowHeavy(log *slog.Logger, w http.ResponseWriter, r *http.Request, lim *limits) bool {
	if user(r).Admin() {
		return true
	}
	if ok, wait := lim.heavy.Allow(fmt.Sprint(uid(r))); !ok {
		tooMany(log, w, r, "You've started a lot of analyses in a short time.", wait)
		return false
	}
	return true
}

func tooMany(log *slog.Logger, w http.ResponseWriter, r *http.Request, msg string, wait time.Duration) {
	mins := int(math.Ceil(wait.Minutes()))
	w.Header().Set("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
	respondError(log, w, r, http.StatusTooManyRequests, fmt.Sprintf("%s Try again in %d minute%s.", msg, mins, plural(mins)))
}
