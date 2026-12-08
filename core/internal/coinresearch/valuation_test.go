package coinresearch

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// found decodes a report and its run as the engine answers them.
func found(t *testing.T, report, run string) *Found {
	t.Helper()
	f := &Found{Report: &eReport{}, Run: &eRun{}}
	if err := json.Unmarshal([]byte(report), f.Report); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(run), f.Run); err != nil {
		t.Fatal(err)
	}
	return f
}

const groundedRun = `{"run": {"report": {"scenarios": [
	{"name": "bull", "probability": 0.2, "price_target_usd": 0.29, "target_basis": "fees: 3.3x a year of fees, the peers' median"},
	{"name": "base", "probability": 0.5, "price_target_usd": 0.21, "target_basis": "fdv_fees - 5x, the peers' median"},
	{"name": "bear", "probability": 0.3, "price_target_usd": 0.12, "target_basis": "volume: 8x a day of trading"}],
	"value_bases": {"price_usd": 0.2056, "category": {"name": "Decentralized Exchange (DEX)"},
		"bases": [{"key": "fees", "label": "Market value against a year of fees", "coin_multiple": 2.31, "peer_median": 3.31, "peers_used": 9, "implied_price_usd": 0.2941},
		          {"key": "volume", "label": "Market value against a day of trading", "coin_multiple": 14.87, "peer_median": 12.05, "peers_used": 10, "implied_price_usd": 0.1666}],
		"peers": [{"symbol": "UNI", "name": "Uniswap", "market_cap_usd": 3e9, "mcap_to_fees": 3.31, "mcap_to_volume": 7.11}]}}}}`

func TestFairValueIsTheCasesNotThePrice(t *testing.T) {
	f := found(t, `{"report": {"created_at": "2026-12-07T15:00:00Z", "value_word": "neutral", "value_confidence": 0.5,
		"value_components": {"version": "value-v2", "grounded": true, "fair_usd": 0.199, "low_usd": 0.12, "high_usd": 0.29, "price_usd": 0.2056, "bases_used": ["volume", "fees"]}}}`, groundedRun)
	o := &Out{}
	valuation(o, f, nil, "JUP")
	v := o.Valuation
	if !v.Valued || v.FairValueUSD == nil || *v.FairValueUSD != 0.199 || *v.LowUSD != 0.12 || *v.HighUSD != 0.29 {
		t.Fatalf("%+v", v)
	}
	if !strings.Contains(v.Line, "about $0.199 against $0.2056") && !strings.Contains(v.Line, "against") {
		t.Fatalf("line %q", v.Line)
	}
	if len(v.Cases) != 3 || v.Cases[0].Name != "bear" || strings.HasPrefix(v.Cases[0].Basis, "volume") || v.Cases[1].Basis == "" {
		t.Fatalf("cases %+v", v.Cases)
	}
	if len(v.Bases) != 2 || !v.Bases[0].UsedForValue || v.Peers == nil || v.Peers.Category != "Decentralized Exchange (DEX)" {
		t.Fatalf("bases %+v peers %+v", v.Bases, v.Peers)
	}
	if !strings.Contains(v.BasisLine, "a year of fees") || !strings.Contains(v.BasisLine, "Decentralized Exchange (DEX)") {
		t.Fatalf("basis %q", v.BasisLine)
	}
}

func TestNoGroundedValueSaysSoAndShowsThePeers(t *testing.T) {
	f := found(t, `{"report": {"created_at": "2026-12-07T15:00:00Z", "value_word": "not valued", "value_anchor_usd": 0.16,
		"value_components": {"version": "value-v2", "grounded": false, "not_valued_why": "DefiLlama has no fees for it; CoinGecko lists too few coins like it to compare with"}}}`, groundedRun)
	o := &Out{}
	valuation(o, f, nil, "JTO")
	v := o.Valuation
	if v.Valued || v.FairValueUSD != nil || v.Word != nil || v.Score != nil {
		t.Fatalf("%+v", v)
	}
	if v.Line != "Mandate can't put a fair value on JTO yet: DefiLlama has no fees for it." {
		t.Fatalf("line %q", v.Line)
	}
	if len(v.Bases) != 2 || v.Peers == nil {
		t.Fatal("the peer multiples it has are still shown")
	}
}

