package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/auth"
	pwallet "github.com/mide-clp/longtail-platform/go/wallet"
)

// TestViewAs: the operator's view-as opens only with both the setting and
// the admin token; its session reads as that wallet and every write but
// signing out answers 403; turned off, its sessions end.
func TestViewAs(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	token := strings.Repeat("v", AdminTokenMin) // stands in for the admin token file
	sum := sha256.Sum256([]byte("view-as test"))
	wallet := pwallet.Base58Encode(sum[:]) // a made-up address, built at run time
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	newServer := func(on bool) http.Handler {
		srv := &Server{Store: f.s, Guard: guard, AdminToken: func() string { return token }, ViewAs: on,
			Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
		return srv.Handler()
	}
	viewAs := func(h http.Handler, bearer string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/operator/view-as", strings.NewReader(`{"wallet":"`+wallet+`"}`))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	off, on := newServer(false), newServer(true)
	for name, c := range map[string]struct {
		h      http.Handler
		bearer string
	}{
		"off, with the token":   {off, token},
		"on, no token":          {on, ""},
		"on, a wrong token":     {on, strings.Repeat("w", AdminTokenMin)},
		"on, the console token": {on, operatorToken},
	} {
		if rec := viewAs(c.h, c.bearer); rec.Code != http.StatusNotFound || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: got %d with %d cookies, want 404 and none", name, rec.Code, len(rec.Result().Cookies()))
		}
	}

	rec := viewAs(on, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("view-as: %d %s", rec.Code, rec.Body)
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "mandate_session" {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatalf("view-as set no session cookie: %v", rec.Result().Cookies())
	}

	do := func(h http.Handler, method, path string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.AddCookie(cookie)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, me := do(on, "GET", "/api/me"); code != 200 || me["subject"] != wallet {
		t.Fatalf("GET /api/me as the viewed wallet: %d %v", code, me)
	}
	for _, w := range []struct{ method, path string }{
		{"DELETE", "/api/me"},
		{"POST", "/api/teams"},
		{"PUT", "/api/policy"},
		{"POST", "/api/list"},
		{"DELETE", "/api/list/x"},
		{"POST", "/api/sales"},
		{"POST", "/auth/nonce"},
	} {
		code, out := do(on, w.method, w.path)
		if code != http.StatusForbidden || out["sentence"] != ViewOnlyLine {
			t.Errorf("%s %s from a view-only sign-in: %d %v, want 403 and the plain line", w.method, w.path, code, out)
		}
	}
	// keeping rules on a listed Squads is the one write let through
	listed, unlisted := "MuLtisigKeep"+strings.Repeat("1", 32), "MuLtisigNot"+strings.Repeat("2", 33)
	keepSrv := &Server{Store: f.s, Guard: guard, AdminToken: func() string { return token }, ViewAs: true, ViewAsKeep: []string{listed},
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	keep := keepSrv.Handler()
	watch := func(body string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/api/watch", strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		keep.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, out := watch(`{"address":"` + listed + `","rules":[{"id":"x"}]}`); code == http.StatusForbidden {
		t.Errorf("keeping rules on a listed Squads was refused: %v", out)
	}
	for _, body := range []string{`{"address":"` + unlisted + `","rules":[{"id":"x"}]}`, `{"address":"` + listed + `","share":"s","rules":[{"id":"x"}]}`} {
		if code, out := watch(body); code != http.StatusForbidden || out["sentence"] != ViewOnlyLine {
			t.Errorf("view-only keep %s: %d %v, want 403", body, code, out)
		}
	}
	if code, _ := do(keep, "PUT", "/api/policy"); code != http.StatusForbidden {
		t.Errorf("a listed Squads lets other writes through: %d", code)
	}

	// a wallet's own sign-in is untouched
	other := f.session(walletA)
	req := httptest.NewRequest("DELETE", "/api/me", nil)
	req.AddCookie(other)
	req.Header.Set("Origin", origin)
	rec = httptest.NewRecorder()
	on.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden {
		t.Errorf("a real sign-in was refused as view-only: %s", rec.Body)
	}

	// turned off, the view-only sessions end
	srv := &Server{Store: f.s, Guard: guard}
	if n, err := srv.EndViewAs(ctx); err != nil || n != 1 {
		t.Fatalf("EndViewAs: %d %v", n, err)
	}
	if _, me := do(off, "GET", "/api/me"); me["signed_in"] != false {
		t.Errorf("a view-only sign-in outlived the setting: %v", me)
	}
}
