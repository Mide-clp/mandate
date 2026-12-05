package themes

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// The daily upside pick: one job per adopted theme per UTC day, none for a
// theme not adopted; the API reads the newest row and Research this queues
// the operator's deep dive only for a subject the pick names.
func TestUpsideQueueAndAPI(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	theme, _ := reviewTheme(t, pool, "upside-"+time.Now().UTC().Format("150405.000000"))
	exec(t, pool, `update themes set status = 'active', adopted_at = now() where id = $1`, theme.ID)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from jobs where kind = 'theme_upside' and subject->>'theme_id' = $1`, theme.ID)
		_, _ = pool.Exec(ctx, `delete from theme_upside_picks where theme_id = $1`, theme.ID)
	})
	exec(t, pool, `delete from jobs where kind = 'theme_upside'`)
	now := time.Now().UTC()
	n, why, err := queueUpside(ctx, pool, now)
	if err != nil || why != "" || n < 1 {
		t.Fatalf("queued %d (%q, %v)", n, why, err)
	}
	var mine int
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'theme_upside' and subject->>'theme_id' = $1`, theme.ID).Scan(&mine)
	if mine != 1 {
		t.Fatalf("%d jobs for the theme", mine)
	}
	if n, _, _ := queueUpside(ctx, pool, now); n != 0 {
		t.Fatalf("a second pass the same day queued %d", n)
	}

	c := apiServer(t, pool)
	code, body := c.do(http.MethodGet, "/api/themes/"+theme.ID+"/upside", nil, false)
	if code != http.StatusOK || body["pick"] != nil {
		t.Fatalf("no pick yet: %d %v", code, body)
	}
	var sid, other string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', $1, '[Coin P]', 'candidate') returning id::text`,
		"coin-p-"+theme.ID[:8]).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', $1, '[Coin Q]', 'candidate') returning id::text`,
		"coin-q-"+theme.ID[:8]).Scan(&other); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, subject_id, role) values ($1, $2, $3, 'member') on conflict do nothing`,
		theme.ID, "coin-p-"+theme.ID[:8], sid)
	exec(t, pool, `insert into theme_upside_picks (theme_id, day, status, picks, ranked, reasoning) values ($1, current_date, 'reasoned', $2, '[]', '[]')`,
		theme.ID, `[{"coingecko_id": "coin-p", "subject_id": "`+sid+`", "score": 70}]`)
	code, body = c.do(http.MethodGet, "/api/themes/"+theme.ID+"/upside", nil, false)
	pick, _ := body["pick"].(map[string]any)
	if code != http.StatusOK || pick == nil || pick["status"] != "reasoned" {
		t.Fatalf("pick: %d %v", code, body)
	}
	if code, _ := c.do(http.MethodPost, "/api/themes/"+theme.ID+"/upside/research", map[string]any{"subject_id": other}, true); code != http.StatusBadRequest {
		t.Fatalf("a subject the pick does not name: %d", code)
	}
	code, body = c.do(http.MethodPost, "/api/themes/"+theme.ID+"/upside/research", map[string]any{"subject_id": sid}, true)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("research: %d %v", code, body)
	}
	var trig string
	_ = pool.QueryRow(ctx, `select subject->>'trigger' from jobs where kind = 'research' and subject_id = $1 order by created_at desc limit 1`, sid).Scan(&trig)
	if trig != UpsideKind {
		t.Fatalf("research trigger %q", trig)
	}
	_, _ = pool.Exec(ctx, `delete from jobs where kind = 'research' and subject_id = $1`, sid)
}
