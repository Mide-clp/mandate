package auth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

const appDomain = "app.example"
const appOrigin = "https://app.example"

// testKey is a wallet in memory for one test.
// addr is its base58 public key, which is the form of a Solana address.
type testKey struct {
	priv ed25519.PrivateKey
	addr string
}

func newKey(t *testing.T) testKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{priv: priv, addr: wallet.Base58Encode(pub)}
}

func (k testKey) sign(msg string) string {
	return wallet.Base58Encode(ed25519.Sign(k.priv, []byte(msg)))
}

// wrig is a guard with wallet sign-in on memStore, behind the write middleware.
// It has a user route, an admin route and a plain write route.
type wrig struct {
	g     *Guard
	w     *WalletAuth
	store *memStore
	clk   *clock
	h     http.Handler
	admin testKey
}

func newWalletRig(t *testing.T, token string) *wrig {
	t.Helper()
	r := &wrig{store: newMem(), clk: &clock{t: time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)}, admin: newKey(t)}
	r.g = New(token, r.store, appOrigin).WithClock(r.clk.now)
	w, err := NewWalletAuth(r.g, WalletConfig{Domain: appDomain, Name: "Example App"})
	if err != nil {
		t.Fatal(err)
	}
	r.w = w
	mux := http.NewServeMux()
	r.g.RegisterRoutes(mux)
	w.RegisterRoutes(mux)
	whoami := func(rw http.ResponseWriter, req *http.Request) {
		id, _ := IdentityFrom(req.Context())
		writeJSON(rw, http.StatusOK, map[string]any{"subject": id.Subject, "role": id.Role})
	}
	mux.Handle("GET /me", r.g.RequireUser(http.HandlerFunc(whoami)))
	mux.Handle("POST /me/things", r.g.RequireUser(http.HandlerFunc(whoami)))
	mux.Handle("GET /admin", r.g.RequireAdmin(http.HandlerFunc(whoami)))
	mux.HandleFunc("POST /api/thing", r.g.Wrap(func(rw http.ResponseWriter, req *http.Request) {
		if r.g.Passed(req) {
			rw.Header().Set("X-Passed", "admin")
		}
		rw.WriteHeader(http.StatusNoContent)
	}))
	r.h = r.g.Middleware(mux)
	return r
}

type reqOpt func(*http.Request)

func origin(o string) reqOpt           { return func(r *http.Request) { r.Header.Set("Origin", o) } }
func fromIP(ip string) reqOpt          { return func(r *http.Request) { r.RemoteAddr = ip + ":40000" } }
func withCookie(c *http.Cookie) reqOpt { return func(r *http.Request) { r.AddCookie(c) } }
func bearer(tok string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}
func overTLS() reqOpt { return func(r *http.Request) { r.TLS = &tls.ConnectionState{} } }

