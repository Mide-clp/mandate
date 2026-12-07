package research

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// doorEngine is a stand-in engine that says back what reached it.
func doorEngine(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Errorf("a cookie reached the engine on %s", r.URL.Path)
		}
		if r.URL.Path == "/api/events" {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: one\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "engine=1")
		if r.URL.Path == "/api/subjects/none" {
			w.WriteHeader(http.StatusNotFound)
		}
		fmt.Fprintf(w, `{"path":%q,"query":%q,"auth":%q,"method":%q}`, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Method)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDoor(t *testing.T) {
	eng := doorEngine(t)
	seam := New(Config{BaseURL: eng.URL, Token: func() string { return token }})
	who := map[string]Who{"admin": {Signed: "WaLLetA", Admin: true}, "member": {Signed: "WaLLetB"}}
	d := &Door{Seam: seam,
		Who:        func(r *http.Request) Who { return who[r.Header.Get("X-Test-Who")] },
		SameOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") != "https://elsewhere.test" }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)

	do := func(method, path, as, origin string) (int, string) {
		req, _ := http.NewRequest(method, front.URL+path, strings.NewReader(`{}`))
		req.Header.Set("Cookie", "mandate_session=secret")
		req.Header.Set("Authorization", "Bearer from-the-browser")
		if as != "" {
			req.Header.Set("X-Test-Who", as)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s %s: the engine's cookie reached the browser", method, path)
		}
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, c := range []struct {
		method, path, as, origin string
		code                     int
		has                      string
	}{
		// reads of a coin's research: anyone, no token sent
		{"GET", "/api/research/subjects/abc/market?x=1&y=2", "", "", 200, `"auth":"","method":"GET","path":"/api/subjects/abc/market","query":"x=1&y=2"`},
		{"GET", "/api/research/bundles/b1", "", "", 200, `"/api/bundles/b1"`},
		// the live events, AI sessions and the engine's counts tell of every
		// job and coin: the operator only; to anyone else they do not exist (404)
		{"GET", "/api/research/events", "", "", 404, DoorNothing},
		{"GET", "/api/research/events", "member", "", 404, DoorNothing},
		{"GET", "/api/research/research/counts", "", "", 404, DoorNothing},
		{"GET", "/api/research/research/counts", "admin", "", 200, `"/api/research/counts"`},
		{"GET", "/api/research/runs/r1", "", "", 404, DoorNothing},
		{"GET", "/api/research/runs/r1", "member", "", 404, DoorNothing},
		{"GET", "/api/research/runs?subject_id=abc", "", "", 404, DoorNothing},
		{"GET", "/api/research/thesis", "", "", 404, DoorNothing},
		{"GET", "/api/research/healthz", "", "", 200, `"path":"/healthz"`},
		{"GET", "/api/research/subjects/none", "", "", 404, DoorNothing}, // the engine's status comes back, in the door's words
		{"GET", "/api/research/subjects/abc/cost", "", "", 404, DoorNothing},
		// every other read: the operator only
		{"GET", "/api/research/settings", "", "", 404, DoorNothing},
		{"GET", "/api/research/money/home", "member", "", 404, DoorNothing},
		{"GET", "/api/research/money/home", "admin", "", 200, `"/api/money/home"`},
		{"GET", "/api/research/runs/r1/retry", "", "", 404, DoorNothing},
		{"GET", "/api/research/controls", "", "", 404, DoorNothing},
		{"GET", "/api/research/stages", "", "", 404, DoorNothing},
		// a list of every coin's: the operator only; one coin's or one deep dive's: anyone
		{"GET", "/api/research/subjects", "", "", 404, DoorNothing},
		{"GET", "/api/research/bundles", "member", "", 404, DoorNothing},
		{"GET", "/api/research/bundles", "admin", "", 200, `"/api/bundles"`},
		{"GET", "/api/research/bundles?subject_id=abc", "", "", 200, `"query":"subject_id=abc"`},
		{"GET", "/api/research/evidence?run_id=r1", "", "", 200, `"/api/evidence"`},
		{"GET", "/api/research/evidence", "", "", 404, DoorNothing},
		{"GET", "/api/research/runs?wallet=WaLLetA", "", "", 404, DoorNothing},
		// the session: any signed-in wallet is signed in (it may ask); it
		// never says who is the operator, and nothing else is served there
		{"GET", "/api/research/session", "", "", 200, `{"signed_in":false,"writes_enabled"`},
		{"GET", "/api/research/session", "member", "", 200, `{"signed_in":true,"writes_enabled"`},
		{"GET", "/api/research/session", "admin", "", 200, `{"signed_in":true,"writes_enabled"`},
		{"POST", "/api/research/session", "admin", "", 403, DoorClosed},
		{"DELETE", "/api/research/session", "admin", "", 403, DoorClosed},
		// writes: the operator, with the engine's token added here
		{"POST", "/api/research/bundles/b1/retry", "", "", 404, DoorNothing},
		{"POST", "/api/research/bundles/b1/retry", "member", "", 404, DoorNothing},
		{"POST", "/api/research/bundles/b1/retry", "admin", "", 200, `"auth":"Bearer ` + token + `","method":"POST"`},
		{"PUT", "/api/research/controls/research", "admin", "https://elsewhere.test", 403, DoorForeign},
		// closed to everyone: adding coins, finding coins, themes, trading
		{"POST", "/api/research/watchlists/w1/items", "admin", "", 403, DoorClosed},
		{"POST", "/api/research/watchlist-items/i1/research", "admin", "", 403, DoorClosed},
		{"POST", "/api/research/themes", "admin", "", 403, DoorClosed},
		{"PUT", "/api/research/trading/policy", "admin", "", 403, DoorClosed},
		{"POST", "/api/research/lead/runs", "admin", "", 403, DoorClosed},
		// a question on a coin Mandate did not send: not for a plain wallet
		{"POST", "/api/research/subjects/abc/asks", "member", "", 403, DoorNotYours},
		{"POST", "/api/research/subjects/abc/asks", "", "", 401, DoorSignedOut},
		// addresses that try to step out
		{"GET", "/api/research/subjects/../settings", "", "", 404, DoorNothing},
		{"GET", "/api/research/subjects/%2e%2e/settings", "", "", 404, DoorNothing},
		{"GET", "/api/research//settings", "", "", 404, DoorNothing},
	} {
		code, body := do(c.method, c.path, c.as, c.origin)
		if code != c.code || !strings.Contains(body, c.has) {
			t.Errorf("%s %s as %q: got %d %s; want %d with %s", c.method, c.path, c.as, code, body, c.code, c.has)
		}
		if strings.Contains(body, "from-the-browser") {
			t.Errorf("%s %s: the browser's Authorization reached the engine", c.method, c.path)
		}
	}
}

func TestDoorStreamsEvents(t *testing.T) {
	eng := doorEngine(t)
	// the live events are for the operator (admin token)
	d := &Door{Seam: New(Config{BaseURL: eng.URL}), Who: func(*http.Request) Who { return Who{Signed: "admin", Admin: true} }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", front.URL+"/api/research/events?since=3", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 11)
	if _, err := io.ReadFull(resp.Body, buf); err != nil || string(buf) != "data: one\n\n" { // arrives while the stream is open
		t.Fatalf("got %q, %v", buf, err)
	}
}

func TestDoorAskOnOwnCoin(t *testing.T) {
	pool := testPool(t)
	eng := doorEngine(t)
	seam := New(Config{BaseURL: eng.URL, Token: func() string { return token }, Pool: pool})
	if _, err := pool.Exec(context.Background(), `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, 'sub-1', 'item-1', 'coin')`, mintA); err != nil {
		t.Fatal(err)
	}
	d := &Door{Seam: seam, Who: func(*http.Request) Who { return Who{Signed: "WaLLetB"} }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	for path, want := range map[string]int{"/api/research/subjects/sub-1/asks": 200, "/api/research/subjects/sub-2/asks": 403} {
		resp, err := http.Post(front.URL+path, "application/json", strings.NewReader(`{"question":"q"}`))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d %s", path, resp.StatusCode, b)
		}
		if want == 200 && !strings.Contains(string(b), "Bearer "+token) {
			t.Errorf("%s: no token: %s", path, b)
		}
	}
}

func TestDoorListsByWallet(t *testing.T) {
	var asked []string
	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		switch {
		case r.URL.Path == "/api/subjects":
			fmt.Fprint(w, `[{"id":"s1","name":"A"},{"id":"s2","name":"B"},{"id":"s3","name":"C"}]`)
		case r.URL.Query().Get("subject_id") == "s1":
			fmt.Fprint(w, `[{"id":"b1","started_at":"2026-01-02T00:00:00Z"}]`)
		case r.URL.Query().Get("subject_id") == "s3":
			fmt.Fprint(w, `[{"id":"b3","started_at":"2026-01-03T00:00:00Z"},{"id":"b2","started_at":"2026-01-01T00:00:00Z"}]`)
		default:
			fmt.Fprint(w, `[{"id":"every"}]`)
		}
	}))
	t.Cleanup(eng.Close)
	d := &Door{Seam: New(Config{BaseURL: eng.URL}),
		Subjects: func(_ context.Context, wallet string) []string {
			if wallet == "WaLLetA" {
				return []string{"s1", "s3"}
			}
			return nil
		},
		Who:   func(*http.Request) Who { return Who{Signed: "WaLLetA"} },
		Asked: func(context.Context, string) (int, int, bool) { return 2, 5, true }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	get := func(p string) string {
		resp, err := http.Get(front.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return strings.TrimSpace(string(b))
	}
	for p, want := range map[string]string{
		"/api/research/subjects?wallet=WaLLetA": `[{"id":"s1","name":"A"},{"id":"s3","name":"C"}]`,
		"/api/research/bundles?wallet=WaLLetA":  `[{"id":"b3","started_at":"2026-01-03T00:00:00Z"},{"id":"b1","started_at":"2026-01-02T00:00:00Z"},{"id":"b2","started_at":"2026-01-01T00:00:00Z"}]`,
		"/api/research/bundles?wallet=WaLLetB":  `[]`,
		"/api/research/subjects?wallet=WaLLetB": `[]`,
	} {
		if got := get(p); got != want {
			t.Errorf("%s:\n got %s\nwant %s", p, got, want)
		}
	}
	for _, a := range asked {
		if strings.Contains(a, "WaLLet") {
			t.Errorf("a wallet reached the engine: %s", a)
		}
	}
	if got := get("/api/research/session"); !strings.Contains(got, `"asks_today":2`) || !strings.Contains(got, `"asks_limit":5`) {
		t.Errorf("session: %s", got)
	}
}
