// Package sale is the prepared sale (PLAN-v3 M7, HANDOFF S21): when a
// condition breaks on a coin a wallet holds, Mandate sizes a sale of it for
// USDC in code from the coin's largest pool, asks Jupiter for the swap for
// that wallet, inspects the transaction, and hands it, unsigned, to the
// wallet's owner to sign in their own wallet.
//
// Mandate never signs or sends a sale. Nothing in this package holds a key,
// and the Solana surface it is given (Chain) has no method that sends.
//
// Cost: no CoinGecko call. The pool's money is the daily collection's
// stored reading (internal/collect), the price comes from Jupiter's quote,
// and the balance from Solana. Jupiter's quote API needs no key.
package sale

import (
	"fmt"
	"math"

	"github.com/mide-clp/mandate/internal/sizing"
)

// Defaults.
const (
	// DefaultMaxDropPct is the most a prepared sale may drop the coin's
	// price in its largest pool, in percent.
	DefaultMaxDropPct = 1.0
	// MinSaleUSD is the smallest sale worth preparing.
	MinSaleUSD = 1.0
)

// SizeInput is what the size is worked out from.
type SizeInput struct {
	HeldRaw  uint64 // what the wallet holds, raw units
	Decimals uint8
	PriceUSD float64 // one whole token, before the sale moves it
	PoolUSD  float64 // the money in the coin's largest pool
	FeeRate  float64 // the pool's fee, as a fraction; 0 counts none
	// MaxDropPct is the most the sale may drop the price; 0 uses the default.
	MaxDropPct float64
}

// Size is the sale worked out in code.
type Size struct {
	OK      bool    `json:"ok"`
	Raw     uint64  `json:"raw"`      // raw units to sell
	All     bool    `json:"all"`      // the whole holding
	Share   float64 `json:"share"`    // of the holding, 0 to 1
	DropPct float64 `json:"drop_pct"` // on the pool's price, percent
	USD     float64 `json:"usd"`      // at the price before the sale
	MaxPct  float64 `json:"max_drop_pct"`
	// Why says, in three sentences, how the size was chosen; Reason, with
	// OK false, why there is no sale.
	Why    string `json:"why"`
	Reason string `json:"reason,omitempty"`
}

func (in SizeInput) tokens(raw uint64) float64 {
	return float64(raw) / math.Pow10(int(in.Decimals))
}

func (in SizeInput) drop(raw uint64) float64 {
	pct, ok := sizing.PriceMove(sizing.Pool{DepthUSD: in.PoolUSD, FeeRate: in.FeeRate}, in.PriceUSD, in.tokens(raw))
	if !ok {
		return 100
	}
	return pct
}

// SizeSale finds the largest part of the holding that drops the pool's
// price no more than the cap (constant product, the pool's money split
// evenly between its two sides, as internal/sizing does), up to all of it.
func SizeSale(in SizeInput) Size {
	if in.MaxDropPct <= 0 {
		in.MaxDropPct = DefaultMaxDropPct
	}
	s := Size{MaxPct: in.MaxDropPct}
	no := func(r string) Size { s.Reason = r; return s }
	switch {
	case in.HeldRaw == 0:
		return no("This wallet holds none of it.")
	case in.PriceUSD <= 0:
		return no("There is no price to size the sale with.")
	case in.PoolUSD <= 0:
		return no("There is no check of the money in its pools.")
	}
	raw := in.HeldRaw
	if in.drop(raw) > in.MaxDropPct {
		lo, hi := uint64(0), in.HeldRaw
		for hi-lo > 1 {
			mid := lo + (hi-lo)/2
			if in.drop(mid) <= in.MaxDropPct {
				lo = mid
			} else {
				hi = mid
			}
		}
		raw = lo
	}
	s.Raw, s.All = raw, raw == in.HeldRaw
	s.Share = float64(raw) / float64(in.HeldRaw)
	s.DropPct = in.drop(raw)
	s.USD = in.tokens(raw) * in.PriceUSD
	limit := Pct(in.MaxDropPct)
	if s.USD < MinSaleUSD {
		return no(fmt.Sprintf("Its largest pool is too small: selling even %s would drop the price more than %s.", money(MinSaleUSD), limit))
	}
	s.OK = true
	first := "Mandate worked out the size in code from the pool, not with AI."
	last := fmt.Sprintf("Mandate never prepares a sale that drops the price more than %s.", limit)
	if s.All {
		s.Why = fmt.Sprintf("%s The pool can take all of it for a drop of %s, so the sale is the whole holding. %s", first, About(s.DropPct), last)
	} else {
		s.Why = fmt.Sprintf("%s The pool can take %s of it for a drop of %s, so the sale is that part of the holding. %s",
			first, Share(s.Share), About(s.DropPct), last)
	}
	return s
}

// Pct is a percent for a limit: "1%", "0.5%".
func Pct(p float64) string {
	return fmt.Sprintf("%s%%", trimFloat(p, 2))
}

// About is a price drop in words: "about 0.3%", "under 0.1%".
func About(p float64) string {
	switch {
	case p < 0.05:
		return "under 0.1%"
	case p < 10:
		return "about " + trimFloat(math.Round(p*10)/10, 1) + "%"
	}
	return fmt.Sprintf("about %.0f%%", p)
}

// Share is a part of the holding: "41%", "under 1%".
func Share(f float64) string {
	p := f * 100
	switch {
	case p < 1:
		return "under 1%"
	case p > 99 && p < 100:
		return "over 99%"
	}
	return fmt.Sprintf("%.0f%%", math.Floor(p))
}

func trimFloat(v float64, d int) string {
	s := fmt.Sprintf("%.*f", d, v)
	for len(s) > 1 && s[len(s)-1] == '0' && containsDot(s) {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

func containsDot(s string) bool {
	for _, c := range s {
		if c == '.' {
			return true
		}
	}
	return false
}
