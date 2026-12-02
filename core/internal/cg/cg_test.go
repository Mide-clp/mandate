package cg_test

import (
	"context"
	"testing"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/synth"
)

type sink struct{ got []cg.Answer }

func (s *sink) SaveAnswer(_ context.Context, a cg.Answer) error { s.got = append(s.got, a); return nil }

func TestParsersOnSyntheticReplay(t *testing.T) {
	dir := t.TempDir()
	sc := synth.Default()
	if err := sc.WriteFixtures(dir); err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	c := cg.New(func() string { return "" }, dir, s)
	if !c.Replaying() {
		t.Fatal("no key should replay")
	}
	ctx := context.Background()
	var mints []string
	labels := map[string]string{}
	for _, tk := range sc.Tokens {
		mints = append(mints, tk.Mint)
		labels[tk.Mint] = tk.Symbol
	}
	orbt := sc.Tokens[2]
	a, err := c.OnchainTokenPrice(ctx, mints, labels)
	if err != nil {
		t.Fatal(err)
	}
	if d := a[orbt.Mint]; d.Value == nil || *d.Value != 0.4803 || d.ResponseHash == "" || d.JSONPath == "" {
		t.Fatalf("price A: %+v", d)
	}
	b, err := c.SimpleTokenPrice(ctx, mints, labels)
	if err != nil {
		t.Fatal(err)
	}
	if d := b[orbt.Mint]; d.Value == nil || *d.Value != 0.4811 {
		t.Fatalf("price B: %+v", d)
	}
	pools, err := c.TokenPools(ctx, orbt.Mint, "ORBT")
	if err != nil || len(pools) != 2 || *pools[0].Reserve.Value != 1_840_000 {
		t.Fatalf("pools: %v %+v", err, pools)
	}
	info, err := c.TokenInfo(ctx, orbt.Mint, "ORBT")
	if err != nil || !info.Found || info.MintAuthority != "none" || info.Top10Share == nil {
		t.Fatalf("info: %v %+v", err, info)
	}
	usdc, _ := c.TokenInfo(ctx, synth.USDC, "USDC")
	if usdc.MintAuthority != "live" {
		t.Fatalf("usdc authority %q", usdc.MintAuthority)
	}
	hist, err := c.MarketChart(ctx, orbt.CoinID, orbt.Mint, "ORBT", 365)
	if err != nil || len(hist) != 366 {
		t.Fatalf("history: %v %d", err, len(hist))
	}
	if last := *hist[len(hist)-1].Price.Value; last < 0.48 || last > 0.4812 {
		t.Fatalf("history should end at today's price, got %v", last)
	}
	if _, err := c.TopHolders(ctx, orbt.Mint, "ORBT"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.GainersLosers(ctx); err != nil {
		t.Fatal(err)
	}
	u, replay, err := c.Key(ctx)
	if err != nil || !replay || u.Plan != "Synthetic" {
		t.Fatalf("key: %v %v %+v", err, replay, u)
	}
	for _, ans := range s.got {
		if !ans.Recorded || ans.Hash == "" || ans.Endpoint == "" {
			t.Fatalf("answer not marked: %+v", ans.Endpoint)
		}
	}
	if _, err := c.TokenPools(ctx, synth.Addr("nothing"), "X"); err == nil {
		t.Fatal("missing fixture should fail")
	}
}
