package desk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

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

// Synthetic mints only; every row below is made inside the test.
const (
	mintA = "Tok1111111111111111111111111111111111111111"
	mintB = "Tok2222222222222222222222222222222222222222"
)

type rig struct {
	t    *testing.T
	pool *pgxpool.Pool
	ctx  context.Context
}

func (r rig) exec(q string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(r.ctx, q, args...); err != nil {
		r.t.Fatal(err)
	}
}

func (r rig) id(q string, args ...any) int64 {
	r.t.Helper()
	var id int64
	if err := r.pool.QueryRow(r.ctx, q, args...).Scan(&id); err != nil {
		r.t.Fatal(err)
	}
	return id
}

func (r rig) fact(mint, measure, label, unit, display string, v float64, at time.Time) int64 {
	return r.id(`insert into mandate.analyst_fact (mint, measure, name, label, value, unit, display, as_of, response_hash, json_path)
		values ($1, $2, $2, $3, $4, $5, $6, $7, 'h1', 'data.x') returning id`, mint, measure, label, v, unit, display, at)
}

func (r rig) note(mint, sym string, facts []int64, caseFor, against, said string, conf int, at time.Time) int64 {
	call := `{"benchmark":"SOL","said":"` + said + `","confidence":` + itoa(conf) + `,"horizon_days":7,"band_points":5}`
	return r.id(`insert into mandate.analyst_note (mint, symbol, name, status, fact_ids, case_for, case_against, call, verdict, sha256, written_at)
		values ($1, $2, 'Token', 'ready', $3, $4, $5, $6, '', md5(random()::text), $7) returning id`, mint, sym, facts, caseFor, against, call, at)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func service(pool *pgxpool.Pool, now time.Time) *Service {
	cp := &coinpage.Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now }}
	return &Service{Pool: pool, Coins: cp, Now: func() time.Time { return now }}
}

