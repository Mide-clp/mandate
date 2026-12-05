package themes

import (
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/equity"
)

// weekdays builds a stock series of closes on weekdays from start.
func weekdays(start time.Time, closes []float64, vol float64) Series {
	var s Series
	d := start
	for _, c := range closes {
		for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, 1)
		}
		s = append(s, Bar{Day: d, Price: c, Volume: vol * c})
		d = d.AddDate(0, 0, 1)
	}
	return s
}

func flat(n int, v float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// A 30 day move across a weekend reads the Friday close; a gap longer than
// the tolerance makes it unavailable.
func TestRelBenchAcrossWeekendsAndGaps(t *testing.T) {
	start := day("2026-08-03") // a Monday
	spy := weekdays(start, flat(60, 100), 1e6)
	s := weekdays(start, flat(60, 10), 1e5)
	// the last Tuesday: 30 days before it is a Sunday
	i := len(s) - 1
	for s[i].Day.Weekday() != time.Tuesday {
		i--
	}
	s[i].Price = 13
	last := s[i].Day
	if back(last, 30).Weekday() != time.Sunday {
		t.Fatalf("D-30 is a %s", back(last, 30).Weekday())
	}
	r, ok := RelBench(s, spy, last, 30)
	if !ok || r < 29.9 || r > 30.1 {
		t.Fatalf("rel %v %v", r, ok)
	}
	// a stock that did not trade for two weeks before D-30
	var gap Series
	for _, b := range s {
		if b.Day.Before(back(last, 30).AddDate(0, 0, -10)) || b.Day.After(back(last, 30)) {
			gap = append(gap, b)
		}
	}
	if _, ok := RelBench(gap, spy, last, 30); ok {
		t.Fatal("a 10 day gap read as a close")
	}
	if _, ok := RelBench(s, spy, last.AddDate(0, 0, 4), 30); ok { // a Saturday
		t.Fatal("a day with no bar read")
	}
}

func TestVolumeRatioAndCorrInTradingDays(t *testing.T) {
	start := day("2026-07-01")
	spy := weekdays(start, flat(40, 100), 1e6)
	s := weekdays(start, flat(40, 10), 100)
	for i := len(s) - 5; i < len(s); i++ {
		s[i].Volume *= 3
	}
	last := s[len(s)-1].Day
	vr, ok := VolumeRatioTD(s, last)
	want := 3.0 / ((16 + 15) / 21.0)
	if !ok || vr < want-1e-9 || vr > want+1e-9 {
		t.Fatalf("volume ratio %v, want %v", vr, want)
	}
	dv, _ := DollarVolume20(s, last)
	if dv != (15*1000+5*3000)/20.0 {
		t.Fatalf("dollar volume %v", dv)
	}
	// two stocks with the same zig-zag against a flat SPY correlate at 1
	a, b := make([]float64, 40), make([]float64, 40)
	for i := range a {
		a[i], b[i] = 10+float64(i%2), 20+2*float64(i%2)
	}
	c, ok := Corr21(weekdays(start, a, 1), weekdays(start, b, 1), spy, last)
	if !ok || c < 0.999 {
		t.Fatalf("corr %v %v", c, ok)
	}
	if _, ok := Corr21(weekdays(start, a[:10], 1), weekdays(start, b, 1), spy, last); ok {
		t.Fatal("a short series correlated")
	}
}

// The leader floors for stocks: price, dollar volume and a confirmed
// market cap; the crypto thresholds leave them at 0.
func TestStockLeaderFloors(t *testing.T) {
	ts := Defaults.ForStocks()
	n := CoinNumbers{Has30: true, HasVol: true, RelBTC30: 40, VolRatio: 2, MarketCap: 5e9, Price: 30, Volume: 50e6, Bench: SPY}
	if !LeaderFires(n, ts) {
		t.Fatal("a clear leader did not fire")
	}
	for name, edit := range map[string]func(*CoinNumbers){
		"cheap": func(x *CoinNumbers) { x.Price = 4 }, "thin": func(x *CoinNumbers) { x.Volume = 10e6 },
		"unconfirmed cap": func(x *CoinNumbers) { x.MarketCap = 0 }, "small move": func(x *CoinNumbers) { x.RelBTC30 = 20 },
	} {
		x := n
		edit(&x)
		if LeaderFires(x, ts) {
			t.Fatalf("%s fired", name)
		}
	}
	if Defaults.LeaderMinPrice != 0 || Defaults.LeaderMinVol != 0 || Defaults.CatchUpMinPrice != 0 {
		t.Fatal("the crypto rules gained a stock floor")
	}
}

func TestEarningsClusterAndReaction(t *testing.T) {
	start := day("2026-07-01")
	spy := weekdays(start, flat(40, 100), 1e6)
	report := spy[30].Day
	mk := func(jump float64) Series {
		c := flat(40, 50)
		for i := 31; i < 40; i++ {
			c[i] = 50 * (1 + jump)
		}
		return weekdays(start, c, 1e5)
	}
	members := map[string]Series{StockKey("AAA"): mk(0.08), StockKey("BBB"): mk(0.06), StockKey("CCC"): mk(0.05), StockKey("DDD"): mk(0.01)}
	f := func(v float64) *float64 { return &v }
	rows := []equity.Earning{
		{Symbol: "AAA", Date: report.Format("2006-01-02"), EPSActual: f(1.2), EPSEstimated: f(1.0)},
		{Symbol: "BBB", Date: report.Format("2006-01-02"), EPSActual: f(-0.1), EPSEstimated: f(-0.2)},
		{Symbol: "CCC", Date: report.Format("2006-01-02"), EPSActual: f(0.53), EPSEstimated: f(0.5)},
		{Symbol: "DDD", Date: report.Format("2006-01-02"), EPSActual: f(2), EPSEstimated: f(1)},
		{Symbol: "ZZZ", Date: report.Format("2006-01-02"), EPSActual: f(2), EPSEstimated: f(1)},
	}
	if r, ok := EarningsReaction(members[StockKey("AAA")], spy, report); !ok || r < 7.9 || r > 8.1 {
		t.Fatalf("reaction %v %v", r, ok)
	}
	beats := EarningsCluster(rows, members, spy, spy[39].Day, Defaults)
	// CCC beat by 6% but rose 5%; DDD beat but did not rise; ZZZ is not a member
	if len(beats) != 3 || beats[0].Ticker != "AAA" || beats[2].Ticker != "CCC" {
		t.Fatalf("beats %+v", beats)
	}
	if got := EarningsCluster(rows, members, spy, spy[39].Day.AddDate(0, 0, 30), Defaults); len(got) != 0 {
		t.Fatalf("an old report counted: %+v", got)
	}
}

func TestNYClose(t *testing.T) {
	for in, want := range map[string]string{
		"2026-10-13T19:00:00Z": "2026-10-12", // 15:00 New York: the session is open
		"2026-10-13T21:00:00Z": "2026-10-13", // 17:00 New York: closed
		"2026-10-17T15:00:00Z": "2026-10-16", // a Saturday
		"2026-12-14T20:30:00Z": "2026-12-11", // 15:30 EST on a Monday: still Friday's
	} {
		at, _ := time.Parse(time.RFC3339, in)
		if got := nyClose(at).Format("2006-01-02"); got != want {
			t.Fatalf("%s: %s, want %s", in, got, want)
		}
	}
}
