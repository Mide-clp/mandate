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

// A row counts the research's conditions, as the coin's page does.
func TestConditionsSum(t *testing.T) {
	c := ConditionsSum{Total: 5, Holding: 5}
	if c.Worst() != notes.Holds || c.Tally() != "5 of 5 within limit" {
		t.Fatal(c.Worst(), c.Tally())
	}
	c = ConditionsSum{Total: 5, Holding: 3, Close: 1, NotChecked: 1}
	if c.Worst() != notes.Close || c.Tally() != "3 of 5 within limit, 1 close to its limit, 1 not checked yet" {
		t.Fatal(c.Worst(), c.Tally())
	}
	if c := (ConditionsSum{Total: 2, NotChecked: 2}); c.Worst() != notes.Unknown {
		t.Fatal(c.Worst())
	}
	if c := (ConditionsSum{Total: 3, Holding: 1, Broken: 2}); c.Worst() != notes.Broken || c.Tally() != "1 of 3 within limit, 2 broken" {
		t.Fatal(c.Worst(), c.Tally())
	}
}
