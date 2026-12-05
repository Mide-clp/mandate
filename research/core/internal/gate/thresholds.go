package gate

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Thresholds are proposals until the owner changes them. A settings override
// must carry its own version, which is stored on every gate run.
type Thresholds struct {
	Version           string   `json:"version"`
	MinLiquidityUSD   float64  `json:"min_liquidity_usd"`
	MinPairAgeDays    float64  `json:"min_pair_age_days"`
	MaxTop10Share     float64  `json:"max_top10_share"`
	MinHolders        int      `json:"min_holders"`
	MinVolToLiq       float64  `json:"min_vol_to_liq"`
	MaxVolToLiq       float64  `json:"max_vol_to_liq"`
	MinLPLockedPct    float64  `json:"min_lp_locked_pct"`
	MaxTransferFeePct float64  `json:"max_transfer_fee_pct"`
	MinTVLUSD         float64  `json:"min_tvl_usd"`
	MaxTVLDrop7dPct   float64  `json:"max_tvl_drop_7d_pct"`
	MinCommits90d     int      `json:"min_commits_90d"`
	MinMarketCapUSD   float64  `json:"min_market_cap_usd"`
	MaxMarketCapUSD   float64  `json:"max_market_cap_usd"`
	MinVolToMcap      float64  `json:"min_vol_to_mcap"`
	SoftPassShare     float64  `json:"soft_pass_share"`
	Blocklist         []string `json:"blocklist"`
	// The stock safety check (version 2026.10.2): floors on a stock's market cap, price and 20 day dollar
	// volume, and the soft share its two soft checks (going concern, current
	// filings) need, since one flag alone should not drop a company.
	MinStockMarketCapUSD    float64 `json:"min_stock_market_cap_usd"`
	MinStockPriceUSD        float64 `json:"min_stock_price_usd"`
	MinStockDollarVolumeUSD float64 `json:"min_stock_dollar_volume_usd"`
	StockSoftPassShare      float64 `json:"stock_soft_pass_share"`
}

var Defaults = Thresholds{
	Version:           "2026.10.2",
	MinLiquidityUSD:   100_000,
	MinPairAgeDays:    14,
	MaxTop10Share:     0.30,
	MinHolders:        500,
	MinVolToLiq:       0.05,
	MaxVolToLiq:       20,
	MinLPLockedPct:    80,
	MaxTransferFeePct: 1,
	MinTVLUSD:         5_000_000,
	MaxTVLDrop7dPct:   50,
	MinCommits90d:     10,
	MinMarketCapUSD:   2_000_000,
	MaxMarketCapUSD:   500_000_000,
	MinVolToMcap:      0.02,
	SoftPassShare:     0.70,

	MinStockMarketCapUSD:    300_000_000,
	MinStockPriceUSD:        5,
	MinStockDollarVolumeUSD: 5_000_000,
	StockSoftPassShare:      0.5,
}

// Load returns the settings override when one exists and carries a version,
// else the defaults.
func Load(ctx context.Context, pool *pgxpool.Pool) Thresholds {
	var raw []byte
	if err := pool.QueryRow(ctx, `select value from settings where key = 'gate_thresholds'`).Scan(&raw); err != nil {
		return Defaults
	}
	t := Defaults
	if err := json.Unmarshal(raw, &t); err != nil || t.Version == "" || t.Version == Defaults.Version {
		return Defaults
	}
	return t
}
