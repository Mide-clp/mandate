package policy

import (
	"fmt"
	"math"
	"strings"
)

func init() {
	Register("v1", V1)
	Register("v2", V2)
}

// Gate names, in evaluation order.
const (
	GateHalt        = "halt"
	GateMode        = "mode"
	GateCaps        = "caps"
	GateAge         = "report_age"
	GateScore       = "score"
	GateConfidence  = "confidence"
	GateDirection   = "direction"
	GateAuthorities = "authorities"
	GateTopHolders  = "top_holders"
	GateSuspicious  = "suspicious"
	GateOrganic     = "organic_score"
	GateHolders     = "holders"
	GateLiquidity   = "liquidity"
	GateImpact      = "price_impact"
)

// softGates are the ones a manual promote may override: the operator has
// read the report and takes the thresholds on themselves. Caps, halt, mode
// and the token's own safety never yield to a click.
var softGates = map[string]bool{GateAge: true, GateScore: true, GateConfidence: true}

// IntendedSize is the pre-quote size the promoter asks Jupiter to quote: the
// curve of score and confidence clipped by the caps, before the impact
// halving. Exported so the quote and the decision agree on the amount.
func IntendedSize(in Inputs) float64 {
	p := in.Params
	size := math.Min(p.MaxPositionSOL, p.MaxPositionSOL*curveFraction(p, in.Report.ScoreTotal, in.Report.Confidence))
	size = math.Min(size, p.MaxExposureSOL-in.Book.ExposureSOL)
	size = math.Min(size, p.DailyLossSOL+in.Book.RealisedTodaySOL)
	if in.Book.WalletKnown {
		size = math.Min(size, in.Book.WalletSOL-p.WalletReserveSOL)
	}
	if size < 0 || math.IsNaN(size) {
		return 0
	}
	return round9(size)
}

// curveFraction is the size curve: 0 below the minimums, Floor at them, 1 at
// the full score and confidence, monotone in both.
func curveFraction(p Params, score, confidence float64) float64 {
	c := p.SizeCurve
	st := unit((score - p.MinScore) / (c.ScoreFull - p.MinScore))
	ct := unit((confidence - p.MinConfidence) / (c.ConfidenceFull - p.MinConfidence))
	exp := c.Exponent
	if exp <= 0 {
		exp = 1
	}
	return c.Floor + (1-c.Floor)*math.Pow(st*ct, exp)
}

