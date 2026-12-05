package safety

import "testing"

func s(v string) *string   { return &v }
func f(v float64) *float64 { return &v }

func TestAssess(t *testing.T) {
	auth := s("Auth1111PlaceholderAuthority1111111111111111")
	cases := []struct {
		name         string
		chain        Chain
		cg           CoinGecko
		mint, freeze string
		level        string
		reason       string
	}{
		{"both say none", Chain{OK: true}, CoinGecko{Found: true, Top10Share: f(0.38)}, None, None, OK, ""},
		{"live mint authority", Chain{OK: true, MintAuthority: auth}, CoinGecko{Found: true, MintAuthority: auth, Top10Share: f(0.38)}, Live, None, Risk, ""},
		{"concentrated holders", Chain{OK: true}, CoinGecko{Found: true, Top10Share: f(0.72)}, None, None, Watch, ""},
		{"no CoinGecko record", Chain{OK: true}, CoinGecko{Found: false}, NotKnown, NotKnown, Unknown, "CoinGecko has no record of this token"},
		{"RPC error", Chain{OK: false, Err: "rpc timeout"}, CoinGecko{Found: true, Top10Share: f(0.38)}, NotKnown, NotKnown, Unknown, "Mandate could not read the mint account on Solana"},
		{"sources disagree", Chain{OK: true, FreezeAuthority: auth}, CoinGecko{Found: true, Top10Share: f(0.38)}, NotKnown, NotKnown, Unknown, "sources disagree"},
		{"holders unknown is never safe", Chain{OK: true}, CoinGecko{Found: true}, None, None, Unknown, ""},
	}
	for _, c := range cases {
		r := Assess("Orbt1111PlaceholderMint11111111111111111111", "ORBT", c.chain, c.cg, 0.6)
		if r.MintAuthority != c.mint || r.FreezeAuthority != c.freeze || r.Level != c.level || r.Reason != c.reason {
			t.Errorf("%s: got mint %s freeze %s level %s reason %q", c.name, r.MintAuthority, r.FreezeAuthority, r.Level, r.Reason)
		}
		if r.Level == OK && !r.Known() {
			t.Errorf("%s: unknown shown as ok", c.name)
		}
	}
	r := Assess("Orbt1111PlaceholderMint11111111111111111111", "ORBT", Chain{OK: true, FreezeAuthority: auth}, CoinGecko{Found: true}, 0.6)
	if r.Sentence != "ORBT: Could not check: sources disagree. The share of the ten largest holders is not known." {
		t.Errorf("sentence %q", r.Sentence)
	}
}

func TestWorst(t *testing.T) {
	cases := []struct {
		levels []string
		want   string
	}{
		{nil, Unknown},
		{[]string{OK, OK}, OK},
		{[]string{OK, Watch}, Watch},
		{[]string{OK, Unknown}, Unknown},
		{[]string{Watch, Unknown}, Unknown},
		{[]string{Unknown, Risk}, Risk},
	}
	for _, c := range cases {
		cs := []Check{}
		for _, l := range c.levels {
			cs = append(cs, Check{Level: l})
		}
		if got := Worst(cs); got != c.want {
			t.Errorf("Worst(%v) = %s, want %s", c.levels, got, c.want)
		}
	}
}
