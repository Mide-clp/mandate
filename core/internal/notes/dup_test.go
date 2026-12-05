package notes

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/chainread"
)

// twoAccounts holds token A in two token accounts.
type twoAccounts struct{}

func (twoAccounts) Balances(ctx context.Context, owner string) (*chainread.Balances, error) {
	return &chainread.Balances{Owner: owner, Items: []chainread.Balance{
		{Mint: mintA, Raw: 600_000000, Decimals: 6},
		{Mint: mintA, Raw: 400_000000, Decimals: 6},
	}}, nil
}

// A coin held in several token accounts is one holding, its amounts added.
func TestOneHoldingPerCoin(t *testing.T) {
	s := newService(t)
	s.Chain = twoAccounts{}
	hs, err := s.ReadWallet(context.Background(), testWallet)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) != 1 || hs[0].Mint != mintA || hs[0].Name != "Token A" || hs[0].ValueUSD == nil || *hs[0].ValueUSD != 500 {
		t.Fatalf("%+v", hs)
	}
}

// A read stored with one coin on two rows is served as one row a coin.
func TestStoredReadOneRowPerCoin(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	v := 500.0
	stored := []Holding{{Rank: 1, Mint: mintB, Symbol: "B", ValueUSD: &v, Judged: true}, {Rank: 2, Mint: mintA, Symbol: "A", ValueUSD: &v, Judged: true},
		{Rank: 3, Mint: mintA, Symbol: "A", ValueUSD: &v, Judged: true}, {Rank: 4, Mint: "Tok3333333333333333333333333333333333333333", Symbol: "C", ValueUSD: &v}}
	if err := s.DB.SaveHoldings(ctx, "hash-dup", "WaLL…AAAA", time.Now().UTC(), stored, 0); err != nil {
		t.Fatal(err)
	}
	_, _, hs, _, err := s.DB.Holdings(ctx, "hash-dup")
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) != 3 || hs[1].Mint != mintA || hs[2].Symbol != "C" || hs[2].Rank != 3 {
		t.Fatalf("%+v", hs)
	}
}
