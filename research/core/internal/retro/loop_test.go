package retro

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	cases := []struct {
		now  string
		want string
	}{
		{"2026-10-09T00:10:00Z", "2026-10-09T00:50:00Z"},
		{"2026-10-09T00:50:00Z", "2026-10-10T00:50:00Z"}, // strictly after now
		{"2026-10-09T23:59:59Z", "2026-10-10T00:50:00Z"},
		{"2026-10-09T13:00:00+13:00", "2026-10-09T00:50:00Z"}, // NZ afternoon is still UTC morning
	}
	for _, c := range cases {
		now, _ := time.Parse(time.RFC3339, c.now)
		want, _ := time.Parse(time.RFC3339, c.want)
		if got := NextRun(now); !got.Equal(want) {
			t.Errorf("NextRun(%s) = %s want %s", c.now, got.Format(time.RFC3339), c.want)
		}
	}
}
