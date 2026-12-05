package db_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The research migration 0063 widens cost_ledger_kind_check and
// notifications_kind_check the way platform 0002 widened events_verb_check: research
// rows keep the research lists; another app's rows (written through the
// platform functions) may carry their own kinds.
func TestAppKindsWidened(t *testing.T) {
	ctx, pool := migrated(t)
	for _, c := range []string{"cost_ledger_kind_check", "notifications_kind_check"} {
		var def string
		if err := pool.QueryRow(ctx, `select pg_get_constraintdef(oid) from pg_constraint where conname = $1`, c).Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "app <> 'research'") {
			t.Fatalf("%s lost the app clause: %s", c, def)
		}
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	exec := func(q string) error { _, err := conn.Exec(ctx, q); return err }
	must := func(q string) {
		t.Helper()
		if err := exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	role := fmt.Sprintf("meme_kinds_test_%d", time.Now().UnixNano()%1_000_000)
	must(`create role ` + role + ` nologin`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from cost_ledger where request_id = 'kinds_test'`)
		_ = exec(`delete from notifications where entity = 'kinds_test'`)
		_ = exec(`drop owned by ` + role)
		_ = exec(`drop role ` + role)
	}()

	// a research row keeps the research list
	if err := exec(`insert into cost_ledger (kind, provider, model, called_at, usage_raw, cost_usd, request_id)
		values ('meme_supervisor', 'deepseek', 'deepseek-flash', now(), '{}', 0.01, 'kinds_test')`); err == nil {
		t.Fatal("a research ledger row took a kind outside the research list")
	}
	if err := exec(`insert into notifications (kind, severity, title, entity, dedupe_key) values ('meme_halt', 'fyi', 't', 'kinds_test', 'kinds-r')`); err == nil {
		t.Fatal("a research notification took a kind outside the research list")
	}

	must(`grant usage on schema platform to ` + role)
	must(`grant execute on all functions in schema platform to ` + role)
	must(`set session authorization ` + role)
	must(`select platform.record_cost('{"kind": "meme_supervisor", "provider": "deepseek", "model": "deepseek-flash",
		"cost_usd": 0.01, "request_id": "kinds_test", "usage_raw": {"in": 10}}')`)
	must(`select platform.notify('meme_halt', 'fyi', 'kinds', 'body', 'kinds-key', null, 'kinds_test', 'n1')`)
	if err := exec(`select platform.notify('Bad Kind', 'fyi', 'kinds', 'body', 'kinds-bad', null, 'kinds_test', 'n2')`); err == nil {
		t.Fatal("a malformed kind was accepted for the desk")
	}
	must(`reset session authorization`)
	var n int
	if err := conn.QueryRow(ctx, `select (select count(*) from cost_ledger where request_id = 'kinds_test' and app = 'meme')
		+ (select count(*) from notifications where entity = 'kinds_test' and app = 'meme')`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("desk rows %d %v", n, err)
	}
}
