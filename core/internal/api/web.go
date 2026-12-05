package api

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
)

// The web app (web/, a SvelteKit single-page build) is served by the core
// from WebDir on the same origin as /api, so the session cookie and the
// write guard's Origin check need nothing extra. A path that names a file
// in the build gets that file; any other path outside /api, /auth and
// /internal gets index.html and the app routes it in the browser. Under
// /research/ the fallback is research/200.html, the research pages' own.

// isAPIPath reports whether p belongs to the JSON API (never to the app).
func isAPIPath(p string) bool {
	for _, pre := range []string{"/api", "/auth", "/internal"} {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}

// web serves the built app from dir with the SPA fallback.
func (s *Server) web(dir string) http.Handler {
	fsys := os.DirFS(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if isAPIPath(p) {
			problem(w, http.StatusNotFound, "not_found", "There is no page at this address.")
			return
		}
		if strings.HasPrefix(p, "/r/") || p == "/checkup" || strings.HasPrefix(p, "/checkup/") || strings.HasPrefix(p, "/check/") || strings.HasPrefix(p, "/wallet/") || strings.HasPrefix(p, "/watch/") {
			// Check-up reports, share links and a wallet's Holdings are for
			// whoever holds the link.
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			w.Header().Set("Referrer-Policy", "no-referrer")
		}
		name := strings.TrimPrefix(p, "/")
		if name != "" && fs.ValidPath(name) {
			if st, err := fs.Stat(fsys, name); err == nil && st.Mode().IsRegular() {
				serveFile(w, r, fsys, name, st)
				return
			}
		}
		// The research pages are a second build under research/, with their
		// own fallback page.
		if p == "/research" || strings.HasPrefix(p, "/research/") {
			if st, err := fs.Stat(fsys, "research/200.html"); err == nil && st.Mode().IsRegular() {
				serveFile(w, r, fsys, "research/200.html", st)
				return
			}
		}
		st, err := fs.Stat(fsys, "index.html")
		if err != nil {
			http.Error(w, "The web app is not built into this image. Build it with docker compose up --build.", http.StatusNotFound)
			return
		}
		serveFile(w, r, fsys, "index.html", st)
	})
}

// serveFile writes one file of the build with its cache rule: files under
// _app/immutable carry a content hash in their name and are kept for a
// year; everything else (index.html, fonts, the theme script) is checked
// again on each load.
func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string, st fs.FileInfo) {
	f, err := fsys.Open(name)
	if err != nil {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	defer f.Close()
	h := w.Header()
	if strings.HasPrefix(name, "_app/immutable/") || strings.HasPrefix(name, "research/_app/immutable/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	if h.Get("Referrer-Policy") == "" {
		h.Set("Referrer-Policy", "same-origin")
	}
	if strings.HasSuffix(name, ".html") {
		// The page's own CSP (script and style sources with hashes) is a meta
		// tag written by the build; framing can only be refused by a header.
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
	}
	rs, ok := f.(interface {
		Read([]byte) (int, error)
		Seek(int64, int) (int64, error)
	})
	if !ok {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	http.ServeContent(w, r, name, st.ModTime(), rs)
}

// teamScoped maps /api/t/{team}/<rest> onto /api/<rest> naming that team,
// the form the web app uses. The older forms (?team= and the X-Mandate-Team
// header) keep working; on this form the path's team wins over both.
func teamScoped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/api/t/")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		team, tail, _ := strings.Cut(rest, "/")
		if n, err := strconv.ParseInt(team, 10, 64); err != nil || n <= 0 || strconv.FormatInt(n, 10) != team {
			problem(w, http.StatusNotFound, "no_team", "There is no such team, or you are not a member of it.")
			return
		}
		r2 := r.Clone(r.Context())
		u := *r.URL
		u.Path = "/api/team"
		if tail != "" {
			u.Path = path.Clean("/api/" + tail)
		}
		if !strings.HasPrefix(u.Path, "/api/") || strings.HasPrefix(u.Path, "/api/t/") {
			problem(w, http.StatusNotFound, "not_found", "There is no page at this address.")
			return
		}
		u.RawPath = ""
		q := u.Query()
		if q.Has("team") {
			q.Del("team")
			u.RawQuery = q.Encode()
		}
		r2.URL = &u
		r2.RequestURI = u.RequestURI()
		r2.Header.Set("X-Mandate-Team", team)
		next.ServeHTTP(w, r2)
	})
}
