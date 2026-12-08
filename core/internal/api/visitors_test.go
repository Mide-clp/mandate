package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/visitor"
)

func TestVisitorLimitsNeutralLines(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s := &Server{Visitors: fairuse.New(nil, map[string]fairuse.Limit{
		useLookup: {PerDay: 2},
		useRead:   {PerMinute: 1, Burst: 1},
		useSignIn: {PerMinute: 60, Burst: 60},
	}).WithClock(func() time.Time { return now })}
	reached := 0
	h := s.visitors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached++
		if r.URL.Path == "/auth/nonce" {
			w.Header().Set("Retry-After", "9")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"too many sign-in attempts from this network; try again in 9 s"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	do := func(method, path, ip string) (int, map[string]string) {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	for i := 0; i < 2; i++ {
		if code, _ := do("GET", "/api/coin/BONK", "203.0.113.1"); code != 200 {
			t.Fatalf("lookup %d: %d", i, code)
		}
	}
	code, out := do("GET", "/api/wallets/abc", "203.0.113.1")
	if code != 429 || out["sentence"] != LineDaily || out["resets_at"] == "" {
		t.Fatalf("daily: %d %v", code, out)
	}
	// Another visitor has its own allowance.
	if code, _ := do("GET", "/api/coin/BONK", "203.0.113.2"); code != 200 {
		t.Fatalf("other visitor: %d", code)
	}
	if code, _ := do("GET", "/api/record", "203.0.113.3"); code != 200 {
		t.Fatal("first read refused")
	}
	if code, out := do("GET", "/api/record", "203.0.113.3"); code != 429 || out["sentence"] != LineTryLater {
		t.Fatalf("rate: %d %v", code, out)
	}
	// The web app's files are not counted.
	for i := 0; i < 5; i++ {
		if code, _ := do("GET", "/assets/app.js", "203.0.113.3"); code != 200 {
			t.Fatal("static file refused")
		}
	}
	// The platform's sign-in refusal reads as the neutral line.
	if code, out := do("POST", "/auth/nonce", "203.0.113.4"); code != 429 || out["sentence"] != LineTryLater || strings.Contains(out["error"], " ") {
		t.Fatalf("sign-in: %d %v", code, out)
	}
}

// A request with the admin token (the operator's own check, with curl)
// counts against no visitor's share; a wrong token is any visitor.
func TestOperatorPassesVisitorLimits(t *testing.T) {
	tok := strings.Repeat("k", AdminTokenMin)
	s := &Server{AdminToken: func() string { return tok }, Visitors: fairuse.New(nil, map[string]fairuse.Limit{useLookup: {PerDay: 1}})}
	op := false
	h := s.visitors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op = visitor.Operator(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	do := func(bearer string) int {
		r := httptest.NewRequest("GET", "/api/coin/BONK", nil)
		r.RemoteAddr = "127.0.0.1:1234"
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if do("") != 200 || op {
		t.Fatal("first lookup")
	}
	if do("") != 429 || do(strings.Repeat("x", AdminTokenMin)) != 429 {
		t.Fatal("past the day's lookups, a visitor or a wrong token still opens")
	}
	for i := 0; i < 3; i++ {
		if do(tok) != 200 || !op {
			t.Fatalf("operator %d refused", i)
		}
	}
}

func TestLimitLineHasNoCounts(t *testing.T) {
	for _, le := range []*fairuse.LimitError{nil, {Daily: true, Message: "Today's allowance of 48 check requests is used up."}, {Message: "Too many check requests just now."}} {
		l := LimitLine(le)
		if l != LineTryLater && l != LineDaily {
			t.Fatalf("line %q", l)
		}
	}
}

func TestAIGate(t *testing.T) {
	open, handed := true, 0
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/notes/claim" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h := AIGate(func(context.Context) bool { return open }, func(context.Context) { handed++ }, inner)
	post := func(path string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		return w.Code
	}
	if post("/internal/notes/claim") != 200 || handed != 1 {
		t.Fatal("claim not handed out")
	}
	if post("/internal/runs/claim") != 204 || handed != 1 {
		t.Fatal("an empty queue was counted")
	}
	open = false
	if post("/internal/notes/claim") != 204 || handed != 1 {
		t.Fatal("claim handed out past the ceiling")
	}
	if post("/internal/costs") != 204 {
		t.Fatal("non-claim route gated")
	}
}

// A signed-out try at a note or a question reaches the route (which says
// "sign in") and never uses the day's notes or questions.
func TestSignedOutNoteIsNotCounted(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	s := &Server{Visitors: fairuse.New(nil, map[string]fairuse.Limit{
		useNote: {PerDay: 1},
		useAsk:  {PerDay: 1},
		useRead: {PerMinute: 60, Burst: 60},
	}).WithClock(func() time.Time { return now })}
	reached := 0
	h := s.visitors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	for i := 0; i < 3; i++ {
		for _, p := range []string{"/api/coin/BONK/note", "/api/coin/BONK/asks"} {
			r := httptest.NewRequest("POST", p, nil)
			r.RemoteAddr = "203.0.113.9:1234"
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("try %d on %s: %d, want the route's own answer", i, p, w.Code)
			}
		}
	}
	if reached != 6 {
		t.Fatalf("reached the route %d times", reached)
	}
}

// A signed-out resolve is never counted against the daily lookups here; the
// resolve handler counts only a brand-new address itself.
func TestResolveIsNotALookup(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/resolve?q=orca", nil)
	if u := visitorUse(r); u != useRead {
		t.Fatalf("resolve counts as %q", u)
	}
}
