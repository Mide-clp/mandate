package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"
)

// AdminPaths are every admin page and admin API path the server knows.
// Without the admin token each answers 404, as if it did not exist: signed
// out, signed in with any wallet, with the operator's console session, or
// with a wrong or short token.
var AdminPaths = []struct{ Method, Path string }{
	{"GET", "/admin"},
	{"GET", "/admin/anything"},
	{"GET", "/research/admin"},
	{"GET", "/research/admin/queue"},
	{"GET", "/research/admin/money"},
	{"GET", "/research/admin/controls"},
	{"GET", "/research/platform"},
	{"GET", "/research/platform/runs"},
	{"GET", "/research/console.html"},
	{"GET", "/research/console.html?to=/research/admin"},
	{"GET", "/research/_app/immutable/entry/app.def456.js"},
	{"GET", "/research/fonts/console.woff2"},
	{"GET", "/research/anything-else-in-the-console-build.txt"},
	{"GET", "/api/admin"},
	{"GET", "/api/admin/"},
	{"GET", "/api/admin/parts"},
	{"GET", "/api/admin/spend"},
	{"PUT", "/api/admin/parts/notes"},
	{"POST", "/api/admin/stop"},
}

func TestAdminPathsAreClosed(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":            "<!doctype html><title>Mandate</title>",
		"research/console.html": "<!doctype html><title>Console</title>",
		"research/_app/immutable/entry/app.def456.js":     "console code",
		"research/fonts/console.woff2":                    "font",
		"research/anything-else-in-the-console-build.txt": "console file",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wallet, member := "AnyWa11et"+strings.Repeat("A", 34), "MemberWa11et"+strings.Repeat("B", 31)
	store := auth.PGStore{Pool: f.pool}
	guard := auth.New(operatorToken, store, origin).WithCookieName("mandate_session")
	adminAPI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"admin":"answer"}`)) })
	token := strings.Repeat("t", AdminTokenMin) // stands in for the file's value
	file := token
	srv := &Server{Store: f.s, Guard: guard, WebDir: dir, Admin: adminAPI, AdminToken: func() string { return file },
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	h := srv.Handler()
	now := time.Now()
	cookie := func(id, wallet string, role auth.Role) *http.Cookie {
		if err := store.Create(ctx, auth.HashID(id), wallet, role, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: "mandate_session", Value: id}
	}
	type viewer struct {
		c      *http.Cookie
		bearer string
	}
	as := map[string]viewer{
		"signed out":         {},
		"another wallet":     {c: cookie("gate-member-session", member, auth.RoleUser)},
		"the token session":  {c: cookie("gate-token-session", "", auth.RoleAdmin)},
		"a signed-in wallet": {c: cookie("gate-wallet-session", wallet, auth.RoleUser)},
		"a wrong token":      {bearer: strings.Repeat("x", AdminTokenMin)},
		"the console token":  {bearer: operatorToken},
		"the admin token":    {bearer: token},
	}
	do := func(v viewer, method, p string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, p, nil)
		req.Header.Set("Origin", origin)
		if v.c != nil {
			req.AddCookie(v.c)
		}
		if v.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+v.bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for who, v := range as {
		for _, ap := range AdminPaths {
			rec := do(v, ap.Method, ap.Path)
			body := rec.Body.String()
			if who == "the admin token" {
				if rec.Code == http.StatusNotFound && strings.HasPrefix(ap.Path, "/api/admin/") {
					t.Errorf("%s %s with the admin token: 404", ap.Method, ap.Path)
				}
				continue
			}
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s as %s: %d, want 404", ap.Method, ap.Path, who, rec.Code)
			}
			// an API: a plain JSON 404; a page: the app's own shell, whose
			// not-found page draws, never the console
			leaks := []string{"Console", "console", "admin", "<title>Mandate</title>"}
			if !strings.HasPrefix(ap.Path, "/api/") {
				leaks = leaks[:3]
				if body != "<!doctype html><title>Mandate</title>" {
					t.Errorf("%s %s as %s: not the app's shell: %q", ap.Method, ap.Path, who, body)
				}
			}
			for _, leak := range leaks {
				if strings.Contains(body, leak) {
					t.Errorf("%s %s as %s: the answer shows %q: %s", ap.Method, ap.Path, who, leak, body)
				}
			}
		}
	}
	if rec := do(as["the admin token"], "GET", "/api/admin/parts"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"admin":"answer"`) {
		t.Errorf("/api/admin/parts with the admin token: %d %q", rec.Code, rec.Body.String())
	}
	// no file, or a value too short: closed for everyone, the token too
	for _, f := range []string{"", "short"} {
		file = f
		if rec := do(viewer{bearer: f}, "GET", "/api/admin/parts"); rec.Code != 404 {
			t.Errorf("file %q: %d", f, rec.Code)
		}
		if rec := do(as["the admin token"], "GET", "/api/admin/parts"); rec.Code != 404 {
			t.Errorf("file %q, old token: %d", f, rec.Code)
		}
	}
	file = token
	// the public research pages stay open to everyone
	for _, p := range []string{"/research", "/research/deep-dive/b1", "/research/coin/abc", "/coin/JUP", "/"} {
		if rec := get(h, p); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Mandate</title>") {
			t.Errorf("%s signed out: %d", p, rec.Code)
		}
	}
}
