package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

func TestSlugGroupsLikeCauses(t *testing.T) {
	if a, b := slug("Timed out after 120 s"), slug("timed out after 90 s"); a != b || a != "timed-out-after-s" {
		t.Fatalf("%q %q", a, b)
	}
	if slug("") != "unknown" || slug("!!!") != "unknown" {
		t.Fatal("empty slug")
	}
}

func ev(topic string, verb events.Verb, id string, p map[string]any) events.Event {
	b, _ := json.Marshal(p)
	return events.Event{Seq: 1, TS: time.Now(), Topic: topic, EntityID: id, Verb: verb, Payload: b}
}

func TestFromEvent(t *testing.T) {
	w := &Watcher{Cause: func(s string) string {
		if strings.Contains(s, "timed out") {
			return "Timed out"
		}
		return ""
	}}
	n, ok := w.FromEvent(ev("job.finished", events.Errored, "j1", map[string]any{"status": "failed", "error": "read timed out", "subject": "[Coin A]", "kind": "research"}))
	if !ok || n.Kind != notify.JobFailed || n.Title != "Jobs failed: Timed out" || n.GroupKey != "job_failed:timed-out" || n.Body != "[Coin A], deep dive" {
		t.Fatalf("failed job: %+v", n)
	}
	if _, ok := w.FromEvent(ev("job.finished", "", "j2", map[string]any{"status": "done"})); ok {
		t.Fatal("a finished job tells nothing")
	}
	if _, ok := w.FromEvent(ev("job.finished", events.Errored, "j3", map[string]any{"status": "failed", "error": "interrupted by a restart, picked up again"})); ok {
		t.Fatal("an interruption is not a failure")
	}
	n, ok = w.FromEvent(ev("bundle.finished", events.Finished, "b1", map[string]any{"status": "done", "subject": "[Coin B]", "subject_id": "s1", "score": 72.4}))
	if !ok || n.Kind != notify.BundleReady || n.Severity != "" || n.DedupeKey != "bundle_ready:s1" || n.Body != "Evidence strength 72. Add it to the watchlist or pass." {
		t.Fatalf("bundle: %+v", n)
	}
	if _, ok := w.FromEvent(ev("bundle.finished", events.Errored, "b2", map[string]any{"status": "failed"})); ok {
		t.Fatal("a failed deep dive is a failed job, not a ready one")
	}
	n, ok = w.FromEvent(ev("theme.upside", "", "th1", map[string]any{"theme": "[Theme U]", "top": "coin-u", "top_symbol": "CU",
		"previous_top": "coin-v", "subject_id": "s9", "day": "2026-10-22"}))
	if !ok || n.Kind != notify.ThemeUpside || n.Severity != notify.WorthKnowing || n.Title != "Best upside now in [Theme U]: CU" ||
		n.Href != "/themes/th1" || n.DedupeKey != "theme_upside:th1:2026-10-22" || !strings.Contains(n.Body, "replaces coin-v") ||
		!strings.Contains(n.Body, "Nothing is bought") {
		t.Fatalf("upside: %+v", n)
	}
	n, ok = w.FromEvent(ev("asset.ask", "", "a1", map[string]any{"ask_id": "a1", "subject_id": "s7", "name": "[Example Coin]",
		"question": "Compare the upside with the downside risk", "proposals": 2.0}))
	if !ok || n.Kind != notify.AssetAsk || n.Severity != notify.WorthKnowing || n.Title != "Your question about [Example Coin] is answered" ||
		n.Href != "/assets/s7#asks" || n.DedupeKey != "asset_ask:a1" || n.SubjectID != "s7" || !strings.Contains(n.Body, `"Compare the upside`) ||
		!strings.Contains(n.Body, "2 actions; nothing runs until you accept") {
		t.Fatalf("ask: %+v", n)
	}
	if _, ok := w.FromEvent(ev("asset.ask", "", "a2", map[string]any{"name": "[Example Coin]"})); ok {
		t.Fatal("an answer with no asset or ask tells nothing")
	}
	n, ok = w.FromEvent(ev("controls.fallback", events.Switched, "research", map[string]any{"sentence": "Deep research moved to [Service B].", "key": "a>b"}))
	if !ok || n.Kind != notify.AISwitched || n.Title != "Deep research moved to [Service B]." {
		t.Fatalf("switch: %+v", n)
	}
	n, ok = w.FromEvent(ev("spend.mismatch", events.Errored, "p/2026-10-11", map[string]any{"phrase": "spend mismatch on 11 Oct"}))
	if !ok || n.Kind != notify.LedgerDrift || n.Title != "Spend mismatch on 11 Oct" {
		t.Fatalf("drift: %+v", n)
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func openRows(t *testing.T, pool *pgxpool.Pool, kind notify.Kind) map[string]int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `select dedupe_key, count from notifications where kind = $1 and acted_at is null and resolved_at is null`, string(kind))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		_ = rows.Scan(&k, &n)
		out[k] = n
	}
	return out
}

