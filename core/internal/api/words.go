package api

import (
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// RuleName is a rule's name from its metric (see reading.RuleName).
func RuleName(metric string) string { return reading.RuleName(metric) }

// postedRule names the i-th rule of a posted policy in an error sentence:
// its name in double quotes when the metric is known, else "Rule 3".
func postedRule(i int, metric string) string {
	if n := reading.RuleName(metric); n != reading.RuleName("") {
		return `"` + n + `"`
	}
	return "Rule " + itoa(i+1)
}

// capFirst capitalises a sentence's first letter.
func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ruleReadFrom and ruleIfBreaks are a rule's "Read from" and "If it breaks".
func ruleReadFrom(metric string) string   { return reading.ReadFrom(metric) }
func ruleIfBreaks(severity string) string { return reading.IfBreaks(severity) }
