// Package memo checks a memo before anyone sees it as final (F8): every
// number in its text must come from a fact the memo cites, and its decision
// must be one the code allows. A mismatch sends the memo back once; a second
// failure ends the investigation as Held (the caller's rule).
//
// New for Mandate (no harness source).
//
// # The number check
//
// A figure the AI means to quote is written as a {fact:123} token; the web
// replaces it with the fact's display. A token is sourced when its id is a
// fact the run fetched. Any number the AI typed as text (a bare number) must
// match the value of a fact the memo cites (the union of every paragraph's
// fact_ids and every token's id, limited to facts the run fetched), or one
// of the Known values the caller adds (clause limits, sizing caps), within
// the rounding of how it was written: "52%" matches a share of 0.5204
// (half a percent either way), "$1,290,300" matches 1,290,300.4 but not
// 1,290,301. A percent matches only share or percent facts, a dollar figure
// only usd facts; a plain number matches any fact. "$1.3M", "1.3 million"
// and "13K" are scaled. A leading minus sign counts.
//
// These are not figures and are skipped:
//   - § numbers ("§2") and identifiers after a noun such as plan, paragraph,
//     clause, investigation, proposal, version, step, check, case or run;
//   - counts written "n of m" ("step 1 of 3", "3 of 5 signers");
//   - dates and times ("13 December 2026", "Dec 13", "2026-12-13",
//     "10:02 UTC") and bare years 1900 to 2100;
//   - durations joined by a hyphen ("24-hour", "30-day", "7-day");
//   - ordinals ("1st", "3rd") and numbers inside words ("F35", "USDC2");
//   - whole numbers from 0 to 12 written without a currency sign, percent
//     sign, decimals or scale word ("3 checks in a row", "two" is a word).
package memo

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Fact is one fact the run fetched, as the check reads it.
type Fact struct {
	Value   *float64
	Unit    string
	Display string
}

// Known is a number the memo may quote without a fact: a clause's limit,
// a sizing cap. The caller decides which.
type Known struct {
	Value float64
	Unit  string
}

// Paragraph is one memo paragraph.
type Paragraph struct {
	N       int     `json:"n"`
	Heading string  `json:"heading"`
	Text    string  `json:"text"`
	FactIDs []int64 `json:"fact_ids"`
}

// Unsourced is one number with no source.
type Unsourced struct {
	Text      string `json:"text"`
	Paragraph int    `json:"paragraph"`
}

// Check is the number check's result, stored on run.number_check.
type Check struct {
	OK        bool        `json:"ok"`
	Checked   int         `json:"checked"`
	Unsourced []Unsourced `json:"unsourced"`
	// Numbers is every number checked, in order, with the fact it matched
	// (0 when it matched a known value instead, or nothing), so a page can
	// show the check number by number.
	Numbers []Checked `json:"numbers,omitempty"`
}

// Checked is one number the check read.
type Checked struct {
	Text      string `json:"text"`
	Paragraph int    `json:"paragraph"`
	FactID    int64  `json:"fact_id,omitempty"`
	Matches   bool   `json:"matches"`
}

var (
	tokenRe = regexp.MustCompile(`\{fact:(\d+)\}`)
	month   = `(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)`
	skipRes = []*regexp.Regexp{
		regexp.MustCompile(`§\s*\d+(?:\.\d+)*`),
		regexp.MustCompile(`(?i)\b(?:plan|paragraph|clause|investigation|proposal|version|step|check|case|run|memo|pick|line)\s+#?\d+\b`),
		regexp.MustCompile(`(?i)\b\d+\s+of\s+\d+\b`),
		regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?(?:Z|[+-]\d{2}:\d{2})?)?\b`),
		regexp.MustCompile(`\b\d{1,2}:\d{2}(?::\d{2})?(?:\s*UTC)?\b`),
		regexp.MustCompile(`(?i)\b\d{1,2}(?:st|nd|rd|th)?\s+` + month + `\b(?:\s+\d{4})?`),
		regexp.MustCompile(`(?i)\b` + month + `\s+\d{1,2}(?:st|nd|rd|th)?\b(?:,?\s+\d{4})?`),
		regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?-(?:hour|day|week|month|year|minute|second)s?\b`),
		regexp.MustCompile(`(?i)\b\d+(?:st|nd|rd|th)\b`),
	}
	numRe = regexp.MustCompile(`([-−]?)(\$?)(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?(\s*%|\s*(?:million|thousand|billion)\b|[MKBmkb]\b)?`)
)

