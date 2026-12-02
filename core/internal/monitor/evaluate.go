// Package monitor applies a clause's rule to one reading and returns the
// state the clause should now be stored with. No AI runs here, and the
// package performs no writes: the caller persists what Evaluate returns.
//
// A Go rewrite of evaluate_predicate in the harness's
// worker/worker/thesis/monitor.py (lines 521 to 716, commit 6053522e, pick
// H9). The three rules are kept:
//
//  1. Absence of data is not evidence. No reading makes the clause
//     unevaluable ("Could not check"); the count, the first trip and the
//     last counted time do not change (monitor.py 626-630).
//  2. A reading back inside the limit resets the clause to holding with a
//     count of zero (659-665).
//  3. A reading outside the limit counts at most once per window and
//     breaches only when trip_count >= required and the hours since the
//     first trip >= min_hours (669, 680).
//
// Changes: the window is the check interval (aligned UTC buckets of that
// length) instead of one UTC day, because a treasury check runs hourly;
// reading.Breaches replaces compare; the sentence comes from reading.Build
// instead of build_how_met; soft predicates are gone.
package monitor

import (
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Clause states, as stored in policy_line.state.
const (
	Holding     = "holding"
	Tripping    = "tripping"
	Breached    = "breached"
	Unevaluable = "unevaluable"
)

// Event kinds, as stored in line_event.kind.
const (
	EvTripped     = "tripped"
	EvReset       = "reset"
	EvBreached    = "breached"
	EvRecovered   = "recovered"
	EvUnevaluable = "unevaluable"
)

// Rule is the part of a clause the monitor reads.
type Rule struct {
	Metric    string
	Op        string // the rule that must hold: lt, lte, gt, gte, eq
	Threshold float64
	Unit      string // defaults to the metric's
	// Required is consecutive_checks (at least 1).
	Required int
	MinHours float64
}

// State is the clause's live state.
type State struct {
	State         string     `json:"state"`
	TripCount     int        `json:"trip_count"`
	FirstTripAt   *time.Time `json:"first_trip_at"`
	LastCountedAt *time.Time `json:"last_counted_at"`
}

// Observation is one reading: a value, or the reason there is none.
type Observation struct {
	Value   *float64
	Reason  string
	Subject string // the holding it is about, for the sentence
	FactIDs []int64
}

// Event is one line_event row to append.
type Event struct {
	Kind   string         `json:"kind"`
	Detail map[string]any `json:"detail"`
}

// Result is the full trace of one evaluation.
type Result struct {
	State State `json:"state"`
	// Compared is false when the reading could not be compared.
	Compared bool `json:"compared"`
	// Breach is the comparison's answer: the value is outside the limit.
	Breach bool `json:"breach"`
	// Counted is true when this reading added to the count.
	Counted bool    `json:"counted"`
	Events  []Event `json:"events"`
	// Sentence is reading.Build's line for this reading.
	Sentence string `json:"sentence"`
	// Reason is why it could not be checked, or why a tripping clause is
	// not yet breached ("2 of 3 checks").
	Reason          string  `json:"reason"`
	HoursSinceFirst float64 `json:"hours_since_first_trip"`
}

// DefaultWindow is used when the caller passes a window of zero or less: one
// UTC day, the harness's window.
const DefaultWindow = 24 * time.Hour

// SameWindow says whether two times fall in the same window: aligned UTC
// buckets of the window's length (the hour 10:00 to 10:59 for a one hour
// window), as _same_utc_day was for a day.
func SameWindow(a, b time.Time, window time.Duration) bool {
	if window <= 0 {
		window = DefaultWindow
	}
	return a.UTC().Truncate(window).Equal(b.UTC().Truncate(window))
}

func wasBreached(rule Rule, prev State) bool {
	if prev.State == Breached {
		return true
	}
	// A data gap inside a breach leaves the count at or past the need; the
	// breach did not end, so returning to it is not a new breach.
	return prev.State == Unevaluable && prev.TripCount >= rule.Required
}

// Evaluate applies the rule to one observation.
func Evaluate(rule Rule, prev State, obs Observation, now time.Time, window time.Duration) Result {
	if rule.Required < 1 {
		rule.Required = 1
	}
	if prev.State == "" {
		prev.State = Holding
	}
	now = now.UTC()
	res := Result{State: prev, Events: []Event{}}
	build := func(counted bool) string {
		return reading.Build(reading.Input{Metric: rule.Metric, Op: rule.Op, Threshold: rule.Threshold, Unit: rule.Unit,
			State: res.State.State, Value: obs.Value, Subject: obs.Subject, Reason: res.Reason,
			TripCount: res.State.TripCount, Needed: rule.Required, FirstTripAt: res.State.FirstTripAt, CheckedAt: &now,
			NotCounted: res.Breach && !counted}).Words.Line
	}
	unevaluable := func(reason string) Result {
		res.State.State = Unevaluable
		res.Reason = reason
		if prev.State != Unevaluable {
			res.Events = append(res.Events, Event{Kind: EvUnevaluable, Detail: map[string]any{"reason": reason}})
		}
		saved := obs.Value
		obs.Value = nil
		res.Sentence = build(false)
		obs.Value = saved
		return res
	}

	// Rule 1: no reading means unevaluable. Never a breach, never a reset.
	if obs.Value == nil {
		reason := obs.Reason
		if reason == "" {
			reason = "the measure returned no value"
		}
		return unevaluable(reason)
	}
	breach, ok := reading.Breaches(rule.Op, *obs.Value, rule.Threshold)
	if !ok {
		return unevaluable("the clause's rule \"" + rule.Op + "\" is not one the monitor knows")
	}
	res.Compared, res.Breach = true, breach
	detail := map[string]any{"value": *obs.Value, "threshold": rule.Threshold, "op": rule.Op}

	// Rule 2: a reading inside the limit resets the count outright.
	if !breach {
		res.State = State{State: Holding, TripCount: 0, FirstTripAt: nil, LastCountedAt: prev.LastCountedAt}
		switch {
		case wasBreached(rule, prev):
			res.Events = append(res.Events, Event{Kind: EvRecovered, Detail: detail})
		case prev.State == Tripping || prev.TripCount > 0:
			res.Events = append(res.Events, Event{Kind: EvReset, Detail: detail})
		}
		res.Sentence = build(false)
		return res
	}

	// Rule 3: count it, at most once per window.
	counted := prev.LastCountedAt == nil || !SameWindow(*prev.LastCountedAt, now, window)
	if counted {
		res.State.TripCount = prev.TripCount + 1
		res.State.LastCountedAt = &now
		if res.State.FirstTripAt == nil {
			res.State.FirstTripAt = &now
		}
		if prev.TripCount == 0 {
			res.Events = append(res.Events, Event{Kind: EvTripped, Detail: detail})
		}
	}
	res.Counted = counted
	res.State.State = Tripping
	if res.State.FirstTripAt != nil {
		res.HoursSinceFirst = now.Sub(*res.State.FirstTripAt).Hours()
	}
	if res.State.TripCount >= rule.Required && res.HoursSinceFirst >= rule.MinHours {
		res.State.State = Breached
		if !wasBreached(rule, prev) {
			d := map[string]any{"trip_count": res.State.TripCount, "first_trip_at": res.State.FirstTripAt}
			for k, v := range detail {
				d[k] = v
			}
			res.Events = append(res.Events, Event{Kind: EvBreached, Detail: d})
		}
	} else {
		res.Reason = notYet(rule, res)
	}
	res.Sentence = build(counted)
	return res
}

// notYet says why a tripping clause has not breached: "2 of 3 checks; 1.0
// of 4 hours".
func notYet(rule Rule, r Result) string {
	s := ""
	if r.State.TripCount < rule.Required {
		s = itoa(r.State.TripCount) + " of " + itoa(rule.Required) + " checks"
	}
	if r.HoursSinceFirst < rule.MinHours {
		if s != "" {
			s += "; "
		}
		s += reading.Value(r.HoursSinceFirst, "hours") + " of " + reading.Value(rule.MinHours, "hours")
	}
	return s
}

func itoa(n int) string { return reading.Display(float64(n), "count") }
