package holdings

import (
	"testing"

	"github.com/mide-clp/mandate/internal/notes"
)

// A treasury's vaults read as one: the same coin is one row, added up,
// researched when either vault's row is, largest first.
func TestMergeHoldings(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	got := MergeHoldings([]notes.Holding{
		{Mint: "a", Symbol: "AAA", ValueUSD: f(5), Amount: f(1), Rule: "value"},
		{Mint: "b", Symbol: "BBB", ValueUSD: f(100), Judged: true},
		{Mint: "a", Symbol: "AAA", ValueUSD: f(500), Amount: f(2), Judged: true},
		{Mint: "c", ValueUSD: nil},
	})
	if len(got) != 3 || got[0].Mint != "a" || *got[0].ValueUSD != 505 || *got[0].Amount != 3 || !got[0].Judged || got[0].Rule != "" || got[0].Rank != 1 {
		t.Fatalf("%+v", got)
	}
	if got[1].Mint != "b" || got[2].Mint != "c" || got[2].Rank != 3 {
		t.Fatalf("%+v", got)
	}
}
