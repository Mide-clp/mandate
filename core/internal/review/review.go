// Package review is the standing vault review: code builds a digest
// of stored facts, one AI call gives one instruction per holding from a
// closed set, and code checks the reply before anything is kept. It also
// decides when a review is due (the cadence and the wake events) and writes
// the review's summary sentence.
//
// Allowed is a closed set: anything outside it is refused with a reason and
// the run sees it. The instructions are nothing, watch, look_closer, propose
// and escalate, with no sizes. Tick runs nothing while halted, one review in
// flight at a time, a run due at the last start plus the interval, earlier
// when a wake waits; a wake waiting while a review is in flight is batched
// into the next. The number check is internal/memo's.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/memo"
)

// Instruction is one of the closed set.
type Instruction string

// The closed set, in the order a reviewer reads it.
const (
	Nothing    Instruction = "nothing"
	Watch      Instruction = "watch"
	LookCloser Instruction = "look_closer"
	Propose    Instruction = "propose"
	Escalate   Instruction = "escalate"
)

// Instructions is the whole closed set.
var Instructions = []Instruction{Nothing, Watch, LookCloser, Propose, Escalate}

// Known reports whether i is in the closed set.
func (i Instruction) Known() bool { return slices.Contains(Instructions, i) }

// AllowedFor is the set a review may use at a spending step: from the slow
// step on, look_closer is left out; at off, nothing is allowed.
func AllowedFor(s budgetsteps.Step) []Instruction {
	e := budgetsteps.EffectsOf(s, 0)
	if !e.Calls {
		return []Instruction{}
	}
	out := []Instruction{}
	for _, i := range Instructions {
		if i == LookCloser && !e.LookCloser {
			continue
		}
		out = append(out, i)
	}
	return out
}

// Fact is a stored fact as the digest shows it (the API's ToolFact).
type Fact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Label     string    `json:"label"`
	Subject   string    `json:"subject"`
	Value     *float64  `json:"value"`
	TextValue *string   `json:"text_value"`
	Unit      string    `json:"unit"`
	Display   string    `json:"display"`
	AsOf      time.Time `json:"as_of"`
}

// Holding is one holding in the digest.
type Holding struct {
	Mint      string `json:"mint"`
	Symbol    string `json:"symbol"`
	Stable    bool   `json:"stable"`
	Amount    Fact   `json:"amount"`
	PriceA    *Fact  `json:"price_a"`
	PriceB    *Fact  `json:"price_b"`
	Value     *Fact  `json:"value"`
	Share     *Fact  `json:"share"`
	Change7d  *Fact  `json:"change_7d"`
	Change30d *Fact  `json:"change_30d"`
	PoolDepth *Fact  `json:"pool_depth"`
	Volume24h *Fact  `json:"volume_24h"`
	Flag      string `json:"flag"`
	// Research is what Mandate's research on the coin says, in words.
	Research string `json:"research,omitempty"`
}

// Line is one policy clause in the digest. Threshold and Unit are carried
// so a note may quote the clause's limit without a fact.
type Line struct {
	Number    int     `json:"number"`
	Sentence  string  `json:"sentence"`
	State     string  `json:"state"`
	Reading   *Fact   `json:"reading"`
	TripCount int     `json:"trip_count"`
	Threshold float64 `json:"threshold"`
	Unit      string  `json:"unit"`
}

// Digest is what the reviewer reads, and what the review row keeps by its
// hash.
type Digest struct {
	Hash       string        `json:"hash"`
	At         time.Time     `json:"at"`
	VaultTotal *Fact         `json:"vault_total"`
	Step       string        `json:"step"`
	Holdings   []Holding     `json:"holdings"`
	Lines      []Line        `json:"lines"`
	Wake       *Wake         `json:"wake"`
	Allowed    []Instruction `json:"allowed"`
	// Team is the team's own facts (signers, threshold, time lock,
	// activity), present on a queued review; omitted, older digests keep
	// their hash.
	Team *Team `json:"team,omitempty"`
}

// Inputs are the stored facts a digest is built from.
type Inputs struct {
	At         time.Time
	VaultTotal *Fact
	Step       budgetsteps.Step
	Holdings   []Holding
	Lines      []Line
	Wake       *Wake
}

// BuildDigest builds the digest: holdings in mint order, lines in number
// order, times in UTC, the allowed set for the step, and the hash.
func BuildDigest(in Inputs) Digest {
	d := Digest{
		At:         in.At.UTC(),
		VaultTotal: utcFact(in.VaultTotal),
		Step:       string(in.Step),
		Holdings:   make([]Holding, 0, len(in.Holdings)),
		Lines:      make([]Line, 0, len(in.Lines)),
		Allowed:    AllowedFor(in.Step),
	}
	for _, h := range in.Holdings {
		h.Amount = *utcFact(&h.Amount)
		for _, p := range []**Fact{&h.PriceA, &h.PriceB, &h.Value, &h.Share, &h.Change7d, &h.Change30d, &h.PoolDepth, &h.Volume24h} {
			*p = utcFact(*p)
		}
		d.Holdings = append(d.Holdings, h)
	}
	slices.SortStableFunc(d.Holdings, func(a, b Holding) int { return strings.Compare(a.Mint, b.Mint) })
	for _, l := range in.Lines {
		l.Reading = utcFact(l.Reading)
		d.Lines = append(d.Lines, l)
	}
	slices.SortStableFunc(d.Lines, func(a, b Line) int { return a.Number - b.Number })
	if in.Wake != nil {
		w := *in.Wake
		d.Wake = &w
	}
	d.Hash = Hash(d)
	return d
}

func utcFact(f *Fact) *Fact {
	if f == nil {
		return nil
	}
	c := *f
	c.AsOf = c.AsOf.UTC()
	return &c
}

// Hash is the sha256 (hex) of the digest's canonical JSON, with the hash
// field empty. Field order is fixed by the struct and slices are ordered by
// BuildDigest, so the same facts always give the same hash.
func Hash(d Digest) string {
	d.Hash = ""
	b, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Facts are every fact in the digest, keyed by id, as the number check
// reads them.
func (d Digest) Facts() map[int64]memo.Fact {
	out := map[int64]memo.Fact{}
	add := func(f *Fact) {
		if f != nil {
			out[f.ID] = memo.Fact{Value: f.Value, Unit: f.Unit, Display: f.Display}
		}
	}
	add(d.VaultTotal)
	for i := range d.Holdings {
		h := &d.Holdings[i]
		add(&h.Amount)
		for _, f := range []*Fact{h.PriceA, h.PriceB, h.Value, h.Share, h.Change7d, h.Change30d, h.PoolDepth, h.Volume24h} {
			add(f)
		}
	}
	for _, l := range d.Lines {
		add(l.Reading)
	}
	for _, f := range d.Team.facts() {
		add(f)
	}
	return out
}

// Known are the clause limits a note may quote without citing a fact.
func (d Digest) Known() []memo.Known {
	out := []memo.Known{}
	for _, l := range d.Lines {
		out = append(out, memo.Known{Value: l.Threshold, Unit: l.Unit})
	}
	return out
}
