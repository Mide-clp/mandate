package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The pages and APIs for running Mandate are for the admin wallets
// (MANDATE_ADMIN_WALLETS) only. For anyone else, signed out or signed in
// with another wallet, they answer 404 as if they did not exist: no 401,
// no 403, no page shell.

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

// AdminWallet reports whether the request is signed in with a wallet in
// MANDATE_ADMIN_WALLETS. The operator's token alone is not enough here.
func (s *Server) AdminWallet(r *http.Request) bool {
	if s.Guard == nil {
		return false
	}
	id, ok := s.Guard.Identify(r)
	return ok && id.Subject != "" && s.Guard.IsAdminWallet(id.Subject)
}

// NoPageLine is the sentence an admin path gives anyone else.
const NoPageLine = "There is no page at this address."

const noPageHTML = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>No page here · Mandate</title></head>` +
	`<body><p>There is no page at this address.</p><p><a href="/">Go to the start</a></p></body></html>`

// adminGate answers 404 on every admin path for anyone but an admin wallet.
func (s *Server) adminGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if !AdminPath(p, s.WebDir) || s.AdminWallet(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if strings.HasPrefix(p, "/api/") {
			problem(w, http.StatusNotFound, "not_found", NoPageLine)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(noPageHTML))
	})
}
