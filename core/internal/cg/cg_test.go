package cg_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/testkit"
	"github.com/mide-clp/mandate/internal/testkit/synth"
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
	c := testkit.CG(dir, s)
	if !c.Live() {
		t.Fatal("a test client answers")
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
	u, err := c.Key(ctx)
	if err != nil || u.Plan != "Synthetic" {
		t.Fatalf("key: %v %+v", err, u)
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

// Allow is asked before a call and stops it (here before any network);
// with no key no call is made and Allow is not asked.
func TestAllowance(t *testing.T) {
	dir := t.TempDir()
	if err := synth.Default().WriteFixtures(dir); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("allowance used")
	asked := 0
	allow := func(context.Context) error { asked++; return stop }
	live := cg.New(func() string { return "a-key" }, &sink{})
	live.Allow = allow
	var mints []string
	for _, tk := range synth.Default().Tokens {
		mints = append(mints, tk.Mint)
	}
	if _, err := live.SimpleTokenPrice(context.Background(), mints, nil); !errors.Is(err, stop) {
		t.Fatalf("live call with no allowance: %v", err)
	}
	none := cg.New(func() string { return "" }, &sink{})
	none.Allow = allow
	if _, err := none.SimpleTokenPrice(context.Background(), mints, nil); !errors.Is(err, cg.ErrNoKey) || none.Live() {
		t.Fatalf("no key: %v", err)
	}
	if asked != 1 {
		t.Fatalf("asked %d times, want 1", asked)
	}
}
