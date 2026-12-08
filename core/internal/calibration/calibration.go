// Package calibration asks the agent again about past breaches whose
// outcome is known. A case freezes the facts as they stood at the
// breach, with what happened next hidden; the agent's choice passes when the
// result of the action it chose is at least the median of the other
// actions' results.
//
// The actions are propose, decline and escalate.
package calibration

import (
	"fmt"
	"slices"
)

// Action is a memo decision.
type Action string

// The actions.
const (
	Propose  Action = "propose"
	Decline  Action = "decline"
	Escalate Action = "escalate"
)

// Valid reports whether a is one of the three.
func (a Action) Valid() bool { return a == Propose || a == Decline || a == Escalate }

// Scoring names the pass rule on a run.
const Scoring = "chosen action at least the median of the other actions' results"

// Outcome is eval_case.outcomes: the result of each action the case can be
// answered with (for example the clause's gap to its limit 7 days later,
// higher is better), hidden from the agent.
type Outcome struct {
	Results map[Action]float64 `json:"results"`
}

// Verdict is one reply scored against its case.
type Verdict struct {
	Action Action  `json:"action"`
	Result float64 `json:"result"`
	Median float64 `json:"median"`
	Passed bool    `json:"passed"`
	Reason string  `json:"reason,omitempty"` // why it could not be scored
}

// Score scores one chosen action against a case outcome.
func Score(out Outcome, a Action) Verdict {
	if !a.Valid() {
		return Verdict{Action: a, Reason: fmt.Sprintf("%q is not one of propose, decline or escalate", a)}
	}
	res, ok := out.Results[a]
	if !ok {
		return Verdict{Action: a, Reason: fmt.Sprintf("the outcome has no result for %s", a)}
	}
	var others []float64
	for k, v := range out.Results {
		if k != a {
			others = append(others, v)
		}
	}
	if len(others) == 0 {
		return Verdict{Action: a, Result: res, Reason: "the outcome has no alternative"}
	}
	med := median(others)
	return Verdict{Action: a, Result: res, Median: med, Passed: res >= med}
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
