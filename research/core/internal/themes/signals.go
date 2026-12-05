// Package themes finds market narratives: several
// coins moving together against BTC for one reason, as ZEC and then NEAR did
// on privacy in 2026. A daily scan with no AI reads CoinGecko categories and
// member prices into Mandate's own history, fires six signals, ranks the
// coins that express a theme (leader, catch-up, picks and shovels) and asks
// for at most a few cheap drafts a day. A theme is a subjects row of kind
// 'theme' whose thesis is an ordinary thesis with ordinary predicates, so the
// existing monitor checks it every night; this package derives the theme's
// status from those checks.
//
// Every number is relative to BTC (coin price over BTC price), because a
// whole market rally is not a theme. The definitions are shared with the
// worker's theme.* metrics (worker/worker/themes/metrics.py); a test on the
// recorded privacy fixture keeps the two in step.
package themes

import (
	"math"
	"sort"
	"time"
)

// Bar is one day of a coin.
type Bar struct {
	Day       time.Time
	Price     float64
	MarketCap float64
	Volume    float64
}

// Series is a coin's days, oldest first, one bar per day.
type Series []Bar

// index returns the position of day in s, or -1.
func (s Series) index(day time.Time) int {
	i := sort.Search(len(s), func(i int) bool { return !s[i].Day.Before(day) })
	if i < len(s) && s[i].Day.Equal(day) {
		return i
	}
	return -1
}

// At is the bar on day, if there is one.
func (s Series) At(day time.Time) (Bar, bool) {
	if i := s.index(day); i >= 0 {
		return s[i], true
	}
	return Bar{}, false
}

// Last is the newest bar.
func (s Series) Last() (Bar, bool) {
	if len(s) == 0 {
		return Bar{}, false
	}
	return s[len(s)-1], true
}

// Day truncates t to its UTC day.
func Day(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func back(day time.Time, n int) time.Time { return day.AddDate(0, 0, -n) }

// RelBTC is the coin's n day return against BTC at day, in percent:
// ((P_D / P_{D-n}) / (B_D / B_{D-n}) - 1) * 100.
func RelBTC(coin, btc Series, day time.Time, n int) (float64, bool) {
	p1, ok1 := coin.At(day)
	p0, ok0 := coin.At(back(day, n))
	b1, ok2 := btc.At(day)
	b0, ok3 := btc.At(back(day, n))
	if !ok0 || !ok1 || !ok2 || !ok3 || p0.Price <= 0 || b0.Price <= 0 || b1.Price <= 0 {
		return 0, false
	}
	return ((p1.Price/p0.Price)/(b1.Price/b0.Price) - 1) * 100, true
}

// meanVolume is the average volume over the n days ending at day; every day
// must be there.
func meanVolume(s Series, day time.Time, n int) (float64, bool) {
	sum := 0.0
	for k := 0; k < n; k++ {
		b, ok := s.At(back(day, k))
		if !ok {
			return 0, false
		}
		sum += b.Volume
	}
	return sum / float64(n), true
}

// VolumeRatio is the last 7 days' average volume over the last 30 days'.
func VolumeRatio(s Series, day time.Time) (float64, bool) {
	v7, ok1 := meanVolume(s, day, 7)
	v30, ok2 := meanVolume(s, day, 30)
	if !ok1 || !ok2 || v30 <= 0 {
		return 0, false
	}
	return v7 / v30, true
}

// relReturns is the n daily log returns ending at day of the coin over BTC.
func relReturns(coin, btc Series, day time.Time, n int) ([]float64, bool) {
	out := make([]float64, 0, n)
	for k := n - 1; k >= 0; k-- {
		d := back(day, k)
		p1, ok1 := coin.At(d)
		p0, ok0 := coin.At(back(d, 1))
		b1, ok2 := btc.At(d)
		b0, ok3 := btc.At(back(d, 1))
		if !ok0 || !ok1 || !ok2 || !ok3 || p0.Price <= 0 || p1.Price <= 0 || b0.Price <= 0 || b1.Price <= 0 {
			return nil, false
		}
		out = append(out, math.Log(p1.Price/p0.Price)-math.Log(b1.Price/b0.Price))
	}
	return out, true
}

// Corr30 is the Pearson correlation of the two coins' daily BTC relative
// log returns over the 30 days ending at day.
func Corr30(a, b, btc Series, day time.Time) (float64, bool) {
	x, ok1 := relReturns(a, btc, day, 30)
	y, ok2 := relReturns(b, btc, day, 30)
	if !ok1 || !ok2 {
		return 0, false
	}
	return pearson(x, y)
}

func pearson(x, y []float64) (float64, bool) {
	n := float64(len(x))
	if len(x) < 3 || len(x) != len(y) {
		return 0, false
	}
	var mx, my float64
	for i := range x {
		mx += x[i]
		my += y[i]
	}
	mx, my = mx/n, my/n
	var sxy, sx, sy float64
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sx += (x[i] - mx) * (x[i] - mx)
		sy += (y[i] - my) * (y[i] - my)
	}
	if sx == 0 || sy == 0 {
		return 0, false
	}
	return sxy / math.Sqrt(sx*sy), true
}

