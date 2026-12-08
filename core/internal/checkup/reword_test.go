package checkup

import (
	"encoding/json"
	"strings"
	"testing"
)

// A report stored before the wording rules changed reads with today's words.
func TestReword(t *testing.T) {
	old := `{"as_of":"2026-12-08T11:32:00Z","as_of_words":"8 Dec 2026, 11:32 UTC",
	"signing":{"line":"5 of your 9 signers must approve before money moves.","say":"2 spending limits on the main treasury let a member move money alone. There is no waiting time before money moves.",
	"fails":["2 spending limits on the main treasury let a member move money alone."],"rows":[{"key":"threshold","grade":"good"},{"key":"limits","grade":"work"}]},
	"parts":[{"line":"5 of your 9 signers must approve before money moves.","say":"2 spending limits on the main treasury let a member move money alone. There is no waiting time before money moves."}],
	"money":{"line":"100.0% of your treasury is in USDC"},"runway":{"line":"Your stablecoins cover 9 months of spending."},
	"market_days":[{"fix_line":"With the fix, you would have lost about $10 less."}],"days":"You would have lost about $9,100 on 10 October 2025."}`
	got := string(Reword(json.RawMessage(old)))
	var r map[string]any
	if json.Unmarshal([]byte(got), &r) != nil {
		t.Fatal(got)
	}
	for _, want := range []string{`"as_of_words":"8 Dec, 11:32 UTC"`,
		`"line":"2 spending limits on the main treasury let a member move money alone."`,
		`"say":"5 of this team's 9 signers must approve before money moves. There is no waiting time before money moves."`,
		`100% of this treasury is in USDC`, `This treasury's stablecoins cover`, `With the fix, it would have lost`, `This treasury would have lost about $9,100`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(strings.ToLower(got), "your") || strings.Contains(got, "2026,") {
		t.Fatal(got)
	}
	if strings.Count(got, `"line":"2 spending limits`) != 2 {
		t.Fatalf("the part's copy: %s", got)
	}
	// today's report is unchanged
	if again := string(Reword(json.RawMessage(got))); again != got {
		t.Fatalf("second pass changed it:\n%s\n%s", got, again)
	}
}

// A stored report that named the wrong coin for two prices that differ
// names the coin whose prices differ.
func TestRewordPricesDiffer(t *testing.T) {
	old := `{"money":{"say":"CoinGecko gives ORCA two prices that differ by 59.7%, so Mandate works out the share at both.",
	"holdings":[{"symbol":"ORCA","flag":"ok"},{"symbol":"ORCASM","flag":"prices_disagree"}]}}`
	if got := string(Reword(json.RawMessage(old))); !strings.Contains(got, "CoinGecko gives ORCASM two prices") {
		t.Fatal(got)
	}
	two := `{"money":{"say":"CoinGecko gives ORCA two prices that differ by 59.7%, so Mandate works out the share at both.",
	"holdings":[{"symbol":"ORCA","flag":"ok"},{"symbol":"ORCASM","flag":"prices_disagree"},{"symbol":"FREE","flag":"prices_disagree"}]}}`
	if got := string(Reword(json.RawMessage(two))); !strings.Contains(got, "CoinGecko gives ORCASM and FREE two prices each, up to 59.7% apart, so") {
		t.Fatal(got)
	}
}
