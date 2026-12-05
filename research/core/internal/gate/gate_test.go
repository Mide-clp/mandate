package gate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// fakeServices answers DexScreener, Solana RPC and RugCheck shapes from one
// test server so the checks are exercised against recorded structures.
func fakeServices(t *testing.T, mintAuthority *string, liquidity float64, ageDays float64, lpLocked float64) (*clients.Clients, func()) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{
			"chainId": "solana", "dexId": "raydium", "url": "https://dexscreener.com/solana/pair", "pairAddress": "PAIR",
			"baseToken": map[string]any{"address": "MINT", "name": "Test", "symbol": "TST"},
			"liquidity": map[string]any{"usd": liquidity}, "volume": map[string]any{"h24": liquidity * 0.5},
			"pairCreatedAt": time.Now().Add(-time.Duration(ageDays*24) * time.Hour).UnixMilli(),
			"info":          map[string]any{"websites": []map[string]any{{"url": "https://test.example"}}, "socials": []map[string]any{{"type": "twitter", "url": "https://x.com/test"}}},
		}})
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "getAccountInfo":
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": map[string]any{
				"owner": "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
				"data": map[string]any{"parsed": map[string]any{"type": "mint", "info": map[string]any{
					"mintAuthority": mintAuthority, "freezeAuthority": nil, "supply": "1000000", "decimals": 6}}}}}})
		case "getTokenLargestAccounts":
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": []map[string]any{
				{"address": "A", "amount": "200000"}, {"address": "B", "amount": "50000"}}}})
		}
	})
	mux.HandleFunc("/v1/tokens/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"score": 100, "markets": []map[string]any{{"marketType": "raydium", "lp": map[string]any{"lpLockedPct": lpLocked}}}})
	})
	srv := httptest.NewServer(mux)
	c := clients.NewTestClients(srv.URL)
	return c, srv.Close
}

func cand() Candidate {
	return Candidate{ID: "c1", Kind: "token", Chain: "solana", Identifier: "MINT", Name: "Test", Links: map[string]string{}, Signals: map[string]float64{}}
}

func TestHealthyTokenPasses(t *testing.T) {
	c, done := fakeServices(t, nil, 250_000, 30, 100)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if !v.Passed {
		t.Fatalf("expected pass, reasons %v", v.Reasons)
	}
	if !v.Hard["mint_authority_revoked"].Pass || !v.Hard["liquidity_usd"].Pass || !v.Hard["pair_age"].Pass || !v.Hard["lp_locked_or_burned"].Pass {
		t.Fatalf("hard checks: %+v", v.Hard)
	}
	if !strings.Contains(v.Hard["mint_authority_revoked"].Excerpt, "null") {
		t.Fatalf("excerpt should show the null authority: %s", v.Hard["mint_authority_revoked"].Excerpt)
	}
}

func TestMintAuthoritySetFailsHard(t *testing.T) {
	auth := "SomeAuthority"
	c, done := fakeServices(t, &auth, 250_000, 30, 100)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if v.Passed {
		t.Fatal("expected drop")
	}
	if v.Hard["mint_authority_revoked"].Pass {
		t.Fatal("mint authority check should fail")
	}
	if len(v.Reasons) == 0 || !strings.Contains(v.Reasons[0], "mint") {
		t.Fatalf("reasons should name the mint check: %v", v.Reasons)
	}
}

func TestYoungPairAndThinLiquidityFail(t *testing.T) {
	c, done := fakeServices(t, nil, 20_000, 3, 100)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if v.Passed || v.Hard["liquidity_usd"].Pass || v.Hard["pair_age"].Pass {
		t.Fatalf("expected liquidity and age failures: %+v", v.Hard)
	}
}

func TestUnlockedLPFails(t *testing.T) {
	c, done := fakeServices(t, nil, 250_000, 30, 10)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if v.Passed || v.Hard["lp_locked_or_burned"].Pass {
		t.Fatal("expected LP lock failure")
	}
}

func TestSkippedChecksDoNotCount(t *testing.T) {
	c, done := fakeServices(t, nil, 250_000, 30, 100)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if r, ok := v.Hard["goplus_flags"]; !ok || !r.Skipped {
		t.Fatalf("goplus should be skipped without a key: %+v", r)
	}
	if r := v.Soft["holder_count"]; !r.Skipped {
		t.Fatalf("holder count should be skipped without helius: %+v", r)
	}
}

func TestThresholdsOverrideNeedsVersion(t *testing.T) {
	var tt Thresholds = Defaults
	b, _ := json.Marshal(map[string]any{"min_liquidity_usd": 1})
	_ = json.Unmarshal(b, &tt)
	if tt.MinLiquidityUSD != 1 || tt.Version != Defaults.Version {
		t.Fatal("unmarshal should overlay values onto defaults")
	}
}
