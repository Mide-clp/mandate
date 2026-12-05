package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// GET /api/subjects/{id}/market and /finding against a throwaway Postgres,
// with fictional assets, fake addresses and a fake upstream.

func getJSONAs(t *testing.T, srv *httptest.Server, path string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+watchToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK && out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode
}

// upstream answers DefiLlama for one fictional protocol and fails
// everything else, counting calls by path.
type upstream struct {
	calls atomic.Int64
	paths chan string
}

func newUpstream(t *testing.T) (*upstream, *prices.Market) {
	t.Helper()
	u := &upstream{paths: make(chan string, 64)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.calls.Add(1)
		select {
		case u.paths <- r.URL.Path:
		default:
		}
		if r.URL.Path == "/llama/protocol/fiction-lend" {
			var tvl []map[string]any
			for i := 40; i >= 0; i-- {
				tvl = append(tvl, map[string]any{"date": time.Now().Add(-time.Duration(i) * 24 * time.Hour).Unix(), "totalLiquidityUSD": 2e6 + float64(40-i)*1e3})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"description": "Fiction Lend lends pretend money.", "category": "Lending", "tvl": tvl})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	s := &prices.Sources{HTTP: srv.Client(), CoinGeckoBase: srv.URL + "/cg", DexBase: srv.URL + "/dex", YahooBase: srv.URL + "/yahoo"}
	m := prices.NewMarket(s)
	m.GeckoTermBase, m.LlamaBase, m.Spacing = srv.URL+"/gt", srv.URL+"/llama", nil
	return u, m
}

// tableCounts is the row count of every table these endpoints could touch.
func tableCounts(t *testing.T, pool *pgxpool.Pool) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, tb := range []string{"subjects", "candidates", "price_history", "jobs", "runs", "reports", "run_bundles", "subject_events", "events", "cost_ledger", "settings", "subject_tokens", "token_liveness"} {
		var n int64
		if err := pool.QueryRow(context.Background(), "select count(*) from "+tb).Scan(&n); err != nil {
			t.Fatalf("%s: %v", tb, err)
		}
		out[tb] = n
	}
	return out
}

