package prices

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// Becoming main: MainAfter scheduled checks in a row with no price from the
// usual sources, CoinMarketCap pricing it, make CoinMarketCap first (and
// Targets says so); a probe once a ProbeEvery asks the usual route first,
// and a price from it ends the spell. CoinMarketCap failing ends it too.
func TestStreaksMakeCoinMarketCapMain(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var id, list string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', 'coin-a', '[Coin A] ' || gen_random_uuid(), 'CNA', 'watchlist') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', '[Test list] ' || gen_random_uuid()) returning id::text`).Scan(&list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, id)
		_, _ = pool.Exec(ctx, `delete from watchlists where id = $1`, list)
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1`, id)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
	})
	if _, err := pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, list, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, source, coingecko_id, cmc_id, cmc_slug, cmc_source)
		values ($1, 'coingecko', 'coin-a', 101, 'coin-a', 'map')`, id); err != nil {
		t.Fatal(err)
	}
	target := func() Target {
		ts, err := Targets(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ts {
			if x.SubjectID == id {
				return x
			}
		}
		t.Fatal("the watched coin is not a target")
		return Target{}
	}
	state := func() (misses int, main bool) {
		if err := pool.QueryRow(ctx, `select price_misses, cmc_main_since is not null from subject_tokens where subject_id = $1`, id).Scan(&misses, &main); err != nil {
			t.Fatal(err)
		}
		return
	}
	viaCMC := []Mark{{SubjectID: id, Price: 0.0042, Source: "coinmarketcap"}}
	for i := 1; i <= MainAfter; i++ {
		tg := target()
		if tg.CMCID != 101 || tg.CMCMain {
			t.Fatalf("check %d: %+v", i, tg)
		}
		if err := Streaks(ctx, pool, []Target{tg}, viaCMC); err != nil {
			t.Fatal(err)
		}
	}
	if m, main := state(); m != MainAfter || !main {
		t.Fatalf("after %d misses: %d %v", MainAfter, m, main)
	}
	tg := target()
	if !tg.CMCMain || tg.CMCProbe {
		t.Fatalf("main, not yet a probe: %+v", tg)
	}
	// a day later the usual route is tried first again
	if _, err := pool.Exec(ctx, `update subject_tokens set cmc_probe_at = now() - make_interval(secs => $2) where subject_id = $1`, id, (ProbeEvery + time.Minute).Seconds()); err != nil {
		t.Fatal(err)
	}
	tg = target()
	if !tg.CMCMain || !tg.CMCProbe {
		t.Fatalf("probe due: %+v", tg)
	}
	// the probe fails again: still main, and the probe time moves
	if err := Streaks(ctx, pool, []Target{tg}, viaCMC); err != nil {
		t.Fatal(err)
	}
	if tg = target(); !tg.CMCMain || tg.CMCProbe {
		t.Fatalf("after a failed probe: %+v", tg)
	}
	// the usual route answers: the spell ends
	if err := Streaks(ctx, pool, []Target{tg}, []Mark{{SubjectID: id, Price: 0.0041, Source: "coingecko"}}); err != nil {
		t.Fatal(err)
	}
	if m, main := state(); m != 0 || main {
		t.Fatalf("after a usual price: %d %v", m, main)
	}
	// main again, then CoinMarketCap fails it too: no longer main
	for i := 0; i < MainAfter; i++ {
		if err := Streaks(ctx, pool, []Target{target()}, viaCMC); err != nil {
			t.Fatal(err)
		}
	}
	if err := Streaks(ctx, pool, []Target{target()}, nil); err != nil {
		t.Fatal(err)
	}
	if m, main := state(); m != MainAfter+1 || main {
		t.Fatalf("CoinMarketCap failing ends main: %d %v", m, main)
	}
}