type number struct {
	text     string
	value    float64
	decimals int
	mult     float64
	usd, pct bool
}

// blank replaces each match with spaces, keeping positions.
func blank(s string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat(" ", len(m)) })
}

func numbers(text string) []number {
	s := blank(text, tokenRe)
	for _, re := range skipRes {
		s = blank(s, re)
	}
	var out []number
	for _, m := range numRe.FindAllStringSubmatchIndex(s, -1) {
		start, end := m[0], m[1]
		// inside a word: a letter or digit right before, or a letter right after
		if start > 0 {
			prev := s[start-1]
			if isWordByte(prev) || prev == '.' || prev == '/' {
				continue
			}
		}
		if end < len(s) && (isLetter(s[end]) || s[end] == '_') {
			continue
		}
		sign, dollar, whole := s[m[2]:m[3]], s[m[4]:m[5]], s[m[6]:m[7]]
		frac, suffix := "", ""
		if m[8] >= 0 {
			frac = s[m[8]:m[9]]
		}
		if m[10] >= 0 {
			suffix = strings.ToLower(strings.TrimSpace(s[m[10]:m[11]]))
		}
		v, err := strconv.ParseFloat(strings.ReplaceAll(whole, ",", "")+dotted(frac), 64)
		if err != nil {
			continue
		}
		n := number{text: strings.TrimSpace(text[start:end]), decimals: len(frac), mult: 1, usd: dollar == "$", pct: suffix == "%"}
		switch suffix {
		case "million", "m":
			n.mult = 1e6
		case "thousand", "k":
			n.mult = 1e3
		case "billion", "b":
			n.mult = 1e9
		}
		if sign != "" {
			v = -v
		}
		n.value = v
		plainWhole := !n.usd && !n.pct && n.mult == 1 && frac == "" && !strings.Contains(whole, ",")
		if plainWhole {
			if v >= 0 && v <= 12 {
				continue
			}
			if v >= 1900 && v <= 2100 && len(whole) == 4 {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

func dotted(frac string) string {
	if frac == "" {
		return ""
	}
	return "." + frac
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func isWordByte(b byte) bool {
	return isLetter(b) || b >= '0' && b <= '9' || b == '_'
}

// matches says whether a written number could be the value, given how it
// was rounded when written.
func (n number) matches(v float64, unit string) bool {
	unit = strings.ToLower(unit)
	var target float64
	switch {
	case n.pct:
		switch unit {
		case "share":
			target = v * 100
		case "percent", "pct", "%":
			target = v
		default:
			return false
		}
	case n.usd:
		if unit != "usd" {
			return false
		}
		target = v
	default:
		target = v
	}
	written := n.value * n.mult
	tol := 0.5*math.Pow10(-n.decimals)*n.mult + 1e-9*math.Max(1, math.Abs(target))
	return math.Abs(written-target) <= tol
}

// CheckNumbers runs the number check over a memo's paragraphs.
func CheckNumbers(paras []Paragraph, facts map[int64]Fact, known []Known) Check {
	res := Check{Unsourced: []Unsourced{}}
	cited := map[int64]bool{}
	for _, p := range paras {
		for _, id := range p.FactIDs {
			cited[id] = true
		}
		for _, m := range tokenRe.FindAllStringSubmatch(p.Text, -1) {
			id, _ := strconv.ParseInt(m[1], 10, 64)
			cited[id] = true
		}
	}
	for _, p := range paras {
		for _, m := range tokenRe.FindAllStringSubmatch(p.Text, -1) {
			res.Checked++
			id, _ := strconv.ParseInt(m[1], 10, 64)
			_, ok := facts[id]
			if !ok {
				res.Unsourced = append(res.Unsourced, Unsourced{Text: m[0], Paragraph: p.N})
			}
			res.Numbers = append(res.Numbers, Checked{Text: m[0], Paragraph: p.N, FactID: id, Matches: ok})
		}
		for _, n := range numbers(p.Text) {
			res.Checked++
			id, ok := sourcedBy(n, cited, facts, known)
			if !ok {
				res.Unsourced = append(res.Unsourced, Unsourced{Text: n.text, Paragraph: p.N})
			}
			res.Numbers = append(res.Numbers, Checked{Text: n.text, Paragraph: p.N, FactID: id, Matches: ok})
		}
	}
	res.OK = len(res.Unsourced) == 0
	return res
}

func sourced(n number, cited map[int64]bool, facts map[int64]Fact, known []Known) bool {
	_, ok := sourcedBy(n, cited, facts, known)
	return ok
}

// sourcedBy is the cited fact a number matches (the lowest id when several
// do, so the result is the same every run), or 0 and true for a known value.
func sourcedBy(n number, cited map[int64]bool, facts map[int64]Fact, known []Known) (int64, bool) {
	var best int64
	for id := range cited {
		f, ok := facts[id]
		if !ok || f.Value == nil {
			continue
		}
		if n.matches(*f.Value, f.Unit) && (best == 0 || id < best) {
			best = id
		}
	}
	if best != 0 {
		return best, true
	}
	for _, k := range known {
		if n.matches(k.Value, k.Unit) {
			return 0, true
		}
	}
	return 0, false
}

// Sentence says the result in plain words.
func (c Check) Sentence() string {
	switch len(c.Unsourced) {
	case 0:
		return fmt.Sprintf("Every number in the memo matches a fact it cites (%d checked).", c.Checked)
	case 1:
		return fmt.Sprintf("1 number in the memo has no source: %s in paragraph %d.", c.Unsourced[0].Text, c.Unsourced[0].Paragraph)
	}
	parts := []string{}
	for _, u := range c.Unsourced {
		parts = append(parts, fmt.Sprintf("%s in paragraph %d", u.Text, u.Paragraph))
	}
	return fmt.Sprintf("%d numbers in the memo have no source: %s.", len(c.Unsourced), strings.Join(parts, "; "))
}

// ---- memo validation ----

// Decisions a memo may take.
const (
	Propose  = "propose"
	Decline  = "decline"
	Escalate = "escalate"
)

// Memo is the part of a memo the validation reads.
type Memo struct {
	Decision   string      `json:"decision"`
	Headline   string      `json:"headline"`
	Paragraphs []Paragraph `json:"paragraphs"`
	PlanID     *int64      `json:"plan_id"`
}

// PlanRef is one plan the sizer computed for the run.
type PlanRef struct {
	ID         int64
	WithinCaps bool
}

// Validate lists every problem with a memo as a sentence; none means it may
// go on to the number check.
func Validate(m Memo, plans []PlanRef) []string {
	probs := []string{}
	switch m.Decision {
	case Propose, Decline, Escalate:
	default:
		probs = append(probs, fmt.Sprintf("The decision %q is not one of propose, decline or escalate.", m.Decision))
	}
	if strings.TrimSpace(m.Headline) == "" {
		probs = append(probs, "The memo has no headline.")
	}
	if len(m.Paragraphs) == 0 {
		probs = append(probs, "The memo has no paragraphs.")
	}
	if m.Decision == Propose {
		switch {
		case m.PlanID == nil:
			probs = append(probs, "A memo that proposes must name one of the plans the code sized.")
		default:
			i := slices.IndexFunc(plans, func(p PlanRef) bool { return p.ID == *m.PlanID })
			switch {
			case i < 0:
				probs = append(probs, fmt.Sprintf("Plan %d was not sized for this investigation.", *m.PlanID))
			case !plans[i].WithinCaps:
				probs = append(probs, fmt.Sprintf("Plan %d is outside the caps and cannot be proposed.", *m.PlanID))
			}
		}
	}
	return probs
}
