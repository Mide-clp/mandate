package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeToken stands in for core_token; it is not a credential.
const fakeToken = "test-token-placeholder"

const console = "http://127.0.0.1:8787"

// memStore is Store in memory, so the rule is tested without a database
// (the PG store has its own test against a throwaway Postgres).
type memStore struct {
	mu     sync.Mutex
	rows   map[string]*memRow
	nonces map[string]*memNonce
}

type memNonce struct {
	n    Nonce
	used bool
}

type memRow struct {
	s  Session
	ua string
}

func newMem() *memStore { return &memStore{rows: map[string]*memRow{}, nonces: map[string]*memNonce{}} }

func (m *memStore) Create(_ context.Context, h []byte, subject string, role Role, ua string, c, e time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[string(h)] = &memRow{s: Session{CreatedAt: c, ExpiresAt: e, LastUsedAt: c, Subject: subject, Role: role}, ua: ua}
	return nil
}

func (m *memStore) Get(_ context.Context, h []byte, now time.Time) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[string(h)]
	if r == nil || !r.s.ExpiresAt.After(now) {
		return nil, nil
	}
	s := r.s
	return &s, nil
}

func (m *memStore) Touch(_ context.Context, h []byte, now time.Time) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[string(h)]
	if r == nil || !r.s.ExpiresAt.After(now) {
		return nil, nil
	}
	r.s.LastUsedAt = now
	s := r.s
	return &s, nil
}

func (m *memStore) DeleteSubject(_ context.Context, subject string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k, r := range m.rows {
		if r.s.Subject == subject {
			delete(m.rows, k)
			n++
		}
	}
	return n, nil
}

func (m *memStore) PutNonce(_ context.Context, n Nonce) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nonces[string(n.Hash)] = &memNonce{n: n}
	return nil
}

func (m *memStore) UseNonce(_ context.Context, n Nonce, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.nonces[string(n.Hash)]
	if r == nil || r.used || r.n.Address != n.Address || !r.n.IssuedAt.Equal(n.IssuedAt) ||
		!r.n.ExpiresAt.Equal(n.ExpiresAt) || !r.n.ExpiresAt.After(now) {
		return false, nil
	}
	r.used = true
	return true, nil
}

func (m *memStore) DeleteNonces(_ context.Context, address string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k, r := range m.nonces {
		if r.n.Address == address {
			delete(m.nonces, k)
			n++
		}
	}
	return n, nil
}

func (m *memStore) PruneNonces(_ context.Context, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k, r := range m.nonces {
		if !r.n.ExpiresAt.After(now) {
			delete(m.nonces, k)
			n++
		}
	}
	return n, nil
}

func (m *memStore) Delete(_ context.Context, h []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rows, string(h))
	return nil
}

func (m *memStore) Prune(_ context.Context, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k, r := range m.rows {
		if !r.s.ExpiresAt.After(now) {
			delete(m.rows, k)
			n++
		}
	}
	return n, nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// rig is a guard over memStore behind the middleware, with one write route
// (a sub-router style Wrap as well) and the session routes.
type rig struct {
	g     *Guard
	store *memStore
	clk   *clock
	h     http.Handler
	wrote int
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{store: newMem(), clk: &clock{t: time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)}}
	r.g = New(fakeToken, r.store, console, "http://localhost:8787/").WithClock(r.clk.now)
	mux := http.NewServeMux()
	r.g.RegisterRoutes(mux)
	mux.HandleFunc("POST /api/thing", r.g.Wrap(func(w http.ResponseWriter, _ *http.Request) { r.wrote++; w.WriteHeader(http.StatusNoContent) }))
	mux.HandleFunc("GET /api/thing", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.h = r.g.Middleware(mux)
	return r
}

func (r *rig) do(method, path string, body any, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	return w
}

func sessionCookieOf(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == CookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", CookieName, w.Header())
	return nil
}

func (r *rig) signIn(t *testing.T) *http.Cookie {
	t.Helper()
	w := r.do("POST", "/api/session", map[string]string{"token": fakeToken}, map[string]string{"Origin": console})
	if w.Code != http.StatusOK {
		t.Fatalf("sign in: %d %s", w.Code, w.Body)
	}
	return sessionCookieOf(t, w)
}

func TestSignInRightSetsAStrictHttpOnlyCookieForSevenDays(t *testing.T) {
	r := newRig(t)
	w := r.do("POST", "/api/session", map[string]string{"token": fakeToken}, map[string]string{"Origin": console, "User-Agent": "test-agent"})
	if w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	c := sessionCookieOf(t, w)
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 7*24*3600 || c.Secure {
		t.Fatalf("cookie flags: %+v", c)
	}
	if len(c.Value) < 43 { // 32 random bytes, base64url
		t.Fatalf("session id too short: %d chars", len(c.Value))
	}
	raw := w.Header().Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "SameSite=Strict", "Path=/", "Max-Age=604800"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("Set-Cookie %q lacks %s", raw, want)
		}
	}
	// Only the hash is stored, never the id.
	if len(r.store.rows) != 1 {
		t.Fatalf("rows: %d", len(r.store.rows))
	}
	for k, row := range r.store.rows {
		if k == c.Value || k != string(HashID(c.Value)) {
			t.Fatal("the store must key on the SHA-256 of the id")
		}
		if !row.s.ExpiresAt.Equal(r.clk.t.Add(SessionTTL)) || row.ua != "test-agent" {
			t.Fatalf("row: %+v", row)
		}
	}
	if strings.Contains(w.Body.String(), fakeToken) || strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("the reply must not echo the token or the session id")
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out["signed_in"] != true || out["expires_at"] != "2026-10-18T09:00:00Z" {
		t.Fatalf("body: %v", out)
	}
	// GET says signed in, until when.
	g := r.do("GET", "/api/session", nil, nil, c)
	_ = json.Unmarshal(g.Body.Bytes(), &out)
	if out["signed_in"] != true || out["expires_at"] != "2026-10-18T09:00:00Z" {
		t.Fatalf("GET: %v", out)
	}
}

