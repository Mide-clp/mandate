package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigrations0050And0051 run twice to the same result: the review,
// news and scan tables, the radar tables, the new notification kinds and
// the radar theme source, each re-runnable.
func TestMigrations0050And0051(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, name := range []string{"migrations/0050_theme_review.sql", "migrations/0051_trend_radar.sql"} {
		body, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(body))
		exec(string(body))
	}
	for _, table := range []string{"theme_news_reads", "theme_scan_runs", "theme_reviews", "theme_review_items", "trend_radar", "trend_radar_dismissals"} {
		var ok bool
		if err := pool.QueryRow(ctx, `select to_regclass($1) is not null`, table).Scan(&ok); err != nil || !ok {
			t.Fatalf("%s missing: %v", table, err)
		}
	}
	var prefs int
	if err := pool.QueryRow(ctx, `select count(*) from notification_prefs where kind in ('theme_review', 'theme_condition', 'trend_emerging') and in_app and not external`).Scan(&prefs); err != nil || prefs != 3 {
		t.Fatalf("prefs %d %v", prefs, err)
	}
	// the new kinds are accepted, and an unknown one still is not
	exec(`insert into notifications (kind, severity, title, dedupe_key) values ('trend_emerging', 'worth_knowing', '[t]', 'tt-0051')`)
	exec(`delete from notifications where dedupe_key = 'tt-0051'`)
	if _, err := pool.Exec(ctx, `insert into notifications (kind, severity, title, dedupe_key) values ('tt_unknown', 'fyi', '[t]', 'tt-0051')`); err == nil {
		t.Fatal("an unknown kind was accepted")
	}
	// a radar theme can be stored; a made up source cannot
	var sid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('theme', 'tt-0051-radar', '[Radar]', 'theme') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from themes where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
	})
	exec(`insert into themes (subject_id, slug, name, source) values ($1, 'tt-0051-radar', '[Radar]', 'radar')`, sid)
	if _, err := pool.Exec(ctx, `update themes set source = 'tt-made-up' where subject_id = $1`, sid); err == nil {
		t.Fatal("a made up source was accepted")
	}
	// one review a day, one item per theme
	var rid string
	if err := pool.QueryRow(ctx, `insert into theme_reviews (day) values ('2001-01-01') on conflict (day) do update set status = 'running' returning id::text`).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from theme_reviews where id = $1`, rid) })
	if _, err := pool.Exec(ctx, `insert into theme_review_items (review_id, theme_id, stage) select $1, id, 'rising' from themes where subject_id = $2`, rid, sid); err == nil {
		t.Fatal("a stage outside the five words was accepted")
	}
}
