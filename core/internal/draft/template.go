package draft

import (
	"fmt"
	"math"

	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
)

// Template computes the fixed default draft from the vault's facts by code,
// used when there is no AI key, and checks it as any draft is checked. For
// each measure that reads a value today it sets a limit with room against
// today's reading, never tighter than needed to hold today:
//
//   - runway_months stays at or above the lesser of 9 months and three
//     quarters of today's runway, in whole months (left out under 1 month);
//   - largest_position_share and top10_holder_share stay at or below the
//     greater of the default and today's share plus 5 points, rounded up to
//     5 points (left out above 95%);
//   - days_to_exit stays at or below the greater of 5 days and one and a
//     half times today's, in whole days;
//   - authority_live stays at or below today's count;
//   - stable_share stays at or above the lesser of 30% and three quarters of
//     today's share, rounded down to 5 points (left out when there is none);
//   - stable_peg_gap stays at or below the greater of 1% and twice today's
//     gap, rounded up to half a point;
//   - price_change_30d stays at or above the lesser of -30% and today's
//     change less 10 points, rounded down to 5 points (left out below -95%).
//
// The rationale names today's reading. The draft is labelled template.
func Template(in measures.Inputs) Draft {
	var out []Clause
	for _, m := range measures.Registry() {
		r := measures.Compute(m.Key, nil, in)
		if r.Value == nil {
			continue
		}
		v := *r.Value
		op, thr, ok := limit(m.Key, v, m.DefaultThreshold)
		if !ok {
			continue
		}
		thr = clean(thr)
		out = append(out, Clause{
			Metric: m.Key, Op: op, Threshold: thr, Unit: m.Unit,
			Severity: DefaultSeverity, ConsecutiveChecks: DefaultChecks,
			Rationale: fmt.Sprintf("Set by the template from today's reading of %s, which holds with room.", reading.Value(v, m.Unit)),
			FactIDs:   r.FactIDs,
		})
	}
	return Validate(SourceTemplate, out, in, nil)
}

func limit(metric string, v, def float64) (op string, thr float64, ok bool) {
	switch metric {
	case "runway_months":
		thr = math.Floor(math.Min(def, 0.75*v))
		return "gte", thr, thr >= 1
	case "largest_position_share", "top10_holder_share":
		thr = math.Max(def, roundUp(v+0.05, 0.05))
		return "lte", thr, thr <= 0.95
	case "days_to_exit":
		return "lte", math.Max(def, math.Ceil(1.5*v)), true
	case "authority_live":
		return "lte", v, true
	case "stable_share":
		thr = math.Min(def, roundDown(0.75*v, 0.05))
		return "gte", thr, thr > 0
	case "stable_peg_gap":
		return "lte", math.Max(def, roundUp(2*v, 0.005)), true
	case "price_change_30d":
		thr = math.Min(def, roundDown(v-0.10, 0.05))
		return "gte", thr, thr >= -0.95
	}
	return "", 0, false
}
