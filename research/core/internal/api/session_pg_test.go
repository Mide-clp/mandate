package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

// The sign-in end to end through the real handler and a throwaway Postgres:
// a browser signs in, writes through the global middleware and a sub-router
// with the console's Origin, is refused with a foreign or missing one, curl's
// bearer still writes, and sign out ends it. The token is a fake.
func TestConsoleSignInEndToEnd(t *testing.T) {
	pool := testPool(t)
	srv := httptest.NewServer(New(pool, retryToken, t.TempDir()).Handler())
	t.Cleanup(srv.Close)

	send := func(method, path string, body any, hdr map[string]string, c *http.Cookie) *http.Response {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		if c != nil {
			req.AddCookie(c)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}
	origin := map[string]string{"Origin": "http://127.0.0.1:8787"}

	if r := send("POST", "/api/session", map[string]string{"token": "wrong"}, origin, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", r.StatusCode)
	}
	r := send("POST", "/api/session", map[string]string{"token": retryToken}, origin, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("sign in: %d", r.StatusCode)
	}
	var c *http.Cookie
	for _, k := range r.Cookies() {
		if k.Name == authz.CookieName {
			c = k
		}
	}
	if c == nil {
		t.Fatal("no session cookie")
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(t.Context(), `delete from console_sessions where id_hash = $1`, authz.HashID(c.Value))
	})

	// A sub-router write (portfolio) and a core write (settings): a body the
	// handler rejects with 400 proves the write check let it through.
	for _, path := range []string{"/api/watchlists", "/api/jobs"} {
		if r := send("POST", path, map[string]any{"nonsense": true}, origin, c); r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden {
			t.Fatalf("%s with the console origin: %d", path, r.StatusCode)
		}
		if r := send("POST", path, map[string]any{}, map[string]string{"Origin": "http://evil.example"}, c); r.StatusCode != http.StatusForbidden {
			t.Fatalf("%s with a foreign origin: %d", path, r.StatusCode)
		}
		if r := send("POST", path, map[string]any{}, nil, c); r.StatusCode != http.StatusForbidden {
			t.Fatalf("%s with no origin: %d", path, r.StatusCode)
		}
		if r := send("POST", path, map[string]any{"nonsense": true}, map[string]string{"Authorization": "Bearer " + retryToken}, nil); r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden {
			t.Fatalf("%s with the bearer: %d", path, r.StatusCode)
		}
		if r := send("POST", path, map[string]any{}, nil, nil); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s with nothing: %d", path, r.StatusCode)
		}
	}
	var last, exp, created string
	_ = pool.QueryRow(t.Context(), `select last_used_at::text, expires_at::text, (created_at + interval '7 days')::text from console_sessions where id_hash = $1`, authz.HashID(c.Value)).Scan(&last, &exp, &created)
	if exp != created {
		t.Fatalf("writes must not extend the session: expires %s, created + 7 d %s", exp, created)
	}

	var st map[string]any
	g := send("GET", "/api/session", nil, nil, c)
	_ = json.NewDecoder(g.Body).Decode(&st)
	if st["signed_in"] != true || st["expires_at"] == nil {
		t.Fatalf("GET session: %v", st)
	}
	if r := send("DELETE", "/api/session", nil, origin, c); r.StatusCode != http.StatusOK {
		t.Fatalf("sign out: %d", r.StatusCode)
	}
	if r := send("POST", "/api/jobs", map[string]any{}, origin, c); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("write after sign out: %d", r.StatusCode)
	}
}
