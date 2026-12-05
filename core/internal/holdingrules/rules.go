// Package holdingrules decides which of a wallet's coins get research,
// before any research starts, by fixed rules applied in this order:
//
//  1. a stablecoin (a fixed list of addresses) is shown and not researched;
//     SOL, native and wrapped counted as one holding, is researched like
//     any coin and always has a market;
//  2. a coin CoinGecko onchain does not list is left out;
//  3. a coin with no live market (fewer than MinTrades24h trades in the last
//     24 hours, or under MinPoolUSD in its pools) is left out;
//  4. a coin the wallet holds under MinUSD of is left out;
//  5. past the MaxCoins largest, the rest are left out.
//
// A coin entered on its own skips rules 4 and 5 (Coin). The thresholds
// come from the environment (FromEnv):
//
//	MANDATE_HOLDINGS_MIN_USD        least value held, in USD (10)
//	MANDATE_HOLDINGS_MIN_TRADES     least trades in 24 hours (10)
//	MANDATE_HOLDINGS_MIN_POOL_USD   least money in its pools, in USD (10000)
//	MANDATE_HOLDINGS_MAX_COINS      most coins researched in one wallet (25)
package holdingrules

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

// Codes: why a coin is not researched. Empty: it is researched.
const (
	Stable   = "stablecoin"  // shown, not researched
	WSOL     = "wrapped_sol" // no longer given: SOL is researched (kept for reads stored before)
	Unlisted = "delisted"    // left out
	NoMarket = "market"      // left out
	Small    = "value"       // left out; can be researched anyway
	OverCap  = "cap"         // left out; can be researched anyway
)

// Rules are the thresholds.
type Rules struct {
	MinUSD       float64 `json:"min_value"`
	MinTrades24h int     `json:"min_trades_24h"`
	MinPoolUSD   float64 `json:"min_pool_usd"`
	MaxCoins     int     `json:"max_coins"`
}

// Default is the rules with no setting.
var Default = Rules{MinUSD: 10, MinTrades24h: 10, MinPoolUSD: 10000, MaxCoins: 25}

// FromEnv reads the thresholds, each falling back to Default.
func FromEnv() Rules {
	r := Default
	if v, err := strconv.ParseFloat(os.Getenv("MANDATE_HOLDINGS_MIN_USD"), 64); err == nil && v >= 0 {
		r.MinUSD = v
	}
	if v, err := strconv.Atoi(os.Getenv("MANDATE_HOLDINGS_MIN_TRADES")); err == nil && v >= 0 {
		r.MinTrades24h = v
	}
	if v, err := strconv.ParseFloat(os.Getenv("MANDATE_HOLDINGS_MIN_POOL_USD"), 64); err == nil && v >= 0 {
		r.MinPoolUSD = v
	}
	if v, err := strconv.Atoi(os.Getenv("MANDATE_HOLDINGS_MAX_COINS")); err == nil && v > 0 {
		r.MaxCoins = v
	}
	return r
}

// Coin is what the rules read about one coin.
type Coin struct {
	Mint      string
	Symbol    string
	Listed    bool     // CoinGecko onchain lists it
	ValueUSD  *float64 // value held; nil when it cannot be priced
	Trades24h *int     // trades in the last 24 hours across its top pools
	PoolUSD   *float64 // money in its pools
}

// Verdict is the rules' answer for one coin.
type Verdict struct {
	Code   string // empty: researched
	Reason string // in words, for its row; empty when researched
}

// Researched says whether the coin gets research.
func (v Verdict) Researched() bool { return v.Code == "" }

// Shown says whether the coin is a row of the holdings (researched, or a
// stablecoin or wrapped SOL), not one of the left out.
func (v Verdict) Shown() bool { return v.Code == "" || v.Code == Stable || v.Code == WSOL }

// Anyway says whether a left-out coin can be researched anyway, when the
// wallet holds MinUSD or more of it (AnywayFor): one with no live market,
// or past the largest. A coin CoinGecko does not list has nothing to read.
func (v Verdict) Anyway() bool { return v.Code == NoMarket || v.Code == OverCap }

// AnywayFor says whether a left-out coin of this value can be researched
// anyway by a signed-in person.
func (r Rules) AnywayFor(v Verdict, valueUSD *float64) bool {
	return v.Anyway() && valueUSD != nil && *valueUSD >= r.MinUSD
}

// Market applies the listing and market rules only: the rules for a coin
// entered on its own. Empty Code: it passes.
func (r Rules) Market(c Coin) Verdict {
	if !c.Listed {
		return Verdict{Unlisted, "No longer listed"}
	}
	var fails []string
	if c.Trades24h == nil || *c.Trades24h < r.MinTrades24h {
		n := 0
		if c.Trades24h != nil {
			n = *c.Trades24h
		}
		fails = append(fails, fmt.Sprintf("%s in 24 hours, under %d", plural(n, "trade"), r.MinTrades24h))
	}
	if c.PoolUSD == nil || *c.PoolUSD < r.MinPoolUSD {
		v := 0.0
		if c.PoolUSD != nil {
			v = *c.PoolUSD
		}
		fails = append(fails, fmt.Sprintf("%s in its pools, under %s", usd(v), usd(r.MinPoolUSD)))
	}
	if len(fails) > 0 {
		return Verdict{NoMarket, "No live market: " + strings.Join(fails, "; ")}
	}
	return Verdict{}
}

