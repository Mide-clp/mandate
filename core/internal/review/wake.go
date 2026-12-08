package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/reading"
)

// WakeKind is why a review woke early.
type WakeKind string

// The wake kinds, in the order Primary prefers them.
const (
	ProposalExecuted WakeKind = "proposal_executed"
	SignersBelow     WakeKind = "signers_below"
	ClauseTripping   WakeKind = "clause_tripping"
	AuthorityChanged WakeKind = "authority_changed"
	PoolThinned      WakeKind = "pool_thinned"
	PriceMove        WakeKind = "price_move"
)

var wakeOrder = []WakeKind{ProposalExecuted, SignersBelow, ClauseTripping, AuthorityChanged, PoolThinned, PriceMove}

// Wake is one wake event.
type Wake struct {
	Kind     WakeKind `json:"kind"`
	Mint     *string  `json:"mint"`
	Sentence string   `json:"sentence"`
}

// Settings.
const (
	// EnvMovePct names the price move that wakes a review, in percent.
	EnvMovePct = "MANDATE_WAKE_MOVE_PCT"
	// DefaultMovePct is used when the setting is unset or not a positive
	// number.
	DefaultMovePct = 8.0
	// EnvReviewHours names the interval between scheduled reviews.
	EnvReviewHours = "MANDATE_REVIEW_HOURS"
	// DefaultReviewHours is used when that setting is unset or invalid.
	DefaultReviewHours = 24
	// ThinFraction: a pool whose depth fell by more than this fraction of
	// its last mark wakes a review.
	ThinFraction = 1.0 / 3.0
)

// MovePct reads the price-move setting, with the default when it is empty
// or not a positive number.
func MovePct(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultMovePct
	}
	return v
}

// ReviewInterval reads the review-hours setting, with the default when it is
// empty or not a positive number.
func ReviewInterval(raw string) time.Duration {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultReviewHours * time.Hour
	}
	return time.Duration(v * float64(time.Hour))
}

// HoldingMark is what a review remembers of one holding. A nil field was
// not known.
type HoldingMark struct {
	Mint         string
	Symbol       string
	PriceUSD     *float64
	PoolDepthUSD *float64
	// The authorities: nil when not read, "" when there is none, else the
	// authority's address.
	MintAuthority   *string
	FreezeAuthority *string
}

// LineMark is a clause's state at the mark.
type LineMark struct {
	Number   int
	State    string
	Sentence string
}

// Marks are the values at the last review, or the current values.
type Marks struct {
	Holdings []HoldingMark
	Lines    []LineMark
	// Executed are the ids of proposals known to be executed.
	Executed []int64
	// Signers is the threshold as read when one signer alone can move the
	// treasury ("1 of 2"), else "".
	Signers string
}

