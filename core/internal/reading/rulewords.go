package reading

// ReadFrom names where a rule's reading comes from, as the rules page
// says it.
func ReadFrom(metric string) string {
	switch metric {
	case "authority_live", "top10_holder_share":
		return "Solana"
	}
	return "Solana and CoinGecko"
}

// IfBreaks says what Mandate does when a rule breaks: a rule set to act
// leads to a suggested change, any other is only said.
func IfBreaks(severity string) string {
	if severity == "act" {
		return "Mandate suggests a change: the smallest sale that brings it back within the limit. A member proposes and approves it in Squads."
	}
	return "Mandate says so here. It suggests nothing."
}
