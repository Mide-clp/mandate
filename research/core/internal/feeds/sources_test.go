package feeds

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGeckoTerminalKeepsTrendingPoolsAboveTheFloors(t *testing.T) {
	c, seen := fixtureServer(t, func(r *http.Request) (string, int) {
		switch r.URL.Path {
		case "/api/v2/networks/base/trending_pools":
			if r.URL.Query().Get("include") != "base_token,quote_token" {
				t.Errorf("tokens not included: %s", r.URL.RawQuery)
			}
			return "gt_trending_base.json", 0
		}
		return "", 0
	})
	f := &GeckoTerminalFeed{c: c, opts: func(context.Context) GeckoOptions {
		o := DefaultGeckoOptions
		o.Networks = []string{"base", "solana", "not-a-network"}
		return o
	}}
	events, err := f.Poll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "solana") {
		t.Fatalf("a network that fails is named in the error: %v", err)
	}
	if len(*seen) != 2 {
		t.Fatalf("one call per known network, got %v", *seen)
	}
	got := map[string]Event{}
	for _, e := range events {
		got[e.Symbol] = e
	}
	if len(events) != 2 || got["GLIM"].Identifier == "" || got["QMOSS"].Identifier == "" {
		t.Fatalf("want GLIM and QMOSS (THIN is below the volume floor, FRESH too young, USDC/WETH two majors), got %+v", events)
	}
	g := got["GLIM"]
	if g.Chain != "base" || g.Kind != "token" || g.Name != "Glimmerfin" {
		t.Fatalf("event: %+v", g)
	}
	if g.Signals["volume_24h_usd"] != 1666855.62 {
		t.Fatalf("the busier of two GLIM pools wins: %v", g.Signals)
	}
	if g.Reason != "Trending on GeckoTerminal (Base): $1.7M 24h volume, +34% in 24h" {
		t.Fatalf("reason: %q", g.Reason)
	}
	if g.Links["coingecko"] != "https://www.coingecko.com/en/coins/glimmerfin" {
		t.Fatalf("links: %v", g.Links)
	}
	if q := got["QMOSS"]; q.Identifier != "0xqmos0000000000000000000000000000000002" || q.Reason != "Trending on GeckoTerminal (Base): $611.1k 24h volume, -12% in 24h" {
		t.Fatalf("a WETH-first pool finds its other side: %+v", q)
	}
}

func TestDefiLlamaFeesKeepsStrongGrowthAboveTheFloor(t *testing.T) {
	c, _ := fixtureServer(t, func(r *http.Request) (string, int) {
		switch r.URL.Path {
		case "/overview/fees":
			return "llama_fees.json", 0
		case "/protocols":
			return "llama_protocols.json", 0
		}
		return "", 0
	})
	f := &DefiLlamaFeesFeed{c: c, opts: func(context.Context) FeesOptions { return FeesOptions{MinWeekUSD: 50000, MinGrowthPct: 50} }}
	events, err := f.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Identifier != "lanternbank" || events[1].Identifier != "tidewell" {
		t.Fatalf("want lanternbank (+200%%) then tidewell (+85%%); slowpond grew 9%%, crumbfee is under the floor, brandnew has no prior week, ethereum is a chain: %+v", events)
	}
	l, tw := events[0], events[1]
	if l.Chain != "" || l.Name != "Lanternbank Lending" || l.Category != "Lending" || l.Kind != "protocol" {
		t.Fatalf("lanternbank: %+v", l)
	}
	if tw.Chain != "Ethereum" || tw.Reason != "Fees up 85% in 7 days to $185k a week" {
		t.Fatalf("tidewell: chain %q reason %q", tw.Chain, tw.Reason)
	}
	if tw.Links["website"] != "https://tidewell.example" || tw.Links["twitter"] != "https://x.com/tidewell_fi" || tw.Symbol != "TIDE" || tw.Signals["tvl_usd"] != 42000000 {
		t.Fatalf("enriched from the protocol list: %+v", tw)
	}
	if tw.Signals["fees_change_7d_pct"] != 85 || tw.Signals["fees_7d_usd"] != 185000 {
		t.Fatalf("signals: %v", tw.Signals)
	}
}

