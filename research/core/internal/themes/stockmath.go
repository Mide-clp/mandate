package themes

import (
	"math"
	"sort"
	"time"
)

// Stock arithmetic. Coins trade every day, so the crypto numbers count
// calendar days and need a bar on each. Stocks trade on weekdays outside
// holidays, so the stock numbers are:
//
//   - a return over N days: the close on day D (a day both the stock and
//     the benchmark traded) against the close on the last trading day at or
//     before D-N, for both (at most 5 days earlier: a long halt makes it
//     unavailable);
//   - the volume ratio: the average dollar volume of the last 5 trading days
//     over the last 21 (a week over a month, as the crypto 7 over 30 days);
//   - the correlation: the 21 daily log returns over the benchmark's
//     trading days ending D, each against the benchmark (a month).
//
// The worker's metrics (worker/worker/themes/metrics.py, the _td functions)
// compute the same numbers; a test on the recorded uranium fixture pins both.

// StockLookbackTolerance is how many calendar days before D-N the earlier
// close may be.
const StockLookbackTolerance = 5

// Trading-day windows of the stock volume ratio and correlation.
const (
	StockShortBars = 5
	StockLongBars  = 21
	StockCorrBars  = 21
)

// AtOrBefore is the bar on the newest day at or before d, at most tol
// calendar days earlier, and its index.
func (s Series) AtOrBefore(d time.Time, tol int) (Bar, int, bool) {
	i := sort.Search(len(s), func(i int) bool { return s[i].Day.After(d) }) - 1
	if i < 0 || d.Sub(s[i].Day) > time.Duration(tol)*24*time.Hour {
		return Bar{}, -1, false
	}
	return s[i], i, true
}

// RelBench is the stock's N day return against the benchmark at day, in
// percent: ((P_D / P_{D-N}) / (B_D / B_{D-N}) - 1) * 100, with D-N read as
// the last close at or before it.
func RelBench(s, bench Series, day time.Time, n int) (float64, bool) {
	p1, ok1 := s.At(day)
	b1, ok2 := bench.At(day)
	p0, _, ok3 := s.AtOrBefore(back(day, n), StockLookbackTolerance)
	b0, _, ok4 := bench.AtOrBefore(back(day, n), StockLookbackTolerance)
	if !ok1 || !ok2 || !ok3 || !ok4 || p0.Price <= 0 || b0.Price <= 0 || b1.Price <= 0 {
		return 0, false
	}
	return ((p1.Price/p0.Price)/(b1.Price/b0.Price) - 1) * 100, true
}

func meanLastBars(s Series, i, n int) (float64, bool) {
	if i < n-1 {
		return 0, false
	}
	sum := 0.0
	for k := i - n + 1; k <= i; k++ {
		sum += s[k].Volume
	}
	return sum / float64(n), true
}

// VolumeRatioTD is the last 5 trading days' average dollar volume over the
// last 21's, ending on day (which must be a trading day of s).
func VolumeRatioTD(s Series, day time.Time) (float64, bool) {
	i := s.index(day)
	if i < 0 {
		return 0, false
	}
	short, ok1 := meanLastBars(s, i, StockShortBars)
	long, ok2 := meanLastBars(s, i, StockLongBars)
	if !ok1 || !ok2 || long <= 0 {
		return 0, false
	}
	return short / long, true
}

// DollarVolume20 is the average dollar volume of the 20 trading days ending day.
func DollarVolume20(s Series, day time.Time) (float64, bool) {
	i := s.index(day)
	if i < 0 {
		return 0, false
	}
	return meanLastBars(s, i, 20)
}

// relReturnsTD is the n daily log returns of s against the benchmark over
// the benchmark's n trading days ending day; s needs a bar on each of them
// and on the day before the first.
func relReturnsTD(s, bench Series, day time.Time, n int) ([]float64, bool) {
	j := bench.index(day)
	if j < n {
		return nil, false
	}
	out := make([]float64, 0, n)
	for k := j - n + 1; k <= j; k++ {
		d1, d0 := bench[k].Day, bench[k-1].Day
		p1, ok1 := s.At(d1)
		p0, ok0 := s.At(d0)
		if !ok0 || !ok1 || p0.Price <= 0 || p1.Price <= 0 || bench[k-1].Price <= 0 || bench[k].Price <= 0 {
			return nil, false
		}
		out = append(out, math.Log(p1.Price/p0.Price)-math.Log(bench[k].Price/bench[k-1].Price))
	}
	return out, true
}

