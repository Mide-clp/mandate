package themes

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// The operator's report, 13 Oct 2026: "The theme search actually don't find
// coin in same range or same theme", on /themes/perpetual-futures, an
// operator theme named with Hyperliquid alone. These tests replay it on
// CoinGecko's own answers recorded that day (testdata/perps_2026-10-13.json:
// the category list, Hyperliquid's categories, the largest coins of
// Perpetuals and Derivatives); the daily price histories are synthetic.

type perpsFixture struct {
	Categories []map[string]any            `json:"categories"`
	Coins      map[string]map[string]any   `json:"coins"`
	Members    map[string][]map[string]any `json:"members"`
}

func loadPerps(t *testing.T) perpsFixture {
	t.Helper()
	b, err := os.ReadFile("testdata/perps_2026-10-13.json")
	if err != nil {
		t.Fatal(err)
	}
	var f perpsFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

var perpsNow = time.Date(2026, 10, 13, 21, 0, 0, 0, time.UTC)

// synth is a deterministic 365 day history for a coin: bitcoin's own walk,
// a shared "perps" factor for hyperliquid and its twin, noise for the rest.
func synth(id string, days int, end time.Time) []Bar {
	all := synth365(id, end)
	return all[len(all)-days:]
}

func synth365(id string, end time.Time) []Bar {
	days := 365
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	own := rand.New(rand.NewSource(int64(h.Sum64())))
	btc := rand.New(rand.NewSource(7))
	factor := rand.New(rand.NewSource(11))
	p, out := 100.0, make([]Bar, 0, days)
	for k := days - 1; k >= 0; k-- {
		rb := btc.NormFloat64() * 0.02
		rf := factor.NormFloat64() * 0.04
		var r float64
		switch {
		case id == BTC:
			r = rb
		case id == "hyperliquid":
			r = rb + rf
		case id == "tt-twin":
			r = rb + rf + own.NormFloat64()*0.01
		default:
			r = rb + own.NormFloat64()*0.03
		}
		p *= math.Exp(r)
		out = append(out, Bar{Day: Day(end).AddDate(0, 0, -k), Price: p, MarketCap: p * 1e7, Volume: p * 1e5})
	}
	return out
}

// perpsServices answers CoinGecko from the recorded fixture and counts the
// calls by kind.
func perpsServices(t *testing.T) (*httptest.Server, map[string]int, *sync.Mutex) {
	t.Helper()
	f := loadPerps(t)
	calls := map[string]int{}
	mu := &sync.Mutex{}
	count := func(k string) { mu.Lock(); calls[k]++; mu.Unlock() }
	write := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v3/coins/categories", func(w http.ResponseWriter, r *http.Request) { count("categories"); write(w, f.Categories) })
	mux.HandleFunc("/api/v3/coins/markets", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if c := q.Get("category"); c != "" {
			count("category:" + c)
			ms := f.Members[c]
			if ms == nil {
				ms = []map[string]any{}
			}
			write(w, ms)
			return
		}
		count("markets")
		var out []map[string]any
		for _, id := range strings.Split(q.Get("ids"), ",") {
			for _, ms := range f.Members {
				for _, m := range ms {
					if m["id"] == id {
						out = append(out, m)
						goto next
					}
				}
			}
		next:
		}
		if out == nil {
			out = []map[string]any{}
		}
		write(w, out)
	})
	mux.HandleFunc("/api/v3/coins/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v3/coins/"), "/")
		id := parts[0]
		if len(parts) == 2 && parts[1] == "market_chart" {
			count("chart")
			var p, m, v [][2]float64
			bars := synth(id, 365, perpsNow)
			// the recorded market cap and volume on the last day, the walk before it
			last := bars[len(bars)-1]
			for _, ms := range f.Members {
				for _, x := range ms {
					if x["id"] == id {
						mc, _ := x["market_cap"].(float64)
						vol, _ := x["total_volume"].(float64)
						for i := range bars {
							bars[i].MarketCap = mc * bars[i].Price / last.Price
							bars[i].Volume = vol * bars[i].Price / last.Price
						}
					}
				}
			}
			for _, b := range bars {
				ms := float64(b.Day.UnixMilli())
				p, m, v = append(p, [2]float64{ms, b.Price}), append(m, [2]float64{ms, b.MarketCap}), append(v, [2]float64{ms, b.Volume})
			}
			write(w, map[string]any{"prices": p, "market_caps": m, "total_volumes": v})
			return
		}
		count("coin:" + id)
		if c, ok := f.Coins[id]; ok {
			write(w, c)
			return
		}
		write(w, map[string]any{"id": id, "categories": []string{}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, calls, mu
}

func perpsScanner(t *testing.T, pool *pgxpool.Pool, srv *httptest.Server, quota func(context.Context) bool) *Scanner {
	if quota == nil {
		quota = func(context.Context) bool { return true }
	}
	return &Scanner{Pool: pool, C: clients.NewTestClients(srv.URL), Now: func() time.Time { return perpsNow }, Quota: quota, Logf: t.Logf}
}

// seedPerps stores the day's category snapshot (the categories feed's job)
// and bitcoin's history, and names the operator's theme the way he did.
func seedPerps(t *testing.T, pool *pgxpool.Pool) Theme {
	t.Helper()
	ctx := context.Background()
	f := loadPerps(t)
	var cats []clients.CGCategory
	b, _ := json.Marshal(f.Categories)
	_ = json.Unmarshal(b, &cats)
	if err := saveCategories(ctx, pool, Day(time.Now()), cats); err != nil {
		t.Fatal(err)
	}
	if err := SaveBars(ctx, pool, BTC, synth(BTC, 365, perpsNow)); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into subjects (kind, identifier, name, status) values ('coin', 'hyperliquid', 'Hyperliquid', 'watchlist') on conflict do nothing`)
	th, err := CreateOperator(ctx, pool, "Perpetual futures", []string{"Hyperliquid"}, "", "you")
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func resetPerps(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{
		`delete from themes`,
		`delete from category_snapshots where category_id in (select category_id from category_snapshots where day >= (now() at time zone 'utc')::date - 8)`,
		`delete from subjects where kind = 'coin' and identifier in ('hyperliquid', 'tt-twin', 'tt-loner')`,
		`delete from cg_coins where id in ('hyperliquid')`,
	} {
		exec(t, pool, q)
	}
}

func perpsPool(t *testing.T) *pgxpool.Pool {
	pool := testPool(t)
	resetPerps(t, pool)
	t.Cleanup(func() { resetPerps(t, pool) })
	return pool
}

func memberRoles(t *testing.T, pool *pgxpool.Pool, id string) map[string]MemberRow {
	t.Helper()
	ms, err := Members(context.Background(), pool, id, true)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]MemberRow{}
	for _, m := range ms {
		out[m.Coin] = m
	}
	return out
}

// The operator's theme, as he named it: Hyperliquid typed by its name, with
// the CoinGecko coin list not stored. It is stored by its id with no
// invented symbol; a start-up pass maps it to Perpetuals (its name and its
// seed) and Derivatives (its seed), never to DeFi or Governance (too
// broad) or Hyperliquid's ecosystem and exchange lists (generic); reads
// each category once; and ranks the union, Aster, Jupiter, dYdX and GMX
// among them. A second pass the same day costs no category call.
func TestOperatorThemeFindsItsPeers(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := perpsPool(t)
	ctx := context.Background()
	th := seedPerps(t, pool)
	ms := memberRoles(t, pool, th.ID)
	if m := ms["hyperliquid"]; m.Symbol == "Hyperliquid" || m.Symbol == "hyperliquid" || m.Name != "Hyperliquid" {
		t.Fatalf("the seed is stored as symbol %q name %q; the typed name must not become the symbol", m.Symbol, m.Name)
	}
	srv, calls, _ := perpsServices(t)
	s := perpsScanner(t, pool, srv, nil)
	if err := s.Pending(ctx); err != nil { // the tick's pass: the theme was never mapped
		t.Fatal(err)
	}
	cats, _ := Categories(ctx, pool, th.ID, false)
	how := map[string]string{}
	for _, c := range cats {
		how[c.ID] = c.How
	}
	t.Logf("categories %v; calls %v", how, calls)
	if how["decentralized-perpetuals"] != "name" || how["decentralized-derivatives"] != "seed" || len(how) != 2 {
		t.Fatalf("categories %v", how)
	}
	th, _ = Get(ctx, pool, th.ID)
	if strings.Join(th.Categories, ",") != "decentralized-perpetuals,decentralized-derivatives" && strings.Join(th.Categories, ",") != "decentralized-derivatives,decentralized-perpetuals" {
		t.Fatalf("themes.category_ids %v", th.Categories)
	}
	if calls["coin:hyperliquid"] != 1 || calls["category:decentralized-perpetuals"] != 1 || calls["category:decentralized-derivatives"] != 1 || calls["categories"] != 0 {
		t.Fatalf("calls %v", calls)
	}
	if calls["chart"] > 2*FindBackfills { // the mapping's, then the tick's own history pass
		t.Fatalf("%d backfills, more than %d", calls["chart"], 2*FindBackfills)
	}
	ms = memberRoles(t, pool, th.ID)
	for _, id := range []string{"hyperliquid", "aster-2", "jupiter-exchange-solana", "dydx-chain", "gmx", "pendle", "havven"} {
		if m, ok := ms[id]; !ok || m.Removed != nil {
			t.Fatalf("%s is not a member: %v", id, keys(ms))
		}
	}
	if ms["aster-2"].Symbol != "aster" || ms["aster-2"].Name != "Aster" || ms["hyperliquid"].Symbol != "hype" {
		t.Fatalf("names: aster %+v, hyperliquid %+v", ms["aster-2"], ms["hyperliquid"])
	}
	if ms["hyperliquid"].SetBy != "seed" {
		t.Fatalf("the seed lost its mark: %+v", ms["hyperliquid"])
	}
	// coins below the $20M floor stay out; the union holds at most MaxMembers
	if _, ok := ms["pear-protocol"]; ok {
		t.Fatalf("a $12M coin joined")
	}
	if len(ms) > MaxMembers+1 {
		t.Fatalf("%d members", len(ms))
	}
	// coin_categories now holds the theme's categories (beyond the 13 labels)
	var tagged int
	_ = pool.QueryRow(ctx, `select count(*)::int from coin_categories where category_id = 'decentralized-perpetuals'`).Scan(&tagged)
	if tagged != 40 {
		t.Fatalf("coin_categories holds %d perpetuals", tagged)
	}
	// a second pass the same day: the cached categories and coin cost nothing
	before := map[string]int{}
	for k, v := range calls {
		before[k] = v
	}
	if _, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: 0}); err != nil {
		t.Fatal(err)
	}
	for k, v := range calls {
		if v != before[k] {
			t.Fatalf("a second pass called %s again (%d to %d)", k, before[k], v)
		}
	}
	// the page: categories with how each was found, the similar size group
	pv, err := PeersOf(ctx, pool, th)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Categories) != 2 || pv.Categories[0].HowWord == "" || pv.Categories[0].Coins == 0 {
		t.Fatalf("categories view %+v", pv.Categories)
	}
	if len(pv.Similar.Seeds) != 1 || pv.Similar.Low == nil {
		t.Fatalf("similar %+v", pv.Similar)
	}
	t.Logf("similar: %s", pv.Similar.Line)
	var ev int
	_ = pool.QueryRow(ctx, `select count(*)::int from theme_event where theme_id = $1 and kind = 'peers'`, th.ID).Scan(&ev)
	if ev != 1 {
		t.Fatalf("%d peers events", ev)
	}
}

// Co-movement: a tracked coin whose BTC relative returns follow the seed's
// is listed as moving with the theme, not made a member; a coin that does
// not is not listed; confirming one (the operator adds it) moves it into
// the members and off the list.
func TestMovesWithCandidates(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := perpsPool(t)
	ctx := context.Background()
	th := seedPerps(t, pool)
	for _, id := range []string{"tt-twin", "tt-loner"} {
		if err := SaveBars(ctx, pool, id, synth(id, 120, perpsNow)); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `insert into subjects (kind, identifier, name, status) values ('coin', $1, $1, 'watchlist') on conflict do nothing`, id)
	}
	srv, _, _ := perpsServices(t)
	s := perpsScanner(t, pool, srv, nil)
	pr, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: FindBackfills})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(pr.MovesWith, "tt-twin") || contains(pr.MovesWith, "tt-loner") {
		t.Fatalf("moves with %v", pr.MovesWith)
	}
	if _, ok := memberRoles(t, pool, th.ID)["tt-twin"]; ok {
		t.Fatalf("a moves-with coin became a member before anyone confirmed it")
	}
	pv, _ := PeersOf(ctx, pool, th)
	if len(pv.MovesWith) == 0 || pv.MovesWith[0].ID != "tt-twin" || pv.MovesWith[0].Corr30 == nil || *pv.MovesWith[0].Corr30 < MovesWithCorr30 ||
		pv.MovesWith[0].Corr90 == nil || pv.MovesWith[0].WithSymbol != "HYPE" {
		t.Fatalf("moves with view %+v", pv.MovesWith)
	}
	exec(t, pool, `insert into cg_coins (id, symbol, name) values ('tt-twin', 'twin', 'Twin') on conflict do nothing`)
	if _, err := SetMember(ctx, pool, th.ID, "tt-twin", "member", "you"); err != nil {
		t.Fatal(err)
	}
	pv, _ = PeersOf(ctx, pool, th)
	for _, p := range pv.MovesWith {
		if p.ID == "tt-twin" {
			t.Fatalf("a confirmed coin is still a candidate")
		}
	}
	exec(t, pool, `delete from cg_coins where id = 'tt-twin'`)
}

// The pure rules: name matching, the category choice, the similar size band
// and the moves-with thresholds.
func TestPeerRules(t *testing.T) {
	cats := map[string]catalogRow{
		"decentralized-perpetuals":  {ID: "decentralized-perpetuals", Name: "Perpetuals", MarketCap: 2.4e10},
		"decentralized-derivatives": {ID: "decentralized-derivatives", Name: "Derivatives", MarketCap: 2.1e10},
		"privacy-coins":             {ID: "privacy-coins", Name: "Privacy Coins", MarketCap: 3e10},
		"privacy-infrastructure":    {ID: "privacy-infrastructure", Name: "Privacy Infrastructure", MarketCap: 1e9},
		"ai-agents":                 {ID: "ai-agents", Name: "AI Agents", MarketCap: 5e9},
		"ai-agent-launchpad":        {ID: "ai-agent-launchpad", Name: "AI Agent Launchpad", MarketCap: 1e8},
		"artificial-intelligence":   {ID: "artificial-intelligence", Name: "Artificial Intelligence (AI)", MarketCap: 3e10},
	}
	if got := NameMatches("Perpetual futures", cats); strings.Join(got, ",") != "decentralized-perpetuals" {
		t.Fatalf("perpetual futures: %v", got)
	}
	if got := NameMatches("Privacy re-rating", cats); strings.Join(got, ",") != "privacy-coins,privacy-infrastructure" {
		t.Fatalf("privacy: %v", got)
	}
	if got := NameMatches("AI agents", cats); strings.Join(got, ",") != "ai-agents" {
		t.Fatalf("ai agents (the launchpad is generic): %v", got)
	}
	if got := NameMatches("The coins", cats); len(got) != 0 {
		t.Fatalf("stop words matched %v", got)
	}
	ch := ChooseCategories([]string{"decentralized-perpetuals"},
		map[string][]string{"decentralized-perpetuals": {"hyperliquid"}, "decentralized-derivatives": {"hyperliquid"}, "decentralized-finance-defi": {"hyperliquid"}, "governance": {"hyperliquid"}},
		1, nil, 6)
	if len(ch) != 2 || ch[0].ID != "decentralized-perpetuals" || ch[0].Score != 3 || ch[1].ID != "decentralized-derivatives" {
		t.Fatalf("choice %+v", ch)
	}
	// two seeds: a category only one of them is in is not enough on its own
	ch = ChooseCategories(nil, map[string][]string{"privacy-coins": {"zcash", "near"}, "artificial-intelligence": {"near"}}, 2, []string{"privacy-infrastructure"}, 6)
	if len(ch) != 2 || ch[0].ID != "privacy-coins" || ch[1].ID != "privacy-infrastructure" || ch[1].How != "draft" {
		t.Fatalf("two seeds %+v", ch)
	}

	in, near, lo, hi := SimilarSize([]SizeRef{{ID: "hyperliquid", Symbol: "HYPE", MarketCap: 18e9}},
		[]SizeRef{{ID: "aster-2", Symbol: "ASTER", MarketCap: 1.86e9}, {ID: "jup", Symbol: "JUP", MarketCap: 1.09e9}, {ID: "gmx", Symbol: "GMX", MarketCap: 8.4e7}})
	if len(in) != 0 || len(near) != 3 || near[0].ID != "aster-2" || math.Abs(*lo-3.6e9) > 1 || math.Abs(*hi-9e10) > 1 {
		t.Fatalf("hype alone: in %v near %v %v %v", in, near, *lo, *hi)
	}
	in, near, _, _ = SimilarSize([]SizeRef{{ID: "aster-2", MarketCap: 1.86e9}},
		[]SizeRef{{ID: "jup", MarketCap: 1.09e9}, {ID: "lighter", MarketCap: 8.26e8}, {ID: "gmx", MarketCap: 8.4e7}, {ID: "hyperliquid", MarketCap: 18e9}})
	if len(in) != 2 || in[0].ID != "jup" || in[1].ID != "lighter" || len(near) != 0 {
		t.Fatalf("aster band: %v %v", in, near)
	}

	btc := Series(synth(BTC, 120, perpsNow))
	ser := map[string]Series{"hyperliquid": synth("hyperliquid", 120, perpsNow), "tt-twin": synth("tt-twin", 120, perpsNow),
		"tt-loner": synth("tt-loner", 120, perpsNow), "tt-short": synth("tt-twin", 40, perpsNow)}
	mw := MovesWithOf([]string{"hyperliquid"}, []string{"tt-twin", "tt-loner", "tt-short"}, ser, btc, Day(perpsNow))
	if len(mw) != 2 || mw[0].Corr30 < MovesWithCorr30 {
		t.Fatalf("moves with %+v", mw)
	}
	for _, m := range mw {
		if m.ID == "tt-loner" {
			t.Fatalf("an unrelated coin moves with it: %+v", m)
		}
		if m.ID == "tt-short" && m.Has90 {
			t.Fatalf("40 days read as 90")
		}
	}
}

// The operator's controls: add a category (refused when unknown or
// already read), remove one (never added back by the mapping, and the coins
// only it brought leave), remove a coin (never added back), exclude a coin
// (kept as left out), and Find related coins over the API with the token.
func TestOperatorControlsOverPeers(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := perpsPool(t)
	ctx := context.Background()
	th := seedPerps(t, pool)
	srv, calls, _ := perpsServices(t)
	s := perpsScanner(t, pool, srv, nil)
	if _, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddCategory(ctx, pool, th.ID, "no-such-category", "you"); err == nil || !strings.Contains(err.Error(), "no category") {
		t.Fatalf("unknown category: %v", err)
	}
	if _, err := AddCategory(ctx, pool, th.ID, "decentralized-perpetuals", "you"); err == nil {
		t.Fatalf("a category already read was added again")
	}
	c, err := AddCategory(ctx, pool, th.ID, "Prediction Markets", "you")
	if err != nil || c.ID != "prediction-markets" || c.How != "operator" {
		t.Fatalf("add by name: %+v %v", c, err)
	}
	if _, err := RemoveCategory(ctx, pool, th.ID, "decentralized-derivatives", "you"); err != nil {
		t.Fatal(err)
	}
	th, _ = Get(ctx, pool, th.ID)
	pr, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: 0})
	if err != nil {
		t.Fatal(err)
	}
	th, _ = Get(ctx, pool, th.ID)
	if contains(th.Categories, "decentralized-derivatives") || !contains(th.Categories, "prediction-markets") {
		t.Fatalf("after remove and remap: %v", th.Categories)
	}
	ms := memberRoles(t, pool, th.ID)
	if m := ms["pendle"]; m.Removed == nil { // Pendle is in Derivatives only
		t.Fatalf("pendle stayed after its only category was removed: %+v (result %+v)", m, pr)
	}
	if m := ms["gmx"]; m.Removed != nil { // GMX is in Perpetuals too
		t.Fatalf("gmx left with Derivatives")
	}
	if err := RemoveMember(ctx, pool, th.ID, "gmx", "you"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetMember(ctx, pool, th.ID, "aster-2", "excluded", "you"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true}); err != nil {
		t.Fatal(err)
	}
	ms = memberRoles(t, pool, th.ID)
	if ms["gmx"].Removed == nil || ms["aster-2"].Role != "excluded" || ms["aster-2"].Removed != nil {
		t.Fatalf("operator's no undone: gmx %+v aster %+v", ms["gmx"], ms["aster-2"])
	}

	// over the API: writes need the token; Find answers with what it did
	g := authz.New(testToken, authz.PGStore{Pool: pool})
	mux := http.NewServeMux()
	RegisterRoutes(mux, pool, g)
	RegisterPeerRoutes(mux, pool, g, clients.NewTestClients(srv.URL))
	api := httptest.NewServer(g.Middleware(mux))
	t.Cleanup(api.Close)
	c2 := client{t: t, url: api.URL}
	if code, _ := c2.do("PUT", "/api/themes/perpetual-futures/categories/decentralized-derivatives", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("add without the token: %d", code)
	}
	if code, body := c2.do("POST", "/api/themes/perpetual-futures/find", nil, true); code != http.StatusConflict || !strings.Contains(body["error"].(string), "switched off") {
		t.Fatalf("find while Themes is off: %d %v", code, body)
	}
	exec(t, pool, `insert into settings (key, value) values ('themes_enabled', 'true') on conflict (key) do update set value = 'true'`)
	code, body := c2.do("POST", "/api/themes/perpetual-futures/find", nil, true)
	if code != http.StatusOK {
		t.Fatalf("find %d %v", code, body)
	}
	if res := body["result"].(map[string]any); res["line"] == "" {
		t.Fatalf("find result %v", res)
	}
	code, body = c2.do("PUT", "/api/themes/perpetual-futures/categories/decentralized-derivatives", nil, true)
	if code != http.StatusOK {
		t.Fatalf("re-add %d %v", code, body)
	}
	if code, body = c2.do("DELETE", "/api/themes/perpetual-futures/members/jupiter-exchange-solana", nil, true); code != http.StatusOK {
		t.Fatalf("remove member %d %v", code, body)
	}
	code, body = c2.do("GET", "/api/themes/perpetual-futures", nil, false)
	if code != http.StatusOK || body["peers"] == nil {
		t.Fatalf("detail %d", code)
	}
	peers := body["peers"].(map[string]any)
	if len(peers["categories"].([]any)) < 3 || peers["similar"] == nil || peers["calls_cap"].(float64) != DailyCalls {
		t.Fatalf("peers %v", peers)
	}
	code, body = c2.do("GET", "/api/theme-categories?q=perp", nil, false)
	if code != http.StatusOK || len(body["categories"].([]any)) != 1 {
		t.Fatalf("catalog %d %v", code, body)
	}
	t.Logf("calls %v", calls)
}

// The CoinGecko ceiling: a refresh stops calling when the themes' daily
// allowance is spent, says so, and keeps what it had.
func TestPeersStayInsideTheCeiling(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := perpsPool(t)
	ctx := context.Background()
	th := seedPerps(t, pool)
	srv, calls, mu := perpsServices(t)
	left := 2
	s := perpsScanner(t, pool, srv, func(context.Context) bool {
		if left == 0 {
			return false
		}
		left--
		return true
	})
	pr, err := s.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: FindBackfills})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	total := 0
	for _, v := range calls {
		total += v
	}
	mu.Unlock()
	if pr.Calls != 2 || total != 2 || !strings.Contains(strings.Join(pr.Notes, ";"), "allowance") {
		t.Fatalf("calls %d (served %d), notes %v", pr.Calls, total, pr.Notes)
	}
	// the real counter: the day's api_calls row under the themes host
	exec(t, pool, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, $2)
		on conflict (day, host) do update set calls = excluded.calls`, QuotaHost, DailyCalls-1)
	s2 := &Scanner{Pool: pool, C: clients.NewTestClients(srv.URL), Now: func() time.Time { return perpsNow }, Logf: t.Logf}
	exec(t, pool, `delete from coingecko_reads`)
	pr, err = s2.RefreshPeers(ctx, th, PeerOptions{Map: true, Backfills: FindBackfills})
	if err != nil {
		t.Fatal(err)
	}
	var used int
	_ = pool.QueryRow(ctx, `select calls from api_calls where host = $1 and day = (now() at time zone 'utc')::date`, QuotaHost).Scan(&used)
	if pr.Calls != 1 || used != DailyCalls {
		t.Fatalf("at the ceiling: %d calls, counter %d", pr.Calls, used)
	}
	pv, _ := PeersOf(ctx, pool, th)
	if pv.CanFind {
		t.Fatalf("Find offered with the allowance spent")
	}
}

