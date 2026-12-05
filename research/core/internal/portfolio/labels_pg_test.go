package portfolio

import (
	"context"
	"reflect"
	"testing"
)

// A watched asset carries its labels, the feeds that found it and (until
// themes exist) no themes, for the watchlist's Group by.
func TestItemsCarryLabelsAndSources(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, pool, "token", "watchlist")
	stock, _ := seedSubject(t, pool, "stock", "watchlist")
	var list string
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Labels test') returning id::text`).Scan(&list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from watchlist_items where watchlist_id = $1`, list)
		_, _ = pool.Exec(ctx, `delete from watchlists where id = $1`, list)
		_, _ = pool.Exec(ctx, `delete from candidates where subject_id = any($1)`, []string{sid, stock})
	})
	if _, err := pool.Exec(ctx, `update subjects set labels = '{DeFi,Meme}' where id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into candidates (chain, identifier, feed, feeds, kind, subject_id) select 'solana', identifier, 'geckoterminal', '{geckoterminal,dexscreener}', 'token', id from subjects where id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id, added_by) values ($1, $2, 'mandate'), ($1, $3, 'user')`, list, sid, stock); err != nil {
		t.Fatal(err)
	}
	items, err := Items(ctx, pool, list)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]WatchItem{}
	for _, it := range items {
		by[it.SubjectID] = it
	}
	tok := by[sid]
	if !reflect.DeepEqual(tok.Labels, []string{"Meme", "DeFi"}) || !reflect.DeepEqual(tok.Sources, []string{"geckoterminal", "dexscreener"}) || tok.Themes == nil {
		t.Fatalf("token: labels %v sources %v themes %v", tok.Labels, tok.Sources, tok.Themes)
	}
	st := by[stock]
	if len(st.Labels) != 0 || len(st.Sources) != 0 || st.Sources == nil {
		t.Fatalf("a stock you added has no source and, until labelled, no labels: %+v", st)
	}
}
