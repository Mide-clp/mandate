package themes

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// condTheme is an adopted theme with the perpetual futures shape of
// conditions: a structural basket floor, a breadth rule that cannot fail
// (eq 0, written when breadth read 0) and a watch volume floor.
func condTheme(t *testing.T, pool *pgxpool.Pool) (Theme, string) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	th, err := Create(ctx, tx, NewTheme{Slug: "tt-cond", Name: "[Theme A]", Source: "operator", Status: "active", CreatedBy: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	var thesis string
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body)
		values ($1, 1, 'active', 'accumulate', 3, '[Theme A] re-rates against BTC.', 'body') returning id::text`, th.SubjectID).Scan(&thesis); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, last_value) values
		($1, 'basket', 'hard', 'The basket keeps pace with BTC over 30 days', '{"metric": "theme.basket_rel_btc_30d", "op": "lt", "threshold": -15, "unit": "percent", "persistence": {"consecutive_checks": 5}}', 'structural', 'holding', '2.1'),
		($1, 'breadth_stays_zero', 'hard', 'Breadth expands beyond zero', '{"metric": "theme.breadth_30d", "op": "eq", "threshold": 0, "unit": "percent", "value_at_freeze": 0, "persistence": {"consecutive_checks": 7}}', 'structural', 'holding', '24'),
		($1, 'volume_fades', 'hard', 'Trading volume holds up relative to the 30-day average', '{"metric": "theme.volume_ratio_7v30", "op": "lt", "threshold": 0.8, "unit": "ratio", "persistence": {"consecutive_checks": 3}}', 'watch', 'breached', '0.7490624034401114')`, thesis)
	return th, thesis
}

func openNotes(t *testing.T, pool *pgxpool.Pool, kind string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `select title || ' | ' || body from notifications where kind = $1 and resolved_at is null and acted_at is null order by seq`, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

// One broken watch condition keeps the theme active and now says so; the
// row stays one row on every pass, resolves when the condition holds, and a
// broken structural condition is the status notification's, not this one's.
func TestASingleBrokenConditionIsAnnounced(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	th, thesis := condTheme(t, pool)
	now := time.Now().UTC()
	for i := 0; i < 2; i++ {
		if n, err := StatusPass(ctx, pool, now); err != nil || n != 0 {
			t.Fatalf("one watch breach changes nothing: %d %v", n, err)
		}
	}
	got, _ := Get(ctx, pool, th.ID)
	ns := openNotes(t, pool, "theme_condition")
	if got.Status != "active" || len(ns) != 1 {
		t.Fatalf("status %s, notes %v", got.Status, ns)
	}
	for _, want := range []string{`[Theme A] theme: "Trading volume holds up relative to the 30-day average" is broken`, "read 0.75x; the rule breaks below 0.8x",
		"stays active", "a second failing watch condition would mark it weakening"} {
		if !strings.Contains(ns[0], want) {
			t.Fatalf("note %q lacks %q", ns[0], want)
		}
	}
	var sev string
	_ = pool.QueryRow(ctx, `select severity from notifications where kind = 'theme_condition'`).Scan(&sev)
	if sev != "worth_knowing" {
		t.Fatalf("severity %s", sev)
	}
	exec(t, pool, `update thesis_predicate set state = 'holding' where thesis_id = $1 and predicate_id = 'volume_fades'`, thesis)
	_, _ = StatusPass(ctx, pool, now)
	if ns := openNotes(t, pool, "theme_condition"); len(ns) != 0 {
		t.Fatalf("a condition holding again resolves its note: %v", ns)
	}
	exec(t, pool, `update thesis_predicate set state = 'breached', last_value = '-18' where thesis_id = $1 and predicate_id = 'basket'`, thesis)
	if n, _ := StatusPass(ctx, pool, now); n != 1 {
		t.Fatal("a structural breach weakens the theme")
	}
	if ns := openNotes(t, pool, "theme_condition"); len(ns) != 0 {
		t.Fatalf("the condition behind the status is not announced twice: %v", ns)
	}
}

// The breadth rule that cannot fail is flagged loose and faulty; the
// conditions that can fail are not.
func TestConditionFlags(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	_, thesis := condTheme(t, pool)
	fs, err := ConditionFlags(ctx, pool, thesis, nil)
	if err != nil || len(fs) != 1 || fs[0].ID != "breadth_stays_zero" {
		t.Fatalf("flags %+v %v", fs, err)
	}
	if !strings.Contains(fs[0].Loose, "exactly 0%, its lowest possible value") || fs[0].Faulty != "Already at the value it breaks at when written" {
		t.Fatalf("flag %+v", fs[0])
	}
}
