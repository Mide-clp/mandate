package db_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/dbtest"
)

// When a migration file gets a new name after it ran, the runner records the new name.
// The runner does not apply the file again.
func TestRenamedMigrationIsNotAppliedTwice(t *testing.T) {
	ctx := context.Background()
	pool, err := db.ConnectTo(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	before := db.Folder{FS: fstest.MapFS{"0001_old_name.sql": {Data: []byte(`create table once (n int)`)}}, Dir: "."}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, before); err != nil {
		t.Fatal(err)
	}
	after := db.Folder{FS: fstest.MapFS{"0001_new_name.sql": {Data: []byte(`create table once (n int)`)}}, Dir: ".",
		Renamed: map[string]string{"0001_old_name.sql": "0001_new_name.sql"}}
	applied, err := db.MigrateWith(ctx, pool, db.Options{}, after)
	if err != nil || len(applied) != 0 {
		t.Fatalf("applied %v, %v", applied, err)
	}
	var v string
	if err := pool.QueryRow(ctx, `select version from schema_migrations`).Scan(&v); err != nil || v != "0001_new_name.sql" {
		t.Fatalf("recorded %q, %v", v, err)
	}
}