func unit(x float64) float64 {
	if math.IsNaN(x) || x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func round9(x float64) float64 { return math.Round(x*1e9) / 1e9 }

// V1 is the first policy version. See the package comment for the order.
// v1BuyDirections are the report directions v1 lets through. The final
// review writes undervalued, neutral or overvalued, so v1 refused every real
// report (22 Oct 2026); it stays as it was so its past decisions replay.
var v1BuyDirections = map[string]bool{"": true, "long": true, "bullish": true, "buy": true, "up": true}

// v2BuyDirections add the final review's own word for a buy, undervalued.
// Neutral and overvalued are still refused (operator, 22 Oct 2026: "do the
// two and put the promoter on").
var v2BuyDirections = map[string]bool{"": true, "long": true, "bullish": true, "buy": true, "up": true, "undervalued": true}

// V1 is the first policy. V2 is V1 with undervalued reports allowed through
// the direction gate; every other gate, cap and threshold is the same.
func V1(in Inputs) Decision { return evaluate(in, "v1", v1BuyDirections) }

// V2: see V1.
func V2(in Inputs) Decision { return evaluate(in, "v2", v2BuyDirections) }

func evaluate(in Inputs, version string, buys map[string]bool) Decision {
	p := in.Params
	d := Decision{Version: version, Decision: DecisionNo, Components: map[string]float64{}}
	for k, v := range in.Report.Components {
		d.Components[k] = v
	}
	blocked := false
	gate := func(name string, passed bool, detail string) {
		g := GateResult{Name: name, Passed: passed, Detail: detail}
		if !passed && in.Manual && softGates[name] {
			g.Overridden = true
			d.Reasons = append(d.Reasons, name+" overridden by manual promote: "+detail)
		} else if !passed {
			blocked = true
			d.Reasons = append(d.Reasons, name+": "+detail)
		}
		d.Gates = append(d.Gates, g)
	}

	gate(GateHalt, !in.Halt, map[bool]string{true: "trading halt is on", false: "no halt"}[in.Halt])

	switch in.Mode {
	case ModePaper, ModeLive:
		gate(GateMode, true, "mode "+in.Mode)
	default:
		gate(GateMode, false, fmt.Sprintf("mode %q is neither paper nor live", in.Mode))
	}

	// Caps: a book already at a cap never adds. The daily loss cap compares
	// realised profit today (negative when losing) with the allowed loss.
	switch {
	case in.Book.HasOpenPosition:
		gate(GateCaps, false, "subject already has an open position")
	case p.MaxOpenPositions > 0 && in.Book.OpenPositions >= p.MaxOpenPositions:
		gate(GateCaps, false, fmt.Sprintf("%d open positions, cap %d", in.Book.OpenPositions, p.MaxOpenPositions))
	case in.Book.ExposureSOL >= p.MaxExposureSOL:
		gate(GateCaps, false, fmt.Sprintf("exposure %.4f SOL at or over cap %.4f", in.Book.ExposureSOL, p.MaxExposureSOL))
	case in.Book.RealisedTodaySOL <= -p.DailyLossSOL:
		gate(GateCaps, false, fmt.Sprintf("realised today %.4f SOL at or past the daily loss cap %.4f", in.Book.RealisedTodaySOL, p.DailyLossSOL))
	default:
		gate(GateCaps, true, fmt.Sprintf("%d open, exposure %.4f of %.4f, realised today %.4f against loss cap %.4f",
			in.Book.OpenPositions, in.Book.ExposureSOL, p.MaxExposureSOL, in.Book.RealisedTodaySOL, p.DailyLossSOL))
	}

	age := in.Now.Sub(in.Report.CreatedAt).Hours()
	gate(GateAge, age >= 0 && age <= p.MaxReportAgeHours, fmt.Sprintf("report is %.1f hours old, limit %.1f", age, p.MaxReportAgeHours))
	gate(GateScore, in.Report.ScoreTotal >= p.MinScore, fmt.Sprintf("score %.1f, minimum %.1f", in.Report.ScoreTotal, p.MinScore))
	gate(GateConfidence, in.Report.Confidence >= p.MinConfidence, fmt.Sprintf("confidence %.3f, minimum %.3f", in.Report.Confidence, p.MinConfidence))

	dir := strings.ToLower(strings.TrimSpace(in.Report.Direction))
	if buys[dir] {
		gate(GateDirection, true, "direction "+orWord(dir, "unstated"))
	} else {
		gate(GateDirection, false, "report direction is "+dir+"; the policy only buys")
	}

	t := in.Token
	if !t.Known {
		gate(GateAuthorities, false, "no token data")
		gate(GateTopHolders, false, "no token data")
		gate(GateSuspicious, false, "no token data")
		gate(GateOrganic, false, "no token data")
		gate(GateHolders, false, "no token data")
		gate(GateLiquidity, false, "no token data")
	} else {
		gate(GateAuthorities, t.MintAuthorityDisabled && t.FreezeAuthorityDisabled,
			fmt.Sprintf("mint authority disabled %v, freeze authority disabled %v", t.MintAuthorityDisabled, t.FreezeAuthorityDisabled))
		gate(GateTopHolders, t.TopHoldersPct <= p.MaxTopHolderPct, fmt.Sprintf("top holders %.1f%%, cap %.1f%%", t.TopHoldersPct, p.MaxTopHolderPct))
		gate(GateSuspicious, !t.Suspicious, map[bool]string{true: "flagged suspicious", false: "not flagged"}[t.Suspicious])
		gate(GateOrganic, t.OrganicScore >= p.MinOrganicScore, fmt.Sprintf("organic score %.1f, minimum %.1f", t.OrganicScore, p.MinOrganicScore))
		gate(GateHolders, t.Holders >= p.MinHolders, fmt.Sprintf("%d holders, minimum %d", t.Holders, p.MinHolders))
		if t.SOLPriceUSD <= 0 {
			gate(GateLiquidity, false, "SOL price unknown, liquidity in SOL cannot be derived")
		} else {
			liqSOL := t.LiquidityUSD / t.SOLPriceUSD
			gate(GateLiquidity, liqSOL >= p.MinLiquiditySOL, fmt.Sprintf("liquidity %.1f SOL (%.0f USD), minimum %.1f SOL", liqSOL, t.LiquidityUSD, p.MinLiquiditySOL))
		}
	}

	switch {
	case in.Quote == nil:
		gate(GateImpact, false, "no route at the intended size")
	case in.Quote.PriceImpactPct > p.HardPriceImpactPct:
		gate(GateImpact, false, fmt.Sprintf("price impact %.2f%% over the hard cap %.2f%%", in.Quote.PriceImpactPct, p.HardPriceImpactPct))
	default:
		gate(GateImpact, true, fmt.Sprintf("price impact %.2f%%, hard cap %.2f%%", in.Quote.PriceImpactPct, p.HardPriceImpactPct))
	}

	// Size, even when blocked, so a no still shows what it would have been.
	size := IntendedSize(in)
	if in.Quote != nil && in.Quote.PriceImpactPct > p.MaxPriceImpactPct {
		size = round9(size / 2)
		d.Halved = true
		d.Reasons = append(d.Reasons, fmt.Sprintf("size halved: price impact %.2f%% over the cap %.2f%%", in.Quote.PriceImpactPct, p.MaxPriceImpactPct))
	}
	d.SizeSOL = size
	if blocked {
		return d
	}
	if size < p.MinPositionSOL {
		d.Reasons = append(d.Reasons, fmt.Sprintf("size %.4f SOL after caps is below the minimum position %.4f", size, p.MinPositionSOL))
		return d
	}
	d.Decision = DecisionPromote
	d.Reasons = append(d.Reasons, fmt.Sprintf("all gates passed; size %.4f SOL from score %.1f and confidence %.2f", size, in.Report.ScoreTotal, in.Report.Confidence))
	return d
}

func orWord(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
