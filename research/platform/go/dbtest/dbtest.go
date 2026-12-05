// Package dbtest is the one guard every database test goes through: the
// test database comes from MANDATE_RESEARCH_TEST_DSN, the test is skipped without
// it, and it fails at once if that database is named "research" (the live
// one), because these tests delete rows and flip settings (they turn every
// AI service back on, for one).
package dbtest

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// DSN returns MANDATE_RESEARCH_TEST_DSN, skipping the test when it is unset and
// failing it when it points at a database named research.
func DSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	if err := Check(dsn); err != nil {
		t.Fatal(err)
	}
	return dsn
}

// Check refuses a DSN whose database is named research.
func Check(dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	if strings.EqualFold(cfg.Database, "research") {
		return errRefused
	}
	return nil
}

type refused struct{}

func (refused) Error() string {
	return "MANDATE_RESEARCH_TEST_DSN points at a database named research; tests only run against a throwaway database"
}

var errRefused = refused{}
