// Package authz holds the write check of the core API.
// A write is any method other than GET and HEAD.
// A write is allowed with one of these:
//
//   - The bearer token (Authorization: Bearer <core_token>).
//     The check compares it in constant time. Scripts and curl write this way.
//   - A signed-in browser. It must send a valid session cookie that has not expired.
//     It must also send an Origin header that is the app's own address.
//     If the browser sends no Origin, the check uses the origin of the Referer.
//     The Origin rule is the CSRF guard for cookie writes.
//     A different site can make a browser send the cookie, but it cannot change the Origin.
//
// The global middleware in package api and all sub-routers use Guard.
// Thus the rule is in one place.
// POST /api/session makes a session from the operator token (session.go).
// POST /auth/verify makes a session from a signed wallet message (wallet.go).
// The store keeps the SHA-256 of a random 256-bit id, never the id.
// Identity (identity.go) tells who sent a request: the operator (admin) or a wallet (user).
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

// CookieName is the default name of the session cookie.
// The scope of a cookie is the host, not the port.
// Thus apps on the same host (for example localhost) must each set a name with WithCookieName.
const CookieName = "longtail_session"

// SessionTTL is the life of a sign-in (7 days).
// Use of a session does not make it longer.
const SessionTTL = 7 * 24 * time.Hour

// Guard decides if a write can continue.
type Guard struct {
	token   string
	store   Store
	origins map[string]bool
	cookie  string
	limit   *limiter
	now     func() time.Time
	secure  bool        // always mark the cookie Secure (WithSecureCookies)
	wallet  *WalletAuth // set by NewWalletAuth when wallet sign-in is on
}

// New makes the guard from the bearer token, the session store and the origins of the app page.
// An example origin is "http://127.0.0.1:8080".
// There is no default origin.
// A guard with no origins refuses all signed-in writes. Bearer writes continue to work.
// The guard ignores a trailing slash.
// OriginsFromEnv reads a comma-separated list.
func New(token string, store Store, origins ...string) *Guard {
	g := &Guard{token: token, store: store, origins: map[string]bool{}, cookie: CookieName, limit: newLimiter(5, time.Minute), now: time.Now}
	for _, o := range origins {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			g.origins[o] = true
		}
	}
	return g
}