func TestSignInWrongIsRefusedAndSetsNoCookie(t *testing.T) {
	r := newRig(t)
	for _, tok := range []string{"wrong", "", fakeToken + "x"} {
		w := r.do("POST", "/api/session", map[string]string{"token": tok}, map[string]string{"Origin": console})
		if w.Code != http.StatusUnauthorized || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%q: %d %v", tok, w.Code, w.Result().Cookies())
		}
		if !strings.Contains(w.Body.String(), "That token was not right") {
			t.Fatalf("body: %s", w.Body)
		}
	}
	if len(r.store.rows) != 0 {
		t.Fatal("a wrong token must not create a session")
	}
	w := r.do("GET", "/api/session", nil, nil)
	if !strings.Contains(w.Body.String(), `"signed_in":false`) {
		t.Fatalf("GET: %s", w.Body)
	}
}

func TestSignInRateLimitsFailures(t *testing.T) {
	r := newRig(t)
	for i := 0; i < 5; i++ {
		if w := r.do("POST", "/api/session", map[string]string{"token": "wrong"}, nil); w.Code != http.StatusUnauthorized {
			t.Fatalf("try %d: %d", i, w.Code)
		}
	}
	// The sixth inside the minute is refused before the token is looked at,
	// even when it is right.
	w := r.do("POST", "/api/session", map[string]string{"token": fakeToken}, nil)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d %v", w.Code, w.Header())
	}
	r.clk.t = r.clk.t.Add(61 * time.Second)
	if w := r.do("POST", "/api/session", map[string]string{"token": fakeToken}, nil); w.Code != http.StatusOK {
		t.Fatalf("after the window: %d", w.Code)
	}
}

func TestCookieWriteNeedsTheConsoleOrigin(t *testing.T) {
	r := newRig(t)
	c := r.signIn(t)
	cases := []struct {
		name string
		hdr  map[string]string
		want int
	}{
		{"console origin", map[string]string{"Origin": console}, http.StatusNoContent},
		{"localhost spelling", map[string]string{"Origin": "http://localhost:8787"}, http.StatusNoContent},
		{"referer when no origin", map[string]string{"Referer": console + "/tune"}, http.StatusNoContent},
		{"foreign origin", map[string]string{"Origin": "http://evil.example"}, http.StatusForbidden},
		{"other port", map[string]string{"Origin": "http://127.0.0.1:9999"}, http.StatusForbidden},
		{"foreign referer", map[string]string{"Referer": "http://evil.example/x"}, http.StatusForbidden},
		{"no origin and no referer", nil, http.StatusForbidden},
		{"null origin", map[string]string{"Origin": "null"}, http.StatusForbidden},
	}
	for _, tc := range cases {
		before := r.wrote
		w := r.do("POST", "/api/thing", nil, tc.hdr, c)
		if w.Code != tc.want {
			t.Fatalf("%s: got %d %s", tc.name, w.Code, w.Body)
		}
		if (tc.want == http.StatusNoContent) != (r.wrote == before+1) {
			t.Fatalf("%s: handler ran %d times", tc.name, r.wrote-before)
		}
	}
}

