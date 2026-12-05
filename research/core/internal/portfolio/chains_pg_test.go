package portfolio

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// fakeSources answers like CoinGecko and DexScreener: one CoinGecko id has
// a price, every DexScreener token has no pool.
func fakeSources(t *testing.T) *prices.Sources {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/cg/api/v3/simple/price", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("ids"), "fixture-token-coin") {
			w.Write([]byte(`{"fixture-token-coin":{"usd":0.5}}`))
			return
		}
		w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/dex/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"pairs":null}`)) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &prices.Sources{HTTP: srv.Client(), CoinGeckoBase: srv.URL + "/cg", DexBase: srv.URL + "/dex", YahooBase: srv.URL + "/yahoo"}
}

func TestListPricesSayWhyAndListsShowChains(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	tag := fmt.Sprintf("%d", rand.Int63())
	evm := "0x00000000000000000000000000000000000000c3"
	ins := func(kind, chain, ident, name string) string {
		var id string
		var ch any
		if chain != "" {
			ch = chain
		}
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, symbol, status) values ($1, $2, $3, $4, upper($3), 'watchlist') returning id::text`,
			kind, ch, ident, name+" "+tag).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	native := ins("coin", "", "bitcoin", "[Coin A]")
	base := ins("token", "base", evm, "[Coin B]")
	proto := ins("protocol", "ethereum", "fixture-proto-"+tag, "[Coin C]")
	bare := ins("protocol", "", "fixture-bare-"+tag, "[Coin D]")
	ticker := ins("coin", "", "FIXTUREPUMP", "[Coin E]")
	never := ins("coin", "", "FIXTURENEVER", "[Coin F]")
	all := []string{native, base, proto, bare, ticker, never}
	var list string
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Chains test') returning id::text`).Scan(&list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from watchlist_items where watchlist_id = $1`, list)
		_, _ = pool.Exec(ctx, `delete from watchlists where id = $1`, list)
		_, _ = pool.Exec(ctx, `delete from price_history where subject_id = any($1::uuid[])`, all)
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = any($1::uuid[])`, all)
		_, _ = pool.Exec(ctx, `delete from subjects where id = any($1::uuid[])`, all)
	})
	// the protocol's token, found by the resolver, with its home read
	if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, coingecko_id, source, confidence, home_chain, home_address, native, home_source)
		values ($1, 'fixture-token-coin', 'coingecko', 0.9, 'arbitrum-one', $2, false, 'CoinGecko''s home platform for it')`, proto, evm); err != nil {
		t.Fatal(err)
	}
	// the ticker coin was marked by hand three hours ago
	if _, err := pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, 0.004, 'manual', now() - interval '3 hours')`, ticker); err != nil {
		t.Fatal(err)
	}
	for _, id := range all {
		if _, err := pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price) values ($1, $2, 0.002)`, list, id); err != nil {
			t.Fatal(err)
		}
	}
	items, err := Items(ctx, pool, list)
	if err != nil {
		t.Fatal(err)
	}
	items = WithChains(ctx, pool, items)
	place := map[string]string{}
	itemOf := map[string]string{}
	for _, it := range items {
		itemOf[it.SubjectID] = it.ID
		if it.Place != nil {
			place[it.SubjectID] = it.Place.Label + "|" + it.Place.Short
			if it.Place.Explorer != nil {
				place[it.SubjectID] += "|" + it.Place.Explorer.Label
			}
		}
	}
	wantPlace := map[string]string{
		native: "Native coin|",
		base:   "Base|0x0000...00c3|Basescan",
		proto:  "Arbitrum|0x0000...00c3|Arbiscan",
		bare:   "Chain not known|",
		ticker: "Chain not known|",
	}
	for id, w := range wantPlace {
		if place[id] != w {
			t.Errorf("place of %s: %q, want %q", id, place[id], w)
		}
	}

	out := quoteItems(ctx, pool, fakeSources(t), items, time.Now().UTC())
	row := func(id string) map[string]any { return out[itemOf[id]] }
	if r := row(proto); r["price"] != 0.5 || r["source"] != "coingecko" {
		t.Errorf("a protocol is priced by its token: %+v", r)
	}
	if r := row(proto); r["change_pct"] == nil {
		t.Errorf("a priced row carries its move: %+v", r)
	}
	if r := row(bare); r["price"] != nil || !strings.Contains(fmt.Sprint(r["why"]), "no token for it is known") {
		t.Errorf("a protocol with no token says why: %+v", r)
	}
	if r := row(base); r["price"] != nil || !strings.Contains(fmt.Sprint(r["why"]), "no exchange lists a pool") {
		t.Errorf("a token with no pool says why: %+v", r)
	}
	r := row(ticker)
	if r["price"] != 0.004 || r["stored"] != true || r["stale"] != true || !strings.Contains(fmt.Sprint(r["why"]), "recorded by its ticker") {
		t.Errorf("a coin recorded by ticker keeps its stored price and says why: %+v", r)
	}
	if r := row(never); r["price"] != nil || r["why"] == nil {
		t.Errorf("no live and no stored price says why: %+v", r)
	}

	// the book: a missing or old price says why; a fresh one says nothing
	marks := map[string]Mark{ticker: {Price: 0.004, TS: time.Now().Add(-3 * time.Hour)}, native: {Price: 1, TS: time.Now()}}
	hs := withBookPlaces(ctx, pool, []Holding{{SubjectID: ticker}, {SubjectID: native}, {SubjectID: bare}}, marks, time.Now())
	if hs[0].PriceWhy == "" || hs[0].Place == nil {
		t.Errorf("an old mark says why: %+v", hs[0])
	}
	if hs[1].PriceWhy != "" || hs[1].Place == nil || !hs[1].Place.Native {
		t.Errorf("a fresh mark says nothing: %+v", hs[1])
	}
	if !strings.Contains(hs[2].PriceWhy, "no token for it is known") {
		t.Errorf("no mark at all says why: %+v", hs[2])
	}
}
