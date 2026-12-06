package research

import (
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
		case "/api/subjects/s1/asks":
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
	code, body := get("/api/research/subjects/s1/asks")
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
		"/api/research/bundles/boom":        `502 {"error":"` + DoorTrouble + `"}`,
		"/api/research/subjects/s1/market":  `400 {"error":"This coin has no price yet."}`,
		"/api/research/subjects/s1/finding": `409 {"error":"` + DoorTrouble + `"}`,
		"/api/research/reports/text":        `502 {"error":"` + DoorTrouble + `"}`,
	} {
		code, body := get(path)
		if got := strings.TrimSpace(strings.Join([]string{http.StatusText(0), ""}, "") + itoa(code) + " " + body); got != want {
			t.Errorf("%s: got %s; want %s", path, got, want)
		}
	}
	admin = true
	if _, body := get("/api/research/subjects/s1/asks"); !strings.Contains(body, `"model":"gemini-x"`) || !strings.Contains(body, "cap of $0.10") {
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
