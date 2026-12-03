package store

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"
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

// TestMigrateFreshAsMandateRole is the compose setup: a fresh database and a
// login role named like the schema. Without PublicPath the platform's
// unqualified tables land in the mandate schema and 0000_base fails.
func TestMigrateFreshAsMandateRole(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for _, q := range []string{
		`drop database if exists mandate_fresh`,
		`do $$ begin if not exists (select 1 from pg_roles where rolname = 'mandate') then create role mandate login superuser password 'test'; end if; end $$`,
		`create database mandate_fresh owner mandate`,
	} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, _ := url.Parse(dsn)
	u.User = url.UserPassword("mandate", "test")
	u.Path = "/mandate_fresh"
	pool, err := pgxpool.New(ctx, PublicPath(u.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, Folder); err != nil {
		pool.Close()
		t.Fatalf("fresh migrate as role mandate: %v", err)
	}
	var where string
	if err := pool.QueryRow(ctx, `select table_schema from information_schema.tables where table_name = 'settings'`).Scan(&where); err != nil || where != "public" {
		t.Fatalf("settings in %q (%v), want public", where, err)
	}
	pool.Close()
	_, _ = admin.Exec(ctx, `drop database if exists mandate_fresh`)
}
