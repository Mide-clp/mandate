package notes

import (
	"context"
	"testing"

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
