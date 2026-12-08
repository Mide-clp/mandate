package checkup

import (
	"encoding/json"
	"testing"
)

// Money moved from one of a team's vaults to another is not spending; money
// sent out of either is.
func TestOutflowAcrossVaults(t *testing.T) {
	v1, v2, out := key("vault one").String(), key("vault two").String(), key("someone").String()
	tx := func(body string) *txResult {
		var r txResult
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		return &r
	}
	usdc := "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	bal := func(owner string, amount string) string {
		return `{"owner":"` + owner + `","mint":"` + usdc + `","uiTokenAmount":{"amount":"` + amount + `","decimals":6}}`
	}
	// 1,000 USDC from vault one to vault two
	move := tx(`{"meta":{"fee":5000,"preBalances":[1000000000,1000000000],"postBalances":[999995000,1000000000],
		"preTokenBalances":[` + bal(v1, "5000000000") + `,` + bal(v2, "0") + `],"postTokenBalances":[` + bal(v1, "4000000000") + `,` + bal(v2, "1000000000") + `]},
		"transaction":{"message":{"accountKeys":["` + v1 + `","` + v2 + `"]}}}`)
	both := map[string]bool{v1: true, v2: true}
	if got := outflow(move, both); len(got) != 0 {
		t.Fatalf("a move between the vaults: %v", got)
	}
	if got := outflow(move, map[string]bool{v1: true}); got[usdc] != 1000 {
		t.Fatalf("vault one alone sent 1,000 USDC: %v", got)
	}
	// 250 USDC from vault two to someone else
	pay := tx(`{"meta":{"fee":5000,"preBalances":[1000000000,0],"postBalances":[999995000,0],
		"preTokenBalances":[` + bal(v2, "1000000000") + `,` + bal(out, "0") + `],"postTokenBalances":[` + bal(v2, "750000000") + `,` + bal(out, "250000000") + `]},
		"transaction":{"message":{"accountKeys":["` + v2 + `","` + out + `"]}}}`)
	if got := outflow(pay, both); got[usdc] != 250 {
		t.Fatalf("a payment from vault two: %v", got)
	}
}
