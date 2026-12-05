package coinpage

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

// Synthetic mints only.
const (
	mintA = "Tok1111111111111111111111111111111111111111"
	mintB = "Tok2222222222222222222222222222222222222222"
)

func TestCoinPage(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	written := time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A stored CoinGecko answer and a fact read from it.
	exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values
		('h1', 'coingecko', 'https://pro-api.coingecko.com/api/v3/onchain/networks/solana/tokens/x/info', '/onchain/networks/{network}/tokens/{address}/info', 200, $1, 2, '', '{}'),
		('hw', 'coingecko', 'https://pro-api.coingecko.com/api/v3/onchain/wallets/w/balances', '/onchain/wallets/{wallet}/balances', 200, $1, 2, '', '{}')`, now)
	var fid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_fact (mint, measure, name, label, value, unit, display, as_of, response_hash, json_path)
		values ($1, 'top10_share', 'top10_share', 'share held by the 10 largest holders', 0.31, 'share', '31.0%', $2, 'h1', 'data.attributes.holders') returning id`, mintA, now).Scan(&fid); err != nil {
		t.Fatal(err)
	}
	call := `{"benchmark":"SOL","said":"ahead","confidence":62,"horizon_days":7,"band_points":5,"grade_sentence":"Right if it ends the week more than 5 points ahead of SOL. Graded on 12 December.","graded_on":"2026-12-12"}`
	var nid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, fact_ids, case_for, case_against, call, verdict, sha256, written_at)
		values ($1, 'AAA', 'Token A', 'ready', $2, 'Holders keep growing.', 'Most of it sits in ten wallets.', $3, '1 of 1 conditions holds', 'abc123', $4) returning id`,
		mintA, []int64{fid}, call, written).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	var cid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence, fact_ids)
		values ($1, 1, 'top10_share', 'lte', 0.4, 'share', 'Share held by the 10 largest holders stays at or below 40%', $2) returning id`, nid, []int64{fid}).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	exec(`insert into mandate.analyst_reading (condition_id, fact_id, value, state, read_at) values ($1, $2, 0.31, 'holds', $3)`, cid, fid, now)

	s := &Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now }}

	// A ticker with a note: the note, waiting to go on Solana.
	p, err := s.Page(ctx, "aaa")
	if err != nil {
		t.Fatal(err)
	}
	if p.State != StateNote || p.Mint != mintA || p.Symbol != "AAA" || p.Note == nil || len(p.Note.Conditions) != 1 ||
		p.Sentence != "Mandate says AAA will end the week ahead of SOL." || p.Sub != "The one condition in the note is within its limit. Mandate checks each condition once a day." || p.Fingerprint != FPWaiting || p.FingerprintWords != "Waiting to be put on Solana." ||
		p.FingerprintAt != nil || p.FactsBase != "/api/coins/"+mintA+"/" {
		b, _ := json.Marshal(p)
		t.Fatalf("note page %s", b)
	}
	if c := p.Note.Conditions[0]; c.State != "holds" || c.LastRead.Display != "31.0%" || p.ConditionIDs[1] != cid {
		t.Fatalf("condition %+v", c)
	}

	// Once the memo lands, it says when, from the landing time (never the writing time).
	landed := time.Date(2026, 12, 5, 11, 40, 0, 0, time.UTC)
	exec(`update mandate.analyst_note set fingerprint_state = 'landed', fingerprint_signature = 'sig1', fingerprinted_at = $2 where id = $1`, nid, landed)
	p, _ = s.Page(ctx, mintA)
	if p.Fingerprint != FPOnSolana || p.Signature != "sig1" || !strings.Contains(p.FingerprintWords, "5 Dec 2026, 11:40 UTC") {
		t.Fatalf("landed %+v", p)
	}

	// A mint with no note: the daily collection's numbers, and the plain sentence.
	exec(`insert into mandate.collect_reading (day, network, address, measure, value, text, unit, response_hash, json_path, fetched_at)
		values ($1::date, 'solana', $2, 'holders', 12345, null, 'count', 'h1', 'data.attributes.holders.count', $1),
		($1::date, 'solana', $2, 'mint_authority', null, 'none', 'word', 'h1', 'data.attributes.mint_authority', $1)`, now, mintB)
	p, err = s.Page(ctx, mintB)
	if err != nil {
		t.Fatal(err)
	}
	if p.State != StateMeasures || p.Sentence != "Mandate has not written a note on Tok2…2222 yet." || p.MeasuresFrom != "collected" || len(p.Measures) != 2 ||
		p.Measures[0].Display != "12,345" || p.Measures[1].Display != "No one can make more" || p.Measures[0].ResponseHash != "h1" {
		b, _ := json.Marshal(p)
		t.Fatalf("measures page %s", b)
	}

	// A ticker nobody knows (no resolver): not found, in the review's words.
	p, _ = s.Page(ctx, "ZZZZ")
	if p.State != StateNotFound || p.Sentence != "Mandate cannot find a Solana coin called ZZZZ." || p.Sub != "Check the spelling, or paste the coin's address instead. Your wallet shows the address beside the coin." {
		t.Fatalf("not found %+v", p)
	}

	// The routes: the page, a fact of the coin, its answer; never a wallet's answer.
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	get := func(path string) int {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := get("/api/coins/AAA"); c != 200 {
		t.Fatalf("page %d", c)
	}
	if c := get("/api/coins/" + mintA + "/facts/" + itoa(fid)); c != 200 {
		t.Fatalf("fact %d", c)
	}
	if c := get("/api/coins/" + mintB + "/facts/" + itoa(fid)); c != 404 {
		t.Fatalf("another coin's fact %d", c)
	}
	if c := get("/api/coins/" + mintA + "/responses/h1"); c != 200 {
		t.Fatalf("answer %d", c)
	}
	if c := get("/api/coins/" + mintA + "/responses/hw"); c != 404 {
		t.Fatalf("a wallet's answer is never served: %d", c)
	}
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }

func TestSinceWords(t *testing.T) {
	for _, c := range []struct {
		p    float64
		want string
	}{{-0.1, "0.1 points behind SOL"}, {0.02, "level with SOL"}, {6.24, "6.2 points ahead of SOL"}} {
		if got := SinceWords(c.p, "SOL"); got != c.want {
			t.Fatalf("%v: %q", c.p, got)
		}
	}
}