// Median of xs (equal weighted); false for none.
func Median(xs []float64) (float64, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	m := len(c) / 2
	if len(c)%2 == 1 {
		return c[m], true
	}
	return (c[m-1] + c[m]) / 2, true
}

// Thresholds are the detector's knobs (Settings, section Themes).
type Thresholds struct {
	LeaderRelBTC   float64 // percent over 30 days, default 30
	LeaderVolRatio float64 // default 1.5
	LeaderMinMcap  float64 // USD, default 1e9
	BreadthMedian  float64 // percent, default 20
	CategoryShare  float64 // percent rise in share over 30 days, default 25
	CatchUpCorr    float64 // default 0.4
	CatchUpMinMcap float64 // default 50M
	CatchUpMinVol  float64 // default 5M a day
	// BreadthUp is the move a member needs to count as up (crypto: 10).
	BreadthUp float64
	// Floors the crypto rules leave at 0: a leader's and a catch-up's
	// least price, and a leader's least volume (stocks: 20 day dollar volume).
	LeaderMinPrice  float64
	LeaderMinVol    float64
	CatchUpMinPrice float64

	// Stocks, measured against SPY.
	StockETFRel              float64 // ETF ahead of SPY over 30 days, percent, default 10
	StockETFVolRatio         float64 // ETF dollar volume, 5 over 21 trading days, default 1.3
	StockETFMinDollarVol     float64 // ETF 20 day dollar volume, default $20M
	StockLeaderRel           float64 // stock ahead of SPY over 30 days, percent, default 25
	StockLeaderVolRatio      float64 // default 1.5
	StockLeaderMinMcap       float64 // default $2B
	StockLeaderMinDollarVol  float64 // 20 day average, default $20M
	StockMinPrice            float64 // default $5
	StockBreadthMedian       float64 // median holding ahead of SPY, percent, default 5
	StockCatchUpMinMcap      float64 // the stock safety floor, default $300M
	StockCatchUpMinDollarVol float64 // the stock safety floor, default $5M
	StockEarningsBeatPct     float64 // EPS above estimate, percent, default 5
	StockEarningsReaction    float64 // two session move against SPY, percent, default 4
	StockEarningsCluster     int     // beats in one ETF within 14 days, default 3
}

// Defaults are the default thresholds, crypto and stock, editable in
// Settings.
var Defaults = Thresholds{LeaderRelBTC: 30, LeaderVolRatio: 1.5, LeaderMinMcap: 1e9, BreadthMedian: 20, CategoryShare: 25,
	CatchUpCorr: 0.4, CatchUpMinMcap: 50e6, CatchUpMinVol: 5e6, BreadthUp: 10,
	StockETFRel: 10, StockETFVolRatio: 1.3, StockETFMinDollarVol: 20e6, StockLeaderRel: 25, StockLeaderVolRatio: 1.5,
	StockLeaderMinMcap: 2e9, StockLeaderMinDollarVol: 20e6, StockMinPrice: 5, StockBreadthMedian: 5,
	StockCatchUpMinMcap: 300e6, StockCatchUpMinDollarVol: 5e6, StockEarningsBeatPct: 5, StockEarningsReaction: 4, StockEarningsCluster: 3}

// CoinNumbers are one member's numbers on a day.
type CoinNumbers struct {
	ID         string  `json:"coingecko_id"`
	RelBTC30   float64 `json:"rel_btc_30d"`
	RelBTC7    float64 `json:"rel_btc_7d"`
	Has30      bool    `json:"-"`
	Has7       bool    `json:"-"`
	VolRatio   float64 `json:"vol_ratio"`
	HasVol     bool    `json:"-"`
	MarketCap  float64 `json:"market_cap"`
	Volume     float64 `json:"volume_24h"`
	CorrLeader float64 `json:"corr_leader"`
	HasCorr    bool    `json:"-"`
	Price      float64 `json:"price_usd"`
	// Bench is what the moves are against: "" or BTC for coins, SPY for stocks.
	Bench string `json:"-"`
}

