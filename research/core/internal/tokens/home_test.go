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

// Fictional addresses, valid in shape only.
const (
	evmA = "0x00000000000000000000000000000000000000a1"
	evmB = "0x00000000000000000000000000000000000000b2"
)

// homeServices answers /coins/{id} with an asset platform the way
// CoinGecko does: a platform id and its contract for a token, null and an
// empty platform for a layer 1 coin, and DexScreener's search by address.
func homeServices(t *testing.T) *clients.Clients {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v3/coins/", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		body := map[string]any{"id": id, "symbol": "fx", "name": id}
		switch id {
		case "fixture-erc20": // an Ethereum token with a bridged copy on Solana
			body["asset_platform_id"] = "ethereum"
			body["platforms"] = map[string]string{"ethereum": evmA, "solana": mintB}
		case "fixture-l2": // a token issued on an L2
			body["asset_platform_id"] = "arbitrum-one"
			body["platforms"] = map[string]string{"arbitrum-one": evmB, "ethereum": evmA}
		case "fixture-spl": // a Solana token
			body["asset_platform_id"] = "solana"
			body["platforms"] = map[string]string{"solana": mintA}
		case "fixture-l1": // a layer 1's own coin
			body["asset_platform_id"] = nil
			body["platforms"] = map[string]string{"": ""}
		case "fixture-unclear": // no home platform, contracts elsewhere
			body["asset_platform_id"] = nil
			body["platforms"] = map[string]string{"ethereum": evmA}
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("/latest/dex/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		pairs := []map[string]any{}
		switch q {
		case evmA: // pools on Base only
			pairs = append(pairs,
				map[string]any{"chainId": "base", "baseToken": map[string]any{"address": strings.ToUpper(evmA[:2]) + evmA[2:]}},
				map[string]any{"chainId": "base", "quoteToken": map[string]any{"address": evmA}})
		case evmB: // the same address on two chains
			pairs = append(pairs,
				map[string]any{"chainId": "base", "baseToken": map[string]any{"address": evmB}},
				map[string]any{"chainId": "bsc", "baseToken": map[string]any{"address": evmB}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"pairs": pairs})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return clients.NewTestClients(srv.URL)
}

func TestResolveReadsWhereACoinIsIssued(t *testing.T) {
	c := homeServices(t)
	ctx := context.Background()
	cases := []struct {
		name, id, chain, addr string
		native                *bool
		mint                  string
	}{
		{"an Ethereum token keeps its bridged Solana mint, but its home is Ethereum", "fixture-erc20", "ethereum", evmA, flag(false), mintB},
		{"a token issued on an L2", "fixture-l2", "arbitrum-one", evmB, flag(false), ""},
		{"a Solana token", "fixture-spl", "solana", mintA, flag(false), mintA},
		{"a layer 1 coin is native", "fixture-l1", "", "", flag(true), ""},
		{"no home platform but contracts elsewhere is not known", "fixture-unclear", "", "", nil, ""},
	}
	for _, tc := range cases {
		r, err := Resolve(ctx, c, nil, Subject{Kind: "coin", Identifier: tc.id})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !r.HomeRead || r.HomeChain != tc.chain || r.HomeAddress != tc.addr || r.SolanaMint != tc.mint {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if (r.Native == nil) != (tc.native == nil) || (r.Native != nil && *r.Native != *tc.native) {
			t.Errorf("%s: native %v, want %v", tc.name, r.Native, tc.native)
		}
	}
}

func TestResolveTokenHome(t *testing.T) {
	c := homeServices(t)
	ctx := context.Background()
	// a Solana token: its own record
	r, err := Resolve(ctx, c, nil, Subject{Kind: "token", Chain: "solana", Identifier: mintC})
	if err != nil || r.HomeChain != "solana" || r.HomeAddress != mintC || !r.HomeRead {
		t.Fatalf("solana token: %+v %v", r, err)
	}
	// a token on a named chain: its own record, no lookup
	r, err = Resolve(ctx, c, nil, Subject{Kind: "token", Chain: "base", Identifier: evmB})
	if err != nil || r.HomeChain != "base" || r.HomeAddress != evmB {
		t.Fatalf("base token: %+v %v", r, err)
	}
	// an EVM address with no chain: one chain in every pool is an answer
	r, err = Resolve(ctx, c, nil, Subject{Kind: "token", Chain: "evm", Identifier: evmA})
	if err != nil || r.HomeChain != "base" || r.HomeAddress != evmA || r.Native == nil || *r.Native {
		t.Fatalf("evm token on one chain: %+v %v", r, err)
	}
	// two chains is not an answer: never a guess
	r, err = Resolve(ctx, c, nil, Subject{Kind: "token", Chain: "evm", Identifier: evmB})
	if err != nil || r.HomeChain != "" || !r.HomeRead || !strings.Contains(r.Note, "2 chains") {
		t.Fatalf("evm token on two chains: %+v %v", r, err)
	}
}
