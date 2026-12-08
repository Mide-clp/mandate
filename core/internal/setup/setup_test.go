package setup

import (
	"strings"
	"testing"
)

func usd(v float64) *float64 { return &v }
func cnt(n int) *int         { return &n }

func row(g Grade, key string) Row {
	for _, r := range g.Rows {
		if r.Key == key {
			return r
		}
	}
	return Row{}
}

// The designer's sample: 2 of 3, no time lock, $1.3 million.
func TestPrototypeSample(t *testing.T) {
	g := Check(Input{Threshold: 2, Signers: 3, SpendingLimits: cnt(0), TreasuryUSD: usd(1_284_300)})
	if g.Line != "2 of this team's 3 signers must approve before money moves." {
		t.Fatal(g.Line)
	}
	if g.Say != "That is below the Solana security standard, which asks for at least 3 of 5 for a treasury of $1.3 million. This team could lose only 1 signer before the treasury cannot move money. The standard asks for more than 1. There is no waiting time before money moves." {
		t.Fatal(g.Say)
	}
	want := map[string]string{"threshold": Work, "spare": Work, "timelock": Good, "config": Good, "limits": Good, "people": Unknown}
	for k, v := range want {
		if row(g, k).Grade != v {
			t.Errorf("%s: %s want %s", k, row(g, k).Grade, v)
		}
	}
	if g.Grade != Work || g.NeedsWork != 2 {
		t.Fatalf("grade %s, %d need work", g.Grade, g.NeedsWork)
	}
	if g.Drift != "Two signatures and no time lock is how Drift was set up when it lost about $285 million on 1 April 2026." {
		t.Fatal(g.Drift)
	}
	wantChange := []string{
		"Add 2 signers in Squads, so there are 5.",
		"Then, as a separate change, require 3 signatures.",
		"Not needed for a treasury this size, but worth having. Add a wait of up to 24 hours before money moves, with a way to cancel during it.",
	}
	if strings.Join(g.Change, "|") != strings.Join(wantChange, "|") {
		t.Fatalf("%q", g.Change)
	}
}

func TestOneOfN(t *testing.T) {
	g := Check(Input{Threshold: 1, Signers: 2, TreasuryUSD: usd(5)})
	if row(g, "threshold").Grade != Work || !strings.HasPrefix(g.Say, "One signature moves everything here.") || strings.Contains(g.Say, "Drift") {
		t.Fatal(g.Say)
	}
	if g.Drift != "" {
		t.Fatal("a Squads that needs 1 signature is not like Drift:", g.Drift)
	}
	if row(g, "limits").Grade != Unknown {
		t.Fatal("unread spending limits are not known")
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

func TestLargeTreasuryMeets(t *testing.T) {
	g := Check(Input{Threshold: 4, Signers: 7, SpendingLimits: cnt(0), TreasuryUSD: usd(20e6)})
	if row(g, "timelock").Grade != Work {
		t.Fatal("no time lock over $10 million needs work")
	}
	g = Check(Input{Threshold: 4, Signers: 7, TimeLockSeconds: 86400, SpendingLimits: cnt(0), TreasuryUSD: usd(20e6)})
	if g.Grade != Good || len(g.Change) != 0 || g.Drift != "" {
		t.Fatalf("4 of 7 with 24 hours is good: %+v", g)
	}
}

func TestConfigAndLimits(t *testing.T) {
	g := Check(Input{Threshold: 3, Signers: 5, ConfigAuthority: true, SpendingLimits: cnt(2), TimeLockSeconds: 3600, TreasuryUSD: usd(100_000)})
	if row(g, "config").Grade != Work || row(g, "limits").Grade != Work || row(g, "limits").Here != "2" {
		t.Fatalf("%+v", g.Rows)
	}
	if g.NeedsWork != 2 || len(g.Change) != 2 {
		t.Fatalf("%d %q", g.NeedsWork, g.Change)
	}
}

func TestHours(t *testing.T) {
	for sec, want := range map[uint32]string{0: "None", 1800: "30 minutes", 3600: "1 hour", 86400: "24 hours", 172800: "2 days", 5400: "1.5 hours"} {
		if got := Hours(sec); got != want {
			t.Errorf("%d: %q want %q", sec, got, want)
		}
	}
}

// A part's grade and its sentence agree: "meets the standard" only when
// nothing fails; otherwise the line leads with what fails (after the
// signatures needed when those are what fails).
func TestSayAgreesWithGrade(t *testing.T) {
	g := Check(Input{Threshold: 2, Signers: 3, SpendingLimits: cnt(0), TreasuryUSD: usd(20_000)})
	if g.Grade != Work || strings.Contains(g.Say, "meets") || !strings.HasPrefix(g.Line, "This team could lose only 1 signer") ||
		!strings.HasPrefix(g.Say, "2 of this team's 3 signers must approve") {
		t.Fatalf("%s %q %q", g.Grade, g.Line, g.Say)
	}
	g = Check(Input{Threshold: 2, Signers: 4, SpendingLimits: cnt(0), TreasuryUSD: usd(20_000), TimeLockSeconds: 3600})
	if g.Grade != Good || !strings.HasPrefix(g.Say, "That meets the Solana security standard") || g.Drift != "" {
		t.Fatalf("%s %q %q", g.Grade, g.Say, g.Drift)
	}
	g = Check(Input{Threshold: 3, Signers: 3, SpendingLimits: cnt(1), TreasuryUSD: usd(20_000), TimeLockSeconds: 3600})
	if g.Grade != Work || !strings.HasPrefix(g.Line, "If any one signer loses a key") || !strings.HasPrefix(g.Say, "A spending limit on the main treasury lets a member move money alone.") {
		t.Fatalf("%q %q", g.Line, g.Say)
	}
}
