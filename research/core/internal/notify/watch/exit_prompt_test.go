package watch

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/figures"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// A trade whose locked fatal condition failed on two checks in a row gets a
// needs_you exit prompt; one check is not enough, a structural failure is
// only worth knowing, a dismissal with a reason closes it, and closing the
// position resolves it. Nothing closes on its own. Synthetic assets only.
func TestExitPromptFollowsTheLock(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var sid, pid, th string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Coin L]', 'CL', 'watchlist') returning id::text`,
		"CL"+time.Now().Format("150405.000000")).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ('[Book L]') returning id::text`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from position_log where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from trade_theses where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from jobs where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from thesis where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, pid)
	})
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
		values ($1, $2, 1, 'active', 'hold', 12, '[Coin L] claim', 'Body.') returning id::text`, sid, pid).Scan(&th); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values
		($1, 'floor', 'hard', 'Price stays above the synthetic floor', '{"metric": "price.spot", "op": "lt", "threshold": 2, "unit": "usd"}', 'fatal', 'holding'),
		($1, 'trend', 'hard', 'The synthetic trend holds', '{"metric": "tech.rsi_14", "op": "gt", "threshold": 90}', 'structural', 'holding')`, th)
	q := 10.0
	res, err := portfolio.InsertLog(ctx, pool, portfolio.LogInput{PortfolioID: pid, SubjectID: sid, QtyDelta: &q, Price: 3, Source: "manual"})
	if err != nil || res.LockID == "" {
		t.Fatalf("open: %v %+v", err, res)
	}
	lid := res.LockID
	key := portfolio.ExitPromptKey(lid)
	now := time.Now().UTC()
	w := &Watcher{Pool: pool, Now: func() time.Time { return now }, staleAt: now}
	sweep := func() {
		if err := w.Sweep(ctx); err != nil {
			t.Logf("sweep (other checks may fail in a bare database): %v", err)
		}
	}

	// one failed check: tripping, no prompt
	exec(t, pool, `update trade_thesis_predicates set state = 'tripping', trip_count = 1, last_checked_at = now(), last_value = '1.8' where lock_id = $1 and predicate_id = 'floor'`, lid)
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; ok {
		t.Fatal("one failed check prompted the exit")
	}
	// the second in a row: broken, the prompt needs you
	exec(t, pool, `update trade_thesis_predicates set state = 'broken', trip_count = 2, broken_at = now(), last_checked_at = now(), last_value = '1.75'
		where lock_id = $1 and predicate_id = 'floor'`, lid)
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; !ok {
		t.Fatalf("no exit prompt: %v", openRows(t, pool, notify.ExitPrompt))
	}
	var sev, title, body, href string
	if err := pool.QueryRow(ctx, `select severity, title, body, href from notifications where dedupe_key = $1 and resolved_at is null`, key).Scan(&sev, &title, &body, &href); err != nil {
		t.Fatal(err)
	}
	if sev != "needs_you" || title != "CL thesis broken: close the position" || href != "/portfolio?position="+sid ||
		body != "The locked condition failed on two checks in a row. Floor: the price read $1.75 on "+figures.Day(time.Now())+", below the $2.00 floor (2 checks in a row). Close the position from the book; nothing closes on its own." {
		t.Fatalf("prompt: %s %q %q %q", sev, title, body, href)
	}
	// a structural failure is worth knowing, with no prompt of its own
	exec(t, pool, `update trade_thesis_predicates set state = 'broken', trip_count = 3, broken_at = now(), last_checked_at = now() where lock_id = $1 and predicate_id = 'trend'`, lid)
	sweep()
	tk := notify.Key(notify.ThesisBroken, "trade", lid, "trend")
	if _, ok := openRows(t, pool, notify.ThesisBroken)[tk]; !ok {
		t.Fatal("no worth knowing row for the structural failure")
	}
	_ = pool.QueryRow(ctx, `select severity from notifications where dedupe_key = $1 and resolved_at is null`, tk).Scan(&sev)
	if sev != "worth_knowing" {
		t.Fatalf("structural: %s", sev)
	}
	// dismissed with a reason: closed, and the sweep does not reopen it
	if err := portfolio.DismissExit(ctx, pool, lid, "[a paper trade I keep]"); err != nil {
		t.Fatal(err)
	}
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; ok {
		t.Fatal("the sweep reopened a dismissed prompt")
	}
	// a later break prompts again
	later := time.Now().UTC().Add(time.Minute)
	exec(t, pool, `update trade_thesis_predicates set broken_at = $2 where lock_id = $1 and predicate_id = 'floor'`, lid, later)
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; !ok {
		t.Fatal("a later break did not prompt again")
	}
	// closing the position (by the operator) resolves it
	zero := 0.0
	if _, err := portfolio.InsertLog(ctx, pool, portfolio.LogInput{PortfolioID: pid, SubjectID: sid, QtyTotal: &zero, Price: 1.7, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; ok {
		t.Fatal("still open after the close")
	}
	if _, ok := openRows(t, pool, notify.ThesisBroken)[tk]; ok {
		t.Fatal("the structural row outlived the position")
	}
}

// A faulty locked condition never breaks the trade (migration 0046): PUMP's
// revenue floor, measured by total value locked and already under its floor
// when it was locked, broke on two checks and prompted the exit. Here the
// same shape, with a placeholder coin: the sweep marks it faulty, resolves
// the exit prompt and the alert that rest on it, and raises no new one;
// the figures stay on the condition. A sound fatal condition breaking
// afterwards still prompts, with its figures.
func TestFaultyConditionNeverPromptsTheExit(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var sid, pid, th string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Coin F]', 'CF', 'watchlist') returning id::text`,
		"CF"+time.Now().Format("150405.000000")).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ('[Book F]') returning id::text`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from position_log where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from trade_theses where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from jobs where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from thesis where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, pid)
	})
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
		values ($1, $2, 1, 'active', 'hold', 12, '[Coin F] claim', 'Body.') returning id::text`, sid, pid).Scan(&th); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values
		($1, 'revenue_floor', 'hard', '30-day protocol revenue annualized stays above $400M',
		 '{"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd", "value_at_freeze": 349670375.09, "persistence": {"consecutive_checks": 3}}', 'fatal', 'holding'),
		($1, 'price_floor', 'hard', 'Price holds above $2', '{"metric": "price.spot", "op": "lt", "threshold": 2, "unit": "usd", "value_at_freeze": 3}', 'fatal', 'holding')`, th)
	q := 10.0
	res, err := portfolio.InsertLog(ctx, pool, portfolio.LogInput{PortfolioID: pid, SubjectID: sid, QtyDelta: &q, Price: 3, Source: "manual"})
	if err != nil || res.LockID == "" {
		t.Fatalf("open: %v %+v", err, res)
	}
	lid := res.LockID
	key := portfolio.ExitPromptKey(lid)
	// locking marks it at once
	var state, reason string
	if err := pool.QueryRow(ctx, `select state, coalesce(faulty_reason, '') from trade_thesis_predicates where lock_id = $1 and predicate_id = 'revenue_floor'`, lid).Scan(&state, &reason); err != nil {
		t.Fatal(err)
	}
	if state != "faulty" || reason != "The claim says revenue; it measures total value locked. Already below its floor when locked" {
		t.Fatalf("at lock: %s %q", state, reason)
	}
	// as it stood before 0046: broken on two checks, an exit prompt open,
	// the alert on its thesis open, not checked for faults yet
	exec(t, pool, `update trade_thesis_predicates set state = 'broken', trip_count = 2, broken_at = now(), last_checked_at = now(), last_value = '347538328.2',
		faulty_reason = null, faulty_at = null, fault_checked_at = null where lock_id = $1 and predicate_id = 'revenue_floor'`, lid)
	var evID int64
	if err := pool.QueryRow(ctx, `insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, 'revenue_floor', 'breach', '{}') returning id`, th).Scan(&evID); err != nil {
		t.Fatal(err)
	}
	if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.ExitPrompt, Severity: notify.NeedsYou, Title: "CF thesis broken: close the position", Body: "old",
		SubjectID: sid, DedupeKey: key, Condition: true, Payload: map[string]any{"lock_id": lid}}); err != nil {
		t.Fatal(err)
	}
	alertKey := "alert:fixture:" + sid + ":event"
	if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.ThesisBroken, Severity: notify.WorthKnowing, Title: "CF thesis breached: revenue_floor", Body: "old",
		SubjectID: sid, DedupeKey: alertKey, Payload: map[string]any{"event_id": evID}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; !ok {
		t.Fatal("fixture: no open exit prompt")
	}
	now := time.Now().UTC()
	w := &Watcher{Pool: pool, Now: func() time.Time { return now }, staleAt: now}
	sweep := func() {
		if err := w.Sweep(ctx); err != nil {
			t.Logf("sweep (other checks may fail in a bare database): %v", err)
		}
	}
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; ok {
		t.Fatal("an exit prompt resting only on a faulty condition stayed open")
	}
	if _, ok := openRows(t, pool, notify.ThesisBroken)[alertKey]; ok {
		t.Fatal("the alert on the faulty condition stayed open")
	}
	l, err := portfolio.OpenLock(ctx, pool, pid, sid)
	if err != nil || l == nil {
		t.Fatal(err)
	}
	if l.State == portfolio.LockBroken || l.ExitPrompt || len(l.Broken) != 0 || len(l.Faulty) != 1 {
		t.Fatalf("lock: %s prompt=%v broken=%d faulty=%d", l.State, l.ExitPrompt, len(l.Broken), len(l.Faulty))
	}
	f := l.Faulty[0]
	if f.StateLine != "Faulty condition, not counted" || f.Reading.Words.Measures != "Measures: total value locked" || f.Reading.Words.Latest == "" ||
		f.Reading.Words.Gap != "13.1% below the floor" || f.Reading.Words.AtLock != "$349.7M at lock" {
		t.Fatalf("faulty condition: %q %+v", f.StateLine, f.Reading.Words)
	}
	var kept int
	_ = pool.QueryRow(ctx, `select count(*) from trade_condition_faults where lock_id = $1 and old_state = 'holding' and marked_by = 'core'`, lid).Scan(&kept)
	if kept != 1 {
		t.Fatalf("the rollback record: %d", kept)
	}
	// a second sweep changes nothing
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; ok {
		t.Fatal("the second sweep opened a prompt")
	}
	// the sound fatal condition breaking still prompts, with its figures
	exec(t, pool, `update trade_thesis_predicates set state = 'broken', trip_count = 2, broken_at = now(), last_checked_at = now(), last_value = '1.75'
		where lock_id = $1 and predicate_id = 'price_floor'`, lid)
	sweep()
	if _, ok := openRows(t, pool, notify.ExitPrompt)[key]; !ok {
		t.Fatal("a sound condition breaking did not prompt")
	}
	var body string
	var payload map[string]any
	if err := pool.QueryRow(ctx, `select body, payload from notifications where dedupe_key = $1 and resolved_at is null`, key).Scan(&body, &payload); err != nil {
		t.Fatal(err)
	}
	want := "The locked condition failed on two checks in a row. Price floor: the price read $1.75 on " + figures.Day(time.Now()) +
		", below the $2.00 floor (2 checks in a row). At lock it read $3.00. Close the position from the book; nothing closes on its own. One faulty condition is not counted."
	if body != want {
		t.Fatalf("body:\n got  %q\n want %q", body, want)
	}
	rs, _ := payload["readings"].([]any)
	if len(rs) != 1 {
		t.Fatalf("payload readings: %v", payload)
	}
	r0, _ := rs[0].(map[string]any)
	rd, _ := r0["reading"].(map[string]any)
	if r0["predicate_id"] != "price_floor" || rd["last_value"] != 1.75 || rd["threshold"] != 2.0 || rd["metric_label"] != "the price" || rd["streak"] != 2.0 {
		t.Fatalf("payload reading: %v", r0)
	}
}
