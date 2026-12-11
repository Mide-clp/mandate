// Package notes is the personal analyst's note: for one
// token, the case for, the case against (the doubter) and 3 to 5 conditions
// that would prove it wrong, each a measure from the closed M2 list
// (internal/tokenmeasures), a comparison and a limit, with today's reading
// and its state. Plus the call the Record grades after 7 days (M8): the
// token ahead of SOL, behind it, or within 5 points of it, and how sure,
// out of 100.
//
// The drafter is given only the measure list and the token's readings as
// facts; the review here refuses any condition outside the list, and every
// number in the note's words must match a fact it cites or a condition's
// limit (internal/memo's number check). A note that passes is stored with
// its canonical JSON and that JSON's SHA-256.
package notes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Measure is one reading a condition may use (the M2 list).
type Measure struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	How   string `json:"how,omitempty"`
}

// Word units hold none, live or unknown; their conditions compare words.
const UnitWord = "word"

// Ops are the comparisons a condition may use for a number; a word measure
// uses eq only.
var Ops = []string{"lt", "lte", "gt", "gte"}

// Reading is one measure's value for a token today, as the M2 readers give
// it: a number or a word, the stored answer and path it came from, or Why
// it could not be measured.
type Reading struct {
	Measure      string
	Label        string
	Value        *float64
	Text         *string
	Unit         string
	AsOf         time.Time
	ResponseHash string
	JSONPath     string
	Formula      string
	Worked       string
	Why          string
}

