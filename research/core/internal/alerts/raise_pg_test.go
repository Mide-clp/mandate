package alerts

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// Raise copies a system alert into the notifications once, held in the
// console by default, with its severity mapped and its deep link.
func TestRaiseNotifiesInApp(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		_, _ = pool.Exec(ctx, `delete from notifications where dedupe_key = 'alert:t:raise'`)
		_, _ = pool.Exec(ctx, `delete from alerts where dedupe_key = 't:raise'`)
	}
	cleanup()
	defer cleanup()
	snd := &captureSender{}
	for i := 0; i < 2; i++ {
		if err := Raise(ctx, pool, snd, "budget_threshold", "t:raise", "act", "Today's AI spend passed 100% of the budget", "Spent $2.00 of $2.00."); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	var sev, kind, href, delivery string
	if err := pool.QueryRow(ctx, `select count(*), min(severity), min(kind), min(href) from notifications where dedupe_key = 'alert:t:raise'
		and source_alert_id is not null`).Scan(&n, &sev, &kind, &href); err != nil {
		t.Fatal(err)
	}
	if n != 1 || sev != "needs_you" || kind != "budget_threshold" || href != "/money" {
		t.Fatalf("notification: %d %s %s %s", n, sev, kind, href)
	}
	_ = pool.QueryRow(ctx, `select delivery->>'held' from alerts where dedupe_key = 't:raise'`).Scan(&delivery)
	if len(snd.sent) != 0 || delivery != "console" {
		t.Fatalf("the default channel is the console only: sent %v, held %q", snd.sent, delivery)
	}
}
