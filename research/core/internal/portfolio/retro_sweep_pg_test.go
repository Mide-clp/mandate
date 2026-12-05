package portfolio

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// A position that closed outside InsertLog (here written straight into the
// log and the cache, as the legacy import and a log edit leave it) gets its
// retro queued once, graded over its last streak; one with nothing to grade
// is left alone (22 Oct 2026: position_retros was empty with five closed).
func TestPGQueueMissingRetros(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	tag := time.Now().UTC().Format("150405.000000")
	var pid, sid, bare string
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ($1) returning id::text`, "[Book R "+tag+"]").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Coin R]', 'CR', 'exited') returning id::text`,
		"coin-r-"+tag).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Coin Q]', 'CQ', 'exited') returning id::text`,
		"coin-q-"+tag).Scan(&bare); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from jobs where kind = 'retro' and subject_id in ($1, $2)`, sid, bare)
		_, _ = pool.Exec(ctx, `delete from position_log where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, pid)
	})
	t0 := time.Date(2026, 1, 8, 12, 0, 0, 0, time.UTC)
	// an earlier streak (bought 1 at 50, sold at 40), then the one that
	// closed last: 10 at 2.0, 10 more at 3.0, all 20 sold at 4.0
	for i, r := range []struct {
		total, delta, px float64
	}{{1, 1, 50}, {0, -1, 40}, {10, 10, 2}, {20, 10, 3}, {0, -20, 4}} {
		if _, err := pool.Exec(ctx, `insert into position_log (portfolio_id, subject_id, qty_total, qty_delta, price_used, value_delta, source, ts)
			values ($1, $2, $3, $4, $5, $6, 'manual', $7)`, pid, sid, r.total, r.delta, r.px, r.delta*r.px, t0.AddDate(0, 0, i*5)); err != nil {
			t.Fatal(err)
		}
	}
	// a closed position whose only row carries no price: nothing to grade
	if _, err := pool.Exec(ctx, `insert into position_log (portfolio_id, subject_id, qty_total, qty_delta, source, ts) values ($1, $2, 0, 0, 'migrated', $3)`,
		pid, bare, t0); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{sid, bare} {
		if _, err := pool.Exec(ctx, `insert into portfolio_positions (portfolio_id, subject_id, qty, realized, status, closed_at) values ($1, $2, 0, 20, 'closed', $3)`,
			pid, s, t0.AddDate(0, 0, 20)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := QueueMissingRetros(ctx, pool)
	if err != nil || n != 1 {
		t.Fatalf("queued %d (%v), want 1", n, err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `select subject from jobs where kind = 'retro' and subject_id = $1`, sid).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var job map[string]any
	_ = json.Unmarshal(raw, &job)
	if job["entry_avg"].(float64) != 2.5 || job["exit_avg"].(float64) != 4 || job["portfolio_id"] != pid || job["sweep"] != true {
		t.Fatalf("payload %v", job)
	}
	if hd := job["hold_days"].(float64); hd != 10 {
		t.Fatalf("hold over the last streak only: %v days", hd)
	}
	if n, err := QueueMissingRetros(ctx, pool); err != nil || n != 0 {
		t.Fatalf("second sweep queued %d (%v)", n, err)
	}
}
