package themes

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

// The stock backtest: two years of
// daily closes and volumes from Yahoo's chart history for SPY, QQQ, the
// uranium and nuclear ETF URA and eight of its US listed holdings (CCJ,
// OKLO, NXE, UEC, LEU, SMR, UUUU, DNN), recorded 13 Oct 2026
// (testdata/uranium_2025.json, public price data), with each holding's
// shares outstanding as SEC EDGAR gives them (LEU and SMR report shares per
// class only, so their market cap is unknown and the leader rule cannot
// fire on them, as in the live scan when FMP has no call left).
//
// The 2025 nuclear run (uranium miners, enrichment and the small reactor
// companies, May to October 2025) is in the window. The test pins what the
// rules as written do on it, good and bad.

type stockFixture struct {
	Shares map[string]struct {
		Shares float64 `json:"shares"`
	} `json:"shares"`
	Series map[string][][3]any `json:"series"`
}

// loadStockFixture reads the series under their member keys ("us:CCJ"):
// close as price, close times volume as dollar volume, SEC shares times the
// close as market cap where SEC gives shares.
func loadStockFixture(t testing.TB) map[string]Series {
	t.Helper()
	raw, err := os.ReadFile("testdata/uranium_2025.json")
	if err != nil {
		t.Fatal(err)
	}
	var f stockFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	out := map[string]Series{}
	for tk, rows := range f.Series {
		var s Series
		sh := f.Shares[tk].Shares
		for _, r := range rows {
			d, err := time.Parse("2006-01-02", r[0].(string))
			if err != nil {
				t.Fatal(err)
			}
			c, v := r[1].(float64), r[2].(float64)
			s = append(s, Bar{Day: d, Price: c, Volume: c * v, MarketCap: sh * c})
		}
		sort.Slice(s, func(i, j int) bool { return s[i].Day.Before(s[j].Day) })
		out[StockKey(tk)] = s
	}
	return out
}

var uraniumHoldings = []string{"CCJ", "OKLO", "NXE", "UEC", "LEU", "SMR", "UUUU", "DNN"}

// fwdRel is a series' move against SPY from day to the last close at or
// before day+n.
func fwdRel(s, spy Series, from time.Time, n int) (float64, bool) {
	p0, ok0 := s.At(from)
	b0, ok1 := spy.At(from)
	p1, _, ok2 := s.AtOrBefore(from.AddDate(0, 0, n), StockLookbackTolerance)
	b1, _, ok3 := spy.AtOrBefore(from.AddDate(0, 0, n), StockLookbackTolerance)
	if !ok0 || !ok1 || !ok2 || !ok3 {
		return 0, false
	}
	return ((p1.Price/p0.Price)/(b1.Price/b0.Price) - 1) * 100, true
}

func spyDays(ser map[string]Series) []time.Time {
	var out []time.Time
	for _, b := range ser[StockKey(SPY)] {
		out = append(out, b.Day)
	}
	return out
}

// episodes30 are the first days of each run of fires (a gap of more than 30
// days starts a new one).
func episodes30(fires []time.Time) []time.Time {
	var out []time.Time
	for i, d := range fires {
		if i == 0 || d.Sub(fires[i-1]) > 30*24*time.Hour {
			out = append(out, d)
		}
	}
	return out
}

func fmtStockDays(ds []time.Time) string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Format("2006-01-02"))
	}
	return strings.Join(out, ", ")
}

// TestStockETFBreakoutOnURA: the ETF rule (+10% against SPY in 30 days on
// 1.3x its dollar volume, $20M a day) on URA over two years.
func TestStockETFBreakoutOnURA(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	ser := loadStockFixture(t)
	spy, qqq, ura := ser[StockKey(SPY)], ser[StockKey(QQQ)], ser[StockKey("URA")]
	e, _ := ETFByTicker("URA")
	var fires []time.Time
	for _, d := range spyDays(ser) {
		if r, ok := ReadETF(e, ura, spy, qqq, d, Defaults); ok && r.Fires {
			fires = append(fires, d)
		}
	}
	eps := episodes30(fires)
	var lines []string
	wins := 0
	for _, d := range eps {
		r, _ := ReadETF(e, ura, spy, qqq, d, Defaults)
		f30, _ := fwdRel(ura, spy, d, 30)
		f60, _ := fwdRel(ura, spy, d, 60)
		if f30 > 0 {
			wins++
		}
		lines = append(lines, fmt.Sprintf("%s rel %+.1f vr %.2f: next 30d %+.1f, 60d %+.1f vs SPY", d.Format("2006-01-02"), r.RelSPY30, r.VolRatio, f30, f60))
	}
	t.Logf("URA breakout episodes (%d fire days):\n%s", len(fires), strings.Join(lines, "\n"))
	want := []string{"2025-05-23", "2025-09-18", "2026-01-15", "2026-04-20", "2026-08-27"}
	if got := fmtStockDays(eps); got != strings.Join(want, ", ") {
		t.Fatalf("URA breakout episodes: got %s, want %s", got, strings.Join(want, ", "))
	}
	// the May 2025 fire led a real run: URA beat SPY by more than 10% in the next 30 days
	if f30, _ := fwdRel(ura, spy, day("2025-05-23"), 30); f30 < 10 {
		t.Fatalf("URA after 23 May 2025: %+.1f%% against SPY, want above +10%%", f30)
	}
	// and the honest part: only two of the five episodes beat SPY over the next 30 days
	if wins != 2 {
		t.Fatalf("URA episodes that beat SPY over 30 days: %d of %d, want 2", wins, len(eps))
	}
}