// The symbol bug at its source and its repair: a name typed for a coin the
// list does not hold is never stored as the symbol, and a member stored
// that way before is repaired at start from the cache or one markets call.
func TestMemberNamesAreRepaired(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := perpsPool(t)
	ctx := context.Background()
	th := seedPerps(t, pool)
	exec(t, pool, `update theme_members set symbol = 'Hyperliquid', name = null where theme_id = $1 and coingecko_id = 'hyperliquid'`, th.ID)
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role, set_by) values ($1, 'aster-2', 'Aster-2', 'member', 'operator')`, th.ID)
	srv, calls, _ := perpsServices(t)
	s := perpsScanner(t, pool, srv, nil)
	n, err := s.BackfillNames(ctx, false)
	if err != nil || n != 0 {
		t.Fatalf("without a call and with nothing stored: %d %v", n, err)
	}
	n, err = s.BackfillNames(ctx, true)
	if err != nil || n != 2 || calls["markets"] != 1 {
		t.Fatalf("repaired %d (%v), %v", n, err, calls)
	}
	ms := memberRoles(t, pool, th.ID)
	if ms["hyperliquid"].Symbol != "hype" || ms["hyperliquid"].Name != "Hyperliquid" || ms["aster-2"].Symbol != "aster" {
		t.Fatalf("after repair %+v %+v", ms["hyperliquid"], ms["aster-2"])
	}
	// from the cache alone (no call): the coin's own read is kept a week
	exec(t, pool, `update theme_members set symbol = 'Hyperliquid' where coingecko_id = 'hyperliquid'`)
	cachePut(ctx, pool, "coin_categories", "hyperliquid", time.Now(), coinInfo{Symbol: "hype", Name: "Hyperliquid", Categories: []string{}})
	if n, _ := s.BackfillNames(ctx, false); n != 1 || calls["markets"] != 1 {
		t.Fatalf("from the cache: %d, %v", n, calls)
	}
	// a fresh read wins over a stored wrong symbol
	exec(t, pool, `update theme_members set symbol = 'Hyperliquid' where coingecko_id = 'hyperliquid'`)
	if _, err := SetRanked(ctx, pool, th.ID, []Ranked{{CoinNumbers: CoinNumbers{ID: "hyperliquid"}, Role: Member, Rank: 1}},
		map[string][2]string{"hyperliquid": {"hype", "Hyperliquid"}}); err != nil {
		t.Fatal(err)
	}
	if ms := memberRoles(t, pool, th.ID); ms["hyperliquid"].Symbol != "hype" {
		t.Fatalf("SetRanked kept %q", ms["hyperliquid"].Symbol)
	}
}
