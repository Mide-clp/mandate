package figures

import (
	"encoding/json"
	"os"
	"testing"
)

type looseCase struct {
	Name    string          `json:"name"`
	Spec    json.RawMessage `json:"spec"`
	History *struct {
		Mean float64 `json:"mean"`
		SD   float64 `json:"sd"`
		N    int     `json:"n"`
	} `json:"history"`
	Want string `json:"want"`
}

// History is n readings alternating mean plus sd and mean minus sd.
func looseHistory(mean, sd float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		if i%2 == 0 {
			out[i] = mean + sd
		} else {
			out[i] = mean - sd
		}
	}
	return out
}

func TestLooseSharedCases(t *testing.T) {
	b, err := os.ReadFile("testdata/loose.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []looseCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	sound := 0
	for _, c := range f.Cases {
		var h []float64
		if c.History != nil {
			h = looseHistory(c.History.Mean, c.History.SD, c.History.N)
		}
		if got := LooseOf("hard", c.Spec, h); got != c.Want {
			t.Errorf("%s:\n got %q\nwant %q", c.Name, got, c.Want)
		}
		if c.Want == "" {
			sound++
		}
	}
	if sound < 8 {
		t.Fatalf("only %d conditions that can fail; keep the no false positive set broad", sound)
	}
}

func TestLooseLeavesSoftAlone(t *testing.T) {
	if got := LooseOf("soft", []byte(`{"metric": "theme.breadth_30d", "op": "eq", "threshold": 0}`), nil); got != "" {
		t.Fatalf("a soft condition is never loose here, got %q", got)
	}
}

func TestStats(t *testing.T) {
	m, sd := Stats(looseHistory(5, 2, 10))
	if m != 5 || sd != 2 {
		t.Fatalf("mean %v sd %v", m, sd)
	}
}
