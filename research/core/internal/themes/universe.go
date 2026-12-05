package themes

import (
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/equity"
)

// The stock market's themes: a curated list
// of liquid US sector and thematic ETFs is the yardstick, as CoinGecko's
// categories are for coins. The list lives in core/internal/equity/etfs.go
// (the daily portfolio review reads it too); these are its names here.

// ETF is one yardstick.
type ETF = equity.ETF

// Benchmarks for stock themes.
const (
	SPY = equity.SPY
	QQQ = equity.QQQ
)

// StockETFs is the curated universe.
var StockETFs = equity.StockETFs

// ETFByTicker finds a curated ETF.
func ETFByTicker(t string) (ETF, bool) { return equity.ETFByTicker(t) }

// IsYardstick reports a ticker the themes use as a benchmark or yardstick:
// never a member.
func IsYardstick(t string) bool { return equity.IsYardstick(t) }

// The stock members' keys in theme_member_daily and theme_members share the
// coingecko_id column with coins, prefixed so a ticker can never collide
// with a CoinGecko id: "us:NVDA". Share classes use EDGAR's hyphen (BRK-B).
const stockPrefix = "us:"

// StockKey is a ticker's member key.
func StockKey(ticker string) string {
	return stockPrefix + strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(ticker)), ".", "-")
}

// IsStockKey reports a stock member key.
func IsStockKey(id string) bool { return strings.HasPrefix(id, stockPrefix) }

// TickerOf is the ticker in a stock key ("" for a coin id).
func TickerOf(id string) string {
	if !IsStockKey(id) {
		return ""
	}
	return strings.TrimPrefix(id, stockPrefix)
}

// ETFCategory is a stock theme's category id ("etf:URA").
func ETFCategory(t string) string { return "etf:" + strings.ToUpper(t) }

// ETFOfCategory reads it back ("" for a CoinGecko category).
func ETFOfCategory(cat string) string {
	if !strings.HasPrefix(cat, "etf:") {
		return ""
	}
	return strings.TrimPrefix(cat, "etf:")
}

// BenchID is the theme_member_daily key of a theme's benchmark.
func BenchID(market string) string {
	if market == "stocks" {
		return StockKey(SPY)
	}
	return BTC
}

// BenchLabel is how sentences name the benchmark.
func BenchLabel(market string) string {
	if market == "stocks" {
		return SPY
	}
	return "BTC"
}
