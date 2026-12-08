package db_test

import (
	"fmt"
	"testing"
	"time"
)

// Per app budget lines in platform.app_budgets under the
// platform's daily cap, which stays exactly as it was; only the platform sets
// a line, and an app reads its own.
func TestAppBudgets(t *testing.T) {
	ctx, pool := migrated(t)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	exec := func(q string, args ...any) error { _, err := conn.Exec(ctx, q, args...); return err }
	must := func(q string, args ...any) {
		t.Helper()
		if err := exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	capOf := func() string {
		var s string
		if err := conn.QueryRow(ctx, `select coalesce((select daily_usd::text from budgets where id = 1), 'none')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	// the test's own day: a cap of its own (an app's migrations, such as
	// Mandate's $2, set the shared one below the lines tried here), and the
	// one it found put back after
	var had bool
	var found *string
	if err := conn.QueryRow(ctx, `select exists (select 1 from budgets where id = 1), (select daily_usd::text from budgets where id = 1)`).Scan(&had, &found); err != nil {
		t.Fatal(err)
	}
	must(`insert into budgets (id, daily_usd) values (1, 10) on conflict (id) do update set daily_usd = 10`)
	defer func() {
		_ = exec(`reset session authorization`)
		if had {
			_ = exec(`update budgets set daily_usd = $1::numeric where id = 1`, found)
		} else {
			_ = exec(`delete from budgets where id = 1`)
		}
	}()
	before := capOf()
	role := fmt.Sprintf("meme_budget_test_%d", time.Now().UnixNano()%1_000_000)
	must(`create role ` + role + ` nologin`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from platform.app_budgets where app = 'meme'`)
		_ = exec(`drop owned by ` + role)
		_ = exec(`drop role ` + role)
	}()

	must(`select platform.set_app_budget('meme', 4.00, '[{"step": "slow", "pct": 90}]', 'operator')`)
	if err := exec(`select platform.set_app_budget('meme', (select daily_usd + 1 from budgets where id = 1), '[]', 'operator')`); err == nil {
		t.Fatal("a line above the daily cap was accepted")
	}
	if err := exec(`insert into platform.app_budgets (app, ai_line_usd, updated_by) values ('research', 1, 'x')`); err == nil {
		t.Fatal("a research line was written; the research budgets stay in public.budgets")
	}
	must(`grant usage on schema platform to ` + role)
	must(`grant execute on all functions in schema platform to ` + role)
	must(`set session authorization ` + role)
	if err := exec(`select platform.set_app_budget('meme', 9.00, '[]', 'meme-core')`); err == nil {
		t.Fatal("the desk raised its own line")
	}
	var line string
	var capUSD *string
	if err := conn.QueryRow(ctx, `select ai_line_usd::text, daily_cap_usd::text from platform.my_budget()`).Scan(&line, &capUSD); err != nil || line != "4.00" {
		t.Fatalf("my_budget %q %v", line, err)
	}
	// the desk's reads and writer: its rows only
	must(`select platform.record_vendor_usage('jupiter', 'price/v3', 'ok', 1, null, 120)`)
	var n int
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_vendor_usage()`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("my_vendor_usage %d %v", n, err)
	}
	must(`reset session authorization`)
	must(`insert into platform.vendor_usage (app, vendor, endpoint, status) values ('research', 'jupiter', 'x', 'ok')`)
	must(`insert into platform.verbs (app, verb) values ('meme', 'budget_seen') on conflict do nothing`)
	must(`insert into platform.settings_versions (app, key, version, value, author, active) values ('meme', 'meme.rails', 1, '{}', 'operator', true)`)
	must(`insert into events (topic, entity, entity_id, verb) values ('budget', 'budget_test', 'r', 'started')`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from events where entity = 'budget_test'`)
		_ = exec(`delete from platform.vendor_usage where vendor = 'jupiter'`)
		_ = exec(`delete from platform.settings_versions where key = 'meme.rails'`)
		_ = exec(`delete from platform.verbs where verb = 'budget_seen'`)
	}()
	must(`set session authorization ` + role)
	must(`select platform.emit('budget_seen', 'meme.budget', 'budget_test', 'm')`)
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_events(0, 100) where entity = 'budget_test'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("my_events %d %v (the desk sees only its own event)", n, err)
	}
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_vendor_usage()`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("my_vendor_usage %d %v", n, err)
	}
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_settings_versions('meme.rails') where active`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("my_settings_versions %d %v", n, err)
	}
	must(`reset session authorization`)
	if after := capOf(); after != before {
		t.Fatalf("the daily cap changed: %s to %s", before, after)
	}
}
