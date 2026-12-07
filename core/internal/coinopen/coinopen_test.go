package coinopen

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/mide-clp/mandate/internal/visitor"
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

// A fresh visitor at the day's coin opens gets only the card for a coin new
// to them (its name, ticker and logo, which limit, how many, when it opens
// again); a coin they opened today, a coin of theirs, and every coin for a
// signed-in wallet with opens left still answer in full. Their own coins
// never count.
func TestNewCoinsStopAtTheLimit(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	mint := func(n int) string { return fmt.Sprintf("Coin%040d", n) }
	own := mint(9)
	wallet := "WaLLet" + strings.Repeat("9", 38)
	if _, err := pool.Exec(ctx, `insert into mandate.user_event (wallet_hash, kind, mint, symbol) values ($1, 'dive', $2, 'DIV')`,
		notes.WalletHash(wallet), mint(8)); err != nil {
		t.Fatal(err)
	}
	img := "https://img.example/x.png"
	g := &Gate{Pool: pool, PerDay: 2, SignedPerDay: 3, Now: func() time.Time { return now },
		MintOf: func(_ context.Context, q string) string { return q },
		Mine:   func(*http.Request) []string { return []string{own} },
		Card: func(_ context.Context, m string) Coin {
			return Coin{Mint: m, Symbol: "NEW", Name: "New coin", Image: &img}
		}}
	h := g.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"facts":"all"}`)) }))
	get := func(subjects []string, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req = req.WithContext(visitor.With(req.Context(), subjects))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	fresh := []string{"ip:fresh"}
	for _, p := range []string{"/api/coin/" + mint(1), "/api/coin/" + mint(1) + "/research", "/api/coin/" + mint(2) + "/mine",
		"/api/coin/" + own, "/api/coin/" + own + "/dive"} {
		if rec := get(fresh, p); rec.Code != 200 {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	// the third new coin: only the card, from every coin route
	for _, p := range []string{"/api/coin/" + mint(3), "/api/coin/" + mint(3) + "/research", "/api/coin/" + mint(3) + "/mine", "/api/coin/" + mint(3) + "/dive"} {
		rec := get(fresh, p)
		if rec.Code != http.StatusTooManyRequests || strings.Contains(rec.Body.String(), "facts") {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
		var out Refusal
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		reset := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
		if out.Error != "limit" || !out.Daily || out.Limit.What != "coin opens" || out.Limit.Used != 2 || out.Limit.Of != 2 ||
			!out.Limit.ResetsAt.Equal(reset) || out.Coin.Mint != mint(3) || out.Coin.Symbol != "NEW" || out.Coin.Image == nil ||
			out.Sentence != "Sign in to look up more coins today." {
			t.Fatalf("%s: %+v", p, out)
		}
	}
	// opened today, and their own: still in full
	for _, p := range []string{"/api/coin/" + mint(1), "/api/coin/" + own} {
		if rec := get(fresh, p); rec.Code != 200 {
			t.Fatalf("%s at the limit: %d", p, rec.Code)
		}
	}
	// other routes are not coin opens
	if rec := get(fresh, "/api/coin/"+mint(3)+"/asks"); rec.Code != 200 {
		t.Fatalf("asks: %d", rec.Code)
	}
	// signed in: the wallet's own count; a coin it researched is its own
	signed := []string{"ip:fresh", "user:" + wallet}
	for _, n := range []int{8, 3, 4, 5} {
		if rec := get(signed, "/api/coin/"+mint(n)); rec.Code != 200 {
			t.Fatalf("signed in, coin %d: %d", n, rec.Code)
		}
	}
	if rec := get(signed, "/api/coin/"+mint(6)); rec.Code != http.StatusTooManyRequests ||
		!strings.Contains(rec.Body.String(), "You've reached today's limit for looking up new coins. Coins you hold or keep on your list still open.") {
		t.Fatalf("signed in past 3: %d %s", rec.Code, rec.Body.String())
	}
	// a new day: opens again, and yesterday's coins stay theirs
	now = now.Add(24 * time.Hour)
	if rec := get(fresh, "/api/coin/"+mint(3)); rec.Code != 200 {
		t.Fatalf("the next day: %d", rec.Code)
	}
	// the operator's own checks count against no one
	for n := 20; n < 26; n++ {
		req := httptest.NewRequest("GET", "/api/coin/"+mint(n), nil)
		req = req.WithContext(visitor.AsOperator(visitor.With(req.Context(), fresh)))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("operator, coin %d: %d", n, rec.Code)
		}
	}
	if rec := get(fresh, "/api/coin/"+mint(4)); rec.Code != 200 {
		t.Fatalf("after the operator's opens: %d", rec.Code)
	}
}