func TestAnOlderReportIsNotValuedAtItsPrice(t *testing.T) {
	// value-v1: the anchor is the price on the day; it is never a fair value
	f := found(t, `{"report": {"created_at": "2026-12-07T10:00:00Z", "value_word": "overvalued", "value_anchor_usd": 0.1567,
		"value_gap_pct": -16.3, "value_low_pct": -81.7, "value_high_pct": 49.1, "value_components": {"version": "value-v1", "basis": "scenarios"}}}`,
		`{"run": {"report": {"scenarios": [{"name": "bear", "probability": 0.45, "implied_change_pct": -35}]}}}`)
	o := &Out{}
	valuation(o, f, nil, "JTO")
	v := o.Valuation
	if v.Valued || v.FairValueUSD != nil || v.LowUSD != nil {
		t.Fatalf("%+v", v)
	}
	if !strings.HasPrefix(v.Line, "Mandate can't put a fair value on JTO yet: it was researched before") {
		t.Fatalf("line %q", v.Line)
	}
}

// A case's price reads as one plain sentence worked out in code, not the
// research's note on how it got there.
func TestCaseBasisIsAPlainSentence(t *testing.T) {
	vb := &eBases{}
	for _, b := range []struct {
		k string
		m float64
	}{{"volume", 11.88}, {"fees", 1.73}, {"fdv_fees", 2.04}} {
		vb.Bases = append(vb.Bases, struct {
			Key        string  `json:"key"`
			Label      string  `json:"label"`
			Multiple   float64 `json:"coin_multiple"`
			PeerMedian float64 `json:"peer_median"`
			PeersUsed  int     `json:"peers_used"`
			Implied    float64 `json:"implied_price_usd"`
		}{Key: b.k, PeerMedian: b.m})
	}
	for _, c := range []struct {
		sym, basis string
		target     float64
		want       string
	}{
		{"JUP", "volume: 11.88x peer median day of trading applied to Jupiter 24h trading volume", 0.1646,
			"If JUP traded at its peers' median of 11.9 times a day of trading, it would be at $0.1646."},
		{"JTO", "fees: 0.51x a year of fees of 78M USD, reflecting the lower peer quartile across 552M circulating coins", 0.073,
			"If JTO traded at 0.51 times a year of fees, below its peers' median of 1.73 times, it would be at $0.073."},
		{"JTO", "fdv_fees: 2.04x a year of fees, the peer median multiple, applied to protocol annual run-rate fees", 0.161,
			"If JTO traded at its peers' median of 2.04 times a year of fees, counting every coin still to come out, it would be at $0.161."},
		{"JTO", "fees: 2.5 times a year of fees", 0.3,
			"If JTO traded at 2.5 times a year of fees, above its peers' median of 1.73 times, it would be at $0.3."},
		{"JTO", "the peers' range", 0.3, ""},
		{"SOL", "volume: peer median multiple of 11.88 applied to 24-hour trading volume", 113, "If SOL traded at its peers' median of 11.9 times a day of trading, it would be at $113."},
	} {
		got := caseSentence(c.sym, c.basis, c.target, vb)
		if got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.basis, got, c.want)
		}
		for _, bad := range []string{"x ", "USD", "24h", "run-rate", "_"} {
			if strings.Contains(got, bad) {
				t.Errorf("%q has %q", got, bad)
			}
		}
	}
}

