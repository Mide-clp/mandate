package setup

import (
	"strings"
	"testing"
)

func usd(v float64) *float64 { return &v }

func find(g Grade, key string) Finding {
	for _, f := range g.Findings {
		if f.Key == key {
			return f
		}
	}
	return Finding{}
}

func TestDriftSetupIsNamed(t *testing.T) {
	g := Check(Input{Threshold: 2, Signers: 5, Members: 5, TreasuryUSD: usd(2.1e6)})
	if !g.Drift || g.DriftNote == "" {
		t.Fatal("2 of 5 with no time lock should be named as Drift's setup")
	}
	if find(g, "threshold").Result != "below" || g.Result != "below" {
		t.Fatalf("2 of 5 for $2.1 million is below 3 of 5: %+v", g)
	}
	if !strings.Contains(find(g, "threshold").Sentence, "at least 3 of 5") {
		t.Fatal(find(g, "threshold").Sentence)
	}
	if g.Headline != "2 of 5 signatures, no time lock." {
		t.Fatal(g.Headline)
	}
}

func TestNeverOneOfN(t *testing.T) {
	g := Check(Input{Threshold: 1, Signers: 3, TreasuryUSD: usd(50_000)})
	if find(g, "never_one").Result != "below" {
		t.Fatal("1 of 3 must be below")
	}
	if find(g, "threshold").Key != "" {
		t.Fatal("no second threshold finding for 1 of N")
	}
	if g.Below != 1 {
		t.Fatalf("one finding below, got %d", g.Below)
	}
}

func TestTiers(t *testing.T) {
	cases := []struct {
		v    *float64
		m, n int
		lock int
	}{
		{nil, 2, 3, 0}, {usd(500_000), 2, 3, 0}, {usd(1e6), 3, 5, 0},
		{usd(10e6), 3, 5, 0}, {usd(10.5e6), 4, 7, 24}, {usd(2e8), 5, 9, 24},
	}
	for _, c := range cases {
		tr := TierFor(c.v)
		if tr.MinThreshold != c.m || tr.MinSigners != c.n || tr.MinTimeLockH != c.lock {
			t.Errorf("%v: got %+v", c.v, tr)
		}
	}
}

func TestTimeLockAboveTenMillion(t *testing.T) {
	g := Check(Input{Threshold: 4, Signers: 7, TreasuryUSD: usd(20e6)})
	if find(g, "time_lock").Result != "below" {
		t.Fatal("no time lock over $10 million is below")
	}
	g = Check(Input{Threshold: 4, Signers: 7, TimeLockSeconds: 86400, TreasuryUSD: usd(20e6)})
	if g.Result != "meets" || find(g, "time_lock").Result != "meets" {
		t.Fatalf("4 of 7 with 24 hours meets: %+v", g.Findings)
	}
	if !strings.Contains(g.Summary(), "Meets") {
		t.Fatal(g.Summary())
	}
}

func TestConfigAuthorityAndSpare(t *testing.T) {
	g := Check(Input{Threshold: 3, Signers: 3, ConfigAuthority: true, TreasuryUSD: usd(100_000)})
	if find(g, "setup_change").Result != "below" {
		t.Fatal("a config authority is below")
	}
	if find(g, "spare_signers").Result != "note" {
		t.Fatal("3 of 3 has no spare")
	}
	if !strings.Contains(g.Summary(), "one key can change the signers") {
		t.Fatal(g.Summary())
	}
}

func TestHours(t *testing.T) {
	for sec, want := range map[uint32]string{0: "none", 1800: "30 minutes", 3600: "1 hour", 86400: "24 hours", 172800: "2 days", 5400: "1.5 hours"} {
		if got := Hours(sec); got != want {
			t.Errorf("%d: %q want %q", sec, got, want)
		}
	}
}
