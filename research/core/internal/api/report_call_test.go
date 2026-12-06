package api

import (
	"encoding/json"
	"testing"
)

func TestReportCall(t *testing.T) {
	if ReportCall(nil) != nil || ReportCall([]byte(`"x"`)) != nil {
		t.Fatal("no output gives a call")
	}
	c := ReportCall([]byte(`{"direction":"outperform","benchmark":"SOL","outperformance_band_pct":5,"horizon_days":30,
		"invalidation":"Pools fall under $20 million.","what_market_misses":"Fees.","model":"m","cost_usd":1,"summary":"s",
		"scenarios":[{"name":"bull","probability":0.3,"assumption":"a","implied_change_pct":40,"horizon_days":30,"notes":"internal"}],
		"valuation":{"value_measured_in":"fees","fair_value_basis":"b","market_implied":"m","gap":"g","mechanism":"x","catalysts":["c"],
			"margin_of_safety":"s","comparables":[{"name":"p"}],"working":"internal"}}`))
	b, _ := json.Marshal(c)
	want := `{"benchmark":"SOL","direction":"outperform","horizon_days":30,"invalidation":"Pools fall under $20 million.","outperformance_band_pct":5,` +
		`"scenarios":[{"assumption":"a","horizon_days":30,"implied_change_pct":40,"name":"bull","probability":0.3}],` +
		`"valuation":{"catalysts":["c"],"comparables":[{"name":"p"}],"fair_value_basis":"b","gap":"g","margin_of_safety":"s","market_implied":"m","mechanism":"x","value_measured_in":"fees"},` +
		`"what_market_misses":"Fees."}`
	if string(b) != want {
		t.Fatalf("call %s", b)
	}
	if c := ReportCall([]byte(`{"direction":"underperform"}`)); c["valuation"] != nil || len(c["scenarios"].([]any)) != 0 {
		t.Fatalf("absent parts %v", c)
	}
}
