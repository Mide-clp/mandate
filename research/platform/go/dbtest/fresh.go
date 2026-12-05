package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Fresh creates an empty database on the server MANDATE_RESEARCH_TEST_DSN names
// (<name>_t<time>; the named database itself need not exist) and drops it
// when the test ends, so a test that checks a schema from nothing never sees
// another suite's rows. It returns the new database's DSN; skipped and
// refused as DSN is.
func Fresh(t testing.TB) string {
	t.Helper()
	dsn := DSN(t)
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s_t%d", cfg.Database, time.Now().UnixNano())
	admin := cfg.Copy()
	admin.Database = "postgres"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, "create database "+ident); err != nil {
		t.Fatalf("fresh test database: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer ccancel()
		if c, err := pgx.ConnectConfig(cctx, admin); err == nil {
			_, _ = c.Exec(cctx, "drop database if exists "+ident+" with (force)")
			_ = c.Close(cctx)
		}
	})
	if u, err := url.Parse(dsn); err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
		u.Path = "/" + name
		return u.String()
	}
	return strings.TrimSpace(dsn) + " dbname=" + name
}
