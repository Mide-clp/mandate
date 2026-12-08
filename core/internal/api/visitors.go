package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/visitor"
)

// The lines a person sees at a limit: which of today's limits was reached,
// in plain words, never a count or what the visitor did before. The reset
// time is resets_at, which the page shows in local time.
const (
	LineTryLater = "Try again later."
	LineDaily    = "You've reached today's limit for lookups."
)

// dailyLines names each daily limit; a resource without one reads LineDaily.
var dailyLines = map[string]string{
	useLookup:   LineDaily,
	useSignIn:   "You've reached today's limit for sign-in attempts.",
	useWrite:    "You've reached today's limit for changes.",
	useNote:     "You've reached today's limit for new notes.",
	UseResearch: "You've reached today's limit for research in depth.",
	useAsk:      "You've reached today's limit for questions.",
}

// LimitLine is the line for a refusal by a limit.
func LimitLine(le *fairuse.LimitError) string {
	if le != nil && le.Daily {
		if l, ok := dailyLines[le.Resource]; ok {
			return l
		}
		return LineDaily
	}
	return LineTryLater
}

// NextReset is the next 00:00 UTC after now, when every daily limit starts again.
func NextReset(now time.Time) time.Time {
	return now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
}

// writeLimit answers 429 with Retry-After and the neutral line.
func writeLimit(w http.ResponseWriter, le *fairuse.LimitError) {
	secs := 1
	if le != nil {
		secs = max(1, int(le.RetryAfter.Seconds())+1)
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	// daily: the refusal lasts until resets_at (00:00 UTC), not a moment
	out := struct {
		Problem
		Daily    bool       `json:"daily"`
		ResetsAt *time.Time `json:"resets_at,omitempty"`
	}{Problem: Problem{Error: "limit", Sentence: LimitLine(le)}}
	if le != nil && le.Daily {
		r := NextReset(time.Now())
		out.Daily, out.ResetsAt = true, &r
	}
	writeJSON(w, http.StatusTooManyRequests, out)
}

// Visitor resources: every public request is one use of one of them, by
// the visitor (a keyed hash of its address, read after BehindProxy) and,
// when signed in, by the wallet too.
const (
	useRead   = "visitor_read"   // pages that read only what Mandate stored
	useLookup = "visitor_lookup" // pages that may ask CoinGecko or Solana
	useSignIn = "visitor_signin" // sign-in attempts
	useWrite  = "visitor_write"  // every change (team, rules, check-ups)
	useNote   = "visitor_note"   // starting a coin's note (AI work)
	// UseResearch is a coin new to the research engine, brought by a visitor.
	UseResearch = "visitor_research"
	useAsk      = "visitor_ask" // a question about a coin (AI work)
	// UseAsk is a question about a coin.
	UseAsk = useAsk
	// UseLookup is a page that may ask CoinGecko or Solana.
	UseLookup = useLookup
	// UseNote is starting a coin's note, by the route or for an entered wallet.
	UseNote = useNote
)

// VisitorLimits are what one visitor, and one signed-in wallet, may use.
var VisitorLimits = map[string]fairuse.Limit{
	useRead:   {PerMinute: 300, Burst: 150},              // every page asks who is signed in; an office shares one address
	useLookup: {PerMinute: 120, Burst: 60, PerDay: 2000}, // a coin page makes several reads, and an office shares one address
	useSignIn: {PerMinute: 10, Burst: 5, PerDay: 100},
	useWrite:  {PerMinute: 30, Burst: 15, PerDay: 1000},
	useNote:   {PerMinute: 3, Burst: 3, PerDay: 10},
	// a deep dive costs more than a note: 3 new coins a signed-in wallet a day
	UseResearch: {PerMinute: 3, Burst: 3, PerDay: 3},
	useAsk:      {PerMinute: 2, Burst: 2, PerDay: 5},
}

// visitorUse is the resource a request uses, "" for none (the web app's
// files and the worker's /internal routes, which have their own bounds).
func visitorUse(r *http.Request) string {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/auth/") || p == "/api/session":
		if r.Method == http.MethodGet {
			return useRead
		}
		return useSignIn
	case !strings.HasPrefix(p, "/api/"):
		return ""
	case r.Method == http.MethodPost && strings.HasPrefix(p, "/api/coin/") && strings.HasSuffix(p, "/note"):
		return useNote
	case r.Method == http.MethodPost && strings.HasPrefix(p, "/api/coin/") && strings.HasSuffix(p, "/asks"):
		return useAsk
	case strings.HasPrefix(p, "/api/coin/") && strings.HasSuffix(p, "/dive"):
		// POST: a dive started takes one of the wallet's UseResearch inside
		// the route; a coin being researched or researched in the last
		// three days costs nothing. GET is the progress a page reads again
		// while the research runs.
		return useRead
	case r.Method == http.MethodPost && strings.HasPrefix(p, "/api/research/subjects/") && strings.HasSuffix(p, "/asks"):
		return useAsk
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		return useWrite
	}
	// the paste box counts only texts new to the visitor and to Mandate,
	// in its own day's count, and answers known ones at the limit
	if p == "/api/resolve" {
		return useRead
	}
	for _, pre := range []string{"/api/coin/", "/api/coins/", "/api/search", "/api/wallets/", "/api/watch/", "/api/squads/"} {
		if strings.HasPrefix(p, pre) {
			return useLookup
		}
	}
	return useRead
}

