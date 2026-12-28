package auth

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// User is the signed-in person on a request.
type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"` // admin | member
	CreatedAt time.Time `json:"createdAt"`
}

const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

func (u *User) Admin() bool { return u != nil && u.Role == RoleAdmin }

type ctxKey struct{}

func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom returns the signed-in user, or nil.
func UserFrom(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// ------------------------------------------------------------------ cookies

const (
	CookieName = "mo_session"
	SessionTTL = 30 * 24 * time.Hour
)

// SetSessionCookie stores the session token in an HttpOnly cookie that
// scripts can't read and other sites' pages don't send.
func SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", MaxAge: int(SessionTTL.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
}

func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
}

func SessionToken(r *http.Request) string {
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value
	}
	return ""
}

// ClientIP is the caller's address, given how many of our own reverse proxies
// sit in front of the server. Each proxy adds the address it was called from
// to the end of X-Forwarded-For, so with n proxies the caller is the nth entry
// from the right. Anything further left came from the caller and may be made
// up. With no proxies, or when that entry is missing or isn't an address, it
// is the address of the connection itself.
func ClientIP(r *http.Request, proxies int) string {
	if proxies > 0 {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if len(hops) >= proxies {
			if ip, ok := parseIP(hops[len(hops)-proxies]); ok {
				return ip
			}
		}
	}
	if ip, ok := parseIP(r.RemoteAddr); ok {
		return ip
	}
	return r.RemoteAddr
}

// parseIP reads an address with or without a port, and writes it one way, so
// the same caller always gets the same rate limit.
func parseIP(s string) (string, bool) {
	s = strings.TrimSpace(s)
	a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"))
	if err != nil {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			return "", false
		}
		a = ap.Addr()
	}
	return a.Unmap().WithZone("").String(), true
}

// ------------------------------------------------------------------ limiter

// Limiter allows at most Max events per key in a sliding Window (per
// process, which is enough for one server).
type Limiter struct {
	Max    int
	Window time.Duration

	mu    sync.Mutex
	hits  map[string][]time.Time
	sweep time.Time // when to next drop keys with no recent events
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{Max: max, Window: window, hits: map[string][]time.Time{}}
}

func (l *Limiter) recent(key string, now time.Time) []time.Time {
	h := l.hits[key]
	i := 0
	for i < len(h) && now.Sub(h[i]) >= l.Window {
		i++
	}
	h = h[i:]
	if len(h) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = h
	}
	return h
}

// Blocked reports whether key has used up its allowance, and for how long.
func (l *Limiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.blocked(key, time.Now())
}

func (l *Limiter) blocked(key string, now time.Time) (bool, time.Duration) {
	h := l.recent(key, now)
	if len(h) < l.Max {
		return false, 0
	}
	return true, l.Window - now.Sub(h[0])
}

// Add records one event for key.
func (l *Limiter) Add(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.add(key, time.Now())
}

func (l *Limiter) add(key string, now time.Time) {
	if !now.Before(l.sweep) { // once per window, so the map can't grow for ever
		for k := range l.hits {
			l.recent(k, now)
		}
		l.sweep = now.Add(l.Window)
	}
	l.hits[key] = append(l.recent(key, now), now)
}

// Allow records an event and reports whether it was within the allowance.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if b, wait := l.blocked(key, now); b {
		return false, wait
	}
	l.add(key, now)
	return true, 0
}

// Undo takes back one event that Allow recorded, for an attempt that turned
// out not to count.
func (l *Limiter) Undo(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.recent(key, time.Now()); len(h) > 0 {
		l.hits[key] = h[:len(h)-1]
	}
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
