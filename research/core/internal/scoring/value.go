package scoring

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ValueVersion is the value axis's version.
const ValueVersion = "value-v1"

// The five direction words (docs/design/skills-index.md), most attractive
// first.
const (
	StronglyUndervalued = "strongly undervalued"
	Undervalued         = "undervalued"
	Neutral             = "neutral"
	Overvalued          = "overvalued"
	StronglyOvervalued  = "strongly overvalued"
)

// Words lists the direction words in scale order.
var Words = []string{StronglyUndervalued, Undervalued, Neutral, Overvalued, StronglyOvervalued}

// DefaultBandPct is the outperformance band when a report gives none: the
// gap a direction call needs before it counts.
const DefaultBandPct = 15.0

// Band is one step of the valuation confidence scale: the IPCC word for
// the confidence and the half width of the fair value range around the
// estimate, in percent of fair value (Morningstar's uncertainty bands,
// docs/design/research/02-research-terminals.md pattern 6). The middle
// widths are the provisional midpoints the research proposed.
type Band struct {
	Word     string
	Above    float64 // the confidence must be above this (at least, for the last two)
	WidthPct float64 // 0 means unrated: no range is drawn
}

// Bands, most confident first.
var Bands = []Band{
	{"very likely", 0.90, 22.5},
	{"likely", 0.66, 32.5},
	{"as likely as not", 0.33, 47.5},
	{"unlikely", 0.10, 62.5},
	{"unrated", -1, 0},
}

// BandFor returns the band for a valuation confidence.
func BandFor(confidence float64) Band {
	for i, b := range Bands {
		if i < 2 && confidence > b.Above {
			return b
		}
		if i >= 2 && confidence >= b.Above {
			return b
		}
	}
	return Bands[len(Bands)-1]
}

// Scenario is one of a report's bear, base and bull cases.
type Scenario struct {
	Name             string
	Probability      float64
	ImpliedChangePct *float64
}

// ValueInput is everything the value axis reads, all of it stored on the
// report, its run and its bundle: no model is asked anything.
type ValueInput struct {
	Direction  string  // undervalued, overvalued, neutral
	Confidence float64 // the report's confidence, the Contrarian's haircut already in it
	BandPct    float64 // the report's outperformance band; 0 means DefaultBandPct
	Scenarios  []Scenario
	GapText    string  // valuation.gap, free text
	Haircut    float64 // the Contrarian's confidence haircut, 0 to 1, widens the range
	// Mispricing is the evidence axis's mispricing component as a share of
	// its maximum (0 to 1): a valuation nobody sourced is trusted half as much.
	Mispricing  float64
	RiskPenalty float64 // the evidence axis's risk penalty, 0 to MaxRiskPenalty
}

// ValueResult is the value axis of one report.
type ValueResult struct {
	Version    string   `json:"version"`
	Score      float64  `json:"score"`      // 0 to 100, 50 is fairly priced, above is undervalued
	Word       string   `json:"word"`       // one of Words
	GapPct     float64  `json:"gap_pct"`    // expected fair value over price, minus one, in percent
	LowPct     *float64 `json:"low_pct"`    // the gap at the low end of the fair value range; nil when unrated
	HighPct    *float64 `json:"high_pct"`   // the gap at the high end
	Confidence float64  `json:"confidence"` // the valuation confidence, 0 to 1
	Band       string   `json:"band"`       // the IPCC word, or unrated
	WidthPct   float64  `json:"width_pct"`  // half width of the fair value range, percent of fair value
	BandPct    float64  `json:"band_pct"`   // the outperformance band the words were judged against
	Basis      string   `json:"basis"`      // scenarios, gap_text, direction or none
	Why        []string `json:"why"`
}

