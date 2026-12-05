package scheduler

import (
	"context"
	"testing"
	"time"
)

// A picked candidate whose research job was never queued gets one, only
// while an AI service is on, and only once.
func TestRequeueStuckPicked(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	tag := time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, priority, scout, picked_at)
		values ('solana', $1, 'Stuck', 'test-picked', 'token', 'picked', 3, '{"research_questions": ["Who builds it?"]}', now() - interval '1 day')
		returning id::text`, "STUCK"+tag).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `update provider_settings set enabled = true`)
	})
	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, `select count(*) from jobs where kind = 'research' and subject->>'candidate_id' = $1`, cid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := pool.Exec(ctx, `update provider_settings set enabled = false`); err != nil {
		t.Fatal(err)
	}
	if n, on, err := StuckPicked(ctx, pool); err != nil || on || n < 1 {
		t.Fatalf("stuck %d on %v err %v", n, on, err)
	}
	if _, err := RequeueStuckPicked(ctx, pool, 100); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Fatal("queued research with every AI service off")
	}
	if _, err := pool.Exec(ctx, `update provider_settings set enabled = (provider = 'deepseek')`); err != nil {
		t.Fatal(err)
	}
	if _, err := RequeueStuckPicked(ctx, pool, 100); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("research jobs %d, want 1", count())
	}
	var q string
	if err := pool.QueryRow(ctx, `select subject->'research_questions'->>0 from jobs where kind = 'research' and subject->>'candidate_id' = $1`, cid).Scan(&q); err != nil || q != "Who builds it?" {
		t.Fatalf("questions %q %v", q, err)
	}
	if _, err := RequeueStuckPicked(ctx, pool, 100); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatal("queued twice")
	}
}
