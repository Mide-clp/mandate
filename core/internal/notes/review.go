package notes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/memo"
)

// Text limits; longer text is refused, not cut, so a note never ends mid
// sentence.
const (
	MaxCaseChars = 900
	MaxWhyChars  = 300
)

var factToken = regexp.MustCompile(`\{fact:(\d+)\}`)

// tokensIn lists the fact ids written as {fact:<id>} in a text.
func tokensIn(s string) []int64 {
	var out []int64
	for _, m := range factToken.FindAllStringSubmatch(s, -1) {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// Banned words: what M2 cannot read, so a note may not lean on it. Mandate
// does not read news.
var banned = regexp.MustCompile(`(?i)\b(news|announc\w*|partnership\w*|rumou?r\w*|tweet\w*|etf\w*|roadmap|listing on|team (?:is|has|will)|developers? (?:will|plan)|airdrop\w*)\b`)

// Review is the reviewer, in code. It lists every problem with a draft as
// a sentence; none means it may be stored. measures is the closed M2 list;
// facts are the note's own; unsure numbers go through memo's number check.
func Review(d Draft, measures []Measure, facts map[int64]Fact) (problems []string, check memo.Check) {
	byID := map[string]Measure{}
	for _, m := range measures {
		byID[m.ID] = m
	}
	if strings.TrimSpace(d.CaseFor) == "" {
		problems = append(problems, "The case for is empty.")
	}
	if strings.TrimSpace(d.CaseAgainst) == "" {
		problems = append(problems, "The case against is empty.")
	}
	for _, t := range []struct{ name, text string }{{"case for", d.CaseFor}, {"case against", d.CaseAgainst}} {
		if len([]rune(t.text)) > MaxCaseChars {
			problems = append(problems, fmt.Sprintf("The %s is longer than %d characters.", t.name, MaxCaseChars))
		}
		if m := banned.FindString(t.text); m != "" {
			problems = append(problems, fmt.Sprintf("The %s leans on %q, which Mandate cannot read; use only the facts given.", t.name, m))
		}
	}
	n := len(d.Conditions)
	if n < MinConditions || n > MaxConditions {
		problems = append(problems, fmt.Sprintf("A note has %d to %d conditions, not %d.", MinConditions, MaxConditions, n))
	}
	seen := map[string]bool{}
	for i, c := range d.Conditions {
		at := fmt.Sprintf("Condition %d", i+1)
		m, ok := byID[c.Measure]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: %q is not one of the measures Mandate can read; use one from the list.", at, c.Measure))
			continue
		}
		key := c.Measure + "/" + c.Op
		if seen[key] {
			problems = append(problems, fmt.Sprintf("%s repeats %s with the same comparison.", at, c.Measure))
		}
		seen[key] = true
		if m.Unit == UnitWord {
			lt := strings.ToLower(strings.TrimSpace(c.LimitText))
			if c.Op != "eq" || (lt != "none" && lt != "live") {
				problems = append(problems, fmt.Sprintf("%s: %s is a word; its comparison is eq with none or live.", at, c.Measure))
			}
		} else {
			if !slices.Contains(Ops, c.Op) {
				problems = append(problems, fmt.Sprintf("%s: %q is not a comparison for a figure (lt, lte, gt or gte).", at, c.Op))
			}
			if c.Limit == nil || math.IsNaN(*c.Limit) || math.IsInf(*c.Limit, 0) {
				problems = append(problems, fmt.Sprintf("%s has no limit.", at))
			} else if m.Unit == "share" && (*c.Limit < 0 || *c.Limit > 1) {
				problems = append(problems, fmt.Sprintf("%s: a share is a fraction from 0 to 1 (40%% is 0.4).", at))
			}
		}
		if len([]rune(c.Why)) > MaxWhyChars {
			problems = append(problems, fmt.Sprintf("%s: the reason is longer than %d characters.", at, MaxWhyChars))
		}
		if m := banned.FindString(c.Why); m != "" {
			problems = append(problems, fmt.Sprintf("%s leans on %q, which Mandate cannot read.", at, m))
		}
	}
	bench := BenchmarkOf(facts)
	if b := strings.TrimSpace(d.Call.Benchmark); b != "" && b != bench {
		problems = append(problems, fmt.Sprintf("The call on this coin is against %s only, not %q.", bench, d.Call.Benchmark))
	}
	if !slices.Contains(Saids, d.Call.Said) {
		// copy-lint-ignore: sent back to the note writer, never shown to a reader
		problems = append(problems, fmt.Sprintf("The call says %q; it is one of %s (more than %g points ahead of %s, more than %g behind, or within %g points of it over %d days).",
			d.Call.Said, strings.Join(Saids, ", "), BandPoints, bench, BandPoints, BandPoints, HorizonDays))
	}
	if d.Call.Confidence < 0 || d.Call.Confidence > 100 {
		problems = append(problems, "How sure is a whole number from 0 to 100.")
	}
	// Every fact cited must be the note's own.
	for _, p := range paragraphs(d) {
		for _, id := range append(tokensIn(p.Text), p.FactIDs...) {
			if _, ok := facts[id]; !ok {
				problems = append(problems, fmt.Sprintf("%s cites fact %d, which is not one of this note's facts.", p.Heading, id))
			}
		}
	}
	problems = append(problems, AtWriting(d, measures, facts)...)
	check = NumberCheck(d, measures, facts)
	if !check.OK {
		problems = append(problems, check.Sentence())
	}
	return problems, check
}

// BenchmarkOf is the benchmark a note's facts were gathered for: BTC when
// they hold BTC's price (SOL's own note), else SOL.
func BenchmarkOf(facts map[int64]Fact) string {
	for _, f := range facts {
		if f.Measure == "benchmark_"+SOLBenchmark {
			return SOLBenchmark
		}
	}
	return Benchmark
}

// LatestByMeasure is the newest of the note's facts for each measure (the
// call's prices are not measures and are left out).
func LatestByMeasure(facts map[int64]Fact) map[string]Fact {
	out := map[string]Fact{}
	for _, f := range facts {
		if f.Measure == "" || f.Measure == "price_usd" || strings.HasPrefix(f.Measure, "benchmark_") {
			continue
		}
		if old, ok := out[f.Measure]; !ok || f.ID > old.ID {
			out[f.Measure] = f
		}
	}
	return out
}

// readingOf is a fact as a reading for State.
func readingOf(f Fact) *Reading {
	r := &Reading{Measure: f.Measure, Value: f.Value, Text: f.Text, Unit: f.Unit}
	if f.Value == nil && f.Text == nil {
		r.Why = strings.TrimPrefix(f.Formula, "Could not be read: ")
	}
	return r
}

// AtWriting refuses a condition that does not hold when the note is
// written: each must hold, or be close to its limit, on the note's own
// facts. A note whose conditions are already broken proves nothing (on 4
// Dec a test note on BET was written with all 4 broken).
func AtWriting(d Draft, measures []Measure, facts map[int64]Fact) []string {
	byID := map[string]Measure{}
	for _, m := range measures {
		byID[m.ID] = m
	}
	latest := LatestByMeasure(facts)
	var problems []string
	for i, c := range d.Conditions {
		m, ok := byID[c.Measure]
		if !ok {
			continue // refused above as not on the list
		}
		var r *Reading
		f, have := latest[c.Measure]
		if have {
			r = readingOf(f)
		}
		state, why := State(c, m.Unit, r)
		switch state {
		case Broken:
			problems = append(problems, fmt.Sprintf("Condition %d is already broken today: %s, and today's number is %s. Set a limit that holds today.",
				i+1, lower(Sentence(m, c)), orStr(f.Display, "not known")))
		case Unknown:
			problems = append(problems, fmt.Sprintf("Condition %d cannot be checked today (%s); use a measure that has a number today.",
				i+1, strings.TrimSuffix(why, ".")))
		}
	}
	return problems
}

// paragraphs are the note's words as the number check reads them.
func paragraphs(d Draft) []memo.Paragraph {
	ps := []memo.Paragraph{{N: 1, Heading: "The case for", Text: d.CaseFor}, {N: 2, Heading: "The case against", Text: d.CaseAgainst}}
	for i, c := range d.Conditions {
		ps = append(ps, memo.Paragraph{N: 3 + i, Heading: fmt.Sprintf("Condition %d", i+1), Text: c.Why, FactIDs: c.FactIDs})
	}
	return ps
}

// NumberCheck runs memo's number check over the note: every number must
// match a fact the note cites (any of its own facts) or a condition's limit.
func NumberCheck(d Draft, measures []Measure, facts map[int64]Fact) memo.Check {
	ps := paragraphs(d)
	mf := map[int64]memo.Fact{}
	var all []int64
	for id, f := range facts {
		mf[id] = memo.Fact{Value: f.Value, Unit: f.Unit, Display: f.Display}
		all = append(all, id)
	}
	slices.Sort(all)
	// every fact of the note counts as cited: they are all on the page
	ps[0].FactIDs = append(ps[0].FactIDs, all...)
	units := map[string]string{}
	for _, m := range measures {
		units[m.ID] = m.Unit
	}
	var known []memo.Known
	for _, c := range d.Conditions {
		if c.Limit != nil {
			known = append(known, memo.Known{Value: *c.Limit, Unit: units[c.Measure]})
		}
	}
	return memo.CheckNumbers(ps, mf, known)
}

// Render replaces each {fact:<id>} with the fact's display.
func Render(text string, facts map[int64]Fact) string {
	return factToken.ReplaceAllStringFunc(text, func(m string) string {
		id, _ := strconv.ParseInt(m[6:len(m)-1], 10, 64)
		if f, ok := facts[id]; ok && f.Display != "" {
			return f.Display
		}
		return "not known"
	})
}

// CanonicalCondition is one condition in the fingerprinted JSON.
type CanonicalCondition struct {
	N         int      `json:"n"`
	Measure   string   `json:"measure"`
	Op        string   `json:"op"`
	Limit     *float64 `json:"limit"`
	LimitText string   `json:"limit_text,omitempty"`
	Unit      string   `json:"unit"`
	Sentence  string   `json:"sentence"`
	Why       string   `json:"why"`
	FactID    *int64   `json:"reading_fact_id"`
	State     string   `json:"state"`
}

// CanonicalCall is the call in the fingerprinted JSON, with the prices it
// starts from, the rule it will be graded by and the day it is graded.
type CanonicalCall struct {
	Benchmark      string   `json:"benchmark"`
	Said           string   `json:"said"`
	Confidence     int      `json:"confidence"`
	HorizonDays    int      `json:"horizon_days"`
	BandPoints     float64  `json:"band_points"`
	TokenPriceFact *int64   `json:"token_price_fact_id"`
	BenchPriceFact *int64   `json:"benchmark_price_fact_id"`
	TokenPriceUSD  *float64 `json:"token_price_usd"`
	BenchPriceUSD  *float64 `json:"benchmark_price_usd"`
	Rule           string   `json:"rule"`
	GradeSentence  string   `json:"grade_sentence"`
	GradedOn       string   `json:"graded_on"`
}

// GradeRule says, in the call, how it is graded against its benchmark.
func GradeRule(bench string) string {
	return "change = price 7 days after writing / price at writing - 1, for the token and for " + bench + ", in US dollars from CoinGecko; " +
		"ahead when the token's change is more than 5 percentage points above " + bench + "'s, behind when it is more than 5 points below, " +
		"within otherwise (a gap of exactly 5 points is within)"
}

// Canonical is the note as fingerprinted. Field order is fixed by the
// struct and maps are written with sorted keys, so the same note always
// gives the same bytes. It never holds a wallet address.
type Canonical struct {
	Version     string               `json:"v"`
	App         string               `json:"app"`
	Token       Token                `json:"token"`
	WrittenAt   string               `json:"written_at"`
	Model       string               `json:"model"`
	CaseFor     string               `json:"case_for"`
	CaseAgainst string               `json:"case_against"`
	Call        CanonicalCall        `json:"call"`
	Conditions  []CanonicalCondition `json:"conditions"`
	Verdict     string               `json:"verdict"`
	Facts       []Fact               `json:"facts"`
}

// Encode gives the canonical bytes and their SHA-256 in hex.
func (c Canonical) Encode() ([]byte, string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:]), nil
}

