package watchset

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// A synthetic CoinGecko day: 75 coins in the solana-ecosystem answer, made
// up, with every kind the rule must leave out. Mints are made at run time
// (synthetic, never a real address).

func mintOf(i int) string {
	const up, low = "ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnopqrstuvwxyz"
	return "Syn" + strings.Repeat(up[i%len(up):i%len(up)+1], 20) + strings.Repeat(low[(i/len(up))%len(low):(i/len(up))%len(low)+1], 20)
}

type row struct {
	ID        string   `json:"id"`
	Symbol    string   `json:"symbol"`
	Name      string   `json:"name"`
	Price     float64  `json:"current_price"`
	MarketCap *float64 `json:"market_cap"`
	Rank      int      `json:"market_cap_rank"`
	High      float64  `json:"high_24h"`
	Low       float64  `json:"low_24h"`
}

type day struct {
	markets []row
	cats    map[string][]string
	list    []json.RawMessage
	thin    string // a mint with too little money in its Solana pools
}

func synthetic() day {
	d := day{cats: map[string][]string{"stablecoins": {"usd-coin", "tether", "euro-coin"}, "wrapped-tokens": {"wrapped-thing"},
		"bridged-tokens": {"bridged-eth"}, "liquid-staking-tokens": {"jito-staked-sol", "msol"}, "tokenized-products": {"stock-x"},
		"yield-bearing-stablecoins": {"y"}, "tokenized-btc": {"z"}, "tokenized-stock": {"stock-x"}}}
	special := map[int]row{
		1:  {ID: "solana", Symbol: "sol", Name: "Solana", Price: 150},                                       // native: no mint
		2:  {ID: "usd-coin", Symbol: "usdc", Name: "USDC", Price: 1, High: 1.001, Low: 0.999},               // Stablecoins category
		4:  {ID: "jito-staked-sol", Symbol: "jitosol", Name: "Jito Staked SOL", Price: 180},                 // liquid staking
		6:  {ID: "quiet-dollar", Symbol: "qd", Name: "Quiet Dollar", Price: 1.003, High: 1.004, Low: 0.998}, // pegged band
		8:  {ID: "wrapped-bitcoin-portal", Symbol: "wbt", Name: "Wrapped Bitcoin (Portal)", Price: 90000},   // by name
		9:  {ID: "wrapped-thing", Symbol: "wthg", Name: "Thing", Price: 3},                                  // Wrapped-Tokens category
		11: {ID: "bridged-eth", Symbol: "eth", Name: "Ether", Price: 3000},                                  // Bridged-Tokens category
		13: {ID: "elsewhere", Symbol: "else", Name: "Elsewhere", Price: 2},                                  // no Solana address
		15: {ID: "twin", Symbol: "twin", Name: "Twin", Price: 2},                                            // same mint as coin-14
		17: {ID: "dollarish", Symbol: "dsh", Name: "Dollarish", Price: 1.01, High: 1.06, Low: 0.97},         // near $1 but moves: kept
		18: {ID: "stock-x", Symbol: "stkx", Name: "Stock xStock", Price: 180},                               // tokenized stock
		19: {ID: "yield-dollar", Symbol: "yusdx", Name: "Yield Dollar", Price: 1.09, High: 1.1, Low: 1.08},  // USD in the symbol
		20: {ID: "fancy-btc", Symbol: "fbtc", Name: "Fancy", Price: 90000},                                  // ends in BTC
		21: {ID: "home-eth", Symbol: "heth", Name: "Home Ethereum", Price: 5},                               // started on Ethereum
		22: {ID: "thin", Symbol: "thin", Name: "Thin", Price: 5},                                            // too little in Solana pools
		23: {ID: "cex-staked-sol", Symbol: "csol", Name: "CEX Staked SOL", Price: 180},                      // staked, by name
	}
	for i := 1; i <= 80; i++ {
		r, ok := special[i]
		if !ok {
			r = row{ID: fmt.Sprintf("coin-%d", i), Symbol: fmt.Sprintf("c%d", i), Name: fmt.Sprintf("Coin %d", i), Price: 2, High: 2.2, Low: 1.9}
		}
		mc := float64(1_000_000_000 - i*1_000_000)
		r.MarketCap, r.Rank = &mc, i+10
		d.markets = append(d.markets, r)
		// platforms in CoinGecko's order: the home chain first
		plat := fmt.Sprintf(`{"solana":%q,"ethereum":"0x%d"}`, mintOf(i), i)
		switch r.ID {
		case "solana":
			plat = `{"":""}`
		case "elsewhere":
			plat = `{"ethereum":"0xabc"}`
		case "twin":
			plat = fmt.Sprintf(`{"solana":%q}`, mintOf(14))
		case "home-eth":
			plat = fmt.Sprintf(`{"ethereum":"0xdef","solana":%q}`, mintOf(i))
		case "dollarish":
			plat = fmt.Sprintf(`{"base":"","solana":%q}`, mintOf(i)) // a platform with no address does not count
		case "thin":
			d.thin = mintOf(i)
		}
		d.list = append(d.list, json.RawMessage(fmt.Sprintf(`{"id":%q,"symbol":%q,"name":%q,"platforms":%s}`, r.ID, r.Symbol, r.Name, plat)))
	}
	// a coin with no market value, out of order at the end of the answer
	d.markets = append(d.markets, row{ID: "no-cap", Symbol: "nc", Name: "No Cap", Price: 1})
	return d
}

