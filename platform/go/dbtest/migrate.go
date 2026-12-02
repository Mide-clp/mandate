package dbtest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/migrations"
)

// Migrate applies the platform's base migration folder to a test database.
// Apps test their own schema by passing their folders after Folders().
func Migrate(ctx context.Context, pool *pgxpool.Pool, more ...db.Folder) ([]string, error) {
	return db.MigrateWith(ctx, pool, db.Options{}, append(Folders(), more...)...)
}

// Folders are the platform's migration folders, in order.
func Folders() []db.Folder {
	return []db.Folder{migrations.Folder}
}

// RequireTables skips the test unless every named table exists. Packages
// such as ledger and notify read tables an app creates (cost_ledger,
// events, notifications); their database tests run only where an app's
// schema has been applied.
func RequireTables(t testing.TB, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	for _, n := range names {
		var ok bool
		if err := pool.QueryRow(context.Background(), `select to_regclass($1) is not null`, n).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Skipf("table %s not present (created by an app's migrations, not the platform's)", n)
		}
	}
}
