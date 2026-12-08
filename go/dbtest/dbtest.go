// Package dbtest is the guard for all database tests.
// The test database comes from LONGTAIL_TEST_DSN. Without it, the test is skipped.
// The test fails immediately if the database name does not contain "test".
// This rule is necessary because these tests delete rows and change settings.
package dbtest

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// DSN returns LONGTAIL_TEST_DSN.
// It skips the test if the variable is not set.
// It fails the test if the database name does not contain "test".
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
