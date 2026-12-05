package feeds

// The feed tests read recorded fixtures under testdata: each service's real
// answer as recorded on 12 Oct 2026, trimmed, with fictional tokens, coins
// and addresses. No test calls a live service.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// route answers one request with a fixture file name and a status; an empty
// name is a 404.
type route func(r *http.Request) (file string, status int)

// fixtureServer serves testdata files chosen by route. "__RECENT__" in a
// fixture becomes a time two hours ago, for pool age floors.
func fixtureServer(t *testing.T, pick route) (*clients.Clients, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		file, status := pick(r)
		if file == "" {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Errorf("fixture %s: %v", file, err)
			http.Error(w, err.Error(), 500)
			return
		}
		b = []byte(strings.ReplaceAll(string(b), "__RECENT__", time.Now().UTC().Add(-2*time.Hour).Format(time.RFC3339)))
		if status == 0 {
			status = 200
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return clients.NewTestClients(srv.URL), &seen
}