// TestStockLeadersAndCatchUpOnUranium: the leader rule (+25% against SPY,
// 1.5x volume, above $2B confirmed, $5, $20M a day) and the catch-up rule
// (correlation above 0.4 with the leader over 21 trading days, under half
// its move, the safety floors) on the eight holdings, day by day as the
// scan ranks them.
func TestStockLeadersAndCatchUpOnUranium(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	ser := loadStockFixture(t)
	spy := ser[StockKey(SPY)]
	members := map[string]Series{}
	for _, tk := range uraniumHoldings {
		members[StockKey(tk)] = ser[StockKey(tk)]
	}
	ts := Defaults.ForStocks()
	leaderDays := map[string][]time.Time{}
	type cu struct {
		day          time.Time
		lead, ticker string
	}
	var catchUps []cu
	for _, d := range spyDays(ser) {
		ranked := RankBy(StockMeasure, members, spy, d, ts, TickerOf)
		var lead string
		for _, r := range ranked {
			if r.Role == Leader {
				leaderDays[TickerOf(r.ID)] = append(leaderDays[TickerOf(r.ID)], d)
				if lead == "" {
					lead = TickerOf(r.ID)
				}
			}
		}
		for _, r := range ranked {
			if r.Role == CatchUp {
				catchUps = append(catchUps, cu{d, lead, TickerOf(r.ID)})
			}
		}
	}
	var lines []string
	firstLeader := map[string]time.Time{}
	for _, tk := range uraniumHoldings {
		eps := episodes30(leaderDays[tk])
		if len(eps) > 0 {
			firstLeader[tk] = eps[0]
		}
		for _, d := range eps {
			f30, _ := fwdRel(ser[StockKey(tk)], spy, d, 30)
			lines = append(lines, fmt.Sprintf("leader %s %s: next 30d %+.1f vs SPY", tk, d.Format("2006-01-02"), f30))
		}
	}
	// the first catch-up flag per stock per leader episode
	seen := map[string]time.Time{}
	var cuLines []string
	for _, c := range catchUps {
		k := c.lead + ">" + c.ticker
		if last, ok := seen[k]; ok && c.day.Sub(last) <= 30*24*time.Hour {
			seen[k] = c.day
			continue
		}
		seen[k] = c.day
		f30, _ := fwdRel(ser[StockKey(c.ticker)], spy, c.day, 30)
		cuLines = append(cuLines, fmt.Sprintf("catch-up %s to %s from %s: next 30d %+.1f vs SPY", c.ticker, c.lead, c.day.Format("2006-01-02"), f30))
	}
	t.Logf("leaders:\n%s\ncatch-ups:\n%s", strings.Join(lines, "\n"), strings.Join(cuLines, "\n"))

	// OKLO led the 2025 run on 13 May (+96% against SPY in the next 30
	// days); CCJ was flagged as catching up to it three days later and broke
	// out itself on 27 May
	if got := fmtStockDays(episodes30(leaderDays["OKLO"])); !strings.Contains(got, "2025-05-13") {
		t.Fatalf("OKLO leader episodes %s, want one on 2025-05-13", got)
	}
	if got := firstLeader["CCJ"].Format("2006-01-02"); got != "2025-05-27" {
		t.Fatalf("CCJ's first leader breakout %s, want 2025-05-27", got)
	}
	flagged := false
	for _, c := range catchUps {
		if c.ticker == "CCJ" && c.lead == "OKLO" && c.day.Equal(day("2025-05-16")) {
			flagged = true
		}
	}
	if !flagged {
		t.Fatal("CCJ was not flagged as catching up to OKLO on 2025-05-16")
	}
	// precision, honestly: of the first catch-up flags (per leader and stock,
	// a month apart), only a third beat SPY over the next 30 days; the wins
	// sit in the two real legs of the run (May and September 2025), the
	// losses in the fades that followed
	won := 0
	for _, l := range cuLines {
		if strings.Contains(l, "next 30d +") {
			won++
		}
	}
	if len(cuLines) != 32 || won != 11 {
		t.Fatalf("catch-up flags: %d, of which %d beat SPY; want 32 and 11", len(cuLines), won)
	}
	// LEU and SMR have no SEC share count: never leaders here
	for _, tk := range []string{"LEU", "SMR"} {
		if len(leaderDays[tk]) > 0 {
			t.Fatalf("%s led without a confirmed market cap", tk)
		}
	}
	// DNN trades under $5: never a leader or a catch-up
	for _, c := range catchUps {
		if c.ticker == "DNN" {
			t.Fatalf("DNN (under $5) flagged as a catch-up on %s", c.day.Format("2006-01-02"))
		}
	}
	if len(leaderDays["DNN"]) > 0 {
		t.Fatal("DNN (under $5) led")
	}
}

// The numbers the worker's theme.* metrics must agree with on the same
// fixture (worker/tests/test_themes.py, TestStockMetricsMatchTheCore): the
// stock arithmetic is defined once, in two languages.
func TestStockNumbersPinnedForTheWorker(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	ser := loadStockFixture(t)
	spy := ser[StockKey(SPY)]
	d := day("2025-05-27")
	ccj, oklo := ser[StockKey("CCJ")], ser[StockKey("OKLO")]
	r30, _ := RelBench(ccj, spy, d, 30)
	r7, _ := RelBench(ccj, spy, d, 7)
	vr, _ := VolumeRatioTD(ccj, d)
	c, _ := Corr21(ccj, oklo, spy, d)
	ura, _ := RelBench(ser[StockKey("URA")], spy, d, 30)
	got := fmt.Sprintf("%.4f %.4f %.4f %.4f %.4f", r30, r7, vr, c, ura)
	t.Logf("CCJ rel30 rel7 vol, corr CCJ/OKLO, URA rel30 on %s: %s", d.Format("2006-01-02"), got)
	if want := pinnedStockNumbers; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

const pinnedStockNumbers = "28.0431 15.7326 1.5936 0.6000 25.6059"
