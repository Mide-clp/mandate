package coinpage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

// A broken condition's page, on synthetic rows only: a note with two
// conditions, one checked for 9 days until it broke.
func TestConditionPage(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	written := time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	now := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	fact := func(measure, label string, v float64, unit, display, source, hash string, at time.Time) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_fact (mint, measure, name, label, value, unit, display, as_of, source, response_hash)
			values ($1, $2, $2, $3, $4, $5, $6, $7, $8, nullif($9, '')) returning id`, mintA, measure, label, v, unit, display, at, source, hash).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values
		('h1', 'coingecko', 'https://pro-api.coingecko.com/api/v3/onchain/networks/solana/tokens/x/info', '/onchain/networks/{network}/tokens/{address}/info', 200, $1, 2, '', '{}')`, written)
	f1 := fact("top10_share", "AAA share held by the 10 largest holders", 0.31, "share", "31.0%", "coingecko", "h1", written)
	f2 := fact("holders", "AAA holders", 12345, "count", "12,345", "coingecko", "h1", written)
	check := `{"ok":true,"checked":3,"unsourced":[],"numbers":[
		{"text":"31.0%","paragraph":1,"fact_id":` + itoa(f1) + `,"matches":true},
		{"text":"12,345","paragraph":2,"fact_id":` + itoa(f2) + `,"matches":true},
		{"text":"40%","paragraph":3,"matches":true}]}`
	call := `{"benchmark":"SOL","said":"ahead","confidence":62,"horizon_days":7,"band_points":5,"graded_on":"2026-12-12"}`
	var nid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, fact_ids, case_for, case_against, call, verdict, sha256, written_at, number_check)
		values ($1, 'AAA', 'Token A', 'ready', $2, 'The 10 largest hold {fact:`+itoa(f1)+`}.', 'Only {fact:`+itoa(f2)+`} wallets hold it.', $3, 'v', 'abc', $4, $5) returning id`,
		mintA, []int64{f1, f2}, call, written, check).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	cond := func(n int, measure string, limit float64, unit, sentence string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
			values ($1, $2, $3, 'lte', $4, $5, $6) returning id`, nid, n, measure, limit, unit, sentence).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	c1 := cond(1, "top10_share", 0.4, "share", "Share held by the 10 largest holders stays at or below 40%")
	c2 := cond(2, "holders", 20000, "count", "Holders stay at or below 20,000")
	// The check at writing, then one a day; the last one breaks.
	exec(`insert into mandate.analyst_reading (condition_id, fact_id, value, state, read_at) values ($1, $2, 0.31, 'holds', $3)`, c1, f1, written)
	exec(`insert into mandate.analyst_reading (condition_id, fact_id, value, state, read_at) values ($1, $2, 12345, 'holds', $3)`, c2, f2, written)
	var last int64
	for d := 1; d <= 9; d++ {
		at := time.Date(2026, 12, 5+d, 0, 30, 0, 0, time.UTC)
		v, st, disp := 0.32+float64(d)/100, "holds", ""
		if d == 9 {
			v, st = 0.44, "broken"
		} else if d == 8 {
			v, st = 0.39, "close"
		}
		disp = itoaF(v*100) + "%"
		last = fact("top10_share", "AAA share held by the 10 largest holders", v, "share", disp, "coingecko", "h1", at)
		exec(`insert into mandate.analyst_reading (condition_id, fact_id, value, state, read_at) values ($1, $2, $3, $4, $5)`, c1, last, v, st, at)
	}
	s := &Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now }}

	p, err := s.Condition(ctx, "aaa", c1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	if p.Condition.State != notes.Broken || len(p.Checks) != ChecksShown || p.Checks[7].State != "broken" || p.Checks[6].State != "close" ||
		p.Checks[0].Day != "7 Dec" || p.Checks[7].Day != "14 Dec" || p.Checks[7].FactID == nil || *p.Checks[7].FactID != last ||
		p.ChangedAt == nil || !p.ChangedAt.Equal(time.Date(2026, 12, 14, 0, 30, 0, 0, time.UTC)) {
		t.Fatalf("checks %s", b)
	}
	if p.Sentence != "A condition on AAA broke: share held by the 10 largest holders stays at or below 40%." ||
		p.Sub != "It was at 44% at the daily check on 14 Dec 2026, and the limit is 40%. Mandate only ever prepares; you sign in your own wallet." {
		t.Fatalf("sentence %q / %q", p.Sentence, p.Sub)
	}
	if p.Note.ID != nid || p.Note.Case != "The 10 largest hold 31.0%." || p.Note.Doubter != "Only 12,345 wallets hold it." || !p.Note.Latest ||
		p.Note.Others != 1 || p.Note.Fingerprint != FPWaiting || p.Note.Call == nil || p.FactsBase != "/api/coins/"+mintA+"/" {
		t.Fatalf("note %s", b)
	}
	nc := p.NumberCheck
	if nc.State != CheckOK || nc.Words != "3 of 3 numbers match CoinGecko" || len(nc.Rows) != 3 || nc.Rows[0].Part != "The case" ||
		nc.Rows[1].Part != "The doubter" || nc.Rows[2].Part != "Condition 1" || nc.Rows[0].FactID == nil || nc.Rows[0].Where != "AAA share held by the 10 largest holders" ||
		nc.Rows[2].Where != "A limit in the note" || !strings.HasPrefix(nc.Rows[0].From, "CoinGecko API, 5 Dec 09:12") {
		t.Fatalf("number check %s", b)
	}

	// A condition that is not broken says its state, no alarm.
	p, _ = s.Condition(ctx, mintA, c2)
	if p.Condition.State != notes.Holds || len(p.Checks) != 1 || p.Sentence != "A condition on AAA is within its limit: holders stay at or below 20,000." ||
		!strings.HasSuffix(p.Sub, "It has not broken.") {
		t.Fatalf("holds %+v", p)
	}

	// check=miss: a number did not match; the note and the doubter are held back, the break is still stated.
	exec(`update mandate.analyst_note set number_check = '{"ok":false,"checked":2,"unsourced":[{"text":"9,999","paragraph":2}],"numbers":[{"text":"31.0%","paragraph":1,"fact_id":`+itoa(f1)+`,"matches":true},{"text":"9,999","paragraph":2,"matches":false}]}' where id = $1`, nid)
	p, _ = s.Condition(ctx, "AAA", c1)
	if p.NumberCheck.State != CheckMiss || p.NumberCheck.Words != "1 of 2 numbers match CoinGecko" || p.Note.Case != "" || p.Note.Doubter != "" ||
		p.Sentence != "A condition on AAA broke. Mandate is holding back its note about it." || p.NumberCheck.Rows[1].Matches {
		b, _ = json.Marshal(p)
		t.Fatalf("miss %s", b)
	}

	// The route; another coin's condition is not found.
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
	if c := get("/api/coins/AAA/conditions/" + itoa(c1)); c != 200 {
		t.Fatalf("route %d", c)
	}
	if c := get("/api/coins/" + mintB + "/conditions/" + itoa(c1)); c != 404 {
		t.Fatalf("another coin %d", c)
	}
	if c := get("/api/coins/AAA/conditions/x"); c != 404 {
		t.Fatalf("bad id %d", c)
	}
}

func itoaF(v float64) string { b, _ := json.Marshal(float64(int64(v*10+0.5)) / 10); return string(b) }
