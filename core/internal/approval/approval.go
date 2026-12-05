// Package approval asks before an investigation that would cost more than an
// amount the operator sets (F25). Code estimates the cost from recent
// investigations; above the amount, the investigation waits until someone
// approves or skips it. Skipping is recorded and the clause stays breached.
//
// Ported from the harness's core/internal/signoff/signoff.go (commit
// 6053522e, pick H31): Quote (line 245, the median of recent finished runs
// when enough exist, else the policy's estimate) and Decide (line 393) with
// its decisions. Changes: no database (the caller passes recent costs and the
// role caps); MinSamples is 3 instead of 5; with fewer rows the estimate is
// the sum of the role cost caps and the basis sentence says so; "reject" is
// worded Skip; Reopen, the board, labels and narration are cut.
package approval

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// MinSamples is how many finished investigations the median needs.
const MinSamples = 3

// Estimate is what one investigation is expected to cost.
type Estimate struct {
	USD     float64 `json:"usd"`
	MaxUSD  float64 `json:"max_usd"`
	Typical bool    `json:"typical"` // USD is the median of recent ones
	Samples int     `json:"samples"`
	// Basis is the sentence the page shows under the estimate.
	Basis string `json:"basis"`
}

// Quote estimates one investigation from recent finished investigations'
// costs (newest first or any order) and the cost caps of the four roles.
func Quote(recent []float64, roleCaps []float64) Estimate {
	caps := 0.0
	for _, c := range roleCaps {
		caps += c
	}
	costs := []float64{}
	for _, c := range recent {
		if c >= 0 {
			costs = append(costs, c)
		}
	}
	e := Estimate{Samples: len(costs)}
	if len(costs) >= MinSamples {
		slices.Sort(costs)
		n := len(costs)
		med := costs[n/2]
		if n%2 == 0 {
			med = (costs[n/2-1] + costs[n/2]) / 2
		}
		e.USD, e.MaxUSD, e.Typical = med, costs[n-1], true
		if caps > e.MaxUSD {
			e.MaxUSD = caps
		}
		e.Basis = fmt.Sprintf("Estimated from the middle cost of the last %d times the agent looked into a problem, %s. The most it cost was %s, and the agent's limits allow at most %s.",
			n, reading.Cost(med), reading.Cost(costs[n-1]), reading.Cost(caps))
		return e
	}
	e.USD, e.MaxUSD = caps, caps
	e.Basis = fmt.Sprintf("%s, fewer than %d, so the estimate is the most the agent's limits allow, %s.",
		times(len(costs)), MinSamples, reading.Cost(caps))
	return e
}

// Setting is the operator's switch and amount (settings row approval_usd).
type Setting struct {
	On  bool    `json:"on"`
	USD float64 `json:"usd"`
}

// Needs says whether an investigation must wait for approval, and why. With
// the switch on and the amount at zero, every investigation asks.
func Needs(e Estimate, s Setting) (bool, string) {
	switch {
	case !s.On:
		return false, "Approval before spending is off, so Mandate starts looking into it."
	case s.USD <= 0:
		return true, fmt.Sprintf("Looking into it is estimated at %s. Your approval amount is $0, so every look waits for you.", reading.Cost(e.USD))
	case e.USD > s.USD:
		return true, fmt.Sprintf("Looking into it is estimated at %s, above your approval amount of %s, so it waits for you.", reading.Cost(e.USD), reading.Cost(s.USD))
	}
	return false, fmt.Sprintf("Looking into it is estimated at %s, within your approval amount of %s, so it starts.", reading.Cost(e.USD), reading.Cost(s.USD))
}

// Decision is approve or skip.
type Decision string

// The decisions.
const (
	Approve Decision = "approve"
	Skip    Decision = "skip"
)

// Gate statuses, as stored in gate.status.
const (
	Open     = "open"
	Approved = "approved"
	Rejected = "rejected"
	Expired  = "expired"
)

// ErrBadDecision is a decision that is not approve or skip.
var ErrBadDecision = errors.New("the decision must be approve or skip")

// ErrNotOpen is a decision on a gate that is no longer waiting.
var ErrNotOpen = errors.New("this investigation is no longer waiting for a decision")

// Outcome is what a decision does to the gate.
type Outcome struct {
	Status   string    `json:"status"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Sentence string    `json:"sentence"`
}

// Decide applies one decision to an open gate.
func Decide(d Decision, gateStatus string, e Estimate, by string, now time.Time) (Outcome, error) {
	if d != Approve && d != Skip {
		return Outcome{}, ErrBadDecision
	}
	if gateStatus != Open {
		return Outcome{}, ErrNotOpen
	}
	if by == "" {
		by = "you"
	}
	o := Outcome{By: by, At: now.UTC()}
	who := by
	if who == "you" {
		who = "You"
	}
	if d == Approve {
		o.Status = Approved
		o.Sentence = fmt.Sprintf("%s approved the agent's look at an estimated %s.", who, reading.Cost(e.USD))
	} else {
		o.Status = Rejected
		o.Sentence = fmt.Sprintf("%s skipped the agent's look. The rule stays broken.", who)
	}
	return o, nil
}

// times: "The agent has looked into a problem only once".
func times(n int) string {
	switch n {
	case 0:
		return "The agent has not looked into a problem yet"
	case 1:
		return "The agent has looked into a problem only once"
	}
	return fmt.Sprintf("The agent has looked into a problem only %d times", n)
}
