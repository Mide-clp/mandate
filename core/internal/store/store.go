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
var Folder = db.Folder{Name: "mandate", FS: migrations.FS, Dir: ".", Schema: "mandate", Table: "mandate.schema_migrations"}

// Store wraps the connection pool.
type Store struct {
	Pool *pgxpool.Pool
	// HideDemo, when set and true, leaves the demo team out of ActiveTeams
	// (the loops), as when the app runs live with MANDATE_DEMO=auto.
	HideDemo func() bool
	// Frozen, when set and true for a team, leaves it out of every loop
	// (checks, price moves, closer looks, grades): the sample team's clock
	// is its story's (internal/sample), so nothing today writes over it.
	Frozen func(teamID int64) bool
}

// IsFrozen reports whether the team's clock is a story's.
func (s *Store) IsFrozen(teamID int64) bool { return s.Frozen != nil && s.Frozen(teamID) }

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
