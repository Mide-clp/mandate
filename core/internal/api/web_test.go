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

// webServer is a Server with no database: enough for the app's files, the
// fallback and the routes that need no team.
func webServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<!doctype html><title>Mandate</title>")
	write("_app/immutable/entry/start.abc123.js", "console.log(1)")
	write("fonts/SchibstedGrotesk-var.woff2", "font")
	write("research/console.html", "<!doctype html><title>Console</title>")
	write("research/_app/immutable/entry/app.def456.js", "console.log(2)")
	srv := &Server{Guard: auth.New("", nil, "http://localhost:8803"), WebDir: dir,
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	return srv.Handler()
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestWebFallback(t *testing.T) {
	h := webServer(t)

	// The app's routes all answer with index.html, checked again on each load.
	for _, p := range []string{"/", "/t/1", "/t/1/vault", "/t/12/cases/3/proposal", "/account", "/guide"} {
		rec := get(h, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Mandate</title>") {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s: Cache-Control %q", p, cc)
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatalf("%s: the page can be framed: %v", p, rec.Header())
		}
	}

	// Hashed assets are kept for a year; other files are checked again.
	rec := get(h, "/_app/immutable/entry/start.abc123.js")
	if rec.Code != 200 || rec.Body.String() != "console.log(1)" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("immutable asset: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	rec = get(h, "/fonts/SchibstedGrotesk-var.woff2")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("font: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// The research pages are routes of the app; the admin console is a
	// file of its own with hashed assets.
	for _, p := range []string{"/research", "/research/coin/abc", "/research/deep-dive/b1", "/research/nothing/here"} {
		rec := get(h, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Mandate</title>") || rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatalf("%s: %d %q %v", p, rec.Code, rec.Body.String(), rec.Header())
		}
	}
	if rec := get(h, "/research/console.html"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Console</title>") {
		t.Fatalf("console: %d %q", rec.Code, rec.Body.String())
	}
	rec = get(h, "/research/_app/immutable/entry/app.def456.js")
	if rec.Code != 200 || rec.Body.String() != "console.log(2)" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("research asset: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec := get(h, "/researching"); !strings.Contains(rec.Body.String(), "<title>Mandate</title>") {
		t.Fatalf("/researching: %q", rec.Body.String())
	}

	// A path outside the build cannot be reached.
	if rec := get(h, "/../../etc/passwd"); strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("served a file outside the build")
	}

	// API paths never fall back to the app: an unknown one is a JSON 404.
	for _, p := range []string{"/api/nope", "/api", "/auth/nope", "/api/t/1"} {
		rec := get(h, p)
		if rec.Code != 404 || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

func TestWebMissingBuild(t *testing.T) {
	srv := &Server{Guard: auth.New("", nil, "http://localhost:8803"), WebDir: t.TempDir()}
	rec := get(srv.Handler(), "/")
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "not built") {
		t.Fatalf("missing build: %d %q", rec.Code, rec.Body.String())
	}
}

func TestTeamScopedRewrite(t *testing.T) {
	var gotPath, gotTeam, gotQuery string
	h := teamScoped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotTeam, gotQuery = r.URL.Path, r.Header.Get("X-Mandate-Team"), r.URL.RawQuery
	}))
	cases := []struct{ in, path, team, query string }{
		{"/api/t/7/policy", "/api/policy", "7", ""},
		{"/api/t/7/policy/lines/largest", "/api/policy/lines/largest", "7", ""},
		{"/api/t/12/messages?limit=5", "/api/messages", "12", "limit=5"},
		{"/api/t/12/vault?team=3", "/api/vault", "12", ""}, // the path's team wins
		{"/api/t/3", "/api/team", "3", ""},
		{"/api/policy?team=4", "/api/policy", "", "team=4"}, // the old forms pass untouched
	}
	for _, c := range cases {
		gotPath, gotTeam, gotQuery = "", "", ""
		req := httptest.NewRequest("GET", c.in, nil)
		req.Header.Set("X-Mandate-Team", "")
		h.ServeHTTP(httptest.NewRecorder(), req)
		if gotPath != c.path || gotTeam != c.team || gotQuery != c.query {
			t.Fatalf("%s: path %q team %q query %q", c.in, gotPath, gotTeam, gotQuery)
		}
	}
	// A header naming another team is replaced by the path's team.
	req := httptest.NewRequest("GET", "/api/t/5/kill", nil)
	req.Header.Set("X-Mandate-Team", "9")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if gotTeam != "5" {
		t.Fatalf("header team kept: %q", gotTeam)
	}
	for _, bad := range []string{"/api/t/abc/policy", "/api/t/0/policy", "/api/t/-1/policy", "/api/t/007/policy", "/api/t//policy", "/api/t/1/../../internal/x", "/api/t/1/t/2/policy"} {
		gotPath = ""
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", bad, nil))
		if rec.Code != 404 || gotPath != "" {
			t.Fatalf("%s: %d, reached %q", bad, rec.Code, gotPath)
		}
	}
}

func TestNextCheck(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 6, h, m, 0, 0, time.UTC) }
	if got := nextCheck(at(9, 30), 11); !got.Equal(at(11, 0)) {
		t.Fatalf("before the hour: %s", got)
	}
	if got := nextCheck(at(11, 0), 11); !got.Equal(at(11, 0).Add(24 * time.Hour)) {
		t.Fatalf("at the hour: %s", got)
	}
}
