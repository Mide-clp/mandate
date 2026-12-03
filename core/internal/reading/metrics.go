package reading

// Metric is one measure a clause may name: its plain label, its unit, the
// subject of its clause sentence and the defaults the policy editor offers.
// It replaces the harness's metric_labels.json, which listed research
// metrics.
type Metric struct {
	Key   string `json:"metric"`
	Label string `json:"label"`
	// Unit is the only unit a clause on this metric may use: usd, share,
	// months, days or count. Shares are fractions (0.4 is 40%).
	Unit string `json:"unit"`
	// Subject opens the clause sentence: "The largest position".
	Subject string `json:"-"`
	// Suffix closes it: " of the treasury".
	Suffix           string   `json:"-"`
	Ops              []string `json:"ops"`
	DefaultOp        string   `json:"default_op"`
	DefaultThreshold float64  `json:"default_threshold"`
	Help             string   `json:"help"`
}

var allOps = []string{"lt", "lte", "gt", "gte", "eq"}

// metrics is the closed list, in the order the policy editor shows it.
var metrics = []Metric{
	{Key: "runway_months", Label: "Runway", Unit: "months", Subject: "Runway",
		Ops: allOps, DefaultOp: "gte", DefaultThreshold: 9,
		Help: "How many months the stablecoins last at the monthly spend the policy declares."},
	{Key: "largest_position_share", Label: "Largest position", Unit: "share", Subject: "The largest position", Suffix: " of the treasury",
		Ops: allOps, DefaultOp: "lte", DefaultThreshold: 0.4,
		Help: "The largest holding that is not a stablecoin, as a share of the priced treasury."},
	{Key: "days_to_exit", Label: "Days to exit", Unit: "days", Subject: "The time to sell the slowest holding",
		Ops: allOps, DefaultOp: "lte", DefaultThreshold: 5,
		Help: "The holding's value divided by 10% of its pools' 24-hour volume, for the slowest holding."},
	{Key: "authority_live", Label: "Live mint or freeze authority", Unit: "count", Subject: "The number of held tokens that can still be minted or frozen",
		Ops: allOps, DefaultOp: "eq", DefaultThreshold: 0,
		Help: "How many held tokens still have someone who can create more of them or freeze accounts."},
	{Key: "top10_holder_share", Label: "Ten largest holders", Unit: "share", Subject: "The share owned by the ten largest holders of any held token",
		Ops: allOps, DefaultOp: "lte", DefaultThreshold: 0.6,
		Help: "The largest share the ten biggest holders own, across the tokens the treasury holds."},
	{Key: "stable_share", Label: "Stablecoin share", Unit: "share", Subject: "The stablecoin share", Suffix: " of the treasury",
		Ops: allOps, DefaultOp: "gte", DefaultThreshold: 0.3,
		Help: "The stablecoins named in the policy, as a share of the priced treasury."},
	{Key: "stable_peg_gap", Label: "Stablecoin peg gap", Unit: "share", Subject: "The largest gap between a stablecoin and $1",
		Ops: allOps, DefaultOp: "lte", DefaultThreshold: 0.01,
		Help: "How far the furthest stablecoin's price sits from $1, as a share of $1."},
	{Key: "price_change_30d", Label: "30-day price change", Unit: "share", Subject: "The 30-day price change of every held token",
		Ops: allOps, DefaultOp: "gte", DefaultThreshold: -0.3,
		Help: "The largest 30-day fall among the tokens the treasury holds, as a share of the price 30 days ago."},
}

// Metrics is the closed list of measures, in display order.
func Metrics() []Metric {
	out := make([]Metric, len(metrics))
	copy(out, metrics)
	return out
}

// Lookup finds one metric by key.
func Lookup(key string) (Metric, bool) {
	for _, m := range metrics {
		if m.Key == key {
			return m, true
		}
	}
	return Metric{}, false
}

// MetricLabel is what a metric measures in plain words; the key itself when
// the list does not know it.
func MetricLabel(key string) string {
	if m, ok := Lookup(key); ok {
		return m.Label
	}
	return key
}

// MetricUnit is the metric's unit, else the fallback.
func MetricUnit(key, fallback string) string {
	if m, ok := Lookup(key); ok {
		return m.Unit
	}
	return fallback
}

// UnitWord names a unit in a sentence: "a share", "months".
func UnitWord(unit string) string {
	switch unit {
	case "share":
		return "a share"
	case "usd":
		return "US dollars"
	case "count":
		return "a count"
	case "":
		return "no unit"
	}
	return unit
}