// The events pass starts at the newest event (no history), then turns the
// events after it into rows, failed jobs grouped by reason.
func TestEventsPass(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	kinds := []string{"job_failed", "job_interrupted", "bundle_ready", "report_created"}
	exec(t, pool, `delete from notifications where kind = any($1)`, kinds)
	exec(t, pool, `delete from alert_state where dedupe_key = $1`, CursorKey)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where kind = any($1)`, kinds)
		_, _ = pool.Exec(ctx, `delete from alert_state where dedupe_key = $1`, CursorKey)
	})
	w := &Watcher{Pool: pool, Cause: func(s string) string { return "Timed out" }}
	// history before the first run is never replayed
	events.EmitAs(ctx, pool, "Scheduler", events.Errored, "job.finished", "job", "old", map[string]any{"status": "failed", "error": "timed out"})
	if n, err := w.Events(ctx); err != nil || n != 0 {
		t.Fatalf("first run: %d %v", n, err)
	}
	for i := 0; i < 3; i++ {
		events.EmitAs(ctx, pool, "Scheduler", events.Errored, "job.finished", "job", fmt.Sprintf("w%d", i),
			map[string]any{"status": "failed", "error": "timed out", "subject": fmt.Sprintf("[Coin %c]", 'A'+i), "kind": "scout"})
	}
	events.EmitAs(ctx, pool, "Scheduler", events.Interrupted, "job.interrupted", "job", "wi", map[string]any{"name": "[Coin D]", "kind": "research"})
	events.EmitAs(ctx, pool, "Synthesis", "", "report.created", "report", "r1", map[string]any{"subject_name": "[Coin E]", "direction": "undervalued"})
	events.EmitAs(ctx, pool, "Scheduler", "", "job.finished", "job", "ok", map[string]any{"status": "done"})
	n, err := w.Events(ctx)
	if err != nil || n != 5 {
		t.Fatalf("second run wrote %d: %v", n, err)
	}
	failed := openRows(t, pool, notify.JobFailed)
	if len(failed) != 1 {
		t.Fatalf("failed jobs not grouped: %v", failed)
	}
	for _, c := range failed {
		if c != 3 {
			t.Fatalf("group count %d", c)
		}
	}
	if len(openRows(t, pool, notify.JobInterrupted)) != 1 || len(openRows(t, pool, notify.ReportCreated)) != 1 {
		t.Fatal("interrupted or report row missing")
	}
	// the notification.created events the pass wrote are not read back
	if n, err := w.Events(ctx); err != nil || n != 0 {
		t.Fatalf("third run: %d %v", n, err)
	}
}

// The sweep opens a row while a condition holds and resolves it when it
// clears: the kill switch, a paused stage, a failing feed, a failed pass, an
// exit-plan target; a ready deep dive resolves once its asset is decided.
func TestSweepOpensAndResolves(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	kinds := []string{"kill_switch", "stage_paused", "feed_failing", "loop_missed", "exit_target", "bundle_ready", "budget_stop"}
	clean := func() {
		_, _ = pool.Exec(ctx, `delete from notifications where kind = any($1)`, kinds)
		_, _ = pool.Exec(ctx, `delete from settings where key = 'kill_switch'`)
		_, _ = pool.Exec(ctx, `delete from feed_status where feed = 'test-feed'`)
		_, _ = pool.Exec(ctx, `delete from loop_runs where name = 'test.pass'`)
		_, _, _ = controls.Set(ctx, pool, "scout", false, "test", "")
	}
	clean()
	t.Cleanup(clean)
	// the stop and resume events What needs you reads: make the newest a resume
	events.EmitAs(ctx, pool, events.ActorYou, events.Resumed, "kill_switch", "settings", "kill_switch", map[string]any{"value": false})
	now := time.Now().UTC()
	w := &Watcher{Pool: pool, Now: func() time.Time { return now }, staleAt: now}

	exec(t, pool, `insert into settings (key, value) values ('kill_switch', 'true') on conflict (key) do update set value = 'true'`)
	if _, _, err := controls.Set(ctx, pool, "scout", true, "you", "[a note]"); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into feed_status (feed, last_run, last_ok, last_error) values ('test-feed', now(), now() - interval '2 hours', 'read timed out')`)
	exec(t, pool, `insert into loop_runs (name, last_started, last_finished, last_ok, last_error) values ('test.pass', now(), now(), false, 'boom')`)
	var sid, pid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, name, symbol, status, meta) values ('token', '[Coin X]', 'CX', 'researched',
		'{"exit_ladder": [{"label": "First exit", "price": 2, "sell": "25%"}, {"label": "Moon", "price": 10, "sell": "50%"}]}') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ('[Book T]') returning id::text`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from price_history where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
	})
	exec(t, pool, `insert into portfolio_positions (portfolio_id, subject_id, qty, status) values ($1, $2, 10, 'open')`, pid, sid)
	exec(t, pool, `insert into price_history (subject_id, price_usd, source) values ($1, 2.5, 'test')`, sid)
	if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.BundleReady, Title: "[Coin X] deep dive is ready for you", SubjectID: sid, DedupeKey: "bundle_ready:" + sid}); err != nil {
		t.Fatal(err)
	}

	if err := w.Sweep(ctx); err != nil {
		t.Logf("sweep (other checks may fail in a bare database): %v", err)
	}
	for k, want := range map[notify.Kind]string{notify.KillSwitch: "kill_switch:", notify.StagePaused: "stage_paused:scout",
		notify.FeedFailing: "feed_failing:test-feed", notify.LoopMissed: "loop_missed:failed:test.pass", notify.ExitTarget: "exit_target:" + sid + ":2"} {
		if _, ok := openRows(t, pool, k)[want]; !ok {
			t.Errorf("%s: %s not open: %v", k, want, openRows(t, pool, k))
		}
	}
	if len(openRows(t, pool, notify.ExitTarget)) != 1 {
		t.Errorf("only the reached rung: %v", openRows(t, pool, notify.ExitTarget))
	}
	// a second sweep changes nothing (no count, no new rows)
	_ = w.Sweep(ctx)
	if c := openRows(t, pool, notify.KillSwitch)["kill_switch:"]; c != 1 {
		t.Errorf("kill switch counted again: %d", c)
	}

	// everything clears
	exec(t, pool, `update settings set value = 'false' where key = 'kill_switch'`)
	if _, _, err := controls.Set(ctx, pool, "scout", false, "you", ""); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `update feed_status set last_error = null, last_ok = now() where feed = 'test-feed'`)
	exec(t, pool, `update loop_runs set last_ok = true, last_error = null where name = 'test.pass'`)
	exec(t, pool, `update price_history set price_usd = 1.5 where subject_id = $1`, sid)
	exec(t, pool, `update subjects set status = 'watchlist' where id = $1`, sid)
	_ = w.Sweep(ctx)
	for _, k := range []notify.Kind{notify.KillSwitch, notify.StagePaused, notify.FeedFailing, notify.ExitTarget, notify.BundleReady} {
		if open := openRows(t, pool, k); len(open) != 0 {
			t.Errorf("%s still open: %v", k, open)
		}
	}
	if open := openRows(t, pool, notify.LoopMissed); open["loop_missed:failed:test.pass"] != 0 {
		t.Errorf("failed pass still open: %v", open)
	}
}

// Every automatic exit the trader queues is told once (migration 0057); a
// manual or veto sell is not, and nothing is resolved by a later sweep.
func TestAutoExitsTellEachExitOnce(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Now().UTC()
	w := &Watcher{Pool: pool, Now: func() time.Time { return now }, staleAt: now}
	var sid, pos string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, name, symbol, status) values ('token', '[Coin S]', 'CS', 'position') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into positions (subject_id, mint, symbol, mode, status, average_cost_sol, last_price_sol)
		values ($1, 'FakeMintS', 'CS', 'paper', 'closing', 0.001, 0.0007) returning id::text`, sid).Scan(&pos); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from orders where position_id = $1`, pos)
		_, _ = pool.Exec(ctx, `delete from positions where id = $1`, pos)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
	})
	for _, reason := range []string{"stop_loss", "take_profit_2", "veto", "manual"} {
		exec(t, pool, `insert into orders (position_id, side, venue, mode, mint, amount_in, sell_pct, reason) values ($1, 'sell', 'paper', 'paper', 'FakeMintS', 1, 100, $2)`, pos, reason)
	}
	if err := w.autoExits(ctx); err != nil {
		t.Fatal(err)
	}
	open := openRows(t, pool, notify.AutoExit)
	var titles []string
	rows, _ := pool.Query(ctx, `select title, severity from notifications where kind = 'auto_exit' and subject_id = $1 order by title`, sid)
	for rows.Next() {
		var title, sev string
		_ = rows.Scan(&title, &sev)
		if sev != "worth_knowing" {
			t.Errorf("severity %s", sev)
		}
		titles = append(titles, title)
	}
	rows.Close()
	if len(titles) != 2 || !strings.Contains(titles[0], "on its stop loss") || !strings.Contains(titles[1], "on its take profit stage 2") {
		t.Fatalf("titles %v (open %v)", titles, open)
	}
	if err := w.autoExits(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from notifications where kind = 'auto_exit' and subject_id = $1 and count = 1`, sid).Scan(&n)
	if n != 2 {
		t.Fatalf("a second sweep must not add or count: %d rows at count 1", n)
	}
}

