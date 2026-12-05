package prices

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The refresh records CoinGecko's last success and last error under the
// connection Settings shows; an older error never overwrites a newer one.
func TestMarkCoinGeckoConnection(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `delete from connection_status where name = 'coingecko'`); err != nil {
		t.Fatal(err)
	}
	s := &Sources{CoinGeckoBase: "https://api.coingecko.com", CoinGeckoKey: "placeholder-cg-key"}
	s.noteCoinGecko("https://api.coingecko.com/api/v3/simple/price?ids=x", true, nil)
	s.noteCoinGecko("https://api.coingecko.com/api/v3/onchain/simple/networks/solana/token_price/A", false,
		errors.New("https://api.coingecko.com/api/v3/onchain/simple/networks/solana/token_price/A: http 429"))
	markCoinGecko(ctx, pool, s)
	var ok, errAt *time.Time
	var errText *string
	var present *bool
	if err := pool.QueryRow(ctx, `select last_success, last_error, last_error_at, present from connection_status where name = 'coingecko'`).
		Scan(&ok, &errText, &errAt, &present); err != nil {
		t.Fatal(err)
	}
	if ok == nil || errText == nil || !strings.Contains(*errText, "429") || present == nil || !*present {
		t.Fatalf("row: ok %v err %v present %v", ok, errText, present)
	}
	if strings.Contains(*errText, "placeholder-cg-key") {
		t.Fatal("key in the error")
	}
	old := &Sources{CoinGeckoBase: "https://api.coingecko.com"}
	old.cgErr, old.cgErrAt = "older error", errAt.Add(-time.Hour)
	markCoinGecko(ctx, pool, old)
	_ = pool.QueryRow(ctx, `select last_error from connection_status where name = 'coingecko'`).Scan(&errText)
	if !strings.Contains(*errText, "429") {
		t.Fatalf("an older error replaced a newer one: %s", *errText)
	}
}
