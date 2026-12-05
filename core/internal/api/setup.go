package api

import (
	"net/http"
	"strings"
)

// SetupHandler serves a copy that is missing keys: GET /api/mode says
// setup and names them, every other API route answers 503, and the web
// app is served so every page can show the setup screen. Nothing here
// reads Solana or CoinGecko.
func SetupHandler(webDir string, mode func() Mode) http.Handler {
	s := &Server{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/mode", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, mode())
	})
	notReady := func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusServiceUnavailable, "setup", "Mandate is not set up yet.")
	}
	mux.HandleFunc("/api/", notReady)
	mux.HandleFunc("/internal/", notReady)
	if webDir != "" {
		mux.Handle("GET /", s.web(webDir))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/internal/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, r)
	})
}
