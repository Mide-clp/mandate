package clients

import (
	"os"
	"strings"
	"sync"
	"time"
)

// The shared Jupiter budget.
// Jupiter counts its limit for each organisation in a 60-second sliding window (developers.jup.ag/docs/portal/rate-limit).
// The apps on one key are one organisation.
// A desk keeps to its share through NewVendors.
// NewJupiter, the default constructor, gives each client its own limiter of 1 a second.
// With JUPITER_SHARED_BUDGET=1 in the environment, all NewJupiter clients in the process use one limiter.
// Its rate is the plan rate (JUPITER_PLAN, default free) times the default share (DefaultShares).
// Thus the two apps together stay at the plan rate.
// If the variable is not set, each client keeps its own limiter.

var (
	researchJupOnce sync.Once
	researchJupLim  *limiter
)

// researchJupiterLimiter returns the shared limiter when the switch is on. Otherwise it returns nil.
func researchJupiterLimiter() *limiter {
	researchJupOnce.Do(func() {
		if d, ok := ResearchJupiterInterval(os.Getenv("JUPITER_SHARED_BUDGET"), os.Getenv("JUPITER_PLAN")); ok {
			researchJupLim = newLimiter(d, 1)
		}
	})
	return researchJupLim
}

// ResearchJupiterInterval returns the interval between Jupiter calls of the default client under the shared budget.
// switch is the JUPITER_SHARED_BUDGET value. "1" or "true" turns it on.
// plan is a PlanRates plan. "" is free.
// ok is false when the switch is off, or when the plan or share gives no rate.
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