func TestEarlierNote(t *testing.T) {
	pool := testPool(t)
	r := rig{t, pool, context.Background()}
	w1 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	w2 := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	r.exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values
		('h1', 'coingecko', 'https://pro-api.coingecko.com/api/v3/x', '/onchain/networks/{network}/tokens/{address}/info', 200, $1, 2, '', '{}')`, w1)
	// version 1
	f0 := r.fact(mintA, "holders", "holders", "count", "1,000", 1000, w1)
	n1 := r.note(mintA, "AAA", []int64{f0}, "Holders grew.", "Few hold it.", "ahead", 58, w1)
	r.exec(`insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence) values ($1, 1, 'holders', 'gte', 900, 'count', 'Holders stay at 900 or more')`, n1)
	r.exec(`insert into mandate.analyst_grade (note_id, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd, token_usd, token_at,
		token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path) values ($1, $2, 'SOL', 'ahead', 'ahead', true, 6.4, 1, 1, 1, $2, 'h1', 'x', 1, $2, 'h1', 'x')`,
		n1, w1.Add(7*24*time.Hour))
	// version 2
	f1 := r.fact(mintA, "top10_share", "share held by the 10 largest holders", "share", "41.0%", 0.41, w2)
	f2 := r.fact(mintA, "holders", "holders", "count", "1,200", 1200, w2)
	n2 := r.note(mintA, "AAA", []int64{f1, f2}, "Wallets that hold it rose to {fact:"+itoa(int(f2))+"}. Trading is busy.", "The ten largest hold {fact:"+itoa(int(f1))+"}.", "ahead", 49, w2)
	c1 := r.id(`insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence, fact_ids) values ($1, 1, 'top10_share', 'lte', 0.45, 'share', 'The 10 largest wallets hold at most 45% of supply', $2) returning id`, n2, []int64{f1})
	r.id(`insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence) values ($1, 2, 'holders', 'gte', 900, 'count', 'Holders stay at 900 or more') returning id`, n2)
	r.exec(`insert into mandate.analyst_reading (condition_id, value, state, read_at) values ($1, 0.41, 'holds', $2), ($1, 0.42, 'close', $3), ($1, 0.46, 'broken', $4)`,
		c1, w2, w2.Add(21*time.Hour), now.Add(-time.Hour))
	r.exec(`insert into mandate.collect_reading (day, network, address, measure, value, unit, response_hash, json_path, fetched_at) values
		('2026-12-06', 'solana', $1, 'top10_share', 0.40, 'share', 'h1', 'x', $2), ('2026-12-07', 'solana', $1, 'top10_share', 0.41, 'share', 'h1', 'x', $2)`, mintA, w2)
	r.exec(`insert into mandate.collect_reading (day, network, address, measure, text, unit, response_hash, json_path, fetched_at) values
		('2026-12-08', 'solana', $1, 'mint_authority', 'none', 'word', 'h1', 'x', $2), ('2026-12-08', 'solana', $1, 'freeze_authority', 'none', 'word', 'h1', 'x', $2)`, mintA, w2)

	s := service(pool, now)
	c, err := s.Coin(r.ctx, mintA)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != StateReady || c.Note == nil || c.Note.Version != 2 || c.Note.Engine {
		t.Fatalf("state %s note %+v", c.State, c.Note)
	}
	if len(c.Facts) != 4 || c.Facts[2].Group != GroupSafety || c.Facts[2].Display != "No one can make more" {
		t.Fatalf("facts %+v", c.Facts)
	}
	if c.Checks["safety"].Level != "ok" || c.Checks["holders"].Level != "risk" {
		t.Fatalf("checks %+v", c.Checks)
	}
	if len(c.Note.CaseFor) != 2 || c.Note.CaseFor[0].Text != "Wallets that hold it rose to 1,200." || c.Note.CaseFor[0].Facts[0] != 2 {
		t.Fatalf("case for %+v", c.Note.CaseFor)
	}
	k := c.Conditions[0]
	if k.State != Broken || k.BrokenAt == nil || len(k.Checks) != 2 || k.AtFreeze != "41%" || k.LimitText != "at most 45%" || k.Fact == nil || *k.Fact != 1 {
		t.Fatalf("condition %+v", k)
	}
	if len(c.Facts[0].Trend) < 2 || c.Facts[0].Used[0] != "against" {
		t.Fatalf("trend or used %+v", c.Facts[0])
	}
	if len(c.Events) != 1 || c.Events[0].Head != "A condition broke" || !strings.Contains(c.Events[0].Text, "It was 46% at the check, and the limit is at most 45%") {
		t.Fatalf("events %+v", c.Events)
	}
	if len(c.Changed) != 1 || c.Changed[0].Head != "A condition broke." {
		t.Fatalf("changed %+v", c.Changed)
	}
	if len(c.Versions) != 2 || c.Versions[0].Result == nil || c.Versions[0].Result.Words != "AAA ended the week 6.4% ahead of SOL" {
		t.Fatalf("versions %+v", c.Versions)
	}
	want := []string{"The call is the same: ends the week more than 5% ahead of SOL's move.", "How sure: 58 before, 49 now.", "Conditions: 1 kept and 1 added."}
	if strings.Join(c.Versions[1].WhatChanged, "|") != strings.Join(want, "|") {
		t.Fatalf("what changed %q", c.Versions[1].WhatChanged)
	}
	if c.Note.Call == nil || !c.Note.Call.Stands {
		t.Fatalf("call %+v", c.Note.Call)
	}

	ch, err := s.Changed(r.ctx)
	if err != nil || len(ch.Rows) != 1 || ch.FirstDay {
		t.Fatalf("changed %+v %v", ch, err)
	}
	// search draws only on CoinGecko's coin list, Solana coins only
	kept = coinList{}
	t.Cleanup(func() { kept = coinList{} })
	aaMint := "AaMint" + strings.Repeat("1", 38)
	list := `[{"id":"aa-coin","symbol":"aa","name":"Aa Coin","platforms":{"solana":"` + aaMint + `"}},
		{"id":"aab","symbol":"aab","name":"Aab","platforms":{"ethereum":"0x1"}}]`
	if _, err := r.pool.Exec(r.ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded)
		values ('listhash', 'coingecko', 'u?include_platform=true', '/coins/list', 200, now(), 1, '', $1, false)`, []byte(list)); err != nil {
		t.Fatal(err)
	}
	ms, err := s.Search(r.ctx, "aa")
	if err != nil || len(ms) != 1 || ms[0].Symbol != "AA" || ms[0].Mint != aaMint {
		t.Fatalf("search %+v %v", ms, err)
	}
	if ms, _ := s.Search(r.ctx, "zz"); len(ms) != 0 {
		t.Fatalf("search zz %+v", ms)
	}
}

