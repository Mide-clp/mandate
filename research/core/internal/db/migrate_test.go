package db

import (
	"context"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrateApplies(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var n, c, p int
	_ = pool.QueryRow(ctx, `select count(*) from model_prices`).Scan(&n)
	_ = pool.QueryRow(ctx, `select count(*) from model_catalog`).Scan(&c)
	_ = pool.QueryRow(ctx, `select jsonb_array_length(policy) from model_policy_versions where active`).Scan(&p)
	if n < 8 || c < 8 || p < 1 {
		t.Fatalf("prices %d catalog %d tasks %d", n, c, p)
	}
}
