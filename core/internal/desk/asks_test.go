package desk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/research"
)

func TestAsks(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	signed := ""
	var asked []string
	result := error(nil)
	a := &Asker{Desk: s, Signed: func(*http.Request) string { return signed },
		Ask: func(ctx context.Context, mint, q, _ string) error { asked = append(asked, mint+" "+q); return result }}
	srv := httptest.NewServer(a.WithAsks(s.Handler()))
	defer srv.Close()
	post := func(body string) int {
		resp, err := http.Post(srv.URL+"/api/coin/"+mintA+"/asks", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := post(`{"question":"Who holds most of it?"}`); c != http.StatusUnauthorized || len(asked) != 0 {
		t.Fatalf("not signed in: %d %v", c, asked)
	}
	signed = "someone"
	if c := post(`{"question":"?"}`); c != http.StatusBadRequest {
		t.Fatalf("too short: %d", c)
	}
	if c := post(`{"question":"` + strings.Repeat("a", 401) + `"}`); c != http.StatusBadRequest {
		t.Fatalf("too long: %d", c)
	}
	if c := post(`{"question":"Who holds most of it?"}`); c != http.StatusCreated || len(asked) != 1 || asked[0] != mintA+" Who holds most of it?" {
		t.Fatalf("asked: %d %v", c, asked)
	}
	result = research.ErrNotSent
	if c := post(`{"question":"And now?"}`); c != http.StatusConflict {
		t.Fatalf("not in the engine: %d", c)
	}
	result = research.Refused{Code: http.StatusTooManyRequests, Text: "daily question budget"}
	if c := post(`{"question":"And now?"}`); c != http.StatusTooManyRequests {
		t.Fatalf("engine limit: %d", c)
	}
	result = research.Refused{Code: http.StatusServiceUnavailable, Text: "asks are off"}
	if c := post(`{"question":"And now?"}`); c != http.StatusServiceUnavailable {
		t.Fatalf("engine off: %d", c)
	}
	// GET still reaches the desk
	resp, err := http.Get(srv.URL + "/api/coin/" + mintA)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("get %v %v", resp, err)
	}
	resp.Body.Close()
}
