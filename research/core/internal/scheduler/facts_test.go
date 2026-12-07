package scheduler

import (
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

// Two researchers stating the same fees count once, the more reliable one;
// the same figure on the other side, and a claim with no figure, still count.
func TestOneFactOnce(t *testing.T) {
	row := func(c, rel string, sup bool, text string) claimRow {
		return claimRow{Row: scoring.Row{Component: c, Reliability: rel, Supports: sup}, text: text}
	}
	in := []claimRow{
		row("traction", "secondary", true, "Jupiter protocol generated $23.8 million in fees over the 30 days ending 2026-12-07."),
		row("traction", "primary", true, "Jupiter generated $23.80M in protocol fees over the trailing 30 days and $260.65M over the year."),
		row("risk", "primary", false, "Fees of $23.8M depend on memecoin trading."),
		row("project_quality", "secondary", true, "Jupiter is a DeFi platform on Solana."),
		row("tokenomics", "primary", true, "No address can make more JUP: its mint authority is closed."),
		row("tokenomics", "secondary", true, "JUP has no active mint authority."),
	}
	got := oneFactOnce(in)
	if len(got) != 4 {
		t.Fatalf("kept %d rows, want 4: %+v", len(got), got)
	}
	if got[0].Reliability != "primary" || got[0].Component != "traction" {
		t.Errorf("the primary fees claim is the one kept: %+v", got[0])
	}
	if got[1].Supports || got[2].Component != "project_quality" || got[3].Reliability != "primary" {
		t.Errorf("kept: %+v", got)
	}
}
