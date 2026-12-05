package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0047 renames the desk's own list from its seeded name to the
// desk watchlist, leaves a name the operator chose, runs twice to the same
// result, and rolls back.
func TestMigration0047(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0047_desk_watchlist.sql")
	if err != nil {
		t.Fatal(err)
	}
	name := func() string {
		var n string
		if err := pool.QueryRow(ctx, `select name from watchlists where owner = 'mandate'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into watchlists (owner, name) values ('mandate', 'Mandate picks') on conflict do nothing`)
	exec(`update watchlists set name = 'Mandate picks' where owner = 'mandate'`)
	exec(string(body))
	exec(string(body))
	if n := name(); n != "Desk watchlist" {
		t.Fatalf("renamed: %q", n)
	}
	exec(`update watchlists set name = 'Mandate picks' where owner = 'mandate' and name = 'Desk watchlist'`)
	if n := name(); n != "Mandate picks" {
		t.Fatalf("rollback: %q", n)
	}
	exec(`update watchlists set name = '[My own name]' where owner = 'mandate'`)
	exec(string(body))
	if n := name(); n != "[My own name]" {
		t.Fatalf("an operator's name is kept: %q", n)
	}
	exec(`update watchlists set name = 'Desk watchlist' where owner = 'mandate'`)
}
