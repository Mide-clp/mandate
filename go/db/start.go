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

// DefaultWait is the time that an app waits for its database at start, if DATABASE_WAIT is not set.
// Two minutes is sufficient for the first start of a bundled Postgres.
// It is also sufficient for an external Postgres that restarts.
const DefaultWait = 2 * time.Minute

// Wait is DATABASE_WAIT (a Go duration, for example 90s or 5m), or DefaultWait.
func Wait() time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("DATABASE_WAIT"))); err == nil && d > 0 {
		return d
	}
	return DefaultWait
}

// Start is the start sequence for the two database modes.
// The modes are a bundled Postgres in compose, or the operator's own Postgres through DATABASE_URL.
// Start waits for the database (Wait()), then applies all pending migrations.
// Thus an empty database is ready before the app serves or collects data.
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

// ConnectWait is ConnectTo, tried again each second for up to wait.
// Under docker compose, the app often starts before Postgres accepts connections.
// Also, an external database can be in a restart.
// Every 10 s, it logs that it waits, with only the host name.
// The error gives only the database host, never the DSN.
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

// MigrateOnStart applies all pending migrations of folders when the app starts.
// The platform's migrations.Folder goes first, then the app's folders.
// Thus a new deployment works from an empty database.
// An upgrade is `git pull && docker compose up`.
// If the database already has migrations, it first writes a data snapshot to DATA_DIR/snapshots.
// opt.SnapshotDir can set a different folder.
func MigrateOnStart(ctx context.Context, pool *pgxpool.Pool, opt Options, folders ...Folder) ([]string, error) {
	if opt.SnapshotDir == "" {
		opt.SnapshotDir = datadir.Path("snapshots")
	}
	return MigrateWith(ctx, pool, opt, folders...)
}

// redactDSN removes the DSN password from s, in case a driver message quotes it.
func redactDSN(dsn, s string) string {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.Password == "" {
		return s
	}
	return strings.ReplaceAll(s, cfg.ConnConfig.Password, "REDACTED")
}
