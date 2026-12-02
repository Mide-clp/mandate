// Package dbtest is the one guard every database test goes through: the
// test database comes from LONGTAIL_TEST_DSN, the test is skipped without
// it, and it fails at once unless the database's name contains "test",
// because these tests delete rows and flip settings.
package dbtest

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// DSN returns LONGTAIL_TEST_DSN, skipping the test when it is unset and
// failing it when it points at a database whose name lacks "test".
func DSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("LONGTAIL_TEST_DSN")
	if dsn == "" {
		t.Skip("LONGTAIL_TEST_DSN not set")
	}
	if err := Check(dsn); err != nil {
		t.Fatal(err)
	}
	return dsn
}

// Check refuses a DSN whose database name does not contain "test".
func Check(dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	if !strings.Contains(strings.ToLower(cfg.Database), "test") {
		return errRefused
	}
	return nil
}

type refused struct{}

func (refused) Error() string {
	return "LONGTAIL_TEST_DSN names a database without \"test\" in its name; tests only run against a throwaway database"
}

var errRefused = refused{}