func TestCookieWriteTouchesButDoesNotExtend(t *testing.T) {
	r := newRig(t)
	c := r.signIn(t)
	start := r.clk.t
	r.clk.t = start.Add(3 * 24 * time.Hour)
	if w := r.do("POST", "/api/thing", nil, map[string]string{"Origin": console}, c); w.Code != http.StatusNoContent {
		t.Fatalf("got %d", w.Code)
	}
	row := r.store.rows[string(HashID(c.Value))]
	if !row.s.LastUsedAt.Equal(r.clk.t) || !row.s.ExpiresAt.Equal(start.Add(SessionTTL)) {
		t.Fatalf("row after a write: %+v", row.s)
	}
}

func TestExpiredSessionIsRefusedAndPruned(t *testing.T) {
	r := newRig(t)
	c := r.signIn(t)
	r.clk.t = r.clk.t.Add(SessionTTL + time.Second)
	w := r.do("POST", "/api/thing", nil, map[string]string{"Origin": console}, c)
	if w.Code != http.StatusUnauthorized || r.wrote != 0 {
		t.Fatalf("expired: %d", w.Code)
	}
	if g := r.do("GET", "/api/session", nil, nil, c); !strings.Contains(g.Body.String(), `"signed_in":false`) {
		t.Fatalf("GET: %s", g.Body)
	}
	if n, _ := r.store.Prune(context.Background(), r.clk.t); n != 1 {
		t.Fatalf("pruned %d", n)
	}
}

func TestSignOutDeletesTheSessionAndClearsTheCookie(t *testing.T) {
	r := newRig(t)
	c := r.signIn(t)
	if w := r.do("DELETE", "/api/session", nil, map[string]string{"Origin": "http://evil.example"}, c); w.Code != http.StatusForbidden {
		t.Fatalf("foreign sign out: %d", w.Code)
	}
	w := r.do("DELETE", "/api/session", nil, map[string]string{"Origin": console}, c)
	if w.Code != http.StatusOK || len(r.store.rows) != 0 {
		t.Fatalf("sign out: %d rows %d", w.Code, len(r.store.rows))
	}
	gone := sessionCookieOf(t, w)
	if gone.MaxAge >= 0 || gone.Value != "" || !gone.HttpOnly {
		t.Fatalf("clearing cookie: %+v", gone)
	}
	if w := r.do("POST", "/api/thing", nil, map[string]string{"Origin": console}, c); w.Code != http.StatusUnauthorized {
		t.Fatalf("write after sign out: %d", w.Code)
	}
}

func TestBearerStillWritesForCurl(t *testing.T) {
	r := newRig(t)
	if w := r.do("POST", "/api/thing", nil, map[string]string{"Authorization": "Bearer " + fakeToken}); w.Code != http.StatusNoContent {
		t.Fatalf("bearer: %d", w.Code)
	}
	for _, h := range []string{"", "Bearer ", "Bearer wrong", "Basic " + fakeToken, fakeToken} {
		if w := r.do("POST", "/api/thing", nil, map[string]string{"Authorization": h}); w.Code != http.StatusUnauthorized {
			t.Fatalf("%q: %d", h, w.Code)
		}
	}
	if r.wrote != 1 {
		t.Fatalf("wrote %d", r.wrote)
	}
	// Reads stay open.
	if w := r.do("GET", "/api/thing", nil, nil); w.Code != http.StatusOK {
		t.Fatalf("read: %d", w.Code)
	}
}

func TestNoTokenConfiguredRefusesEveryWrite(t *testing.T) {
	g := New("", newMem())
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	req := httptest.NewRequest("POST", "/api/thing", nil)
	req.Header.Set("Authorization", "Bearer ")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", w.Code)
	}
	if g.TokenMatches("") {
		t.Fatal("an empty token must never match")
	}
}

// Every write check in the core goes through this package: no handler
// compares the bearer itself any more (the audit found three copies with a
// plain, not constant-time, compare). Since P1a this package is the
// platform's, so the walk covers the research core and the platform module.
func TestNoHandRolledTokenCompares(t *testing.T) {
	// The platform's own Go tree; each app runs noHandRolled's rule on its own.
	noHandRolled(t, filepath.Join("..", ".."))
}

func noHandRolled(t *testing.T, root string) {
	t.Helper()
	bad := regexp.MustCompile(`(!=|==)\s*(a|s|api|srv)?\.?token\b|\btoken\s*(!=|==)|TrimPrefix\([^)]*"Authorization"`)
	var hits []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if bad.MatchString(line) && !strings.Contains(line, `token == ""`) && !strings.Contains(line, `token != ""`) {
				hits = append(hits, p+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("hand-rolled token compares (use authz.Guard):\n%s", strings.Join(hits, "\n"))
	}
}
