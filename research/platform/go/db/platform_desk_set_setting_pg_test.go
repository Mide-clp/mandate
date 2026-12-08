package db_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestDeskSetSetting0004: the shared replacement of platform.set_setting.
// The desk's role may also write
// meme.tg.available, and the two budget step keys only as actor calibration,
// each from 50 to 99 with the sells only step above the slower reviews step;
// never meme.ai_line_usd. The platform API still writes any desk key.
func TestDeskSetSetting0004(t *testing.T) {
	ctx, pool := migrated(t)
	role := fmt.Sprintf("meme_p4_test_%d", time.Now().UnixNano()%1_000_000)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	exec := func(q string, args ...any) error { _, err := conn.Exec(ctx, q, args...); return err }
	must := func(q string, args ...any) {
		t.Helper()
		if err := exec(q, args...); err != nil {
			t.Fatalf("%s %v: %v", q, args, err)
		}
	}
	keys := `('meme.ladder_slow_pct', 'meme.ladder_exits_only_pct', 'meme.tg.available', 'meme.ai_line_usd')`
	must(`create role ` + role + ` nologin`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from platform.settings where key in ` + keys)
		_ = exec(`delete from platform.settings_audit where key in ` + keys)
		_ = exec(`drop owned by ` + role)
		_ = exec(`drop role ` + role)
	}()
	must(`grant usage on schema platform to ` + role)
	must(`grant execute on all functions in schema platform to ` + role)

	// the platform API seeds the desk's values, as the desk's 0001 does
	must(`select platform.set_setting('meme.ladder_slow_pct', '90'::jsonb, 'operator')`)
	must(`select platform.set_setting('meme.ladder_exits_only_pct', '97'::jsonb, 'operator')`)
	must(`select platform.set_setting('meme.ai_line_usd', '4.0'::jsonb, 'operator')`)

	must(`set session authorization ` + role)
	set := func(key, value, actor string) error {
		return exec(`select platform.set_setting($1, $2::jsonb, $3, 'test')`, key, value, actor)
	}
	refused := []struct{ key, value, actor, why string }{
		{"meme.ladder_slow_pct", "92", "operator", "only as actor calibration"},
		{"meme.ladder_slow_pct", "92", "desk", "only as actor calibration"},
		{"meme.ladder_slow_pct", "49", "calibration", "from 50 to 99"},
		{"meme.ladder_exits_only_pct", "100", "calibration", "from 50 to 99"},
		{"meme.ladder_slow_pct", `"92"`, "calibration", "must be a number"},
		{"meme.ladder_slow_pct", "97", "calibration", "must stay below"},
		{"meme.ladder_exits_only_pct", "90", "calibration", "must stay above"},
		{"meme.ai_line_usd", "10", "calibration", "may not write"},
		{"meme.ladder_slow_interval_seconds", "300", "calibration", "may not write"},
		{"meme.enabled", "true", "calibration", "may not write"},
	}
	for _, r := range refused {
		err := set(r.key, r.value, r.actor)
		if err == nil || !strings.Contains(err.Error(), r.why) {
			t.Errorf("%s = %s by %s: want a refusal saying %q, got %v", r.key, r.value, r.actor, r.why, err)
		}
	}
	// the recalibration writes both keys every week, even unchanged
	for _, w := range [][2]string{{"meme.ladder_slow_pct", "90"}, {"meme.ladder_exits_only_pct", "97"},
		{"meme.ladder_exits_only_pct", "99"}, {"meme.ladder_slow_pct", "94"}} {
		if err := set(w[0], w[1], "calibration"); err != nil {
			t.Fatalf("calibration %s = %s: %v", w[0], w[1], err)
		}
	}
	must(`select platform.set_setting('meme.tg.available', '[{"chat_id": 1, "title": "x"}]'::jsonb, 'sidecar')`)
	must(`select platform.set_setting('meme.halt', 'true'::jsonb, 'meme-core')`)
	var n int
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_settings_audit()
		where key in ('meme.ladder_slow_pct', 'meme.ladder_exits_only_pct') and actor = 'calibration'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("calibration audit rows %d %v", n, err)
	}
	must(`reset session authorization`)
	var slow, exits, line string
	if err := conn.QueryRow(ctx, `select
		(select value::text from platform.settings where app = 'meme' and key = 'meme.ladder_slow_pct'),
		(select value::text from platform.settings where app = 'meme' and key = 'meme.ladder_exits_only_pct'),
		(select value::text from platform.settings where app = 'meme' and key = 'meme.ai_line_usd')`).Scan(&slow, &exits, &line); err != nil {
		t.Fatal(err)
	}
	if slow != "94" || exits != "99" || line != "4.0" {
		t.Fatalf("slow %s exits %s line %s", slow, exits, line)
	}
	// the platform API is not bound by the desk's limits
	must(`select platform.set_setting('meme.ladder_slow_pct', '20'::jsonb, 'operator')`)
	var owner string
	var public bool
	if err := conn.QueryRow(ctx, `select pg_get_userbyid(p.proowner), has_function_privilege('public', p.oid, 'execute')
		from pg_proc p join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = 'platform' and p.proname = 'set_setting'`).Scan(&owner, &public); err != nil || owner != "platform_owner" || public {
		t.Fatalf("set_setting owner %s, public execute %v (%v)", owner, public, err)
	}
}
