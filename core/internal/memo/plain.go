package memo

import (
	"fmt"
	"regexp"
	"strings"
)

// jargonRe finds trading and finance words a member should not have to
// translate: "execute a rebalancing trade", "a micro-value position".
var jargonRe = regexp.MustCompile(`(?i)\b(execut(?:e|es|ed|ing|ion)|rebalanc\w*|positions?|allocat\w*|exposures?|micro-?\w+|liquidat\w*|declin(?:e|es|ed|ing)\s+to)\b`)

// Jargon lists the trading words in a text, once each, lower case.
func Jargon(texts ...string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range texts {
		for _, m := range jargonRe.FindAllString(t, -1) {
			w := strings.ToLower(m)
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	return out
}

// PlainProblem is the retry note for a memo with trading words.
func PlainProblem(words []string) string {
	return fmt.Sprintf("Write in plain words a member reads without translating: say what to sell and why, not %q. Say what Mandate suggests, never that the treasury declines to act.",
		strings.Join(words, `", "`))
}

// MemoTexts are a memo's headline and paragraph texts.
func MemoTexts(m Memo) []string {
	out := []string{m.Headline}
	for _, p := range m.Paragraphs {
		out = append(out, p.Text)
	}
	return out
}
