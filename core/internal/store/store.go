// Package store is Mandate's database access. Every query that touches a
// team's rows takes the team id and filters by it (PRODUCT-PRINCIPLES).
package store

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/mandate/migrations"
)

// Folder is Mandate's migrations folder, applied after the platform's base
// folder: db.MigrateWith(ctx, pool, opt, platformmigrations.Folder, store.Folder).
var Folder = db.Folder{Name: "mandate", FS: migrations.FS, Dir: ".", Schema: "mandate", Table: "mandate.schema_migrations"}

// Store wraps the connection pool.
type Store struct {
	Pool *pgxpool.Pool
}

// New returns a Store on pool.
func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }
