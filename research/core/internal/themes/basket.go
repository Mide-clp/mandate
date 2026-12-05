package themes

// The basket's numbers on any day, from Mandate's own history: what the
// worker's theme.* metrics read (worker/worker/themes/metrics.py), here for
// the daily review (how each moved over 7 days), the loose condition check
// (90 days of a condition's figure) and the trend radar. Nothing here calls
// a service.

import (
	"context"
	"sort"
	"time"
)

// BasketReading is a basket on one day: the median member's 30 and 7 day
// move against the benchmark, breadth (the percent of members up more than
// the market's bar over 30 days) and the members' volume, a week against a
// month (crypto 7 over 30 days, stocks 5 over 21 trading days).
type BasketReading struct {
	Day        time.Time `json:"day"`
	Basket30   float64   `json:"basket_30d"`
	Basket7    float64   `json:"basket_7d"`
	Breadth    float64   `json:"breadth_30d"`
	VolRatio   float64   `json:"volume_ratio"`
	Has30      bool      `json:"-"`
	Has7       bool      `json:"-"`
	HasVol     bool      `json:"-"`
	Members    int       `json:"members"`
	SmallLead  float64   `json:"small_lead_7d"` // the smaller half's median 7 day move minus the larger half's
	HasSmall   bool      `json:"-"`
	MarketCaps float64   `json:"market_cap"` // the members' summed market cap that day
}

// UpBar is how far a member must be ahead of the benchmark over 30 days to
// count toward breadth: 10% for coins, 5% for stocks (metrics.py up_bar).
func UpBar(market string) float64 {
	if market == "stocks" {
		return 5
	}
	return 10
}

// BasketAt reads the basket on day. A member with no reading that day is
// left out of the medians; Members counts those with a 30 day move.
func BasketAt(market string, members map[string]Series, bench Series, day time.Time) BasketReading {
	m := MeasureOf(market)
	ids := keys(members)
	sort.Strings(ids)
	ns := make([]CoinNumbers, 0, len(ids))
	vols := make([][2]float64, 0, len(ids))
	for _, id := range ids {
		s := members[id]
		ns = append(ns, m.Numbers(id, s, bench, day))
		if a, b, ok := basketVolumes(market, s, day); ok {
			vols = append(vols, [2]float64{a, b})
		}
	}
	r := BasketOf(market, ns, vols)
	r.Day = day
	return r
}

// BasketOf is the basket over members' numbers and their week and month
// mean volumes (the radar passes CoinGecko's own moves for a member with no
// history yet).
func BasketOf(market string, ns []CoinNumbers, vols [][2]float64) BasketReading {
	var r BasketReading
	var r30, r7 []float64
	type sized struct{ cap, r7 float64 }
	var sz []sized
	up := 0
	for _, n := range ns {
		if n.Has30 {
			r30 = append(r30, n.RelBTC30)
			if n.RelBTC30 > UpBar(market) {
				up++
			}
		}
		if n.Has7 {
			r7 = append(r7, n.RelBTC7)
			if n.MarketCap > 0 {
				sz = append(sz, sized{n.MarketCap, n.RelBTC7})
			}
		}
		if n.MarketCap > 0 {
			r.MarketCaps += n.MarketCap
		}
	}
	var short, long float64
	for _, v := range vols {
		short, long = short+v[0], long+v[1]
	}
	if med, ok := Median(r30); ok {
		r.Basket30, r.Has30, r.Members = med, true, len(r30)
		r.Breadth = 100 * float64(up) / float64(len(r30))
	}
	if med, ok := Median(r7); ok {
		r.Basket7, r.Has7 = med, true
	}
	if len(vols) > 0 && long > 0 {
		r.VolRatio, r.HasVol = short/long, true
	}
	if len(sz) >= 4 {
		sort.Slice(sz, func(i, j int) bool { return sz[i].cap < sz[j].cap })
		half := len(sz) / 2
		var small, large []float64
		for i, x := range sz {
			if i < half {
				small = append(small, x.r7)
			} else {
				large = append(large, x.r7)
			}
		}
		a, _ := Median(small)
		b, _ := Median(large)
		r.SmallLead, r.HasSmall = a-b, true
	}
	return r
}

// basketVolumes is one member's week and month mean volume ending day.
func basketVolumes(market string, s Series, day time.Time) (short, long float64, ok bool) {
	if market == "stocks" {
		i := s.index(day)
		if i < 0 {
			return 0, 0, false
		}
		a, ok1 := meanLastBars(s, i, StockShortBars)
		b, ok2 := meanLastBars(s, i, StockLongBars)
		return a, b, ok1 && ok2
	}
	a, ok1 := meanVolume(s, day, 7)
	b, ok2 := meanVolume(s, day, 30)
	return a, b, ok1 && ok2
}

// BasketDays reads the basket on each of the last n days ending day,
// oldest first, skipping a day the benchmark has no bar (a weekend for
// stocks).
func BasketDays(market string, members map[string]Series, bench Series, day time.Time, n int) []BasketReading {
	var out []BasketReading
	for k := n - 1; k >= 0; k-- {
		d := back(day, k)
		if _, ok := bench.At(d); !ok {
			continue
		}
		out = append(out, BasketAt(market, members, bench, d))
	}
	return out
}

// ThemeSeries loads a theme's live members (excluded ones left out) and its
// benchmark since a day, with the newest day the benchmark has.
func ThemeSeries(ctx context.Context, q DB, t Theme, since time.Time) (map[string]Series, Series, time.Time, error) {
	ms, err := Members(ctx, q, t.ID, false)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	var ids []string
	for _, m := range ms {
		if m.Role != string(Exclude) {
			ids = append(ids, m.Coin)
		}
	}
	bench := BenchID(t.Market)
	ser, err := LoadSeries(ctx, q, append(ids, bench), since)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	b := ser[bench]
	delete(ser, bench)
	last, ok := b.Last()
	if !ok {
		return ser, b, time.Time{}, nil
	}
	return ser, b, last.Day, nil
}

// MetricHistory is a theme metric's daily readings over the readings, as
// the loose check takes them; nil for a metric the basket does not give.
func MetricHistory(metric string, days []BasketReading) []float64 {
	var out []float64
	for _, r := range days {
		switch metric {
		case "theme.basket_rel_btc_30d", "theme.basket_rel_spy_30d":
			if r.Has30 {
				out = append(out, r.Basket30)
			}
		case "theme.basket_rel_btc_7d", "theme.basket_rel_spy_7d":
			if r.Has7 {
				out = append(out, r.Basket7)
			}
		case "theme.breadth_30d":
			if r.Has30 {
				out = append(out, r.Breadth)
			}
		case "theme.volume_ratio_7v30":
			if r.HasVol {
				out = append(out, r.VolRatio)
			}
		default:
			return nil
		}
	}
	return out
}
