package validated

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The rule, case by case, on synthetic rows: what validates, what does not,
// and the reason it names (the worker's history card reads the same words).
func TestPGValidated(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	tag := time.Now().UTC().Format("150405.000000")
	n := 0
	subject := func(kind, status string) string {
		n++
		var id string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ($1, $2, '[Coin V]', $3) returning id::text`,
			kind, "v-"+tag+"-"+string(rune('a'+n)), status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	held := subject("coin", "position")
	scouted := subject("coin", "scouted")
	picked := subject("coin", "researched")
	member := subject("coin", "candidate")
	exec(`insert into candidates (chain, identifier, name, feed, kind, status, subject_id) values ('solana', $1, '[Coin V]', 'test', 'coin', 'picked', $2)`, "cand-"+tag, picked)
	var themeSubject, theme string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('theme', $1, '[Theme V]', 'theme') returning id::text`, "theme-v-"+tag).Scan(&themeSubject); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into themes (subject_id, slug, name, source, status) values ($1, $2, '[Theme V]', 'operator', 'proposed') returning id::text`,
		themeSubject, "theme-v-"+tag).Scan(&theme); err != nil {
		t.Fatal(err)
	}
	exec(`insert into theme_members (theme_id, coingecko_id, subject_id, role) values ($1, $2, $3, 'member')`, theme, "cg-v-"+tag, member)

	cases := []struct {
		id, want string
	}{{held, "status position"}, {scouted, ""}, {picked, ""}, {member, ""}}
	for _, c := range cases {
		if got, err := Reason(ctx, pool, c.id); err != nil || got != c.want {
			t.Errorf("%s: %q (%v), want %q", c.id, got, err, c.want)
		}
	}
	// a scout pick validates only when the operator approves it at sign-off
	exec(`update candidates set signoff_decision = 'approved' where subject_id = $1`, picked)
	if got, _ := Reason(ctx, pool, picked); got != "approved at sign-off" {
		t.Errorf("approved: %q", got)
	}
	// a proposed theme's member is not validated; adopted, it is
	exec(`update themes set status = 'active', adopted_at = now() where id = $1`, theme)
	if got, _ := Reason(ctx, pool, member); got != "member of an adopted theme" {
		t.Errorf("adopted member: %q", got)
	}
	if !Is(ctx, pool, held) || Is(ctx, pool, scouted) {
		t.Error("Is")
	}
}
