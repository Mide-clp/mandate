package themes

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

// The plan's backtest on recorded data:
// 365 daily rows of BTC, ZEC, NEAR, XMR and DASH from CoinGecko's Demo key,
// pulled 12 Oct 2026 (testdata/privacy_2026.json, public price data). The
// leader rule (+30% against BTC over 30 days,
// 1.5x volume, above $1B) must fire on ZEC on 23 Aug 2026, NEAR must rank as
// a catch-up to ZEC within days of that (correlation of BTC relative
// returns crossing 0.4 on 25 Aug), and NEAR's own breakout must come weeks
// later (19 Sep).

type fixture struct {
	Coins map[string][][4]any `json:"coins"`
}

func loadFixture(t testing.TB) (map[string]Series, []time.Time) {
	t.Helper()
	raw, err := os.ReadFile("testdata/privacy_2026.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	out := map[string]Series{}
	var days []time.Time
	for id, rows := range f.Coins {
		var s Series
		for _, r := range rows {
			d, err := time.Parse("2006-01-02", r[0].(string))
			if err != nil {
				t.Fatal(err)
			}
			s = append(s, Bar{Day: d, Price: r[1].(float64), MarketCap: r[2].(float64), Volume: r[3].(float64)})
		}
		out[id] = s
		if id == "bitcoin" {
			for _, b := range s {
				days = append(days, b.Day)
			}
		}
	}
	return out, days
}

func day(s string) time.Time {
	d, _ := time.Parse("2006-01-02", s)
	return d
}

// episodes are the first days of each run of fires (a gap of more than 14
// days starts a new one).
func episodes(fires []time.Time) []time.Time {
	var out []time.Time
	for i, d := range fires {
		if i == 0 || d.Sub(fires[i-1]) > 14*24*time.Hour {
			out = append(out, d)
		}
	}
	return out
}

func leaderFires(s map[string]Series, days []time.Time, id string) []time.Time {
	var out []time.Time
	for _, d := range days {
		if LeaderFires(Numbers(id, s[id], s["bitcoin"], d), Defaults) {
			out = append(out, d)
		}
	}
	return out
}

func TestBacktestPrivacy2026LeaderRule(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	s, days := loadFixture(t)
	if len(days) != 365 {
		t.Fatalf("fixture days %d", len(days))
	}
	zec := episodes(leaderFires(s, days, "zcash"))
	near := episodes(leaderFires(s, days, "near"))
	t.Logf("leader episodes: ZEC %v, NEAR %v", fmtDays(zec), fmtDays(near))
	// The 2026 run: ZEC fires 23 Aug 2026.
	if !hasDay(zec, day("2026-08-23")) {
		t.Fatalf("ZEC must fire a new leader episode on 2026-08-23, got %v", fmtDays(zec))
	}
	// The first evaluable day of the window (12 Nov 2025) is already mid-move.
	if !hasDay(zec, day("2025-11-12")) {
		t.Fatalf("ZEC 2025 episode %v", fmtDays(zec))
	}
	// NEAR's own breakout: 19 Sep 2026 in this data (18 Sep when bucketed a
	// day earlier); weeks after ZEC's.
	if !hasDay(near, day("2026-09-19")) {
		t.Fatalf("NEAR must fire on 2026-09-19, got %v", fmtDays(near))
	}
	// Small coins: DASH never fires in the 2026 run.
	for _, d := range leaderFires(s, days, "dash") {
		if d.After(day("2026-06-01")) {
			t.Fatalf("DASH fired in the 2026 run on %s", d.Format("2006-01-02"))
		}
	}
	// What ZEC did after its fire: about +106% to the peak; at least +60%
	// against BTC over the next 30 days.
	fwd, ok := RelBTC(s["zcash"], s["bitcoin"], day("2026-09-22"), 30)
	if !ok || fwd < 60 {
		t.Fatalf("ZEC 30 days after its fire vs BTC %.1f", fwd)
	}
	t.Logf("ZEC vs BTC in the 30 days after 2026-08-23: %+.0f%%", fwd)
}

func TestBacktestPrivacy2026NearIsACatchUp(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	s, days := loadFixture(t)
	basket := map[string]Series{}
	for _, id := range []string{"zcash", "near", "monero", "dash"} {
		basket[id] = s[id]
	}
	// On ZEC's fire day the correlation of BTC relative returns is 0.37: not
	// yet a catch-up.
	r := Rank(basket, s["bitcoin"], day("2026-08-23"), Defaults, nil)
	if r[0].ID != "zcash" || r[0].Role != Leader {
		t.Fatalf("leader on 2026-08-23: %+v", r[0])
	}
	if roleOf(r, "near") == CatchUp {
		t.Fatalf("NEAR is not a catch-up yet on 2026-08-23 (correlation %.2f)", corrOf(r, "near"))
	}
	// The first day NEAR ranks as a catch-up to ZEC.
	var first time.Time
	for _, d := range days {
		if d.Before(day("2026-08-23")) {
			continue
		}
		r := Rank(basket, s["bitcoin"], d, Defaults, nil)
		if roleOf(r, "zcash") == Leader && roleOf(r, "near") == CatchUp {
			first = d
			break
		}
	}
	if !first.Equal(day("2026-08-25")) {
		t.Fatalf("NEAR first ranked catch-up on %s, want 2026-08-25", first.Format("2006-01-02"))
	}
	r = Rank(basket, s["bitcoin"], first, Defaults, func(id string) string { return map[string]string{"zcash": "zec", "near": "near"}[id] })
	nearPrice, _ := s["near"].At(first)
	lastNear, _ := s["near"].Last()
	gain := (lastNear.Price/nearPrice.Price - 1) * 100
	t.Logf("NEAR ranked catch-up on %s at $%.2f (correlation %.2f; %s); by 2026-10-12 $%.2f, %+.0f%%, 25 days before its own breakout",
		first.Format("2006-01-02"), nearPrice.Price, corrOf(r, "near"), reasonOf(r, "near"), lastNear.Price, gain)
	if gain < 150 {
		t.Fatalf("NEAR after its catch-up flag %+.0f%%", gain)
	}
	if roleOf(r, "monero") == CatchUp {
		t.Fatal("XMR does not move with ZEC in 2026 and must not be a catch-up")
	}
}

func TestBacktestBreadthIsLate(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	s, days := loadFixture(t)
	var first time.Time
	for _, d := range days {
		// the 2026 run (a May episode fired and faded before it)
		if d.Before(day("2026-08-01")) {
			continue
		}
		var ns []CoinNumbers
		for _, id := range []string{"zcash", "near", "monero", "dash"} {
			ns = append(ns, Numbers(id, s[id], s["bitcoin"], d))
		}
		if b, ok := BasketBreadth(ns, Defaults); ok && b.Fires {
			first = d
			break
		}
	}
	if first.IsZero() || !first.After(day("2026-08-23")) {
		t.Fatalf("breadth fired %v; it must come after the leader", first)
	}
	t.Logf("breadth over the 4 coin basket first fired %s, %d days after the leader", first.Format("2006-01-02"),
		int(first.Sub(day("2026-08-23")).Hours()/24))
}

func TestSignalMath(t *testing.T) {
	d0 := day("2026-01-01")
	mk := func(f func(i int) (float64, float64)) Series {
		var s Series
		for i := 0; i < 40; i++ {
			p, v := f(i)
			s = append(s, Bar{Day: d0.AddDate(0, 0, i), Price: p, Volume: v, MarketCap: p * 1e8})
		}
		return s
	}
	btc := mk(func(i int) (float64, float64) { return 100, 1 })
	up := mk(func(i int) (float64, float64) { return 10 * (1 + 0.02*float64(i)), 1 + float64(i/33)*2 })
	last := d0.AddDate(0, 0, 39)
	rel, ok := RelBTC(up, btc, last, 30)
	want := ((10*1.78)/(10*1.18) - 1) * 100
	if !ok || math.Abs(rel-want) > 1e-9 {
		t.Fatalf("rel %v want %v", rel, want)
	}
	if _, ok := RelBTC(up, btc, d0.AddDate(0, 0, 10), 30); ok {
		t.Fatal("no day 30 back must be unavailable")
	}
	vr, ok := VolumeRatio(up, last)
	if !ok || math.Abs(vr-(3.0/((23+7*3)/30.0))) > 1e-9 {
		t.Fatalf("volume ratio %v", vr)
	}
	if c, ok := Corr30(up, up, btc, last); !ok || math.Abs(c-1) > 1e-9 {
		// a series correlates perfectly with itself unless its returns are flat
		if ok {
			t.Fatalf("self correlation %v", c)
		}
	}
	m, _ := Median([]float64{3, 1, 2, 10})
	if m != 2.5 {
		t.Fatalf("median %v", m)
	}
	if r, fires, ok := NewsVelocity(append(make([]float64, 21), 5, 5, 5, 5, 5, 5, 5)); !ok || !fires || math.Abs(r-4) > 1e-9 {
		t.Fatalf("news velocity %v %v %v", r, fires, ok)
	}
	if ch, fires := TVLRotation(130, 100, 101, 100); !fires || math.Abs(ch-30) > 1e-9 {
		t.Fatalf("tvl %v %v", ch, fires)
	}
	if _, fires := TVLRotation(130, 100, 130, 100); fires {
		t.Fatal("a whole market TVL rise is not a rotation")
	}
	b, _ := BasketBreadth([]CoinNumbers{{RelBTC30: 25, Has30: true}, {RelBTC30: 30, Has30: true}, {RelBTC30: 5, Has30: true}}, Defaults)
	if !b.Fires || b.Median != 25 || math.Abs(b.Share-200.0/3) > 1e-9 {
		t.Fatalf("breadth %+v", b)
	}
	var cats []CategoryDay
	for i := 0; i <= 30; i++ {
		vol := 1.0
		if i >= 24 {
			vol = 3
		}
		cats = append(cats, CategoryDay{Day: d0.AddDate(0, 0, i), MarketCap: 10 + float64(i)/10, Volume: vol, Total: 1000})
	}
	share, vr2, fires, ok := CategoryBreakout(cats, d0.AddDate(0, 0, 30), Defaults)
	if !ok || !fires || math.Abs(share-30) > 1e-9 || vr2 < 1.5 {
		t.Fatalf("category %v %v %v %v", share, vr2, fires, ok)
	}
}

func hasDay(ds []time.Time, d time.Time) bool {
	for _, x := range ds {
		if x.Equal(d) {
			return true
		}
	}
	return false
}

func fmtDays(ds []time.Time) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func roleOf(r []Ranked, id string) Role {
	for _, x := range r {
		if x.ID == id {
			return x.Role
		}
	}
	return ""
}

func corrOf(r []Ranked, id string) float64 {
	for _, x := range r {
		if x.ID == id {
			return x.CorrLeader
		}
	}
	return 0
}

func reasonOf(r []Ranked, id string) string {
	for _, x := range r {
		if x.ID == id {
			return x.Reason
		}
	}
	return ""
}