// Classify applies every rule to a wallet's coins, in order, and returns
// one verdict per coin, in the order given. stable is the fixed list of
// stablecoin addresses; wsol is SOL's (native and wrapped, one holding),
// which skips the listing and market rules.
func (r Rules) Classify(coins []Coin, stable map[string]bool, wsol string) []Verdict {
	out := make([]Verdict, len(coins))
	var keep []int
	for i, c := range coins {
		switch {
		case stable[c.Mint]:
			out[i] = Verdict{Stable, "A stablecoin"}
		default:
			if v := r.Market(c); !v.Researched() && c.Mint != wsol {
				out[i] = v
			} else if c.ValueUSD == nil || *c.ValueUSD < r.MinUSD {
				out[i] = Verdict{Small, "Worth under " + usd(r.MinUSD)}
			} else {
				keep = append(keep, i)
			}
		}
	}
	sort.SliceStable(keep, func(a, b int) bool { return *coins[keep[a]].ValueUSD > *coins[keep[b]].ValueUSD })
	for n, i := range keep {
		if n >= r.MaxCoins {
			out[i] = Verdict{OverCap, fmt.Sprintf("Past the %d largest", r.MaxCoins)}
		}
	}
	return out
}

// Counts are a wallet's verdicts counted by code.
type Counts struct {
	Total      int `json:"total"`
	Researched int `json:"researched"`
	Stable     int `json:"stablecoin"`
	WSOL       int `json:"wrapped_sol"`
	Unlisted   int `json:"delisted"`
	NoMarket   int `json:"market"`
	Small      int `json:"value"`
	OverCap    int `json:"cap"`
}

// Count counts verdicts.
func Count(vs []Verdict) Counts {
	c := Counts{Total: len(vs)}
	for _, v := range vs {
		switch v.Code {
		case "":
			c.Researched++
		case Stable:
			c.Stable++
		case WSOL:
			c.WSOL++
		case Unlisted:
			c.Unlisted++
		case NoMarket:
			c.NoMarket++
		case Small:
			c.Small++
		case OverCap:
			c.OverCap++
		}
	}
	return c
}

// LeftOut is how many coins are left out.
func (c Counts) LeftOut() int { return c.Unlisted + c.NoMarket + c.Small + c.OverCap }

// Line is the skipped line: one sentence of counts, then one for the coins
// shown and not researched, then one for those left out. A count of zero
// drops its clause.
func (r Rules) Line(c Counts) string {
	if c.Total == 0 {
		return ""
	}
	s := fmt.Sprintf("Mandate researches %d of the %s in this wallet.", c.Researched, plural(c.Total, "coin"))
	if c.Researched == c.Total {
		return s
	}
	if n := c.Stable + c.WSOL; n > 0 {
		var what []string
		if c.Stable > 0 {
			what = append(what, plural(c.Stable, "stablecoin"))
		}
		if c.WSOL > 0 {
			what = append(what, "wrapped SOL")
		}
		if c.Stable == 1 {
			what[0] = "a stablecoin"
		}
		s += fmt.Sprintf(" %d %s shown and not researched: %s.", n, isAre(n), and(what))
	}
	if n := c.LeftOut(); n > 0 {
		var why []string
		if c.Small > 0 {
			why = append(why, fmt.Sprintf("%d worth under %s", c.Small, usd(r.MinUSD)))
		}
		if c.NoMarket > 0 {
			why = append(why, fmt.Sprintf("%d with no live market", c.NoMarket))
		}
		if c.Unlisted > 0 {
			why = append(why, fmt.Sprintf("%d no longer listed", c.Unlisted))
		}
		if c.OverCap > 0 {
			why = append(why, fmt.Sprintf("%d past the %d largest", c.OverCap, r.MaxCoins))
		}
		s += fmt.Sprintf(" %d %s left out: %s.", n, isAre(n), strings.Join(why, ", "))
	}
	return s
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func and(ws []string) string {
	if len(ws) < 2 {
		return strings.Join(ws, "")
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

// usd writes a whole-dollar amount with thousands commas: $10, $10,000.
func usd(v float64) string {
	n := int64(v + 0.5)
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "$" + s
}

// MostCoins is the most MaxCoins may be set to.
const MostCoins = 25

var current atomic.Pointer[Rules]

// Current is the rules in force: those an admin wallet saved (Use), else
// the environment's.
func Current() Rules {
	if p := current.Load(); p != nil {
		return *p
	}
	return FromEnv()
}

// Use puts saved rules in force for this process; nil goes back to the
// environment's.
func Use(r *Rules) {
	if r == nil {
		current.Store(nil)
		return
	}
	c := *r
	current.Store(&c)
}

// Check says, in one sentence, why rules cannot be saved; nil when they can.
func (r Rules) Check() error {
	switch {
	case r.MinUSD < 0 || r.MinUSD > 10000:
		return errors.New("The least value held must be between $0 and $10,000.")
	case r.MinTrades24h < 0 || r.MinTrades24h > 100000:
		return errors.New("The least trades in 24 hours must be between 0 and 100,000.")
	case r.MinPoolUSD < 0 || r.MinPoolUSD > 1e9:
		return errors.New("The least money in pools must be between $0 and $1 billion.")
	case r.MaxCoins < 1 || r.MaxCoins > MostCoins:
		return fmt.Errorf("The most coins researched in one wallet must be between 1 and %d.", MostCoins)
	}
	return nil
}
