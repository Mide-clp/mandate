package prices

import (
	"strings"
	"testing"
	"time"
)

// CoinMarketCap's daily history draws the line only when no source gave
// one, names itself, and leaves the live price to the marks.
func TestHistoryFallback(t *testing.T) {
	day := 24 * time.Hour
	start := time.Now().UTC().Add(-200 * day)
	var pts []Point
	for i := 0; i < 200; i++ {
		pts = append(pts, Point{T: start.Add(time.Duration(i) * day).UnixMilli(), V: 1 + float64(i)/100})
	}
	v := MarketView{Primary: "price", Change: map[string]*float64{}, Series: map[string][]Point{}, Covered: map[string]bool{}}
	History(&v, pts, "CoinMarketCap daily history (coinmarketcap.com/currencies/coin-a)")
	if len(v.Series) == 0 || len(v.Ranges) == 0 || !strings.Contains(v.Source, "coin-a") || v.PriceUSD != nil {
		t.Fatalf("history: ranges %v source %q price %v", v.Ranges, v.Source, v.PriceUSD)
	}
	if !strings.Contains(strings.Join(v.Notes, " "), "CoinMarketCap's daily history") {
		t.Fatalf("notes: %v", v.Notes)
	}
	had := MarketView{Primary: "price", Series: map[string][]Point{"7d": {{T: 1, V: 1}, {T: 2, V: 2}}}, Change: map[string]*float64{}, Covered: map[string]bool{}}
	History(&had, pts, "x")
	if had.Source != "" || len(had.Notes) != 0 {
		t.Fatal("a source's line was replaced")
	}
}
