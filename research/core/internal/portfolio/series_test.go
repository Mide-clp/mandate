package portfolio

import (
	"testing"
	"time"
)

func TestThinKeepsEnds(t *testing.T) {
	xs := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	if got := Thin(xs, 0); len(got) != 10 {
		t.Fatalf("no limit: %v", got)
	}
	got := Thin(xs, 4)
	if len(got) != 4 || got[0] != 0 || got[3] != 9 {
		t.Fatalf("thin 4: %v", got)
	}
	if got := Thin(xs, 20); len(got) != 10 {
		t.Fatalf("under the limit: %v", got)
	}
}

func TestRollupDayKeepsLastOfDay(t *testing.T) {
	d := time.Date(2026, 9, 1, 1, 0, 0, 0, time.UTC)
	xs := []SeriesPoint{{Price: 1, TS: d}, {Price: 2, TS: d.Add(5 * time.Hour)}, {Price: 3, TS: d.Add(24 * time.Hour)}}
	got := RollupDay(xs)
	if len(got) != 2 || got[0].Price != 2 || got[1].Price != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestSinceAddedFallsBackToAll(t *testing.T) {
	d := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	all := []HistoryPoint{{TS: d, Price: 1}, {TS: d.Add(time.Hour), Price: 2}, {TS: d.Add(2 * time.Hour), Price: 3}}
	if got := SinceAdded(all, d.Add(90*time.Minute), 64); len(got) != 3 {
		t.Fatalf("one recent point should fall back to all: %+v", got)
	}
	if got := SinceAdded(all, d.Add(30*time.Minute), 64); len(got) != 2 || got[0].Price != 2 {
		t.Fatalf("since added: %+v", got)
	}
}
