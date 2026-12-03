// Package journal builds the sentence for each decision the agent or a
// person makes (F33): one function per decision kind, and the same string
// is shown on Decisions, on Activity and in the Telegram message, so the
// history cannot drift. The caller stores the Entry as a decision row; rows
// are never edited or removed.
//
// The pattern is ported from the meme desk's
// meme/core/internal/supervisor/journal.go (decisionLine.sentence, the
// Journal interface in iface.go:132; harness commit 6053522e, pick H38): one
// row per decision, each a sentence built by code from the row, never
// summarised by a model. Changes: no database (Postgres writes, Claim and
// the advisory lock stay with the store), and the meme desk's roles and
// trade actions are replaced by Mandate's nine decision kinds.
package journal

import (
	"fmt"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// Kind is a decision kind, as stored in decision.kind.
type Kind string

// The decision kinds.
const (
	Investigated  Kind = "investigated"
	Proposed      Kind = "proposed"
	Declined      Kind = "declined"
	Escalated     Kind = "escalated"
	Held          Kind = "held"
	WaitedForYou  Kind = "waited_for_you"
	Skipped       Kind = "skipped"
	NotFiled      Kind = "not_filed"
	ApprovedSpend Kind = "approved_spend"
)

// Kinds lists every kind in display order.
var Kinds = []Kind{Investigated, Proposed, Declined, Escalated, Held, WaitedForYou, Skipped, NotFiled, ApprovedSpend}

// Entry is one decision row to store.
type Entry struct {
	Kind       Kind           `json:"kind"`
	Sentence   string         `json:"sentence"`
	Detail     map[string]any `json:"detail"`
	RunID      int64          `json:"run_id,omitempty"`
	ProposalID int64          `json:"proposal_id,omitempty"`
}

// Ref names the investigation and the rule a decision is about. Sentences
// name the rule by Name, never by its number or the run's id; RunID and
// Line go to the row and its detail.
type Ref struct {
	RunID int64
	// Line is the rule's position in the policy, kept in the detail.
	Line int
	// Name is the rule's name ("No token too big", reading.RuleName of
	// the line's metric). Empty or unknown reads as "this rule".
	Name string
}

// rule is the rule as a sentence names it: "No token too big" in double
// quotes, or "this rule".
func (r Ref) rule() string {
	n := strings.TrimSpace(r.Name)
	if n == "" || n == reading.RuleName("") {
		return "this rule"
	}
	return `"` + n + `"`
}

func who(by string) string {
	switch strings.ToLower(strings.TrimSpace(by)) {
	case "", "you", "operator", "console":
		return "You"
	}
	return by
}

func reason(r string) string {
	r = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(r), "."))
	if r == "" {
		return ""
	}
	return strings.ToLower(r[:1]) + r[1:]
}

func entry(k Kind, ref Ref, s string, d map[string]any) Entry {
	if d == nil {
		d = map[string]any{}
	}
	d["line"] = ref.Line
	return Entry{Kind: k, Sentence: s, Detail: d, RunID: ref.RunID}
}

// InvestigatedOf: "The agent looked into "No token too big" at an AI cost
// of $0.84. It chose a fix."
func InvestigatedOf(ref Ref, costUSD float64, decision string) Entry {
	s := fmt.Sprintf("The agent looked into %s at an AI cost of %s.", ref.rule(), reading.Cost(costUSD))
	switch decision {
	case "":
	case "propose":
		s += " It chose a fix."
	case "decline":
		s += " It decided to propose nothing."
	case "escalate":
		s += " It asked the signers to decide."
	default:
		s += fmt.Sprintf(" Its note decides to %s.", decision)
	}
	return entry(Investigated, ref, s, map[string]any{"cost_usd": costUSD, "decision": decision})
}

