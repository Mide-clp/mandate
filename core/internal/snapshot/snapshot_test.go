package snapshot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/callrecord"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/fingerprint"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// Synthetic notes, wallets, teams and keys only.

// go test ./internal/snapshot -run TestExportImport -snapshot.write rewrites
// the committed synthetic snapshot in ./data (and its pins), through the
// repo's scan.
var writeData = flag.Bool("snapshot.write", false, "rewrite ./data from the synthetic database")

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
	fresh(t, pool)
	return pool
}

// fresh empties the database to a new copy's.
func fresh(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
}

const (
	mintA     = "Tok1111111111111111111111111111111111111111"
	mintB     = "Tok2222222222222222222222222222222222222222"
	mintC     = "Tok3333333333333333333333333333333333333333"
	demo      = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	visitor   = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	holder    = "WaLLetCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC" // a top holder inside a CoinGecko answer
	multisig  = "SquadsSynthDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	member    = "MemberSynthEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
	rpcURL    = "https://rpc.synthetic.example/?api-" + "key=synthetic-rpc-secret-0000"
	cgKey     = "CG-" + "synthetickeysynthetickey12"
	signature = "5ynthSig11111111111111111111111111111111111111111111111111111111111111111111111111111111"
)

var (
	frozen  = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	written = time.Date(2026, 11, 26, 9, 12, 0, 0, time.UTC)
	takenOn = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	now     = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
)

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

type seeded struct {
	kept     []int64  // notes that are exported
	left     []int64  // notes that are not
	personal []string // values that must never be in an export
	demoNote int64    // the demo wallet's note, exported with the sample wallet
}

