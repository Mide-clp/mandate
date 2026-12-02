package clients

import (
	"os"
	"strings"
	"sync"
	"time"
)

// The research app's Jupiter budget (M2 brief 7.8; D13). Jupiter counts its
// limit per organisation over a 60 second sliding window
// (developers.jup.ag/docs/portal/rate-limit, 8 Nov 2026), and the research
// app and Meme Desk share one organisation. Meme Desk keeps to its share
// through NewVendors; NewJupiter, the research app's constructor, gives each
// client its own 1 a second limiter, and the research core builds two. With
// JUPITER_SHARED_BUDGET=1 in the research process's environment, every
// NewJupiter client in that process takes its turn from one limiter at the
// plan's rate (JUPITER_PLAN, default free) times the research share
// (DefaultShares), so both apps together stay at the plan's rate. Unset, the
// old behaviour holds.

var (
	researchJupOnce sync.Once
	researchJupLim  *limiter
)

// researchJupiterLimiter is the shared limiter when the switch is on, else nil.
func researchJupiterLimiter() *limiter {
	researchJupOnce.Do(func() {
		if d, ok := ResearchJupiterInterval(os.Getenv("JUPITER_SHARED_BUDGET"), os.Getenv("JUPITER_PLAN")); ok {
			researchJupLim = newLimiter(d, 1)
		}
	})
	return researchJupLim
}

// ResearchJupiterInterval is the gap between the research app's Jupiter
// calls under the shared budget: switch is the JUPITER_SHARED_BUDGET value
// ("1" or "true" turns it on), plan a PlanRates plan ("" is free). ok is
// false when the switch is off or the plan or share gives no rate.
func ResearchJupiterInterval(switchVal, plan string) (time.Duration, bool) {
	switch strings.ToLower(strings.TrimSpace(switchVal)) {
	case "1", "true", "on", "yes":
	default:
		return 0, false
	}
	plan = strings.ToLower(strings.TrimSpace(plan))
	if plan == "" {
		plan = "free"
	}
	rate := PlanRates[VendorJupiter][plan]["jupiter"] * ShareOf(VendorJupiter, AppResearch, nil)
	if rate <= 0 {
		return 0, false
	}
	return time.Duration(float64(time.Second) / rate), true
}