// ProposedOf: "The agent proposed a fix for "No token too big": sell
// 124,000 ORBT for USDC. It waits for the signers." The plan label and the
// proposal id stay in the row, not in the sentence.
func ProposedOf(ref Ref, proposalID int64, planLabel, sellAmount, sellSymbol, buySymbol string) Entry {
	s := fmt.Sprintf("The agent proposed a fix for %s: sell %s %s for %s. It waits for the signers to approve or reject it in Squads. The agent can never sign or move money.",
		ref.rule(), sellAmount, sellSymbol, buySymbol)
	e := entry(Proposed, ref, s, map[string]any{"plan": planLabel, "sell": sellAmount + " " + sellSymbol, "buy": buySymbol})
	e.ProposalID = proposalID
	return e
}

// DeclinedOf: "The agent looked into "No token too big" and decided to
// propose nothing: the pool is too thin to sell into. Nothing was proposed."
func DeclinedOf(ref Ref, why string) Entry {
	s := fmt.Sprintf("The agent looked into %s and decided to propose nothing", ref.rule())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	s += ". Nothing was proposed."
	return entry(Declined, ref, s, map[string]any{"reason": why})
}

// EscalatedOf: "The agent looked into "No token too big" and asked the
// signers to decide, without a fix: <why>."
func EscalatedOf(ref Ref, why string) Entry {
	s := fmt.Sprintf("The agent looked into %s and asked the signers to decide, without a fix", ref.rule())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	return entry(Escalated, ref, s+".", map[string]any{"reason": why})
}

// HeldOf: "The agent stopped looking into "No token too big": its note had
// 1 figure it could not source. Nothing was proposed."
func HeldOf(ref Ref, unsourced []string) Entry {
	n := len(unsourced)
	word := "figures"
	if n == 1 {
		word = "figure"
	}
	s := fmt.Sprintf("The agent stopped looking into %s: its note had %d %s it could not source. Nothing was proposed.", ref.rule(), n, word)
	return entry(Held, ref, s, map[string]any{"unsourced": unsourced})
}

// WaitedForYouOf: "Looking into "No token too big" waits for you: it is
// estimated at $1.20, above your approval amount of $1.00."
func WaitedForYouOf(ref Ref, estimateUSD, limitUSD float64) Entry {
	var s string
	if limitUSD <= 0 {
		s = fmt.Sprintf("Looking into %s waits for you: it is estimated at %s, and you approve every look first.", ref.rule(), reading.Cost(estimateUSD))
	} else {
		s = fmt.Sprintf("Looking into %s waits for you: it is estimated at %s, above your approval amount of %s.", ref.rule(), reading.Cost(estimateUSD), reading.Cost(limitUSD))
	}
	return entry(WaitedForYou, ref, s, map[string]any{"estimate_usd": estimateUSD, "limit_usd": limitUSD})
}

// SkippedOf: "You skipped looking into "No token too big". The rule stays
// broken."
func SkippedOf(ref Ref, by string) Entry {
	s := fmt.Sprintf("%s skipped looking into %s. The rule stays broken.", who(by), ref.rule())
	return entry(Skipped, ref, s, map[string]any{"by": who(by)})
}

// NotFiledOf: "The fix for "No token too big" was not proposed: no agent
// key is set. Nothing was signed or moved."
func NotFiledOf(ref Ref, proposalID int64, why string) Entry {
	s := fmt.Sprintf("The fix for %s was not proposed", ref.rule())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	s += ". Nothing was signed or moved."
	e := entry(NotFiled, ref, s, map[string]any{"reason": why})
	e.ProposalID = proposalID
	return e
}

// ApprovedSpendOf: "You approved looking into "No token too big" at an
// estimated $1.20."
func ApprovedSpendOf(ref Ref, estimateUSD float64, by string) Entry {
	s := fmt.Sprintf("%s approved looking into %s at an estimated %s.", who(by), ref.rule(), reading.Cost(estimateUSD))
	return entry(ApprovedSpend, ref, s, map[string]any{"estimate_usd": estimateUSD, "by": who(by)})
}