type fakeCG struct {
	d     day
	calls []string
	fail  string
	page2 []row
}

func (f *fakeCG) Get(ctx context.Context, endpoint, path string, q url.Values) (cg.Answer, error) {
	f.calls = append(f.calls, endpoint+" "+q.Get("category"))
	var v any
	switch {
	case path == CoinsListPath && q.Get("include_platform") == "true":
		v = f.d.list
	case path == MarketsPath && q.Get("category") == Category && q.Get("page") == "2":
		v = f.page2
	case path == MarketsPath && q.Get("category") == Category:
		v = f.d.markets
	case path == MarketsPath:
		if q.Get("category") == f.fail {
			return cg.Answer{}, errors.New("CoinGecko /coins/markets did not answer")
		}
		var rows []row
		for _, id := range f.d.cats[q.Get("category")] {
			rows = append(rows, row{ID: id})
		}
		v = rows
	case strings.HasPrefix(path, MultiPath):
		type attrs struct {
			Address string `json:"address"`
			Reserve string `json:"total_reserve_in_usd"`
		}
		var data []map[string]attrs
		for _, m := range strings.Split(strings.TrimPrefix(path, MultiPath), ",") {
			r := "1250000.5"
			if m == f.d.thin {
				r = "5000"
			}
			data = append(data, map[string]attrs{"attributes": {Address: m, Reserve: r}})
		}
		v = map[string]any{"data": data}
	default:
		return cg.Answer{}, fmt.Errorf("unexpected call %s %v", path, q)
	}
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return cg.Answer{Endpoint: endpoint, URL: "https://pro-api.coingecko.com" + path + "?" + q.Encode(), Status: 200, Body: b,
		Hash: hex.EncodeToString(h[:]), FetchedAt: time.Now().UTC()}, nil
}

