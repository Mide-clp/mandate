package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mide-clp/longtail-platform/go/fairuse"
)

// perVisitor allows one request a visitor, counted as the limits count them
// (fairuse.ClientIP).
func perVisitor() http.Handler {
	seen := map[string]bool{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := fairuse.ClientIP(r)
		if seen[ip] {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		seen[ip] = true
	})
}

func forwarded(h http.Handler, from string) int {
	r := httptest.NewRequest(http.MethodPost, "/api/checkups", nil)
	r.RemoteAddr = "172.18.0.1:40000" // the proxy, on the compose network
	r.Header.Set("X-Forwarded-For", from)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

// MANDATE_TRUST_PROXY=true: two visitors through the proxy get one
// allowance each. Off (the default): the forwarded header is ignored and
// they share the proxy's.
func TestTrustProxy(t *testing.T) {
	t.Setenv("MANDATE_TRUST_PROXY", "true")
	h := publicHandler(perVisitor())
	if a, b, a2 := forwarded(h, "203.0.113.7"), forwarded(h, "198.51.100.9"), forwarded(h, "203.0.113.7"); a != 200 || b != 200 || a2 != 429 {
		t.Fatalf("on: %d %d %d", a, b, a2)
	}
	t.Setenv("MANDATE_TRUST_PROXY", "")
	h = publicHandler(perVisitor())
	if a, b := forwarded(h, "203.0.113.7"), forwarded(h, "198.51.100.9"); a != 200 || b != 429 {
		t.Fatalf("off: %d %d", a, b)
	}
}
