package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/internal/notes"
)

// The one-word check, against a fake provider (never a real AI call): one
// tiny request with the key in a header; 403 means still turning requests
// away, any other failure is no answer either way.
func TestGeminiCheckFake(t *testing.T) {
	t.Setenv("MANDATE_KEYS_DIR", t.TempDir())
	t.Setenv("MANDATE_GEMINI_API_KEY", "test-value")
	status := http.StatusForbidden
	var body, auth, url string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body, auth, url = string(b), r.Header.Get("Authorization"), r.URL.String()
		w.WriteHeader(status)
	}))
	defer srv.Close()
	check := geminiCheck(notes.DB{}, srv.URL, srv.Client())
	ok, err := check(context.Background())
	if ok || err != nil {
		t.Fatalf("403: %v %v", ok, err)
	}
	if !strings.Contains(body, `"max_tokens":1`) || auth != "Bearer test-value" || strings.Contains(url, "test-value") {
		t.Fatalf("request: %s %q %s", body, auth, url)
	}
	status = http.StatusServiceUnavailable
	if ok, err := check(context.Background()); ok || err == nil {
		t.Fatalf("503: %v %v", ok, err)
	}
}