func (r *wrig) do(method, path string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	for _, o := range opts {
		o(req)
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	return w
}

func (r *wrig) nonce(t *testing.T, addr string, opts ...reqOpt) nonceOut {
	t.Helper()
	w := r.do("POST", PathNonce, map[string]string{"address": addr}, append([]reqOpt{origin(appOrigin)}, opts...)...)
	if w.Code != http.StatusOK {
		t.Fatalf("nonce: %d %s", w.Code, w.Body)
	}
	var out nonceOut
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (r *wrig) verify(addr, msg, sig string, opts ...reqOpt) *httptest.ResponseRecorder {
	return r.do("POST", PathVerify, map[string]string{"address": addr, "message": msg, "signature": sig}, append([]reqOpt{origin(appOrigin)}, opts...)...)
}

// signIn runs the full flow for k and returns the session cookie.
func (r *wrig) signIn(t *testing.T, k testKey) *http.Cookie {
	t.Helper()
	n := r.nonce(t, k.addr)
	w := r.verify(k.addr, n.Message, k.sign(n.Message))
	if w.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", w.Code, w.Body)
	}
	return sessionCookieOf(t, w)
}

func errOf(w *httptest.ResponseRecorder) string {
	var out struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Error
}

func codeOf(w *httptest.ResponseRecorder) string {
	var out struct{ Code string }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Code
}

func TestMessageFormat(t *testing.T) {
	issued := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	m := SignIn{Domain: "app.example", Address: "ADDRESS", Statement: "Sign in to Example App. This is not a transaction and costs nothing.",
		URI: "https://app.example", Nonce: "00112233445566778899aabbccddeeff", IssuedAt: issued, ExpiresAt: issued.Add(5 * time.Minute)}
	want := "app.example wants you to sign in with your Solana account:\n" +
		"ADDRESS\n" +
		"\n" +
		"Sign in to Example App. This is not a transaction and costs nothing.\n" +
		"\n" +
		"URI: https://app.example\n" +
		"Version: 1\n" +
		"Nonce: 00112233445566778899aabbccddeeff\n" +
		"Issued At: 2026-10-11T09:00:00Z\n" +
		"Expiration Time: 2026-10-11T09:05:00Z"
	if got := m.Message(); got != want {
		t.Fatalf("message:\n%s\nwant:\n%s", got, want)
	}
	back, err := ParseSignIn(want)
	if err != nil || back.Message() != want || back.Domain != "app.example" || back.Nonce != m.Nonce || !back.ExpiresAt.Equal(m.ExpiresAt) {
		t.Fatalf("parse: %+v %v", back, err)
	}
	for _, bad := range []string{"", want + "\n", strings.Replace(want, "Version: 1", "Version: 2", 1), strings.Replace(want, " wants you", " asks you", 1)} {
		if _, err := ParseSignIn(bad); err == nil {
			t.Fatalf("parsed %q", bad)
		}
	}
}

func TestWalletSignInHappyPath(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	for _, want := range []string{appDomain + " wants you to sign in", k.addr, "Sign in to Example App.", "Nonce: " + n.Nonce, "Issued At: 2026-10-11T09:00:00Z", "Expiration Time: 2026-10-11T09:05:00Z"} {
		if !strings.Contains(n.Message, want) {
			t.Fatalf("message lacks %q:\n%s", want, n.Message)
		}
	}
	if len(n.Nonce) != 32 || !n.ExpiresAt.Equal(r.clk.t.Add(NonceTTL)) {
		t.Fatalf("nonce %q expires %v", n.Nonce, n.ExpiresAt)
	}
	// The store keeps only the hash of the nonce.
	if len(r.store.nonces) != 1 || r.store.nonces[string(nonceHash(n.Nonce))] == nil || r.store.nonces[n.Nonce] != nil {
		t.Fatal("the store must key nonces on their SHA-256")
	}

	w := r.verify(k.addr, n.Message, k.sign(n.Message))
	if w.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", w.Code, w.Body)
	}
	c := sessionCookieOf(t, w)
	if strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("the reply must not echo the session id")
	}
	var out sessionOut
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if !out.SignedIn || out.Subject != k.addr || out.Role != RoleUser {
		t.Fatalf("reply: %s", w.Body)
	}
	row := r.store.rows[string(HashID(c.Value))]
	if row == nil || row.s.Subject != k.addr || row.s.Role != RoleUser || r.store.rows[c.Value] != nil {
		t.Fatalf("stored session: %+v", row)
	}
	if !r.store.nonces[string(nonceHash(n.Nonce))].used {
		t.Fatal("the nonce must be spent")
	}
	if g := r.do("GET", PathSession, nil, withCookie(c)); !strings.Contains(g.Body.String(), `"subject":"`+k.addr+`"`) {
		t.Fatalf("GET %s: %s", PathSession, g.Body)
	}
	// A signed-in wallet can write from the app's page through the global write rule.
	if w := r.do("POST", "/api/thing", nil, origin(appOrigin), withCookie(c)); w.Code != http.StatusNoContent || w.Header().Get("X-Passed") != "" {
		t.Fatalf("wallet write: %d passed=%q", w.Code, w.Header().Get("X-Passed"))
	}
	if w := r.do("POST", "/api/thing", nil, origin("https://evil.example"), withCookie(c)); w.Code != http.StatusForbidden {
		t.Fatalf("foreign-origin cookie write: %d", w.Code)
	}
}

