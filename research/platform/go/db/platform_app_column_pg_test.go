package db_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"github.com/mide-clp/mandate/research/platform/migrations"
)

// researchVerbs is the verb list of the newest research migration that sets
// events_verb_check (0040 today), read from the research folder.
func researchVerbs(t *testing.T) []string {
	t.Helper()
	root, err := dbtest.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(root, "core", "internal", "db", "migrations", "*.sql"))
	sort.Strings(files)
	src := ""
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), "add constraint events_verb_check") {
			src = string(b)
		}
	}
	return verbsIn(t, src)
}

func verbsIn(t *testing.T, src string) []string {
	t.Helper()
	i := strings.Index(src, "verb in (")
	if i < 0 {
		t.Fatal("no verb list")
	}
	rest := src[i+len("verb in ("):]
	rest = rest[:strings.Index(rest, ")")]
	var out []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(rest, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// The app column is added in place to the four shared tables, default
// research, so research writes are untouched; research rows keep the research
// verb list; another app's rows need a registered verb and arrive only
// through the functions that stamp the app from the calling role.
func TestAppColumns(t *testing.T) {
	ctx, pool := migrated(t)

	for _, tbl := range []string{"cost_ledger", "events", "notifications", "alert_rules"} {
		var def, null string
		if err := pool.QueryRow(ctx, `select column_default, is_nullable from information_schema.columns
			where table_schema = 'public' and table_name = $1 and column_name = 'app'`, tbl).Scan(&def, &null); err != nil {
			t.Fatalf("%s.app: %v", tbl, err)
		}
		if def != "'research'::text" || null != "NO" {
			t.Errorf("%s.app default %s nullable %s", tbl, def, null)
		}
	}
	var cdef string
	if err := pool.QueryRow(ctx, `select pg_get_constraintdef(oid) from pg_constraint where conname = 'events_verb_check'`).Scan(&cdef); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cdef, "app <> 'research'") {
		t.Fatalf("events_verb_check lost the app clause: %s", cdef)
	}
	live := verbsIn(t, strings.ReplaceAll(strings.ReplaceAll(cdef, "::text", ""), "ARRAY[", "verb in ("))
	if got, want := strings.Join(live, ","), strings.Join(researchVerbs(t), ","); got != want {
		t.Fatalf("research verbs\nlive     %s\nresearch %s", got, want)
	}
	b, err := migrations.FS.ReadFile("0002_app_column.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(verbsIn(t, string(b)), ","), strings.Join(researchVerbs(t), ","); got != want {
		t.Fatalf("0002 verbs differ from the research list\n0002     %s\nresearch %s", got, want)
	}
	if _, err := pool.Exec(ctx, string(b)); err != nil {
		t.Fatalf("0002 does not re-run: %v", err)
	}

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
	role := fmt.Sprintf("meme_appcol_test_%d", time.Now().UnixNano()%1_000_000)
	must(`create role ` + role + ` nologin`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from events where entity = 'appcol_test'`)
		_ = exec(`delete from cost_ledger where request_id = 'appcol_test'`)
		_ = exec(`delete from notifications where entity = 'appcol_test'`)
		_ = exec(`delete from platform.verbs where verb = 'appcol_screened'`)
		_ = exec(`drop owned by ` + role)
		_ = exec(`drop role ` + role)
	}()

	// research writes as before: no app named, research verbs only
	must(`insert into events (topic, entity, entity_id, verb) values ('appcol', 'appcol_test', 'r1', 'started')`)
	if err := exec(`insert into events (topic, entity, entity_id, verb) values ('appcol', 'appcol_test', 'r2', 'appcol_screened')`); err == nil {
		t.Fatal("a research row took a verb outside the research list")
	}
	must(`insert into cost_ledger (kind, provider, model, called_at, usage_raw, cost_usd, request_id)
		values ('other', 'deepseek', 'deepseek-flash', now(), '{}', 0.02, 'appcol_test')`)
	var app string
	if err := conn.QueryRow(ctx, `select app from events where entity = 'appcol_test'`).Scan(&app); err != nil || app != "research" {
		t.Fatalf("research event app %q %v", app, err)
	}
	if err := exec(`select platform.emit('started', 'appcol', 'appcol_test', 'r3')`); err == nil {
		t.Fatal("the research app wrote through platform.emit")
	}

	must(`grant usage on schema platform to ` + role)
	must(`grant execute on all functions in schema platform to ` + role)
	must(`set session authorization ` + role)
	if err := exec(`select platform.emit('appcol_screened', 'meme.appcol', 'appcol_test', 'm1')`); err == nil {
		t.Fatal("an unregistered verb was accepted for the desk")
	}
	must(`reset session authorization`)
	must(`insert into platform.verbs (app, verb) values ('meme', 'appcol_screened')`)
	must(`set session authorization ` + role)
	must(`select platform.emit('appcol_screened', 'meme.appcol', 'appcol_test', 'm1', '{"n": 1}', 'meme-core')`)
	must(`select platform.record_cost('{"kind": "other", "provider": "deepseek", "model": "deepseek-flash",
		"cost_usd": 0.01, "request_id": "appcol_test", "usage_raw": {"in": 10}}')`)
	must(`select platform.notify('alert', 'fyi', 'appcol', 'body', 'appcol-key', null, 'appcol_test', 'n1')`)
	must(`select platform.notify('alert', 'fyi', 'appcol again', 'body', 'appcol-key', null, 'appcol_test', 'n1')`)
	var mine int
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_costs() where job_id is null`).Scan(&mine); err != nil || mine != 1 {
		t.Fatalf("my_costs %d %v (the desk sees only its own row)", mine, err)
	}
	for _, q := range []string{`select 1 from cost_ledger limit 1`, `select 1 from events limit 1`, `insert into events (topic, entity, entity_id) values ('x', 'appcol_test', 'x')`} {
		if err := exec(q); err == nil {
			t.Errorf("the desk's role ran %s directly", q)
		}
	}
	must(`reset session authorization`)
	var evApp, dedupe string
	var count int
	if err := conn.QueryRow(ctx, `select app from events where entity = 'appcol_test' and verb = 'appcol_screened'`).Scan(&evApp); err != nil || evApp != "meme" {
		t.Fatalf("desk event app %q %v", evApp, err)
	}
	if err := conn.QueryRow(ctx, `select dedupe_key, count from notifications where entity = 'appcol_test'`).Scan(&dedupe, &count); err != nil || dedupe != "meme:appcol-key" || count != 2 {
		t.Fatalf("notification %q %d %v", dedupe, count, err)
	}
	if err := conn.QueryRow(ctx, `select app from cost_ledger where request_id = 'appcol_test' and cost_usd = 0.01`).Scan(&app); err != nil || app != "meme" {
		t.Fatalf("desk ledger row app %q %v", app, err)
	}
}
