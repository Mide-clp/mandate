package auth

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The console_sessions table against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN,
// never Mandate database): create, read, touch without extending,
// expiry, delete and the daily prune.
func TestPGStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := PGStore{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	live, old := HashID("pg-test-live-"+now.String()), HashID("pg-test-old-"+now.String())
	t.Cleanup(func() { _ = s.Delete(ctx, live); _ = s.Delete(ctx, old) })
	if err := s.Create(ctx, live, "ua", now, now.Add(SessionTTL)); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, old, "ua", now.Add(-8*24*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, live, now)
	if err != nil || got == nil || !got.ExpiresAt.Equal(now.Add(SessionTTL)) {
		t.Fatalf("get: %+v %v", got, err)
	}
	if got, _ := s.Get(ctx, old, now); got != nil {
		t.Fatal("an expired session must not be returned")
	}
	later := now.Add(time.Hour)
	if ok, err := s.Touch(ctx, live, later); !ok || err != nil {
		t.Fatalf("touch: %v %v", ok, err)
	}
	if ok, _ := s.Touch(ctx, old, later); ok {
		t.Fatal("touching an expired session must report false")
	}
	got, _ = s.Get(ctx, live, later)
	if !got.LastUsedAt.Equal(later) || !got.ExpiresAt.Equal(now.Add(SessionTTL)) {
		t.Fatalf("after touch: %+v", got)
	}
	if n, err := s.Prune(ctx, now); err != nil || n < 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	var left int
	_ = pool.QueryRow(ctx, `select count(*) from console_sessions where id_hash = any($1)`, [][]byte{live, old}).Scan(&left)
	if left != 1 {
		t.Fatalf("after prune %d rows", left)
	}
	if err := s.Delete(ctx, live); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, live, now); got != nil {
		t.Fatal("deleted session still there")
	}
}
