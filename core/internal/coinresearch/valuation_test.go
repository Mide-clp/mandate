package coinresearch

import (
	"encoding/json"
	"strings"
	"testing"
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