// CallWith is the canonical call for a draft against its benchmark, with
// the starting prices (the token's and the benchmark's) and the day it was
// written.
func CallWith(c Call, bench string, tokenPrice, benchPrice *Fact, written time.Time) CanonicalCall {
	if bench == "" {
		bench = Benchmark
	}
	out := CanonicalCall{Benchmark: bench, Said: c.Said, Confidence: c.Confidence, HorizonDays: HorizonDays,
		BandPoints: BandPoints, Rule: GradeRule(bench), GradeSentence: GradeSentence(c.Said, bench, written),
		GradedOn: GradedOn(written).Format("2006-01-02")}
	if tokenPrice != nil {
		id := tokenPrice.ID
		out.TokenPriceFact, out.TokenPriceUSD = &id, tokenPrice.Value
	}
	if benchPrice != nil {
		id := benchPrice.ID
		out.BenchPriceFact, out.BenchPriceUSD = &id, benchPrice.Value
	}
	return out
}

// Grade is a call's outcome 7 days after writing, from the token's and
// its benchmark's US-dollar prices then (M1 grades Mandate's own calls
// only). The gap is in percentage points: the token's change less the
// benchmark's.
func Grade(call CanonicalCall, tokenThen, benchThen float64) (said string, gap float64, right bool, ok bool) {
	if call.TokenPriceUSD == nil || call.BenchPriceUSD == nil || *call.TokenPriceUSD <= 0 || *call.BenchPriceUSD <= 0 || tokenThen <= 0 || benchThen <= 0 {
		return "", 0, false, false
	}
	band := call.BandPoints
	if band <= 0 {
		band = BandPoints
	}
	gap = ((tokenThen / *call.TokenPriceUSD) - (benchThen / *call.BenchPriceUSD)) * 100
	gap = math.Round(gap*1e6) / 1e6 // so a gap of 5 points is 5, not 5.000000000004
	switch {
	case gap > band:
		said = Ahead
	case gap < -band:
		said = Behind
	default:
		said = Within
	}
	return said, gap, said == call.Said, true
}

// WrittenWords is "Written by Mandate on 5 Dec 2026, 09:12 UTC".
func WrittenWords(t time.Time) string {
	return "Written by Mandate on " + t.UTC().Format("2 Jan 2006, 15:04") + " UTC"
}
