package figures

// Loose conditions (20 Oct 2026). Two live theme theses carried "breadth
// stays at zero" written as eq 0 and lte 0 on a figure that cannot go below
// zero: a condition that fails only on the one day breadth is exactly zero,
// which a theme worth watching almost never reaches, so it can hardly fail.
// A loose condition is no test of the thesis; the review says so and the
// build refuses a new one.
//
// The checks are conservative, on hard conditions only:
//
//   - a floor at or below the lowest value the figure can take (breadth's
//     0%), or a ceiling at or above its highest (100%), or a rule that
//     breaks only at exactly one of those ends;
//   - a rule that breaks only at exactly one value of a figure in money, a
//     percent or a multiple (eq), which a moving figure almost never reads;
//   - a floor more than LooseSigmas standard deviations below the last 90
//     days' readings (or a ceiling that far above), with at least
//     LooseMinHistory readings and some spread among them.
//
// A rule on the change from a baseline, a figure in a unit the checks do
// not read (an index, a score, a count) and a short history are left alone.
// The worker's build check (worker/worker/thesis/figures.py loose_reason)
// applies the same rules; testdata/loose.json keeps the two equal.

import (
	"fmt"
	"math"
)

const (
	// LooseSigmas is how far from the last 90 days a threshold may sit.
	LooseSigmas = 3.0
	// LooseMinHistory is the fewest daily readings the distance needs.
	LooseMinHistory = 30
)

// bounded are the figures with a lowest and a highest value.
var bounded = map[string][2]float64{
	"theme.breadth_30d":         {0, 100},
	"theme.leader_drawdown_pct": {0, 100},
}

// Bounds are a figure's lowest and highest values, when it has them.
func Bounds(metric string) (lo, hi float64, ok bool) {
	b, ok := bounded[metric]
	return b[0], b[1], ok
}

// Stats is the mean and the standard deviation (population) of xs.
func Stats(xs []float64) (mean, sd float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	for _, x := range xs {
		sd += (x - mean) * (x - mean)
	}
	return mean, math.Sqrt(sd / float64(len(xs)))
}

// Loose says why a hard condition could hardly ever fail, or "" when it
// could (as far as these conservative checks can tell). history is the
// figure's daily readings over the last 90 days, oldest first; nil skips
// the distance check.
func Loose(spec Spec, history []float64) string {
	if spec.Metric == "" || spec.Threshold == nil || PctOp(spec.Op) {
		return ""
	}
	t := *spec.Threshold
	unit := unitOf(spec)
	label := MetricLabel(spec.Metric)
	if lo, hi, ok := Bounds(spec.Metric); ok {
		v := func(x float64) string { return Value(x, unit) }
		switch {
		case spec.Op == "lt" && t <= lo:
			return fmt.Sprintf("It breaks only below %s, and %s cannot go below %s, so it can never fail", v(t), label, v(lo))
		case spec.Op == "gt" && t >= hi:
			return fmt.Sprintf("It breaks only above %s, and %s cannot go above %s, so it can never fail", v(t), label, v(hi))
		case (spec.Op == "lte" || spec.Op == "eq") && t <= lo:
			return fmt.Sprintf("It breaks only when %s is exactly %s, its lowest possible value, so it can hardly fail", label, v(lo))
		case (spec.Op == "gte" || spec.Op == "eq") && t >= hi:
			return fmt.Sprintf("It breaks only when %s is exactly %s, its highest possible value, so it can hardly fail", label, v(hi))
		}
	}
	if spec.Op == "eq" && UnitKind(unit) != "" {
		return fmt.Sprintf("It breaks only when %s reads exactly %s, which a moving figure almost never does", label, Value(t, unit))
	}
	if len(history) < LooseMinHistory || !(Under(spec.Op) || Over(spec.Op)) {
		return ""
	}
	mean, sd := Stats(history)
	if sd <= 0 {
		return ""
	}
	if Under(spec.Op) {
		if z := (mean - t) / sd; z > LooseSigmas {
			return fmt.Sprintf("Its floor of %s sits %s standard deviations below the last 90 days of %s (mean %s), so it can hardly fail",
				Value(t, unit), oneDecimal(z), label, Value(mean, unit))
		}
		return ""
	}
	if z := (t - mean) / sd; z > LooseSigmas {
		return fmt.Sprintf("Its ceiling of %s sits %s standard deviations above the last 90 days of %s (mean %s), so it can hardly fail",
			Value(t, unit), oneDecimal(z), label, Value(mean, unit))
	}
	return ""
}

// LooseOf is Loose on a stored hard condition (soft ones are never loose).
func LooseOf(kind string, raw []byte, history []float64) string {
	if kind != "hard" {
		return ""
	}
	return Loose(ParseSpec(raw), history)
}

func oneDecimal(x float64) string {
	return trim(fmt.Sprintf("%.1f", math.Round(x*10)/10))
}
