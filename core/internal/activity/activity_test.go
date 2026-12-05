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

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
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
	demo    = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	visitor = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

func TestEmpty(t *testing.T) {
	pool := testPool(t)
	first := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	f := &Feed{Pool: pool, FirstBatch: func() time.Time { return first }, Now: func() time.Time { return first.Add(-time.Hour) }}
	out, err := f.Build(context.Background(), "all", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Empty || out.Sentence != "Nothing yet." || !strings.Contains(out.Sub, "09:00 UTC on 5 Dec 2026") || out.FirstNotesAt == nil {
		t.Fatalf("empty: %+v", out)
	}
}

func TestSteps(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	day1 := time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	note := func(mint, sym, wallet string, written time.Time, landed *time.Time) int64 {
		call, _ := json.Marshal(notes.CanonicalCall{Benchmark: "SOL", Said: notes.Ahead, Confidence: 58, HorizonDays: 7, BandPoints: 5})
		check := `{"ok":true,"checked":7,"unsourced":[]}`
		wh, ws := "", ""
		if wallet != "" {
			wh, ws = notes.WalletHash(wallet), notes.ShortAddress(wallet)
		}
		var id int64
		var sig *string
		state := ""
		if landed != nil {
			s := "sig-" + sym
			sig, state = &s, "landed"
		}
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, call, number_check, sha256, written_at, wallet_hash, wallet_short,
				fingerprint_state, fingerprint_signature, fingerprinted_at)
			values ($1, $2, 'ready', $3, $4, md5($1 || $5::timestamptz::text), $5::timestamptz, $6, $7, $8, $9, $10) returning id`,
			mint, sym, call, check, written, wh, ws, state, sig, landed).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	soon := day1.Add(2 * time.Minute)
	a := note(mintA, "JUP", "", day1, &soon)
	late := day1.Add(30 * time.Hour)
	note(mintB, "BONK", visitor, day1.Add(time.Minute), &late)
	note(mintC, "WIF", demo, day1.Add(2*time.Minute), nil)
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
	read(c2, "close", d2)
	d3 := d2.Add(24 * time.Hour)
	read(c1, "broken", d3) // still broken: not a new break
	read(c2, "unknown", d3)
	if _, err := pool.Exec(ctx, `insert into mandate.checkup (id, address, kind, status, created_at, finished_at) values
		('aaaaaaaaaaaaaaaaaaaaaaaaaa', $1, 'wallet', 'ready', $2, $2), ('bbbbbbbbbbbbbbbbbbbbbbbbbb', $1, 'wallet', 'ready', $2, $2)`, visitor, d2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.watchset_batch (day, started_at, finished_at, ranks, started, wallet_notes) values (1, $1, $1, 'ranks 1 to 20', 20, 1)`, day1.Add(-12*time.Minute)); err != nil {
		t.Fatal(err)
	}

	f := &Feed{Pool: pool, Demo: func() []string { return []string{demo} }, Now: func() time.Time { return d3 }}
	out, err := f.Build(ctx, "all", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	js := string(raw)
	if strings.Contains(js, visitor) || strings.Contains(js, notes.ShortAddress(visitor)) || strings.Contains(js, demo) {
		t.Fatalf("an address other than the demo wallet's short form is printed: %s", js)
	}
	if !strings.Contains(js, notes.ShortAddress(demo)) {
		t.Fatalf("the sample wallet's short form is missing: %s", js)
	}
	byID := map[string]Step{}
	for _, s := range out.Steps {
		byID[s.ID] = s
	}
	jup := byID["note-1"]
	if jup.Lead != "Wrote the call on JUP" || jup.Rest != ": ahead of SOL over 7 days, how sure: 58 of 100. 2 conditions. All 7 numbers in it matched CoinGecko." || jup.Signature == "" {
		t.Fatalf("note step: %+v", jup)
	}
	if !strings.Contains(jup.Quiet, "To be checked on 12 December") {
		t.Fatalf("note quiet: %q", jup.Quiet)
	}
	if _, ok := byID["fp-2"]; !ok {
		t.Fatalf("a fingerprint that landed later has no step of its own: %v", byID)
	}
	if byID["fp-2"].Signature == "" || byID["note-2"].Signature != "" {
		t.Fatal("the late fingerprint belongs on its own step")
	}
	breaks := 0
	for _, s := range out.Steps {
		if strings.HasPrefix(s.ID, "broke-") {
			breaks++
			if s.Link == nil || s.Link.Href != "/coin/"+mintA+"/broken/1" || s.Tone != "broken" {
				t.Fatalf("break: %+v", s)
			}
		}
	}
	if breaks != 1 {
		t.Fatalf("breaks: %d, want 1 (a condition still broken is not a new break)", breaks)
	}
	if d := byID["daily-2026-12-06"]; d.Rest != ": checked 2 conditions on 1 coin. 1 broke (JUP). 1 is close to a limit (JUP)." {
		t.Fatalf("daily 6 Dec: %q", d.Rest)
	}
	if d := byID["daily-2026-12-07"]; d.Rest != ": checked 2 conditions on 1 coin. None broke. 1 could not be checked." {
		t.Fatalf("daily 7 Dec: %q", d.Rest)
	}
	if _, ok := byID["daily-2026-12-05"]; ok {
		t.Fatal("the reading taken when a note was written is not a daily check")
	}
	if c := byID["checkups-2026-12-06"]; c.Lead != "Ran 2 check-ups" {
		t.Fatalf("check-ups: %+v", c)
	}
	if b := byID["batch-1"]; !strings.Contains(b.Rest, "started 20 notes on the coins ranked 1 to 20") {
		t.Fatalf("batch: %+v", b)
	}
	if w := byID["wallet-2026-12-05"]; w.Rest != ": wrote a note on 1 of its holdings." {
		t.Fatalf("wallet: %+v", w)
	}
	for i := 1; i < len(out.Steps); i++ {
		if out.Steps[i].At.After(out.Steps[i-1].At) {
			t.Fatal("steps are not newest first")
		}
	}
	if out.Counts["all"] != len(out.Steps) || out.Counts["notes"]+out.Counts["checks"] != out.Counts["all"] || out.Sentence != "Nothing waits for you." {
		t.Fatalf("counts: %v %q", out.Counts, out.Sentence)
	}

	// filters, and a member's waiting fix first
	w := []Step{{ID: "fix-1-1", At: d3, Lead: "A fix for Team waits for signatures in Squads", Rest: "."}}
	out, err = f.Build(ctx, "checks", w)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range out.Steps {
		if s.Kind != KindChecks {
			t.Fatalf("filter checks let through %+v", s)
		}
	}
	if len(out.Waiting) != 1 || out.Waiting[0].Kind != KindWait || out.Counts["wait"] != 1 || out.Fixed != FixedTeam ||
		out.Sentence != "One thing waits for you: a fix for Team waits for signatures in Squads." {
		t.Fatalf("waiting: %+v %q", out.Waiting, out.Sentence)
	}
}