func TestSubjectMarketAndFinding(t *testing.T) {
	pool := testPool(t)
	up, m := newUpstream(t)
	s := New(pool, watchToken, t.TempDir()).WithMarket(m)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	ctx := context.Background()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}

	// A coin CoinGecko cannot answer for (the fake upstream 404s): the page
	// still gets Mandate's own marks and the find's signals.
	coinID := "fictioncoin-" + tag
	coin := one(`insert into subjects (kind, identifier, name, status) values ('coin', $1, $2, 'scouted') returning id::text`, coinID, "Fiction Coin "+tag)
	seen := time.Now().Add(-50 * time.Hour).UTC().Truncate(time.Second)
	gate := `{"passed": true, "version": "test-1", "soft_share": 1, "reasons": null,
		"hard": {"blocklist": {"pass": true, "claim": "identifier is not on the blocklist", "source_url": "settings://gate_thresholds", "reliability": "official"},
		         "holder_count": {"pass": true, "value": 4210, "claim": "4210 holders, at least 100", "source_url": "https://api.example.test/holders", "reliability": "secondary"}},
		"soft": {"mcap_band": {"pass": true, "value": 288288522, "claim": "market cap 288288522 USD, volume to cap 0.050", "source_url": "https://api.coingecko.com/api/v3/coins/markets", "reliability": "secondary"},
		         "website_and_social": {"pass": false, "value": 0, "claim": "no website found", "source_url": "https://www.coingecko.com/x", "reliability": "secondary"}}}`
	scout := `{"one_line": "A pretend lender with real-looking fees.", "why": ["Ships products.", " "], "red_flags": ["No holder data."],
		"research_questions": ["What are its fees?"], "confidence": 0.55, "category": "defi", "model": "fake-model", "cost_usd": 0.0004, "priority": 2}`
	cand := one(`insert into candidates (chain, identifier, name, feed, feeds, kind, symbol, first_seen, last_seen, seen_count, signals, subject_id,
			gate_result, gate_passed, gate_at, scout, priority, scouted_at, status)
		values (null, $1, $2, 'coingecko', '{coingecko}', 'coin', 'FICT', $3, $3, 2, '{"price_usd": 0.25, "market_cap_usd": 290000000, "market_cap_rank": 155, "volume_24h_usd": 13800000}',
			$4, $5, true, $6, $7, 2, $8, 'awaiting_signoff') returning id::text`,
		coinID, "Fiction Coin "+tag, seen, coin, gate, seen.Add(time.Minute), scout, seen.Add(2*time.Minute))
	for i := 0; i < 6; i++ {
		one(`insert into price_history (subject_id, price_usd, source, ts) values ($1, $2, 'coingecko', $3) returning id::text`,
			coin, 0.24+float64(i)/100, time.Now().Add(-time.Duration(30-i*5)*time.Hour))
	}
	// A protocol DefiLlama answers for, and a stock and a token with no
	// identifier the reader can use.
	proto := one(`insert into subjects (kind, identifier, name, status) values ('protocol', 'fiction-lend', $1, 'candidate') returning id::text`, "Fiction Lend "+tag)
	bare := one(`insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', null, $1, 'candidate') returning id::text`, "Bare Token "+tag)

	before := tableCounts(t, pool)

	var mk marketJSON
	if code := getJSONAs(t, srv, "/api/subjects/"+coin+"/market", &mk); code != http.StatusOK {
		t.Fatalf("coin market: %d", code)
	}
	if mk.Family != "coin" || mk.Kind != "coin" || mk.Primary != "price" || mk.StoredMarks != 6 {
		t.Fatalf("coin market: %+v", mk)
	}
	if mk.PriceUSD == nil || *mk.PriceUSD != 0.29 || mk.MarketCapUSD == nil || *mk.MarketCapUSD != 290000000 || mk.Rank == nil || *mk.Rank != 155 {
		t.Fatalf("coin figures from marks and signals: price %v cap %v rank %v", mk.PriceUSD, mk.MarketCapUSD, mk.Rank)
	}
	if strings.Join(mk.Ranges, ",") != "24h,7d" || len(mk.Series["7d"]) != 6 {
		t.Fatalf("coin ranges from 6 marks over 25 h: %v (%d points)", mk.Ranges, len(mk.Series["7d"]))
	}
	notes := strings.Join(mk.Notes, " ")
	if !strings.Contains(notes, "CoinGecko's coin page did not answer") || !strings.Contains(notes, "own price marks") || !strings.Contains(notes, "find's listing") {
		t.Fatalf("coin notes: %q", notes)
	}
	if strings.Contains(notes, "<TEST") || strings.Contains(notes, "apikey") {
		t.Fatalf("a key reached the notes: %q", notes)
	}
	// The protocol is read from DefiLlama by its slug; TVL is the primary line.
	var pm marketJSON
	if code := getJSONAs(t, srv, "/api/subjects/"+proto+"/market", &pm); code != http.StatusOK {
		t.Fatalf("protocol market: %d", code)
	}
	if pm.Family != "protocol" || pm.Primary != "tvl" || pm.TVLUSD == nil || *pm.TVLUSD != 2e6+40*1e3 || pm.Description != "Fiction Lend lends pretend money." {
		t.Fatalf("protocol market: %+v", pm)
	}
	if strings.Join(pm.Ranges, ",") != "7d,30d,90d" || !pm.Covered["30d"] || pm.Covered["90d"] {
		t.Fatalf("protocol ranges from 41 daily points (90d offered, not covered): %v %v", pm.Ranges, pm.Covered)
	}
	// Five minutes of cache: a second read asks nothing upstream.
	calls := up.calls.Load()
	getJSONAs(t, srv, "/api/subjects/"+proto+"/market", &pm)
	if up.calls.Load() != calls || !pm.Cached {
		t.Fatalf("second protocol read went upstream (%d to %d calls, cached %v)", calls, up.calls.Load(), pm.Cached)
	}
	// A token with no address: no source fits, no call, a plain reason.
	var bm marketJSON
	calls = up.calls.Load()
	if code := getJSONAs(t, srv, "/api/subjects/"+bare+"/market", &bm); code != http.StatusOK || bm.Family != "" || up.calls.Load() != calls {
		t.Fatalf("bare token: %d %+v", code, bm)
	}
	if len(bm.Notes) == 0 || !strings.Contains(bm.Notes[0], "No market source fits") || len(bm.Ranges) != 0 || bm.PriceUSD != nil {
		t.Fatalf("bare token notes: %v", bm.Notes)
	}
	if code := getJSONAs(t, srv, "/api/subjects/00000000-0000-0000-0000-000000000000/market", nil); code != http.StatusNotFound {
		t.Fatalf("unknown subject: %d", code)
	}

	// The finding: the find, each check in words, the Scout, the sign-off.
	var f Finding
	if code := getJSONAs(t, srv, "/api/subjects/"+coin+"/finding", &f); code != http.StatusOK {
		t.Fatalf("finding: %d", code)
	}
	if f.Symbol != "FICT" || f.Candidate == nil || f.Candidate.ID != cand || f.Candidate.Why != "Listed by CoinGecko trending, seen 2 times" {
		t.Fatalf("candidate: %+v", f.Candidate)
	}
	if f.Candidate.Reason != nil || f.Candidate.Labels == nil || len(f.Candidate.Labels) != 0 {
		t.Fatalf("labels and reason before they are set: %v %v", f.Candidate.Reason, f.Candidate.Labels)
	}
	c := f.Checks
	if c == nil || c.Hard != 2 || c.HardPassed != 2 || c.Soft != 2 || c.SoftPassed != 1 || c.Holders == nil || *c.Holders != 4210 {
		t.Fatalf("checks: %+v", c)
	}
	if c.Summary != "Passed: 2 hard checks of 2, 1 of 2 softer ones." {
		t.Fatalf("summary %q", c.Summary)
	}
	var order []string
	for _, r := range c.Rows {
		order = append(order, r.Tier+":"+r.Name+":"+r.State)
	}
	if strings.Join(order, ",") != "hard:blocklist:pass,hard:holder_count:pass,soft:mcap_band:pass,soft:website_and_social:fail" {
		t.Fatalf("rows %v", order)
	}
	if c.Rows[2].Says != "market cap $288.3M, daily volume 0.050 of it" || c.Rows[2].Label != "Market cap" || c.Rows[2].Source != "api.coingecko.com" {
		t.Fatalf("money in words: %+v", c.Rows[2])
	}
	if c.Rows[0].Source != "your settings" || c.Rows[0].SourceURL != "" || c.Rows[3].Fails != "No website or social accounts" {
		t.Fatalf("row sources: %+v %+v", c.Rows[0], c.Rows[3])
	}
	sc := f.Scout
	if sc == nil || sc.Rating != "high" || sc.Score != 64 || sc.OneLine != "A pretend lender with real-looking fees." || len(sc.Why) != 1 || len(sc.RedFlags) != 1 || len(sc.Questions) != 1 || sc.Thesis != nil {
		t.Fatalf("scout: %+v", sc)
	}
	if f.Signoff.State != "waiting" || f.Signoff.CandidateID != cand || f.Research.Running {
		t.Fatalf("signoff %+v research %+v", f.Signoff, f.Research)
	}
	if f.Estimate.Text == "" {
		t.Fatal("no deep dive estimate words")
	}
	// A subject nothing found (added by hand) has no candidate, checks or Scout.
	var pf Finding
	if code := getJSONAs(t, srv, "/api/subjects/"+proto+"/finding", &pf); code != http.StatusOK || pf.Candidate != nil || pf.Checks != nil || pf.Scout != nil || pf.Signoff.State != "none" {
		t.Fatalf("protocol finding: %d %+v", code, pf)
	}

	if after := tableCounts(t, pool); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("the reads wrote rows:\nbefore %v\nafter  %v", before, after)
	}
}

