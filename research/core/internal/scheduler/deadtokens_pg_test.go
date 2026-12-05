package scheduler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

func TestDeadTokenRule(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	tag := strings.ReplaceAll(t.Name(), "/", "")
	alive, dead, held, deadCand := "Alive"+tag, "Dead"+tag, "Held"+tag, "DeadCand"+tag
	var asked []string
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/solana/", func(w http.ResponseWriter, r *http.Request) {
		list := r.URL.Path[len("/tokens/v1/solana/"):]
		asked = append(asked, list)
		var out []map[string]any
		for _, a := range strings.Split(list, ",") {
			if a == alive {
				out = append(out, map[string]any{"chainId": "solana", "baseToken": map[string]any{"address": a}, "liquidity": map[string]any{"usd": 1000}})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc := clients.NewTestClients(srv.URL)

	// only this test's tokens are due
	if _, err := pool.Exec(ctx, `insert into token_liveness (chain, address) select lower(chain), identifier from candidates
		where chain is not null and identifier is not null on conflict do nothing`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into token_liveness (chain, address) select lower(chain), identifier from subjects
		where chain is not null and identifier is not null on conflict do nothing`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update token_liveness set last_checked_at = now(), pairs = 1, last_pair_at = now()`); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, a := range []string{alive, dead, held} {
		var id string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('memecoin', 'solana', $1, $1, 'watchlist') returning id::text`, a).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[a] = id
	}
	var wl, port, candID string
	_ = pool.QueryRow(ctx, `select id::text from watchlists where owner = 'mandate'`).Scan(&wl)
	if _, err := pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, wl, ids[dead]); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ($1) returning id::text`, tag).Scan(&port); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into portfolio_positions (portfolio_id, subject_id, qty, status) values ($1, $2, 5, 'open')`, port, ids[held]); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status) values ('solana', $1, $1, 'dead-test', 'token', 'gated') returning id::text`,
		deadCand).Scan(&candID); err != nil {
		t.Fatal(err)
	}
	// the dead ones were first checked ten days ago and are due again
	for _, a := range []string{alive, dead, held, deadCand} {
		if _, err := pool.Exec(ctx, `insert into token_liveness (chain, address, first_checked_at, last_checked_at, pairs) values ('solana', $1, now() - interval '10 days', now() - interval '1 day', 0)
			on conflict (chain, address) do update set first_checked_at = excluded.first_checked_at, last_checked_at = excluded.last_checked_at, pairs = 0, last_pair_at = null`, a); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from settings where key = 'dead_token_days'`)
		_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, ids[dead])
		_, _ = pool.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1`, port)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, port)
		_, _ = pool.Exec(ctx, `delete from candidates where id = $1`, candID)
		for _, id := range ids {
			_, _ = pool.Exec(ctx, `delete from events where entity_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from subject_events where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
		}
		_, _ = pool.Exec(ctx, `delete from token_liveness`)
	})

	// off by default: nothing is checked
	if c, d, err := DeadTokensOnce(ctx, pool, svc, 100); err != nil || c != 0 || d != 0 || len(asked) != 0 {
		t.Fatalf("rule off: checked %d dropped %d err %v asked %v", c, d, err, asked)
	}
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('dead_token_days', '5') on conflict (key) do update set value = excluded.value`); err != nil {
		t.Fatal(err)
	}
	checked, dropped, err := DeadTokensOnce(ctx, pool, svc, 100)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 4 || dropped != 2 || len(asked) != 1 {
		t.Fatalf("checked %d dropped %d calls %v", checked, dropped, asked)
	}
	status := func(id string) string {
		var s string
		_ = pool.QueryRow(ctx, `select status from subjects where id = $1`, id).Scan(&s)
		return s
	}
	if status(ids[alive]) != "watchlist" || status(ids[held]) != "watchlist" || status(ids[dead]) != "dropped" {
		t.Fatalf("alive %s held %s dead %s", status(ids[alive]), status(ids[held]), status(ids[dead]))
	}
	var cstatus, reason string
	_ = pool.QueryRow(ctx, `select status, coalesce(drop_reason, '') from candidates where id = $1`, candID).Scan(&cstatus, &reason)
	if cstatus != "dropped" || !strings.Contains(reason, "no DexScreener pair") {
		t.Fatalf("candidate %s %q", cstatus, reason)
	}
	var items, evs int
	_ = pool.QueryRow(ctx, `select count(*) from watchlist_items where subject_id = $1`, ids[dead]).Scan(&items)
	_ = pool.QueryRow(ctx, `select count(*) from subject_events where subject_id = $1 and to_status = 'dropped' and reason like 'dead token%'`, ids[dead]).Scan(&evs)
	if items != 1 || evs != 1 {
		t.Fatalf("history: %d watchlist item(s) kept, %d status event(s)", items, evs)
	}
	// a second pass the same day checks nothing and drops nothing more
	asked = nil
	if c, d, _ := DeadTokensOnce(ctx, pool, svc, 100); c != 0 || d != 0 {
		t.Fatalf("second pass: checked %d dropped %d", c, d)
	}
}
