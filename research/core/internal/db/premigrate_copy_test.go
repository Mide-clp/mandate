package db

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// scratchDB creates an empty database beside MANDATE_RESEARCH_TEST_DSN's and returns
// a pool on it; the database is dropped when the test ends.
func scratchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("copy_scratch_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "drop database if exists "+name+" with (force)")
		admin.Close()
	})
	return pool
}

func TestMigrateConcurrentStartsApplyOnce(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make([]error, 3)
	counts := make([]int, 3)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := Migrate(ctx, pool)
			errs[i], counts[i] = err, len(got)
		}(i)
	}
	wg.Wait()
	names, _ := AllNames()
	total := 0
	for i, err := range errs {
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		total += counts[i]
	}
	if total != len(names) {
		t.Fatalf("applied %d migrations across three starts, want %d once each", total, len(names))
	}
	var locks int
	_ = pool.QueryRow(ctx, `select count(*) from pg_locks where locktype = 'advisory'`).Scan(&locks)
	if locks != 0 {
		t.Fatalf("%d advisory lock(s) left held", locks)
	}
}

func TestSnapshotBeforePendingMigration(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := t.TempDir()
	// a fresh database is not snapshotted
	if _, err := MigrateWith(ctx, pool, Options{SnapshotDir: dir}); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("fresh database snapshotted: %d entries", len(entries))
	}
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('copy_probe', '"x"') on conflict (key) do nothing`); err != nil {
		t.Fatal(err)
	}
	// make the newest migration pending again (each is idempotent)
	names, _ := Names()
	last := names[len(names)-1]
	if _, err := pool.Exec(ctx, `delete from schema_migrations where version = $1`, last); err != nil {
		t.Fatal(err)
	}
	var lines []string
	applied, err := MigrateWith(ctx, pool, Options{SnapshotDir: dir, Logf: func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || applied[0] != last {
		t.Fatalf("applied %v, want [%s]", applied, last)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("want one snapshot, got %d", len(entries))
	}
	snap := filepath.Join(dir, entries[0].Name())
	b, err := os.ReadFile(filepath.Join(snap, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Pending) != 1 || m.Pending[0] != last || len(m.Applied) != len(names)-1 {
		t.Fatalf("manifest applied %d pending %v", len(m.Applied), m.Pending)
	}
	if m.Tables["settings"] == 0 || m.Tables["jobs"] == 0 {
		t.Fatalf("missing table files: %v", m.Tables)
	}
	if len(lines) == 0 {
		t.Fatal("no log line naming the snapshot")
	}
}

func TestPruneSnapshots(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"premigrate-20261001T000000Z", "premigrate-20261002T000000Z", "premigrate-20261003T000000Z", "premigrate-20261004T000000Z.partial", "other"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := PruneSnapshots(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed %v", removed)
	}
	left, _ := os.ReadDir(dir)
	got := []string{}
	for _, e := range left {
		got = append(got, e.Name())
	}
	want := []string{"other", "premigrate-20261002T000000Z", "premigrate-20261003T000000Z"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("left %v, want %v", got, want)
	}
}
