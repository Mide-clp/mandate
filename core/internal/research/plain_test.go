package research

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A wallet that is not an admin reads no cost, no AI model and none of the
// engine's own error text; an admin wallet reads the answer as it is.
func TestPlainAnswers(t *testing.T) {
	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/bundles/b9":
			_, _ = io.WriteString(w, `{"quote":{"enabled":true,"budget_usd":1,"cap_usd":0.1,"estimates":{"plain":0.03},"resets_at":"00:00 UTC"},
				"asks":[{"id":"a1","question":"Why?","status":"failed","est_cost_usd":0.03,"cost_usd":"0.01","model":"gemini-x",
				"error":"the answer would cost more than this question's cap of $0.10 on gemini-x","answer":{"text":"ok","price_usd":2.5}}]}`)
		case "/api/bundles/boom":
			w.WriteHeader(500)
			_, _ = io.WriteString(w, `{"error":"database error"}`)
		case "/api/subjects/s1/market":
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":"This coin has no price yet."}`)
		case "/api/subjects/s1/finding":
			w.WriteHeader(409)
			_, _ = io.WriteString(w, `{"error":"over the stage budget of $2.00"}`)
		case "/api/reports/text":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "Traceback (most recent call last)")
		}
	}))
	t.Cleanup(eng.Close)
	admin := false
	d := &Door{Seam: New(Config{BaseURL: eng.URL}), Who: func(*http.Request) Who {
		if admin {
			return Who{Signed: "admin", Admin: true}
		}
		return Who{}
	}}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	get := func(path string) (int, string) {
		resp, err := http.Get(front.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	code, body := get("/api/research/bundles/b9")
	for _, bad := range []string{"cost", "budget", "cap_usd", "estimates", "gemini", "model", "$0.10"} {
		if strings.Contains(body, bad) {
			t.Errorf("a visitor reads %q: %s", bad, body)
		}
	}
	var out struct {
		Quote map[string]any
		Asks  []map[string]any
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || code != 200 || out.Quote["enabled"] != true || out.Quote["resets_at"] != "00:00 UTC" ||
		len(out.Asks) != 1 || out.Asks[0]["question"] != "Why?" || out.Asks[0]["error"] != DoorUnfinish ||
		out.Asks[0]["answer"].(map[string]any)["price_usd"].(float64) != 2.5 {
		t.Fatalf("visitor answer %d %s (%v)", code, body, err)
	}
	for path, want := range map[string]string{
		"/api/research/bundles/boom":        `502 {"error":"` + DoorTrouble + `","sentence":"` + DoorTrouble + `"}`,
		"/api/research/subjects/s1/market":  `400 {"error":"This coin has no price yet.","sentence":"This coin has no price yet."}`,
		"/api/research/subjects/s1/finding": `409 {"error":"` + DoorTrouble + `","sentence":"` + DoorTrouble + `"}`,
		"/api/research/reports/text":        `502 {"error":"` + DoorTrouble + `","sentence":"` + DoorTrouble + `"}`,
	} {
		code, body := get(path)
		if got := strings.TrimSpace(strings.Join([]string{http.StatusText(0), ""}, "") + itoa(code) + " " + body); got != want {
			t.Errorf("%s: got %s; want %s", path, got, want)
		}
	}
	admin = true
	if _, body := get("/api/research/bundles/b9"); !strings.Contains(body, `"model":"gemini-x"`) || !strings.Contains(body, "cap of $0.10") {
		t.Fatalf("an admin wallet reads the answer changed: %s", body)
	}
	if code, body := get("/api/research/bundles/boom"); code != 500 || !strings.Contains(body, "database error") {
		t.Fatalf("an admin wallet's failure: %d %s", code, body)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// A question and its answer are read by the wallet that asked, and by
// nobody else (an admin wallet reads the whole list).
func TestQuestionsAreTheAskers(t *testing.T) {
	pool := testPool(t)
	n := 0
	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost:
			n++
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"ask":{"id":"a`+itoa(n)+`","question":"q"},"line":"Question sent. The answer will appear on this page."}`)
		case r.URL.Path == "/api/subjects/sub-1/asks":
			_, _ = io.WriteString(w, `{"open":true,"asks":[{"id":"a1","question":"first"},{"id":"a2","question":"second"}]}`)
		default:
			_, _ = io.WriteString(w, `{"id":"one"}`)
		}
	}))
	t.Cleanup(eng.Close)
	if _, err := pool.Exec(context.Background(), `insert into mandate.research_subject (mint, subject_id, item_id, via) values ('Tok1111111111111111111111111111111111111111', 'sub-1', 'i1', 'coin')`); err != nil {
		t.Fatal(err)
	}
	seam := New(Config{BaseURL: eng.URL, Token: func() string { return "tok" }, Pool: pool})
	who := map[string]Who{"b": {Signed: "WaLLetB"}, "c": {Signed: "WaLLetC"}, "admin": {Signed: "WaLLetA", Admin: true}}
	d := &Door{Seam: seam, Who: func(r *http.Request) Who { return who[r.Header.Get("X-Test-Who")] }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	do := func(method, path, as string) (int, string) {
		req, _ := http.NewRequest(method, front.URL+path, strings.NewReader(`{"question":"q"}`))
		req.Header.Set("X-Test-Who", as)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, strings.TrimSpace(string(b))
	}
	if c, body := do("POST", "/api/research/subjects/sub-1/asks", "b"); c != 201 || !strings.Contains(body, `"id":"a1"`) {
		t.Fatalf("b asks: %d %s", c, body)
	}
	if c, body := do("POST", "/api/research/subjects/sub-1/asks", "c"); c != 201 || !strings.Contains(body, `"id":"a2"`) {
		t.Fatalf("c asks: %d %s", c, body)
	}
	for as, want := range map[string]string{
		"b":     `{"asks":[{"id":"a1","question":"first"}],"open":true}`,
		"c":     `{"asks":[{"id":"a2","question":"second"}],"open":true}`,
		"":      `{"asks":[],"open":false}`,
		// an admin wallet sees only its own (none) on Research; every
		// wallet's only from the console, with all=1
		"admin": `{"asks":[],"open":false}`,
	} {
		if c, body := do("GET", "/api/research/subjects/sub-1/asks", as); c != 200 || body != want {
			t.Errorf("list as %q: %d %s", as, c, body)
		}
	}
	if c, body := do("GET", "/api/research/subjects/sub-1/asks?all=1", "admin"); c != 200 || body != `{"open":true,"asks":[{"id":"a1","question":"first"},{"id":"a2","question":"second"}]}` {
		t.Errorf("all as admin: %d %s", c, body)
	}
	for as, want := range map[string]string{"b": `{"asks":[{"id":"a1","question":"first"}],"open":true}`, "": `{"asks":[],"open":false}`} {
		if c, body := do("GET", "/api/research/subjects/sub-1/asks?all=1", as); c != 200 || body != want {
			t.Errorf("all as %q: %d %s", as, c, body)
		}
	}
	for as, want := range map[string]int{"b": 200, "c": 404, "": 404, "admin": 404} {
		if c, body := do("GET", "/api/research/asks/a1", as); c != want {
			t.Errorf("a1 as %q: %d %s", as, c, body)
		}
		if c, _ := do("GET", "/api/research/asks/a1?all=1", as); as != "admin" && as != "b" && c != 404 {
			t.Errorf("a1 all=1 as %q: %d", as, c)
		}
	}
	if c, body := do("GET", "/api/research/asks/a1?all=1", "admin"); c != 200 {
		t.Errorf("a1 all=1 as admin: %d %s", c, body)
	}
	// the wallet is kept as a hash only
	var raw int
	_ = pool.QueryRow(context.Background(), `select count(*) from mandate.research_ask where wallet_hash like 'WaLLet%'`).Scan(&raw)
	if raw != 0 {
		t.Fatal("the wallet's address is stored")
	}
}
