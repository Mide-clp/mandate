package roles

import (
	"testing"

	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// Every deep dive role bills under its registry kind; a stock's devil's
// advocate as contrarian, a stock's researchers under their own names.
func TestKindOfRunFollowsTheRolesRegistry(t *testing.T) {
	for role, want := range map[string]string{"project": "project", "contrarian": "contrarian", "synthesis": "synthesis",
		"contrarian_equity": "contrarian", "fundamentals": "fundamentals", "news": "news", "technicals": "other", "": "other"} {
		if got := ledger.KindOfRun(role, ""); got != want {
			t.Errorf("ledger.KindOfRun(%q) = %q, want %q", role, got, want)
		}
	}
	if ledger.KindOfRun("", "scout-v3+abc") != "scout" {
		t.Fatal("scout")
	}
}
