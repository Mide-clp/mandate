package api

import (
	"testing"
	"time"
)

// The digest's "Open the Activity log before {day}" link passes a bare UTC
// date as until; the console's own filters pass RFC 3339.
func TestParseWhen(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
		ok   bool
	}{
		{"", time.Time{}, false},
		{"2026-10-04", time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC), true},
		{"2026-10-04T08:30:00Z", time.Date(2026, 10, 4, 8, 30, 0, 0, time.UTC), true},
		{"2026-10-04T10:30:00.5+02:00", time.Date(2026, 10, 4, 8, 30, 0, 500_000_000, time.UTC), true},
		{"yesterday", time.Time{}, false},
	}
	for _, c := range cases {
		got, ok := parseWhen(c.in)
		if ok != c.ok || !got.Equal(c.want) {
			t.Errorf("parseWhen(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
