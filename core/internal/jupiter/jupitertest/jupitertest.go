// Package jupitertest serves recorded Jupiter answers to tests
// (../testdata, written by scripts/spikes/jupiter-record.ts for a
// synthetic vault: vault 0 of the fixture multisig, which nobody owns).
// The recordings hold no lookup table contents: Tables makes them up from
// the route's own accounts, the way Jupiter's tables hold pool accounts.
package jupitertest

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/squads"
)

// Multisig is the synthetic test multisig (core/internal/testkit/testdata/chain.json).
var Multisig = wallet.MustKey("A5TQvB7qQBwVVKuycjjHkodWMHzNMV6mhR6se5Aj7yXt")

// Mints in the recordings.
var (
	JUP  = wallet.MustKey("JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN")
	USDC = wallet.MustKey("EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v")
)

// Recorded stems.
const (
	JupMA40   = "jup_usdc_ma40"   // 50,000 JUP, 3 hops, 3 tables
	JupMA30   = "jup_usdc_ma30"   // 1 hop
	JupDirect = "jup_usdc_direct" // 1 hop
	JupMA64   = "jup_usdc_ma64"   // 4 hops: too big for one filing
	SolMA40   = "sol_usdc_ma40"   // 2 SOL, wraps and unwraps
	NoRoute   = "no_route"        // an error answer
)

// Vault is the synthetic vault the recordings were made for.
func Vault() wallet.PublicKey {
	v, _, err := squads.VaultAddress(Multisig, 0)
	if err != nil {
		panic(err)
	}
	return v
}

// Dir is the recordings' directory.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "testdata")
}

// Raw reads a recording ("quote" or "swap").
func Raw(t testing.TB, stem, part string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(Dir(), stem+"."+part+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Parsed reads and parses a recorded route.
func Parsed(t testing.TB, stem string) (*jupiter.Quote, *jupiter.Swap) {
	t.Helper()
	q, err := jupiter.ParseQuote(Raw(t, stem, "quote"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := jupiter.ParseSwap(Raw(t, stem, "swap"))
	if err != nil {
		t.Fatal(err)
	}
	return q, s
}

// Tables makes up the route's lookup tables: every account that is not a
// signer, not a program the route invokes, and not used by a setup or
// cleanup step (the vault's own accounts and the mints), spread over the
// route's table keys in turn.
func Tables(s *jupiter.Swap) ([]wallet.LookupTable, map[wallet.PublicKey][]wallet.PublicKey) {
	keep := map[wallet.PublicKey]bool{}
	ixs := s.Instructions()
	for _, ix := range ixs {
		keep[ix.ProgramID] = true
	}
	side := append([]wallet.Instruction{}, s.Setup...)
	if s.Cleanup != nil {
		side = append(side, *s.Cleanup)
	}
	for _, ix := range side {
		for _, a := range ix.Accounts {
			keep[a.PubKey] = true
		}
	}
	list := make([]wallet.LookupTable, len(s.Tables))
	for i, k := range s.Tables {
		list[i].Key = k
	}
	seen := map[wallet.PublicKey]bool{}
	n := 0
	for _, ix := range ixs {
		for _, a := range ix.Accounts {
			if a.IsSigner || keep[a.PubKey] || seen[a.PubKey] || len(list) == 0 {
				continue
			}
			seen[a.PubKey] = true
			list[n%len(list)].Addresses = append(list[n%len(list)].Addresses, a.PubKey)
			n++
		}
	}
	m := map[wallet.PublicKey][]wallet.PublicKey{}
	for _, l := range list {
		m[l.Key] = l.Addresses
	}
	return list, m
}

// TableAccount is a lookup table account's data holding addrs (the 56 byte
// header with type 1, then the addresses).
func TableAccount(addrs []wallet.PublicKey) []byte {
	b := make([]byte, 56, 56+32*len(addrs))
	b[0] = 1
	for _, a := range addrs {
		b = append(b, a[:]...)
	}
	return b
}

// Server answers /quote and /swap-instructions from the recordings. Route
// maps a rung ("40", "30", "direct") to a stem; NoRoute or a missing rung
// answers Jupiter's no-route error.
type Server struct {
	T     testing.TB
	mu    sync.Mutex
	Route map[string]string
	Asked []string // rungs asked, in order
	byOut map[string]string
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byOut == nil {
		s.byOut = map[string]string{}
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/quote":
		q := r.URL.Query()
		rung := q.Get("maxAccounts")
		if q.Get("onlyDirectRoutes") == "true" {
			rung = "direct"
		}
		s.Asked = append(s.Asked, rung)
		stem := s.Route[rung]
		if stem == "" || stem == NoRoute {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"Could not find any route","errorCode":"COULD_NOT_FIND_ANY_ROUTE"}`))
			return
		}
		raw := Raw(s.T, stem, "quote")
		var head struct {
			OutAmount string `json:"outAmount"`
		}
		_ = json.Unmarshal(raw, &head)
		s.byOut[head.OutAmount] = stem
		_, _ = w.Write(raw)
	case "/swap-instructions":
		b, _ := io.ReadAll(r.Body)
		var in struct {
			QuoteResponse struct {
				OutAmount string `json:"outAmount"`
			} `json:"quoteResponse"`
			UserPublicKey string `json:"userPublicKey"`
		}
		_ = json.Unmarshal(b, &in)
		stem, ok := s.byOut[in.QuoteResponse.OutAmount]
		if !ok || in.UserPublicKey != Vault().String() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unknown quote or user"}`))
			return
		}
		_, _ = w.Write(Raw(s.T, stem, "swap"))
	default:
		http.NotFound(w, r)
	}
}