func TestWalletSignatureInBase64(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(k.priv, []byte(n.Message)))
	if w := r.verify(k.addr, n.Message, sig); w.Code != http.StatusOK {
		t.Fatalf("base64 signature: %d %s", w.Code, w.Body)
	}
}

func TestWalletWrongSignature(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k, other := newKey(t), newKey(t)
	n := r.nonce(t, k.addr)
	for name, sig := range map[string]string{
		"other wallet": other.sign(n.Message),
		"garbage":      "not-a-signature",
		"empty":        "",
		"other text":   k.sign("something else"),
	} {
		w := r.verify(k.addr, n.Message, sig)
		if w.Code != http.StatusUnauthorized || errOf(w) != ErrSignature.Error() || codeOf(w) != CodeSignature {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(r.store.rows) != 0 {
		t.Fatal("no session may be created")
	}
	// A bad signature does not use the nonce, so the owner can still finish.
	if w := r.verify(k.addr, n.Message, k.sign(n.Message)); w.Code != http.StatusOK {
		t.Fatalf("owner after bad tries: %d %s", w.Code, w.Body)
	}
}

func TestWalletReplayedNonce(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	sig := k.sign(n.Message)
	if w := r.verify(k.addr, n.Message, sig); w.Code != http.StatusOK {
		t.Fatalf("first: %d", w.Code)
	}
	w := r.verify(k.addr, n.Message, sig)
	if w.Code != http.StatusUnauthorized || errOf(w) != ErrNonce.Error() || codeOf(w) != CodeNonce {
		t.Fatalf("replay: %d %s", w.Code, w.Body)
	}
	if len(r.store.rows) != 1 {
		t.Fatalf("sessions: %d", len(r.store.rows))
	}
}

func TestWalletExpiredNonce(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	r.clk.t = r.clk.t.Add(NonceTTL)
	w := r.verify(k.addr, n.Message, k.sign(n.Message))
	if w.Code != http.StatusUnauthorized || errOf(w) != ErrExpired.Error() || codeOf(w) != CodeExpired {
		t.Fatalf("expired: %d %s", w.Code, w.Body)
	}
}

func TestWalletWrongDomain(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	m, err := ParseSignIn(n.Message)
	if err != nil {
		t.Fatal(err)
	}
	m.Domain = "evil.example"
	msg := m.Message()
	w := r.verify(k.addr, msg, k.sign(msg))
	if w.Code != http.StatusUnauthorized || errOf(w) != ErrDomain.Error() || codeOf(w) != CodeDomain {
		t.Fatalf("wrong domain: %d %s", w.Code, w.Body)
	}
}

func TestWalletTamperedMessage(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k, other := newKey(t), newKey(t)
	n := r.nonce(t, k.addr)
	m, _ := ParseSignIn(n.Message)

	// The text changes after the signature. The signature fails, and the text is not the stored one.
	changed := strings.Replace(n.Message, "Sign in to", "Sign in at", 1)
	if w := r.verify(k.addr, changed, k.sign(n.Message)); w.Code != http.StatusUnauthorized || errOf(w) != ErrMessage.Error() {
		t.Fatalf("changed statement: %d %s", w.Code, w.Body)
	}
	// The owner signs a later expiry. The message is correct and signed, but it is not the stored one.
	longer := m
	longer.ExpiresAt = m.ExpiresAt.Add(24 * time.Hour)
	if w := r.verify(k.addr, longer.Message(), k.sign(longer.Message())); w.Code != http.StatusUnauthorized || errOf(w) != ErrNonce.Error() {
		t.Fatalf("longer expiry: %d %s", w.Code, w.Body)
	}
	// A different wallet sends this message. The address in the body is not the address in the message.
	if w := r.verify(other.addr, n.Message, other.sign(n.Message)); w.Code != http.StatusUnauthorized || errOf(w) != ErrMessage.Error() {
		t.Fatalf("other address: %d %s", w.Code, w.Body)
	}
	// A different user puts their own address in the message and signs it.
	// The nonce belongs to k, so the check fails.
	stolen := m
	stolen.Address = other.addr
	if w := r.verify(other.addr, stolen.Message(), other.sign(stolen.Message())); w.Code != http.StatusUnauthorized || errOf(w) != ErrNonce.Error() {
		t.Fatalf("stolen nonce: %d %s", w.Code, w.Body)
	}
	if w := r.verify(k.addr, "hello", k.sign("hello")); w.Code != http.StatusUnauthorized || errOf(w) != ErrMessage.Error() {
		t.Fatalf("free text: %d %s", w.Code, w.Body)
	}
	if len(r.store.rows) != 0 {
		t.Fatal("no session may be created")
	}
}

func TestWalletBadInput(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	for _, addr := range []string{"", "0OIl", "abc", wallet.Base58Encode(bytes.Repeat([]byte{7}, 31)), wallet.Base58Encode(bytes.Repeat([]byte{7}, 33))} {
		if w := r.do("POST", PathNonce, map[string]string{"address": addr}, origin(appOrigin)); w.Code != http.StatusBadRequest {
			t.Fatalf("address %q: %d", addr, w.Code)
		}
	}
	k := newKey(t)
	if w := r.do("POST", PathNonce, map[string]string{"address": k.addr}, origin("https://evil.example")); w.Code != http.StatusForbidden {
		t.Fatalf("foreign nonce: %d", w.Code)
	}
	n := r.nonce(t, k.addr)
	if w := r.verify(k.addr, n.Message, k.sign(n.Message), origin("https://evil.example")); w.Code != http.StatusForbidden {
		t.Fatalf("foreign verify: %d", w.Code)
	}
}

func TestWalletCookieFlags(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	n := r.nonce(t, k.addr)
	w := r.verify(k.addr, n.Message, k.sign(n.Message))
	c := sessionCookieOf(t, w)
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != int(SessionTTL.Seconds()) || c.Secure {
		t.Fatalf("plain http cookie: %+v", c)
	}
	if len(c.Value) < 43 {
		t.Fatalf("session id too short: %d", len(c.Value))
	}
	n = r.nonce(t, k.addr)
	w = r.verify(k.addr, n.Message, k.sign(n.Message), overTLS())
	if c := sessionCookieOf(t, w); !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("TLS cookie: %+v", c)
	}
	r.g.WithSecureCookies(true)
	n = r.nonce(t, k.addr)
	w = r.verify(k.addr, n.Message, k.sign(n.Message))
	if c := sessionCookieOf(t, w); !c.Secure {
		t.Fatalf("WithSecureCookies: %+v", c)
	}
	if raw := w.Header().Get("Set-Cookie"); !strings.Contains(raw, "Secure") || !strings.Contains(raw, "SameSite=Strict") || !strings.Contains(raw, "HttpOnly") {
		t.Fatalf("Set-Cookie %q", raw)
	}
}

func identifyWith(g *Guard, opts ...reqOpt) (Identity, bool) {
	req := httptest.NewRequest("GET", "/", nil)
	for _, o := range opts {
		o(req)
	}
	return g.Identify(req)
}

func TestIdentity(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	if _, ok := identifyWith(r.g); ok {
		t.Fatal("anonymous must have no identity")
	}
	if id, ok := identifyWith(r.g, bearer("wrong")); ok {
		t.Fatalf("wrong bearer: %+v", id)
	}
	if id, ok := identifyWith(r.g, bearer(fakeToken)); !ok || id.Role != RoleAdmin || id.Subject != "" || !id.Bearer {
		t.Fatalf("bearer: %+v %v", id, ok)
	}
	user := newKey(t)
	uc := r.signIn(t, user)
	if id, ok := identifyWith(r.g, withCookie(uc)); !ok || id.Role != RoleUser || id.Subject != user.addr || id.Bearer {
		t.Fatalf("wallet: %+v %v", id, ok)
	}
	// A wallet is never admin, also when an old stored row says admin.
	ac := r.signIn(t, r.admin)
	if id, ok := identifyWith(r.g, withCookie(ac)); !ok || id.Role != RoleUser || id.Subject != r.admin.addr {
		t.Fatalf("any wallet is a user: %+v %v", id, ok)
	}
	if row := r.store.rows[string(HashID(ac.Value))]; row.s.Role != RoleUser {
		t.Fatalf("wallet stored role %q", row.s.Role)
	}
	r.store.rows[string(HashID(ac.Value))].s.Role = RoleAdmin
	if id, _ := identifyWith(r.g, withCookie(ac)); id.Role != RoleUser {
		t.Fatalf("a stored admin role on a wallet session: %+v", id)
	}
	// A sign-in with the operator token is admin and has no wallet.
	w := r.do("POST", "/api/session", map[string]string{"token": fakeToken}, origin(appOrigin))
	oc := sessionCookieOf(t, w)
	if id, ok := identifyWith(r.g, withCookie(oc)); !ok || id.Role != RoleAdmin || id.Subject != "" {
		t.Fatalf("operator session: %+v %v", id, ok)
	}
	// Expired.
	r.clk.t = r.clk.t.Add(SessionTTL)
	if _, ok := identifyWith(r.g, withCookie(uc)); ok {
		t.Fatal("an expired session must have no identity")
	}
}

func TestRequireUserAndAdmin(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	user := newKey(t)
	uc := r.signIn(t, user)
	ac := r.signIn(t, r.admin)
	oc := sessionCookieOf(t, r.do("POST", "/api/session", map[string]string{"token": fakeToken}, origin(appOrigin)))
	cases := []struct {
		name      string
		opts      []reqOpt
		me, admin int
	}{
		{"anonymous", nil, 401, 401},
		{"wrong bearer", []reqOpt{bearer("wrong")}, 401, 401},
		{"user wallet", []reqOpt{withCookie(uc)}, 200, 403},
		{"another wallet", []reqOpt{withCookie(ac)}, 200, 403},
		{"operator session", []reqOpt{withCookie(oc)}, 403, 200},
		{"bearer", []reqOpt{bearer(fakeToken)}, 403, 200},
	}
	for _, tc := range cases {
		if w := r.do("GET", "/me", nil, tc.opts...); w.Code != tc.me {
			t.Fatalf("%s /me: %d %s", tc.name, w.Code, w.Body)
		}
		if w := r.do("GET", "/admin", nil, tc.opts...); w.Code != tc.admin {
			t.Fatalf("%s /admin: %d %s", tc.name, w.Code, w.Body)
		}
	}
	w := r.do("GET", "/me", nil, withCookie(uc))
	if !strings.Contains(w.Body.String(), user.addr) || !strings.Contains(w.Body.String(), `"role":"user"`) {
		t.Fatalf("/me body: %s", w.Body)
	}
	// A user write from the app's page passes. A user write from a different site fails.
	if w := r.do("POST", "/me/things", nil, withCookie(uc), origin(appOrigin)); w.Code != 200 {
		t.Fatalf("user write: %d %s", w.Code, w.Body)
	}
	if w := r.do("POST", "/me/things", nil, withCookie(uc), origin("https://evil.example")); w.Code != 403 {
		t.Fatalf("foreign user write: %d", w.Code)
	}
	// RequireUser applies the Origin rule without the write middleware.
	h := r.g.RequireUser(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	req := httptest.NewRequest("POST", "/x", nil)
	req.AddCookie(uc)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("cookie write with no Origin: %d", rec.Code)
	}
	// Passed is true only for admins. The proxy uses it before it adds the bearer.
	if w := r.do("POST", "/api/thing", nil, withCookie(oc), origin(appOrigin)); w.Code != 204 || w.Header().Get("X-Passed") != "admin" {
		t.Fatalf("operator write: %d passed=%q", w.Code, w.Header().Get("X-Passed"))
	}
	if w := r.do("POST", "/api/thing", nil, withCookie(ac), origin(appOrigin)); w.Code != 204 || w.Header().Get("X-Passed") != "" {
		t.Fatalf("another wallet must not pass as admin: %d passed=%q", w.Code, w.Header().Get("X-Passed"))
	}
	if w := r.do("POST", "/api/thing", nil, withCookie(uc), origin(appOrigin)); w.Code != 204 || w.Header().Get("X-Passed") != "" {
		t.Fatalf("user write must not pass as admin: %d passed=%q", w.Code, w.Header().Get("X-Passed"))
	}
}

func TestWalletRateLimits(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k := newKey(t)
	// Per address.
	for i := 0; i < DefaultNoncePerAddress; i++ {
		r.nonce(t, k.addr, fromIP("198.51.100.1"))
	}
	w := r.do("POST", PathNonce, map[string]string{"address": k.addr}, origin(appOrigin), fromIP("198.51.100.2"))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("address limit: %d %v", w.Code, w.Header())
	}
	// Per IP: many addresses from one network.
	r2 := newWalletRig(t, fakeToken)
	for i := 0; i < DefaultNoncePerIP; i++ {
		r2.nonce(t, newKey(t).addr, fromIP("198.51.100.9"))
	}
	if w := r2.do("POST", PathNonce, map[string]string{"address": newKey(t).addr}, origin(appOrigin), fromIP("198.51.100.9")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("IP limit: %d", w.Code)
	}
	r2.nonce(t, newKey(t).addr, fromIP("198.51.100.10")) // the limit has no effect on a different network
	// The window has space again after a minute.
	r2.clk.t = r2.clk.t.Add(time.Minute)
	r2.nonce(t, newKey(t).addr, fromIP("198.51.100.9"))

	// Verify, per address: after wrong signatures, the correct signature also waits.
	r3 := newWalletRig(t, fakeToken)
	v := newKey(t)
	n := r3.nonce(t, v.addr)
	for i := 0; i < DefaultVerifyPerAddress; i++ {
		if w := r3.verify(v.addr, n.Message, "bad", fromIP("203.0.113."+string(rune('1'+i%9)))); w.Code != http.StatusUnauthorized {
			t.Fatalf("try %d: %d", i, w.Code)
		}
	}
	if w := r3.verify(v.addr, n.Message, v.sign(n.Message), fromIP("203.0.113.200")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("verify address limit: %d", w.Code)
	}
	// Verify, per IP.
	r4 := newWalletRig(t, fakeToken)
	for i := 0; i < DefaultVerifyPerIP; i++ {
		x := newKey(t)
		r4.verify(x.addr, "x", "bad", fromIP("203.0.113.50"))
	}
	if w := r4.verify(newKey(t).addr, "x", "bad", fromIP("203.0.113.50")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("verify IP limit: %d", w.Code)
	}
}

