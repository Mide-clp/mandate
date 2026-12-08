package db

// The pre-migration snapshot.
// The core image is distroless and has no pg_dump.
// Thus the core copies each table in the public schema with COPY ... TO STDOUT.
// It uses one repeatable-read, read-only transaction, so all tables show the same moment.
// It writes one gzip file for each table, and a manifest of the applied migrations.
// The migrations in the manifest give the schema.
// To restore: make an empty database, apply the migrations in the manifest, then COPY FROM each file.
// The nightly pg_dump (scripts/backup.sh) is the main backup.
// The snapshot protects the data only at the moment before a migration.

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SnapshotPrefix is the start of the name of each snapshot directory.
const SnapshotPrefix = "premigrate-"

// Manifest gives the contents of one snapshot.
type Manifest struct {
	CreatedAt time.Time        `json:"created_at"`
	Applied   []string         `json:"applied"`
	Pending   []string         `json:"pending"`
	Tables    map[string]int64 `json:"tables"` // gzip bytes per table file
	Format    string           `json:"format"`
}

// Snapshot writes a data snapshot of the public schema under dir and returns its directory.
// It writes to a ".partial" name and renames the directory when it is complete.
// Thus a crash never leaves a snapshot that looks complete.
func Snapshot(ctx context.Context, conn *pgx.Conn, dir string, pending []string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	now := time.Now().UTC()
	final := filepath.Join(dir, SnapshotPrefix+now.Format("20060102T150405Z"))
	tmp := final + ".partial"
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", err
	}
	fail := func(err error) (string, error) {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fail(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	m := Manifest{CreatedAt: now, Pending: pending, Tables: map[string]int64{},
		Format: "one gzip file per table in COPY text format; schema = the applied migrations"}
	rows, err := tx.Query(ctx, `select version from schema_migrations order by version`)
	if err != nil {
		return fail(err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fail(err)
		}
		m.Applied = append(m.Applied, v)
	}
	rows.Close()
	tables, err := publicTables(ctx, tx)
	if err != nil {
		return fail(err)
	}
	for _, t := range tables {
		n, err := copyTable(ctx, tx, t, filepath.Join(tmp, t+".copy.gz"))
		if err != nil {
			return fail(fmt.Errorf("%s: %w", t, err))
		}
		m.Tables[t] = n
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), b, 0o600); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fail(err)
	}
	return final, nil
}

func publicTables(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select tablename from pg_tables where schemaname = 'public' order by tablename`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func copyTable(ctx context.Context, tx pgx.Tx, table, path string) (int64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	zw := gzip.NewWriter(f)
	ident := pgx.Identifier{"public", table}.Sanitize()
	if _, err := tx.Conn().PgConn().CopyTo(ctx, zw, "copy "+ident+" to stdout"); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return 0, err
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// PruneSnapshots keeps the newest keep snapshot directories in dir and removes the others.
// It also removes each ".partial" directory that a crash left.
// It touches only names that start with SnapshotPrefix.
func PruneSnapshots(dir string, keep int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var whole []string
	var removed []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, SnapshotPrefix) {
			continue
		}
		if strings.HasSuffix(name, ".partial") {
			if err := os.RemoveAll(filepath.Join(dir, name)); err == nil {
				removed = append(removed, name)
			}
			continue
		}
		whole = append(whole, name)
	}
	sort.Strings(whole) // timestamped names sort oldest first
	for len(whole) > keep {
		name := whole[0]
		whole = whole[1:]
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}
	return removed, nil
}