// Wakes compares the current values with the last marks and returns the
// wake events, in Primary's order and then by mint. movePct is in percent
// (DefaultMovePct when zero or less). A value missing on either side is
// left out, never read as a change.
func Wakes(last, now Marks, movePct float64) []Wake {
	if movePct <= 0 {
		movePct = DefaultMovePct
	}
	var out []Wake
	prev := map[string]HoldingMark{}
	for _, h := range last.Holdings {
		prev[h.Mint] = h
	}
	for _, h := range now.Holdings {
		p, ok := prev[h.Mint]
		if !ok {
			continue
		}
		name := label(h.Symbol, h.Mint)
		mint := h.Mint
		if p.PriceUSD != nil && h.PriceUSD != nil && *p.PriceUSD > 0 {
			move := 100 * (*h.PriceUSD / *p.PriceUSD - 1)
			if math.Abs(move) > movePct {
				dir := "rose"
				if move < 0 {
					dir = "fell"
				}
				out = append(out, Wake{Kind: PriceMove, Mint: &mint, Sentence: fmt.Sprintf(
					"%s %s %s since the last closer look, from %s to %s, more than the %s move that starts one.",
					name, dir, reading.Value(math.Abs(move), "percent"), reading.Price(*p.PriceUSD), reading.Price(*h.PriceUSD), reading.Value(movePct, "percent"))})
			}
		}
		if p.PoolDepthUSD != nil && h.PoolDepthUSD != nil && *p.PoolDepthUSD > 0 &&
			*h.PoolDepthUSD < *p.PoolDepthUSD*(1-ThinFraction) {
			out = append(out, Wake{Kind: PoolThinned, Mint: &mint, Sentence: fmt.Sprintf(
				"What %s's pool holds fell from %s to %s since the last closer look, by more than a third.",
				name, reading.Money(*p.PoolDepthUSD), reading.Money(*h.PoolDepthUSD))})
		}
		for _, a := range []struct {
			what       string
			before, at *string
		}{{"create more of", p.MintAuthority, h.MintAuthority}, {"freeze", p.FreezeAuthority, h.FreezeAuthority}} {
			if a.before != nil && a.at != nil && *a.before != *a.at {
				out = append(out, Wake{Kind: AuthorityChanged, Mint: &mint, Sentence: fmt.Sprintf(
					"Who can %s %s changed since the last closer look, from %s to %s.", a.what, name, authority(*a.before), authority(*a.at))})
			}
		}
	}
	prevLine := map[int]string{}
	for _, l := range last.Lines {
		prevLine[l.Number] = l.State
	}
	for _, l := range now.Lines {
		if (l.State == "tripping" || l.State == "breached") && prevLine[l.Number] != "tripping" && prevLine[l.Number] != "breached" {
			state := "went outside its limit"
			if l.State == "breached" {
				state = "broke"
			}
			s := fmt.Sprintf("A rule %s since the last closer look.", state)
			if l.Sentence != "" {
				s = fmt.Sprintf("A rule %s since the last closer look: %s", state, l.Sentence)
			}
			out = append(out, Wake{Kind: ClauseTripping, Sentence: s})
		}
	}
	if now.Signers != "" && now.Signers != last.Signers {
		out = append(out, Wake{Kind: SignersBelow, Sentence: fmt.Sprintf(
			"%s signers must approve, so one signer alone can move the treasury, and Mandate has not looked into it yet.", now.Signers)})
	}
	for _, id := range now.Executed {
		if !slices.Contains(last.Executed, id) {
			out = append(out, Wake{Kind: ProposalExecuted, Sentence: "A change Mandate suggested was carried out since the last closer look."})
		}
	}
	slices.SortStableFunc(out, func(a, b Wake) int {
		if d := slices.Index(wakeOrder, a.Kind) - slices.Index(wakeOrder, b.Kind); d != 0 {
			return d
		}
		return strings.Compare(deref(a.Mint), deref(b.Mint))
	})
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func authority(a string) string {
	if a == "" {
		return "nobody"
	}
	return "someone"
}

// Primary is the wake a review names when several wait: the first in
// Wakes' order, or nil.
func Primary(ws []Wake) *Wake {
	if len(ws) == 0 {
		return nil
	}
	w := ws[0]
	return &w
}

// Gate is what stops a review from starting, read by the caller from the
// team's controls and the review table.
type Gate struct {
	// Stopped is the team's Stop everything, or the service's.
	Stopped bool
	// WatchPaused is the team's Pause Watch.
	WatchPaused bool
	// InFlight: a review is queued or running.
	InFlight bool
}

// Tick is the cadence's answer for one pass of the loop.
type Tick struct {
	Start   bool                `json:"start"`
	Trigger budgetsteps.Trigger `json:"trigger,omitempty"`
	Wake    *Wake               `json:"wake,omitempty"`
	// Due is when the next scheduled review comes due (zero when none has
	// run yet).
	Due time.Time `json:"due"`
	// DropWakes: the wakes waiting are dropped (the team is stopped or
	// paused), not kept for later.
	DropWakes bool   `json:"drop_wakes"`
	Reason    string `json:"reason"`
}

// Next decides whether a review starts now. lastStart is the start of the
// last review (nil when none has run); base is the usual interval.
func Next(lastStart *time.Time, now time.Time, step budgetsteps.Step, base time.Duration, wakes []Wake, g Gate) Tick {
	eff := budgetsteps.EffectsOf(step, base)
	t := Tick{}
	if lastStart != nil {
		t.Due = lastStart.UTC().Add(eff.Interval)
	}
	switch {
	case g.Stopped:
		t.DropWakes = true
		t.Reason = "Stop everything is on, so no closer look runs."
		return t
	case g.WatchPaused:
		t.DropWakes = true
		t.Reason = "Checks are paused, so no closer look runs."
		return t
	case !eff.Calls:
		t.Reason = budgetsteps.Sentence(step, budgetsteps.Limits{})
		return t
	case g.InFlight:
		t.Reason = "A closer look is already running; anything that changes meanwhile joins the next one."
		return t
	case len(wakes) > 0 && eff.Wakes:
		t.Start, t.Trigger, t.Wake = true, budgetsteps.Wake, Primary(wakes)
		t.Reason = t.Wake.Sentence
		return t
	case !eff.Scheduled:
		t.Reason = budgetsteps.Sentence(step, budgetsteps.Limits{})
		return t
	case lastStart == nil:
		t.Start, t.Trigger = true, budgetsteps.Boot
		t.Reason = "No closer look has run yet, so the first one starts."
		return t
	case !now.Before(t.Due):
		t.Start, t.Trigger = true, budgetsteps.Scheduled
		t.Reason = fmt.Sprintf("The next closer look came due at %s UTC.", reading.When(t.Due))
		return t
	}
	t.Reason = fmt.Sprintf("The next closer look is due at %s UTC.", reading.When(t.Due))
	return t
}