// Numbers reads one coin on day.
func Numbers(id string, coin, btc Series, day time.Time) CoinNumbers {
	n := CoinNumbers{ID: id}
	n.RelBTC30, n.Has30 = RelBTC(coin, btc, day, 30)
	n.RelBTC7, n.Has7 = RelBTC(coin, btc, day, 7)
	n.VolRatio, n.HasVol = VolumeRatio(coin, day)
	if b, ok := coin.At(day); ok {
		n.MarketCap, n.Volume, n.Price = b.MarketCap, b.Volume, b.Price
	}
	return n
}

// LeaderFires is the leader breakout rule on one coin's numbers: above the
// market cap floor, at least the threshold ahead of BTC over 30 days, and
// trading at least the volume ratio over its month.
func LeaderFires(n CoinNumbers, t Thresholds) bool {
	return n.Has30 && n.HasVol && n.MarketCap >= t.LeaderMinMcap && n.RelBTC30 >= t.LeaderRelBTC && n.VolRatio >= t.LeaderVolRatio &&
		n.Price >= t.LeaderMinPrice && n.Volume >= t.LeaderMinVol
}

// Breadth is the confirmation signal over a basket: the median member's 30
// day return against BTC and the share of members more than 10 percent
// ahead of BTC. Fires when the median reaches the threshold and at least
// half the members are up 10 percent.
type Breadth struct {
	Median  float64 `json:"median_rel_btc_30d"`
	Share   float64 `json:"breadth_30d"`
	Members int     `json:"members"`
	Fires   bool    `json:"fires"`
}

// BasketBreadth computes Breadth over members' numbers.
func BasketBreadth(ns []CoinNumbers, t Thresholds) (Breadth, bool) {
	var rel []float64
	up := 0
	bar := t.BreadthUp
	if bar == 0 {
		bar = 10
	}
	for _, n := range ns {
		if !n.Has30 {
			continue
		}
		rel = append(rel, n.RelBTC30)
		if n.RelBTC30 > bar {
			up++
		}
	}
	med, ok := Median(rel)
	if !ok {
		return Breadth{}, false
	}
	b := Breadth{Median: med, Share: 100 * float64(up) / float64(len(rel)), Members: len(rel)}
	b.Fires = len(rel) >= 3 && med >= t.BreadthMedian && b.Share >= 50
	return b, true
}

// Role is a member's part in a theme.
type Role string

const (
	Leader  Role = "leader"
	CatchUp Role = "catch_up"
	Shovel  Role = "shovel"
	Member  Role = "member"
	Exclude Role = "excluded"
)

// Ranked is one member with its role and rank.
type Ranked struct {
	CoinNumbers
	Role   Role   `json:"role"`
	Rank   int    `json:"rank"`
	Reason string `json:"reason"`
}

// Most of each role per theme.
const (
	MaxLeaders  = 2
	MaxCatchUps = 5
	MaxShovels  = 3
)

// Rank orders a basket's members on day: leaders are the coins whose leader
// rule fires, largest market cap with the strongest move first (at most 2;
// with none firing, the largest coin with the strongest positive 30 day move
// above the floor leads); catch-ups are members whose returns follow the
// leader's (correlation above 0.4), at less than half its move, with market
// cap and volume above the floors (at most 5, highest correlation first);
// the rest are plain members.
func Rank(series map[string]Series, btc Series, day time.Time, t Thresholds, symbol func(string) string) []Ranked {
	return RankBy(CryptoMeasure, series, btc, day, t, symbol)
}

// RankBy is Rank with a market's measure: the stock arithmetic against SPY
// reads its thresholds from t.ForStocks().
func RankBy(m Measure, series map[string]Series, btc Series, day time.Time, t Thresholds, symbol func(string) string) []Ranked {
	if symbol == nil {
		symbol = func(id string) string { return id }
	}
	var all []Ranked
	for id, s := range series {
		all = append(all, Ranked{CoinNumbers: m.Numbers(id, s, btc, day), Role: Member})
	}
	// strongest leader first: firing coins by market cap times move
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		fa, fb := LeaderFires(a.CoinNumbers, t), LeaderFires(b.CoinNumbers, t)
		if fa != fb {
			return fa
		}
		if a.RelBTC30 != b.RelBTC30 {
			return a.RelBTC30 > b.RelBTC30
		}
		return a.ID < b.ID
	})
	var leaders []int
	for i := range all {
		if len(leaders) < MaxLeaders && LeaderFires(all[i].CoinNumbers, t) {
			all[i].Role = Leader
			leaders = append(leaders, i)
		}
	}
	if len(leaders) == 0 {
		return finish(all)
	}
	lead := all[leaders[0]]
	for i := range all {
		if all[i].Role == Leader {
			all[i].Reason = leaderReason(symbol(all[i].ID), all[i].CoinNumbers)
			continue
		}
		c, ok := m.Corr(series[all[i].ID], series[lead.ID], btc, day)
		all[i].CorrLeader, all[i].HasCorr = c, ok
	}
	var cands []int
	for i := range all {
		n := all[i].CoinNumbers
		if all[i].Role != Member || !n.HasCorr || !n.Has30 {
			continue
		}
		if IsCatchUp(n, lead.CoinNumbers, t) {
			cands = append(cands, i)
		}
	}
	sort.Slice(cands, func(i, j int) bool { return all[cands[i]].CorrLeader > all[cands[j]].CorrLeader })
	for k, i := range cands {
		if k >= MaxCatchUps {
			break
		}
		all[i].Role = CatchUp
		all[i].Reason = catchUpReason(symbol(all[i].ID), symbol(lead.ID), all[i].CoinNumbers, lead.CoinNumbers)
	}
	return finish(all)
}

