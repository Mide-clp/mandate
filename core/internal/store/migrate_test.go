package store

import (
	"context"
	"os"
	"testing"

	pmig "github.com/mide-clp/longtail-platform/migrations"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/mandate/migrations"
)

// TestMigrateEmptyDatabase applies the platform's base folder and every one of
// Mandate's migrations to an empty database, twice (the second run applies
// nothing). Needs MANDATE_TEST_DSN naming a database whose name contains "test".
func TestMigrateEmptyDatabase(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := db.ConnectTo(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade; drop table if exists public.platform_schema_migrations, public.settings, public.loop_runs, public.api_calls, public.console_sessions cascade`); err != nil {
		t.Fatal(err)
	}
	applied, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, Folder)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if len(applied) == 0 {
		t.Fatal("nothing applied")
	}
	again, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, Folder)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run: %v %v", again, err)
	}
	_ = migrations.FS
}