// seed fills a database with made-up notes and, beside them, everything a
// snapshot must leave out.
func seed(t *testing.T, pool *pgxpool.Pool) seeded {
	t.Helper()
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
		return n
	}
	answer := func(source, url, endpoint string, body string) string {
		h := hash(body)
		exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values ($1, $2, $3, $4, 200, $5, $6, '', $7)`,
			h, source, url, endpoint, written.Add(-time.Minute), len(body), []byte(body))
		return h
	}
	// the watch set: three made-up coins, one left out, and two batches
	exec(`insert into mandate.watchset (frozen_at, rule, drop_rule, mint_source, markets_url, markets_hash, list_hash, category_hashes)
		values ($1, 'The 3 largest made-up coins.', 'Never a stablecoin.', '/coins/list', '/coins/markets?vs_currency=usd', $2, $3, '{"stablecoins": "`+hash("cat")+`"}')`,
		frozen, hash("markets"), hash("list"))
	for i, c := range []struct{ mint, sym string }{{mintA, "SYNA"}, {mintB, "SYNB"}, {mintC, "SYNC"}} {
		exec(`insert into mandate.watchset_coin (rank, coin_id, symbol, name, mint, market_cap_usd, market_cap_rank, price_usd, frozen_at, response_hash, pool_usd)
			values ($1, $2, $3, $4, $5, $6, $1, 1.25, $7, $8, 2500000)`, i+1, "synthetic-"+strings.ToLower(c.sym), c.sym, "Synthetic "+c.sym, c.mint, 9e8-float64(i)*1e8, frozen, hash("markets"))
	}
	exec(`insert into mandate.watchset_dropped (position, coin_id, symbol, name, market_cap_usd, reason) values (2, 'synthetic-usd', 'SUSD', 'Synthetic dollar', 5e8, 'a stablecoin')`)
	exec(`insert into mandate.watchset_batch (day, started_at, finished_at, ranks, started, skipped, failed, wallet_notes, note)
		values (1, $1, $2, 'ranks 1 to 20', 2, 0, 0, 1, $3)`, frozen, written.Add(time.Hour), "the demo wallet "+demo+": "+rpcURL+" did not answer")

	// answers: a market answer naming a top holder, a price history for the
	// 7-day result, a Solana reply (stored under the RPC URL) and a wallet's balances
	market := answer("coingecko", "https://pro-api.coingecko.com/api/v3/onchain/networks/solana/tokens/"+mintA+"/info", "/onchain/networks/{network}/tokens/{address}/info",
		`{"data":{"attributes":{"address":"`+mintA+`","holders":{"count":1234},"top_holder":"`+holder+`","price_usd":"1.25"}}}`)
	marketB := answer("coingecko", "https://pro-api.coingecko.com/api/v3/simple/token_price/solana?contract_addresses="+mintB, "/simple/token_price/{id}",
		`{"`+strings.ToLower(mintB)+`":{"usd":0.5}}`)
	history := answer("coingecko", "https://pro-api.coingecko.com/api/v3/coins/synthetic-syna/market_chart/range?from=1&to=2&vs_currency=usd", "/coins/{id}/market_chart/range",
		`{"prices":[[1764148320000,1.25],[1764753120000,1.4]]}`)
	rpc := answer("solana_rpc", rpcURL, "getAccountInfo", `{"result":{"value":{"owner":"`+demo+`"}}}`)
	wallet := answer("coingecko", "https://pro-api.coingecko.com/api/v3/onchain/networks/solana/wallets/"+demo+"/balances", "/onchain/networks/{network}/wallets/{address}/balances",
		`{"wallet":"`+demo+`","usd":1234.5}`)

	fact := func(mint, measure, name string, v float64, rh *string, path string) int64 {
		unit, display := "usd", "$"+fmtF(v)
		if measure == "holders" {
			unit, display = "", fmtF(v)
		}
		return id(`insert into mandate.analyst_fact (mint, measure, name, label, value, unit, display, as_of, source, response_hash, json_path)
			values ($1, $2, $3, $3, $4, $10, $5, $6, $7, $8, $9) returning id`,
			mint, measure, name, v, display, written.Add(-time.Minute),
			map[bool]string{true: "solana_rpc", false: "coingecko"}[rh != nil && *rh == rpc], rh, path, unit)
	}
	fPrice := fact(mintA, "price", "Price", 1.25, &market, "data.attributes.price_usd")
	fHolders := fact(mintA, "holders", "Holders", 1234, &market, "data.attributes.holders.count")
	fAuth := fact(mintA, "mint_authority", "Who can mint", 0, &rpc, "result.value.owner")
	fB := fact(mintB, "price", "Price", 0.5, &marketB, strings.ToLower(mintB)+".usd")
	fWallet := fact(mintC, "value", "Holding value", 1234.5, &wallet, "usd")
	fDaily := fact(mintA, "holders", "Holders", 95, &market, "data.attributes.holders.count")

	call := func(said string, tok float64) []byte {
		b, _ := json.Marshal(notes.CanonicalCall{Benchmark: "SOL", Said: said, Confidence: 58, HorizonDays: 7, BandPoints: 5, TokenPriceUSD: &tok})
		return b
	}
	note := func(mint, sym string, facts []int64, said string, at time.Time, walletAddr string, fp bool) int64 {
		wh, ws := "", ""
		if walletAddr != "" {
			wh, ws = notes.WalletHash(walletAddr), notes.ShortAddress(walletAddr)
		}
		canonical := `{"mint":"` + mint + `","said":"` + said + `"}`
		var sig, state any = nil, ""
		var at2 any
		if fp {
			sig, state, at2 = signature, "landed", at.Add(2*time.Minute)
		}
		return id(`insert into mandate.analyst_note (mint, symbol, name, coin_id, wallet_hash, wallet_short, status, fact_ids, case_for, case_against, text,
				call, verdict, number_check, error, model, cost_usd, canonical, sha256, created_at, written_at,
				fingerprint_state, fingerprint_memo, fingerprint_signature, fingerprint_last_valid, fingerprint_slot, fingerprinted_at, fingerprint_error)
			values ($1, $2, 'Synthetic ' || $2, 'synthetic-' || lower($2), $3, $4, 'ready', $5, 'Made-up case for.', 'Made-up case against.', 'A made-up note.',
				$6, 'hold', '{"ok":true,"checked":2,"unsourced":[]}', $7, 'synthetic-model', 0.012, $8, $9, $10, $10,
				$11, $12, $13, 123456, 334455, $14, $15)
			returning id`, mint, sym, wh, ws, facts, call(said, 1.25), "last error named "+rpcURL, canonical, hash(canonical),
			at, state, map[bool]any{true: "mandate:v1:" + hash(canonical), false: nil}[fp], sig, at2, "an error from "+rpcURL)
	}
	nA := note(mintA, "SYNA", []int64{fPrice, fHolders, fAuth}, notes.Ahead, written, "", true)
	nB := note(mintB, "SYNB", []int64{fB}, notes.Behind, written.Add(time.Minute), "", false)
	nC := note(mintC, "SYNC", []int64{fWallet}, notes.Within, written.Add(2*time.Minute), demo, false) // a wallet's note: left out
	nW := id(`insert into mandate.analyst_note (mint, symbol, status) values ($1, 'SYNC', 'writing') returning id`, mintC)

	cond := func(note int64, n int, measure, op string, limit float64, sentence string, facts []int64) int64 {
		return id(`insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence, why, fact_ids)
			values ($1, $2, $3, $4, $5, '', $6, 'Made up.', $7) returning id`, note, n, measure, op, limit, sentence, facts)
	}
	c1 := cond(nA, 1, "holders", "gt", 1000, "Holders stay above 1,000.", []int64{fHolders})
	c2 := cond(nA, 2, "price", "gt", 1, "The price stays above $1.", []int64{fPrice})
	c3 := cond(nB, 1, "price", "gt", 0.25, "The price stays above $0.25.", []int64{fB})
	c4 := cond(nC, 1, "value", "gt", 1, "Made up.", []int64{fWallet})
	read := func(c int64, fact *int64, v float64, state string, at time.Time) {
		exec(`insert into mandate.analyst_reading (condition_id, fact_id, value, state, why, read_at) values ($1, $2, $3, $4, '', $5)`, c, fact, v, state, at)
	}
	read(c1, &fHolders, 1234, "holds", written)
	read(c2, &fPrice, 1.25, "holds", written)
	read(c3, &fB, 0.5, "holds", written.Add(time.Minute))
	read(c4, &fWallet, 1234.5, "holds", written)
	for d := 1; d <= 3; d++ {
		at := written.Add(time.Duration(d)*24*time.Hour + 2*time.Hour)
		if d == 3 {
			read(c1, &fDaily, 95, "broken", at)
		} else {
			read(c1, &fHolders, 1234, "holds", at)
		}
		read(c2, &fPrice, 1.25, "close", at)
		read(c3, nil, 0, "unknown", at.Add(time.Minute))
	}
	// the 7-day result of SYNA
	gAt := written.Add(7*24*time.Hour + 3*time.Hour)
	exec(`insert into mandate.analyst_grade (note_id, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd,
			token_usd, token_at, token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at, source,
			token_then_usd, token_then_at, token_then_json_path, bench_then_usd, bench_then_at, bench_then_json_path)
		values ($1, $2, 'SOL', 'ahead', 'ahead', true, 6.2, 1.25, 140, 1.4, $2, $3, 'prices[1][1]', 141, $2, $3, 'prices[1][1]', $4, 'coingecko_market',
			1.25, $5, 'prices[0][1]', 140, $5, 'prices[0][1]')`, nA, written.Add(7*24*time.Hour), history, gAt, written)
	exec(`insert into mandate.analyst_grade_try (note_id, tries, last_at, why) values ($1, 1, $2, 'made up')`, nB, gAt)

	// what a snapshot never holds: a team, its members, a wallet's holdings, a check-up, costs
	team := id(`insert into mandate.team (name, multisig, created_by) values ('Synthetic team', $1, $2) returning id`, multisig, member)
	exec(`insert into mandate.team_member (team_id, wallet, permissions) values ($1, $2, '{proposer}')`, team, member)
	// the demo wallet's holdings: an earlier read, and the latest (SYNC valued at
	// a price fact its value fact names, SOL listed, SYNA with no value fact)
	exec(`insert into mandate.analyst_holding (wallet_hash, wallet_short, read_at, rank, mint, symbol, value_usd, value_fact_id, judged)
		values ($1, $2, $3, 1, $4, 'SYNC', 999, $5, true)`, notes.WalletHash(demo), notes.ShortAddress(demo), written.Add(-24*time.Hour), mintC, fWallet)
	fPriceC := fact(mintC, "price_usd", "Price", 2.5, &marketB, strings.ToLower(mintB)+".usd")
	fHeld := id(`insert into mandate.analyst_fact (mint, name, label, value, unit, display, as_of, source, formula)
		values ($1, 'holding_value_usd', 'SYNC value held', 1234.5, 'usd', '$1,234.50', $2, 'derived', $3) returning id`,
		mintC, written, fmt.Sprintf("amount held x price (fact %d)", fPriceC))
	for _, h := range []struct {
		rank   int
		mint   string
		sym    string
		v      float64
		fact   any
		judged bool
		why    string
	}{{1, mintC, "SYNC", 1234.5, fHeld, true, ""}, {2, notes.WSOL, "SOL", 300, nil, false, "SOL is listed, not judged"}, {3, mintA, "SYNA", 125, nil, true, ""}} {
		exec(`insert into mandate.analyst_holding (wallet_hash, wallet_short, read_at, rank, mint, symbol, value_usd, value_fact_id, judged, why_not, more)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 2)`, notes.WalletHash(demo), notes.ShortAddress(demo), written, h.rank, h.mint, h.sym, h.v, h.fact, h.judged, h.why)
	}
	exec(`insert into mandate.checkup (id, address, kind, status, created_at, finished_at) values ('cccccccccccccccccccccccccc', $1, 'wallet', 'ready', $2, $2)`, visitor, written)
	exec(`insert into mandate.analyst_cost (note_id, role, model, usd, at) values ($1, 'writer', 'synthetic-model', 0.01, $2)`, nA, written)

	return seeded{kept: []int64{nA, nB}, left: []int64{nC, nW}, demoNote: nC, personal: []string{demo, visitor, holder, multisig, member, rpcURL,
		"rpc.synthetic.example", "synthetic-rpc-secret", cgKey, notes.WalletHash(demo), notes.ShortAddress(demo), "Synthetic team",
		"Holding value", "last error", "an error from", "123456"}}
}

func fmtF(v float64) string { b, _ := json.Marshal(v); return string(b) }

func recordNotes(t *testing.T, pool *pgxpool.Pool, skip []int64) string {
	t.Helper()
	r := &callrecord.Record{Pool: pool, Now: func() time.Time { return now }}
	out, err := r.Build(context.Background(), "all")
	if err != nil {
		t.Fatal(err)
	}
	var keep []callrecord.Row
	for _, x := range out.Notes {
		left := false
		for _, id := range skip {
			left = left || x.ID == id
		}
		if !left {
			keep = append(keep, x)
		}
	}
	b, _ := json.MarshalIndent(keep, "", " ")
	return string(b)
}

func readDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stopCG fails the test if anything asks CoinGecko.
type stopCG struct{ calls int }

func (c *stopCG) Get(ctx context.Context, endpoint, path string, q url.Values) (cg.Answer, error) {
	c.calls++
	return cg.Answer{}, errors.New("no call is allowed on a snapshot")
}

func TestExportImport(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	sd := seed(t, pool)
	before := recordNotes(t, pool, sd.left)
	if !strings.Contains(before, "SYNA") || strings.Contains(before, `"SYNC"`) {
		t.Fatalf("the Record before export: %s", before)
	}
	opts := Options{Secrets: []string{rpcURL, demo, cgKey}}

	// export twice: the same bytes
	dirs := []string{filepath.Join(t.TempDir(), "data"), filepath.Join(t.TempDir(), "data")}
	for _, dir := range dirs {
		s, err := Dump(ctx, pool, takenOn)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := Write(s, dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Redacted == 0 {
			t.Fatalf("the holder in the market answer was not replaced: %+v", rep)
		}
	}
	one, two := readDir(t, dirs[0]), readDir(t, dirs[1])
	if len(one) != len(two) {
		t.Fatalf("two exports differ: %d and %d files", len(one), len(two))
	}
	size := 0
	for name, b := range one {
		if !bytes.Equal(b, two[name]) {
			t.Fatalf("two exports differ in %s", name)
		}
		size += len(b)
		for _, p := range sd.personal {
			if bytes.Contains(b, []byte(p)) {
				t.Fatalf("%s holds something personal or secret (%.12s…)", name, p)
			}
		}
	}
	if len(one) != 4 { // snapshot.json and the three answers the kept facts and result open
		names := []string{}
		for n := range one {
			names = append(names, n)
		}
		t.Fatalf("files: %v", names)
	}
	t.Logf("snapshot: %d files, %d bytes", len(one), size)

	// a secret in the rows stops the export, and nothing is written
	s, err := Dump(ctx, pool, takenOn)
	if err != nil {
		t.Fatal(err)
	}
	stop := filepath.Join(t.TempDir(), "data")
	if _, err := Write(s, stop, Options{Secrets: []string{"Made-up case for"}}); err == nil {
		t.Fatal("a secret in a note was written")
	} else if _, err2 := os.Stat(stop); !os.IsNotExist(err2) || !strings.Contains(err.Error(), "snapshot.json") || strings.Contains(err.Error(), "Made-up case for") {
		t.Fatalf("refusal: %v (%v)", err, err2)
	}

	// into a fresh copy
	snap, err := Read(os.DirFS(dirs[0]))
	if err != nil {
		t.Fatal(err)
	}
	fresh(t, pool)
	if ok, err := Load(ctx, pool, snap); err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	if ok, err := Load(ctx, pool, snap); err != nil || ok {
		t.Fatalf("a second load did something: %v %v", ok, err)
	}
	info, err := State(ctx, pool)
	if err != nil || !info.Loaded || info.TakenOn.Format("2006-01-02") != "2026-12-04" ||
		info.Line() != "A snapshot of Mandate's own copy, taken 4 Dec 2026. This copy has no keys, so it writes no notes of its own." {
		t.Fatalf("state: %+v %v", info, err)
	}
	after := recordNotes(t, pool, nil)
	if after != before {
		t.Fatalf("the Record differs after the snapshot was loaded:\nbefore %s\nafter %s", before, after)
	}
	var unmarked int
	if err := pool.QueryRow(ctx, `select (select count(*) from mandate.analyst_note where not snapshot) + (select count(*) from mandate.analyst_fact where not snapshot)
		+ (select count(*) from mandate.watchset_coin where not snapshot) + (select count(*) from mandate.response where not snapshot)`).Scan(&unmarked); err != nil || unmarked != 0 {
		t.Fatalf("rows not marked as a snapshot: %d %v", unmarked, err)
	}

	// a stored answer opens from the Record, with the holder replaced
	h := (&callrecord.Record{Pool: pool}).Handler()
	var hist string
	if err := pool.QueryRow(ctx, `select token_response_hash from mandate.analyst_grade`).Scan(&hist); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/record/responses/"+hist, nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "1764148320000") {
		t.Fatalf("answer: %d %s", w.Code, w.Body.String())
	}

	// Activity: the daily checks' counts, and nothing about a wallet
	feed := &activity.Feed{Pool: pool, Demo: func() []string { return []string{demo} }, Now: func() time.Time { return now }}
	act, err := feed.Build(ctx, "all", nil)
	if err != nil {
		t.Fatal(err)
	}
	ab, _ := json.Marshal(act)
	if !strings.Contains(string(ab), "checked 3 conditions on 2 coins") || !strings.Contains(string(ab), "A condition on SYNA broke") ||
		strings.Contains(string(ab), "sample wallet") || strings.Contains(string(ab), "holdings") {
		t.Fatalf("activity: %s", ab)
	}

	// the daily check, the 7-day results, the fingerprint sender and the writer skip it
	due, err := (notes.DB{Pool: pool}).DueToday(ctx, now.Add(48*time.Hour))
	if err != nil || len(due) != 0 {
		t.Fatalf("the daily check would read %d snapshot conditions (%v)", len(due), err)
	}
	stopper := &stopCG{}
	g := &callrecord.Grader{Pool: pool, CG: stopper, Live: func() bool { return true }, Now: func() time.Time { return now.Add(30 * 24 * time.Hour) }}
	res, err := g.Pass(ctx)
	if err != nil || stopper.calls != 0 || res.Graded != 0 || res.Waiting != 0 {
		t.Fatalf("the 7-day results ran on the snapshot: %+v calls %d %v", res, stopper.calls, err)
	}
	senders := 0
	fl := &fingerprint.Loop{Pool: pool, On: func() bool { return true }, Cluster: fingerprint.Mainnet,
		Sender: func(context.Context) (*fingerprint.Sender, string, error) { senders++; return nil, "", nil }}
	if err := fl.Pass(ctx); err != nil || senders != 0 {
		t.Fatalf("the fingerprint sender was asked for a snapshot note: %d %v", senders, err)
	}
	var sig string
	var at time.Time
	if err := pool.QueryRow(ctx, `select fingerprint_signature, fingerprinted_at from mandate.analyst_note where fingerprint_state = 'landed'`).Scan(&sig, &at); err != nil ||
		sig != signature || !at.Equal(written.Add(2*time.Minute)) {
		t.Fatalf("the fingerprint changed: %s %s %v", sig, at, err)
	}
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set status = 'writing' where symbol = 'SYNB'`); err != nil {
		t.Fatal(err)
	}
	if _, err := (notes.DB{Pool: pool}).Claim(ctx, now); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("the writer claimed a snapshot note: %v", err)
	}
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set status = 'ready' where symbol = 'SYNB'`); err != nil {
		t.Fatal(err)
	}

	// a copy that starts with keys removes it
	if ok, err := Unload(ctx, pool); err != nil || !ok {
		t.Fatalf("unload: %v %v", ok, err)
	}
	var left int
	if err := pool.QueryRow(ctx, `select (select count(*) from mandate.analyst_note) + (select count(*) from mandate.analyst_fact) + (select count(*) from mandate.analyst_reading)
		+ (select count(*) from mandate.watchset) + (select count(*) from mandate.watchset_coin) + (select count(*) from mandate.watchset_batch)
		+ (select count(*) from mandate.response) + (select count(*) from mandate.snapshot)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("after unload %d rows are left (%v)", left, err)
	}

	if *writeData {
		writeCommitted(t, pool, sd)
	}
}

