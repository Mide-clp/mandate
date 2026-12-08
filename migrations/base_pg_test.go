package migrations_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/controls"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/dbtest"
	"github.com/mide-clp/longtail-platform/migrations"
)

// TestBaseOnEmptyDatabase applies the base folder two times to a new database.
// Then it checks the four tables and the kill switch row.
func TestBaseOnEmptyDatabase(t *testing.T) {
	dsn := dbtest.Fresh(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	applied, err := db.MigrateWith(ctx, pool, db.Options{}, migrations.Folder)
	if err != nil {
		t.Fatal(err)
	}
	// All files in the folder, in name order.
	names, err := db.Names(migrations.Folder)
	if err != nil || len(names) < 4 || len(applied) != len(names) {
		t.Fatalf("applied %v of %v (err %v)", applied, names, err)
	}
	for i, n := range names {
		if applied[i] != "platform/"+n {
			t.Fatalf("applied %v, want %v", applied, names)
		}
	}
	if applied[0] != "platform/0001_base.sql" {
		t.Fatalf("first %s", applied[0])
	}
	again, err := db.MigrateWith(ctx, pool, db.Options{}, migrations.Folder)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run applied %v, err %v", again, err)
	}
	for _, tab := range []string{"settings", "loop_runs", "api_calls", "console_sessions", "stream_rows", "usage_daily", "platform_schema_migrations"} {
		var ok bool
		if err := pool.QueryRow(ctx, `select to_regclass($1) is not null`, tab).Scan(&ok); err != nil || !ok {
			t.Fatalf("table %s missing (err %v)", tab, err)
		}
	}
	if controls.Killed(ctx, pool) {
		t.Fatal("kill switch starts on")
	}
	if err := controls.SetKill(ctx, pool, true); err != nil {
		t.Fatal(err)
	}
	if !controls.Killed(ctx, pool) {
		t.Fatal("kill switch did not turn on")
	}
}
