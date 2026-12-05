package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// Fictional addresses, valid in shape only.
const (
	fixMint  = "FixtureMintFourFourAAAAAAAAAAAAAAAAAAAAAAA1"
	fixMint2 = "FixtureMintFourFourBBBBBBBBBBBBBBBBBBBBBBB2"
	fixTron  = "TFixtureFourFourCCCCCCCCCCCCCCCCCC"
	fixEVM   = "0x00000000000000000000000000000000000004a4"
)

// TestMigration0044 runs 0044 again over fixtures (it already ran in
// Migrate) twice, and checks it corrects only what is certain, keeps every
// subject id, and changes nothing the second time.
func TestMigration0044(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0044_asset_home_chain.sql")
	if err != nil {
		t.Fatal(err)
	}

	ins := func(kind, chain, ident, name string) string {
		var id string
		var ch any
		if chain != "" {
			ch = chain
		}
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ($1, $2, $3, $4, 'watchlist') returning id::text`,
			kind, ch, ident, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mint := ins("token", "", fixMint, "[Coin A]")
	tron := ins("token", "", fixTron, "[Coin B]")
	evmNoChain := ins("token", "", fixEVM, "[Coin C]")
	// the same mint is already a Solana subject under this name: no collision
	held := ins("token", "solana", fixMint2, "[Coin D]")
	twin := ins("token", "", fixMint2, "[Coin D]")
	btc := ins("coin", "", "bitcoin", "[Coin E]")
	arb := ins("coin", "", "arbitrum", "[Coin F]")
	read := ins("coin", "", "ethereum", "[Coin G]")
	all := []string{mint, tron, evmNoChain, held, twin, btc, arb, read}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from chain_fixes_0044 where subject_id = any($1::uuid[])`, all)
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = any($1::uuid[])`, all)
		_, _ = pool.Exec(ctx, `delete from subjects where id = any($1::uuid[])`, all)
	})
	for _, id := range []string{btc, arb, read} {
		if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, coingecko_id, source, confidence)
			select id, identifier, 'coingecko', 0.9 from subjects where id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	// a coin whose home the resolver already read stays as read
	if _, err := pool.Exec(ctx, `update subject_tokens set native = false, home_chain = 'fixture-chain', home_source = 'read' where subject_id = $1`, read); err != nil {
		t.Fatal(err)
	}

	snapshot := func() map[string]string {
		rows, err := pool.Query(ctx, `select s.id::text, s.kind||'|'||coalesce(s.chain, '')||'|'||coalesce(s.identifier, '')||'|'||
				coalesce(t.home_chain, '')||'|'||coalesce(t.native::text, '')||'|'||coalesce(t.home_address, '')
			from subjects s left join subject_tokens t on t.subject_id = s.id where s.id = any($1::uuid[])`, all)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var id, v string
			if err := rows.Scan(&id, &v); err != nil {
				t.Fatal(err)
			}
			out[id] = v
		}
		return out
	}
	run := func() {
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			t.Fatalf("0044: %v", err)
		}
	}
	run()
	first := snapshot()
	want := map[string]string{
		mint:       "token|solana|" + fixMint + "|||",
		tron:       "token||" + fixTron + "|||",
		evmNoChain: "token||" + fixEVM + "|||",
		held:       "token|solana|" + fixMint2 + "|||",
		twin:       "token||" + fixMint2 + "|||",
		btc:        "coin||bitcoin|bitcoin|true|",
		arb:        "coin||arbitrum|||",
		read:       "coin||ethereum|fixture-chain|false|",
	}
	if len(first) != len(all) {
		t.Fatalf("subject ids changed: %d of %d found", len(first), len(all))
	}
	for id, w := range want {
		if first[id] != w {
			t.Errorf("%s: %q, want %q", id, first[id], w)
		}
	}
	var old *string
	var n int
	if err := pool.QueryRow(ctx, `select count(*), max(old_chain) from chain_fixes_0044 where subject_id = any($1::uuid[])`, all).Scan(&n, &old); err != nil {
		t.Fatal(err)
	}
	if n != 1 || old != nil {
		t.Errorf("chain_fixes_0044 logged %d rows (old %v), want the one mint with no chain", n, old)
	}

	run()
	second := snapshot()
	for id, v := range first {
		if second[id] != v {
			t.Errorf("second run changed %s: %q to %q", id, v, second[id])
		}
	}

	// the rollback in the header puts the chain back
	if _, err := pool.Exec(ctx, `update subjects s set chain = f.old_chain from chain_fixes_0044 f where f.subject_id = s.id and s.id = $1`, mint); err != nil {
		t.Fatal(err)
	}
	var ch *string
	if err := pool.QueryRow(ctx, `select chain from subjects where id = $1`, mint).Scan(&ch); err != nil || ch != nil {
		t.Fatalf("rollback left chain %v (%v)", ch, err)
	}
}
