package db_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"github.com/mide-clp/mandate/research/platform/migrations"
)

func migrated(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return ctx, pool
}

func strs(t *testing.T, ctx context.Context, pool *pgxpool.Pool, q string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// Schema platform holds only the new tables and functions,
// owned by platform_owner, the functions are security definer and closed to
// public, the research settings are untouched, and an app's role writes only
// its halt and source switches while the platform API writes its segment.
func TestPlatformSchema(t *testing.T) {
	ctx, pool := migrated(t)

	if got := strs(t, ctx, pool, `select version from platform.schema_migrations order by 1`); len(got) == 0 || got[0] != "0001_platform.sql" {
		t.Fatalf("platform.schema_migrations %v", got)
	}
	tables := strs(t, ctx, pool, `select tablename from pg_tables where schemaname = 'platform' order by 1`)
	want := []string{"schema_migrations", "settings", "settings_audit", "settings_versions", "vendor_shares", "vendor_usage", "verbs"}
	// later steps add their own tables (0003: app_budgets); none of 0001's may be missing
	have := map[string]bool{}
	for _, x := range tables {
		have[x] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("platform.%s missing (have %v)", w, tables)
		}
	}
	if owners := strs(t, ctx, pool, `select distinct tableowner from pg_tables where schemaname = 'platform'`); len(owners) != 1 || owners[0] != "platform_owner" {
		t.Errorf("platform table owners %v", owners)
	}
	fns := strs(t, ctx, pool, `select p.proname || ':' || p.prosecdef || ':' || pg_get_userbyid(p.proowner) || ':' ||
		coalesce(has_function_privilege('public', p.oid, 'execute')::text, 'x')
		from pg_proc p join pg_namespace n on n.oid = p.pronamespace where n.nspname = 'platform' order by 1`)
	for _, name := range []string{"caller_app", "get_setting", "my_settings", "my_settings_audit", "my_vendor_usage", "get_kill_switch", "set_setting"} {
		found := false
		for _, f := range fns {
			if strings.HasPrefix(f, name+":") {
				found = true
				if f != name+":true:platform_owner:false" {
					t.Errorf("function %s: %s (want security definer, owner platform_owner, no public execute)", name, f)
				}
			}
		}
		if !found {
			t.Errorf("platform.%s missing", name)
		}
	}
	// the research settings stay in public.settings, unchanged in shape
	if cols := strs(t, ctx, pool, `select column_name from information_schema.columns where table_schema = 'public' and table_name = 'settings' order by 1`); strings.Join(cols, ",") != "key,updated_at,value" {
		t.Errorf("public.settings columns %v", cols)
	}

	// re-runnable: the file applies again on top of itself
	sqlb, err := migrations.FS.ReadFile("0001_platform.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sqlb)); err != nil {
		t.Fatalf("0001 does not re-run: %v", err)
	}

	// an app's role and the platform API
	role := fmt.Sprintf("meme_schema_test_%d", time.Now().UnixNano()%1_000_000)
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
	must(`create role ` + role + ` nologin`)
	defer func() {
		_ = exec(`reset session authorization`)
		_ = exec(`delete from platform.settings where key like 'meme.schema_%' or key in ('meme.halt', 'meme.sources.feed:schema.enabled')`)
		_ = exec(`delete from platform.settings_audit where key like 'meme.schema_%' or key in ('meme.halt', 'meme.sources.feed:schema.enabled')`)
		_ = exec(`drop owned by ` + role)
		_ = exec(`drop role ` + role)
	}()
	must(`grant usage on schema platform to ` + role)
	must(`grant execute on all functions in schema platform to ` + role)

	// the platform API (a research role) writes any key of the desk's segment
	must(`select platform.set_setting('meme.schema_line', '4.0'::jsonb, 'operator', 'test')`)
	if err := exec(`select platform.set_setting('kill_switch', 'true'::jsonb, 'operator')`); err == nil {
		t.Fatal("a research key was written into platform.settings")
	}

	must(`set session authorization ` + role)
	var app string
	if err := conn.QueryRow(ctx, `select platform.caller_app()`).Scan(&app); err != nil || app != "meme" {
		t.Fatalf("caller_app %q %v", app, err)
	}
	must(`select platform.set_setting('meme.halt', 'true'::jsonb, 'meme-core')`)
	must(`select platform.set_setting('meme.sources.feed:schema.enabled', 'false'::jsonb, 'retro', 'expectancy below zero')`)
	for _, k := range []string{"meme.schema_line", "meme.ai_line_usd", "research.halt", "kill_switch"} {
		if err := exec(`select platform.set_setting($1, 'false'::jsonb, 'meme-core')`, k); err == nil {
			t.Errorf("the desk's role wrote %s", k)
		}
	}
	var halt string
	if err := conn.QueryRow(ctx, `select platform.get_setting('meme.halt')::text`).Scan(&halt); err != nil || halt != "true" {
		t.Fatalf("get_setting meme.halt %q %v", halt, err)
	}
	var kill bool
	if err := conn.QueryRow(ctx, `select platform.get_kill_switch()`).Scan(&kill); err != nil {
		t.Fatalf("get_kill_switch: %v", err)
	}
	var n int
	if err := conn.QueryRow(ctx, `select count(*) from platform.my_settings_audit() where actor = 'retro' and note = 'expectancy below zero'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit %d %v", n, err)
	}
	// the desk's role reads nothing directly
	if err := exec(`select 1 from platform.settings limit 1`); err == nil {
		t.Fatal("the desk's role read platform.settings directly")
	}
	must(`reset session authorization`)
	keys := strs(t, ctx, pool, `select key from platform.settings where key like 'meme.%' order by 1`)
	sort.Strings(keys)
	if strings.Join(keys, ",") != "meme.halt,meme.schema_line,meme.sources.feed:schema.enabled" {
		t.Fatalf("settings %v", keys)
	}
}
