// Package valuation values each holding from two CoinGecko prices (F3): one
// from the token's pools (onchain, price A) and CoinGecko's market price
// (price B). Within the tolerance the holding is valued; outside it the
// holding is flagged prices_disagree; with one price it is valued and marked
// one_source; with none it is unpriced, left out of the total, and the
// total says so. Shares are of the priced total and add up to 1.
//
// New for Mandate (no harness source).
package valuation

import (
	"fmt"
	"math"

	"github.com/mide-clp/mandate/internal/reading"
)

// Flags, as stored in holding.flag.
const (
	FlagOK             = "ok"
	FlagPricesDisagree = "prices_disagree"
	FlagOneSource      = "one_source"
	FlagUnpriced       = "unpriced"
)

// DefaultTolerance is the largest gap between the two prices, as a share of
// the market price, at which a holding is still valued without a flag.
const DefaultTolerance = 0.03

// Price is one price fact.
type Price struct {
	USD    float64
	FactID int64
}

// Input is one balance and its prices.
type Input struct {
	Mint   string
	Symbol string
	// Raw is the balance in base units; Amount = Raw / 10^Decimals.
	Raw      uint64
	Decimals int
	A        *Price // onchain pool price
	B        *Price // CoinGecko market price
	// AmountFactID is the balance fact, when there is one.
	AmountFactID int64
}

// Holding is one valued holding.
type Holding struct {
	Mint         string   `json:"mint"`
	Symbol       string   `json:"symbol"`
	Amount       float64  `json:"amount"`
	Decimals     int      `json:"decimals"`
	PriceA       *float64 `json:"price_a"`
	PriceB       *float64 `json:"price_b"`
	GapPct       *float64 `json:"gap_pct"`
	PriceUSD     *float64 `json:"price_usd"`
	ValueUSD     *float64 `json:"value_usd"`
	Share        *float64 `json:"share"`
	Flag         string   `json:"flag"`
	FlagSentence string   `json:"flag_sentence"`
	// FactIDs are the facts the value rests on (balance and prices).
	FactIDs []int64 `json:"fact_ids"`
}

// Vault is the valued snapshot.
type Vault struct {
	Holdings  []Holding `json:"holdings"`
	TotalUSD  *float64  `json:"total_usd"`
	TotalNote string    `json:"total_note"`
	// Formula and Worked describe the total for its derived fact.
	Formula string  `json:"formula"`
	Worked  string  `json:"worked"`
	FactIDs []int64 `json:"fact_ids"`
}

func usable(p *Price) bool {
	return p != nil && p.USD > 0 && !math.IsNaN(p.USD) && !math.IsInf(p.USD, 0)
}

// Amount converts base units to tokens.
func Amount(raw uint64, decimals int) float64 {
	return float64(raw) / math.Pow10(decimals)
}

// One values one holding without its share.
func One(in Input, tolerance float64) Holding {
	if tolerance <= 0 {
		tolerance = DefaultTolerance
	}
	sym := in.Symbol
	if sym == "" {
		sym = in.Mint
	}
	h := Holding{Mint: in.Mint, Symbol: in.Symbol, Amount: Amount(in.Raw, in.Decimals), Decimals: in.Decimals, FactIDs: []int64{}}
	if in.AmountFactID != 0 {
		h.FactIDs = append(h.FactIDs, in.AmountFactID)
	}
	var price float64
	switch {
	case usable(in.A) && usable(in.B):
		a, b := in.A.USD, in.B.USD
		h.PriceA, h.PriceB = &a, &b
		gap := math.Abs(a-b) / b * 100
		h.GapPct = &gap
		h.FactIDs = append(h.FactIDs, in.A.FactID, in.B.FactID)
		price = b
		if gap/100 > tolerance+1e-12 {
			h.Flag = FlagPricesDisagree
			h.FlagSentence = fmt.Sprintf("The two prices for %s differ by %s, more than the %s tolerance: %s from its pools and %s from CoinGecko's market price.",
				sym, reading.Value(gap, "percent"), reading.Value(tolerance, "share"), reading.Money(a), reading.Money(b))
		} else {
			h.Flag = FlagOK
		}
	case usable(in.B):
		b := in.B.USD
		h.PriceB = &b
		h.FactIDs = append(h.FactIDs, in.B.FactID)
		price = b
		h.Flag = FlagOneSource
		h.FlagSentence = fmt.Sprintf("%s is valued from CoinGecko's market price alone; its pools gave no price.", sym)
	case usable(in.A):
		a := in.A.USD
		h.PriceA = &a
		h.FactIDs = append(h.FactIDs, in.A.FactID)
		price = a
		h.Flag = FlagOneSource
		h.FlagSentence = fmt.Sprintf("%s is valued from its pools' price alone; its market price could not be found today.", sym)
	default:
		h.Flag = FlagUnpriced
		h.FlagSentence = fmt.Sprintf("%s has no price from either source, so it is left out of the total.", sym)
		return h
	}
	v := h.Amount * price
	h.PriceUSD, h.ValueUSD = &price, &v
	return h
}

// Value values every holding and the vault. The total sums every holding
// with a value (a prices_disagree holding keeps its market value so the page
// can show it; the measures refuse to read it). Unpriced holdings are left
// out and the note says so.
func Value(ins []Input, tolerance float64) Vault {
	out := Vault{Holdings: make([]Holding, 0, len(ins)), FactIDs: []int64{}}
	total, priced, unpriced, disagree := 0.0, 0, 0, 0
	for _, in := range ins {
		h := One(in, tolerance)
		if h.ValueUSD != nil {
			total += *h.ValueUSD
			priced++
			out.FactIDs = append(out.FactIDs, h.FactIDs...)
		} else {
			unpriced++
		}
		if h.Flag == FlagPricesDisagree {
			disagree++
		}
		out.Holdings = append(out.Holdings, h)
	}
	if priced > 0 {
		out.TotalUSD = &total
		out.Formula = "sum of the values of the holdings with a price"
		out.Worked = fmt.Sprintf("%d holdings with a price sum to %s", priced, reading.Money(total))
		if total > 0 {
			for i := range out.Holdings {
				if v := out.Holdings[i].ValueUSD; v != nil {
					s := *v / total
					out.Holdings[i].Share = &s
				}
			}
		}
	}
	var notes []string
	if unpriced == 1 {
		notes = append(notes, "1 holding is unpriced and left out of the total.")
	} else if unpriced > 1 {
		notes = append(notes, fmt.Sprintf("%d holdings are unpriced and left out of the total.", unpriced))
	}
	if disagree == 1 {
		notes = append(notes, "1 holding has prices that disagree; clauses that depend on it could not be checked.")
	} else if disagree > 1 {
		notes = append(notes, fmt.Sprintf("%d holdings have prices that disagree; clauses that depend on them could not be checked.", disagree))
	}
	for i, n := range notes {
		if i > 0 {
			out.TotalNote += " "
		}
		out.TotalNote += n
	}
	return out
}