// Value computes the value axis.
//
// The gap G (fair value over price, minus one, in percent) comes from, in
// order: the probability weighted scenarios when at least two carry an
// implied change; a number in the valuation's gap sentence ("undervalued by
// about 40%", "a third", "half"); the direction alone, as one band. The
// valuation confidence is the report's confidence, halved when the
// mispricing component has no supporting evidence. The fair value range
// is plus or minus the band width for that confidence (wider when the
// scenarios disagree more, and by the Contrarian's haircut). Words:
// strongly undervalued needs a gap of two bands and the whole range above
// the price; undervalued one band; the overvalued side mirrors it.
// The figure is 50 + 50 tanh(G x confidence x risk factor / 50).
func Value(in ValueInput) ValueResult {
	res := ValueResult{Version: ValueVersion, BandPct: in.BandPct}
	if res.BandPct <= 0 {
		res.BandPct = DefaultBandPct
	}
	t := res.BandPct
	sign := 0.0
	switch strings.ToLower(strings.TrimSpace(in.Direction)) {
	case "undervalued":
		sign = 1
	case "overvalued":
		sign = -1
	}

	g, spread, basis := 0.0, 0.0, "none"
	if mean, sd, ok := scenarioGap(in.Scenarios); ok {
		g, spread, basis = mean, sd, "scenarios"
		res.Why = append(res.Why, fmt.Sprintf("probability weighted scenarios: %+.1f%% (spread %.1f)", mean, sd))
		if sign != 0 && g*sign < 0 {
			res.Why = append(res.Why, "the scenarios disagree with the report's direction; the scenarios are used")
		}
	} else if n, ok := gapNumber(in.GapText); ok && sign != 0 {
		basis = "gap_text"
		if sign > 0 {
			g = n
		} else {
			g = (100/(100+n) - 1) * 100 // price n% above fair value
		}
		res.Why = append(res.Why, fmt.Sprintf("the valuation's gap sentence: %q read as %+.1f%%", strings.TrimSpace(in.GapText), g))
	} else if sign != 0 {
		basis = "direction"
		g = sign * t
		res.Why = append(res.Why, fmt.Sprintf("no number for the gap: the direction %s read as one band, %+.0f%%", in.Direction, g))
	} else if strings.EqualFold(strings.TrimSpace(in.Direction), "neutral") {
		basis = "direction"
		res.Why = append(res.Why, "the report calls it neutral")
	} else {
		res.Why = append(res.Why, "the report gives no direction and no gap")
	}
	res.Basis = basis
	res.GapPct = round1(clamp(g, -100, 1000))

	conf := clamp(in.Confidence, 0, 1)
	m := clamp(in.Mispricing, 0, 1)
	res.Confidence = round3(conf * (0.5 + 0.5*m))
	res.Why = append(res.Why, fmt.Sprintf("valuation confidence %.2f: report confidence %.2f, mispricing evidence %.0f%% of its points", res.Confidence, conf, m*100))

	band := BandFor(res.Confidence)
	res.Band = band.Word
	if band.WidthPct > 0 {
		w := math.Max(band.WidthPct, spread)
		w *= 1 + clamp(in.Haircut, 0, 1)
		w = math.Min(w, 90)
		res.WidthPct = round1(w)
		ratio := 1 + res.GapPct/100
		lo := round1((ratio*(1-w/100) - 1) * 100)
		hi := round1((ratio*(1+w/100) - 1) * 100)
		res.LowPct, res.HighPct = &lo, &hi
	}

	switch {
	case res.GapPct >= 2*t && res.LowPct != nil && *res.LowPct > 0:
		res.Word = StronglyUndervalued
	case res.GapPct >= t:
		res.Word = Undervalued
	case res.GapPct <= -2*t && res.HighPct != nil && *res.HighPct < 0:
		res.Word = StronglyOvervalued
	case res.GapPct <= -t:
		res.Word = Overvalued
	default:
		res.Word = Neutral
	}

	adj := res.GapPct * res.Confidence
	if adj > 0 {
		adj *= 1 - clamp(in.RiskPenalty, 0, MaxRiskPenalty)/100
	}
	res.Score = round1(50 + 50*math.Tanh(adj/50))
	res.Why = append(res.Why, fmt.Sprintf("%s, %s band, value %.1f of 100", res.Word, res.Band, res.Score))
	return res
}

func scenarioGap(sc []Scenario) (mean, sd float64, ok bool) {
	var sumP, sumX float64
	n := 0
	for _, s := range sc {
		if s.ImpliedChangePct == nil || s.Probability <= 0 {
			continue
		}
		sumP += s.Probability
		sumX += s.Probability * *s.ImpliedChangePct
		n++
	}
	if n < 2 || sumP <= 0 {
		return 0, 0, false
	}
	mean = sumX / sumP
	var v float64
	for _, s := range sc {
		if s.ImpliedChangePct == nil || s.Probability <= 0 {
			continue
		}
		d := *s.ImpliedChangePct - mean
		v += s.Probability * d * d
	}
	return mean, math.Sqrt(v / sumP), true
}

var (
	pctRe   = regexp.MustCompile(`(\d{1,4}(?:\.\d+)?)\s*(?:%|percent|per cent)`)
	timesRe = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)\s*(?:x|times)\b`)
	words   = []struct {
		phrase string
		pct    float64
	}{{"two thirds", 66.7}, {"three quarters", 75}, {"a third", 33.3}, {"one third", 33.3}, {"a quarter", 25}, {"one quarter", 25},
		{"half", 50}, {"double", 100}, {"twice", 100}, {"triple", 200}}
)

// gapNumber reads the size of a gap from a sentence: a percentage, a
// multiple (3x is +200%), or a fraction in words. ok is false when there is
// none, or when the sentence says there is no gap.
func gapNumber(text string) (float64, bool) {
	s := strings.ToLower(text)
	if strings.TrimSpace(s) == "" || strings.HasPrefix(strings.TrimSpace(s), "none") || strings.Contains(s, "no gap") {
		return 0, false
	}
	if m := pctRe.FindStringSubmatch(s); m != nil {
		v, err := strconv.ParseFloat(m[1], 64)
		return v, err == nil
	}
	if m := timesRe.FindStringSubmatch(s); m != nil {
		v, err := strconv.ParseFloat(m[1], 64)
		if err == nil && v > 1 {
			return (v - 1) * 100, true
		}
	}
	for _, w := range words {
		if strings.Contains(s, w.phrase) {
			return w.pct, true
		}
	}
	return 0, false
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }
