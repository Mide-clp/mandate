// Package db is the research app's migrations folder and its door to the
// platform's database package (platform/go/db): the
// connection helpers and the runner are the platform's, the .sql files under
// migrations/ are the research app's.
package db

import (
	"context"
	"embed"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pdb "github.com/mide-clp/mandate/research/platform/go/db"
	pmigrations "github.com/mide-clp/mandate/research/platform/migrations"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Research is the research app's migrations folder, recorded in
// public.schema_migrations as it always was.
var Research = pdb.Folder{FS: migrations, Dir: "migrations"}

// Folders are the folders the core applies, in order: the research app's,
// then the platform's (platform/migrations), whose files change the shared
// tables the research folder creates.
func Folders() []pdb.Folder {
	return []pdb.Folder{Research, pmigrations.Folder}
}

// Options shape a migration run (platform/go/db.Options).
type Options = pdb.Options

// Manifest describes one pre-migration snapshot (platform/go/db.Manifest).
type Manifest = pdb.Manifest

// MigrateLockKey is the advisory lock the runner holds.
const MigrateLockKey = pdb.MigrateLockKey

// SnapshotPrefix starts the name of every snapshot directory.
const SnapshotPrefix = pdb.SnapshotPrefix

func DSN() string                             { return pdb.DSN() }
func MigrateDSN() string                      { return pdb.MigrateDSN() }
func DSNFrom(urlEnv, pwFileEnv string) string { return pdb.DSNFrom(urlEnv, pwFileEnv) }

func Connect(ctx context.Context) (*pgxpool.Pool, error) { return pdb.Connect(ctx) }

func ConnectTo(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return pdb.ConnectTo(ctx, dsn)
}

// Migrate applies every pending migration of Folders, without a snapshot.
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	return MigrateWith(ctx, pool, Options{})
}

// MigrateWith is Migrate with a pre-migration snapshot.
func MigrateWith(ctx context.Context, pool *pgxpool.Pool, opt Options) ([]string, error) {
	return pdb.MigrateWith(ctx, pool, opt, Folders()...)
}

// Names lists the research app's migrations in the order they apply.
func Names() ([]string, error) { return pdb.Names(Research) }

// AllNames lists every folder's migrations in the order they apply, labelled
// as MigrateWith reports them ("platform/0001_platform.sql").
func AllNames() ([]string, error) {
	var out []string
	for _, f := range Folders() {
		names, err := pdb.Names(f)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			if f.Name != "" {
				n = f.Name + "/" + n
			}
			out = append(out, n)
		}
	}
	return out, nil
}

// Snapshot writes a data snapshot (platform/go/db.Snapshot).
func Snapshot(ctx context.Context, conn *pgx.Conn, dir string, pending []string) (string, error) {
	return pdb.Snapshot(ctx, conn, dir, pending)
}

// PruneSnapshots keeps the newest keep snapshots (platform/go/db.PruneSnapshots).
func PruneSnapshots(dir string, keep int) ([]string, error) { return pdb.PruneSnapshots(dir, keep) }
