package reading

// Rule names, as the design names rules: never a number or a section sign
// (docs/design/HANDOFF.md, "Rules are named, not numbered"). The web app
// keeps the same map (web/src/lib/words.ts) for sentences written before
// names existed.
var ruleNames = map[string]string{
	"largest_position_share": "One token too big",
	"runway_months":          "Runway",
	"stable_share":           "Enough in stablecoins",
	"days_to_exit":           "Can sell without moving the price",
	"authority_live":         "No one can mint or freeze",
	"stable_peg_gap":         "Stablecoins hold their dollar",
	"top10_holder_share":     "Not held by a few wallets",
}

// RuleName is a rule's name from its metric; "This rule" when the metric is
// unknown.
func RuleName(metric string) string {
	if n, ok := ruleNames[metric]; ok {
		return n
	}
	return "This rule"
}

// Quoted is the rule as a sentence names it: its name in double quotes
// ("\"One token too big\""), or "this rule" when the metric is unknown.
func Quoted(metric string) string {
	if n, ok := ruleNames[metric]; ok {
		return `"` + n + `"`
	}
	return "this rule"
}
