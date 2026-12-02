// Package calibration asks the agent again about past breaches whose
// outcome is known (F34). A case freezes the facts as they stood at the
// breach, with what happened next hidden; the agent's choice passes when the
// result of the action it chose is at least the median of the other
// actions' results.
//
// Ported from the meme desk's meme/core/internal/evalcases/score.go (commit
// 6053522e, pick H39): Outcome, Verdict, the Scoring constant, Score (line
// 70) and median. Changes: the actions are propose, decline and escalate;
// the head trader's directives, the implied silence rule (C12) and the
// synthetic Allowed cases are cut; the reply is read from its decision.
// build.go is not taken; Freeze is the new case builder's core: it keeps
// only facts fetched before the moment.
package calibration

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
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

// ParseReply reads the action from a reply: {"decision": "..."} as a memo
// writes it, or {"action": "..."}.
func ParseReply(raw json.RawMessage) (Action, bool) {
	var r struct {
		Decision Action `json:"decision"`
		Action   Action `json:"action"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return "", false
	}
	if r.Decision.Valid() {
		return r.Decision, true
	}
	if r.Action.Valid() {
		return r.Action, true
	}
	return "", false
}

// ScoreReply parses a reply and scores it.
func ScoreReply(out Outcome, raw json.RawMessage) Verdict {
	a, ok := ParseReply(raw)
	if !ok {
		return Verdict{Reason: "the reply has no decision"}
	}
	return Score(out, a)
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

// FactRef is a fact with the time it was fetched.
type FactRef struct {
	ID        int64
	FetchedAt time.Time
}

// Freeze keeps the ids of the facts fetched strictly before the moment, in
// id order, so a case never sees what came after.
func Freeze(facts []FactRef, moment time.Time) []int64 {
	out := []int64{}
	for _, f := range facts {
		if f.FetchedAt.Before(moment) {
			out = append(out, f.ID)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Case is one eval_case row.
type Case struct {
	BreachID int64     `json:"breach_id"`
	Moment   time.Time `json:"moment"`
	FactIDs  []int64   `json:"fact_ids"`
	Outcomes Outcome   `json:"outcomes"`
}

// NewCase freezes a breach at a moment.
func NewCase(breachID int64, moment time.Time, facts []FactRef, out Outcome) Case {
	return Case{BreachID: breachID, Moment: moment.UTC(), FactIDs: Freeze(facts, moment), Outcomes: out}
}

// Tally counts passed of total, with the sentence the Track record page
// shows (always with the count beside the rate).
func Tally(vs []Verdict) (passed, total int, sentence string) {
	for _, v := range vs {
		total++
		if v.Passed {
			passed++
		}
	}
	if total == 0 {
		return 0, 0, "No case has been run yet."
	}
	word := "cases"
	if total == 1 {
		word = "case"
	}
	return passed, total, fmt.Sprintf("Passed %d of %d %s.", passed, total, word)
}
