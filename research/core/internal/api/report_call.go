package api

import "encoding/json"

// The fields of a report's call, and of each scenario and the valuation
// inside it. Nothing else of the final review's output is passed on.
var (
	callKeys      = []string{"direction", "benchmark", "outperformance_band_pct", "horizon_days", "invalidation", "what_market_misses"}
	scenarioKeys  = []string{"name", "probability", "assumption", "implied_change_pct", "horizon_days"}
	valuationKeys = []string{"value_measured_in", "fair_value_basis", "market_implied", "gap", "mechanism", "catalysts", "margin_of_safety", "comparables"}
)

func pick(m map[string]any, keys []string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return out
}

// ReportCall is the call a report's final review wrote: its direction
// against a benchmark, the band and horizon, what would prove it wrong,
// what the market misses, the scenarios and the valuation. Nil when the
// output cannot be read; scenarios is always a list.
func ReportCall(raw []byte) map[string]any {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return nil
	}
	out := pick(m, callKeys)
	sc := []any{}
	if list, ok := m["scenarios"].([]any); ok {
		for _, x := range list {
			if xm, ok := x.(map[string]any); ok {
				sc = append(sc, pick(xm, scenarioKeys))
			}
		}
	}
	out["scenarios"] = sc
	out["valuation"] = nil
	if v, ok := m["valuation"].(map[string]any); ok {
		out["valuation"] = pick(v, valuationKeys)
	}
	return out
}
