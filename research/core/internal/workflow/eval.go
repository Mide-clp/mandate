package workflow

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

// The eval gate for proposals. A proposal names one primary metric and an
// expected delta. For a weight or scorer change the held-out half of the
// eval set is rescored here from stored evidence with no model call, and
// retro.Metrics compares baseline and candidate. The pass rule is the
// plan's: the primary metric improves by at least the expected delta, no
// other metric worsens by more than 5 percent, cost rises at most 20
// percent, and at least 30 items. A failure still opens the PR, labelled
// eval-failed. Prompt changes need the worker's replay mode: Deps.ReplayEval
// is the hook, and without it the verdict is replay-pending.

// Eval verdicts.
const (
	VerdictPass          = "pass"
	VerdictFailed        = "eval-failed"
	VerdictTooFewItems   = "too-few-items"
	VerdictReplayPending = "replay-pending"
)

// Pass rule constants.
const (
	EvalMinItems        = 30
	EvalMaxWorsenPct    = 5.0
	EvalMaxCostRisePct  = 20.0
	EvalHeldOutPercent  = 30
	evalHeldOutBoundary = 100 - EvalHeldOutPercent
)

// Metric names a proposal may name as primary, as the proposals table
// documents them. risk_recall waits for the risk grader.
var evalMetrics = []string{"spearman", "mean_brier", "precision_top_decile", "direction_accuracy", "cost_per_report"}

// lowerIsBetter marks the metrics where a decrease is an improvement.
var lowerIsBetter = map[string]bool{"mean_brier": true, "cost_per_report": true}

// KnownMetric reports whether name is a metric the eval can measure.
func KnownMetric(name string) bool {
	for _, m := range evalMetrics {
		if m == name {
			return true
		}
	}
	return false
}

// EvalItem is one report with a 30-day outcome and the evidence rows the
// rescorer reads.
type EvalItem struct {
	ReportID  string
	SubjectID string
	Rows      []scoring.Row
	Outcome   retro.Graded
}

// EvalResult is one eval run.
type EvalResult struct {
	Kind       string             `json:"kind"` // rescore, replay
	Verdict    string             `json:"verdict"`
	Primary    string             `json:"primary"`
	Expected   float64            `json:"expected_delta"`
	Actual     float64            `json:"actual_delta"`
	Items      int                `json:"items"`
	TrainItems int                `json:"train_items"`
	Baseline   retro.Result       `json:"baseline"`
	Candidate  retro.Result       `json:"candidate"`
	Deltas     map[string]float64 `json:"deltas"`
	Reasons    []string           `json:"reasons"`
	CostUSD    float64            `json:"cost_usd"` // what the eval itself cost: zero for a rescore
}

// Map is the result as stage output.
func (r EvalResult) Map() map[string]any {
	return toMap(r)
}

// HeldOut reports whether a subject sits in the held-out 30 percent. The
// split is by a hash of the subject id, so no subject is in both halves and
// the split never moves as items are added.
func HeldOut(subjectID string) bool {
	sum := sha256.Sum256([]byte(subjectID))
	return binary.BigEndian.Uint32(sum[:4])%100 >= evalHeldOutBoundary
}

// SplitItems divides items into train and held-out halves.
func SplitItems(items []EvalItem) (train, heldout []EvalItem) {
	for _, it := range items {
		if HeldOut(it.SubjectID) {
			heldout = append(heldout, it)
		} else {
			train = append(train, it)
		}
	}
	return train, heldout
}

// ScorerParams are the numbers a weight or scorer proposal may change.
type ScorerParams struct {
	Weights        map[string]float64 `json:"weights"`
	Max            map[string]float64 `json:"max"`
	Target         map[string]float64 `json:"targets"`
	MaxRiskPenalty float64            `json:"max_risk_penalty"`
	RiskPointsEach float64            `json:"risk_points_each"`
}

// CurrentParams are the live scorer's numbers. The risk points per row are
// unexported in the scoring package; the equality test against
// scoring.Score keeps the copy honest.
func CurrentParams() ScorerParams {
	p := ScorerParams{Weights: map[string]float64{}, Max: map[string]float64{}, Target: map[string]float64{},
		MaxRiskPenalty: scoring.MaxRiskPenalty, RiskPointsEach: 5}
	for k, v := range scoring.Weights {
		p.Weights[k] = v
	}
	for _, c := range scoring.Components {
		p.Max[c.Key] = c.Max
		p.Target[c.Key] = c.Target
	}
	return p
}

// CandidateParams applies a proposal's scope over the current numbers:
// scope.weights, scope.max and scope.targets override per key, and
// scope.max_risk_penalty and scope.risk_points_each replace the risk rule.
func CandidateParams(scope map[string]any) ScorerParams {
	p := CurrentParams()
	over := func(dst map[string]float64, key string) {
		if m, ok := scope[key].(map[string]any); ok {
			for k, v := range m {
				if f, ok := number(v); ok {
					dst[k] = f
				}
			}
		}
	}
	over(p.Weights, "weights")
	over(p.Max, "max")
	over(p.Target, "targets")
	if f, ok := number(scope["max_risk_penalty"]); ok {
		p.MaxRiskPenalty = f
	}
	if f, ok := number(scope["risk_points_each"]); ok {
		p.RiskPointsEach = f
	}
	return p
}