// The loops' own notices: a crash counts on one open row.
func TestLoopRestartedCounts(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	exec(t, pool, `delete from notifications where dedupe_key = 'loop_missed:restarted:test.loop'`)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where dedupe_key = 'loop_missed:restarted:test.loop'`)
	})
	f := LoopRestarted(pool)
	f("test.loop", "boom")
	f("test.loop", "boom again")
	if c := openRows(t, pool, notify.LoopMissed)["loop_missed:restarted:test.loop"]; c != 2 {
		t.Fatalf("restart count %d", c)
	}
}

// Retention: read FYI after 30 days, the rest after the setting, never an
// unread row that needs you.
func TestPrune(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	exec(t, pool, `delete from notifications where dedupe_key like 't:prune:%'`)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from notifications where dedupe_key like 't:prune:%'`) })
	for _, r := range []struct {
		key, sev string
		days     int
		read     bool
	}{
		{"fyi-read-40", "fyi", 40, true}, {"fyi-unread-40", "fyi", 40, false}, {"wk-read-200", "worth_knowing", 200, true},
		{"ny-unread-400", "needs_you", 400, false}, {"ny-read-200", "needs_you", 200, true}, {"wk-read-100", "worth_knowing", 100, true},
	} {
		exec(t, pool, `insert into notifications (kind, severity, title, dedupe_key, first_at, last_at, read_at)
			values ('alert', $1, 'x', 't:prune:' || $2, now() - make_interval(days => $3), now() - make_interval(days => $3), case when $4 then now() end)`,
			r.sev, r.key, r.days, r.read)
	}
	if _, err := notify.Prune(ctx, pool, 180); err != nil {
		t.Fatal(err)
	}
	var left []string
	rows, _ := pool.Query(ctx, `select substr(dedupe_key, 9) from notifications where dedupe_key like 't:prune:%' order by 1`)
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		left = append(left, k)
	}
	rows.Close()
	if strings.Join(left, ",") != "fyi-unread-40,ny-unread-400,wk-read-100" {
		t.Fatalf("left %v", left)
	}
}
