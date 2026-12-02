package guard

import (
	"fmt"
	"math"
	"math/big"
)

// DefaultMaxGap is the largest allowed gap between the transfer's value at
// CoinGecko's price and the plan's sell_usd (F9 check 3).
const DefaultMaxGap = 0.015

// PriceInput is what check 3 compares. Prices are inputs: the caller reads
// them from its CoinGecko facts (no Jupiter quote is involved in a
// transfer).
type PriceInput struct {
	Amount   uint64 // raw units moved
	Decimals uint8
	Symbol   string
	// PriceUSD is CoinGecko's price per whole token; PriceSource names it
	// in the sentence ("CoinGecko").
	PriceUSD    float64
	PriceSource string
	// SellUSD is the plan's value of the transfer.
	SellUSD float64
	// MaxGap is a fraction (0.015 for 1.5%); 0 uses DefaultMaxGap.
	MaxGap float64
	// FactIDs are passed through to the detail for the caller's record.
	FactIDs []int64
}

// TokenAmount is raw units as whole tokens.
func TokenAmount(raw uint64, decimals uint8) float64 {
	f, _ := new(big.Float).Quo(new(big.Float).SetUint64(raw), new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))).Float64()
	return f
}

// CheckPrice compares the transfer's USD value at the given price with the
// plan's sell_usd (check 3).
func CheckPrice(in PriceInput) Result {
	maxGap := in.MaxGap
	if maxGap <= 0 {
		maxGap = DefaultMaxGap
	}
	src := in.PriceSource
	if src == "" {
		src = "CoinGecko"
	}
	sym := in.Symbol
	if sym == "" {
		sym = "tokens"
	}
	words := FormatAmount(in.Amount, in.Decimals) + " " + sym
	d := map[string]any{"price_usd": in.PriceUSD, "sell_usd": in.SellUSD, "max_gap_pct": maxGap * 100,
		"amount": in.Amount, "decimals": in.Decimals, "price_source": src}
	if len(in.FactIDs) > 0 {
		d["fact_ids"] = in.FactIDs
	}
	bad := func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 }
	if bad(in.PriceUSD) {
		d["no_price"] = true
		return fail(StepPrice, RefusePriceGap, fmt.Sprintf("There is no %s price for %s, so its value cannot be checked.", src, sym), d)
	}
	if bad(in.SellUSD) {
		d["no_plan_value"] = true
		return fail(StepPrice, RefusePriceGap, "The plan has no dollar value to compare with.", d)
	}
	value := TokenAmount(in.Amount, in.Decimals) * in.PriceUSD
	gap := math.Abs(value-in.SellUSD) / in.SellUSD
	d["value_usd"] = value
	d["gap_pct"] = math.Round(gap*10000) / 100
	head := fmt.Sprintf("At %s's price of %s, %s is worth %s", src, FormatUSD(in.PriceUSD), words, FormatUSD(value))
	if gap > maxGap {
		return fail(StepPrice, RefusePriceGap, fmt.Sprintf("%s, %.1f%% away from the plan's %s; the limit is %s%%.",
			head, gap*100, FormatUSD(in.SellUSD), trimPct(maxGap*100)), d)
	}
	return pass(StepPrice, fmt.Sprintf("%s, within %s%% of the plan's %s.", head, trimPct(maxGap*100), FormatUSD(in.SellUSD)), d)
}

func trimPct(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	for s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}
