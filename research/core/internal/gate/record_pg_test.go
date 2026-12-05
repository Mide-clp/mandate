package gate

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

// testPool needs MANDATE_RESEARCH_TEST_DSN pointing at a throwaway Postgres; it
// refuses the live database name.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the database named research")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func newCandidate(t *testing.T, pool *pgxpool.Pool, ident string) Candidate {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, gating_since)
		values ('solana', $1, $1, 'test', 'token', 'gating', now()) returning id::text`, ident).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from candidates where id = $1`, id)
	})
	return Candidate{ID: id, Kind: "token", Chain: "solana", Identifier: ident, Name: ident}
}

func TestRecordRetryThenGiveUp(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	c := newCandidate(t, pool, "retry-"+t.Name())
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "mint_authority_revoked": later()}
	v = decide(v, Defaults)
	for attempt := 1; attempt < MaxAttempts; attempt++ {
		got, err := Record(ctx, pool, c, v, Defaults)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Retry {
			t.Fatalf("attempt %d should still be a retry", attempt)
		}
		var status string
		var attempts int
		var waitS float64
		if err := pool.QueryRow(ctx, `select status, gate_attempts, extract(epoch from gate_retry_at - now())
			from candidates where id = $1`, c.ID).Scan(&status, &attempts, &waitS); err != nil {
			t.Fatal(err)
		}
		want := RetryDelay(attempt).Seconds()
		if status != "new" || attempts != attempt || waitS < want-30 || waitS > want+5 {
			t.Fatalf("attempt %d: status %s attempts %d wait %.0fs, want new %d ~%.0fs", attempt, status, attempts, waitS, attempt, want)
		}
		var jobs int
		_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'gate' and subject->>'candidate_id' = $1`, c.ID).Scan(&jobs)
		if jobs != 0 {
			t.Fatalf("a retry writes no audit rows, found %d gate jobs", jobs)
		}
	}
	got, err := Record(ctx, pool, c, v, Defaults)
	if err != nil {
		t.Fatal(err)
	}
	if got.Retry || got.Passed {
		t.Fatalf("the last attempt should drop, got %+v", got)
	}
	var status string
	var passed bool
	if err := pool.QueryRow(ctx, `select status, gate_passed from candidates where id = $1`, c.ID).Scan(&status, &passed); err != nil {
		t.Fatal(err)
	}
	if status != "dropped" || passed {
		t.Fatalf("after %d tries the candidate is dropped, got %s passed=%v", MaxAttempts, status, passed)
	}
}

func TestRecordPassWritesAllRowsInOneTransaction(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	c := newCandidate(t, pool, "pass-"+t.Name())
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "liquidity_usd": {Pass: true, Claim: "deep", Value: 500000}}
	v = decide(v, Defaults)
	if _, err := Record(ctx, pool, c, v, Defaults); err != nil {
		t.Fatal(err)
	}
	var status string
	var subject, run *string
	var evidence int
	if err := pool.QueryRow(ctx, `select status, subject_id::text, gate_run_id::text,
		(select count(*) from evidence where run_id = candidates.gate_run_id) from candidates where id = $1`, c.ID).
		Scan(&status, &subject, &run, &evidence); err != nil {
		t.Fatal(err)
	}
	if status != "gated" || subject == nil || run == nil || evidence != 3 {
		t.Fatalf("pass should store gated, a subject, a run and 3 evidence rows; got %s %v %v %d", status, subject, run, evidence)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `update candidates set subject_id = null, gate_run_id = null where id = $1`, c.ID)
		_, _ = pool.Exec(ctx, `delete from evidence where run_id = $1`, *run)
		_, _ = pool.Exec(ctx, `delete from jobs where id = (select job_id from runs where id = $1)`, *run)
	})
}

func TestRecordRollsBackOnError(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	// not a uuid: the final candidate update fails after the audit rows
	// were written, and the transaction must take them back out
	c := Candidate{ID: "not-a-uuid-" + t.Name(), Kind: "token", Chain: "solana", Identifier: "rollback", Name: "rollback"}
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok()}
	v = decide(v, Defaults)
	if _, err := Record(ctx, pool, c, v, Defaults); err == nil {
		t.Fatal("expected the candidate update to fail")
	}
	var jobs, subjects int
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'gate' and subject->>'candidate_id' = $1`, c.ID).Scan(&jobs)
	_ = pool.QueryRow(ctx, `select count(*) from subjects where identifier = 'rollback'`).Scan(&subjects)
	if jobs != 0 || subjects != 0 {
		t.Fatalf("a failed gate run must leave nothing behind, found %d jobs and %d subjects", jobs, subjects)
	}
}
