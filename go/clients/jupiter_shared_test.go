package clients

import (
	"testing"
	"time"
)

func TestResearchJupiterIntervalIsTheResearchShare(t *testing.T) {
	if _, ok := ResearchJupiterInterval("", "free"); ok {
		t.Fatal("off unless switched on")
	}
	d, ok := ResearchJupiterInterval("1", "")
	// free: 1 a second for the organisation, research 3 of 10
	if !ok || d < 3300*time.Millisecond || d > 3400*time.Millisecond {
		t.Fatalf("free interval %v %v", d, ok)
	}
	d, ok = ResearchJupiterInterval("true", "developer")
	if !ok || d < 330*time.Millisecond || d > 340*time.Millisecond {
		t.Fatalf("developer interval %v %v", d, ok)
	}
	if _, ok := ResearchJupiterInterval("1", "no-such-plan"); ok {
		t.Fatal("an unknown plan gives no rate")
	}
	// The desk's 7 of 10 and the research 3 of 10 add up to the plan.
	desk := PlanRates[VendorJupiter]["free"]["jupiter"] * ShareOf(VendorJupiter, AppMeme, nil)
	research := PlanRates[VendorJupiter]["free"]["jupiter"] * ShareOf(VendorJupiter, AppResearch, nil)
	if desk+research > 1.0000001 {
		t.Fatalf("apps together %v exceed the plan", desk+research)
	}
}

func TestNewJupiterSharesOneLimiterWhenSwitchedOn(t *testing.T) {
	saved := researchJupLim
	defer func() { researchJupLim = saved }()
	// Simulate the switch having been read as on.
	researchJupOnce.Do(func() {})
	researchJupLim = newLimiter(3*time.Second, 1)
	a, b := NewJupiter(""), NewJupiter("")
	if a.limiter != b.limiter || a.limiter != researchJupLim {
		t.Fatal("clients in one process must share the limiter")
	}
	researchJupLim = nil
	c, d := NewJupiter(""), NewJupiter("")
	if c.limiter == d.limiter {
		t.Fatal("switched off, each client keeps its own limiter")
	}
}