func TestEngineNote(t *testing.T) {
	pool := testPool(t)
	r := rig{t, pool, context.Background()}
	w := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	r.exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values ('h1', 'coingecko', 'u', 'e', 200, $1, 2, '', '{}')`, w)
	f1 := r.id(`insert into mandate.analyst_fact (mint, measure, name, label, value, unit, display, as_of, source, formula)
		values ($1, 'metrics.top10_pct', 'metrics.top10_pct', 'BBB top 10 share', 41.8, 'percent', '41.8%', $2, 'coingecko', '') returning id`, mintB, w)
	n := r.note(mintB, "BBB", []int64{f1}, "The ten largest hold {fact:"+itoa(int(f1))+"}.", "It could fall.", "behind", 52, w)
	cid := r.id(`insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence, fact_ids) values ($1, 1, 'top10_pct', 'gt', 45, 'percent', 'The 10 largest wallets hold under 45% of supply', $2) returning id`, n, []int64{f1})
	th := r.id(`insert into mandate.thesis (mint, note_id, version, headline, fact_hash, sources) values ($1, $2, 1, 'Trading has cooled.', 'fh', '[{"title":"Burn set","url":"https://example.org/a"}]') returning id`, mintB, n)
	r.exec(`insert into mandate.subject_facts (mint, fact_pack, fact_hash, built_at) values ($1, '{"missing":[{"field":"market.unlock_overhang_pct","reason":"not available"}]}', 'fh', $2)`, mintB, w)
	r.exec(`insert into mandate.thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, trip_count, breached_at, condition_id) values
		($1, 'p1', 'hard', 'c', '{"op":"gt","threshold":45,"unit":"percent","breach_means":"The call is off.","value_at_freeze":41.8,"persistence":{"consecutive_checks":3}}', 'fatal', 'breached', 3, $2, $3),
		($1, 'p2', 'soft', 'News of a hack', '{"breach_means":"Worth a look.","persistence":{"consecutive_checks":2}}', 'watch', 'holding', 0, null, null)`, th, now.Add(-time.Hour), cid)
	for i, st := range []string{"tripping", "tripping", "breached"} {
		at := w.Add(time.Duration(21+24*i) * time.Hour)
		if i == 2 {
			at = now.Add(-time.Hour)
		}
		r.exec(`insert into mandate.thesis_event (thesis_id, predicate_id, kind, detail, created_at) values ($1, 'p1', 'check', $2, $3)`,
			th, `{"state":"`+st+`","trip_count":`+itoa(i+1)+`,"value":45.`+itoa(i+1)+`}`, at)
	}
	r.exec(`insert into mandate.thesis_event (thesis_id, predicate_id, kind, detail, created_at) values ($1, 'p2', 'check', '{"state":"unevaluable","reason":"No source named it."}', $2)`, th, now.Add(-time.Hour))

	s := service(pool, now)
	c, err := s.Coin(r.ctx, mintB)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Note.Engine || c.Note.Headline != "Trading has cooled." || len(c.News) != 1 {
		t.Fatalf("note %+v news %+v", c.Note, c.News)
	}
	k := c.Conditions[0]
	if k.State != Broken || k.Persistence != 3 || k.Weight != "The call depends on this" || k.LimitText != "at most 45%" || k.Kind != "counted" {
		t.Fatalf("condition %+v", k)
	}
	if c.Note.Call.Stands || c.Note.Call.OffSince == nil {
		t.Fatalf("call %+v", c.Note.Call)
	}
	if len(c.Conditions) != 2 || c.Conditions[1].Kind != "event" || c.Conditions[1].State != Unknown {
		t.Fatalf("event condition %+v", c.Conditions)
	}
	var heads []string
	for _, e := range c.Events {
		heads = append(heads, e.Head)
	}
	if strings.Join(heads, "|") != "A condition broke|Could not check|Still outside its limit|Outside its limit" {
		t.Fatalf("heads %q", heads)
	}
	if !strings.Contains(c.Events[2].Text, "That is 2 of 3 checks in a row.") {
		t.Fatalf("still out %q", c.Events[2].Text)
	}
	if len(c.Missing) < 1 || c.Missing[0].Label == "" || strings.Contains(strings.ToLower(c.Missing[0].Reason), "not available") {
		t.Fatalf("missing %+v", c.Missing)
	}

	// the route
	h := s.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/coin/"+mintB, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"ready"`) {
		t.Fatalf("route %d %s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"thesis", "predicate", "stance", "conviction", "challenger"} {
		if strings.Contains(strings.ToLower(rec.Body.String()), bad) {
			t.Fatalf("the answer says %q", bad)
		}
	}
}

func TestUnknownCoin(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	c, err := s.Coin(context.Background(), "FOO")
	if err != nil || c.State != StateNotFound {
		t.Fatalf("%+v %v", c, err)
	}
}

// A coin entered on its own with no note is checked for its listing and
// market only: one that fails is not researched (state dead).
func TestDeadCoin(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	trades, money := 3, 2100.0
	market := map[string]holdingrules.Coin{
		mintA: {Mint: mintA, Listed: true, Trades24h: &trades, PoolUSD: &money},
		mintB: {Mint: mintB},
	}
	read := true
	s.Market = func(ctx context.Context, mint string) (holdingrules.Coin, bool) { return market[mint], read }
	c, err := s.Coin(context.Background(), mintA)
	if err != nil || c.State != StateDead || c.Researchable || c.Rule != holdingrules.NoMarket || *c.Trades24h != 3 || *c.PoolUSD != 2100 ||
		c.Rules == nil || c.Rules.MinPoolUSD != 10000 || c.Line != "Mandate does not research Tok1…1111: it has no live market." {
		t.Fatalf("no market: %+v %v", c, err)
	}
	if c, _ = s.Coin(context.Background(), mintB); c.State != StateDead || c.Rule != holdingrules.Unlisted || !strings.HasSuffix(c.Line, "it is no longer listed.") {
		t.Fatalf("delisted: %+v", c)
	}
	// A live market passes; a market that could not be read is not judged.
	trades, money = 400, 5e5
	if c, _ = s.Coin(context.Background(), mintA); c.State == StateDead || !c.Researchable {
		t.Fatalf("live: %+v", c)
	}
	read = false
	if c, _ = s.Coin(context.Background(), mintB); c.State == StateDead || !c.Researchable {
		t.Fatalf("unread: %+v", c)
	}
}
