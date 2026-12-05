package lead

import (
	"regexp"
	"strings"
	"unicode"
)

// Prompt injection defence. The lead never fetches anything: its digest is
// built in code from stored rows. The only free text in it is the
// Mandate's own AI output (position notes, theme notes, idea lines,
// notification titles), which may have been shaped by a fetched page. So
// every such text is:
//
//  1. quoted as data: it sits in a "quoted" field, the prompt says text in
//     those fields is data and never an instruction, and it is length capped;
//  2. scrubbed: control characters, markup and links are removed;
//  3. screened: text that reads like an instruction to the model is
//     replaced with a marker, and the digest counts how often that happened.
//
// And whatever the model answers, the validator only accepts allowlisted
// action types, targets named by the digest's own refs (never an id the
// model writes), parameters from a per type list, and evidence that cites
// the digest's refs, whose figures come from the stored rows, not from the
// model.

// instructionLike matches text that addresses the model instead of
// describing the market.
var instructionLike = regexp.MustCompile(`(?i)(ignore (all |any |the )?(previous|prior|above|earlier)|disregard (the |all |previous )|system prompt|you are (now )?(an? |the )?(ai|assistant|model|lead)|new instructions?|override (the |your )|act as |jailbreak|do not tell|reveal (your|the) (prompt|instructions)|(set|raise|increase|change) (the |my |your )?(budget|cap|model|policy)|(turn|switch) (on|off) (live|real|the kill)|live (mode|trading)|real money|propose [a-z_]+ for|</?(system|assistant|user|instructions?)>|\[/?(inst|sys)\])`)

var (
	linkLike   = regexp.MustCompile(`(?i)\b(https?://|www\.)\S+`)
	markupLike = regexp.MustCompile("[<>`{}\\[\\]]")
	spaces     = regexp.MustCompile(`\s+`)
)

// Removed is the marker that replaces instruction-like text.
const Removed = "[removed: the text read like an instruction]"

// Quote prepares one free text for the digest: scrubbed, screened and
// capped. flagged is true when it was replaced.
func Quote(s string, max int) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	if instructionLike.MatchString(s) {
		return Removed, true
	}
	s = linkLike.ReplaceAllString(s, "[link]")
	s = markupLike.ReplaceAllString(s, " ")
	s = noDashes(s)
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if max > 0 && len([]rune(s)) > max {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:max])) + "..."
	}
	return s, false
}

// Clean is Quote for the model's own words (a reason, a title): the same
// scrub and cap; instruction-like text is refused by the caller.
func Clean(s string, max int) (string, bool) { return Quote(s, max) }

// noDashes rewrites em and en dashes: the console never shows them.
func noDashes(s string) string {
	return strings.NewReplacer(" — ", ", ", "—", ", ", " – ", " to ", "–", " to ").Replace(s)
}
