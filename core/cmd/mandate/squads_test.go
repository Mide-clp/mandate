package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/mide-clp/mandate/internal/api"
)

// The treasury's coins with a broken condition are read from the coin
// research served in this process; a read that fails gives no tie.
func TestBrokenOn(t *testing.T) {
	var asked string
	srv := &api.Server{Desk: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path + "?" + r.URL.RawQuery
		_, _ = w.Write([]byte(`{"broken":[{"mint":"a","line":"A condition on AAA broke: first."},{"mint":"a","line":"second"},{"mint":"b","line":""}],"close":[]}`))
	})}
	got := brokenOn(context.Background(), srv, []string{"a", "b"})
	if asked != "/api/coin/broken?mints=a%2Cb" || len(got) != 1 || got["a"] != "A condition on AAA broke: first." {
		t.Fatalf("asked %q, got %v", asked, got)
	}
	srv.Desk = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	if got := brokenOn(context.Background(), srv, []string{"a"}); len(got) != 0 {
		t.Fatalf("a failed read gave ties: %v", got)
	}
	if got := brokenOn(context.Background(), &api.Server{}, []string{"a"}); len(got) != 0 {
		t.Fatalf("no coin research gave ties: %v", got)
	}
}
