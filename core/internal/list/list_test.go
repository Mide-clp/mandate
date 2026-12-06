package list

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

	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/store"
)

// Synthetic wallets and coins only.
const (
	walletA = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	walletB = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	mintA   = "Tok1111111111111111111111111111111111111111"
	mintB   = "Tok2222222222222222222222222222222222222222"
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

func TestList(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	reads := 0
	s := &Service{Pool: pool, Now: func() time.Time { return now },
		Signed: func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") },
		Coin: func(_ context.Context, q string) (desk.Coin, error) {
			switch q {
			case "AAA", mintA:
				return desk.Coin{State: desk.StateNone, Mint: mintA, Symbol: "AAA", Name: "Token A", Price: &desk.Num{Value: 2}}, nil
			case "BBB":
				return desk.Coin{State: desk.StateNone, Mint: mintB, Symbol: "BBB"}, nil
			}
			return desk.Coin{State: desk.StateNotFound}, nil
		},
		Prices: func(_ context.Context, mints []string) (map[string]Quote, error) {
			reads++
			return map[string]Quote{mintA: {Price: 2.5}, mintB: {Dead: true}}, nil
		},
		SameOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" }}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	do := func(method, path, wallet, body string) (int, Page, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("X-Test-Wallet", wallet)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		var p Page
		_ = json.Unmarshal(raw, &p)
		return resp.StatusCode, p, string(raw)
	}
	if c, _, _ := do("GET", "/api/list", "", ""); c != 401 {
		t.Fatalf("signed out %d", c)
	}
	if c, p, _ := do("GET", "/api/list", walletA, ""); c != 200 || len(p.Rows) != 0 || p.Limit != Limit {
		t.Fatalf("empty %d %+v", c, p)
	}
	if c, _, body := do("POST", "/api/list", walletA, `{"coin":"ZZZ"}`); c != 404 || !strings.Contains(body, "could not find") {
		t.Fatalf("unknown coin %d %s", c, body)
	}
	c, p, _ := do("POST", "/api/list", walletA, `{"coin":"AAA"}`)
	if c != 200 || len(p.Rows) != 1 || p.Rows[0].Mint != mintA || p.Rows[0].Name != "Token A" || *p.Rows[0].AddedPrice != 2 || *p.Rows[0].Price != 2.5 ||
		*p.Rows[0].MovePct != 25 || p.Rows[0].State != "none" || !p.Rows[0].AddedAt.Equal(now) {
		t.Fatalf("added %d %+v", c, p.Rows)
	}
	// the same coin by its address: still once; a second coin with no price
	now = now.Add(time.Minute)
	if _, p, _ = do("POST", "/api/list", walletA, `{"coin":"`+mintA+`"}`); len(p.Rows) != 1 {
		t.Fatalf("twice %+v", p.Rows)
	}
	if _, p, _ = do("POST", "/api/list", walletA, `{"coin":"BBB"}`); len(p.Rows) != 2 || p.Rows[0].Symbol != "BBB" || p.Rows[0].Price != nil || p.Rows[0].MovePct != nil || p.Rows[0].State != "dead" {
		t.Fatalf("second %+v", p.Rows)
	}
	// a note being written shows on the row
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, 'AAA', 'writing', now())`, mintA); err != nil {
		t.Fatal(err)
	}
	before := reads
	if _, p, _ = do("GET", "/api/list", walletA, ""); p.Rows[1].State != "writing" || reads != before {
		t.Fatalf("state %+v, price reads %d to %d", p.Rows, before, reads)
	}
	// another wallet's list is its own
	if _, p, _ = do("GET", "/api/list", walletB, ""); len(p.Rows) != 0 {
		t.Fatalf("another wallet %+v", p.Rows)
	}
	// a change from another site is refused; taking a coin off
	req, _ := http.NewRequest("DELETE", srv.URL+"/api/list/"+mintA, nil)
	req.Header.Set("X-Test-Wallet", walletA)
	req.Header.Set("Origin", "https://elsewhere.test")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("foreign %d", resp.StatusCode)
	}
	if c, p, _ = do("DELETE", "/api/list/"+mintA, walletA, ""); c != 200 || len(p.Rows) != 1 || p.Rows[0].Mint != mintB {
		t.Fatalf("removed %d %+v", c, p.Rows)
	}
	// the wallet is never stored in full
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.user_list where wallet_hash = $1 or wallet_short = $1`, walletA).Scan(&n)
	if n != 0 {
		t.Fatal("the address is stored")
	}
	// deleting the wallet's data takes its list
	if err := s.Forget(ctx, walletB); err != nil {
		t.Fatal(err)
	}
	// a full list says so
	for i := 0; i < Limit; i++ {
		if _, err := pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint) select wallet_hash, wallet_short, $1 from mandate.user_list limit 1 on conflict do nothing`,
			"Fill"+strings.Repeat("1", 38)+string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if c, _, body := do("POST", "/api/list", walletA, `{"coin":"AAA"}`); c != 409 || !strings.Contains(body, "full") {
		t.Fatalf("full %d %s", c, body)
	}
	if err := s.Forget(ctx, walletA); err != nil {
		t.Fatal(err)
	}
	if _, p, _ := do("GET", "/api/list", walletA, ""); len(p.Rows) != 0 {
		t.Fatalf("forgotten %+v", p.Rows)
	}
}