// Corr21 is the Pearson correlation of two stocks' 21 daily log returns
// against the benchmark ending day.
func Corr21(a, b, bench Series, day time.Time) (float64, bool) {
	x, ok1 := relReturnsTD(a, bench, day, StockCorrBars)
	y, ok2 := relReturnsTD(b, bench, day, StockCorrBars)
	if !ok1 || !ok2 {
		return 0, false
	}
	return pearson(x, y)
}

// StockNumbers reads one stock on day against the benchmark: 30 and 7 day
// moves, the volume ratio, the market cap stored with the bar (SEC shares
// outstanding times the close; 0 when unknown), the 20 day dollar volume as
// its volume, and the close.
func StockNumbers(id string, s, bench Series, day time.Time) CoinNumbers {
	n := CoinNumbers{ID: id, Bench: SPY}
	n.RelBTC30, n.Has30 = RelBench(s, bench, day, 30)
	n.RelBTC7, n.Has7 = RelBench(s, bench, day, 7)
	n.VolRatio, n.HasVol = VolumeRatioTD(s, day)
	if b, ok := s.At(day); ok {
		n.MarketCap, n.Price = b.MarketCap, b.Price
	}
	n.Volume, _ = DollarVolume20(s, day)
	return n
}

// Measure is how a market's numbers are read: the crypto arithmetic over
// calendar days against BTC, or the stock arithmetic over trading days
// against SPY.
type Measure struct {
	Bench   string
	Numbers func(id string, s, bench Series, day time.Time) CoinNumbers
	Corr    func(a, b, bench Series, day time.Time) (float64, bool)
}

// CryptoMeasure and StockMeasure are the two markets.
var (
	CryptoMeasure = Measure{Bench: "BTC", Numbers: Numbers, Corr: Corr30}
	StockMeasure  = Measure{Bench: SPY, Numbers: StockNumbers, Corr: Corr21}
)

// MeasureOf is a market's measure.
func MeasureOf(market string) Measure {
	if market == "stocks" {
		return StockMeasure
	}
	return CryptoMeasure
}

// ETFBreakout is the stock themes' first signal: the ETF ahead of SPY by at
// least the threshold over 30 days on at least the volume ratio (5 over 21
// trading days); a technology ETF must also be ahead of QQQ, so a Nasdaq
// rally alone is not a theme.
type ETFBreakout struct {
	ETF      string  `json:"etf"`
	RelSPY30 float64 `json:"rel_spy_30d"`
	RelSPY7  float64 `json:"rel_spy_7d"`
	RelQQQ30 float64 `json:"rel_qqq_30d,omitempty"`
	HasQQQ   bool    `json:"-"`
	VolRatio float64 `json:"vol_ratio"`
	DollarV  float64 `json:"dollar_volume_20d"`
	Fires    bool    `json:"fires"`
}

// ReadETF measures one ETF on day.
func ReadETF(e ETF, s, spy, qqq Series, day time.Time, t Thresholds) (ETFBreakout, bool) {
	out := ETFBreakout{ETF: e.Ticker}
	var ok bool
	if out.RelSPY30, ok = RelBench(s, spy, day, 30); !ok {
		return out, false
	}
	out.RelSPY7, _ = RelBench(s, spy, day, 7)
	vr, okv := VolumeRatioTD(s, day)
	out.VolRatio = vr
	out.DollarV, _ = DollarVolume20(s, day)
	if e.Tech {
		out.RelQQQ30, out.HasQQQ = RelBench(s, qqq, day, 30)
	}
	out.Fires = okv && out.RelSPY30 >= t.StockETFRel && vr >= t.StockETFVolRatio && out.DollarV >= t.StockETFMinDollarVol &&
		(!e.Tech || (out.HasQQQ && out.RelQQQ30 > 0))
	return out, true
}

// ForStocks is the thresholds the shared rules (LeaderFires, the catch-up
// rule, breadth) read for stocks.
func (t Thresholds) ForStocks() Thresholds {
	s := t
	s.LeaderRelBTC, s.LeaderVolRatio, s.LeaderMinMcap = t.StockLeaderRel, t.StockLeaderVolRatio, t.StockLeaderMinMcap
	s.LeaderMinPrice, s.LeaderMinVol = t.StockMinPrice, t.StockLeaderMinDollarVol
	s.BreadthMedian, s.BreadthUp = t.StockBreadthMedian, t.StockBreadthMedian
	s.CatchUpMinMcap, s.CatchUpMinVol, s.CatchUpMinPrice = t.StockCatchUpMinMcap, t.StockCatchUpMinDollarVol, t.StockMinPrice
	return s
}