// visitors bounds every public request per visitor and per signed-in
// wallet before it reaches a route. Behind a proxy the handler is wrapped
// in fairuse.BehindProxy first, so the address is the real visitor's.
func (s *Server) visitors(next http.Handler) http.Handler {
	if s.Visitors == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		use := visitorUse(r)
		if use == "" {
			next.ServeHTTP(w, r)
			return
		}
		subjects := []string{"ip:" + s.keyed("visitor", fairuse.ClientIP(r))}
		if s.Guard != nil {
			if id, ok := s.Guard.Identify(r); ok && id.Subject != "" {
				subjects = append(subjects, "user:"+id.Subject)
			}
		}
		// Starting a note and asking a question are for a signed-in wallet:
		// signed out, the route answers "sign in", and the try counts as a
		// plain read, not against the day's notes or questions.
		if (use == useNote || use == useAsk) && len(subjects) == 1 {
			use = useRead
		}
		// The operator's own checks (the admin token on the request, with
		// curl; the app never sends it) count against no visitor's share.
		if s.Operator(r) {
			r = r.WithContext(visitor.AsOperator(visitor.With(r.Context(), subjects)))
			next.ServeHTTP(w, r)
			return
		}
		for _, sub := range subjects {
			if err := s.Visitors.Take(r.Context(), sub, use); err != nil {
				var le *fairuse.LimitError
				if errors.As(err, &le) {
					writeLimit(w, le)
					return
				}
				// The count could not be read: refuse rather than call
				// a provider unbounded.
				writeLimit(w, nil)
				return
			}
		}
		r = r.WithContext(visitor.With(r.Context(), subjects))
		if use == useSignIn {
			next.ServeHTTP(&neutral429{ResponseWriter: w}, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// neutral429 replaces the body of a 429 from the platform's sign-in routes
// with the neutral line, keeping its Retry-After.
type neutral429 struct {
	http.ResponseWriter
	swallow bool
}

func (n *neutral429) WriteHeader(code int) {
	if code != http.StatusTooManyRequests {
		n.ResponseWriter.WriteHeader(code)
		return
	}
	n.swallow = true
	n.Header().Del("Content-Length")
	problem(n.ResponseWriter, code, "limit", LineTryLater)
}

func (n *neutral429) Write(b []byte) (int, error) {
	if n.swallow {
		return len(b), nil
	}
	return n.ResponseWriter.Write(b)
}

// AIGate holds back the worker's AI work (every POST .../claim under
// /internal/) while allow says no: the worker is told there is nothing to
// do, as when the queue is empty, and asks again later. done is told of
// each item handed out.
func AIGate(allow func(context.Context) bool, done func(context.Context), next http.Handler) http.Handler {
	if allow == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/claim") {
			next.ServeHTTP(w, r)
			return
		}
		if !allow(r.Context()) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.code == http.StatusOK && done != nil {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			done(ctx)
			cancel()
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.code == 0 {
		s.code = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}
