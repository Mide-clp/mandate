package api

import (
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/roles"
)

// The Deep dive page's role layer (GET /api/bundles/{id}): which roles this
// bundle's kind runs, which stage each run sits in, and the counts the page
// prints under its flow, all from the roles registry rather than lists of
// crypto names, so a stock's deep dive (business, fundamentals, ownership,
// news, technicals, its own devil's advocate) reads like a coin's.

// bundleSummary is what the page prints under the flow.
type bundleSummary struct {
	Researchers int `json:"researchers"`  // AI researcher roles that ran
	Claims      int `json:"claims"`       // claims those researchers wrote
	CodeClaims  int `json:"code_claims"`  // claims steps done in code wrote (technicals)
	Objections  int `json:"objections"`   // the devil's advocate's objections
	FailedTries int `json:"failed_tries"` // runs that failed, any role
}

// bundleMarket is the bundle's market: from its subject's kind, else from
// the roles that ran (a run of an equity only role makes it a stock's).
func bundleMarket(kind string, runs []map[string]any) string {
	if strings.TrimSpace(kind) != "" {
		return roles.MarketOf(kind)
	}
	for _, r := range runs {
		key, _ := r["role"].(string)
		if rr, ok := roles.Lookup(key); ok && rr.Market == roles.Equity && key != roles.ReviewOf(roles.Equity) {
			return roles.Equity
		}
	}
	return roles.Crypto
}

// bundlePlan is the market's roles in order, with any role that ran but is
// not in the plan (an older or one-off researcher) placed among the
// researchers, before the challenge.
func bundlePlan(market string, runs []map[string]any) []roles.Role {
	plan := roles.Plan(market)
	in := map[string]bool{}
	for _, r := range plan {
		in[r.Key] = true
	}
	var extra []roles.Role
	for _, r := range runs {
		key, _ := r["role"].(string)
		if key == "" {
			key = "researcher"
		}
		if in[key] {
			continue
		}
		in[key] = true
		rr, ok := roles.Lookup(key)
		if !ok {
			rr = roles.Role{Key: key, Market: market, Stage: roles.Research, By: "ai", Label: roles.Label(key), Short: roles.Short(key)}
		}
		extra = append(extra, rr)
	}
	if len(extra) == 0 {
		return plan
	}
	out := make([]roles.Role, 0, len(plan)+len(extra))
	placed := false
	for _, r := range plan {
		if !placed && r.Stage != roles.Research {
			out = append(out, extra...)
			placed = true
		}
		out = append(out, r)
	}
	if !placed {
		out = append(out, extra...)
	}
	return out
}

// tagRuns writes each run's stage and words onto its row, and returns the
// counts the page prints.
func tagRuns(market string, runs []map[string]any, attacks int) bundleSummary {
	s := bundleSummary{Objections: attacks}
	ran := map[string]bool{}
	for _, r := range runs {
		key, _ := r["role"].(string)
		rr, ok := roles.LookupIn(market, key)
		if !ok {
			rr = roles.Role{Key: key, Stage: roles.Research, By: "ai", Label: roles.Label(key), Short: roles.Short(key)}
		}
		r["stage"], r["label"], r["short"], r["by"] = rr.Stage, rr.Label, rr.Short, rr.By
		if rr.Note != "" {
			r["note"] = rr.Note
		}
		n := toInt(r["evidence_rows"])
		if status, _ := r["status"].(string); status == "failed" {
			s.FailedTries++
		}
		if rr.Stage != roles.Research {
			continue
		}
		if rr.By == "code" {
			s.CodeClaims += n
			continue
		}
		if !ran[key] {
			ran[key] = true
			s.Researchers++
		}
		s.Claims += n
	}
	return s
}

// benchmarkFor is what the call is measured against when the report does
// not say: SPY for a stock, BTC otherwise.
func benchmarkFor(market string) string {
	if market == roles.Equity {
		return "SPY"
	}
	return "BTC"
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}
