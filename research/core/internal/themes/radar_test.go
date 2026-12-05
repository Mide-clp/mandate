package themes

import (
	"strings"
	"testing"
	"time"
)

func sigKeys(s RadarScore) string {
	var out []string
	for _, x := range s.Signals {
		out = append(out, x.Key)
	}
	return strings.Join(out, ",")
}

// The scoring rules, now and next, at their lines.
func TestScoreRadar(t *testing.T) {
	base := func() RadarReading {
		r := RadarReading{Market: "crypto", Key: "tt-cat", Members: 8, Big: 6, Volume: 80e6}
		r.Basket30, r.Has30, r.Breadth = 2, true, 30
		r.Basket7, r.Has7 = 1, true
		return r
	}
	cases := []struct {
		name string
		edit func(*RadarReading)
		kind string
		sigs string
	}{
		{"a quiet category", func(r *RadarReading) {}, "", ""},
		{"strong and broad is running", func(r *RadarReading) { r.Basket30, r.Breadth = 18, 62 }, "now", "strong_30d,breadth"},
		{"strong with its share rising is running", func(r *RadarReading) { r.Basket30, r.ShareChange, r.ShareDays, r.HasShare = 12, 8, 9, true }, "now", "strong_30d,share"},
		{"broad but not strong is not running", func(r *RadarReading) { r.Breadth = 70 }, "", "breadth"},
		{"strong but narrow, its share flat, is not running", func(r *RadarReading) { r.Basket30, r.ShareChange, r.HasShare = 15, 2, true }, "", "strong_30d"},
		{"picking up and widening is early", func(r *RadarReading) {
			r.Basket7, r.Breadth, r.BreadthAgo, r.HasBreadthAgo = 6, 45, 25, true
		}, "next", "accelerating,widening"},
		{"one early signal is not enough", func(r *RadarReading) { r.Basket7 = 6 }, "", "accelerating"},
		{"small caps leading with volume before price", func(r *RadarReading) {
			r.SmallLead, r.HasSmall, r.VolRatio, r.HasVol = 6, true, 1.3, true
		}, "next", "small_caps,volume_first"},
		{"volume past 1.5 is no longer early", func(r *RadarReading) {
			r.SmallLead, r.HasSmall, r.VolRatio, r.HasVol = 6, true, 1.6, true
		}, "", "small_caps"},
		{"TVL before price with listings clustering", func(r *RadarReading) {
			r.TVLChange, r.TVLCategory, r.HasTVL = 22, "Derivatives", true
			r.Listings = []string{"AAA", "BBB"}
		}, "next", "tvl,listings"},
		{"one listing and a cluster pair", func(r *RadarReading) {
			r.Listings = []string{"AAA"}
			r.Clusters = []string{"tt-a and tt-b"}
		}, "", "clusters"},
		{"a stock ETF breakout with strength is running", func(r *RadarReading) {
			r.Market, r.Basket30, r.Breakout = "stocks", 6, true
		}, "now", "strong_30d,etf_breakout"},
		{"an earnings cluster and an ETF picking up are early", func(r *RadarReading) {
			r.Market, r.Basket30, r.Basket7, r.Earnings = "stocks", 3, 2.5, 3
		}, "next", "accelerating,earnings"},
	}
	for _, c := range cases {
		r := base()
		c.edit(&r)
		s := ScoreRadar(r)
		if s.Kind != c.kind || sigKeys(s) != c.sigs {
			t.Errorf("%s: kind %q signals %q, want %q %q", c.name, s.Kind, sigKeys(s), c.kind, c.sigs)
		}
	}
	r := base()
	r.Basket30, r.Breadth = 20, 75
	s := ScoreRadar(r)
	if s.NowScore != 1.5 {
		t.Fatalf("now score %v", s.NowScore)
	}
	if !strings.Contains(s.Signals[0].Line, "+20% against BTC over 30 days") {
		t.Fatalf("line %q", s.Signals[0].Line)
	}
}

func TestRadarFloors(t *testing.T) {
	r := RadarReading{Volume: 80e6, Big: 3}
	if f := RadarFloor(r); f != "" {
		t.Fatalf("at the floor: %s", f)
	}
	r.Volume = 49e6
	if f := RadarFloor(r); f != "volume $49M, under $50M" {
		t.Fatal(f)
	}
	r.Volume, r.Big = 80e6, 2
	if f := RadarFloor(r); f != "2 members of $20M or more, it needs 3" {
		t.Fatal(f)
	}
}

func TestDaysSeenAndLabels(t *testing.T) {
	for _, c := range []struct {
		w    []bool
		n    int
		pers bool
	}{
		{[]bool{true, false, true, false, true}, 3, true},
		{[]bool{true, true, false, false, false}, 2, false},
		{[]bool{true, true, true, true, false, false, false, false}, 1, false}, // only the last 5 count
		{[]bool{true}, 1, false},
	} {
		n, p := DaysSeen(c.w)
		if n != c.n || p != c.pers {
			t.Errorf("%v: %d %v", c.w, n, p)
		}
	}
	if got := RadarLabel("next", 2, false); got != "Early, unconfirmed: seen 2 of the last 5 days, needs 3" {
		t.Fatal(got)
	}
	if got := RadarLabel("now", 4, true); got != "Running: seen 4 of the last 5 days" {
		t.Fatal(got)
	}
}

func TestTVLMatchAndChange(t *testing.T) {
	llama := []string{"Derivatives", "Dexs", "Lending", "RWA"}
	for name, want := range map[string]string{"Derivatives": "Derivatives", "Decentralized Derivatives": "Derivatives", "Lending/Borrowing Protocols": "",
		"Real World Assets (RWA)": "", "Privacy Coins": ""} {
		if got := tvlMatch(name, llama); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	d := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	by := map[time.Time]float64{d: 120, d.AddDate(0, 0, -9): 100}
	if v, n, ok := changeOver(by, d); !ok || n != 9 || round(v, 1) != 20 {
		t.Fatalf("%v %d %v", v, n, ok)
	}
	if _, _, ok := changeOver(map[time.Time]float64{d: 1, d.AddDate(0, 0, -5): 2}, d); ok {
		t.Fatal("under 7 days is not a change")
	}
}

func TestRankRadar(t *testing.T) {
	es := []RadarEntry{{Key: "a", Kind: "next", NextScore: 3}, {Key: "b", Kind: "now", NowScore: 1, Persistent: true},
		{Key: "c", Kind: "now", NowScore: 2}, {Key: "d", Kind: "next", NextScore: 2, Persistent: true}}
	rankRadar(es)
	var got []string
	for _, e := range es {
		got = append(got, e.Key)
	}
	if strings.Join(got, "") != "bdca" {
		t.Fatalf("order %v", got)
	}
}
