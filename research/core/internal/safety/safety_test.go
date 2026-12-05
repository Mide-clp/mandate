package safety

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// testKey stands in for a Helius key; it is not a credential.
const testKey = "HELIUSTESTKEY0placeholder"

const mint = "SynthMint1111111111111111111111111111111111"

func fixture(t *testing.T, name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeChain answers the Solana RPC (keyed, as Helius takes it) and
// DexScreener from the recorded fixtures, counting requests.
func fakeChain(t *testing.T, hits *atomic.Int32) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/solana/", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(fixture(t, "dexscreener_pairs.json"))
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("api-key") != testKey {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
		}
		_ = json.Unmarshal(b, &req)
		switch req.Method {
		case "getAccountInfo":
			_, _ = w.Write(fixture(t, "rpc_account.json"))
		case "getTokenLargestAccounts":
			_, _ = w.Write(fixture(t, "rpc_largest.json"))
		case "getTokenAccounts":
			_, _ = w.Write(fixture(t, "das_page1.json"))
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"method not found"}}`))
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func service(t *testing.T, hits *atomic.Int32) *Service {
	srv := fakeChain(t, hits)
	c := clients.NewTestClientsKeyed(srv.URL, srv.URL+"/rpc?api-key="+testKey, testKey, t.TempDir())
	return New(nil, c)
}

func level(rep Report, key string) string {
	for _, c := range rep.Checks {
		if c.Key == key {
			return c.Level
		}
	}
	return "absent"
}

func TestCheckReadsTheChainAndJudges(t *testing.T) {
	var hits atomic.Int32
	s := service(t, &hits)
	rep := s.CheckMint(context.Background(), mint)
	if !rep.Applicable || rep.Mint == nil || rep.Market == nil || rep.Holders == nil || rep.Top10Share == nil {
		t.Fatalf("incomplete report: %+v", rep)
	}
	if rep.Mint.Program != "token-2022" || len(rep.Mint.Dangerous) != 1 || rep.Mint.Dangerous[0] != "transferFeeConfig" {
		t.Fatalf("mint: %+v", rep.Mint)
	}
	if got := *rep.Top10Share; got < 0.399 || got > 0.401 {
		t.Fatalf("top ten share %v, want 0.40", got)
	}
	if rep.Holders.Count != 2 || rep.Holders.AtLeast {
		t.Fatalf("holders %+v (two owners, one with two accounts)", rep.Holders)
	}
	if rep.Market.LiquidityUSD != 8000 || rep.Market.Volume24hUSD != 450 || rep.Market.MarketCapUSD != 120000 || rep.Market.Pairs != 2 {
		t.Fatalf("market %+v (best pair by liquidity)", rep.Market)
	}
	want := map[string]string{"mint_authority": Risk, "freeze_authority": OK, "extensions": Risk, "top10_share": Watch,
		"holders": Watch, "liquidity": Risk, "volume_24h": Watch}
	for k, v := range want {
		if got := level(rep, k); got != v {
			t.Errorf("%s: level %s, want %s", k, got, v)
		}
	}
	if rep.Level != Risk {
		t.Fatalf("overall %s", rep.Level)
	}
	labels := []string{}
	for _, l := range rep.Links {
		labels = append(labels, l.Label)
	}
	if strings.Join(labels, ",") != "RugCheck,Solscan,DexScreener" {
		t.Fatalf("links %v", labels)
	}
}

func TestCheckNeverReturnsTheKey(t *testing.T) {
	var hits atomic.Int32
	s := service(t, &hits)
	b, _ := json.Marshal(s.CheckMint(context.Background(), mint))
	if strings.Contains(string(b), testKey) || strings.Contains(string(b), "SHOULDNOTAPPEAR") || strings.Contains(string(b), "api-key=") {
		t.Fatalf("a credential leaked: %s", b)
	}
	if !strings.Contains(string(b), `"sources":["`) {
		t.Fatalf("sources missing: %s", b)
	}
}

func TestCheckIsCached(t *testing.T) {
	var hits atomic.Int32
	s := service(t, &hits)
	now := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	first := s.CheckMint(context.Background(), mint)
	n := hits.Load()
	if first.Cached || n == 0 {
		t.Fatalf("first call cached=%v hits=%d", first.Cached, n)
	}
	if again := s.CheckMint(context.Background(), mint); !again.Cached || hits.Load() != n {
		t.Fatalf("second call refetched: cached=%v hits=%d", again.Cached, hits.Load())
	}
	// A refresh inside a minute of the last fetch is still the cache.
	now = now.Add(30 * time.Second)
	if r := s.Check(context.Background(), &subject{kind: "token", chain: "solana", ident: mint}, true); !r.Cached {
		t.Fatal("refresh inside a minute refetched")
	}
	now = now.Add(CacheFor)
	if r := s.CheckMint(context.Background(), mint); r.Cached || hits.Load() == n {
		t.Fatal("an expired check was not refetched")
	}
}

func TestNotApplicable(t *testing.T) {
	var hits atomic.Int32
	s := service(t, &hits)
	for _, x := range []subject{{kind: "coin", ident: "solana"}, {kind: "stock", ident: "NVDA"}, {kind: "token", chain: "evm", ident: "0xabc"}} {
		rep := s.Check(context.Background(), &x, false)
		if rep.Applicable || rep.Reason == "" || rep.Level != Unknown {
			t.Fatalf("%+v: %+v", x, rep)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("not-applicable checks made %d requests", hits.Load())
	}
}

func TestWorst(t *testing.T) {
	if Worst(nil) != Unknown || Worst([]Check{{Level: OK}, {Level: Unknown}}) != OK || Worst([]Check{{Level: Watch}, {Level: OK}}) != Watch {
		t.Fatal("worst")
	}
}

// The route, against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN).
func TestRoute(t *testing.T) {
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the live research database")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var sid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, symbol) values ('token', 'solana', $1, 'Synthetic', 'SYN')
		on conflict do nothing returning id::text`, mint).Scan(&sid); err != nil {
		_ = pool.QueryRow(ctx, `select id::text from subjects where identifier = $1 and kind = 'token'`, mint).Scan(&sid)
	}
	var hits atomic.Int32
	srv := fakeChain(t, &hits)
	c := clients.NewTestClientsKeyed(srv.URL, srv.URL+"/rpc?api-key="+testKey, testKey, t.TempDir())
	mux := http.NewServeMux()
	RegisterRoutes(mux, New(pool, c))
	api := httptest.NewServer(mux)
	defer api.Close()
	resp, err := http.Get(api.URL + "/api/portfolio/assets/" + sid + "/safety")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || strings.Contains(string(b), testKey) {
		t.Fatalf("status %d body %s", resp.StatusCode, b)
	}
	var rep Report
	_ = json.Unmarshal(b, &rep)
	if rep.SubjectID != sid || rep.Ticker != "SYN" || !rep.Applicable {
		t.Fatalf("%+v", rep)
	}
	resp, _ = http.Get(api.URL + "/api/portfolio/assets/00000000-0000-0000-0000-000000000000/safety")
	if resp.StatusCode != 404 {
		t.Fatalf("unknown subject status %d", resp.StatusCode)
	}
	resp.Body.Close()
}
