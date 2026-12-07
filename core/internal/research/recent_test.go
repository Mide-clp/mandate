package research

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

// Recently researched lists a coin only when Mandate researches it on its own
// schedule (the watch set) or two or more wallets brought it; never a coin
// one wallet alone brought, never a dive older than 7 days, at most 8, newest
// first, with no wallet, asker, call or score.
func TestRecentlyResearched(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	mint := func(n int) string { return fmt.Sprintf("Tok%040d", n) }
	subject := func(n int) string { return fmt.Sprintf("sub-%d", n) }
	for n := 1; n <= 13; n++ {
		if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, $2, $2, 'coin')`, mint(n), subject(n)); err != nil {
			t.Fatal(err)
		}
	}
	// 1: in the watch set; 2: one wallet brought it; 3: two wallets did;
	// 4: in the watch set, researched 8 days ago; 5..13: watch set, to fill
	watch := func(n int, sym string) {
		if _, err := pool.Exec(ctx, `insert into mandate.watchset_coin (rank, coin_id, symbol, name, mint, market_cap_usd, frozen_at, response_hash)
			values ($1, $2, $3, $3 || ' coin', $4, 1, $5, 'h')`, n, "c"+sym, sym, mint(n), now); err != nil {
			t.Fatal(err)
		}
	}
	watch(1, "ONE")
	watch(4, "OLD")
	for n := 5; n <= 13; n++ {
		watch(n, fmt.Sprintf("W%d", n))
	}
	dive := func(wallet string, n int, sym string) {
		if _, err := pool.Exec(ctx, `insert into mandate.user_event (wallet_hash, kind, mint, symbol) values ($1, 'dive', $2, $3)`,
			notes.WalletHash(wallet), mint(n), sym); err != nil {
			t.Fatal(err)
		}
	}
	dive("WaLLetA", 2, "LONE")
	dive("WaLLetA", 2, "LONE") // the same wallet twice is still one wallet
	dive("WaLLetA", 3, "TWO")
	dive("WaLLetB", 3, "TWO")

	var dives []map[string]any
	for n := 1; n <= 13; n++ {
		at := now.Add(-time.Duration(n) * time.Hour)
		if n == 4 {
			at = now.Add(-8 * 24 * time.Hour)
		}
		dives = append(dives, map[string]any{"subject_id": subject(n), "status": "done", "finished_at": at, "cost_usd": 0.24})
	}
	dives = append(dives, map[string]any{"subject_id": subject(1), "status": "running", "finished_at": nil})
	eng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bundles" || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(dives)
	}))
	t.Cleanup(eng.Close)
	recentKept = recentCache{}
	t.Cleanup(func() { recentKept = recentCache{} })

	d := &Door{Seam: New(Config{BaseURL: eng.URL, Pool: pool}), Who: func(*http.Request) Who { return Who{} }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	resp, err := http.Get(front.URL + "/api/research/recent")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw map[string][]map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil || resp.StatusCode != 200 {
		t.Fatalf("signed out: %d %v", resp.StatusCode, err)
	}
	got := []string{}
	for _, c := range raw["coins"] {
		got = append(got, c["symbol"].(string))
		for k := range c {
			if k != "mint" && k != "symbol" && k != "name" && k != "researched_at" {
				t.Fatalf("a row carries %q: %v", k, c)
			}
		}
	}
	want := "ONE,TWO,W5,W6,W7,W8,W9,W10"
	if strings.Join(got, ",") != want {
		t.Fatalf("listed %v, want %s", got, want)
	}
	if raw["coins"][0]["name"] != "ONE coin" {
		t.Fatalf("name: %v", raw["coins"][0])
	}
}
