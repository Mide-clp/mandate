package api

import "testing"

func TestClampInt(t *testing.T) {
	cases := []struct {
		in          string
		def, lo, hi int
		want        int
	}{
		{"", 24, 1, 168, 24},
		{"abc", 24, 1, 168, 24},
		{"0", 24, 1, 168, 1},
		{"500", 24, 1, 168, 168},
		{"48", 24, 1, 168, 48},
	}
	for _, c := range cases {
		if got := clampInt(c.in, c.def, c.lo, c.hi); got != c.want {
			t.Errorf("clampInt(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
