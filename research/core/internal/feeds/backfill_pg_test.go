package feeds

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestBackfillLabelsOldFindsAndTheirAssets(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanListings(t, pool)
	clean := func() {
		_, _ = pool.Exec(ctx, `delete from candidates where identifier like 'bf-%'`)
		_, _ = pool.Exec(ctx, `delete from subjects where identifier like 'bf-%'`)
	}
	clean()
	t.Cleanup(clean)
	listed := time.Now().Add(-10 * 24 * time.Hour).Unix()
	var sidToken, sidStock, sidCoin string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', 'bf-glow', 'Glowpup', 'watchlist') returning id::text`).Scan(&sidToken))
	must(pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('stock', 'bf-stck', 'Fictional Robotics', 'watchlist') returning id::text`).Scan(&sidStock))
	must(pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', 'bf-coin', 'Quillmint', 'watchlist') returning id::text`).Scan(&sidCoin))
	_, err := pool.Exec(ctx, `insert into coin_categories (coin_id, category_id, rank) values ('bf-coin', 'layer-1', 9), ('bf-coin', 'smart-contract-platform', 9)`)
	must(err)
	// rows as they were before 0035: no reason, no labels
	_, err = pool.Exec(ctx, `insert into candidates (chain, identifier, name, feed, feeds, kind, signals, links, raw, subject_id, first_seen) values
		('solana', 'bf-glow', 'Glowpup', 'dexscreener', '{dexscreener}', 'token', '{"boost_amount": 500}', '{}', '{"description": "Community meme token"}', $1, now()),
		('ethereum', 'bf-lantern', 'Lanternbank', 'defillama', '{defillama}', 'protocol', jsonb_build_object('listed_at', $2::bigint, 'tvl_usd', 4000000), '{}', '{"category": "Lending"}', null, now()),
		(null, 'bf-coin', 'Quillmint', 'coingecko', '{coingecko}', 'coin', '{}', '{}', '{}', null, now()),
		('base', 'bf-tool', 'Toolsmith', 'manual', '{manual}', 'token', '{}', '{"github": "https://github.com/example-labs"}', '{}', null, now())`, sidToken, listed)
	must(err)
	_, err = pool.Exec(ctx, `insert into candidates (chain, identifier, name, feed, feeds, kind, raw, scout, first_seen) values
		('base', 'bf-scouted', 'Scouted', 'dexscreener', '{dexscreener}', 'token', '{"description": "meme"}', '{"labels": ["Project", "AI"]}', now())`)
	must(err)

	n, err := Backfill(ctx, pool)
	must(err)
	if n < 5 {
		t.Fatalf("labelled %d finds, want at least 5", n)
	}
	type row struct {
		reason string
		labels []string
	}
	got := map[string]row{}
	rows, err := pool.Query(ctx, `select identifier, reason, labels from candidates where identifier like 'bf-%'`)
	must(err)
	for rows.Next() {
		var id string
		var r row
		must(rows.Scan(&id, &r.reason, &r.labels))
		got[id] = r
	}
	rows.Close()
	want := map[string]row{
		"bf-glow":    {"Paid DexScreener boost (500 boosts)", []string{"Meme"}},
		"bf-lantern": {"New on DefiLlama, listed 10 days ago", []string{"Protocol", "DeFi"}},
		"bf-coin":    {"Trending search on CoinGecko", []string{"Layer 1"}},
		"bf-tool":    {"Added by you", []string{"Project"}},
		"bf-scouted": {"Paid DexScreener profile", []string{"Project", "AI"}},
	}
	for id, w := range want {
		if g := got[id]; g.reason != w.reason || !reflect.DeepEqual(g.labels, w.labels) {
			t.Errorf("%s: got %q %v, want %q %v", id, g.reason, g.labels, w.reason, w.labels)
		}
	}
	subj := func(id string) []string {
		var ls []string
		must(pool.QueryRow(ctx, `select labels from subjects where id = $1`, id).Scan(&ls))
		return ls
	}
	if ls := subj(sidToken); !reflect.DeepEqual(ls, []string{"Meme"}) {
		t.Errorf("the asset takes its find's labels: %v", ls)
	}
	if ls := subj(sidStock); !reflect.DeepEqual(ls, []string{"Stock"}) {
		t.Errorf("a stock is labelled Stock: %v", ls)
	}
	if ls := subj(sidCoin); !reflect.DeepEqual(ls, []string{"Layer 1"}) {
		t.Errorf("a coin takes its category tags: %v", ls)
	}
	// a second run finds nothing left to do and changes nothing
	if n, err := Backfill(ctx, pool); err != nil || n != 0 {
		t.Fatalf("second run: %d %v", n, err)
	}
}

func TestUpsertWritesLabelsAndReason(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean := func() { _, _ = pool.Exec(ctx, `delete from candidates where identifier like 'up-%'`) }
	clean()
	t.Cleanup(clean)
	e := Event{Feed: "dexscreener", Kind: "token", Chain: "solana", Identifier: "up-glow", Name: "Glowpup", SeenAt: time.Now(),
		Signals: map[string]float64{}, Links: map[string]string{}, Reason: "Paid DexScreener profile", Description: "Community meme token"}
	if _, err := upsert(ctx, pool, e); err != nil {
		t.Fatal(err)
	}
	read := func() (string, []string) {
		var r string
		var ls []string
		if err := pool.QueryRow(ctx, `select reason, labels from candidates where identifier = 'up-glow'`).Scan(&r, &ls); err != nil {
			t.Fatal(err)
		}
		return r, ls
	}
	if r, ls := read(); r != "Paid DexScreener profile" || !reflect.DeepEqual(ls, []string{"Meme"}) {
		t.Fatalf("first sighting: %q %v", r, ls)
	}
	e2 := e
	e2.Feed, e2.Reason, e2.Description = "geckoterminal", "Trending on GeckoTerminal (Solana): $1.2M 24h volume, +30% in 24h", "An AI agent"
	if _, err := upsert(ctx, pool, e2); err != nil {
		t.Fatal(err)
	}
	r, ls := read()
	if r != e2.Reason || len(ls) != 2 {
		t.Fatalf("a later sighting adds its labels and its reason: %q %v", r, ls)
	}
	_, _ = pool.Exec(ctx, `update candidates set scout = '{"labels": ["Project"]}', labels = '{Project}' where identifier = 'up-glow'`)
	e3 := e
	e3.Reason = ""
	if _, err := upsert(ctx, pool, e3); err != nil {
		t.Fatal(err)
	}
	if r, ls := read(); r != "Paid DexScreener profile" || !reflect.DeepEqual(ls, []string{"Project"}) {
		t.Fatalf("after the Scout its labels stand; an empty reason falls back to the feed's words: %q %v", r, ls)
	}
}
