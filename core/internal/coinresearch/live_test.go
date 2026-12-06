package coinresearch

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/desk"
)

// TestLivePack reads real coins end to end. It runs only when
// MANDATE_LIVE_KEYS names a keys folder (coingecko_api_key, solana_rpc_url):
//
//	MANDATE_LIVE_KEYS=/path/to/keys MANDATE_LIVE_MINTS=mint1,mint2 go test ./internal/coinresearch/ -run Live -v
func TestLivePack(t *testing.T) {
	dir := os.Getenv("MANDATE_LIVE_KEYS")
	if dir == "" {
		t.Skip("no live keys")
	}
	read := func(name string) string {
		b, _ := os.ReadFile(dir + "/" + name)
		return strings.TrimSpace(string(b))
	}
	key, rpc := read("coingecko_api_key"), read("solana_rpc_url")
	g := &Gatherer{CG: cg.New(func() string { return key }, nil), RPC: func() string { return rpc }}
	mints := strings.Split(os.Getenv("MANDATE_LIVE_MINTS"), ",")
	if mints[0] == "" {
		mints = []string{SOLMint}
	}
	ctx := context.Background()
	for _, mint := range mints {
		p, err := g.Pack(ctx, mint)
		if err != nil {
			t.Fatalf("%s: pack: %v", mint, err)
		}
		c, err := g.Chart(ctx, mint, p.CoinID)
		if err != nil {
			t.Errorf("%s: chart: %v", mint, err)
		}
		now := time.Now().UTC()
		o := empty()
		dc := desk.Coin{Mint: mint, Symbol: p.Symbol, Name: p.Name}
		overview(&o, p, now, 0, now)
		onchain(&o, p, now)
		part := priceSection(&o, p, c, nil)
		o.Record.FindIt, o.Record.Social = findIt(p), socialFigures(&dc, p)
		o.Record.Gaps = p.Gaps
		o.Record.Sources = sources(&o, p, &dc)
		for k, s := range o.Price.Series {
			t.Logf("%s series %s: %d points", p.Symbol, k, len(s))
			o.Price.Series[k] = nil
		}
		for k := range o.Price.Volume {
			o.Price.Volume[k] = nil
		}
		o.Onchain.Holders.Trend = nil
		for i := range o.Onchain.Figures {
			o.Onchain.Figures[i].Trend = nil
		}
		b, _ := json.MarshalIndent(map[string]any{"overview": o.Overview, "price": o.Price, "price_part": part, "onchain": o.Onchain, "record": o.Record, "links": p.Links}, "", " ")
		t.Logf("%s\n%s", mint, b)
		if o.Overview.Profile.Text == "" || len(o.Onchain.Pools) == 0 || len(o.Price.Ranges) == 0 {
			t.Errorf("%s: a facts section is empty", mint)
		}
	}
}
