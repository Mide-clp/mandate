// Package messages decides when a team gets an in-app message (F31): a
// message is written when a state changes, not while it lasts, and its words
// are the same sentence Decisions shows. Telegram is dropped (3 Dec 2026).
//
// Ported from the harness's core/internal/alerts (commit 6053522e, pick
// H20). decide.go keeps Decide and its small types from rules.go (Decide at
// line 85, Observation, State, Fire, StateKey, Quiet); the operator's rule
// table, the edge rules and the price, liquidity, score, thesis and
// position kinds are replaced by three rule kinds fixed in code. The state
// lives in message_state (key, state, fired_at). The harness's notify.go
// sender is not ported; message.go builds the in-app row instead.
package messages

import (
	"slices"
	"time"
)

// Kind is one of the three fixed rules.
type Kind string

// The rules.
const (
	// ClauseState fires when a clause becomes breached.
	ClauseState Kind = "clause_state"
	// ProposalState fires when a proposal waits for the signers or is
	// decided.
	ProposalState Kind = "proposal_state"
	// Investigation fires when an investigation waits for you, or ends
	// proposed, held, declined or escalated.
	Investigation Kind = "investigation"
)

// Rule is one fixed rule and its cooldown: after a message, the same key
// does not send again within the cooldown even if its state changes.
type Rule struct {
	Kind     Kind
	Cooldown time.Duration
}

// Rules are the three rules.
var Rules = map[Kind]Rule{
	ClauseState:   {Kind: ClauseState, Cooldown: time.Hour},
	ProposalState: {Kind: ProposalState},
	Investigation: {Kind: Investigation},
}

// loud lists the states that send, per rule; every other state is quiet.
var loud = map[Kind][]string{
	ClauseState:   {"breached"},
	ProposalState: {"filed", "approved", "rejected", "executed", "expired", "cancelled", "failed", "not_filed"},
	Investigation: {"waiting", "proposed", "held", "declined", "escalated"},
}

// Observation is the current state of one thing a rule watches.
type Observation struct {
	Kind Kind
	// Ref is what it is about: "line:runway", "proposal:12", "run:27".
	Ref   string
	State string
	// Text is the message body: the Activity sentence.
	Text string
}

// State is one message_state row.
type State struct {
	LastState   string
	LastFiredAt *time.Time
}

// Fire is what Decide decided.
type Fire struct {
	Obs       Observation
	StateKey  string
	DedupeKey string
	NewState  string
	// ShouldFire: send a message now.
	ShouldFire bool
	// StateChange: write NewState to message_state (whether or not it
	// fires), so a state that clears and returns can fire again.
	StateChange bool
}

// StateKey is the message_state key: "clause_state:line:runway".
func StateKey(k Kind, ref string) string { return string(k) + ":" + ref }

// Quiet states do not send.
func Quiet(k Kind, state string) bool { return state == "" || !slices.Contains(loud[k], state) }

// Decide applies the edge trigger and the cooldown: an observation fires
// only when its state differs from the last recorded one, is not quiet, and
// the cooldown since the last message has passed. The state is recorded
// either way.
func Decide(rule Rule, obs Observation, prev *State, now time.Time) Fire {
	f := Fire{Obs: obs, StateKey: StateKey(rule.Kind, obs.Ref), NewState: obs.State}
	f.DedupeKey = f.StateKey + ":" + obs.State
	last := ""
	if prev != nil {
		last = prev.LastState
	}
	f.StateChange = last != obs.State
	if !f.StateChange || Quiet(rule.Kind, obs.State) {
		return f
	}
	if prev != nil && prev.LastFiredAt != nil && rule.Cooldown > 0 && now.Sub(*prev.LastFiredAt) < rule.Cooldown {
		return f
	}
	f.ShouldFire = true
	return f
}

// Apply is the state to store after a Fire: the new state, and the fire
// time when it fired.
func Apply(prev *State, f Fire, now time.Time) State {
	s := State{}
	if prev != nil {
		s = *prev
	}
	if f.StateChange {
		s.LastState = f.NewState
	}
	if f.ShouldFire {
		t := now
		s.LastFiredAt = &t
	}
	return s
}
