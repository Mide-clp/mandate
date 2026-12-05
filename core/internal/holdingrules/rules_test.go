package holdingrules

import "testing"

func f(v float64) *float64 { return &v }
func n(v int) *int         { return &v }

func live(mint string, value float64) Coin {
	return Coin{Mint: mint, Symbol: mint, Listed: true, ValueUSD: f(value), Trades24h: n(500), PoolUSD: f(1e6)}
}

func TestClassifyAndLine(t *testing.T) {
	coins := []Coin{
		live("A", 900), live("B", 400), live("C", 50), live("D", 12),
		live("USDC", 300),                             // stablecoin
		live("E", 3), live("F", 9.99), live("G", 0.2), // worth under $10
		{Mint: "H", Listed: true, ValueUSD: f(80), Trades24h: n(4), PoolUSD: f(2e6)},  // too few trades
		{Mint: "I", Listed: true, ValueUSD: f(80), Trades24h: n(90), PoolUSD: f(500)}, // too little in pools
		{Mint: "J", Listed: false},
	}
	vs := Default.Classify(coins, map[string]bool{"USDC": true}, "SOLW")
	want := []string{"", "", "", "", Stable, Small, Small, Small, NoMarket, NoMarket, Unlisted}
	for i, v := range vs {
		if v.Code != want[i] {
			t.Errorf("%s: got %q want %q", coins[i].Mint, v.Code, want[i])
		}
	}
	got := Default.Line(Count(vs))
	line := "Mandate researches 4 of the 11 coins in this wallet. 1 is shown and not researched: a stablecoin. 6 are left out: 3 worth under $10, 2 with no live market, 1 no longer listed."
	if got != line {
		t.Errorf("line:\n got %s\nwant %s", got, line)
	}
	if vs[8].Reason != "No live market: 4 trades in 24 hours, under 10" {
		t.Errorf("reason %q", vs[8].Reason)
	}
	if vs[9].Reason != "No live market: $500 in its pools, under $10,000" {
		t.Errorf("reason %q", vs[9].Reason)
	}
}

func TestCapAndClauses(t *testing.T) {
	r := Default
	r.MaxCoins = 2
	coins := []Coin{live("A", 20), live("B", 900), live("C", 400), live("SOLW", 5)}
	vs := r.Classify(coins, nil, "SOLW")
	// SOL is a coin like any other: here worth under $10, so left out for its value
	if vs[0].Code != OverCap || vs[1].Code != "" || vs[2].Code != "" || vs[3].Code != Small {
		t.Fatalf("got %+v", vs)
	}
	v20, v5 := 20.0, 5.0
	if !r.AnywayFor(vs[0], &v20) || r.AnywayFor(vs[0], &v5) || r.AnywayFor(vs[3], &v20) || r.AnywayFor(Verdict{Code: NoMarket}, nil) || !r.AnywayFor(Verdict{Code: NoMarket}, &v20) {
		t.Fatal("anyway")
	}
	// SOL with no pool figures still has a market, and is researched when large enough
	sol := Coin{Mint: "SOLW", Listed: true, ValueUSD: f(4000)}
	if got := r.Classify([]Coin{sol, live("B", 900)}, nil, "SOLW"); got[0].Code != "" || got[1].Code != "" {
		t.Fatalf("SOL: %+v", got)
	}
	got := r.Line(Count(vs))
	want := "Mandate researches 2 of the 4 coins in this wallet. 2 are left out: 1 worth under $10, 1 past the 2 largest."
	if got != want {
		t.Errorf("got %s", got)
	}
	if got := r.Line(Count(vs[1:3])); got != "Mandate researches 2 of the 2 coins in this wallet." {
		t.Errorf("all: %s", got)
	}
}

func TestMarketForEnteredCoin(t *testing.T) {
	c := Coin{Mint: "X", Listed: true, ValueUSD: nil, Trades24h: n(50), PoolUSD: f(20000)}
	if v := Default.Market(c); !v.Researched() {
		t.Fatalf("entered coin with a live market: %+v", v)
	}
	c.Trades24h = nil
	if v := Default.Market(c); v.Code != NoMarket || v.Reason != "No live market: 0 trades in 24 hours, under 10" {
		t.Fatalf("%+v", v)
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("MANDATE_HOLDINGS_MIN_USD", "25")
	t.Setenv("MANDATE_HOLDINGS_MAX_COINS", "0")
	r := FromEnv()
	if r.MinUSD != 25 || r.MaxCoins != 25 || r.MinPoolUSD != 10000 {
		t.Fatalf("%+v", r)
	}
}