// Rescore is scoring.Score with the numbers as parameters. With
// CurrentParams it returns the same total as the live scorer.
func Rescore(p ScorerParams, rows []scoring.Row) float64 {
	w := func(rel string) float64 {
		if v, ok := p.Weights[rel]; ok {
			return v
		}
		return p.Weights["unknown"]
	}
	type acc struct{ support, contra float64 }
	by := map[string]*acc{}
	penalty := 0.0
	for _, r := range rows {
		if r.Component == scoring.RiskComponent {
			if r.Supports {
				penalty += w(r.Reliability) * p.RiskPointsEach
			}
			continue
		}
		a := by[r.Component]
		if a == nil {
			a = &acc{}
			by[r.Component] = a
		}
		if r.Supports {
			a.support += w(r.Reliability)
		} else {
			a.contra += w(r.Reliability)
		}
	}
	sum := 0.0
	for _, c := range scoring.Components {
		a := by[c.Key]
		if a == nil {
			continue
		}
		target := p.Target[c.Key]
		cov := 1.0
		if target > 0 {
			cov = math.Min(1, a.support/target)
		}
		factor := 0.0
		if a.support+a.contra > 0 {
			factor = a.support / (a.support + a.contra)
		}
		sum += round1(p.Max[c.Key] * cov * factor)
	}
	penalty = round1(math.Min(p.MaxRiskPenalty, penalty))
	return round1(math.Max(0, sum-penalty))
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

// metricValue reads one named metric from a result.
func metricValue(r retro.Result, name string) (float64, bool) {
	get := func(p *float64) (float64, bool) {
		if p == nil {
			return 0, false
		}
		return *p, true
	}
	switch name {
	case "spearman":
		return get(r.Spearman)
	case "mean_brier":
		return get(r.MeanBrier)
	case "precision_top_decile":
		return get(r.PrecisionTopDecile)
	case "direction_accuracy":
		return get(r.DirectionAccuracy)
	case "cost_per_report":
		return r.CostPerReport, true
	}
	return 0, false
}

// improvement is candidate minus baseline, sign-flipped for metrics where
// lower is better, so a positive number is always better.
func improvement(name string, base, cand float64) float64 {
	if lowerIsBetter[name] {
		return base - cand
	}
	return cand - base
}

// EvaluateRescore rescores the held-out items under the proposal's scope
// and applies the pass rule.
func EvaluateRescore(items []EvalItem, p Proposal) EvalResult {
	train, held := SplitItems(items)
	cand := CandidateParams(p.Scope)
	base := CurrentParams()
	var baseG, candG []retro.Graded
	for _, it := range held {
		b, c := it.Outcome, it.Outcome
		bs, cs := Rescore(base, it.Rows), Rescore(cand, it.Rows)
		b.Score, c.Score = &bs, &cs
		baseG = append(baseG, b)
		candG = append(candG, c)
	}
	res := EvalResult{Kind: "rescore", Primary: p.Metric, Expected: p.ExpectedDelta, Items: len(held), TrainItems: len(train),
		Baseline: retro.Metrics(baseG), Candidate: retro.Metrics(candG)}
	return ApplyPassRule(res)
}

// ApplyPassRule fills Deltas, Actual, Verdict and Reasons from Baseline and
// Candidate. Exported for the replay hook, which measures the same way.
func ApplyPassRule(res EvalResult) EvalResult {
	res.Deltas = map[string]float64{}
	res.Reasons = nil
	for _, m := range evalMetrics {
		b, okb := metricValue(res.Baseline, m)
		c, okc := metricValue(res.Candidate, m)
		if okb && okc {
			res.Deltas[m] = c - b
		}
	}
	ok := true
	fail := func(format string, args ...any) {
		ok = false
		res.Reasons = append(res.Reasons, fmt.Sprintf(format, args...))
	}
	if res.Items < EvalMinItems {
		res.Verdict = VerdictTooFewItems
		res.Reasons = append(res.Reasons, fmt.Sprintf("%d held-out items, at least %d required", res.Items, EvalMinItems))
		return res
	}
	if !KnownMetric(res.Primary) {
		fail("primary metric %q is not one the eval measures", res.Primary)
	} else {
		b, okb := metricValue(res.Baseline, res.Primary)
		c, okc := metricValue(res.Candidate, res.Primary)
		if !okb || !okc {
			fail("primary metric %s could not be computed on the held-out items", res.Primary)
		} else {
			res.Actual = improvement(res.Primary, b, c)
			if want := math.Abs(res.Expected); res.Actual+1e-12 < want {
				fail("%s improved by %.4f, expected at least %.4f", res.Primary, res.Actual, want)
			}
		}
	}
	names := append([]string(nil), evalMetrics...)
	sort.Strings(names)
	for _, m := range names {
		if m == res.Primary || m == "cost_per_report" {
			continue
		}
		b, okb := metricValue(res.Baseline, m)
		c, okc := metricValue(res.Candidate, m)
		if !okb || !okc {
			continue
		}
		worse := -improvement(m, b, c)
		if worse <= 0 {
			continue
		}
		pct := 100.0
		if b != 0 {
			pct = worse / math.Abs(b) * 100
		}
		if pct > EvalMaxWorsenPct {
			fail("%s worsened by %.1f%%, at most %.0f%% allowed", m, pct, EvalMaxWorsenPct)
		}
	}
	bc, cc := res.Baseline.CostPerReport, res.Candidate.CostPerReport
	if bc > 0 {
		if rise := (cc - bc) / bc * 100; rise > EvalMaxCostRisePct {
			fail("cost per report rose %.1f%%, at most %.0f%% allowed", rise, EvalMaxCostRisePct)
		}
	} else if cc > 0 {
		fail("cost per report rose from zero to %.4f", cc)
	}
	if ok {
		res.Verdict = VerdictPass
	} else {
		res.Verdict = VerdictFailed
	}
	return res
}
