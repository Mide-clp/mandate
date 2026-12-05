// Package scoring turns a report into two transparent axes.
//
// The evidence axis (Score, Version evidence-v1) says how well a case is
// researched: for each component, how much weighted supporting evidence
// exists against a target, discounted by the share of contradicting
// evidence. Supported risk findings subtract up to 30 points. It is the
// arithmetic stored as "score-v2" before the value axis existed (v1 plus an
// attention component); those rows keep their label (LegacyVersions). It stays in
// reports.score_total, so every reader of the old number reads the same
// scale.
//
// The value axis (Value in value.go, ValueVersion) says how attractive the
// opportunity is: the expected gap to fair value, its band, and one of five
// direction words.
// Every number is inspectable in the report's components JSON, and the
// retro loop refits the weights and targets from outcomes later.
package scoring

import (
	"fmt"
	"math"
)

// Version is the evidence axis's version.
const Version = "evidence-v1"

// LegacyVersions are stored score_version labels and what they were. A
// "score-v2" row is the evidence-v1 arithmetic under its old name.
var LegacyVersions = map[string]string{
	"score-v1": "evidence coverage without the attention component",
	"score-v2": "the same arithmetic as evidence-v1",
}

// Row is the part of an evidence row the scorer reads.
type Row struct {
	Component   string
	Reliability string
	Supports    bool
}

// Component is one scored dimension: the points it can earn and how much
// weighted support counts as full coverage.
type Component struct {
	Key    string
	Max    float64
	Target float64
}

// Components sum to 100 points. Risk is scored separately as a penalty.
var Components = []Component{
	{"project_quality", 14, 3},
	{"traction", 15, 3},
	{"team", 9, 2},
	{"development", 10, 2},
	{"tokenomics", 10, 2},
	{"liquidity", 10, 2},
	{"onchain", 10, 2},
	{"social", 4, 2},
	{"attention", 4, 2},
	{"narrative", 8, 2},
	{"mispricing", 6, 3},
}

const (
	RiskComponent  = "risk"
	MaxRiskPenalty = 30.0
	riskPointsEach = 5.0
)

// Weight of one evidence row by the reliability of its source.
var Weights = map[string]float64{
	"primary":   1.0,
	"secondary": 0.6,
	"official":  0.5,
	"social":    0.25,
	"unknown":   0.1,
}

type ComponentResult struct {
	Points   float64 `json:"points"`
	Max      float64 `json:"max"`
	Support  float64 `json:"support"`
	Contra   float64 `json:"contra"`
	Rows     int     `json:"rows"`
	Coverage float64 `json:"coverage"`
	Why      string  `json:"why"`
}

type Result struct {
	Version    string                     `json:"version"`
	Total      float64                    `json:"total"`
	Penalty    float64                    `json:"penalty"`
	Components map[string]ComponentResult `json:"components"`
	RiskRows   int                        `json:"risk_rows"`
}

func weight(reliability string) float64 {
	if w, ok := Weights[reliability]; ok {
		return w
	}
	return Weights["unknown"]
}

// EquityVersion is the evidence axis for a stock: the same arithmetic over
// the equity components.
const EquityVersion = "evidence-equity-v1"

// EquityComponents are a stock's score components, summing to 100: what the
// four equity researchers own (business, fundamentals, ownership, news) and
// the technicals and liquidity computed in code. Risk is the same penalty.
var EquityComponents = []Component{
	{"business_quality", 14, 3},
	{"moat", 8, 2},
	{"management", 8, 2},
	{"fundamentals", 16, 3},
	{"balance_sheet", 10, 2},
	{"valuation", 14, 3},
	{"insider_flows", 8, 2},
	{"ownership", 6, 2},
	{"dilution", 4, 1},
	{"narrative", 6, 2},
	{"attention", 2, 1},
	{"technicals", 2, 1},
	{"liquidity", 2, 1},
}

// ScoreFor scores a report by its subject's kind: a stock on the equity
// components, everything else on the crypto ones.
func ScoreFor(kind string, rows []Row) Result {
	if kind == "stock" {
		return score(rows, EquityComponents, EquityVersion)
	}
	return Score(rows)
}

// Score computes the result for one run's evidence rows.
func Score(rows []Row) Result { return score(rows, Components, Version) }

func score(rows []Row, comps []Component, version string) Result {
	res := Result{Version: version, Components: map[string]ComponentResult{}}
	byComp := map[string][]Row{}
	for _, r := range rows {
		byComp[r.Component] = append(byComp[r.Component], r)
	}
	sum := 0.0
	for _, c := range comps {
		cr := ComponentResult{Max: c.Max}
		for _, r := range byComp[c.Key] {
			cr.Rows++
			if r.Supports {
				cr.Support += weight(r.Reliability)
			} else {
				cr.Contra += weight(r.Reliability)
			}
		}
		cr.Coverage = math.Min(1, cr.Support/c.Target)
		factor := 0.0
		if cr.Support+cr.Contra > 0 {
			factor = cr.Support / (cr.Support + cr.Contra)
		}
		cr.Points = round1(c.Max * cr.Coverage * factor)
		cr.Why = fmt.Sprintf("%d rows, support %.2f of target %.0f, contra %.2f", cr.Rows, cr.Support, c.Target, cr.Contra)
		res.Components[c.Key] = cr
		sum += cr.Points
	}
	for _, r := range byComp[RiskComponent] {
		res.RiskRows++
		if r.Supports {
			res.Penalty += weight(r.Reliability) * riskPointsEach
		}
	}
	res.Penalty = round1(math.Min(MaxRiskPenalty, res.Penalty))
	res.Total = round1(math.Max(0, sum-res.Penalty))
	return res
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
