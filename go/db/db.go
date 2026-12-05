// Package db connects to Postgres and applies migration folders (TECHNICAL
// 7.5 and 8.2). Moved from the research app's core/internal/db in P1a: the
// connection helpers, the runner with its advisory lock and the
// pre-migration snapshot are the platform's; each app keeps its own folder of
// .sql files and hands it to the runner as a Folder.
package db

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DSN builds the connection string from DATABASE_URL and, when the URL has no
// password, the file named by PGPASSWORD_FILE (a Docker secret).
func DSN() string {
	return DSNFrom("DATABASE_URL", "PGPASSWORD_FILE")
}

// MigrateDSN is the connection the migrations run on. With the separate
// roles switched on (docker-compose.roles.yml) the core runs as harness_core,
// which may not change the schema, and migrates as the owner named by
// MIGRATE_DATABASE_URL and MIGRATE_PGPASSWORD_FILE. Unset, it is DSN().
func MigrateDSN() string {
	if os.Getenv("MIGRATE_DATABASE_URL") == "" {
		return DSN()
	}
	return DSNFrom("MIGRATE_DATABASE_URL", "MIGRATE_PGPASSWORD_FILE")
}

// DSNFrom reads the URL from urlEnv and fills in the password from the file
// named by pwFileEnv when the URL carries none.
func DSNFrom(urlEnv, pwFileEnv string) string {
	url := os.Getenv(urlEnv)
	if url == "" {
		url = "postgresql://postgres@localhost:5432/postgres"
	}
	if strings.Contains(url, "password=") || strings.Contains(url, ":"+"@") {
		return url
	}
	if path := os.Getenv(pwFileEnv); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			pw := strings.TrimSpace(string(b))
			if i := strings.Index(url, "://"); i >= 0 && pw != "" {
				rest := url[i+3:]
				if at := strings.Index(rest, "@"); at >= 0 && !strings.Contains(rest[:at], ":") {
					return url[:i+3] + rest[:at] + ":" + pw + "@" + rest[at+1:]
				}
			}
		}
	}
	return url
}

// Connect opens a pool on DSN() and pings it.
func Connect(ctx context.Context) (*pgxpool.Pool, error) {
	return ConnectTo(ctx, DSN())
}

// ConnectTo opens a pool on dsn and pings it.
func ConnectTo(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// MigrateLockKey is the Postgres advisory lock held while migrations run, so
// two cores starting together (a deploy overlapping a restart) cannot apply
// the same file twice.
const MigrateLockKey int64 = 0x6861726e657373 // "harness"

// Options shape a migration run.
type Options struct {
	// SnapshotDir, when set, receives a data snapshot (see Snapshot) before
	// any pending migration runs on a database that already has migrations
	// applied. A fresh database is not snapshotted.
	SnapshotDir string
	// SnapshotKeep is how many snapshots to keep in SnapshotDir (default 5).
	SnapshotKeep int
	// Logf receives progress lines; nil means log.Printf.
	Logf func(format string, args ...any)
}

// Folder is one migrations folder: the .sql files directly under Dir in FS,
// applied in file order, each in its own transaction, and recorded in Table.
type Folder struct {
	// Name labels the folder's files in the returned list and the logs
	// ("platform/0001_platform.sql"); empty leaves the file names bare, as
	// the research app's folder has always been reported.
	Name string
	FS   fs.FS
	Dir  string
	// Schema, when set, is created if missing before Table (a schema
	// qualified name such as platform.schema_migrations needs it).
	Schema string
	// Table records applied files; "schema_migrations" when empty.
	Table string
	// Renamed maps an old file name to its new one, for a migration whose
	// file was renamed after it was applied: before anything runs, a recorded
	// old name is recorded as the new one, so the file is not applied again.
	Renamed map[string]string
}

func (f Folder) table() string {
	if f.Table == "" {
		return "schema_migrations"
	}
	return f.Table
}

func (f Folder) label(name string) string {
	if f.Name == "" {
		return name
	}
	return f.Name + "/" + name
}

// Names lists a folder's migrations in the order they apply.
func Names(f Folder) ([]string, error) {
	entries, err := fs.ReadDir(f.FS, f.Dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// MigrateWith applies every migration of every folder not yet recorded in
// its folder's table, folders in the order given, under one advisory lock
// held on one connection for the whole run. When something is pending and
// the database already has migrations applied, a snapshot is written first
// (opt.SnapshotDir); a snapshot that fails stops the run before anything
// changes. It returns the files applied, labelled by folder.
func MigrateWith(ctx context.Context, pool *pgxpool.Pool, opt Options, folders ...Folder) ([]string, error) {
	logf := opt.Logf
	if logf == nil {
		logf = log.Printf
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, MigrateLockKey); err != nil {
		return nil, fmt.Errorf("migrate lock: %w", err)
	}
	defer func() {
		// a fresh context: the caller's may be done, and the lock must go
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(uctx, `select pg_advisory_unlock($1)`, MigrateLockKey); err != nil {
			logf("migrate: unlock: %v", err)
		}
	}()
	type step struct {
		f    Folder
		name string
	}
	var pending []step
	anyDone := false
	for _, f := range folders {
		if f.Schema != "" {
			if _, err := conn.Exec(ctx, `create schema if not exists `+pgx.Identifier{f.Schema}.Sanitize()); err != nil {
				return nil, err
			}
		}
		if _, err := conn.Exec(ctx, `create table if not exists `+f.table()+` (
		version text primary key, applied_at timestamptz not null default now())`); err != nil {
			return nil, err
		}
		for old, now := range f.Renamed {
			if _, err := conn.Exec(ctx, `update `+f.table()+` set version = $2 where version = $1
			and not exists (select 1 from `+f.table()+` where version = $2)`, old, now); err != nil {
				return nil, fmt.Errorf("rename migration %s: %w", old, err)
			}
		}
		names, err := Names(f)
		if err != nil {
			return nil, err
		}
		done := map[string]bool{}
		rows, err := conn.Query(ctx, `select version from `+f.table())
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return nil, err
			}
			done[v] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(done) > 0 {
			anyDone = true
		}
		for _, name := range names {
			if !done[name] {
				pending = append(pending, step{f, name})
			}
		}
	}
	if len(pending) == 0 {
		return nil, nil
	}
	labels := make([]string, len(pending))
	for i, p := range pending {
		labels[i] = p.f.label(p.name)
	}
	if opt.SnapshotDir != "" && anyDone {
		path, err := Snapshot(ctx, conn.Conn(), opt.SnapshotDir, labels)
		if err != nil {
			return nil, fmt.Errorf("pre-migration copy of the data: %w", err)
		}
		logf("migrate: %d pending %v; data snapshot written to %s", len(pending), labels, path)
		keep := opt.SnapshotKeep
		if keep <= 0 {
			keep = 5
		}
		if removed, err := PruneSnapshots(opt.SnapshotDir, keep); err != nil {
			logf("migrate: prune snapshots: %v", err)
		} else if len(removed) > 0 {
			logf("migrate: removed %d old snapshot(s), kept %d", len(removed), keep)
		}
	}
	var applied []string
	for i, p := range pending {
		sql, err := fs.ReadFile(p.f.FS, path.Join(p.f.Dir, p.name))
		if err != nil {
			return applied, err
		}
		if err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", labels[i], err)
			}
			_, err := tx.Exec(ctx, `insert into `+p.f.table()+` (version) values ($1)`, p.name)
			return err
		}); err != nil {
			return applied, err
		}
		applied = append(applied, labels[i])
	}
	return applied, nil
}
