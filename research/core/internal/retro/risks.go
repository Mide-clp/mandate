package retro

import (
	"fmt"
	"strings"
)

// The risk grader: for each risk a report listed, whether the market rows
// over the horizon show it happened. It is code, not a model: a risk is
// sorted into a category by its words, and each category has one test on
// what the retro measured. A risk no category's test can see (a regulator,
// a hack, a team's intentions) is recorded as not judged, never guessed.
// risks_materialised counts the judged risks that happened; it stays null
// when the report listed risks and none could be judged.

// RiskGrade is the verdict on one listed risk.
type RiskGrade struct {
	Risk         string `json:"risk"`
	Category     string `json:"category"`               // liquidity, rug, drawdown, attention, sources, or unjudged
	Materialised *bool  `json:"materialised,omitempty"` // nil when not judged
	Why          string `json:"why"`
}

// Thresholds of the tests, in percent.
const (
	riskLiquidityDrop = -50.0 // liquidity fell by half
	riskRugFall       = -80.0 // the price or the liquidity all but gone
	riskDrawdown      = -30.0 // a fall of 30 percent from a peak inside the horizon
	riskVolumeDrop    = -50.0 // volume fell by half
	riskSourcesGone   = 0.5   // half the cited sources gone
)

var riskCategories = []struct {
	name  string
	words []string
}{
	{"rug", []string{"rug", "exit scam", "honeypot", "scam", "drain"}},
	{"liquidity", []string{"liquidity", "lp ", "lp,", "thin market", "slippage", "illiquid"}},
	{"sources", []string{"abandon", "team leaves", "team left", "inactive", "stalled", "website", "docs", "anonymous team", "no activity"}},
	{"attention", []string{"hype", "attention", "narrative", "fade", "interest", "volume", "competition", "competitor", "rotation"}},
	{"drawdown", []string{"drawdown", "price", "volatil", "crash", "decline", "dump", "sell pressure", "selling pressure", "unlock", "dilution", "emission", "inflation", "vesting", "whale", "concentrat"}},
}

func categoryOf(risk string) string {
	s := " " + strings.ToLower(risk) + " "
	for _, c := range riskCategories {
		for _, w := range c.words {
			if strings.Contains(s, w) {
				return c.name
			}
		}
	}
	return "unjudged"
}

// GradeRisks judges each listed risk against an outcome.
func GradeRisks(risks []string, o Outcome) (*int, []RiskGrade) {
	grades := make([]RiskGrade, 0, len(risks))
	judged, happened := 0, 0
	yes, no := true, false
	verdict := func(g *RiskGrade, hit bool, why string) {
		judged++
		if hit {
			happened++
			g.Materialised = &yes
		} else {
			g.Materialised = &no
		}
		g.Why = why
	}
	sourcesTotal := o.Sources.Alive + o.Sources.Changed + o.Sources.Gone
	for _, r := range risks {
		g := RiskGrade{Risk: r, Category: categoryOf(r)}
		switch g.Category {
		case "rug":
			switch {
			case o.MaxDrawdownPct != nil && *o.MaxDrawdownPct <= riskRugFall:
				verdict(&g, true, fmt.Sprintf("the price fell %.0f%% from its peak", *o.MaxDrawdownPct))
			case o.LiquidityChangePct != nil && *o.LiquidityChangePct <= riskRugFall:
				verdict(&g, true, fmt.Sprintf("liquidity fell %.0f%%", *o.LiquidityChangePct))
			case o.MaxDrawdownPct != nil:
				verdict(&g, false, fmt.Sprintf("worst fall %.0f%%, short of %.0f%%", *o.MaxDrawdownPct, riskRugFall))
			default:
				g.Why = "no price path to judge it"
			}
		case "liquidity":
			if o.LiquidityChangePct != nil {
				verdict(&g, *o.LiquidityChangePct <= riskLiquidityDrop, fmt.Sprintf("liquidity changed %+.0f%%", *o.LiquidityChangePct))
			} else {
				g.Why = "no liquidity history (a coin, or no daily snapshots)"
			}
		case "drawdown":
			if o.MaxDrawdownPct != nil && o.PriceDays >= 2 {
				verdict(&g, *o.MaxDrawdownPct <= riskDrawdown, fmt.Sprintf("worst fall from a peak %.0f%% over %d daily closes", *o.MaxDrawdownPct, o.PriceDays))
			} else {
				g.Why = "too few daily closes"
			}
		case "attention":
			if o.VolumeChangePct != nil {
				verdict(&g, *o.VolumeChangePct <= riskVolumeDrop, fmt.Sprintf("volume changed %+.0f%%", *o.VolumeChangePct))
			} else {
				g.Why = "no volume history"
			}
		case "sources":
			if sourcesTotal > 0 {
				share := float64(o.Sources.Gone) / float64(sourcesTotal)
				verdict(&g, share >= riskSourcesGone, fmt.Sprintf("%d of %d cited sources gone", o.Sources.Gone, sourcesTotal))
			} else {
				g.Why = "no cited source was checked"
			}
		default:
			g.Why = "nothing the market rows measure can show it"
		}
		grades = append(grades, g)
	}
	if len(risks) > 0 && judged == 0 {
		return nil, grades
	}
	return &happened, grades
}
