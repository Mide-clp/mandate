package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mide-clp/mandate/internal/memo"
)

// Item is one instruction in the reviewer's reply. A note writes stored
// numbers as {fact:id} tokens.
type Item struct {
	Mint        string      `json:"mint"`
	Instruction Instruction `json:"instruction"`
	Note        string      `json:"note"`
	FactIDs     []int64     `json:"fact_ids"`
}

// Reply is the reviewer's answer.
type Reply struct {
	Items   []Item         `json:"items"`
	Signers *SignersAnswer `json:"signers,omitempty"`
}

// Refusal is one item, or one holding, that code refused.
type Refusal struct {
	Mint   string `json:"mint"`
	Reason string `json:"reason"`
}

// Unsourced is a number in a note with no stored fact behind it.
type Unsourced struct {
	Text string `json:"text"`
	Mint string `json:"mint"`
}

// NumberCheck is the number check over every note.
type NumberCheck struct {
	OK        bool        `json:"ok"`
	Checked   int         `json:"checked"`
	Unsourced []Unsourced `json:"unsourced"`
}

// Checked is one reply item with the holding's symbol and why it was
// refused ("" when accepted).
type Checked struct {
	Item
	Symbol  string `json:"symbol"`
	Refused string `json:"refused"`
}

// Statuses a validated review ends in.
const (
	StatusDone = "done"
	StatusHeld = "held"
)

// Result is the validated reply.
type Result struct {
	// Status is done when every holding has one accepted instruction and
	// every number is sourced; otherwise held.
	Status      string      `json:"status"`
	Items       []Checked   `json:"items"`
	Refused     []Refusal   `json:"refused"`
	NumberCheck NumberCheck `json:"number_check"`
	Summary     string      `json:"summary"`
	// Signers is the accepted answer on the signers (nil when the digest
	// asked none or it was refused).
	Signers *SignersAnswer `json:"signers,omitempty"`
}

// Validate checks a reply against the digest it answered. It refuses an
// instruction outside the closed set, one the spending step leaves out, a
// mint not in the vault, a second instruction for the same mint, a cited
// fact that is not in the digest, and a holding with no instruction; and it
// runs the memo number check on each note. Any refusal or unsourced number
// holds the review.
func Validate(r Reply, d Digest) Result {
	res := Result{Items: []Checked{}, Refused: []Refusal{}, NumberCheck: NumberCheck{Unsourced: []Unsourced{}}}
	symbols := map[string]string{}
	for _, h := range d.Holdings {
		symbols[h.Mint] = h.Symbol
	}
	facts := d.Facts()
	known := d.Known()
	seen := map[string]bool{}
	for i, it := range r.Items {
		it.Mint = strings.TrimSpace(it.Mint)
		it.Instruction = Instruction(strings.TrimSpace(string(it.Instruction)))
		c := Checked{Item: it, Symbol: symbols[it.Mint]}
		_, inVault := symbols[it.Mint]
		switch {
		case !it.Instruction.Known():
			c.Refused = fmt.Sprintf("The instruction %q is not one of nothing, watch, look_closer, propose or escalate.", string(it.Instruction))
		case !slices.Contains(d.Allowed, it.Instruction):
			c.Refused = fmt.Sprintf("The instruction %s is not allowed at the %s spending step.", it.Instruction, d.Step)
		case !inVault:
			c.Refused = fmt.Sprintf("The mint %s is not a holding in the vault.", short(it.Mint))
		case seen[it.Mint]:
			c.Refused = fmt.Sprintf("%s already has an instruction in this reply.", label(c.Symbol, it.Mint))
		}
		if c.Refused == "" {
			for _, id := range it.FactIDs {
				if _, ok := facts[id]; !ok {
					c.Refused = fmt.Sprintf("The note cites fact %d, which is not in the digest.", id)
					break
				}
			}
		}
		if inVault {
			seen[it.Mint] = true
		}
		chk := memo.CheckNumbers([]memo.Paragraph{{N: i + 1, Text: it.Note, FactIDs: it.FactIDs}}, facts, known)
		res.NumberCheck.Checked += chk.Checked
		for _, u := range chk.Unsourced {
			res.NumberCheck.Unsourced = append(res.NumberCheck.Unsourced, Unsourced{Text: u.Text, Mint: it.Mint})
		}
		if c.Refused != "" {
			res.Refused = append(res.Refused, Refusal{Mint: it.Mint, Reason: c.Refused})
		}
		res.Items = append(res.Items, c)
	}
	for _, h := range d.Holdings {
		if !seen[h.Mint] {
			res.Refused = append(res.Refused, Refusal{Mint: h.Mint, Reason: fmt.Sprintf("The reply gave no instruction for %s.", label(h.Symbol, h.Mint))})
		}
	}
	why, chk := checkSigners(r.Signers, d, facts, known)
	res.NumberCheck.Checked += chk.Checked
	for _, u := range chk.Unsourced {
		res.NumberCheck.Unsourced = append(res.NumberCheck.Unsourced, Unsourced{Text: u.Text, Mint: "signers"})
	}
	if why != "" {
		res.Refused = append(res.Refused, Refusal{Mint: "signers", Reason: why})
	} else if d.Team != nil && d.Team.BelowStandard && r.Signers != nil && chk.OK {
		a := *r.Signers
		a.Why = strings.TrimSpace(a.Why)
		res.Signers = &a
	}
	res.NumberCheck.OK = len(res.NumberCheck.Unsourced) == 0
	res.Status = StatusDone
	if len(res.Refused) > 0 || !res.NumberCheck.OK {
		res.Status = StatusHeld
	}
	res.Summary = Summary(res)
	return res
}

func short(mint string) string {
	if len(mint) > 12 {
		return mint[:4] + "…" + mint[len(mint)-4:]
	}
	if mint == "" {
		return "(empty)"
	}
	return mint
}

func label(symbol, mint string) string {
	if symbol != "" {
		return symbol
	}
	return short(mint)
}

// phrase is how the summary counts each instruction, most pressing first.
var phrase = []struct {
	i Instruction
	w string
}{
	{Propose, "to propose a change"},
	{Escalate, "to escalate"},
	{LookCloser, "to look closer"},
	{Watch, "to watch"},
	{Nothing, "nothing to do"},
}

// Summary is the review's sentence, written by code: "Reviewed 4 holdings:
// 1 to look closer, 3 nothing to do." or, when held, the reason it was held.
func Summary(r Result) string {
	if r.Status == StatusHeld {
		var parts []string
		if n := len(r.Refused); n > 0 {
			parts = append(parts, count(n, "suggestion was", "suggestions were")+" refused")
		}
		if n := len(r.NumberCheck.Unsourced); n > 0 {
			parts = append(parts, count(n, "number has", "numbers have")+" no source")
		}
		return "The closer look is held back: " + strings.Join(parts, " and ") + "."
	}
	n := map[Instruction]int{}
	total := 0
	for _, c := range r.Items {
		if c.Refused == "" {
			n[c.Instruction]++
			total++
		}
	}
	if total == 0 {
		if r.Signers != nil {
			return "Looked closer at the signers. " + SignersWords(r.Signers.Decision)
		}
		return "Looked closer at no tokens."
	}
	var parts []string
	for _, p := range phrase {
		if n[p.i] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[p.i], p.w))
		}
	}
	out := fmt.Sprintf("Looked closer at %s: %s.", count(total, "token", "tokens"), strings.Join(parts, ", "))
	if r.Signers != nil {
		out += " " + SignersWords(r.Signers.Decision)
	}
	return out
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
