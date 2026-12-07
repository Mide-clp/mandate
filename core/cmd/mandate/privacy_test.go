package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/callrecord"
	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
	"github.com/mide-clp/mandate/internal/store"
)

// A fresh visitor (no sign-in, no wallet, no coin of their own) sees no
// coin's name, ticker or address anywhere: not on Home's changes, the
// Record, Recently researched, Activity, How it works or the status; the
// watch set has no address. Another person's coin stays theirs.
func TestFreshVisitorSeesNoCoin(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, `drop schema if exists mandate cascade`)
	_, _ = pool.Exec(ctx, `delete from console_sessions`)
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	key := func(name string) string {
		return wallet.PublicKey(sha256.Sum256([]byte("fresh visitor test " + name))).String()
	}
	owner, mint := key("owner"), key("coin")
	const sym, name = "QZXV", "Quizzical Vortex"
	now := time.Now().UTC().Truncate(time.Second)

	// someone else's coin: held, with a written note, a daily check and a
	// graded call, researched in depth
	v := 10.0
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(owner), notes.ShortAddress(owner), now.Add(-9*24*time.Hour),
		[]notes.Holding{{Rank: 1, Mint: mint, Symbol: sym, Name: name, ValueUSD: &v, Judged: true}}, 0); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, sha256, written_at, call)
		values ($1, $2, $3, 'ready', md5($1), $4, '{"benchmark":"SOL","said":"ahead"}') returning id`, mint, sym, name, now.Add(-8*24*time.Hour)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var cid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
		values ($1, 1, 'top10_share', 'lt', 0.5, 'share', 's') returning id`, id).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at) values ($1, 'broken', $2)`, cid, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, 'subj-q', 'item-q', 'coin')`, mint); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint, symbol, name) values ($1, 'W…1', $2, $3, $4)`,
		notes.WalletHash(owner), mint, sym, name); err != nil {
		t.Fatal(err)
	}

	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"subject_id": "subj-q", "status": "done", "finished_at": now.Add(-time.Hour)}})
	}))
	defer eng.Close()

	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803").WithCookieName("mandate_session")
	srv := &api.Server{Store: store.New(pool), Guard: guard, Mode: func(context.Context) api.Mode { return api.Mode{Mode: "live"} }}
	dk := &desk.Service{Pool: pool, Coins: &coinpage.Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}}}
	dk.Mine = func(r *http.Request) []string { return mineOf(r.Context(), pool, srv, r) }
	srv.Desk = dk.Handler()
	srv.Activity = &activity.Feed{Pool: pool, Desk: dk}
	srv.PublicRecord = (&callrecord.Record{Pool: pool}).Handler()
	door := &research.Door{Seam: research.New(research.Config{BaseURL: eng.URL, Pool: pool}), Who: func(*http.Request) research.Who { return research.Who{} }}
	srv.Research = door.Handler()
	h := srv.Handler()

	for _, path := range []string{"/api/changed", "/api/record", "/api/record?f=all", "/api/research/recent", "/api/activity",
		"/api/activity?f=all", "/api/guide", "/api/status", "/api/search?q=", "/api/watchset"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		body := rec.Body.String()
		if path == "/api/watchset" {
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s: %d", path, rec.Code)
			}
			continue
		}
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, body)
		}
		for _, s := range []string{sym, name, mint, notes.ShortAddress(mint), notes.ShortAddress(owner)} {
			if strings.Contains(body, s) {
				t.Fatalf("%s names someone else's coin (%q): %s", path, s, body)
			}
		}
	}
	// the owner, entering their own wallet, does see it
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/changed?wallet="+owner, nil))
	if !strings.Contains(rec.Body.String(), sym) {
		t.Fatalf("the owner's changes leave out their coin: %s", rec.Body.String())
	}
}
