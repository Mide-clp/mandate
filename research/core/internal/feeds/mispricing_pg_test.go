package feeds

import (
	"context"
	"testing"
)

func TestMispricingFeed(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	seed := func(name string, price float64) string {
		var sid, jid, rid string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, $1, 'watchlist') returning id::text`, name).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('research', '{}', 'done') returning id::text`).Scan(&jid)
		var run string
		_ = pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, jid).Scan(&run)
		if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, created_at, value_version, value_gap_pct, value_low_pct, value_high_pct, value_anchor_usd, value_score, value_word, value_band)
			values ($1, $2, now() - interval '5 days', 'value-v1', 50, 10, 100, 1.0, 70, 'undervalued', 'likely') returning id::text`, sid, run).Scan(&rid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source) values ($1, $2, 'dexscreener')`, sid, price); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `delete from price_history where subject_id = $1`, sid)
			_, _ = pool.Exec(ctx, `delete from reports where id = $1`, rid)
			_, _ = pool.Exec(ctx, `delete from runs where id = $1`, run)
			_, _ = pool.Exec(ctx, `delete from jobs where id = $1`, jid)
			_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
		})
		return sid
	}
	seed("mispriced-below", 0.8) // the range is 1.10 to 2.00 USD
	seed("inside-range", 1.5)
	f := NewMispricing(pool)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from settings where key = 'feed_mispricing_enabled'`) })
	if evs, err := f.Poll(ctx); err != nil || len(evs) != 0 {
		t.Fatalf("off by default: %d events %v", len(evs), err)
	}
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('feed_mispricing_enabled', 'true') on conflict (key) do update set value = excluded.value`); err != nil {
		t.Fatal(err)
	}
	evs, err := f.Poll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var mine []Event
	for _, e := range evs {
		if e.Identifier == "mispriced-below" || e.Identifier == "inside-range" {
			mine = append(mine, e)
		}
	}
	if len(mine) != 1 || mine[0].Identifier != "mispriced-below" || mine[0].Feed != "mispricing" {
		t.Fatalf("%+v", mine)
	}
	s := mine[0].Signals
	if s["fair_value_usd"] != 1.5 || s["price_usd"] != 0.8 || s["gap_now_pct"] != 87.5 {
		t.Fatalf("signals %+v", s)
	}
}
