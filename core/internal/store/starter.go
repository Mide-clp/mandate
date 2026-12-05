package store

// StarterPolicy is the policy a new team starts from: the five suggested
// rules.
func StarterPolicy() []NewLine {
	return []NewLine{
		{LineID: "runway", Metric: "runway_months", Op: "gte", Threshold: 9, Unit: "months", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "Stablecoins cover at least 9 months of spending."},
		{LineID: "largest", Metric: "largest_position_share", Op: "lte", Threshold: 0.40, Unit: "share", Severity: "act", ConsecutiveChecks: 3,
			Sentence: "No single token is more than 40% of the treasury."},
		{LineID: "exit", Metric: "days_to_exit", Op: "lte", Threshold: 7, Unit: "days", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "You can sell every token within 7 days without pushing its price down."},
		{LineID: "authority", Metric: "authority_live", Op: "eq", Threshold: 0, Unit: "count", Severity: "watch", ConsecutiveChecks: 1,
			Sentence: "Nobody else can make more of a token you hold, or freeze it. Stablecoins are not checked."},
		{LineID: "stables", Metric: "stable_share", Op: "gte", Threshold: 0.30, Unit: "share", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "Stablecoins are at least 30% of the treasury."},
	}
}
