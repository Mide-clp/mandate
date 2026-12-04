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
	if !slices.Contains(Benchmarks, d.Call.Benchmark) {
		problems = append(problems, fmt.Sprintf("The call's benchmark is %q; it is one of %s.", d.Call.Benchmark, strings.Join(Benchmarks, ", ")))
	}
	if !slices.Contains(Saids, d.Call.Said) {
		problems = append(problems, fmt.Sprintf("The call says %q; it is one of %s.", d.Call.Said, strings.Join(Saids, ", ")))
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
	check = NumberCheck(d, measures, facts)
	if !check.OK {
		problems = append(problems, check.Sentence())
	}
	return problems, check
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
// starts from and the rule it will be graded by.
type CanonicalCall struct {
	Benchmark        string             `json:"benchmark"`
	Said             string             `json:"said"`
	Confidence       int                `json:"confidence"`
	Horizons         []int              `json:"horizon_days"`
	MovesWithBandPct map[string]float64 `json:"moves_with_band_pct"`
	TokenPriceFact   *int64             `json:"token_price_fact_id"`
	BenchPriceFact   *int64             `json:"benchmark_price_fact_id"`
	TokenPriceUSD    *float64           `json:"token_price_usd"`
	BenchPriceUSD    *float64           `json:"benchmark_price_usd"`
	Rule             string             `json:"rule"`
}

// GradeRule says, in the call, how it is graded.
const GradeRule = "change = price at the horizon / price at writing - 1, for the token and the benchmark, in US dollars from CoinGecko; beats when the token's change exceeds the benchmark's by more than the band, trails when it falls short by more than the band, moves_with otherwise"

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

// CallWith is the canonical call for a draft and its starting prices.
func CallWith(c Call, tokenPrice, benchPrice *Fact) CanonicalCall {
	out := CanonicalCall{Benchmark: c.Benchmark, Said: c.Said, Confidence: c.Confidence, Horizons: Horizons,
		MovesWithBandPct: map[string]float64{}, Rule: GradeRule}
	for d, b := range MovesWithBand {
		out.MovesWithBandPct[strconv.Itoa(d)] = b
	}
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

// Grade is a call's outcome at one horizon, for the Record (M1 grades
// Mandate's own calls only).
func Grade(call CanonicalCall, days int, tokenNow, benchNow float64) (said string, right bool, ok bool) {
	if call.TokenPriceUSD == nil || call.BenchPriceUSD == nil || *call.TokenPriceUSD <= 0 || *call.BenchPriceUSD <= 0 || tokenNow <= 0 || benchNow <= 0 {
		return "", false, false
	}
	band := call.MovesWithBandPct[strconv.Itoa(days)]
	diff := ((tokenNow / *call.TokenPriceUSD) - (benchNow / *call.BenchPriceUSD)) * 100
	switch {
	case diff > band:
		said = "beats"
	case diff < -band:
		said = "trails"
	default:
		said = "moves_with"
	}
	return said, said == call.Said, true
}

// WrittenWords is "Written by Mandate on 5 Dec 2026, 09:12 UTC".
func WrittenWords(t time.Time) string {
	return "Written by Mandate on " + t.UTC().Format("2 Jan 2006, 15:04") + " UTC"
}