func finish(all []Ranked) []Ranked {
	order := map[Role]int{Leader: 0, CatchUp: 1, Shovel: 2, Member: 3, Exclude: 4}
	sort.SliceStable(all, func(i, j int) bool {
		if order[all[i].Role] != order[all[j].Role] {
			return order[all[i].Role] < order[all[j].Role]
		}
		return false
	})
	for i := range all {
		all[i].Rank = i + 1
	}
	return all
}

// IsCatchUp applies the catch-up rule to one coin against a leader.
func IsCatchUp(coin, lead CoinNumbers, t Thresholds) bool {
	return coin.HasCorr && coin.Has30 && lead.Has30 && coin.CorrLeader > t.CatchUpCorr && coin.RelBTC30 < lead.RelBTC30/2 &&
		coin.MarketCap > t.CatchUpMinMcap && coin.Volume > t.CatchUpMinVol && coin.Price >= t.CatchUpMinPrice
}

// CategoryShare is the category breakout: the category's share of the whole
// market up at least the threshold over 30 days, with its 7 day volume at
// least 1.5 times its 30 day volume. Inputs are by day.
type CategoryDay struct {
	Day       time.Time
	MarketCap float64
	Volume    float64
	Total     float64 // the whole market's cap that day
}

// CategoryBreakout reads 31 or more days of one category's snapshots
// (oldest first). It returns the share change and volume ratio.
func CategoryBreakout(days []CategoryDay, at time.Time, t Thresholds) (shareChange, volRatio float64, fires, ok bool) {
	by := map[time.Time]CategoryDay{}
	for _, d := range days {
		by[Day(d.Day)] = d
	}
	now, ok1 := by[at]
	then, ok2 := by[back(at, 30)]
	if !ok1 || !ok2 || now.Total <= 0 || then.Total <= 0 || then.MarketCap <= 0 {
		return 0, 0, false, false
	}
	shareChange = ((now.MarketCap/now.Total)/(then.MarketCap/then.Total) - 1) * 100
	var v7, v30 float64
	for k := 0; k < 30; k++ {
		d, ok := by[back(at, k)]
		if !ok {
			return shareChange, 0, false, false
		}
		v30 += d.Volume
		if k < 7 {
			v7 += d.Volume
		}
	}
	if v30 <= 0 {
		return shareChange, 0, false, false
	}
	volRatio = (v7 / 7) / (v30 / 30)
	return shareChange, volRatio, shareChange >= t.CategoryShare && volRatio >= 1.5, true
}

// TVLRotation: a DefiLlama category's TVL up at least 30 percent in 30 days
// while total DeFi TVL moved less than 10 percent either way.
func TVLRotation(catNow, catThen, totalNow, totalThen float64) (change float64, fires bool) {
	if catThen <= 0 || totalThen <= 0 {
		return 0, false
	}
	change = (catNow/catThen - 1) * 100
	total := (totalNow/totalThen - 1) * 100
	return change, change >= 30 && math.Abs(total) < 10
}

// NewsVelocity is articles a day over the last 7 days against the last 28
// (counts by day, oldest first, ending today). Fires at 2 or more.
func NewsVelocity(counts []float64) (ratio float64, fires, ok bool) {
	if len(counts) < 28 {
		return 0, false, false
	}
	c := counts[len(counts)-28:]
	var s7, s28 float64
	for i, v := range c {
		s28 += v
		if i >= 21 {
			s7 += v
		}
	}
	if s28 <= 0 {
		return 0, false, false
	}
	ratio = (s7 / 7) / (s28 / 28)
	return ratio, ratio >= 2, true
}

func pct(x float64) string {
	sign := "+"
	if x < 0 {
		sign = ""
	}
	return sign + trim(x, 0) + "%"
}

func trim(x float64, places int) string {
	p := math.Pow(10, float64(places))
	v := math.Round(x*p) / p
	return formatFloat(v, places)
}
