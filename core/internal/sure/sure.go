// Package sure scores how well a memo's decision is supported, out of 100,
// and how much the challenger took off (F30). Code scores the evidence; the
// AI never scores itself. The number is not the chance the trade does well.
//
// Ported from the harness's core/internal/scoring/scoring.go (Score, commit
// 6053522e, pick H36): the per-component arithmetic (points = max ×
// coverage × support ÷ (support + contra), coverage = min(1, support ÷
// target)) and the version string pattern. Changes: the components are
// Steward's five claim kinds with weights in one table; every kept claim
// weighs 1 (claims rest on stored facts, so there is no source reliability
// to weigh); the risk penalty is replaced by the challenger's deduction, an
// idea taken from confidence_haircut in worker/worker/pipeline.py (lines 466
// to 468) and its 0 to 0.5 bound (worker/worker/schemas/__init__.py:102),
// but computed by code from the attacks that landed instead of stated by
// the model. The value axis (value.go) is not carried.
package sure

import (
	"fmt"
	"math"
)

// Version names this arithmetic on stored scores.
const Version = "sure-v1"

// Kind is one claim kind: the points it can earn and how many supporting
// claims count as full coverage.
type Kind struct {
	Key    string  `json:"kind"`
	Label  string  `json:"label"`
	Max    float64 `json:"max"`
	Target float64 `json:"target"`
}

// Kinds sum to 100 points. This is the one table of weights.
var Kinds = []Kind{
	{"price", "Price", 25, 2},
	{"depth", "Pool depth", 25, 2},
	{"flow", "Trades and flow", 20, 2},
	{"holders", "Holders", 15, 1},
	{"context", "Market context", 15, 1},
}

// Challenger deduction: a refuted claim takes off its full weight, a
// weakened one half; unverifiable takes nothing. The share is capped.
const (
	RefutedWeight  = 1.0
	WeakenedWeight = 0.5
	MaxHaircut     = 0.5
)

// Claim is the part of a claim and its attack the scorer reads.
type Claim struct {
	Kind     string
	Supports bool // supports the memo's decision
	// Kept is false for a claim dropped for citing an unknown fact.
	Kept bool
	// Verdict is the challenger's verdict on it: refuted, weakened,
	// unverifiable, or "" when not attacked.
	Verdict string
}

// Part is one kind's score.
type Part struct {
	Kind     string  `json:"kind"`
	Claims   int     `json:"claims"`
	Points   float64 `json:"points"`
	Max      float64 `json:"max"`
	Support  float64 `json:"support"`
	Contra   float64 `json:"contra"`
	Coverage float64 `json:"coverage"`
	Why      string  `json:"why"`
}

// Result is stored on run.score.
type Result struct {
	Version   string  `json:"version"`
	Support   float64 `json:"support"`
	Deduction float64 `json:"deduction"`
	Total     float64 `json:"total"`
	Haircut   float64 `json:"haircut"`
	Parts     []Part  `json:"parts"`
	Sentence  string  `json:"sentence"`
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

// Score computes the result for one memo's claims. The same claims always
// give the same result.
func Score(claims []Claim) Result {
	res := Result{Version: Version, Parts: []Part{}}
	by := map[string][]Claim{}
	landed, supporting := 0.0, 0
	for _, c := range claims {
		if !c.Kept {
			continue
		}
		by[c.Kind] = append(by[c.Kind], c)
		if c.Supports {
			supporting++
			switch c.Verdict {
			case "refuted":
				landed += RefutedWeight
			case "weakened":
				landed += WeakenedWeight
			}
		}
	}
	sum := 0.0
	for _, k := range Kinds {
		p := Part{Kind: k.Key, Max: k.Max}
		for _, c := range by[k.Key] {
			p.Claims++
			if c.Supports {
				p.Support++
			} else {
				p.Contra++
			}
		}
		p.Coverage = math.Min(1, p.Support/k.Target)
		factor := 0.0
		if p.Support+p.Contra > 0 {
			factor = p.Support / (p.Support + p.Contra)
		}
		p.Points = round1(k.Max * p.Coverage * factor)
		p.Why = fmt.Sprintf("%d claims, %.0f supporting of a target of %.0f, %.0f against", p.Claims, p.Support, k.Target, p.Contra)
		res.Parts = append(res.Parts, p)
		sum += p.Points
	}
	res.Support = round1(sum)
	if supporting > 0 {
		res.Haircut = math.Min(MaxHaircut, landed/float64(supporting))
	}
	res.Deduction = round1(res.Support * res.Haircut)
	res.Total = round1(math.Max(0, res.Support-res.Deduction))
	res.Sentence = fmt.Sprintf("Supported %s of 100; the challenger took off %s, leaving %s.",
		trim(res.Support), trim(res.Deduction), trim(res.Total))
	return res
}

func trim(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}
