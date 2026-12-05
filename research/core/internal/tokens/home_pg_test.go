package tokens

import (
	"context"
	"testing"
)

func TestStoreKeepsWhereItIsIssuedUntilReadAgain(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', 'fixture-home-'||gen_random_uuid(), '[Coin A]', 'watchlist') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1`, id)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
	})
	read := Resolution{CoinGeckoID: "fixture-erc20", Source: "coingecko", SolanaMint: mintB, Confidence: confCoinGecko,
		HomeChain: "ethereum", HomeAddress: evmA, HomeSource: "CoinGecko's home platform for it", Native: flag(false),
		Platforms: map[string]string{"ethereum": evmA, "solana": mintB}, HomeRead: true}
	if err := Store(ctx, pool, id, read); err != nil {
		t.Fatal(err)
	}
	// a pass that could not read the home keeps the last answer
	if err := Store(ctx, pool, id, Resolution{CoinGeckoID: "fixture-erc20", Source: "coingecko", SolanaMint: mintB, Confidence: confCoinGecko}); err != nil {
		t.Fatal(err)
	}
	var chain, addr, plats string
	var native *bool
	var checked bool
	if err := pool.QueryRow(ctx, `select coalesce(home_chain, ''), coalesce(home_address, ''), native, coalesce(platforms->>'solana', ''), home_checked_at is not null
		from subject_tokens where subject_id = $1`, id).Scan(&chain, &addr, &native, &plats, &checked); err != nil {
		t.Fatal(err)
	}
	if chain != "ethereum" || addr != evmA || native == nil || *native || plats != mintB || !checked {
		t.Fatalf("home %q %q %v %q %v", chain, addr, native, plats, checked)
	}
	// once read, it is not due for the home again before the recheck
	due, err := Due(ctx, pool, 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range due {
		if s.ID == id {
			t.Fatal("a coin whose home was read is due again")
		}
	}
	// a coin whose home was never read is due, even when freshly checked
	if _, err := pool.Exec(ctx, `update subject_tokens set home_checked_at = null, native = null, checked_at = now() where subject_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	due, err = Due(ctx, pool, 500)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range due {
		found = found || s.ID == id
	}
	if !found {
		t.Fatal("a coin whose home was never read is not due")
	}
}

// An id the operator chose is never due, however old: the resolver does not
// overwrite it.
func TestOperatorChoiceIsNeverDue(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', 'fixture-op-'||gen_random_uuid(), '[Coin B]', 'position') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1`, id)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
	})
	if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, coingecko_id, source, confidence, checked_at)
		values ($1, 'fixture-chosen', 'operator', 1, now() - interval '400 days')`, id); err != nil {
		t.Fatal(err)
	}
	due, err := Due(ctx, pool, 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range due {
		if s.ID == id {
			t.Fatal("the operator's choice is due for the resolver")
		}
	}
}
