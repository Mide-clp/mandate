package api

import (
	"crypto/subtle"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The APIs for running Mandate are for the operator only, with curl: each
// request carries the admin token (the file mandate_admin_token in the keys
// folder) as "Authorization: Bearer <token>". Without it, signed out or
// signed in with any wallet, every admin path answers 404 as if it did not
// exist: no 401, no 403, no page shell. Without the file, all of them do.

// adminPagePrefixes are the admin pages of the web app and the research
// console's own build (research/console.html and its files).
var adminPagePrefixes = []string{"/admin", "/research/admin", "/research/platform", "/research/console", "/research/_app", "/research/fonts"}

// AdminPath reports whether p is an admin page or an admin API. A file the
// research console's build holds under research/ in dir counts too.
func AdminPath(p, dir string) bool {
	p = path.Clean("/" + p)
	if p == "/api/admin" || strings.HasPrefix(p, "/api/admin/") {
		return true
	}
	for _, pre := range adminPagePrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") || strings.HasPrefix(p, pre+".") {
			return true
		}
	}
	if dir != "" && strings.HasPrefix(p, "/research/") {
		if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "/")))); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// AdminTokenMin is the shortest admin token honoured.
const AdminTokenMin = 32

// Operator reports whether the request carries the admin token. No wallet,
// signed in or not, is ever enough.
func (s *Server) Operator(r *http.Request) bool {
	if s.AdminToken == nil {
		return false
	}
	want := s.AdminToken()
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && len(want) >= AdminTokenMin && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(want)) == 1
}

// NoPageLine is the sentence an admin path gives anyone else.
const NoPageLine = "There is no page at this address."

const noPageHTML = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>No page here · Mandate</title></head>` +
	`<body><p>There is no page at this address.</p><p><a href="/">Go to the start</a></p></body></html>`

// adminGate answers 404 on every admin path without the admin token.
func (s *Server) adminGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if !AdminPath(p, s.WebDir) || s.Operator(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if strings.HasPrefix(p, "/api/") {
			problem(w, http.StatusNotFound, "not_found", NoPageLine)
			return
		}
		// a page: the app's own shell with 404, so its not-found page draws
		if s.WebDir != "" {
			if b, err := os.ReadFile(filepath.Join(s.WebDir, "index.html")); err == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("X-Frame-Options", "DENY")
				w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(b)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(noPageHTML))
	})
}
