// Package budgetsteps holds the spending steps that slow the vault review
// (F40) as the day's AI budget is used: normal, slow at 90% (reviews at
// half the cadence, no look_closer), wake_only at 97% (only reviews started
// by a wake event) and off at 100% (no call). A reservation is checked
// before every model call, against the day's settled spend plus the calls
// still open.
//
// Ported from the meme desk's meme/core/internal/budget (commit 6053522e):
// steps.go (Limits and LimitsFrom with its fallback when the thresholds are
// out of order, Step, Severity, Worse, Effects and EffectsOf, Allows) and
// the pure part of budget.go's Reserve (refuse over call_max, refuse what
// the step disallows, refuse over the line, report the step after the
// reservation). Changes: the steps are renamed (exits_only becomes
// wake_only, stopped becomes off); the call kinds are Mandate's (review,
// look_closer, investigation, draft, case); the slow step doubles the
// interval instead of reading a slow interval setting; the per-hour wake cap
// and DeepSeek's rate tiers are cut; the reservation row, its advisory lock
// and Settle stay in the store.
package budgetsteps

import (
	"fmt"
	"math"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Step is one spending step.
type Step string

// The steps, from least to most severe.
const (
	Normal   Step = "normal"
	Slow     Step = "slow"
	WakeOnly Step = "wake_only"
	Off      Step = "off"
)

// Steps lists the steps in order of severity.
var Steps = []Step{Normal, Slow, WakeOnly, Off}

// Default thresholds, as percentages of the day's AI budget.
const (
	DefaultSlowPct     = 90.0
	DefaultWakeOnlyPct = 97.0
)

// Limits are the day's AI budget and the two thresholds in force.
type Limits struct {
	DailyUSD    float64
	SlowPct     float64
	WakeOnlyPct float64
	// CallMaxUSD refuses a single call projected above it; 0 means no cap.
	CallMaxUSD float64
}

// Normalised returns the limits with the defaults in place of thresholds
// that are unset or out of order, so the steps never invert.
func (l Limits) Normalised() Limits {
	if l.SlowPct <= 0 || l.SlowPct >= 100 || l.WakeOnlyPct <= l.SlowPct || l.WakeOnlyPct >= 100 {
		l.SlowPct, l.WakeOnlyPct = DefaultSlowPct, DefaultWakeOnlyPct
	}
	return l
}

// StepOf is the step a day's spend (settled plus open reservations) puts
// the team in. A budget of zero or less reads as spent.
func StepOf(spentUSD float64, l Limits) Step {
	l = l.Normalised()
	if l.DailyUSD <= 0 || spentUSD >= l.DailyUSD || math.IsNaN(spentUSD) {
		return Off
	}
	pct := 100*spentUSD/l.DailyUSD + 1e-9 // 9.7 of 10 is 97%, not 96.99999
	switch {
	case pct >= l.WakeOnlyPct:
		return WakeOnly
	case pct >= l.SlowPct:
		return Slow
	}
	return Normal
}

// Severity orders the steps (normal 0 to off 3); an unknown step reads as
// worse than off.
func Severity(s Step) int {
	for i, x := range Steps {
		if x == s {
			return i
		}
	}
	return len(Steps)
}

// Worse returns the more severe of two steps.
func Worse(a, b Step) Step {
	if Severity(b) > Severity(a) {
		return b
	}
	return a
}

// Effects are what a step does to the review loop.
type Effects struct {
	// Interval is the time between the starts of two scheduled reviews.
	Interval time.Duration
	// Scheduled: a review may start because the interval came due.
	Scheduled bool
	// Wakes: a review may start because a wake event fired.
	Wakes bool
	// LookCloser: a review's look_closer instruction may call the analysts.
	LookCloser bool
	// Calls: any model call may be made.
	Calls bool
}

// EffectsOf is the step's table, given the usual review interval (24 hours
// when zero or less).
func EffectsOf(s Step, base time.Duration) Effects {
	if base <= 0 {
		base = 24 * time.Hour
	}
	e := Effects{Interval: base, Scheduled: true, Wakes: true, LookCloser: true, Calls: true}
	sev := Severity(s)
	if sev >= Severity(Slow) {
		e.Interval = 2 * base
		e.LookCloser = false
	}
	if sev >= Severity(WakeOnly) {
		e.Scheduled = false
	}
	if sev >= Severity(Off) {
		e.Wakes, e.Calls = false, false
	}
	return e
}

// Sentence says what the step does, in plain words.
func Sentence(s Step, l Limits) string {
	l = l.Normalised()
	switch s {
	case Normal:
		return "Closer looks run on their usual schedule."
	case Slow:
		return fmt.Sprintf("%s of the daily AI budget is spent, so closer looks run at half their usual pace and go no deeper.", pct(l.SlowPct))
	case WakeOnly:
		return fmt.Sprintf("%s of the daily AI budget is spent, so a closer look runs only when something in the treasury changes.", pct(l.WakeOnlyPct))
	case Off:
		return "The daily AI budget is spent, so no closer look runs until 00:00 UTC."
	}
	return "The AI spending so far could not be read, so no closer look runs."
}

func pct(v float64) string { return reading.Value(v/100, "share") }

// Call is the kind of model call a reservation is for.
type Call string

// The calls.
const (
	// CallReview is the reviewer's one call over the digest.
	CallReview Call = "review"
	// CallLookCloser is an analyst call made for a look_closer instruction.
	CallLookCloser Call = "look_closer"
	// CallInvestigation is a call in the investigation of a breached clause.
	CallInvestigation Call = "investigation"
	// CallDraft is the drafter's call for a drafted policy.
	CallDraft Call = "draft"
	// CallCase is the call that answers one practice case.
	CallCase Call = "case"
)

// Calls lists the known calls.
var Calls = []Call{CallReview, CallLookCloser, CallInvestigation, CallDraft, CallCase}

// Trigger is why a review started.
type Trigger string

// The triggers.
const (
	Scheduled Trigger = "scheduled"
	Wake      Trigger = "wake"
	Manual    Trigger = "manual"
	Boot      Trigger = "boot"
)

// Allows says whether a step lets a call be made. trigger matters only for
// a review. spent and projected are in USD; a practice case may not take the
// day's spend to the slow threshold, so it never slows the live reviews.
func Allows(s Step, c Call, trigger Trigger, spentUSD, projectedUSD float64, l Limits) (bool, string) {
	l = l.Normalised()
	sev := Severity(s)
	switch {
	case sev >= Severity(Off):
		return false, "The daily AI budget is spent, so the agent spends nothing more on AI fees until 00:00 UTC."
	case c == CallCase && spentUSD+projectedUSD >= l.DailyUSD*l.SlowPct/100:
		return false, fmt.Sprintf("A practice run would take the day's AI spending to %s. That is at or past %s, where closer looks slow down, so it waits until 00:00 UTC.",
			reading.Cost(spentUSD+projectedUSD), reading.Cost(l.DailyUSD*l.SlowPct/100))
	case c == CallLookCloser && sev >= Severity(Slow):
		return false, fmt.Sprintf("Closer looks go no deeper once %s of the daily AI budget is spent.", pct(l.SlowPct))
	case sev >= Severity(WakeOnly) && c == CallReview && trigger != Wake:
		return false, fmt.Sprintf("Once %s of the daily AI budget is spent, a closer look runs only when something in the treasury changes.", pct(l.WakeOnlyPct))
	case sev >= Severity(WakeOnly) && c == CallDraft:
		return false, fmt.Sprintf("Suggested rules wait until 00:00 UTC once %s of the daily AI budget is spent.", pct(l.WakeOnlyPct))
	}
	return true, ""
}

// Request asks to reserve the estimate of one call before it is made.
type Request struct {
	Call    Call
	Trigger Trigger
	// ProjectedUSD is the call's estimate, held against the budget until
	// the call is settled.
	ProjectedUSD float64
}

// Reservation is the answer to a request.
type Reservation struct {
	Allowed bool `json:"allowed"`
	// ReservedUSD is the amount to write on the reservation row when
	// allowed, rounded to six decimals.
	ReservedUSD float64 `json:"reserved_usd"`
	// Step is the step after the reservation when allowed, or the step in
	// force when refused (off when the call would cross the budget).
	Step   Step   `json:"step"`
	Reason string `json:"reason,omitempty"`
}

// Reserve decides a reservation. spentUSD is the day's settled spend plus
// every reservation still open; the caller holds a lock across reading it
// and writing the row, as the meme desk's store does.
func Reserve(spentUSD float64, l Limits, r Request) Reservation {
	l = l.Normalised()
	step := StepOf(spentUSD, l)
	refuse := func(s Step, why string) Reservation { return Reservation{Step: s, Reason: why} }
	known := false
	for _, c := range Calls {
		known = known || c == r.Call
	}
	switch {
	case !known:
		return refuse(step, fmt.Sprintf("The call kind %q is not one Mandate makes.", string(r.Call)))
	case math.IsNaN(r.ProjectedUSD) || math.IsInf(r.ProjectedUSD, 0) || r.ProjectedUSD < 0:
		return refuse(step, "The AI work's estimate is not a number at or above $0.")
	case l.CallMaxUSD > 0 && r.ProjectedUSD > l.CallMaxUSD:
		return refuse(step, fmt.Sprintf("This AI work is estimated at %s, over the %s allowed for one piece of work.", reading.Cost(r.ProjectedUSD), reading.Cost(l.CallMaxUSD)))
	}
	if ok, why := Allows(step, r.Call, r.Trigger, spentUSD, r.ProjectedUSD, l); !ok {
		return refuse(step, why)
	}
	if spentUSD+r.ProjectedUSD > l.DailyUSD {
		return refuse(Off, fmt.Sprintf("This AI work would take the day's AI spending to %s, over the %s daily budget.", reading.Cost(spentUSD+r.ProjectedUSD), reading.Cost(l.DailyUSD)))
	}
	return Reservation{Allowed: true, ReservedUSD: math.Round(r.ProjectedUSD*1e6) / 1e6, Step: StepOf(spentUSD+r.ProjectedUSD, l)}
}
