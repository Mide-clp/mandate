package retro

import (
	"math"
	"sort"
)

// Result is the metric set over a batch of graded outcomes. Pointer fields
// are nil when too few items carried the values they need.
type Result struct {
	Items              int      `json:"items"`                // outcomes considered
	Scored             int      `json:"scored"`               // with both a score and an excess return
	Spearman           *float64 `json:"spearman"`             // rank correlation of score with excess return
	MeanBrier          *float64 `json:"mean_brier"`           // over outcomes with a direction verdict
	PrecisionTopDecile *float64 `json:"precision_top_decile"` // share of the top decile by score with positive excess return
	DirectionAccuracy  *float64 `json:"direction_accuracy"`   // share of direction calls that were right
	CostPerReport      float64  `json:"cost_per_report"`      // mean cost in USD over all items
	// MeanBrier above is the confidence Brier (a thesis confidence scored as
	// if it were the call's probability); MeanBrierDirection scores the
	// probability the report's own scenarios gave the call.
	MeanBrierDirection *float64 `json:"mean_brier_direction"`
	// Neutral calls are judged against a volatility band, directional ones
	// against the report's band: their accuracies are reported apart, each
	// with its count, so a run of easy neutral calls cannot carry the rate.
	NeutralAccuracy     *float64 `json:"neutral_accuracy"`
	NeutralJudged       int      `json:"neutral_judged"`
	DirectionalAccuracy *float64 `json:"directional_accuracy"`
	DirectionalJudged   int      `json:"directional_judged"`
}

// Metrics computes the eval metrics over graded outcomes, normally the
// 30-day rows. Risk recall waits for the risk grader. Spearman needs at
// least three scored items; the top decile is at least one item.
func Metrics(outcomes []Graded) Result {
	res := Result{Items: len(outcomes)}
	if len(outcomes) == 0 {
		return res
	}
	type pair struct{ score, excess float64 }
	var pairs []pair
	var briers, dirBriers []float64
	right, judged := 0, 0
	nRight, dRight := 0, 0
	cost := 0.0
	for _, o := range outcomes {
		cost += o.CostUSD
		if o.Score != nil && o.ExcessReturnPct != nil {
			pairs = append(pairs, pair{*o.Score, *o.ExcessReturnPct})
		}
		if o.Brier != nil {
			briers = append(briers, *o.Brier)
		}
		if o.BrierDirection != nil {
			dirBriers = append(dirBriers, *o.BrierDirection)
		}
		if o.DirectionCorrect != nil {
			judged++
			if *o.DirectionCorrect {
				right++
			}
			switch o.Direction {
			case "neutral":
				res.NeutralJudged++
				if *o.DirectionCorrect {
					nRight++
				}
			case "undervalued", "overvalued":
				res.DirectionalJudged++
				if *o.DirectionCorrect {
					dRight++
				}
			}
		}
	}
	if len(dirBriers) > 0 {
		res.MeanBrierDirection = ptr(mean(dirBriers))
	}
	if res.NeutralJudged > 0 {
		res.NeutralAccuracy = ptr(float64(nRight) / float64(res.NeutralJudged))
	}
	if res.DirectionalJudged > 0 {
		res.DirectionalAccuracy = ptr(float64(dRight) / float64(res.DirectionalJudged))
	}
	res.CostPerReport = cost / float64(len(outcomes))
	res.Scored = len(pairs)
	if len(briers) > 0 {
		res.MeanBrier = ptr(mean(briers))
	}
	if judged > 0 {
		res.DirectionAccuracy = ptr(float64(right) / float64(judged))
	}
	if len(pairs) >= 3 {
		xs := make([]float64, len(pairs))
		ys := make([]float64, len(pairs))
		for i, p := range pairs {
			xs[i], ys[i] = p.score, p.excess
		}
		if rho, ok := Spearman(xs, ys); ok {
			res.Spearman = ptr(rho)
		}
	}
	if len(pairs) > 0 {
		sorted := append([]pair(nil), pairs...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].score > sorted[j].score })
		k := int(math.Ceil(float64(len(sorted)) / 10))
		if k < 1 {
			k = 1
		}
		hits := 0
		for _, p := range sorted[:k] {
			if p.excess > 0 {
				hits++
			}
		}
		res.PrecisionTopDecile = ptr(float64(hits) / float64(k))
	}
	return res
}

// Spearman is the rank correlation of xs with ys, average ranks for ties.
// ok is false when either side is constant.
func Spearman(xs, ys []float64) (float64, bool) {
	if len(xs) != len(ys) || len(xs) < 2 {
		return 0, false
	}
	rx, ry := ranks(xs), ranks(ys)
	mx, my := mean(rx), mean(ry)
	var sxy, sxx, syy float64
	for i := range rx {
		dx, dy := rx[i]-mx, ry[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return 0, false
	}
	return sxy / math.Sqrt(sxx*syy), true
}

// ranks assigns 1-based ranks with ties sharing the average rank.
func ranks(v []float64) []float64 {
	idx := make([]int, len(v))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return v[idx[a]] < v[idx[b]] })
	out := make([]float64, len(v))
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && v[idx[j+1]] == v[idx[i]] {
			j++
		}
		avg := float64(i+j+2) / 2 // ranks are 1-based: positions i..j are ranks i+1..j+1
		for k := i; k <= j; k++ {
			out[idx[k]] = avg
		}
		i = j + 1
	}
	return out
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}
