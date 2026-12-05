package identity

import (
	"os"
	"regexp"
	"testing"
)

func TestPlaceOf(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name                         string
		in                           PlaceInput
		label, chain, addr, explorer string
		native                       bool
	}{
		// majors
		{"BTC is native", PlaceInput{Kind: "coin", Identifier: "bitcoin"}, "Native coin", "bitcoin", "", "", true},
		{"ETH is native", PlaceInput{Kind: "coin", Identifier: "ethereum"}, "Native coin", "ethereum", "", "", true},
		{"SOL is native", PlaceInput{Kind: "coin", Identifier: "solana"}, "Native coin", "solana", "", "", true},
		{"NEAR is native", PlaceInput{Kind: "coin", Identifier: "near"}, "Native coin", "near", "", "", true},
		{"ARB lives on Arbitrum", PlaceInput{Kind: "coin", Identifier: "arbitrum", HomeChain: "arbitrum-one", HomeAddress: fakeEVM, Native: &no},
			"Arbitrum", "arbitrum", fakeEVM, "https://arbiscan.io/token/" + fakeEVM, false},
		{"ARB before its home is read", PlaceInput{Kind: "coin", Identifier: "arbitrum"}, "Chain not known", "", "", "", false},
		{"the resolver's answer beats the list", PlaceInput{Kind: "coin", Identifier: "fixture-l1", Native: &yes}, "Native coin", "", "", "", true},
		// EVM tokens
		{"a Base token", PlaceInput{Kind: "token", Chain: "base", Identifier: fakeEVM}, "Base", "base", fakeEVM, "https://basescan.org/token/" + fakeEVM, false},
		{"an EVM address with no chain", PlaceInput{Kind: "token", Chain: "evm", Identifier: fakeEVM}, "Chain not known", "", fakeEVM, "", false},
		{"an EVM address the lookup named", PlaceInput{Kind: "token", Chain: "evm", Identifier: fakeEVM, HomeChain: "bsc"}, "BNB Chain", "bsc", fakeEVM, "https://bscscan.com/token/" + fakeEVM, false},
		{"an Ethereum token as a coin", PlaceInput{Kind: "coin", Identifier: "example-coin", HomeChain: "ethereum", HomeAddress: fakeEVM, Native: &no},
			"Ethereum", "ethereum", fakeEVM, "https://etherscan.io/token/" + fakeEVM, false},
		// Solana SPL tokens
		{"a Solana token", PlaceInput{Kind: "token", Chain: "solana", Identifier: fakeMint}, "Solana", "solana", fakeMint, "https://solscan.io/token/" + fakeMint, false},
		{"a base58 mint with no chain is Solana", PlaceInput{Kind: "token", Identifier: fakeMint}, "Solana", "solana", fakeMint, "https://solscan.io/token/" + fakeMint, false},
		{"a Solana coin with its home read", PlaceInput{Kind: "coin", Identifier: "example-coin", HomeChain: "solana", HomeAddress: fakeMint, Native: &no},
			"Solana", "solana", fakeMint, "https://solscan.io/token/" + fakeMint, false},
		// never a Solana mint under another chain's label
		{"a Solana mint under an Ethereum home is dropped", PlaceInput{Kind: "coin", Identifier: "example-coin", HomeChain: "ethereum", HomeAddress: fakeMint, Native: &no},
			"Ethereum", "ethereum", "", "", false},
		// protocols
		{"a protocol's main chain", PlaceInput{Kind: "protocol", Chain: "ethereum", Identifier: "example-protocol"}, "Ethereum", "ethereum", "", "", false},
		{"a protocol's token home first", PlaceInput{Kind: "protocol", Chain: "ethereum", Identifier: "example-protocol", HomeChain: "base", HomeAddress: fakeEVM, Native: &no},
			"Base", "base", fakeEVM, "https://basescan.org/token/" + fakeEVM, false},
		{"a protocol with nothing", PlaceInput{Kind: "protocol", Identifier: "example-protocol"}, "Chain not known", "", "", "", false},
		{"an unlisted chain keeps its name", PlaceInput{Kind: "protocol", Chain: "hyperliquid l1", Identifier: "x"}, "Hyperliquid l1", "hyperliquid l1", "", "", false},
	}
	for _, tc := range cases {
		p := PlaceOf(tc.in)
		if p == nil {
			t.Fatalf("%s: nil", tc.name)
		}
		ex := ""
		if p.Explorer != nil {
			ex = p.Explorer.URL
		}
		if p.Label != tc.label || p.Chain != tc.chain || p.Address != tc.addr || ex != tc.explorer || p.Native != tc.native {
			t.Errorf("%s: %+v (explorer %q)", tc.name, p, ex)
		}
		if p.Address != "" && (p.Short == "" || len(p.Short) > 14) {
			t.Errorf("%s: short %q", tc.name, p.Short)
		}
	}
	for _, k := range []string{"stock", "fx", "cash", "theme"} {
		if PlaceOf(PlaceInput{Kind: k, Identifier: "X"}) != nil {
			t.Errorf("%s has a place", k)
		}
	}
	if p := PlaceOf(PlaceInput{Kind: "token", Chain: "solana", Identifier: fakeMint}); p.AddressKind != "mint" {
		t.Errorf("a Solana address is a mint: %+v", p)
	}
	if p := PlaceOf(PlaceInput{Kind: "token", Chain: "base", Identifier: fakeEVM}); p.AddressKind != "contract" {
		t.Errorf("an EVM address is a contract: %+v", p)
	}
}

// The migration seeds native coins from the same list; the two stay equal.
func TestNativeCoinsMatchMigration(t *testing.T) {
	b, err := os.ReadFile("../db/migrations/0044_asset_home_chain.sql")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)with native\(cg, chain\) as \(values(.*?)\n\)`).FindStringSubmatch(string(b))
	if block == nil {
		t.Fatal("the migration's native list is missing")
	}
	pairs := regexp.MustCompile(`\('([a-z0-9-]+)', '([a-z0-9-]+)'\)`).FindAllStringSubmatch(block[1], -1)
	got := map[string]string{}
	for _, m := range pairs {
		got[m[1]] = m[2]
	}
	if len(got) != len(NativeCoins) {
		t.Fatalf("migration lists %d native coins, Go %d", len(got), len(NativeCoins))
	}
	for id, nc := range NativeCoins {
		if got[id] != nc.Chain {
			t.Errorf("%s: migration %q, Go %q", id, got[id], nc.Chain)
		}
	}
}
