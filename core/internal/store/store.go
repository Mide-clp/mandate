// Package store is Mandate's database access. Every query that touches a
// team's rows takes the team id and filters by it (PRODUCT-PRINCIPLES).
package store

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/mandate/migrations"
	"strings"
)

// Folder is Mandate's migrations folder, applied after the platform's base
// folder: db.MigrateWith(ctx, pool, opt, platformmigrations.Folder, store.Folder).
// Two files were renamed after they ran (what they made is dropped by 0029);
// Renamed records the old names as the new ones so neither runs again.
var Folder = db.Folder{Name: "mandate", FS: migrations.FS, Dir: ".", Schema: "mandate", Table: "mandate.schema_migrations",
	Renamed: map[string]string{"0025_snapshot.sql": "0025_keyless_copy.sql", "0027_snapshot_wallet.sql": "0027_keyless_copy_wallet.sql"}}

// Store wraps the connection pool.
type Store struct {
	Pool *pgxpool.Pool
}

// New returns a Store on pool.
func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

// PublicPath pins a connection string's search_path to public. Mandate's own
// SQL names its schema; the platform's tables (settings, console_sessions,
// stream_rows, usage_daily, pauses) are unqualified and live in public. With
// the default "$user", public, a login role named like the mandate schema
// would otherwise create and read them there.
func PublicPath(dsn string) string {
	if strings.Contains(dsn, "search_path") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "search_path=public"
}
