package feeds

import (
	"context"
	"os"
	"testing"
	"time"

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

func TestDailyCounts(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	feed := "count-test"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from candidates where feed = $1`, feed)
		_, _ = pool.Exec(ctx, `delete from feed_daily where feed = $1`, feed)
	})
	e := Event{Feed: feed, Kind: "token", Chain: "solana", Identifier: "count-a", SeenAt: time.Now()}
	for i := 0; i < 3; i++ { // found once, seen three times
		if _, err := upsert(ctx, pool, e); err != nil {
			t.Fatal(err)
		}
	}
	e.Identifier = "count-b"
	if _, err := upsert(ctx, pool, e); err != nil {
		t.Fatal(err)
	}
	if err := CountGated(ctx, pool, []string{feed}, true); err != nil {
		t.Fatal(err)
	}
	if err := CountGated(ctx, pool, []string{feed}, false); err != nil {
		t.Fatal(err)
	}
	rows, err := Daily(ctx, pool, 3)
	if err != nil {
		t.Fatal(err)
	}
	var today *DayCount
	days := map[string]bool{}
	for i := range rows {
		days[rows[i].Day] = true
		if rows[i].Feed == feed && today == nil {
			today = &rows[i]
		}
	}
	if today == nil || today.Found != 2 || today.Gated != 2 || today.Passed != 1 {
		t.Fatalf("%+v", today)
	}
	if len(days) != 3 {
		t.Fatalf("days %v", days)
	}
}
