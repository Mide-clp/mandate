package retro

import "testing"

func TestGradeRisks(t *testing.T) {
	o := Outcome{MaxDrawdownPct: ptr(-45), LiquidityChangePct: ptr(-20), VolumeChangePct: ptr(-70), PriceDays: 30,
		Sources: SourceCounts{Alive: 1, Gone: 3}}
	n, g := GradeRisks([]string{
		"Liquidity could be pulled by the deployer",   // liquidity -20: no
		"Token unlocks in November add sell pressure", // drawdown -45: yes
		"Hype may fade once the listing passes",       // volume -70: yes
		"The team may abandon the project",            // 3 of 4 sources gone: yes
		"A regulator could rule the token a security", // not judged
		"Rug risk: the deployer holds the mint",       // -45 is short of -80: no
	}, o)
	if n == nil || *n != 3 {
		t.Fatalf("materialised %v: %+v", n, g)
	}
	want := []string{"liquidity", "drawdown", "attention", "sources", "unjudged", "rug"}
	for i, c := range want {
		if g[i].Category != c {
			t.Errorf("risk %d category %s, want %s", i, g[i].Category, c)
		}
	}
	if g[4].Materialised != nil {
		t.Errorf("an unjudgeable risk was judged: %+v", g[4])
	}
}

func TestGradeRisksNothingJudgeable(t *testing.T) {
	if n, g := GradeRisks([]string{"A regulator could act"}, Outcome{}); n != nil || len(g) != 1 {
		t.Fatalf("%v %+v", n, g)
	}
	if n, g := GradeRisks(nil, Outcome{}); n == nil || *n != 0 || len(g) != 0 {
		t.Fatalf("no risks listed: %v %+v", n, g)
	}
}
