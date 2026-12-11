package activity

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/yours"
)

// Synthetic notes, wallets and readings only.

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

const (
	mintA   = "Tok1111111111111111111111111111111111111111"
	mintB   = "Tok2222222222222222222222222222222222222222"
	mintC   = "Tok3333333333333333333333333333333333333333"
	owner   = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	visitor = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

func TestEmpty(t *testing.T) {
	pool := testPool(t)
	first := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	f := &Feed{Pool: pool, FirstBatch: func() time.Time { return first }, Now: func() time.Time { return first.Add(-time.Hour) }}
	out, err := f.Build(context.Background(), "all")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Empty || out.Sentence != "Nothing yet. Mandate writes its first notes at 09:00 UTC on 5 Dec." || out.FirstNotesAt == nil {
		t.Fatalf("empty: %+v", out)
	}
}

// A signed-in wallet with nothing yet on its coins but steps of its own
// (a coin it had researched in depth) is not empty, and the sentence says what is shown.
func TestOwnStepsAreNotEmpty(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if err := yours.Record(ctx, pool, owner, yours.Dive, mintA, "SOL"); err != nil {
		t.Fatal(err)
	}
	f := &Feed{Pool: pool}
	out, err := f.ForWallet(ctx, "all", owner)
	if err != nil || !out.Empty {
		t.Fatalf("coins only: %v %+v", err, out)
	}
	out, err = f.WithYours(ctx, out, owner)
	if err != nil || out.Empty || len(out.Steps) != 1 || out.Steps[0].Lead != "You had SOL researched in depth" ||
		out.Sentence != "What you did on Mandate, newest first." || strings.Contains(out.Sentence, "Nothing yet") {
		t.Fatalf("with yours: %v %+v", err, out)
	}
	// another filter still counts them: not empty
	out, _ = f.ForWallet(ctx, "notes", owner)
	if out, _ = f.WithYours(ctx, out, owner); out.Empty || out.Counts[KindYours] != 1 {
		t.Fatalf("notes filter: %+v", out)
	}
}

func TestSteps(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	day1 := time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	note := func(mint, sym, wallet string, written time.Time, landed bool) int64 {
		call, _ := json.Marshal(notes.CanonicalCall{Benchmark: "SOL", Said: notes.Ahead, Confidence: 58, HorizonDays: 7, BandPoints: 5})
		wh, ws := "", ""
		if wallet != "" {
			wh, ws = notes.WalletHash(wallet), notes.ShortAddress(wallet)
		}
		var id int64
		var sig *string
		state := ""
		if landed {
			s := "sig-" + sym
			sig, state = &s, "landed"
		}
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, call, sha256, written_at, wallet_hash, wallet_short,
				fingerprint_state, fingerprint_signature, fingerprinted_at)
			values ($1, $2, 'ready', $3, md5($1 || $4::timestamptz::text), $4::timestamptz, $5, $6, $7, $8, $4::timestamptz) returning id`,
			mint, sym, call, written, wh, ws, state, sig).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := note(mintA, "JUP", "", day1, true)
	note(mintB, "BONK", visitor, day1.Add(time.Minute), true)
	note(mintC, "WIF", owner, day1.Add(2*time.Minute), false)
	var c1, c2 int64
	for n, ptr := range []*int64{&c1, &c2} {
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, sentence) values ($1, $2, 'holders', 'gt', 100, 'Holders stay above 100.') returning id`,
			a, n+1).Scan(ptr); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c int64, state string, at time.Time) {
		if _, err := pool.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at) values ($1, $2, $3)`, c, state, at); err != nil {
			t.Fatal(err)
		}
	}
	read(c1, "holds", day1)
	read(c2, "holds", day1)
	d2 := time.Date(2026, 12, 6, 11, 5, 0, 0, time.UTC)
	read(c1, "broken", d2)
	read(c2, "holds", d2)
	d3 := d2.Add(24 * time.Hour)
	read(c1, "broken", d3) // still broken: not a new change
	read(c2, "unknown", d3)
	d4 := d3.Add(24 * time.Hour)
	read(c1, "broken", d4)
	read(c2, "unknown", d4)
	g := time.Date(2026, 12, 12, 9, 20, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values ('h1', 'coingecko', 'u', 'e', 200, $1, 2, '', '{}')`, g); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_grade (note_id, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd, token_usd, token_at,
		token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path, graded_at) values ($1, $2, 'SOL', 'ahead', 'ahead', true, 6.4, 1, 1, 1, $2, 'h1', 'x', 1, $2, 'h1', 'x', $2)`, a, g); err != nil {
		t.Fatal(err)
	}

	cp := &coinpage.Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return d4 }}
	f := &Feed{Pool: pool, Desk: &desk.Service{Pool: pool, Coins: cp, Now: func() time.Time { return g }}, Now: func() time.Time { return g }}
	out, err := f.Build(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	js := string(raw)
	for _, w := range []string{visitor, owner} {
		if strings.Contains(js, w) || strings.Contains(js, notes.ShortAddress(w)) {
			t.Fatalf("an address is printed: %s", js)
		}
	}
	if out.Sentence != "Mandate has written 3 notes and run 3 daily checks since 5 December." {
		t.Fatalf("sentence: %q", out.Sentence)
	}
	byID := map[string]Step{}
	for _, s := range out.Steps {
		byID[s.ID] = s
	}
	jup := byID["note-1"]
	if jup.Lead != "Wrote the first note on JUP" || jup.Rest != ": ends the week more than 5% ahead of SOL's move, how sure: 58 of 100. 2 conditions." {
		t.Fatalf("note step: %+v", jup)
	}
	if !strings.Contains(jup.Quiet, "Checked on 12 December") || strings.Contains(byID["note-3"].Quiet, "Solana") {
		t.Fatalf("note quiet: %q / %q", jup.Quiet, byID["note-3"].Quiet)
	}
	if d := byID["daily-2026-12-06"]; d.Rest != " 1 broke (JUP)." || d.Tone != "broken" || d.Link == nil || d.Link.Href != "/coin/"+mintA+"?k=1" {
		t.Fatalf("daily 6 Dec: %+v", d)
	}
	if d := byID["daily-2026-12-07"]; d.Rest != " 1 could not be checked (JUP)." {
		t.Fatalf("daily 7 Dec: %q", d.Rest)
	}
	if d := byID["daily-2026-12-08"]; d.Rest != " No condition changed state." || d.Link != nil {
		t.Fatalf("daily 8 Dec: %+v", d)
	}
	if _, ok := byID["daily-2026-12-05"]; ok {
		t.Fatal("the reading taken when a note was written is not a daily check")
	}
	if r := byID["grades-2026-12-12"]; r.Kind != KindResults || r.Lead != "Checked the first call after 7 days." || r.Rest != " 1 was right and 0 were wrong." {
		t.Fatalf("results: %+v", r)
	}
	for i := 1; i < len(out.Steps); i++ {
		if out.Steps[i].At.After(out.Steps[i-1].At) {
			t.Fatal("steps are not newest first")
		}
	}
	if out.Counts["all"] != 7 || out.Counts["notes"] != 3 || out.Counts["checks"] != 3 || out.Counts["results"] != 1 {
		t.Fatalf("counts: %v", out.Counts)
	}
	out, err = f.Build(ctx, "checks")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range out.Steps {
		if s.Kind != KindChecks {
			t.Fatalf("filter checks let through %+v", s)
		}
	}

	// Scoped to a wallet: only its researched coins (BONK), not JUP, which
	// it holds and is left out of research.
	db := notes.DB{Pool: pool}
	v := 50.0
	if err := db.SaveHoldings(ctx, notes.WalletHash(owner), notes.ShortAddress(owner), g, []notes.Holding{
		{Rank: 1, Mint: mintB, Symbol: "BONK", ValueUSD: &v, Judged: true},
		{Rank: 2, Mint: mintA, Symbol: "JUP", ValueUSD: &v, Rule: "value", WhyNot: "Worth under $10"},
	}, 0); err != nil {
		t.Fatal(err)
	}
	out, err = f.ForWallet(ctx, "all", owner)
	if err != nil {
		t.Fatal(err)
	}
	if out.Wallet != notes.ShortAddress(owner) || out.Counts["notes"] != 1 || out.Counts["checks"] != 3 || out.Counts["results"] != 0 {
		t.Fatalf("scoped counts %v %+v", out.Counts, out.Steps)
	}
	for _, s := range out.Steps {
		if strings.Contains(s.Lead+s.Rest+s.Quiet, "JUP") {
			t.Fatalf("a coin outside the wallet: %+v", s)
		}
	}
	out, err = f.ForWallet(ctx, "all", visitor)
	if err != nil || !out.Empty || out.Sentence != "Mandate has not read this wallet." {
		t.Fatalf("unread wallet: %+v %v", out, err)
	}
}

func TestNoWallet(t *testing.T) {
	out := NoWallet("checks")
	if !out.Empty || len(out.Steps) != 0 || out.Filter != "checks" || out.Sentence != "Activity is about your coins." {
		t.Fatalf("%+v", out)
	}
}
