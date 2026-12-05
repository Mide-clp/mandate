package scheduler

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

func gatePool(t *testing.T) *pgxpool.Pool {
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

func TestReclaimAndClaimForGate(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	// only this test's rows may be claimed
	if _, err := pool.Exec(ctx, `update candidates set status = 'dropped' where status in ('new', 'gating') and feed <> 'reclaim-test'`); err != nil {
		t.Fatal(err)
	}
	ins := func(ident, status, since, retry string) string {
		var id string
		if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, gating_since, gate_retry_at)
			values ('solana', $1, $1, 'reclaim-test', 'token', $2, `+since+`, `+retry+`) returning id::text`, ident, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from candidates where feed = 'reclaim-test'`) })
	stuck := ins("stuck", "gating", "now() - interval '11 minutes'", "null")
	legacy := ins("legacy", "gating", "null", "null")
	fresh := ins("fresh", "gating", "now() - interval '2 minutes'", "null")
	waiting := ins("waiting", "new", "null", "now() + interval '10 minutes'")
	due := ins("due", "new", "null", "now() - interval '1 minute'")

	n, err := ReclaimGating(ctx, pool, GatingTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("want the stuck and the unstamped candidate reclaimed, got %d", n)
	}
	status := func(id string) string {
		var s string
		_ = pool.QueryRow(ctx, `select status from candidates where id = $1`, id).Scan(&s)
		return s
	}
	if status(stuck) != "new" || status(legacy) != "new" || status(fresh) != "gating" {
		t.Fatalf("reclaim: stuck=%s legacy=%s fresh=%s", status(stuck), status(legacy), status(fresh))
	}
	ids, err := ClaimForGate(ctx, pool, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if !got[stuck] || !got[legacy] || !got[due] || got[waiting] || got[fresh] || len(ids) != 3 {
		t.Fatalf("claim should take stuck, legacy and due but not waiting: %v", ids)
	}
	var since time.Time
	if err := pool.QueryRow(ctx, `select gating_since from candidates where id = $1`, due).Scan(&since); err != nil || time.Since(since) > time.Minute {
		t.Fatalf("a claim stamps gating_since: %v %v", since, err)
	}
}
