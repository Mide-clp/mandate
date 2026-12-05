package tokens

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Fictional mints, valid in shape only.
const (
	mintA = "FixtureMintAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA1"
	mintB = "FixtureMintBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB2"
	mintC = "FixtureMintCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC3"
)

func fakeServices(t *testing.T) (*clients.Clients, *[]string) {
	t.Helper()
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/protocols", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "llama")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "Fixture Swap", "slug": "fixture-swap", "symbol": "FSW", "gecko_id": "fixture-swap", "address": "solana:" + mintA},
			{"name": "Fixture Lend", "slug": "fixture-lend", "symbol": "FLN", "gecko_id": "fixture-lend", "address": "0x0000000000000000000000000000000000000001"},
			{"name": "Fixture Vault", "slug": "fixture-vault", "symbol": "-", "address": "solana:" + mintC},
		})
	})
	mux.HandleFunc("/api/v3/coins/", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		calls = append(calls, "coingecko:"+id)
		platforms := map[string]string{}
		switch id {
		case "fixture-swap":
			platforms["solana"] = mintA
		case "fixture-coin":
			platforms["solana"] = mintB
		case "fixture-lend":
			platforms["ethereum"] = "0x0000000000000000000000000000000000000001"
		case "fixture-split":
			platforms["solana"] = mintB
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "symbol": "fx", "name": id, "platforms": platforms})
	})
	mux.HandleFunc("/latest/dex/search", func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, "search:"+r.URL.Query().Get("q"))
		_ = json.NewEncoder(w).Encode(map[string]any{"pairs": []map[string]any{
			{"chainId": "solana", "baseToken": map[string]any{"address": mintA, "symbol": "MYST", "name": "Mystery"}, "liquidity": map[string]any{"usd": 90000}},
			{"chainId": "solana", "baseToken": map[string]any{"address": mintA, "symbol": "MYST", "name": "Mystery"}, "liquidity": map[string]any{"usd": 10000}},
			{"chainId": "solana", "baseToken": map[string]any{"address": mintB, "symbol": "MYST", "name": "Mystery Two"}, "liquidity": map[string]any{"usd": 5000}},
			{"chainId": "ethereum", "baseToken": map[string]any{"address": "0x02", "symbol": "MYST"}, "liquidity": map[string]any{"usd": 900000}},
		}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return clients.NewTestClients(srv.URL), &calls
}

func TestResolveSources(t *testing.T) {
	c, calls := fakeServices(t)
	ctx := context.Background()
	llama, err := LoadLlama(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		s         Subject
		mint, src string
		conf      float64
		cg        string
	}{
		{"a solana token is its own mint", Subject{Kind: "token", Chain: "solana", Identifier: mintC}, mintC, "identity", 1, ""},
		{"a token elsewhere is not on solana", Subject{Kind: "token", Chain: "base", Identifier: "0x03"}, "", "identity", 0, ""},
		{"two sources agree", Subject{Kind: "protocol", Identifier: "fixture-swap", Name: "Fixture Swap"}, mintA, "defillama+coingecko", confAgree, "fixture-swap"},
		{"coingecko alone", Subject{Kind: "coin", Identifier: "fixture-coin"}, mintB, "coingecko", confCoinGecko, "fixture-coin"},
		{"known coin, not on solana", Subject{Kind: "protocol", Identifier: "fixture-lend"}, "", "coingecko", 0, "fixture-lend"},
		{"defillama alone, found by name", Subject{Kind: "project", Identifier: "vault", Name: "Fixture Vault"}, mintC, "defillama", confLlama, ""},
	}
	for _, tc := range cases {
		r, err := Resolve(ctx, c, llama, tc.s)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if r.SolanaMint != tc.mint || r.Source != tc.src || r.Confidence != tc.conf || r.CoinGeckoID != tc.cg {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
	for _, call := range *calls {
		if strings.HasPrefix(call, "search:") {
			t.Fatalf("a subject with a known identity was searched for: %v", *calls)
		}
	}
}

func TestResolveConflictStaysBelowTheFloor(t *testing.T) {
	c, _ := fakeServices(t)
	llama := Llama{"fixture-split": clients.LlamaProtocol{Name: "Fixture Split", Slug: "fixture-split", GeckoID: "fixture-split", Address: ptr("solana:" + mintA)}}
	r, err := Resolve(context.Background(), c, llama, Subject{Kind: "protocol", Identifier: "fixture-split"})
	if err != nil {
		t.Fatal(err)
	}
	if r.SolanaMint != mintB || r.Confidence >= MinTradeConfidence || len(r.Alternatives) != 1 || r.Alternatives[0].Mint != mintA {
		t.Fatalf("%+v", r)
	}
}

func TestSearchIsTheLastResortAndNeverTradeable(t *testing.T) {
	c, calls := fakeServices(t)
	r, err := Resolve(context.Background(), c, nil, Subject{Kind: "project", Identifier: "mystery", Name: "Mystery", Symbol: "myst"})
	if err != nil {
		t.Fatal(err)
	}
	if r.SolanaMint != mintA || r.Source != "dexscreener" || len(r.Alternatives) != 1 || r.Alternatives[0].Mint != mintB {
		t.Fatalf("%+v", r)
	}
	if r.Confidence >= MinTradeConfidence {
		t.Fatalf("a search match reached the trading floor: %.2f", r.Confidence)
	}
	if got := strings.Join(*calls, ","); got != "search:MYST" {
		t.Fatalf("calls %s", got)
	}
}

func TestIsMint(t *testing.T) {
	if !IsMint(mintA) || IsMint("0x0000000000000000000000000000000000000001") || IsMint("jupiter") || IsMint("O0O0O0O0O0O0O0O0O0O0O0O0O0O0O0O0O0") {
		t.Fatal("IsMint")
	}
}

func ptr(s string) *string { return &s }
