package sale

import (
	"strings"
	"testing"
)

func TestSizeWholeHoldingWhenThePoolIsDeep(t *testing.T) {
	// 496,700,000 tokens at $0.00001842 (about $9,150) into a $14.2 million
	// pool: about 0.13% drop, so all of it.
	s := SizeSale(SizeInput{HeldRaw: 496_700_000_00000, Decimals: 5, PriceUSD: 0.00001842, PoolUSD: 14_200_000})
	if !s.OK || !s.All || s.Raw != 496_700_000_00000 {
		t.Fatalf("want the whole holding, got %+v", s)
	}
	if s.DropPct <= 0 || s.DropPct > 1 {
		t.Fatalf("drop %v", s.DropPct)
	}
	if !strings.Contains(s.Why, "from the money in the pool") || !strings.Contains(s.Why, "the whole holding") || !strings.Contains(s.Why, "more than 1%") {
		t.Fatalf("why: %s", s.Why)
	}
}

func TestSizePartWhenThePoolIsShallow(t *testing.T) {
	// $50,000 held, $200,000 pool (each side $100,000): all of it would
	// drop the price far over 1%, so only a part, at the cap.
	s := SizeSale(SizeInput{HeldRaw: 50_000_000_000, Decimals: 6, PriceUSD: 1, PoolUSD: 200_000})
	if !s.OK || s.All || s.Raw == 0 || s.Raw >= 50_000_000_000 {
		t.Fatalf("want a part, got %+v", s)
	}
	if s.DropPct > 1 || s.DropPct < 0.99 {
		t.Fatalf("the part should sit at the cap: %v", s.DropPct)
	}
	// one raw unit more would pass the cap
	in := SizeInput{HeldRaw: 50_000_000_000, Decimals: 6, PriceUSD: 1, PoolUSD: 200_000, MaxDropPct: 1}
	if in.drop(s.Raw+1) <= 1 {
		t.Fatalf("not the largest part: %v", in.drop(s.Raw+1))
	}
	if !strings.Contains(s.Why, "of it for a drop of about 1%") {
		t.Fatalf("why: %s", s.Why)
	}
	// a tighter cap sells less
	half := SizeSale(SizeInput{HeldRaw: 50_000_000_000, Decimals: 6, PriceUSD: 1, PoolUSD: 200_000, MaxDropPct: 0.5})
	if half.Raw >= s.Raw || half.DropPct > 0.5 {
		t.Fatalf("a 0.5%% cap: %+v", half)
	}
}

func TestSizeRefusals(t *testing.T) {
	cases := []struct {
		name string
		in   SizeInput
		want string
	}{
		{"nothing held", SizeInput{HeldRaw: 0, Decimals: 6, PriceUSD: 1, PoolUSD: 1e6}, "holds none"},
		{"no price", SizeInput{HeldRaw: 10, Decimals: 6, PoolUSD: 1e6}, "no price"},
		{"no pool", SizeInput{HeldRaw: 10, Decimals: 6, PriceUSD: 1}, "no check"},
		{"a puddle", SizeInput{HeldRaw: 1_000_000_000, Decimals: 6, PriceUSD: 1, PoolUSD: 50}, "too small"},
	}
	for _, c := range cases {
		s := SizeSale(c.in)
		if s.OK || !strings.Contains(s.Reason, c.want) {
			t.Errorf("%s: %+v", c.name, s)
		}
	}
}

func TestWords(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{tokenWords(496_700_000_00000, 5, "BONK"), "496,700,000 BONK"},
		{tokenWords(9_060_419_999, 6, "USDC"), "9,060.41 USDC"},
		{tokenWords(5, 6, "USDC"), "0.000005 USDC"},
		{About(0.31), "about 0.3%"},
		{About(0.01), "under 0.1%"},
		{Pct(1), "1%"},
		{Share(0.414), "41%"},
		{money(14_200_000), "$14.2 million"},
		{money(9150.4), "$9,150"},
		{solWords(45_000), "0.000045 SOL"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