func TestSelectFollowsTheRule(t *testing.T) {
	d := synthetic()
	g := &fakeCG{d: d}
	l, err := (&Freezer{CG: g}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// markets 1, categories 8, coin list 1, pools 30 at a time: 3
	if len(g.calls) != 1+len(DropCategories)+1+3 {
		t.Errorf("%d calls: %v", len(g.calls), g.calls)
	}
	kept, dropped := l.Coins, l.Dropped
	if len(kept) != Size {
		t.Fatalf("%d kept", len(kept))
	}
	why := map[string]string{}
	for _, x := range dropped {
		why[x.CoinID] = x.Reason
	}
	want := map[string]string{
		"usd-coin":               "Stablecoins category",
		"jito-staked-sol":        "Liquid Staking Tokens",
		"quiet-dollar":           "a stablecoin by its price: $1.0030",
		"wrapped-bitcoin-portal": "its name says",
		"wrapped-thing":          "Wrapped-Tokens",
		"bridged-eth":            "Bridged-Tokens",
		"elsewhere":              "no Solana token address",
		"twin":                   "the same Solana token address as coin-14",
		"stock-x":                "Tokenized Assets",
		"yield-dollar":           "its symbol has USD in it",
		"fancy-btc":              "its symbol ends in BTC",
		"home-eth":               "it started on another chain (CoinGecko lists ethereum first), so its Solana token is a bridged copy",
		"thin":                   "too little trading on Solana: $5,000 in its Solana pools, under $50,000",
		"cex-staked-sol":         "its name says it is wrapped, bridged or staked",
	}
	for id, w := range want {
		if !strings.Contains(why[id], w) {
			t.Errorf("%s: %q, want %q", id, why[id], w)
		}
	}
	if len(dropped) != len(want) {
		t.Errorf("%d dropped, want %d: %+v", len(dropped), len(want), dropped)
	}
	if kept[0].CoinID != "solana" || kept[0].Rank != 1 || kept[0].Symbol != "SOL" || kept[0].Mint != WSOL || kept[0].PoolUSD != 1250000.5 {
		t.Errorf("first: %+v", kept[0])
	}
	if kept[1].CoinID != "coin-3" || kept[1].Mint != mintOf(3) {
		t.Errorf("second: %+v", kept[1])
	}
	found := false
	for _, k := range kept {
		if k.CoinID == "dollarish" {
			found = true
		}
		if k.CoinID == "no-cap" {
			t.Error("a coin with no market value was kept")
		}
	}
	if !found {
		t.Error("a coin near $1 that moves more than 1% a day is not a stablecoin")
	}
	// 80 coins, 14 left out: the 60th kept is coin 74; 75 to 80 are below the cut and not listed
	if kept[59].CoinID != "coin-74" {
		t.Errorf("60th: %+v", kept[59])
	}
	if from, to := RanksOf(3); from != 41 || to != 60 {
		t.Error(from, to)
	}
	if commas(1234567.4) != "1,234,567" || commas(950) != "950" {
		t.Error(commas(1234567.4))
	}
}

func TestSecondPage(t *testing.T) {
	d := synthetic()
	g := &fakeCG{d: d, page2: d.markets[70:80]}
	g.d.markets = d.markets[:70] // 14 left out of 70: only 56 on the first page
	l, err := (&Freezer{CG: g}).Build(context.Background())
	if err != nil || len(l.Coins) != Size || l.Coins[59].CoinID != "coin-74" || l.CategoryHashes["solana-ecosystem-page-2"] == "" {
		t.Fatalf("%v %+v", err, l)
	}
	g = &fakeCG{d: d, page2: nil}
	g.d.markets = d.markets[:70]
	if l, err := (&Freezer{CG: g}).Build(context.Background()); err != nil || len(l.Coins) != 56 {
		t.Fatalf("a shorter list that fills a batch is kept: %v", err)
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	return pool
}

type fakeNotes struct {
	ok     bool
	why    string
	asked  []notes.Token
	passes int
	have   map[string]bool
}

func (f *fakeNotes) CanStart(ctx context.Context) (bool, string) { return f.ok, f.why }
func (f *fakeNotes) Ask(ctx context.Context, t notes.Token, wh, ws string) (int64, error) {
	f.asked = append(f.asked, t)
	if f.have[t.Mint] {
		return 0, nil
	}
	if f.have == nil {
		f.have = map[string]bool{}
	}
	f.have[t.Mint] = true
	return int64(len(f.asked)), nil
}
func (f *fakeNotes) Pass(ctx context.Context, fresh bool) (int, error) {
	if !fresh {
		return 0, errors.New("a batch reads the wallet afresh")
	}
	f.passes++
	return 3, nil
}

func TestFreezeAndBatches(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clock := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	g := &fakeCG{d: synthetic()}
	fz := &Freezer{CG: g, Pool: pool, Day: DefaultStart, Now: now}
	n := &fakeNotes{ok: true}
	var logs []string
	b := &Runner{Pool: pool, Freezer: fz, Notes: n, Start: DefaultStart, Hour: DefaultHour, Now: now,
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}

	// 4 Dec: too soon to freeze, and the loop waits for 09:00 UTC on 5 Dec
	if _, err := fz.Freeze(ctx); !errors.Is(err, ErrTooSoon) || len(g.calls) != 0 {
		t.Fatal(err, g.calls)
	}
	if b.Tick(ctx) != time.Minute || len(logs) != 1 ||
		logs[0] != "waiting for 09:00 UTC on Sat 5 Dec 2026 to freeze the watch set and start batch 1 of 3 (ranks 1 to 20 and the demo wallet's holdings); no batch has run and the watch set is not frozen yet" {
		t.Fatal(logs)
	}
	b.Tick(ctx)
	if len(logs) != 1 {
		t.Fatal("the same wait is said once", logs)
	}
	// 5 Dec 08:59: still waiting
	clock = time.Date(2026, 12, 5, 8, 59, 0, 0, time.UTC)
	b.Tick(ctx)
	if !strings.HasPrefix(logs[len(logs)-1], "waiting for 09:00 UTC on Sat 5 Dec 2026 to start batch 1 of 3") || len(n.asked) != 0 {
		t.Fatal(logs)
	}
	// 09:00, but the notes cannot start: nothing is frozen or claimed
	clock = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	n.ok, n.why = false, "no Gemini key; no note is written"
	if b.Tick(ctx) != 10*time.Minute || !strings.Contains(logs[len(logs)-1], "no Gemini key") {
		t.Fatal(logs)
	}
	if fr, _ := Frozen(ctx, pool); fr {
		t.Fatal("frozen with notes that cannot start")
	}
	// a drop category that does not answer: no freeze, no batch
	n.ok = true
	g.fail = "bridged-tokens"
	if b.Tick(ctx) != 10*time.Minute || !strings.Contains(logs[len(logs)-1], "could not be frozen") {
		t.Fatal(logs)
	}
	if ran, _ := b.Ran(ctx, 1); ran {
		t.Fatal("claimed a batch with no list")
	}
	g.fail, g.calls = "", nil
	clock = time.Date(2026, 12, 5, 9, 10, 0, 0, time.UTC)
	b.Tick(ctx)
	if len(g.calls) != 2+len(DropCategories)+3 {
		t.Fatalf("freeze calls: %v", g.calls)
	}
	if len(n.asked) != 20 || n.asked[0].Mint != WSOL || n.asked[0].CoinID != "solana" || n.asked[1].CoinID != "coin-3" || n.passes != 1 {
		t.Fatalf("batch 1 asked %d, passes %d", len(n.asked), n.passes)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "batch 1 (ranks 1 to 20 and the demo wallet's holdings): 20 notes started, 0 coins already had a note") {
		t.Fatal(logs)
	}
	// never twice: the loop, by hand, and a second freeze
	b.Tick(ctx)
	if len(n.asked) != 20 || !strings.Contains(logs[len(logs)-1], "batch 1 has run; waiting for 09:00 UTC on Sun 6 Dec 2026 to start batch 2 (ranks 21 to 40)") {
		t.Fatal(logs)
	}
	if _, err := b.Run(ctx, 1, false); !errors.Is(err, ErrRan) {
		t.Fatal(err)
	}
	if _, err := fz.Freeze(ctx); !errors.Is(err, ErrFrozen) {
		t.Fatal(err)
	}
	// again, by hand: every coin has a note, so nothing new starts (the
	// wallet is read again; its holdings' notes are skipped the same way)
	res, err := b.Run(ctx, 1, true)
	if err != nil || res.Started != 0 || res.Skipped != 20 || n.passes != 2 {
		t.Fatal(res, err)
	}
	// interrupted (the service restarted part way): the loop resumes it
	if _, err := pool.Exec(ctx, `update mandate.watchset_batch set finished_at = null where day = 1`); err != nil {
		t.Fatal(err)
	}
	before := len(n.asked)
	b.Tick(ctx)
	if !strings.Contains(strings.Join(logs, "\n"), "batch 1 started but did not finish") || len(n.asked) != before+20 || n.passes != 3 {
		t.Fatal(len(n.asked)-before, n.passes, logs[len(logs)-1])
	}
	if done, err := b.Finished(ctx, 1); err != nil || !done {
		t.Fatal("not finished after resuming", err)
	}
	n.asked = n.asked[:before]
	l, err := Load(ctx, pool)
	if err != nil || l == nil || len(l.Coins) != 60 || len(l.Dropped) != 14 || l.Coins[59].Rank != 60 || len(l.CategoryHashes) != len(DropCategories)+3 || l.Coins[0].PoolUSD != 1250000.5 {
		t.Fatalf("%+v %v", l, err)
	}
	// day 2 by hand ahead of time; day 3 by the loop on 7 Dec
	if res, err := b.Run(ctx, 2, false); err != nil || res.Started != 20 || n.asked[40].CoinID != l.Coins[20].CoinID || n.passes != 3 {
		t.Fatal(res, err)
	}
	clock = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	b.Tick(ctx)
	if len(n.asked) != 80 || n.asked[len(n.asked)-1].Mint != l.Coins[59].Mint {
		t.Fatal(len(n.asked))
	}
	clock = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if b.Tick(ctx) != time.Hour {
		t.Fatal(logs)
	}
	if _, err := b.Run(ctx, 4, false); err == nil {
		t.Fatal("there is no day 4")
	}

	// the daily collection's mints: the watch set in rank order, then notes
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ($1, 'X', 'ready'), ($2, 'SOL', 'ready'), ($3, 'C3', 'ready')`,
		mintOf(78), WSOL, mintOf(3)); err != nil {
		t.Fatal(err)
	}
	ms, err := CollectMints(ctx, pool)
	if err != nil || len(ms) != 61 || ms[0] != WSOL || ms[1] != mintOf(3) || ms[60] != mintOf(78) {
		t.Fatal(len(ms), err)
	}

	// the public list
	srv := httptest.NewServer(Handler(pool, DefaultStart, DefaultHour))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/watchset")
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err)
	}
	var out Out
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if !out.Frozen || len(out.Coins) != 60 || out.Coins[20].BatchDay != 2 || out.Coins[20].BatchDate != "6 Dec 2026" || out.Rule != Rule ||
		out.Source == nil || out.Source.MarketsURL != "/api/v3/coins/markets?category=solana-ecosystem&order=market_cap_desc&per_page=250&vs_currency=usd" ||
		len(out.Batches) != 3 || out.DataBy != "Data by CoinGecko API" {
		t.Fatalf("%+v", out)
	}
}

func TestHandlerBeforeFreezing(t *testing.T) {
	pool := testPool(t)
	srv := httptest.NewServer(Handler(pool, DefaultStart, DefaultHour))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/watchset")
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err)
	}
	var out Out
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.Frozen || len(out.Coins) != 0 || out.Sentence != "The list is frozen at 09:00 UTC on 5 Dec 2026, before any note is written." {
		t.Fatalf("%+v", out)
	}
}

func TestRuleWords(t *testing.T) {
	for _, s := range append([]string{Rule}, DropRule...) {
		if strings.Contains(strings.ToLower(s), "figure") || strings.ContainsAny(s, "—–") {
			t.Errorf("voice: %q", s)
		}
	}
}
