// Package authz is the one write check of the core API. A write (any method
// but GET and HEAD) is allowed with either:
//
//   - the bearer token (Authorization: Bearer <core_token>), compared in
//     constant time; this is how scripts and curl write, or
//   - a signed-in browser: a valid, unexpired session cookie AND an
//     Origin header (or, when the browser sent none, the Referer's origin)
//     that is the console's own address. The Origin rule is the CSRF guard
//     for cookie writes: another site can make a browser send the cookie,
//     but not forge the Origin.
//
// The global middleware in package api and the sub-routers (trading,
// portfolio, alerts, workflow) all go through Guard, so the rule lives in one
// place. Sessions are created by POST /api/session (session.go) and stored as
// the SHA-256 of a random 256-bit id, never the id itself.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// CookieName is the default session cookie name. Cookies are scoped by host,
// not port, so apps sharing a host (localhost in development) must each set
// their own with WithCookieName.
const CookieName = "longtail_session"

// SessionTTL is how long a sign-in lasts (operator decision: 7 days). Using a
// session does not extend it.
const SessionTTL = 7 * 24 * time.Hour

// Guard decides whether a write may proceed.
type Guard struct {
	token   string
	store   Store
	origins map[string]bool
	cookie  string
	limit   *limiter
	now     func() time.Time
}

// New builds the guard: the bearer token, the session store and the origins
// the app's console page is served from (for example
// "http://127.0.0.1:8080"). There is no default: a guard with no origins
// refuses every signed-in write, and a bearer write still works. Trailing
// slashes are ignored. OriginsFromEnv reads a comma-separated list.
func New(token string, store Store, origins ...string) *Guard {
	g := &Guard{token: token, store: store, origins: map[string]bool{}, cookie: CookieName, limit: newLimiter(5, time.Minute), now: time.Now}
	for _, o := range origins {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			g.origins[o] = true
		}
	}
	return g
}

// OriginsFromEnv splits the comma-separated origins in the named
// environment variable (the app picks the name, e.g. TARE_CONSOLE_ORIGINS).
func OriginsFromEnv(name string) []string {
	var out []string
	for _, o := range strings.Split(os.Getenv(name), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// Bearer is a guard with no session store: only the bearer token writes.
// Package tests that mount one sub-router use it.
func Bearer(token string) *Guard { return New(token, nil) }

// WithClock replaces the clock (tests).
func (g *Guard) WithClock(now func() time.Time) *Guard { g.now = now; return g }

// WithCookieName sets the session cookie's name (e.g. "tare_session").
func (g *Guard) WithCookieName(name string) *Guard {
	if name != "" {
		g.cookie = name
	}
	return g
}

// Cookie is the session cookie's name.
func (g *Guard) Cookie() string { return g.cookie }

// TokenMatches reports whether got is the configured token, in constant time.
// Both sides are hashed first so the compare does not leak the length either.
// An empty token never matches.
func (g *Guard) TokenMatches(got string) bool {
	if g.token == "" || got == "" {
		return false
	}
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(g.token))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// Configured reports whether a token is set (with none, writes are refused).
func (g *Guard) Configured() bool { return g.token != "" }

// OriginAllowed reports whether the request comes from the console's own
// page: its Origin header, or when that is absent its Referer's origin, is one
// of the allowed origins. A request with neither is not allowed.
func (g *Guard) OriginAllowed(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		ref := r.Header.Get("Referer")
		if ref == "" {
			return false
		}
		u, err := url.Parse(ref)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return false
		}
		o = u.Scheme + "://" + u.Host
	}
	return g.origins[strings.TrimRight(o, "/")]
}

// foreignOrigin reports a request that names an origin (or referer) other
// than the console's. A request naming none is not foreign (curl).
func (g *Guard) foreignOrigin(r *http.Request) bool {
	if r.Header.Get("Origin") == "" && r.Header.Get("Referer") == "" {
		return false
	}
	return !g.OriginAllowed(r)
}

func bearerOf(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// Denial is a refused write: the status and the sentence the client shows.
type Denial struct {
	Code int
	Msg  string
}

// Check applies the write rule to r. A nil result means allowed. A cookie
// write that passes extends the session's last_used_at (never its expiry).
func (g *Guard) Check(r *http.Request) *Denial {
	if !g.Configured() {
		return &Denial{http.StatusServiceUnavailable, "no API token configured; writes are disabled"}
	}
	if g.TokenMatches(bearerOf(r)) {
		return nil
	}
	c, err := r.Cookie(g.cookie)
	if err != nil || c.Value == "" || g.store == nil {
		return &Denial{http.StatusUnauthorized, "not signed in: sign in on the console or send the bearer token"}
	}
	if !g.OriginAllowed(r) {
		return &Denial{http.StatusForbidden, "refused: a signed-in write must come from the console's own page (Origin " + quoteOrNone(r.Header.Get("Origin")) + ")"}
	}
	ok, err := g.store.Touch(r.Context(), HashID(c.Value), g.now())
	if err != nil {
		return &Denial{http.StatusServiceUnavailable, "could not check the sign-in: the database did not answer"}
	}
	if !ok {
		return &Denial{http.StatusUnauthorized, "the sign-in has expired or was signed out; sign in again"}
	}
	return nil
}

func quoteOrNone(s string) string {
	if s == "" {
		return "missing"
	}
	return s
}

type ctxKey struct{}

// allowed marks a request the global middleware already let through, so a
// sub-router behind it does not look the session up a second time. The value
// is the guard itself: a request through a different guard is checked again.
func (g *Guard) allowed(r *http.Request) bool {
	v, _ := r.Context().Value(ctxKey{}).(*Guard)
	return v == g
}

// Passed reports whether this guard's middleware checked r as a write and
// let it through (a bearer or a live session). A proxy uses it to send a
// session-signed write on with the bearer, never a request that skipped the
// check (a read, an OPTIONS or an exempt route).
func (g *Guard) Passed(r *http.Request) bool { return g.allowed(r) }

// exempt are the routes a write check must not cover: signing in (it is how
// a browser gets the right to write) and signing out (it must work with an
// expired session; the handler applies its own Origin rule).
func exempt(r *http.Request) bool {
	return r.URL.Path == "/api/session" && (r.Method == http.MethodPost || r.Method == http.MethodDelete)
}

// Middleware lets reads through and applies Check to every write.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || exempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		if d := g.Check(r); d != nil {
			writeErr(w, d.Code, d.Msg)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, g)))
	})
}

// Wrap guards one write handler (the sub-routers' write()).
func (g *Guard) Wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.allowed(r) {
			if d := g.Check(r); d != nil {
				writeErr(w, d.Code, d.Msg)
				return
			}
		}
		next(w, r)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// limiter counts failed sign-ins in a sliding window. It is global, not per
// address: the core listens on loopback only, so every caller is this machine.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  []time.Time
}

func newLimiter(max int, window time.Duration) *limiter { return &limiter{max: max, window: window} }

func (l *limiter) prune(now time.Time) {
	keep := l.fails[:0]
	for _, t := range l.fails {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	l.fails = keep
}

// blocked reports whether the window is full, and how long until a slot frees.
func (l *limiter) blocked(now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	if len(l.fails) < l.max {
		return false, 0
	}
	return true, l.window - now.Sub(l.fails[0])
}

func (l *limiter) fail(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	l.fails = append(l.fails, now)
}
