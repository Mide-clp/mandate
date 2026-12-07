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

// AdminPaths are every admin page and admin API the server serves. For
// anyone but a wallet in MANDATE_ADMIN_WALLETS each answers 404, as if it did
// not exist: signed out, signed in with another wallet, or with the
// operator's token session alone.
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
	admin, member := "AdminWa11et"+strings.Repeat("A", 32), "MemberWa11et"+strings.Repeat("B", 31)
	store := auth.PGStore{Pool: f.pool}
	guard := auth.New(operatorToken, store, origin).WithCookieName("mandate_session").WithAdmins(admin)
	adminAPI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"admin":"answer"}`)) })
	srv := &Server{Store: f.s, Guard: guard, WebDir: dir, Admin: adminAPI,
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	h := srv.Handler()
	now := time.Now()
	cookie := func(id, wallet string, role auth.Role) *http.Cookie {
		if err := store.Create(ctx, auth.HashID(id), wallet, role, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: "mandate_session", Value: id}
	}
	as := map[string]*http.Cookie{
		"signed out":        nil,
		"another wallet":    cookie("gate-member-session", member, auth.RoleUser),
		"the token session": cookie("gate-token-session", "", auth.RoleAdmin),
		"an admin wallet":   cookie("gate-admin-session", admin, auth.RoleUser),
	}
	for who, c := range as {
		for _, ap := range AdminPaths {
			req := httptest.NewRequest(ap.Method, ap.Path, nil)
			req.Header.Set("Origin", origin)
			if c != nil {
				req.AddCookie(c)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			body := rec.Body.String()
			if who == "an admin wallet" {
				if rec.Code == http.StatusNotFound && !strings.HasPrefix(ap.Path, "/admin/") && !strings.HasPrefix(ap.Path, "/research/") {
					t.Errorf("%s %s as %s: 404", ap.Method, ap.Path, who)
				}
				continue
			}
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s as %s: %d, want 404", ap.Method, ap.Path, who, rec.Code)
			}
			for _, leak := range []string{"Console", "console", "admin", "<title>Mandate</title>"} {
				if strings.Contains(body, leak) {
					t.Errorf("%s %s as %s: the answer shows %q: %s", ap.Method, ap.Path, who, leak, body)
				}
			}
		}
	}
	// an admin wallet reaches the pages and the console's files
	for p, want := range map[string]string{"/admin": "<title>Mandate</title>", "/research/admin/queue": "<title>Mandate</title>",
		"/research/console.html": "<title>Console</title>", "/research/_app/immutable/entry/app.def456.js": "console code", "/api/admin/parts": `"admin":"answer"`} {
		req := httptest.NewRequest("GET", p, nil)
		req.AddCookie(as["an admin wallet"])
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s as an admin wallet: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	// the public research pages stay open to everyone
	for _, p := range []string{"/research", "/research/deep-dive/b1", "/research/coin/abc", "/coin/JUP", "/"} {
		if rec := get(h, p); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Mandate</title>") {
			t.Errorf("%s signed out: %d", p, rec.Code)
		}
	}
}
