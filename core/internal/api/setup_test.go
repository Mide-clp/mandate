package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A copy missing keys answers GET /api/mode with the setup screen's keys and
// every other API route with 503 "setup".
func TestSetupHandler(t *testing.T) {
	web := t.TempDir()
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte("<!doctype html><title>Mandate</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := SetupHandler(web, func() Mode {
		return Mode{Mode: "setup", Setup: &SetupMode{Where: "data/keys", Keys: []SetupKey{{File: "coingecko_api_key", Name: "CoinGecko key", State: "missing"}}}}
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/mode", nil))
	var m Mode
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &m) != nil || m.Mode != "setup" || m.Setup == nil || m.Setup.Keys[0].State != "missing" {
		t.Fatalf("mode: %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{"/api/me", "/api/vault", "/api/checkups", "/internal/notes"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		var e map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		if rec.Code != http.StatusServiceUnavailable || e["error"] != "setup" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %v", p, rec.Code, e)
		}
	}
	// every page is the web app, which shows the setup screen
	for _, p := range []string{"/", "/record", "/t/1/controls"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Mandate</title>") {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
}
