package retro

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Market is what the retro needs from the price services: a current quote
// for the daily snapshot, daily history for a subject when snapshots have
// gaps, and daily history for a benchmark coin. Tests supply fakes.
type Market interface {
	Quote(ctx context.Context, s Subject) (MarketSnapshot, error)
	History(ctx context.Context, s Subject, poolAddress string, from, to time.Time) ([]clients.DailyBar, error)
	Benchmark(ctx context.Context, coinID string, from, to time.Time) ([]clients.DailyBar, error)
}

// ErrNoQuote is returned for a subject kind the market sources do not cover.
var ErrNoQuote = fmt.Errorf("retro: no quote source for subject")

// LiveMarket is the Market on the real clients.
type LiveMarket struct {
	svc *clients.Clients
	ph  *clients.PriceHistory
}

// NewLiveMarket builds the Market from the shared clients bundle.
func NewLiveMarket(svc *clients.Clients) *LiveMarket {
	return &LiveMarket{svc: svc, ph: clients.NewPriceHistory(svc.HTTP, svc.Keys.CoinGecko)}
}

// NewMarketWith builds the Market from a clients bundle and a price history
// already pointed somewhere (tests point both at one httptest server).
func NewMarketWith(svc *clients.Clients, ph *clients.PriceHistory) *LiveMarket {
	return &LiveMarket{svc: svc, ph: ph}
}

func isTokenKind(kind string) bool {
	switch kind {
	case "token", "memecoin":
		return true
	}
	return false
}

// PriceRoute is how a subject is priced: a CoinGecko id, or a token
// address on a chain. A token is its own address; a coin is its own id;
// a protocol or a project is priced through what the mint resolver found
// (its CoinGecko id first, else its Solana mint).
type PriceRoute struct {
	CoinGeckoID string
	Chain       string
	Address     string
}

// RouteOf returns the subject's price route; ok is false when it has none.
func RouteOf(s Subject) (PriceRoute, bool) {
	switch {
	case isTokenKind(s.Kind) && s.Chain != "" && s.Identifier != "":
		return PriceRoute{Chain: s.Chain, Address: strings.TrimSpace(s.Identifier)}, true
	case s.Kind == "coin" && s.Identifier != "":
		return PriceRoute{CoinGeckoID: s.Identifier}, true
	case s.CoinGeckoID != "":
		return PriceRoute{CoinGeckoID: s.CoinGeckoID}, true
	case s.Mint != "":
		return PriceRoute{Chain: "solana", Address: s.Mint}, true
	}
	return PriceRoute{}, false
}

// Quote reads today's price, liquidity, FDV and volume: DexScreener's best
// pair for a token address, CoinGecko's market row for a coin id (see
// RouteOf). A subject with no route returns ErrNoQuote.
func (m *LiveMarket) Quote(ctx context.Context, s Subject) (MarketSnapshot, error) {
	out := MarketSnapshot{SubjectID: s.ID}
	route, ok := RouteOf(s)
	switch {
	case ok && route.Address != "":
		pairs, _, err := m.svc.DexScreener.TokenPairs(ctx, route.Chain, route.Address)
		if err != nil {
			return out, err
		}
		if len(pairs) == 0 {
			return out, fmt.Errorf("dexscreener: no pair for %s on %s", route.Address, route.Chain)
		}
		p := pairs[0]
		out.Source = "dexscreener"
		out.PoolAddress = p.PairAddress
		if price := clients.ParsePrice(p.PriceUsd); price > 0 {
			out.PriceUSD = ptr(price)
		}
		out.LiquidityUSD = ptr(p.Liquidity.Usd)
		out.Volume24hUSD = ptr(p.Volume.H24)
		if p.FDV > 0 {
			out.FDVUSD = ptr(p.FDV)
		} else if p.MarketCap > 0 {
			out.FDVUSD = ptr(p.MarketCap)
		}
		return out, nil
	case ok && route.CoinGeckoID != "":
		row, _, err := m.ph.CoinMarketNow(ctx, route.CoinGeckoID)
		if err != nil {
			return out, err
		}
		out.Source = "coingecko"
		if row.Price > 0 {
			out.PriceUSD = ptr(row.Price)
		}
		out.Volume24hUSD = ptr(row.TotalVolume)
		if row.FDV > 0 {
			out.FDVUSD = ptr(row.FDV)
		} else if row.MarketCap > 0 {
			out.FDVUSD = ptr(row.MarketCap)
		}
		return out, nil
	}
	return out, ErrNoQuote
}

// History returns daily bars for a subject: CoinGecko by coin id, else by
// contract on the chain's platform, else GeckoTerminal OHLCV for the pool
// the snapshots remembered. An empty result is not an error.
func (m *LiveMarket) History(ctx context.Context, s Subject, poolAddress string, from, to time.Time) ([]clients.DailyBar, error) {
	var firstErr error
	route, ok := RouteOf(s)
	if !ok {
		return nil, ErrNoQuote
	}
	if route.CoinGeckoID != "" {
		bars, _, err := m.ph.CoinRange(ctx, route.CoinGeckoID, from, to)
		if err == nil && len(bars) > 0 {
			return bars, nil
		}
		firstErr = err
	}
	if route.Address != "" {
		if platform := clients.CoinGeckoPlatform(route.Chain); platform != "" {
			bars, _, err := m.ph.ContractRange(ctx, platform, route.Address, from, to)
			if err == nil && len(bars) > 0 {
				return bars, nil
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		if network := clients.GeckoTerminalNetwork(route.Chain); network != "" && poolAddress != "" {
			days := int(to.Sub(from).Hours()/24) + 2
			bars, _, err := m.ph.PoolOHLCV(ctx, network, poolAddress, to.Add(24*time.Hour), days)
			if err == nil {
				return bars, nil
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return nil, firstErr
}

// Benchmark returns daily bars for a benchmark coin id.
func (m *LiveMarket) Benchmark(ctx context.Context, coinID string, from, to time.Time) ([]clients.DailyBar, error) {
	bars, _, err := m.ph.CoinRange(ctx, coinID, from, to)
	return bars, err
}

var _ Market = (*LiveMarket)(nil)