type marketJSON struct {
	SubjectID    string              `json:"subject_id"`
	Kind         string              `json:"kind"`
	Family       string              `json:"family"`
	Primary      string              `json:"primary"`
	PriceUSD     *float64            `json:"price_usd"`
	MarketCapUSD *float64            `json:"market_cap_usd"`
	TVLUSD       *float64            `json:"tvl_usd"`
	Rank         *int                `json:"rank"`
	Ranges       []string            `json:"ranges"`
	Series       map[string][]any    `json:"series"`
	Notes        []string            `json:"notes"`
	StoredMarks  int                 `json:"stored_marks"`
	Change       map[string]*float64 `json:"change_pct"`
	Description  string              `json:"description"`
	Cached       bool                `json:"cached"`
	Covered      map[string]bool     `json:"covered"`
}

func TestCheckAndScoutWordsUnit(t *testing.T) {
	if Checks(nil, nil) != nil || Checks([]byte("null"), nil) != nil || Scout([]byte("{}"), nil, nil) != nil {
		t.Fatal("empty verdicts must be nil")
	}
	c := Checks([]byte(`{"passed": false, "reasons": ["liquidity_usd: best pair liquidity is 3120 USD, below 50000"],
		"hard": {"liquidity_usd": {"pass": false, "value": 3120, "claim": "best pair liquidity is 3120 USD, below 50000"},
		         "top10_concentration": {"pass": true, "value": 0.31, "claim": "top 10 hold 31%"},
		         "pair_age": {"retry": true, "error": "timeout"}}, "soft": {}}`), nil)
	if c.Summary != "Dropped: too little liquidity: best pair has $3.1k in liquidity, below $50k." {
		t.Fatalf("summary %q", c.Summary)
	}
	if c.Top10Pct == nil || *c.Top10Pct != 31 {
		t.Fatalf("top 10 share %v", c.Top10Pct)
	}
	states := map[string]string{}
	for _, r := range c.Rows {
		states[r.Name] = r.State
	}
	if states["pair_age"] != "retry" || states["liquidity_usd"] != "fail" || states["top10_concentration"] != "pass" {
		t.Fatalf("states %v", states)
	}
	for _, r := range c.Rows {
		if r.Name == "pair_age" && r.Says != "could not be checked: timeout" {
			t.Fatalf("retry row says %q", r.Says)
		}
	}
	thesis := "Lending demand is real."
	s := Scout([]byte(`{"one_line": "x", "confidence": 1, "thesis": "  `+thesis+`  "}`), nil, nil)
	if s.Rating != "low" || s.Score != 25 || s.Thesis == nil || *s.Thesis != thesis || s.Why == nil {
		t.Fatalf("scout %+v", s)
	}
	p := 3
	if s := Scout([]byte(`{"confidence": 0.9, "thesis_line": "Line."}`), &p, nil); s.Rating != "very high" || s.Score != 98 || *s.Thesis != "Line." {
		t.Fatalf("scout %+v", s)
	}
	for in, want := range map[string]string{
		`null`:                        "",
		`["defi", "Lending", "DeFi"]`: "defi,Lending",
		`[{"label": "ai"}, {"name": "infra"}, {"key": "x"}, 4]`: "ai,infra,x",
		`"not an array"`: "",
	} {
		if got := strings.Join(Labels([]byte(in)), ","); got != want {
			t.Errorf("Labels(%s) = %q, want %q", in, got, want)
		}
	}
}
