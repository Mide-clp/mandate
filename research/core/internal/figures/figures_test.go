package figures

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

type readingCase struct {
	Name string `json:"name"`
	In   struct {
		ID          string          `json:"id"`
		Kind        string          `json:"kind"`
		State       string          `json:"state"`
		LastValue   *string         `json:"last_value"`
		LastChecked *time.Time      `json:"last_checked_at"`
		LastReason  string          `json:"last_reason"`
		TripCount   int             `json:"trip_count"`
		Needed      int             `json:"needed"`
		Spec        json.RawMessage `json:"spec"`
	} `json:"in"`
	Want Words `json:"want"`
}

// The words each shared case must say; the worker reads the same file.
func TestReadingWordsSharedCases(t *testing.T) {
	b, err := os.ReadFile("testdata/readings.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []readingCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		r := Build(Input{ID: c.In.ID, Kind: c.In.Kind, Claim: "", Spec: c.In.Spec, State: c.In.State, LastValue: c.In.LastValue,
			LastChecked: c.In.LastChecked, LastReason: c.In.LastReason, TripCount: c.In.TripCount, Needed: c.In.Needed})
		if r.Words != c.Want {
			t.Errorf("%s:\n got  %+v\n want %+v", c.Name, r.Words, c.Want)
		}
	}
}

// The structured reading carries the numbers, so the console never parses
// the words.
func TestReadingNumbers(t *testing.T) {
	v := "347538328.19531256"
	at := time.Date(2026, 10, 16, 22, 11, 24, 0, time.UTC)
	r := Build(Input{ID: "revenue_floor", Kind: "hard", State: "broken", LastValue: &v, LastChecked: &at, TripCount: 2, Needed: 2,
		Spec: []byte(`{"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd", "value_at_freeze": 349670375.08795965}`)})
	if r.MetricLabel != "total value locked" || r.OpWords != "breaks below" || r.Unit != "usd" || r.Streak != 2 || r.Needed != 2 {
		t.Fatalf("reading: %+v", r)
	}
	if r.Threshold == nil || *r.Threshold != 4e8 || r.LastValue == nil || *r.LastValue != 347538328.19531256 || r.ValueAtLock == nil || *r.ValueAtLock != 349670375.08795965 {
		t.Fatalf("numbers: %+v", r)
	}
	if r.GapPct == nil || *r.GapPct > -13.1 || *r.GapPct < -13.2 {
		t.Fatalf("gap: %v", r.GapPct)
	}
	if r.LastCheckedAt == nil || !r.LastCheckedAt.Equal(at) {
		t.Fatalf("checked at: %v", r.LastCheckedAt)
	}
}

func TestValueByUnit(t *testing.T) {
	for _, c := range []struct {
		v    float64
		unit string
		want string
	}{
		{347538328.19, "usd", "$347.5M"}, {1.2e9, "usd", "$1.20B"}, {23700, "usd", "$23,700"}, {4.95, "usd", "$4.95"}, {0.00441253, "usd", "$0.004413"},
		{-7.08, "percent", "-7.1%"}, {20, "percent", "20%"}, {376.2, "percent", "376%"},
		{16.598, "ratio", "16.6x"}, {0.97215, "multiple", "0.97x"}, {110.18, "ratio", "110x"},
		{47.13, "index", "47.1"}, {63, "index", "63"}, {-0.2051, "score", "-0.21"}, {12345, "count", "12,345"}, {1, "days", "1 day"},
		{1, "boolean", "yes"}, {0, "boolean", "no"},
	} {
		if got := Value(c.v, c.unit); got != c.want {
			t.Errorf("Value(%v, %s) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
}

// Every registry metric has a plain label.
func TestEveryMetricHasALabel(t *testing.T) {
	if len(Metrics()) < 70 {
		t.Fatalf("only %d metrics in the table", len(Metrics()))
	}
	for name, m := range Metrics() {
		if m.Label == "" || m.Label == name || m.Unit == "" {
			t.Errorf("%s: %+v", name, m)
		}
	}
}