// Token is the coin a note is about.
type Token struct {
	Mint   string `json:"mint"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	CoinID string `json:"coin_id,omitempty"`
}

// Fact is a stored figure as the note cites it.
type Fact struct {
	ID           int64     `json:"id"`
	Measure      string    `json:"measure,omitempty"`
	Name         string    `json:"name"`
	Label        string    `json:"label"`
	Value        *float64  `json:"value"`
	Text         *string   `json:"text,omitempty"`
	Unit         string    `json:"unit"`
	Display      string    `json:"display"`
	AsOf         time.Time `json:"as_of"`
	Source       string    `json:"source"`
	ResponseHash string    `json:"response_hash,omitempty"`
	JSONPath     string    `json:"json_path,omitempty"`
	Formula      string    `json:"formula,omitempty"`
}

// States of a condition.
const (
	Holds   = "holds"
	Close   = "close"
	Broken  = "broken"
	Unknown = "unknown"
)

// Condition is one condition as drafted.
type Condition struct {
	Measure   string   `json:"measure"`
	Op        string   `json:"op"`
	Limit     *float64 `json:"limit,omitempty"`
	LimitText string   `json:"limit_text,omitempty"`
	Why       string   `json:"why"`
	FactIDs   []int64  `json:"fact_ids"`
}

// The call: one call per note, for 7 days, against SOL (SOL
// itself against BTC). The note says the token ends the 7 days more than
// 5 percentage points ahead of its benchmark, more than 5 behind, or
// within 5 points of it.
const (
	Benchmark    = "SOL"
	SOLBenchmark = "BTC" // the benchmark of SOL's own note
	HorizonDays  = 7
	BandPoints   = 5.0
)

// BenchmarkFor is the coin a token's call is made against: BTC for SOL
// itself, SOL for every other token.
func BenchmarkFor(t Token) string {
	if t.Mint == WSOL || t.CoinID == "solana" {
		return SOLBenchmark
	}
	return Benchmark
}

// benchCoins are the benchmarks' CoinGecko ids.
var benchCoins = map[string]string{Benchmark: "solana", SOLBenchmark: "bitcoin"}

// What a call may say.
const (
	Ahead  = "ahead"
	Behind = "behind"
	Within = "within"
)

// Saids lists what a call may say.
var Saids = []string{Ahead, Behind, Within}

// Call is what the note says the token will do over 7 days against its
// benchmark (SOL, or BTC for SOL itself), and how sure (0 to 100).
type Call struct {
	Benchmark  string `json:"benchmark"`
	Said       string `json:"said"`
	Confidence int    `json:"confidence"`
}

// Draft is the writer's reply, as the worker posts it.
type Draft struct {
	CaseFor     string      `json:"case_for"`
	CaseAgainst string      `json:"case_against"`
	Conditions  []Condition `json:"conditions"`
	Call        Call        `json:"call"`
}

// MinConditions and MaxConditions bound a note's conditions.
const (
	MinConditions = 3
	MaxConditions = 5
)

// BenchName is a benchmark as the pages write it: "SOL", and "Bitcoin"
// (never "BTC") for SOL's own call.
func BenchName(bench string) string {
	switch bench {
	case "":
		return Benchmark
	case SOLBenchmark, "Bitcoin", "bitcoin":
		return "Bitcoin"
	}
	return bench
}

// SaidWords is a call in the page's words: "Ends the week more than 5%
// ahead of SOL's move", "Ends the week more than 5% behind SOL's move" or
// "Ends the week within 5% of SOL's move, up or down". The 5% is the gap
// between the two 7-day changes, in percentage points.
func SaidWords(said, bench string) string {
	b := BenchName(bench)
	switch said {
	case Ahead:
		return "Ends the week more than 5% ahead of " + b + "'s move"
	case Behind:
		return "Ends the week more than 5% behind " + b + "'s move"
	case Within:
		return "Ends the week within 5% of " + b + "'s move, up or down"
	}
	return ""
}

// GradedOn is the day a call is graded: 7 days after it was written.
func GradedOn(written time.Time) time.Time {
	return written.UTC().AddDate(0, 0, HorizonDays)
}

// GradeSentence says when a call is right and when it is graded, for the
// coin page to print under the call: "Right if it ends the week more than
// 5% ahead of SOL's move. Checked on 12 December."
func GradeSentence(said, bench string, written time.Time) string {
	b := BenchName(bench)
	var right string
	switch said {
	case Ahead:
		right = "more than 5% ahead of " + b + "'s move"
	case Behind:
		right = "more than 5% behind " + b + "'s move"
	case Within:
		right = "within 5% of " + b + "'s move, up or down"
	default:
		return ""
	}
	return "Right if it ends the week " + right + ". Checked on " + GradedOn(written).Format("2 January") + "."
}

// ShortAddress is an address as notes and logs print it: Abcd…wxyz.
func ShortAddress(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// WalletHash is the scope a wallet's rows carry instead of its address.
func WalletHash(address string) string {
	h := sha256.Sum256([]byte("mandate-wallet-v1:" + strings.TrimSpace(address)))
	return hex.EncodeToString(h[:])
}

// LimitDisplay prints a condition's limit in its unit.
func LimitDisplay(c Condition, unit string) string {
	if c.Limit == nil {
		return c.LimitText
	}
	return reading.Display(*c.Limit, unit)
}

func opWords(op string) string {
	switch op {
	case "lt":
		return "stays below"
	case "lte":
		return "stays at or below"
	case "gt":
		return "stays above"
	case "gte":
		return "stays at or above"
	case "eq":
		return "stays"
	}
	return "stays at"
}

// Sentence is a condition in words, made by code from its parts: "Share
// held by the 10 largest holders stays at or below 45.0%".
func Sentence(m Measure, c Condition) string {
	label := m.Label
	if label == "" {
		label = m.ID
	}
	label = strings.ToUpper(label[:1]) + label[1:]
	if m.Unit == UnitWord {
		live := strings.EqualFold(strings.TrimSpace(c.LimitText), "live")
		switch m.ID {
		case "mint_authority":
			if live {
				return "New tokens can still be made"
			}
			return "No one can make new tokens"
		case "freeze_authority":
			if live {
				return "Holdings can still be frozen"
			}
			return "No one can freeze holdings"
		}
		return fmt.Sprintf("%s stays %s", label, c.LimitText)
	}
	return fmt.Sprintf("%s %s %s", label, opWords(c.Op), LimitDisplay(c, m.Unit))
}

// closeScale is the distance that counts as near a limit of zero, per unit.
func closeScale(unit string) float64 {
	switch unit {
	case "percent":
		return 1 // one point
	case "share", "ratio":
		return 0.01
	}
	return 1
}

// State judges a reading against a condition: holds, close (holds and
// within a tenth of its limit), broken, or unknown with why.
func State(c Condition, unit string, r *Reading) (state, why string) {
	if r == nil {
		return Unknown, "The number could not be found today."
	}
	if r.Why != "" && r.Value == nil && r.Text == nil {
		return Unknown, r.Why
	}
	if unit == UnitWord || c.Limit == nil {
		if r.Text == nil {
			return Unknown, "The number could not be found today."
		}
		got := strings.ToLower(strings.TrimSpace(*r.Text))
		if got == "unknown" || got == "" {
			return Unknown, "CoinGecko does not know it for this token."
		}
		if got == strings.ToLower(strings.TrimSpace(c.LimitText)) {
			return Holds, ""
		}
		return Broken, ""
	}
	if r.Value == nil || math.IsNaN(*r.Value) || math.IsInf(*r.Value, 0) {
		return Unknown, "The number could not be found today."
	}
	v, lim := *r.Value, *c.Limit
	holds, ok := reading.Holds(c.Op, v, lim)
	if !ok {
		return Unknown, "The comparison is not one Mandate can read."
	}
	if !holds {
		return Broken, ""
	}
	tol := math.Abs(lim) / 10
	if lim == 0 {
		tol = closeScale(unit) // a tenth of nothing is nothing: near zero is one step of the unit
	}
	if math.Abs(v-lim) <= tol {
		return Close, ""
	}
	return Holds, ""
}

// Verdict is built by code from the states: "4 of 5 conditions hold. One
// is close to its limit." or "One of 4 conditions is broken: <condition>."
func Verdict(states []string, sentences []string) string {
	n := len(states)
	count := map[string]int{}
	firstBroken := -1
	for i, s := range states {
		count[s]++
		if s == Broken && firstBroken < 0 {
			firstBroken = i
		}
	}
	held := count[Holds] + count[Close]
	var parts []string
	switch {
	case count[Broken] == 1:
		parts = append(parts, fmt.Sprintf("One of %d conditions is broken: %s.", n, lower(sentences[firstBroken])))
	case count[Broken] > 1:
		parts = append(parts, fmt.Sprintf("%s of %d conditions are broken.", number(count[Broken]), n))
	case held == n:
		parts = append(parts, fmt.Sprintf("All %d conditions hold.", n))
	default:
		parts = append(parts, fmt.Sprintf("%s of %d conditions hold.", number(held), n))
	}
	if count[Broken] > 0 && held > 0 {
		parts = append(parts, fmt.Sprintf("%s %s.", number(held), plural(held, "holds", "hold")))
	}
	switch count[Close] {
	case 0:
	case 1:
		parts = append(parts, "One is close to its limit.")
	default:
		parts = append(parts, fmt.Sprintf("%s are close to their limits.", number(count[Close])))
	}
	switch count[Unknown] {
	case 0:
	case 1:
		parts = append(parts, "One could not be checked.")
	default:
		parts = append(parts, fmt.Sprintf("%s could not be checked.", number(count[Unknown])))
	}
	return strings.Join(parts, " ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// number writes a small count as a word at the start of a sentence.
func number(n int) string {
	words := []string{"None", "One", "Two", "Three", "Four", "Five"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}
