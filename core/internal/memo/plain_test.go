package memo

import (
	"reflect"
	"testing"
)

func TestJargon(t *testing.T) {
	got := Jargon("The treasury declines to execute a rebalancing trade for a micro-value position.", "Sell 5 SOL for USDC.")
	want := []string{"declines to", "execute", "rebalancing", "micro-value", "position"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if w := Jargon("Mandate suggests no sale: the treasury holds only a little SOL, so selling would cost more than it fixes."); len(w) != 0 {
		t.Fatalf("plain flagged: %q", w)
	}
}
