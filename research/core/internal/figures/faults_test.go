package figures

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type faultCase struct {
	Name  string          `json:"name"`
	Claim string          `json:"claim"`
	Spec  json.RawMessage `json:"spec"`
	Want  []string        `json:"want"`
}

func loadFaultCases(t *testing.T) []faultCase {
	t.Helper()
	b, err := os.ReadFile("testdata/faults.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []faultCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f.Cases
}

// Every shared case: the faulty ones say why, in order; the sound ones,
// the live conditions that hold up, are never flagged.
func TestFaultsSharedCases(t *testing.T) {
	cases := loadFaultCases(t)
	good := 0
	for _, c := range cases {
		got := Faults("hard", c.Claim, c.Spec, "when locked")
		if len(got) == 0 {
			got = []string{}
		}
		if !reflect.DeepEqual(got, c.Want) {
			t.Errorf("%s: got %q, want %q", c.Name, got, c.Want)
		}
		if len(c.Want) == 0 {
			good++
		}
	}
	if good < 20 {
		t.Fatalf("only %d sound conditions in the shared cases; keep the no false positive set broad", good)
	}
}

func TestFaultsLeaveSoftAndBareConditionsAlone(t *testing.T) {
	if got := Faults("soft", "Revenue collapses", []byte(`{}`), "when locked"); got != nil {
		t.Fatalf("a soft condition is never faulty here, got %q", got)
	}
	if got := Faults("hard", "Price holds", []byte(`{"metric": "price.spot", "op": "lt", "threshold": 10}`), "when locked"); got != nil {
		t.Fatalf("no number and no reading kept: nothing to say, got %q", got)
	}
}

func TestClaimQuantities(t *testing.T) {
	for _, c := range []struct {
		claim string
		want  []Quantity
	}{
		{"stays above $400M", []Quantity{{4e8, kindMoney, "$400M"}}},
		{"above 4.95 USD and 20%", []Quantity{{4.95, kindMoney, "4.95 USD"}, {20, kindPercent, "20%"}}},
		{"above $1.5 billion or 100x", []Quantity{{1.5e9, kindMoney, "$1.5 billion"}, {100, kindRatio, "100x"}}},
		{"after 2026-10-02 for 7 days", nil},
	} {
		got := ClaimQuantities(c.claim)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %+v, want %+v", c.claim, got, c.want)
		}
	}
}
