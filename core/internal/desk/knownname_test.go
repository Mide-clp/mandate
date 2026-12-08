package desk

import (
	"context"
	"testing"
)

// A coin its page cannot name is named from its gathered facts, then from
// a wallet's read that held it.
func TestKnownName(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := &Service{Pool: pool}
	if _, err := pool.Exec(ctx, `insert into mandate.coin_research (mint, pack) values ($1, '{"symbol":"AAA","name":"Coin A"}')`, mintA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_holding (wallet_hash, wallet_short, read_at, rank, mint, symbol, name, judged)
		values ('h', 'w', now(), 1, $1, 'BBB', 'Coin B', false)`, mintB); err != nil {
		t.Fatal(err)
	}
	if sym, n := s.knownName(ctx, mintA, ""); sym != "AAA" || n != "Coin A" {
		t.Fatal(sym, n)
	}
	if sym, n := s.knownName(ctx, mintB, ""); sym != "BBB" || n != "Coin B" {
		t.Fatal(sym, n)
	}
	if sym, _ := s.knownName(ctx, "Tok3333333333333333333333333333333333333333", ""); sym != "" {
		t.Fatal(sym)
	}
}
