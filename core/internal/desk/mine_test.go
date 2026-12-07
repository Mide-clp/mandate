package desk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
)

// What is one wallet's own about a coin is read by that wallet only: its
// holding and share, its list, its questions. Signed out there is nothing.
func TestMine(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := service(pool, time.Now())
	a, b := 300.0, 100.0
	db := notes.DB{Pool: pool}
	if err := db.SaveHoldings(ctx, notes.WalletHash("WaLLetA"), "WaLL…etA", time.Now(), []notes.Holding{
		{Rank: 1, Mint: mintA, Symbol: "AAA", ValueUSD: &a, Amount: &b, Judged: true},
		{Rank: 2, Mint: mintB, Symbol: "BBB", ValueUSD: &b, Judged: true},
	}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint) values ($1, 'WaLL…etA', $2)`, notes.WalletHash("WaLLetA"), mintA); err != nil {
		t.Fatal(err)
	}
	m := &Mine{Desk: s, Pool: pool,
		Signed: func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") },
		Asks: func(ctx context.Context, mint, wallet string) ([]research.Ask, bool) {
			if wallet != "WaLLetA" {
				return nil, true
			}
			return []research.Ask{{ID: "q1", Question: "What would change this?"}}, true
		},
		Asked: func(ctx context.Context, wallet string) (int, int, bool) { return 1, 5, true },
	}
	srv := httptest.NewServer(m.WithMine(s.Handler()))
	defer srv.Close()
	get := func(wallet string) (int, MineOut, string) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/coin/"+mintA+"/mine", nil)
		req.Header.Set("X-Test-Wallet", wallet)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out MineOut
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out, resp.Header.Get("Cache-Control")
	}
	if code, out, _ := get(""); code != 401 || out.Held != nil || len(out.Asks) != 0 {
		t.Fatalf("signed out: %d %+v", code, out)
	}
	code, out, cache := get("WaLLetA")
	if code != 200 || cache != "no-store" {
		t.Fatalf("mine: %d %q", code, cache)
	}
	if out.Held == nil || out.Held.ValueUSD == nil || *out.Held.ValueUSD != 300 || out.Held.Share == nil || *out.Held.Share != 0.75 || out.Held.Amount == nil || *out.Held.Amount != 100 {
		t.Fatalf("held: %+v", out.Held)
	}
	if out.ReadAt == nil || out.Held.ReadAt == nil || !out.ReadAt.Equal(*out.Held.ReadAt) {
		t.Fatalf("read_at: %v %v", out.ReadAt, out.Held.ReadAt)
	}
	if !out.OnList || len(out.Asks) != 1 || out.Asks[0].ID != "q1" || out.AsksToday == nil || *out.AsksToday != 1 || *out.AsksLimit != 5 {
		t.Fatalf("mine: %+v", out)
	}
	// another wallet sees none of it
	code, out, _ = get("WaLLetB")
	if code != 200 || out.Held != nil || out.OnList || len(out.Asks) != 0 || out.Changed == nil || out.ReadAt != nil {
		t.Fatalf("another wallet: %d %+v", code, out)
	}
}
