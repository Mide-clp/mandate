package checkup

import (
	"strings"
	"testing"
)

// An estimate says "about", a move too small to print says "under", and the
// two never meet (audit S11: "its price would drop about under 0.01%").
func TestAboutNeverUnder(t *testing.T) {
	for p, want := range map[float64]string{0.004: "under 0.01%", 0.8: "about 0.80%", 4.26: "about 4.3%", 12.4: "about 12%"} {
		if got := aboutPercent(p); got != want {
			t.Errorf("aboutPercent(%v) = %q, want %q", p, got, want)
		}
	}
	for in, want := range map[string]string{"$165": "about $165", "under 0.01%": "under 0.01%", "less than $1": "less than $1"} {
		if got := aboutWords(in); got != want {
			t.Errorf("aboutWords(%q) = %q, want %q", in, got, want)
		}
	}
	s := "If you sold a quarter of your SOL, its price would drop " + aboutPercent(0.002) + "."
	if strings.Contains(s, "about under") || s != "If you sold a quarter of your SOL, its price would drop under 0.01%." {
		t.Fatalf("%q", s)
	}
}
