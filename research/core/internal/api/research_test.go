package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResearchCountsRoute(t *testing.T) {
	mux := http.NewServeMux()
	(&Server{}).researchRoutes(mux)
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/api/research/counts", nil))
	if pattern != "GET /api/research/counts" {
		t.Fatalf("pattern = %q", pattern)
	}
	_, pattern = mux.Handler(httptest.NewRequest(http.MethodPost, "/api/research/counts", nil))
	if pattern == "GET /api/research/counts" {
		t.Fatal("the counts route must be read only")
	}
	for _, col := range []string{"subjects_by_status", "candidates_by_status", "evidence_for", "evidence_by_reliability", "runs_code", "bundles_by_status"} {
		if !strings.Contains(researchCountsSQL, " as "+col) {
			t.Fatalf("counts query lacks %s", col)
		}
	}
}
