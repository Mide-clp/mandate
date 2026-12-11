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

// Recently researched lists only a person's own coins: the mints their
// browser sends and, signed in, the wallet's own (its list, its dives); never
// another wallet's coin, never a dive older than 7 days, with no wallet,
// asker, call, score or research date. A row dates only the person's own
// step, and those rows come first, newest first. A fresh visitor sees nothing.
func TestRecentlyResearched(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	mint := func(n int) string { return fmt.Sprintf("Tok%040d", n) }
	subject := func(n int) string { return fmt.Sprintf("sub-%d", n) }
	for n := 1; n <= 5; n++ {
		if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, $2, $2, 'coin')`, mint(n), subject(n)); err != nil {
			t.Fatal(err)
		}
	}
	a, b := "WaLLetA", "WaLLetB"
	// 1: on A's list; 2: B's dive; 3: the browser sends it; 4: A's dive, 8
	// days ago; 5: A's dive
	if _, err := pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint, symbol, name) values ($1, 'W…A', $2, 'ONE', 'One coin')`,
		notes.WalletHash(a), mint(1)); err != nil {
		t.Fatal(err)
	}
	dive := func(wallet string, n int, sym string) {
		if _, err := pool.Exec(ctx, `insert into mandate.user_event (wallet_hash, kind, mint, symbol) values ($1, 'dive', $2, $3)`,
			notes.WalletHash(wallet), mint(n), sym); err != nil {
			t.Fatal(err)
		}
	}
	dive(b, 2, "BEES")
	dive(b, 3, "THREE")
	dive(a, 4, "OLD")
	dive(a, 5, "FIVE")

	var dives []map[string]any
	for n := 1; n <= 5; n++ {
		at := now.Add(-time.Duration(n) * time.Hour)
		if n == 4 {
			at = now.Add(-8 * 24 * time.Hour)
		}
		dives = append(dives, map[string]any{"subject_id": subject(n), "status": "done", "finished_at": at, "cost_usd": 0.24})
	}
	dives = append(dives, map[string]any{"subject_id": subject(2), "status": "running", "finished_at": nil})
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

	signed := ""
	d := &Door{Seam: New(Config{BaseURL: eng.URL, Pool: pool}), Who: func(*http.Request) Who { return Who{Signed: signed} }}
	front := httptest.NewServer(d.Handler())
	t.Cleanup(front.Close)
	list := func(q string) []string {
		t.Helper()
		resp, err := http.Get(front.URL + "/api/research/recent" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw map[string][]map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %d %v", q, resp.StatusCode, err)
		}
		got := []string{}
		for _, c := range raw["coins"] {
			w := c["symbol"].(string)
			if y, ok := c["yours"].(string); ok {
				if _, dated := c["yours_at"].(string); !dated {
					t.Fatalf("%s: %q with no date", w, y)
				}
				w += ":" + y
			}
			got = append(got, w)
			for k := range c {
				if k != "mint" && k != "symbol" && k != "name" && k != "yours" && k != "yours_at" {
					t.Fatalf("a row carries %q: %v", k, c)
				}
			}
		}
		return got
	}
	if got := list(""); len(got) != 0 {
		t.Fatalf("a fresh visitor sees %v", got)
	}
	if got := strings.Join(list("?mints="+mint(3)), ","); got != "THREE" {
		t.Fatalf("signed out with its coin: %s", got)
	}
	signed = a
	// FIVE's dive is A's newest step, then ONE's place on its list; THREE,
	// sent by the browser, carries no date of A's.
	if got := strings.Join(list("?mints="+mint(3)), ","); got != "FIVE:dive,ONE:list,THREE" {
		t.Fatalf("signed in: %s, want FIVE:dive,ONE:list,THREE", got)
	}
}
