package gate

import (
	"errors"
	"strings"
)

// Rejudge re-decides a stored verdict under other thresholds, for the
// Settings preview ("with these numbers, 9 of last week's 43 finds would
// have passed"). Checks whose stored value carries the whole comparison
// are recomputed; the rest (authorities, GoPlus flags, links, fees) keep
// their stored answer, since a threshold change cannot move them or the
// stored value is not enough to tell.
//
// The decision itself is the gate's own (decide): a skipped hard check never
// passes, and a skipped soft check counts as not passed.
func Rejudge(v Verdict, identifier string, t Thresholds) bool {
	hard := make(map[string]Result, len(v.Hard))
	for name, r := range v.Hard {
		if !r.Skipped {
			switch name {
			case "liquidity_usd":
				if r.Value > 0 {
					r.Pass = r.Value >= t.MinLiquidityUSD
				}
			case "pair_age":
				r.Pass = r.Value >= t.MinPairAgeDays
			case "lp_locked_or_burned":
				r.Pass = r.Value >= t.MinLPLockedPct
			case "tvl_floor":
				// the stored check also weighed the 7 day drop, so a looser
				// floor cannot turn a stored fail into a pass
				r.Pass = r.Pass && r.Value >= t.MinTVLUSD
			case "blocklist":
				r.Pass = !onBlocklist(identifier, t.Blocklist)
			case "stock_market_cap":
				r.Pass = r.Value >= t.MinStockMarketCapUSD
			case "price_floor":
				r.Pass = r.Value >= t.MinStockPriceUSD
			case "dollar_volume":
				r.Pass = r.Pass && r.Value >= t.MinStockDollarVolumeUSD
			}
		}
		hard[name] = r
	}
	soft := make(map[string]Result, len(v.Soft))
	for name, r := range v.Soft {
		if !r.Skipped {
			switch name {
			case "top10_concentration":
				r.Pass = r.Value <= t.MaxTop10Share
			case "holder_count":
				r.Pass = r.Value >= float64(t.MinHolders)
			case "volume_to_liquidity":
				r.Pass = r.Value >= t.MinVolToLiq && r.Value <= t.MaxVolToLiq
			case "dev_activity":
				r.Pass = r.Value >= float64(t.MinCommits90d)
			case "mcap_band":
				// the stored check also weighed volume to cap; same rule
				r.Pass = r.Pass && r.Value >= t.MinMarketCapUSD && r.Value <= t.MaxMarketCapUSD
			}
		}
		soft[name] = r
	}
	return decide(Verdict{Hard: hard, Soft: soft, Market: v.Market}, t).Passed
}

func onBlocklist(id string, list []string) bool {
	for _, b := range list {
		if strings.EqualFold(strings.TrimSpace(b), id) {
			return true
		}
	}
	return false
}

// Validate refuses thresholds that would let everything through or stop
// everything by accident, in words the page prints.
func (t Thresholds) Validate() error {
	switch {
	case t.MinLiquidityUSD < 0 || t.MinTVLUSD < 0 || t.MinMarketCapUSD < 0:
		return errors.New("money floors cannot be negative")
	case t.MinPairAgeDays < 0 || t.MinPairAgeDays > 3650:
		return errors.New("the pair age must be 0 to 3,650 days")
	case t.MaxTop10Share <= 0 || t.MaxTop10Share > 1:
		return errors.New("the top 10 holders' share must be above 0% and at most 100%")
	case t.MinHolders < 0:
		return errors.New("the holder count cannot be negative")
	case t.MinVolToLiq < 0 || t.MaxVolToLiq <= t.MinVolToLiq:
		return errors.New("the volume to liquidity band needs a lower number below the upper one")
	case t.MinLPLockedPct < 0 || t.MinLPLockedPct > 100:
		return errors.New("the locked liquidity share must be 0% to 100%")
	case t.MaxTransferFeePct < 0 || t.MaxTransferFeePct > 100:
		return errors.New("the transfer fee must be 0% to 100%")
	case t.MaxTVLDrop7dPct < 0 || t.MaxTVLDrop7dPct > 100:
		return errors.New("the 7 day TVL drop must be 0% to 100%")
	case t.MinCommits90d < 0:
		return errors.New("recent commits cannot be negative")
	case t.MaxMarketCapUSD <= t.MinMarketCapUSD:
		return errors.New("the market cap range needs a lower number below the upper one")
	case t.SoftPassShare < 0 || t.SoftPassShare > 1 || t.StockSoftPassShare < 0 || t.StockSoftPassShare > 1:
		return errors.New("the share of soft checks that must pass is 0% to 100%")
	case t.MinStockMarketCapUSD < 0 || t.MinStockPriceUSD < 0 || t.MinStockDollarVolumeUSD < 0:
		return errors.New("the stock floors cannot be negative")
	case len(t.Blocklist) > 5000:
		return errors.New("the blocklist can hold at most 5,000 entries")
	}
	return nil
}

// Presets are Strict, Normal (the defaults) and Loose.
func Presets() map[string]Thresholds {
	strict, loose := Defaults, Defaults
	strict.MinLiquidityUSD, strict.MinPairAgeDays, strict.MaxTop10Share, strict.MinHolders = 250_000, 30, 0.20, 1000
	strict.MinLPLockedPct, strict.MinTVLUSD, strict.MinCommits90d, strict.SoftPassShare = 95, 10_000_000, 20, 0.85
	loose.MinLiquidityUSD, loose.MinPairAgeDays, loose.MaxTop10Share, loose.MinHolders = 50_000, 7, 0.45, 250
	loose.MinLPLockedPct, loose.MinTVLUSD, loose.MinCommits90d, loose.SoftPassShare = 60, 2_000_000, 5, 0.5
	return map[string]Thresholds{"strict": strict, "normal": Defaults, "loose": loose}
}
