package research

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// The door's sentences.
const (
	DoorSignedOut = "Sign in with a wallet to do this."
	DoorNotYours  = "This is open to admin wallets only."
	DoorClosed    = "This is not open on Mandate."
	DoorNothing   = "There is nothing here."
	DoorDown      = "Mandate could not reach its research just now. Try again in a minute."
	DoorForeign   = "This request did not come from Mandate's pages."
)

// Who says who sent a request.
type Who struct {
	// Signed is the signed-in wallet, or "".
	Signed string
	// Admin is true for a wallet that runs this Mandate.
	Admin bool
}

// Door is the one way from a browser to the research engine:
// /api/research/{rest} is passed to the engine's /api/{rest} as it is, with
// the query, and the engine's status and body come back as they are.
//
//   - GET /api/research/session answers {signed_in, writes_enabled} for
//     this browser; nothing else under session is served.
//   - GET /api/research/healthz is the engine's /healthz.
//   - A read of a coin's research (PublicRead) is open to anyone.
//   - A signed-in wallet may ask a question on a coin Mandate sent
//     (POST subjects/{id}/asks).
//   - Every other read and every other write is for an admin wallet. The
//     engine's write token is added here, for those writes only; a browser
//     never holds it, and its cookies and sign-in never reach the engine.
//   - A write that would add a coin outside Mandate's rules, or switch on
//     finding coins, themes or trading, is refused for everyone (Closed).
type Door struct {
	Seam *Seam
	// Who identifies the request; nil: everyone is signed out.
	Who func(r *http.Request) Who
	// SameOrigin says whether a write came from Mandate's own pages; nil:
	// not checked.
	SameOrigin func(r *http.Request) bool
}

// Prefix is where the door is served.
const Prefix = "/api/research/"

// PublicRead says whether GET {rest} is open to anyone: one coin's
// research, a deep dive, a run, a report, a question, the lists of those,
// and the engine's live events.
func PublicRead(rest string) bool {
	if strings.HasSuffix(rest, "/retry") {
		return false
	}
	switch rest {
	case "healthz", "events", "stages", "research/counts", "bundles", "evidence", "runs", "reports", "thesis", "thesis/states", "subjects":
		return true
	}
	for _, pre := range []string{"subjects/", "reports/", "bundles/", "runs/", "asks/", "thesis/", "stages/",
		"portfolio/price-history/", "portfolio/assets/", "portfolio/positions/"} {
		if strings.HasPrefix(rest, pre) && len(rest) > len(pre) {
			return true
		}
	}
	return false
}

// Closed says whether a write to {rest} is refused for everyone: Mandate
// alone sends coins to the engine (inside its rules and daily count), and
// it never finds coins, follows themes or trades.
func Closed(rest string) bool {
	for _, pre := range []string{"session", "watchlists", "watchlist-items", "themes", "theme-categories", "lead", "candidates",
		"picks", "signoff", "trading", "platform/apps", "portfolio/holdings", "portfolio/portfolios"} {
		if rest == pre || strings.HasPrefix(rest, pre+"/") {
			return true
		}
	}
	return false
}

// askOn returns the subject of POST subjects/{id}/asks, or "".
func askOn(method, rest string) string {
	if method != http.MethodPost || !strings.HasPrefix(rest, "subjects/") || !strings.HasSuffix(rest, "/asks") {
		return ""
	}
	id := strings.TrimSuffix(strings.TrimPrefix(rest, "subjects/"), "/asks")
	if id == "" || strings.Contains(id, "/") {
		return ""
	}
	return id
}

// Knows says whether Mandate sent the subject to the engine.
func (s *Seam) Knows(ctx context.Context, subjectID string) bool {
	if s == nil || s.cfg.Pool == nil || subjectID == "" {
		return false
	}
	var n int
	err := s.cfg.Pool.QueryRow(ctx, `select count(*) from mandate.research_subject where subject_id = $1`, subjectID).Scan(&n)
	return err == nil && n > 0
}

// Handler serves the door.
func (d *Door) Handler() http.Handler {
	base, err := url.Parse(strings.TrimRight(d.Seam.cfg.BaseURL, "/"))
	if err != nil || base.Host == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { doorSay(w, http.StatusServiceUnavailable, DoorDown) })
	}
	type ctxKey struct{}
	type target struct {
		path  string
		write bool
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			t := pr.In.Context().Value(ctxKey{}).(target)
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = base.Scheme, base.Host, base.Host
			pr.Out.URL.Path, pr.Out.URL.RawPath = t.path, ""
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			// nothing of the browser's sign-in reaches the engine
			h := http.Header{}
			for _, k := range []string{"Accept", "Content-Type", "Content-Length", "Last-Event-ID", "Cache-Control", "If-None-Match"} {
				if v := pr.In.Header.Get(k); v != "" {
					h.Set(k, v)
				}
			}
			if t.write {
				if tok := d.Seam.token(); tok != "" {
					h.Set("Authorization", "Bearer "+tok)
				}
			}
			pr.Out.Header = h
		},
		FlushInterval: -1, // live events go out as they come
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Access-Control-Allow-Origin")
			resp.Header.Del("Access-Control-Allow-Credentials")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() != nil {
				return // the reader went away
			}
			log.Printf("research: door: %s", clients.RedactText(err.Error()))
			doorSay(w, http.StatusBadGateway, DoorDown)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, Prefix) || path.Clean(p) != p || strings.Contains(p, "..") || strings.ContainsAny(p, "\\%") {
			doorSay(w, http.StatusNotFound, DoorNothing)
			return
		}
		rest := strings.TrimPrefix(p, Prefix)
		var who Who
		if d.Who != nil {
			who = d.Who(r)
		}
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		if rest == "session" && read {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]bool{"signed_in": who.Admin, "writes_enabled": d.Seam.token() != ""})
			return
		}
		switch {
		case read && (PublicRead(rest) || who.Admin):
		case read && who.Signed == "":
			doorSay(w, http.StatusUnauthorized, DoorSignedOut)
			return
		case read:
			doorSay(w, http.StatusForbidden, DoorNotYours)
			return
		case r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch && r.Method != http.MethodDelete:
			doorSay(w, http.StatusMethodNotAllowed, DoorNothing)
			return
		case Closed(rest):
			doorSay(w, http.StatusForbidden, DoorClosed)
			return
		case d.SameOrigin != nil && !d.SameOrigin(r):
			doorSay(w, http.StatusForbidden, DoorForeign)
			return
		case who.Signed == "":
			doorSay(w, http.StatusUnauthorized, DoorSignedOut)
			return
		case who.Admin:
		case askOn(r.Method, rest) != "" && d.Seam.Knows(r.Context(), askOn(r.Method, rest)):
		default:
			doorSay(w, http.StatusForbidden, DoorNotYours)
			return
		}
		t := target{path: "/api/" + rest, write: !read}
		if rest == "healthz" {
			t.path = "/healthz"
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, t)))
	})
}

func doorSay(w http.ResponseWriter, code int, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": sentence})
}
