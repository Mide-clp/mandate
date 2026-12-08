package cg_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mide-clp/mandate/internal/testkit"
)

// The USD stablecoin category is read once and kept: a second ask makes no
// call.
func TestUSDStablecoins(t *testing.T) {
	dir := t.TempDir()
	name := "pro-api.coingecko.com_api_v3_coins_markets_category_usd-stablecoin_page_1_per_page_250_vs_currency_usd.json"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`[{"id":"usd-coin"},{"id":"paypal-usd"},{"id":"usds"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	c := testkit.CG(dir, s)
	ids, err := c.USDStablecoins(context.Background())
	if err != nil || !ids["paypal-usd"] || !ids["usds"] || ids["solana"] {
		t.Fatalf("ids %v %v", ids, err)
	}
	if _, err := c.USDStablecoins(context.Background()); err != nil || len(s.got) != 1 {
		t.Fatalf("second ask: %v, %d calls", err, len(s.got))
	}
}
