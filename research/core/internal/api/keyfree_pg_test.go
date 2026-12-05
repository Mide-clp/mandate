package api

import (
	"context"
	"encoding/json"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// testKey stands in for a Helius key; it is not a credential.
const testKey = "HELIUSTESTKEY0placeholder"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Config().ConnConfig.Database == "research" {
		pool.Close()
		t.Fatal("refusing to run against the live research database")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// fakeChain answers DexScreener, the Solana RPC (keyed, as Helius takes it)
// and RugCheck. getTokenLargestAccounts replies with a body that does not
// decode, so a decode error is exercised too.
func fakeChain(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"chainId": "solana", "dexId": "raydium", "url": "https://dexscreener.example/solana/pair", "pairAddress": "PAIR",
			"baseToken": map[string]any{"address": "MINT", "name": "Test", "symbol": "TST"},
			"liquidity": map[string]any{"usd": 250000}, "volume": map[string]any{"h24": 100000},
			"pairCreatedAt": time.Now().Add(-30 * 24 * time.Hour).UnixMilli(),
		}})
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api-key") != testKey {
			http.Error(w, "unauthorised", http.StatusUnauthorized)
			return
		}
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "getAccountInfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": map[string]any{
				"owner": "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
				"data": map[string]any{"parsed": map[string]any{"type": "mint", "info": map[string]any{
					"mintAuthority": nil, "freezeAuthority": nil, "supply": "1000000", "decimals": 6}}}}}})
		case "getTokenAccounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"token_accounts": []map[string]any{{"owner": "A"}, {"owner": "B"}}}})
		default:
			_, _ = w.Write([]byte("<html>not json</html>"))
		}
	})
	mux.HandleFunc("/v1/tokens/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"score": 100, "markets": []map[string]any{{"marketType": "raydium", "lp": map[string]any{"lpLockedPct": 100}}}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// TestGateRunStoresNoKey runs the gate against a fake keyed RPC and proves
// the key reaches no stored row, no snapshot file and no API response.
func TestGateRunStoresNoKey(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	srv := fakeChain(t)
	snapDir := t.TempDir()
	d := clients.NewTestClientsKeyed(srv.URL, srv.URL+"/rpc?api-key="+testKey, testKey, snapDir)

	mint := "KEYFREE" + time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (feed, chain, identifier, name, kind, feeds)
		values ('test', 'solana', $1, 'Keyfree', 'token', '{test}') returning id::text`, mint).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	c, err := gate.LoadCandidate(ctx, pool, cid)
	if err != nil {
		t.Fatal(err)
	}
	v, err := gate.Run(ctx, pool, d, c)
	if err != nil {
		t.Fatal(err)
	}
	if r := v.Hard["mint_authority_revoked"]; r.Skipped || !strings.HasPrefix(r.SourceURL, srv.URL+"/rpc") {
		t.Fatalf("the keyed RPC was not reached or not cited: %+v", r)
	}
	var runID string
	if err := pool.QueryRow(ctx, `select gate_run_id::text from candidates where id = $1`, cid).Scan(&runID); err != nil {
		t.Fatal(err)
	}

	// A research tool call whose input carries the key deep inside nested JSON.
	if _, err := pool.Exec(ctx, `insert into tool_calls (run_id, tool, input) values ($1, 'fetch', $2)`, runID,
		`{"url":"https://mainnet.helius-rpc.com/?api-key=`+testKey+`","opts":{"list":[{"u":"https://x.example/?a=1&token=`+testKey+`"}]}}`); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{
		`select count(*) from evidence e where e.run_id = $1 and e::text like '%' || $2 || '%'`,
		`select count(*) from snapshots s where s.run_id = $1 and s::text like '%' || $2 || '%'`,
		`select count(*) from candidates c where c.gate_run_id = $1 and c::text like '%' || $2 || '%'`,
		`select count(*) from runs r where r.id = $1 and r::text like '%' || $2 || '%'`,
		`select count(*) from events ev where ev.payload->>'run_id' = $1::text and ev::text like '%' || $2 || '%'`,
	} {
		var n int
		if err := pool.QueryRow(ctx, q, runID, testKey).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%d stored rows carry the key: %s", n, q)
		}
	}
	var snaps int
	_ = pool.QueryRow(ctx, `select count(*) from snapshots where run_id = $1`, runID).Scan(&snaps)
	if snaps == 0 {
		t.Fatal("expected snapshot rows from the gate run")
	}
	var gr string
	_ = pool.QueryRow(ctx, `select gate_result::text from candidates where id = $1`, cid).Scan(&gr)
	if !strings.Contains(gr, "decode") {
		t.Fatalf("expected the decode error in gate_result (the case that used to quote the URL): %s", gr)
	}

	files, _ := filepath.Glob(filepath.Join(snapDir, "*.txt"))
	if len(files) == 0 {
		t.Fatal("no snapshot files written")
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), testKey) || strings.Contains(string(b), "api-key=") {
			t.Errorf("snapshot file %s carries the key", filepath.Base(f))
		}
	}

	h := New(pool, "", t.TempDir()).Handler()
	for _, path := range []string{"/api/candidates/" + cid, "/api/runs/" + runID, "/api/evidence?run_id=" + runID} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body, _ := io.ReadAll(rec.Body)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, rec.Code, body)
		}
		if strings.Contains(string(body), testKey) {
			t.Errorf("GET %s returns the key: %s", path, body)
		}
	}
}