// Trading-desk shorthand in the research reads in plain words.
func TestShorthandReadsPlain(t *testing.T) {
	for in, want := range map[string]string{
		"Annualized run-rate fees of $78M support the price.":               "Yearly fees at the recent pace of $78M support the price.",
		"FDV is 3x the market cap.":                                         "Value with every coin out is 3x the market value.",
		"It trades at an FDV of $1B with a large supply overhang.":          "It trades at a value with every coin out of $1B with a large pile of coins still to come out.",
		"Token unlocks in March add pressure; TVL fell 10%.":                "Coin releases in March add pressure; deposits fell 10%.",
		"Thin order books and execution risk are headwinds.":                "Few people buying and selling and risk that the team falls short are pressures.",
		"Its tokenomics are bullish.":                                       "Its coin supply plan is hopeful.",
		"A low liquidity-to-market-cap ratio of 0.0039.":                    "A low ratio of money in its trading pools to market value of 0.0039.",
		"An FDV/market-cap ratio of 1.0 with no token unlock overhang.":     "A ratio of value with every coin out to market value of 1.0 with no pile of coins still to come out.",
		"Jupiter protocol has a total value locked (TVL) of $1.40 billion.": "Jupiter protocol holds $1.40 billion in deposits.",
		"Its total value locked (TVL) fell.":                                "Its deposits fell.",
		"Liquidity is deep.":                                                "Liquidity is deep.",
	} {
		if got := clean(in); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// A claim ends with its source and day, and a capped holder count is not a
// claim.
func TestClaimEndsWithSourceAndDay(t *testing.T) {
	got := asOfSource("Jupiter protocol holds $1.40 billion in deposits as of 2026-12-07.", "DefiLlama")
	if want := "Jupiter protocol holds $1.4 billion in deposits (DefiLlama, 7 Dec)."; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if got := asOfSource("Fees were $2.00 million as of 2026-12-07.", ""); got != "Fees were $2 million as of 2026-12-07." {
		t.Errorf("no source: %q", got)
	}
	if !cappedHolders.MatchString("holders_count: 4993+") || cappedHolders.MatchString("holders_count: 825000") {
		t.Error("cappedHolders")
	}
}

// A research sentence that calls its figure current gives its day instead,
// since the page prints a fresher reading beside it.
func TestResearchSentenceDays(t *testing.T) {
	at := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"Jupiter market value currently stands at $699.03M. A drop below $450M is a 35% fall.": "Jupiter market value stands at $699.03M (7 Dec). A drop below $450M is a 35% fall.",
		"Current price sits 53.5% above the 52-week low of $0.1376.":                           "The price sits 53.5% above the 52-week low of $0.1376 (7 Dec).",
		"Pools prevent slippage, with current pool money at $3.0 million.":                     "Pools prevent slippage, with pool money at $3.0 million (7 Dec).",
		"A holder decline worse than the current -54.6% over 7 days would signal a loss.":      "A holder decline worse than the -54.6% over 7 days would signal a loss (7 Dec).",
		"Fees rose 20% in 30 days.": "Fees rose 20% in 30 days.",
	} {
		if got := asWritten(in, at); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// The walk's examples of trading jargon in conditions and answers.
func TestWalkJargonReadsPlain(t *testing.T) {
	for in, want := range map[string]string{
		"FDV/market-cap ratio remains below 3.0.":                             "Ratio of value with every coin out to market value remains below 3.0.",
		"An uncirculated overhang weighs on it.":                              "A pile of coins still to come out weighs on it.",
		"DEX aggregator volume share stays above 50%.":                        "Swap service volume share stays above 50%.",
		"Its competitive moat narrows.":                                       "Its edge over rivals narrows.",
		"Multiples re-rate toward lower-quartile peer trading multiples.":     "Multiples move toward cheapest-quarter peer trading multiples.",
		"Thin pools mean severe price slippage.":                              "Thin pools mean severe price moves on large trades.",
		"A fee velocity contraction followed.":                                "A slowdown in fees followed.",
		"It reclaims the 50-day EMA at $84.14.":                               "It reclaims the average price over 50 days at $84.14.",
		"SIMD-0096 directs priority fees to validators.":                      "A Solana rule change (proposal 0096) directs priority fees to validators.",
		"Trailing 90 day price change does not fall below -55%.":              "90-day price change does not fall below −55%.",
		"Dates like 2026-12-07 and on-chain stay.":                            "Dates like 2026-12-07 and on-chain stay.",
		"Solana trades at an Mcap/Annualized Fees multiple of 247.8x ($14B).": "Solana trades at a market value of 247.8 times a year of fees ($14B).",
		"At an mcap of $36.17B and an FDV of $40B.":                           "At a market value of $36.17B and a value with every coin out of $40B.",
	} {
		if got := plainTerms(in); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// A source file written for chat tools links to its docs page.
func TestLlmsFileLinksToDocs(t *testing.T) {
	_, link, _ := humanSource("https://station.jup.ag/docs/llms.txt", nil)
	if link == nil || *link != "https://station.jup.ag/docs/" {
		t.Errorf("link %v", link)
	}
}

func TestPoolsThatNeverTradeSayTheirMoneyMayBeOld(t *testing.T) {
	big, zero, some := 1_900_000.0, 0.0, 394.0
	p := &Pack{Symbol: "AI16Z", Pools: []Pool{{Dex: "Raydium", MoneyUSD: &big, Volume24h: &zero}}}
	if !stalePools(p) {
		t.Fatal("pools holding money with no trading in 24 hours are not called out")
	}
	p.Pools = append(p.Pools, Pool{Dex: "Orca", MoneyUSD: &big, Volume24h: &some})
	if stalePools(p) {
		t.Fatal("a pool that traded counts as stale")
	}
	p.Pools = []Pool{{Dex: "Raydium", MoneyUSD: &big}}
	if stalePools(p) {
		t.Fatal("an unknown volume counts as zero")
	}
}
