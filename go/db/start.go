package db

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/datadir"
)

// ConnectWait is ConnectTo, retried once a second for up to wait: under
// docker compose the app often starts before Postgres accepts connections.
// The error names only the database host, never the DSN.
func ConnectWait(ctx context.Context, dsn string, wait time.Duration) (*pgxpool.Pool, error) {
	deadline := time.Now().Add(wait)
	for {
		pool, err := ConnectTo(ctx, dsn)
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("database not reachable after %s: %w", wait, safeDBErr(dsn, err))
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

func safeDBErr(dsn string, err error) error {
	host := "the database"
	if cfg, perr := pgxpool.ParseConfig(dsn); perr == nil {
		host = cfg.ConnConfig.Host
	}
	return fmt.Errorf("%s: %s", host, redactDSN(dsn, err.Error()))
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
