package db

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/datadir"
)

// DefaultWait is how long an app waits for its database at start when
// DATABASE_WAIT does not say. Two minutes covers a bundled Postgres's first
// start and an external one that is restarting.
const DefaultWait = 2 * time.Minute

// Wait is DATABASE_WAIT (a Go duration such as 90s or 5m) or DefaultWait.
func Wait() time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("DATABASE_WAIT"))); err == nil && d > 0 {
		return d
	}
	return DefaultWait
}

// Start is the one start sequence for both database modes (bundled Postgres
// in compose, or the operator's own through DATABASE_URL): wait for the
// database (Wait()), then apply every pending migration, so an empty
// database is ready before the app serves or collects anything.
func Start(ctx context.Context, dsn string, opt Options, folders ...Folder) (*pgxpool.Pool, error) {
	pool, err := ConnectWait(ctx, dsn, Wait())
	if err != nil {
		return nil, err
	}
	if _, err := MigrateWith(ctx, pool, opt, folders...); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return pool, nil
}

// ConnectWait is ConnectTo, retried once a second for up to wait: under
// docker compose the app often starts before Postgres accepts connections,
// and an external database may be restarting. Every 10 s it logs that it is
// still waiting, naming only the host. The error names only the database
// host, never the DSN.
func ConnectWait(ctx context.Context, dsn string, wait time.Duration) (*pgxpool.Pool, error) {
	start := time.Now()
	deadline := start.Add(wait)
	next := start.Add(10 * time.Second)
	for {
		pool, err := ConnectTo(ctx, dsn)
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("database not reachable after %s: %w", wait, safeDBErr(dsn, err))
		}
		if time.Now().After(next) {
			log.Printf("waiting for %s (%s so far, up to %s)", dbHost(dsn), time.Since(start).Round(time.Second), wait)
			next = next.Add(10 * time.Second)
		}
		t := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

func dbHost(dsn string) string {
	if cfg, err := pgxpool.ParseConfig(dsn); err == nil && cfg.ConnConfig.Host != "" {
		return "the database at " + cfg.ConnConfig.Host
	}
	return "the database"
}

func safeDBErr(dsn string, err error) error {
	return fmt.Errorf("%s: %s", strings.TrimPrefix(dbHost(dsn), "the database at "), redactDSN(dsn, err.Error()))
}

// MigrateOnStart applies every pending migration of folders (the
// platform's migrations.Folder first, then the app's) at the app's start,
// so a new deployment works from an empty database and an upgrade is
// `git pull && docker compose up`. Before migrating a database that already
// has migrations applied, a data snapshot is written to DATA_DIR/snapshots
// unless opt.SnapshotDir says otherwise.
func MigrateOnStart(ctx context.Context, pool *pgxpool.Pool, opt Options, folders ...Folder) ([]string, error) {
	if opt.SnapshotDir == "" {
		opt.SnapshotDir = datadir.Path("snapshots")
	}
	return MigrateWith(ctx, pool, opt, folders...)
}

// redactDSN removes the DSN's password from s, should a driver message
// quote it.
func redactDSN(dsn, s string) string {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.Password == "" {
		return s
	}
	return strings.ReplaceAll(s, cfg.ConnConfig.Password, "REDACTED")
}