// The demo wallet as the sample wallet: its latest holdings with amounts,
// values and notes, its short form only; never its address or wallet hash.
// Loaded, a keyless copy reads it back; removed, it goes too.
func TestSampleWallet(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	sd := seed(t, pool)
	s, err := DumpWith(ctx, pool, takenOn, demo)
	if err != nil {
		t.Fatal(err)
	}
	w := s.Wallet
	if w == nil || w.Short != "WaLL…AAAA" || !w.ReadAt.Equal(written) || w.More != 2 || len(w.Holdings) != 3 {
		t.Fatalf("sample wallet %+v", w)
	}
	c, sol, a := w.Holdings[0], w.Holdings[1], w.Holdings[2]
	if c.Symbol != "SYNC" || c.Amount == nil || *c.Amount != 493.8 || *c.ValueUSD != 1234.5 || c.NoteID == nil || *c.NoteID != sd.demoNote {
		t.Fatalf("SYNC %+v", c)
	}
	if sol.Judged || sol.NoteID != nil || sol.WhyNot == "" || a.NoteID == nil || *a.NoteID != sd.kept[0] || a.Amount != nil {
		t.Fatalf("SOL %+v, SYNA %+v", sol, a)
	}
	found := false
	for _, n := range ids(s.Tables.Notes, "id") {
		found = found || n == sd.demoNote
	}
	if !found {
		t.Fatal("the sample wallet's note is exported with it")
	}
	dir := filepath.Join(t.TempDir(), "data")
	if _, err := Write(s, dir, Options{Secrets: []string{rpcURL, demo, cgKey}}); err != nil {
		t.Fatal(err)
	}
	for name, b := range readDir(t, dir) {
		for _, p := range []string{demo, notes.WalletHash(demo), visitor, holder, multisig, member, rpcURL, cgKey} {
			if bytes.Contains(b, []byte(p)) {
				t.Fatalf("%s holds something personal or secret (%.12s…)", name, p)
			}
		}
	}
	// only the short form: a full address in its place is refused
	bad := *s
	bw := *w
	bw.Short = demo
	bad.Wallet = &bw
	if _, err := Write(&bad, filepath.Join(t.TempDir(), "data"), Options{}); err == nil {
		t.Fatal("a sample wallet with its full address was written")
	}

	snap, err := Read(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	fresh(t, pool)
	if got, _, err := Sample(ctx, pool); got != nil || err != nil {
		t.Fatal("no snapshot, no sample wallet", err)
	}
	if ok, err := Load(ctx, pool, snap); err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	got, info, err := Sample(ctx, pool)
	if err != nil || got == nil || got.Short != "WaLL…AAAA" || len(got.Holdings) != 3 || !info.Loaded || *got.Holdings[0].Amount != 493.8 {
		t.Fatalf("loaded sample wallet %+v %+v %v", got, info, err)
	}
	var holdings int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.analyst_holding`).Scan(&holdings)
	if holdings != 0 {
		t.Fatal("loading stores no holdings read: the sample wallet is never refreshed")
	}
	if ok, err := Unload(ctx, pool); err != nil || !ok {
		t.Fatal(err)
	}
	if got, _, _ := Sample(ctx, pool); got != nil {
		t.Fatal("the sample wallet goes with the snapshot")
	}
}

// writeCommitted rewrites ./data from the synthetic database, marked
// synthetic, through the repo's pins and scan.
func writeCommitted(t *testing.T, pool *pgxpool.Pool, sd seeded) {
	fresh(t, pool)
	seed(t, pool)
	s, err := DumpWith(context.Background(), pool, takenOn, demo)
	if err != nil {
		t.Fatal(err)
	}
	s.Synthetic, s.About = true, About(takenOn, true)
	root, _ := filepath.Abs("../../..")
	rep, err := Write(s, "data", Options{Pins: filepath.Join(root, "scripts/address-pins.txt"), Scan: filepath.Join(root, "scripts/check-scan.sh"),
		ScanEnv: []string{"MANDATE_KEYS_DIR=" + os.Getenv("SCAN_KEYS")}, Secrets: []string{rpcURL, demo, cgKey}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote ./data: %+v", rep)
}

func TestEmbedded(t *testing.T) {
	s, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Synthetic || len(s.Tables.Notes) == 0 || len(s.Answers) != s.Counts.Answers {
		t.Fatalf("the committed snapshot: synthetic %v, %d notes", s.Synthetic, len(s.Tables.Notes))
	}
	if w := s.Wallet; w == nil || w.Short != "WaLL…AAAA" || len(w.Holdings) != 3 || w.Holdings[0].NoteID == nil || w.Holdings[0].Amount == nil {
		t.Fatalf("the committed snapshot's sample wallet: %+v", s.Wallet)
	}
	for _, a := range s.Answers {
		if h := hash(string(a.Body)); a.Redacted == 0 && h != a.Hash {
			t.Fatalf("answer %s does not hash to its name", a.Hash)
		}
	}
}