func TestDexScreenerKeepsPaidListingsAboveTheFloors(t *testing.T) {
	c, _ := fixtureServer(t, func(r *http.Request) (string, int) {
		switch {
		case r.URL.Path == "/token-profiles/latest/v1":
			return "ds_profiles.json", 0
		case r.URL.Path == "/token-boosts/top/v1":
			return "ds_boosts.json", 0
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/solana/"):
			return "ds_pairs_solana.json", 0
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/base/"):
			return "ds_pairs_base.json", 0
		}
		return "", 0
	})
	f := &DexScreenerFeed{c: c, opts: func(context.Context) DexOptions { return DexOptions{MinLiquidityUSD: 50000, MinVolumeUSD: 50000} }}
	events, err := f.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("want Glowpup and Breakwater (Thinmint's pool is too thin, the unknown chain is skipped): %+v", events)
	}
	g, b := events[0], events[1]
	if g.Symbol != "GPUP" || g.Name != "Glowpup" || g.Signals["liquidity_usd"] != 180000 {
		t.Fatalf("the best pool names the token and gives its money: %+v", g)
	}
	if g.Reason != "Paid DexScreener profile: $180k in its pool, $950k traded in 24h" || !strings.Contains(g.Description, "meme") {
		t.Fatalf("glowpup: %q %q", g.Reason, g.Description)
	}
	if b.Reason != "Paid DexScreener boost (500 boosts): $640k in its pool, $2.1M traded in 24h" || b.Signals["boost_amount"] != 500 {
		t.Fatalf("breakwater: %q %v", b.Reason, b.Signals)
	}
}

func TestDexScreenerKeepsTokensWhenThePoolReadFails(t *testing.T) {
	c, _ := fixtureServer(t, func(r *http.Request) (string, int) {
		switch r.URL.Path {
		case "/token-profiles/latest/v1":
			return "ds_profiles.json", 0
		case "/token-boosts/top/v1":
			return "ds_boosts.json", 0
		}
		return "", 0 // every pool read is a 404
	})
	events, err := (&DexScreenerFeed{c: c}).Poll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "pools on") {
		t.Fatalf("the failed pool read is reported: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("unread tokens are kept, not dropped: %d", len(events))
	}
}

func TestReasonFor(t *testing.T) {
	first := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		feed string
		sig  map[string]float64
		want string
	}{
		{"dexscreener", map[string]float64{}, "Paid DexScreener profile"},
		{"dexscreener", map[string]float64{"boost_amount": 1500}, "Paid DexScreener boost (1,500 boosts)"},
		{"coingecko", nil, "Trending search on CoinGecko"},
		{"defillama", map[string]float64{"listed_at": float64(first.Add(-12 * 24 * time.Hour).Unix()), "tvl_usd": 1e6}, "New on DefiLlama, listed 12 days ago"},
		{"defillama", map[string]float64{"listed_at": 1500000000, "tvl_change_7d_pct": 40.2, "tvl_usd": 8.4e6}, "Money locked up 40% in 7 days to $8.4M"},
		{"defillama", map[string]float64{"tvl_change_7d_pct": -12}, "Money locked down 12% in 7 days"},
		{"defillama_fees", map[string]float64{"fees_change_7d_pct": 85, "fees_7d_usd": 1.2e6}, "Fees up 85% in 7 days to $1.2M a week"},
		{"mispricing", map[string]float64{"gap_now_pct": 31}, "Price 31% below its fair value"},
		{"mispricing", map[string]float64{"gap_now_pct": -20}, "Price 20% above its fair value"},
		{"manual", nil, "Added by you"},
		{"somefeed", nil, "Listed by somefeed"},
		{"", nil, ""},
	} {
		if got := ReasonFor(c.feed, c.sig, first); got != c.want {
			t.Errorf("%s %v: got %q, want %q", c.feed, c.sig, got, c.want)
		}
	}
}
