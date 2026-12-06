package thesis

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

func testPool(t *testing.T) *pgxpool.Pool {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	return pool
}

// A coin's thesis is built once a day and tried twice at most: a build
// waiting past that is stopped, with its note, and never handed out.
func TestBuildsADay(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	d := DB{Pool: pool}
	now := time.Now().UTC()
	ins := func(mint, status string, attempts int, claimed bool, note *int64) int64 {
		t.Helper()
		var id int64
		var at *time.Time
		if claimed {
			at = &now
		}
		if err := pool.QueryRow(ctx, `insert into mandate.thesis_job (kind, mint, status, attempts, claimed_at, finished_at, note_id)
			values ('thesis_build', $1, $2::text, $3, $4::timestamptz, case when $2::text in ('done', 'failed') then $4::timestamptz end, $5) returning id`, mint, status, attempts, at, note).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var note int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ('built', 'AAA', 'writing') returning id`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	// built today already: a second build never runs
	ins("built", "done", 1, true, nil)
	again := ins("built", "queued", 0, false, &note)
	// tried twice today, both failed: a third try never runs
	ins("twice", "failed", 2, true, nil)
	third := ins("twice", "queued", 0, false, nil)
	// tried once: one more try is allowed
	ins("once", "failed", 1, true, nil)
	ok := ins("once", "queued", 0, false, nil)

	later := now.Add(time.Minute) // the rows were queued after now was read
	j, err := d.Claim(ctx, []string{"thesis_build"}, later)
	if err != nil || j.ID != ok {
		t.Fatalf("claimed %+v %v, want job %d", j, err, ok)
	}
	if _, err := d.Claim(ctx, []string{"thesis_build"}, later); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a stopped build was handed out: %v", err)
	}
	for _, id := range []int64{again, third} {
		var status, why string
		if err := pool.QueryRow(ctx, `select status, error from mandate.thesis_job where id = $1`, id).Scan(&status, &why); err != nil || status != "failed" || why != BuildStopped {
			t.Fatalf("job %d: %s %q %v", id, status, why, err)
		}
	}
	var ns string
	if err := pool.QueryRow(ctx, `select status from mandate.analyst_note where id = $1`, note).Scan(&ns); err != nil || ns != "failed" {
		t.Fatalf("the stopped build's note: %s %v", ns, err)
	}
}
