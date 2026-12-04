package fairuse

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBehindProxy(t *testing.T) {
	var got string
	h := BehindProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))
	for _, c := range []struct{ remote, xff, want string }{
		{"127.0.0.1:5000", "203.0.113.7", "203.0.113.7"},                // the edge on this host
		{"172.18.0.1:5000", "198.51.100.2, 203.0.113.7", "203.0.113.7"}, // Docker's gateway; the last entry is the proxy's
		{"[::1]:5000", "2001:db8::5", "2001:db8::5"},
		{"203.0.113.9:5000", "198.51.100.2", "203.0.113.9"}, // a public caller cannot name another address
		{"127.0.0.1:5000", "", "127.0.0.1"},
		{"127.0.0.1:5000", "not-an-ip", "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("remote %s xff %q: got %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}
