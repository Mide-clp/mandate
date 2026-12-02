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

// Ref names the investigation and the clause a decision is about.
type Ref struct {
	RunID int64
	// Line is the clause number shown as §2.
	Line int
}

func (r Ref) clause() string { return fmt.Sprintf("§%d", r.Line) }
func (r Ref) run() string    { return fmt.Sprintf("investigation %d", r.RunID) }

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

// InvestigatedOf: "The agent investigated §2 in investigation 27 at a cost of
// $0.84. The memo decides to propose."
func InvestigatedOf(ref Ref, costUSD float64, decision string) Entry {
	s := fmt.Sprintf("The agent investigated %s in %s at a cost of %s.", ref.clause(), ref.run(), reading.Cost(costUSD))
	if decision != "" {
		s += fmt.Sprintf(" The memo decides to %s.", decision)
	}
	return entry(Investigated, ref, s, map[string]any{"cost_usd": costUSD, "decision": decision})
}

// ProposedOf: "The agent proposed plan B for §2 in proposal 12: sell 124,000
// ORBT for USDC. It waits for the signers."
func ProposedOf(ref Ref, proposalID int64, planLabel, sellAmount, sellSymbol, buySymbol string) Entry {
	s := fmt.Sprintf("The agent proposed plan %s for %s in proposal %d: sell %s %s for %s. It waits for the signers; the agent cannot approve or execute it.",
		planLabel, ref.clause(), proposalID, sellAmount, sellSymbol, buySymbol)
	e := entry(Proposed, ref, s, map[string]any{"plan": planLabel, "sell": sellAmount + " " + sellSymbol, "buy": buySymbol})
	e.ProposalID = proposalID
	return e
}

// DeclinedOf: "The agent declined to act on §2 in investigation 26: the pool
// is too thin to sell into. Nothing was signed or sent."
func DeclinedOf(ref Ref, why string) Entry {
	s := fmt.Sprintf("The agent declined to act on %s in %s", ref.clause(), ref.run())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	s += ". Nothing was signed or sent."
	return entry(Declined, ref, s, map[string]any{"reason": why})
}

// EscalatedOf: "The agent escalated §2 to the signers without a plan in
// investigation 28: <why>."
func EscalatedOf(ref Ref, why string) Entry {
	s := fmt.Sprintf("The agent escalated %s to the signers without a plan in %s", ref.clause(), ref.run())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	return entry(Escalated, ref, s+".", map[string]any{"reason": why})
}

// HeldOf: "Investigation 25 on §2 was held: the memo had 1 number with no
// source. Nothing was proposed."
func HeldOf(ref Ref, unsourced []string) Entry {
	n := len(unsourced)
	word := "numbers"
	if n == 1 {
		word = "number"
	}
	s := fmt.Sprintf("Investigation %d on %s was held: the memo had %d %s with no source. Nothing was proposed.", ref.RunID, ref.clause(), n, word)
	return entry(Held, ref, s, map[string]any{"unsourced": unsourced})
}

// WaitedForYouOf: "Investigation 28 on §2 waits for you: it is estimated at
// $1.20, above your approval amount of $1.00."
func WaitedForYouOf(ref Ref, estimateUSD, limitUSD float64) Entry {
	var s string
	if limitUSD <= 0 {
		s = fmt.Sprintf("Investigation %d on %s waits for you: it is estimated at %s, and every investigation asks first.", ref.RunID, ref.clause(), reading.Cost(estimateUSD))
	} else {
		s = fmt.Sprintf("Investigation %d on %s waits for you: it is estimated at %s, above your approval amount of %s.", ref.RunID, ref.clause(), reading.Cost(estimateUSD), reading.Cost(limitUSD))
	}
	return entry(WaitedForYou, ref, s, map[string]any{"estimate_usd": estimateUSD, "limit_usd": limitUSD})
}

// SkippedOf: "You skipped investigation 28 on §2. The clause stays breached."
func SkippedOf(ref Ref, by string) Entry {
	s := fmt.Sprintf("%s skipped %s on %s. The clause stays breached.", who(by), ref.run(), ref.clause())
	return entry(Skipped, ref, s, map[string]any{"by": who(by)})
}

// NotFiledOf: "Proposal 13 for §2 was not filed: no agent key is set.
// Nothing was signed or sent."
func NotFiledOf(ref Ref, proposalID int64, why string) Entry {
	s := fmt.Sprintf("Proposal %d for %s was not filed", proposalID, ref.clause())
	if r := reason(why); r != "" {
		s += ": " + r
	}
	s += ". Nothing was signed or sent."
	e := entry(NotFiled, ref, s, map[string]any{"reason": why})
	e.ProposalID = proposalID
	return e
}

// ApprovedSpendOf: "You approved investigation 28 on §2 at an estimated
// $1.20."
func ApprovedSpendOf(ref Ref, estimateUSD float64, by string) Entry {
	s := fmt.Sprintf("%s approved %s on %s at an estimated %s.", who(by), ref.run(), ref.clause(), reading.Cost(estimateUSD))
	return entry(ApprovedSpend, ref, s, map[string]any{"estimate_usd": estimateUSD, "by": who(by)})
}
