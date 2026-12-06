package research

import (
	"encoding/json"
	"testing"
)

func TestTextsDropClaimNames(t *testing.T) {
	got := texts(json.RawMessage(`["Unlocks add supply (contrarian-1)", "Fees fell. (scout-2, onchain-4).", "Held by a few (wallets)", " "]`))
	want := []string{"Unlocks add supply", "Fees fell.", "Held by a few (wallets)"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %q, want %q", i, got[i], want[i])
		}
	}
}
