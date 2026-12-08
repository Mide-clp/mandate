package check

import "testing"

// A coin counts as a stablecoin only while its price is within 2% of $1:
// the market price first, else the pool price.
func TestPegged(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		market, pool *float64
		want         bool
	}{
		{f(1.001), f(0.62), true}, // the market price holds $1; a thin pool is off
		{f(0.97), f(1.0), false},  // lost its peg on the market
		{nil, f(0.985), true},     // only a pool price
		{nil, nil, false},         // no price
		{f(1.02), nil, true},      // at the edge
	}
	for i, c := range cases {
		if got := Pegged(c.market, c.pool); got != c.want {
			t.Errorf("case %d: %v", i, got)
		}
	}
	p := &Priced{Stable: map[string]bool{"b": true, "a": true, "c": false}}
	if got := p.StableMints(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("stable mints %v", got)
	}
}