// OriginsFromEnv splits the comma-separated origins in the named environment variable.
// The app sets the name, for example TARE_CONSOLE_ORIGINS.
func OriginsFromEnv(name string) []string {
	var out []string
	for _, o := range strings.Split(os.Getenv(name), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// Bearer is a guard with no session store. Only the bearer token can write.
// Package tests that mount one sub-router use it.
func Bearer(token string) *Guard { return New(token, nil) }

// WithClock replaces the clock. Tests use it.
func (g *Guard) WithClock(now func() time.Time) *Guard { g.now = now; return g }

// WithCookieName sets the name of the session cookie, for example "tare_session".
func (g *Guard) WithCookieName(name string) *Guard {
	if name != "" {
		g.cookie = name
	}
	return g
}

// WithSecureCookies sets Secure on the session cookie in each response.
// Use it for an app on https behind a proxy that ends TLS.
// Behind such a proxy, the request looks like plain http.
// Without this option, the cookie is Secure only for a request that came over TLS.
func (g *Guard) WithSecureCookies(on bool) *Guard { g.secure = on; return g }

// Cookie is the name of the session cookie.
func (g *Guard) Cookie() string { return g.cookie }

// TokenMatches reports if got is the configured token. It compares in constant time.
// It hashes the two values first, so the compare does not show the length.
// An empty token never matches.
func (g *Guard) TokenMatches(got string) bool {
	if g.token == "" || got == "" {
		return false
	}
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(g.token))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// Configured reports if a token is set.
// Without a token, the bearer and the token sign-in are off.
// Then the guard refuses writes, unless wallet sign-in is on.
func (g *Guard) Configured() bool { return g.token != "" }

// OriginAllowed reports if the request comes from the app's own page.
// The Origin header must be one of the allowed origins.
// If there is no Origin header, the check uses the origin of the Referer.
// A request with neither header is not allowed.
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

// foreignOrigin reports a request with an origin or referer that is not the app's.
// A request with neither, for example from curl, is not foreign.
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

// Denial is a refused write: the status and the sentence that the client shows.
type Denial struct {
	Code int
	Msg  string
}

// Check applies the write rule to r. A nil result means that the write is allowed.
// A cookie write that passes updates last_used_at of the session.
// It never changes the expiry.
func (g *Guard) Check(r *http.Request) *Denial {
	_, d := g.check(r)
	return d
}

// check is Check, but it also returns the identity that passed.
func (g *Guard) check(r *http.Request) (Identity, *Denial) {
	if !g.Configured() && g.wallet == nil {
		return Identity{}, &Denial{http.StatusServiceUnavailable, "no API token configured; writes are disabled"}
	}
	if g.TokenMatches(bearerOf(r)) {
		return Identity{Role: RoleAdmin, Bearer: true}, nil
	}
	c, err := r.Cookie(g.cookie)
	if err != nil || c.Value == "" || g.store == nil {
		return Identity{}, &Denial{http.StatusUnauthorized, "not signed in: sign in on the console or send the bearer token"}
	}
	if !g.OriginAllowed(r) {
		return Identity{}, &Denial{http.StatusForbidden, "refused: a signed-in write must come from the app's own page (Origin " + quoteOrNone(r.Header.Get("Origin")) + ")"}
	}
	s, err := g.store.Touch(r.Context(), HashID(c.Value), g.now())
	if err != nil {
		return Identity{}, &Denial{http.StatusServiceUnavailable, "could not check the sign-in: the database did not answer"}
	}
	if s == nil {
		return Identity{}, &Denial{http.StatusUnauthorized, "the sign-in has expired or was signed out; sign in again"}
	}
	return g.identityOf(s), nil
}

func quoteOrNone(s string) string {
	if s == "" {
		return "missing"
	}
	return s
}

type ctxKey struct{}

// passed is the value that the write middleware puts in the context.
// It holds the guard that let the request through, and the identity of the sender.
type passed struct {
	g  *Guard
	id Identity
}

// allowed marks a request that the global middleware already let through.
// Thus a sub-router behind it does not read the session a second time.
// A different guard checks the request again.
func (g *Guard) allowed(r *http.Request) bool {
	v, ok := r.Context().Value(ctxKey{}).(passed)
	return ok && v.g == g
}

// Passed reports if the middleware of this guard checked r as a write and let it through as admin.
// Admin is the bearer or the operator's session.
// A proxy uses Passed before it sends a session write on with the bearer.
// Passed is false for a request that did not get the check: a read, an OPTIONS or an exempt route.
// Passed is false for a wallet user's write.
// Otherwise, each signed-in user can use the operator's token.
func (g *Guard) Passed(r *http.Request) bool {
	v, ok := r.Context().Value(ctxKey{}).(passed)
	return ok && v.g == g && v.id.IsAdmin()
}

// exempt are the routes that the write check must not cover.
// Sign-in is exempt, because a browser gets the right to write through it.
// Sign-out is exempt, because it must work with an expired session.
// Each of these routes applies its own Origin rule.
func exempt(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/session":
		return r.Method == http.MethodPost || r.Method == http.MethodDelete
	case PathNonce, PathVerify, PathSignOut:
		return r.Method == http.MethodPost
	}
	return false
}

// Middleware lets reads through and applies Check to each write.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || exempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		id, d := g.check(r)
		if d != nil {
			writeErr(w, d.Code, d.Msg)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, passed{g: g, id: id})
		next.ServeHTTP(w, r.WithContext(WithIdentity(ctx, id)))
	})
}

// Wrap guards one write handler, for example write() in a sub-router.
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

// writeErrCode is writeErr with a machine code next to the sentence: {"error": "...", "code": "expired"}.
// Thus a client can act on the reason without a match on words.
func writeErrCode(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// limiter counts events in a sliding window.
// The events are failed token sign-ins, wallet nonces and wallet verifies.
// The token sign-in uses one global limiter, because the core listens only on loopback.
// Wallet sign-in uses keyed limiters: one window for each IP and one for each address.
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

// blocked reports if the window is full, and the time until a slot is free.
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

// hit counts one event, unless the window is full.
// It reports if it allowed the event. If not, it returns the time until a slot is free.
func (l *limiter) hit(now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	if len(l.fails) >= l.max {
		return false, l.window - now.Sub(l.fails[0])
	}
	l.fails = append(l.fails, now)
	return true, 0
}

// keyed is one limiter for each key, an IP or a wallet address.
// One time in each window, it removes keys with an empty window.
// Thus the map does not grow with each new address.
type keyed struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	m      map[string]*limiter
	swept  time.Time
}

func newKeyed(max int, window time.Duration) *keyed {
	return &keyed{max: max, window: window, m: map[string]*limiter{}}
}

func (k *keyed) hit(key string, now time.Time) (bool, time.Duration) {
	k.mu.Lock()
	if now.Sub(k.swept) >= k.window {
		for key, l := range k.m {
			l.mu.Lock()
			l.prune(now)
			empty := len(l.fails) == 0
			l.mu.Unlock()
			if empty {
				delete(k.m, key)
			}
		}
		k.swept = now
	}
	l := k.m[key]
	if l == nil {
		l = newLimiter(k.max, k.window)
		k.m[key] = l
	}
	k.mu.Unlock()
	return l.hit(now)
}
