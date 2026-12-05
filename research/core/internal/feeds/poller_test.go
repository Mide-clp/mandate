package feeds

import "testing"

func TestChainKept(t *testing.T) {
	if !chainKept("solana", nil) || !chainKept("", []string{"base"}) {
		t.Fatal("an empty list, or an event with no chain, is kept")
	}
	if !chainKept("Solana", []string{"solana"}) || chainKept("ethereum", []string{"solana", "base"}) {
		t.Fatal("chain filter")
	}
}
