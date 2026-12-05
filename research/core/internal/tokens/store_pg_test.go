package tokens

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the database named research")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestPassStoresAndRechecks(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	c, calls := fakeServices(t)
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('protocol', 'fixture-swap', 'Fixture Swap '||gen_random_uuid(), 'researched') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1 or source = 'test'`, id)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
	})
	// only this subject is due: mark every other resolved and fresh
	if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, source) select s.id, 'test' from subjects s where s.id <> $1
		on conflict (subject_id) do update set checked_at = now(), home_checked_at = now()`, id); err != nil {
		t.Fatal(err)
	}
	n, err := Pass(ctx, pool, c, 10)
	if err != nil || n != 1 {
		t.Fatalf("pass %d %v (calls %v)", n, err, *calls)
	}
	got, ok := Of(ctx, pool, id)
	if !ok || *(got["solana_mint"].(*string)) != mintA || got["tradeable"] != true {
		t.Fatalf("%+v", got)
	}
	// fresh: not due again
	if n, _ := Pass(ctx, pool, c, 10); n != 0 {
		t.Fatalf("a fresh resolution was redone")
	}
}
