package cmc

import (
	"strings"
	"testing"
)

func entry(id int, name, sym, slug, plat, addr string) MapEntry {
	e := MapEntry{ID: id, Name: name, Symbol: sym, Slug: slug}
	if plat != "" || addr != "" {
		e.Platform = &struct {
			Slug         string `json:"slug"`
			Name         string `json:"name"`
			TokenAddress string `json:"token_address"`
		}{Slug: plat, TokenAddress: addr}
	}
	return e
}

const (
	fakeMint = "FakeMint1111111111111111111111111111111111"
	fakeEVM  = "0xfeedfacefeedfacefeedfacefeedfacefeedface"
)

// A ticker alone never matches, however many coins share it, even one.
func TestSymbolAloneIsRefused(t *testing.T) {
	twins := []MapEntry{entry(1, "[Coin B]", "TWIN", "coin-b", "", ""), entry(2, "[Coin C]", "TWIN", "coin-c", "", "")}
	m := MatchAsset(Asset{Kind: "coin", Identifier: "TWIN", Symbol: "TWIN", Name: "TWIN"}, twins)
	if m.OK() || !strings.Contains(m.Note, "2 CoinMarketCap coins use the ticker TWIN") || !strings.Contains(m.Note, "not proof") {
		t.Fatalf("two twins: %+v", m)
	}
	m = MatchAsset(Asset{Kind: "coin", Identifier: "TWIN", Symbol: "TWIN", Name: "[Other Coin]"}, twins[:1])
	if m.OK() || !strings.Contains(m.Note, "one CoinMarketCap coin uses the ticker TWIN") {
		t.Fatalf("one twin: %+v", m)
	}
	if m := MatchAsset(Asset{Kind: "coin", Symbol: "ZZZ"}, nil); m.OK() || !strings.Contains(m.Note, "has no coin") {
		t.Fatalf("nothing: %+v", m)
	}
}

// The ticker with the name, or with the slug against the CoinGecko id.
func TestTickerWithNameOrSlug(t *testing.T) {
	cands := []MapEntry{entry(1, "[Coin B]", "TWIN", "coin-b", "", ""), entry(2, "[Coin C]", "TWIN", "coin-c", "", "")}
	m := MatchAsset(Asset{Kind: "coin", Identifier: "coin-c", Symbol: "twin", Name: "Something Else"}, cands)
	if !m.OK() || m.ID != 2 || m.Slug != "coin-c" || !strings.Contains(m.Note, "slug is the CoinGecko id") {
		t.Fatalf("by slug: %+v", m)
	}
	m = MatchAsset(Asset{Kind: "protocol", Identifier: "some-llama-slug", Symbol: "TWIN", Name: "[coin b]"}, cands)
	if !m.OK() || m.ID != 1 || !strings.Contains(m.Note, "the name matches") {
		t.Fatalf("by name: %+v", m)
	}
	// the operator's CoinGecko id for a coin recorded by its ticker
	m = MatchAsset(Asset{Kind: "coin", Identifier: "TWIN", CoinGeckoID: "coin-b", Symbol: "TWIN"}, cands)
	if m.ID != 1 {
		t.Fatalf("by the resolver's CoinGecko id: %+v", m)
	}
	// a slug match with a different ticker is not enough
	m = MatchAsset(Asset{Kind: "coin", Identifier: "coin-b", Symbol: "OTHER"}, cands)
	if m.OK() {
		t.Fatalf("slug without the ticker: %+v", m)
	}
	// no ticker stored: name and slug both
	if m := MatchAsset(Asset{Kind: "coin", Identifier: "coin-b", Name: "[Coin B]"}, cands); m.ID != 1 {
		t.Fatalf("no ticker, name and slug: %+v", m)
	}
	if m := MatchAsset(Asset{Kind: "coin", Identifier: "coin-b"}, cands); m.OK() {
		t.Fatalf("no ticker, slug only: %+v", m)
	}
}

// Two coins passing equally is no match.
func TestTieIsRefused(t *testing.T) {
	cands := []MapEntry{entry(1, "[Coin A]", "CNA", "coin-a", "", ""), entry(2, "[Coin A]", "CNA", "coin-a-2", "", "")}
	m := MatchAsset(Asset{Kind: "coin", Identifier: "x", Symbol: "CNA", Name: "[Coin A]"}, cands)
	if m.OK() || !strings.Contains(m.Note, "equally") {
		t.Fatalf("tie: %+v", m)
	}
}

// A token by its contract: EVM without case, a mint exactly; one address
// on two chains needs the chain to agree.
func TestTokenByAddress(t *testing.T) {
	cands := []MapEntry{
		entry(3, "[Coin C]", "TWIN", "coin-c", "solana", fakeMint),
		entry(4, "[Coin D]", "CND", "coin-d", "ethereum", strings.ToUpper(fakeEVM[:2])+strings.ToUpper(fakeEVM[2:])),
		entry(5, "[Coin D] on BNB", "CND", "coin-d-bnb", "bnb", fakeEVM),
	}
	// the ticker differs and the name is unknown: the address alone is enough
	m := MatchAsset(Asset{Kind: "token", Chain: "solana", Identifier: fakeMint, Symbol: "XYZ"}, cands)
	if m.ID != 3 || !strings.Contains(m.Note, "contract address matches") {
		t.Fatalf("mint: %+v", m)
	}
	if m := MatchAsset(Asset{Kind: "token", Chain: "solana", Identifier: strings.ToLower(fakeMint)}, cands); m.OK() {
		t.Fatalf("a mint is compared exactly: %+v", m)
	}
	if m := MatchAsset(Asset{Kind: "token", Chain: "bsc", Identifier: fakeEVM}, cands); m.ID != 5 {
		t.Fatalf("bsc: %+v", m)
	}
	if m := MatchAsset(Asset{Kind: "token", Chain: "eth", Identifier: fakeEVM}, cands); m.ID != 4 {
		t.Fatalf("ethereum, any case: %+v", m)
	}
	m = MatchAsset(Asset{Kind: "token", Chain: "evm", Identifier: fakeEVM}, cands)
	if m.OK() || !strings.Contains(m.Note, "equally") {
		t.Fatalf("an EVM address with no chain on two chains: %+v", m)
	}
	// a coin by the address the resolver read for its home
	m = MatchAsset(Asset{Kind: "coin", Identifier: "coin-d", HomeChain: "ethereum", HomeAddress: fakeEVM}, cands)
	if m.ID != 4 {
		t.Fatalf("a coin by its home address: %+v", m)
	}
	// and by a CoinGecko platform address
	m = MatchAsset(Asset{Kind: "protocol", Identifier: "x", Platforms: map[string]string{"binance-smart-chain": fakeEVM}}, cands)
	if m.ID != 5 {
		t.Fatalf("a protocol by a platform address: %+v", m)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Pump Fun": "pump-fun", "  [Coin A] ": "coin-a", "Uniswap V4": "uniswap-v4", "": ""} {
		if got := Slugify(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
