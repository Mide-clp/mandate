package prices

import (
	"context"
	"strings"
	"testing"
	"time"
)

const (
	fixtureMint = "FixtureMintAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA1"
	fixtureEVM  = "0x00000000000000000000000000000000000000a1"
)

func TestRoutePerAssetKind(t *testing.T) {
	cases := []struct {
		name  string
		t     Target
		route string
	}{
		{"a coin by its CoinGecko id", Target{Kind: "coin", Identifier: "solana"}, "coingecko"},
		{"a coin by the resolver's id ahead of its identifier", Target{Kind: "coin", Identifier: "PUMP", CoinGeckoID: "fixture-coin"}, "coingecko"},
		{"a coin with nothing", Target{Kind: "coin"}, ""},
		{"a stock", Target{Kind: "stock", Identifier: "nvda"}, "stock"},
		{"a currency stored as a stock", Target{Kind: "stock", Identifier: "EUR"}, "fx"},
		{"cash", Target{Kind: "cash", Identifier: "USD"}, "cash"},
		{"a token by its contract", Target{Kind: "token", Chain: "solana", Identifier: fixtureMint}, "dex"},
		{"a memecoin by its contract", Target{Kind: "memecoin", Chain: "base", Identifier: fixtureEVM}, "dex"},
		{"a protocol by its token's CoinGecko id", Target{Kind: "protocol", Chain: "ethereum", Identifier: "fixture-swap", CoinGeckoID: "fixture-coin"}, "coingecko"},
		{"a protocol with no token has no path", Target{Kind: "protocol", Chain: "ethereum", Identifier: "fixture-swap"}, ""},
		{"a project's slug is not a contract", Target{Kind: "project", Identifier: "fixture-project"}, ""},
		{"a project stored by contract", Target{Kind: "project", Identifier: fixtureEVM}, "dex"},
		{"a theme has no price", Target{Kind: "theme", Identifier: "privacy"}, ""},
	}
	for _, tc := range cases {
		if got := Route(tc.t); got != tc.route {
			t.Errorf("%s: route %q, want %q", tc.name, got, tc.route)
		}
		if w := Why(tc.t); (w == "") != (tc.route != "") {
			t.Errorf("%s: why %q with route %q", tc.name, w, tc.route)
		}
	}
	if w := Why(Target{Kind: "protocol", Identifier: "fixture-swap"}); !strings.Contains(w, "no token for it is known") {
		t.Errorf("protocol why: %q", w)
	}
}

func TestQuoteSaysWhyAPriceIsMissing(t *testing.T) {
	f, s := newFake(t)
	targets := []Target{
		{SubjectID: "sol", Kind: "coin", Identifier: "solana"},
		{SubjectID: "arb-protocol", Kind: "protocol", Chain: "arbitrum", Identifier: "fixture-dao", CoinGeckoID: "arbitrum"},
		{SubjectID: "ticker", Kind: "coin", Identifier: "PUMP", Symbol: "PUMP"},
		{SubjectID: "nobody", Kind: "coin", Identifier: "ghost"},
		{SubjectID: "no-token", Kind: "protocol", Chain: "ethereum", Identifier: "fixture-lend"},
		{SubjectID: "dead", Kind: "token", Chain: "solana", Identifier: "deadmint"},
		{SubjectID: "nostock", Kind: "stock", Identifier: "ZZZZ"},
	}
	marks, _, why := QuoteWhy(context.Background(), s, targets, afterClose)
	by := map[string]Mark{}
	for _, m := range marks {
		by[m.SubjectID] = m
	}
	if by["sol"].Price != 110.17 || by["arb-protocol"].Price != 0.17877 || by["arb-protocol"].Source != "coingecko" {
		t.Fatalf("marks: %+v", by)
	}
	if f.cgCalls.Load() != 1 {
		t.Fatalf("coins and protocol tokens share one CoinGecko call, got %d", f.cgCalls.Load())
	}
	want := map[string]string{
		"ticker":   `CoinGecko has no coin with the id "PUMP"; it was recorded by its ticker`,
		"nobody":   `CoinGecko has no price for the id "ghost"`,
		"no-token": "no token for it is known",
		"dead":     "no exchange lists a pool for this address",
		"nostock":  "neither FMP nor Yahoo Finance has a quote for ZZZZ",
	}
	for id, w := range want {
		if !strings.Contains(why[id], w) {
			t.Errorf("%s: why %q, want %q", id, why[id], w)
		}
	}
	for _, id := range []string{"sol", "arb-protocol"} {
		if why[id] != "" {
			t.Errorf("%s was priced but has a reason %q", id, why[id])
		}
	}
	for id, w := range why {
		if strings.Contains(w, "http") || strings.ContainsAny(w, "\u2013\u2014") {
			t.Errorf("%s: a reason carries a URL or a dash: %q", id, w)
		}
	}
}

func TestQuoteSaysWhenTheSourcesRanOutOfTime(t *testing.T) {
	_, s := newFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	_, _, why := QuoteWhy(ctx, s, []Target{{SubjectID: "nvda", Kind: "stock", Identifier: "NVDA"}}, afterClose)
	if !strings.Contains(why["nvda"], "did not answer in time") {
		t.Fatalf("why %q", why["nvda"])
	}
}