func TestWalletTrustProxy(t *testing.T) {
	g := New(fakeToken, newMem(), appOrigin)
	w, err := NewWalletAuth(g, WalletConfig{Domain: appDomain, TrustProxy: true})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 198.51.100.4")
	if ip := w.clientIP(req); ip != "198.51.100.4" {
		t.Fatalf("ip %q", ip)
	}
	w.cfg.TrustProxy = false
	if ip := w.clientIP(req); ip != "192.0.2.1" {
		t.Fatalf("untrusted ip %q", ip)
	}
}

func TestWalletSignOutAndDeleteSubject(t *testing.T) {
	r := newWalletRig(t, fakeToken)
	k, other := newKey(t), newKey(t)
	c := r.signIn(t, k)
	if w := r.do("POST", PathSignOut, nil, origin("https://evil.example"), withCookie(c)); w.Code != http.StatusForbidden {
		t.Fatalf("foreign sign out: %d", w.Code)
	}
	w := r.do("POST", PathSignOut, nil, origin(appOrigin), withCookie(c))
	if w.Code != http.StatusOK || len(r.store.rows) != 0 {
		t.Fatalf("sign out: %d rows %d", w.Code, len(r.store.rows))
	}
	if gone := sessionCookieOf(t, w); gone.MaxAge >= 0 || gone.Value != "" {
		t.Fatalf("clearing cookie: %+v", gone)
	}
	if _, ok := identifyWith(r.g, withCookie(c)); ok {
		t.Fatal("signed out session still identifies")
	}

	// "Delete my data" removes all sessions and open nonces of the wallet.
	// The sessions of other wallets and of the operator stay.
	a, b := r.signIn(t, k), r.signIn(t, k)
	oc := r.signIn(t, other)
	r.nonce(t, k.addr)
	removed, err := r.g.DeleteSubject(context.Background(), k.addr)
	if err != nil || removed != 2 {
		t.Fatalf("delete subject: %d %v", removed, err)
	}
	for _, c := range []*http.Cookie{a, b} {
		if _, ok := identifyWith(r.g, withCookie(c)); ok {
			t.Fatal("a deleted wallet's session still identifies")
		}
	}
	for _, n := range r.store.nonces {
		if n.n.Address == k.addr {
			t.Fatal("a deleted wallet's nonces must go")
		}
	}
	if _, ok := identifyWith(r.g, withCookie(oc)); !ok {
		t.Fatal("another wallet was signed out")
	}
	if _, err := r.g.DeleteSubject(context.Background(), ""); err == nil {
		t.Fatal("an empty subject must be refused")
	}
}

// An app with wallet sign-in and no operator token.
// Wallet users can write. The bearer path is off.
func TestWalletWithoutToken(t *testing.T) {
	r := newWalletRig(t, "")
	c := r.signIn(t, newKey(t))
	if w := r.do("POST", "/api/thing", nil, origin(appOrigin), withCookie(c)); w.Code != http.StatusNoContent {
		t.Fatalf("wallet write without a token: %d %s", w.Code, w.Body)
	}
	if w := r.do("POST", "/api/thing", nil, bearer("")); w.Code != http.StatusUnauthorized {
		t.Fatalf("empty bearer: %d", w.Code)
	}
	if w := r.do("GET", "/admin", nil, bearer("")); w.Code != http.StatusUnauthorized {
		t.Fatalf("empty bearer admin: %d", w.Code)
	}
}

func TestNewWalletAuthConfig(t *testing.T) {
	if _, err := NewWalletAuth(New(fakeToken, nil), WalletConfig{Domain: appDomain}); err == nil {
		t.Fatal("no store must be refused")
	}
	if _, err := NewWalletAuth(New(fakeToken, newMem()), WalletConfig{}); err == nil {
		t.Fatal("no domain must be refused")
	}
	if _, err := NewWalletAuth(New(fakeToken, newMem()), WalletConfig{Domain: appDomain, Statement: "two\nlines"}); err == nil {
		t.Fatal("a two-line statement must be refused")
	}
	w, err := NewWalletAuth(New(fakeToken, newMem()), WalletConfig{Domain: appDomain})
	if err != nil {
		t.Fatal(err)
	}
	if c := w.Config(); c.URI != "https://"+appDomain || c.TTL != NonceTTL || !strings.Contains(c.Statement, appDomain) {
		t.Fatalf("defaults: %+v", c)
	}
}
