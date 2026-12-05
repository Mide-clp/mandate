package api

import (
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/roles"
)

func runRow(role, status string, claims int64) map[string]any {
	return map[string]any{"role": role, "status": status, "evidence_rows": claims}
}

// A stock's deep dive as the Ondas one ran on 13 Oct 2026 (fictional
// numbers): seven roles, the equity devil's advocate in the challenge stage,
// the review recorded as synthesis, and the equity researchers counted.
func stockRuns() []map[string]any {
	return []map[string]any{
		runRow("business", "done", 10), runRow("fundamentals", "done", 0), runRow("ownership", "done", 9), runRow("news", "done", 10),
		runRow("technicals", "done", 0), runRow("contrarian_equity", "done", 0), runRow("synthesis", "done", 0),
	}
}

func planKeys(p []roles.Role) string {
	var k []string
	for _, r := range p {
		k = append(k, r.Key+":"+r.Stage)
	}
	return strings.Join(k, ",")
}

func TestBundlePlanForAStockHasOnlyItsSevenRoles(t *testing.T) {
	runs := stockRuns()
	m := bundleMarket("stock", runs)
	if m != roles.Equity {
		t.Fatalf("market = %s", m)
	}
	got := planKeys(bundlePlan(m, runs))
	want := "business:research,fundamentals:research,ownership:research,news:research,technicals:research,contrarian_equity:challenge,synthesis:review"
	if got != want {
		t.Fatalf("plan = %s", got)
	}
	// no subject kind (an older row): the equity roles that ran still make it a stock's
	if bundleMarket("", runs) != roles.Equity {
		t.Fatal("market from the runs")
	}
}

func TestBundlePlanForACoinIsUnchanged(t *testing.T) {
	runs := []map[string]any{runRow("project", "done", 4), runRow("onchain", "done", 3), runRow("contrarian", "done", 0), runRow("synthesis", "done", 0)}
	m := bundleMarket("token", runs)
	got := planKeys(bundlePlan(m, runs))
	if got != "project:research,social:research,narrative:research,onchain:research,contrarian:challenge,synthesis:review" {
		t.Fatalf("plan = %s", got)
	}
	if bundleMarket("", runs) != roles.Crypto {
		t.Fatal("market from crypto runs")
	}
}

func TestBundlePlanPlacesAnUnknownRoleAmongTheResearchers(t *testing.T) {
	runs := []map[string]any{runRow("project", "done", 1), runRow("researcher", "done", 2), {"role": nil, "status": "done", "evidence_rows": int64(1)}}
	got := planKeys(bundlePlan(roles.Crypto, runs))
	if got != "project:research,social:research,narrative:research,onchain:research,researcher:research,contrarian:challenge,synthesis:review" {
		t.Fatalf("plan = %s", got)
	}
}

func TestTagRunsCountsEquityResearchersAndNamesTheRoles(t *testing.T) {
	runs := stockRuns()
	runs = append(runs, runRow("news", "failed", 2)) // a failed second try still counts its claims, once as a researcher
	s := tagRuns(roles.Equity, runs, 5)
	if s.Researchers != 4 || s.Claims != 31 || s.CodeClaims != 0 || s.Objections != 5 || s.FailedTries != 1 {
		t.Fatalf("summary = %+v", s)
	}
	byRole := map[string]map[string]any{}
	for _, r := range runs {
		byRole[r["role"].(string)] = r
	}
	if c := byRole["contrarian_equity"]; c["stage"] != roles.Challenge || c["label"] != "Devil's advocate" {
		t.Fatalf("contrarian_equity = %v", c)
	}
	if c := byRole["synthesis"]; c["stage"] != roles.Review || c["label"] != "Final review" {
		t.Fatalf("synthesis = %v", c)
	}
	if c := byRole["technicals"]; c["by"] != "code" || c["note"] != "computed in code, no AI" || c["short"] != "Technicals" {
		t.Fatalf("technicals = %v", c)
	}
	// technicals' claims are counted apart from the researchers'
	tech := []map[string]any{runRow("technicals", "done", 3)}
	if s := tagRuns(roles.Equity, tech, 0); s.Researchers != 0 || s.CodeClaims != 3 || s.Claims != 0 {
		t.Fatalf("technicals summary = %+v", s)
	}
}

func TestTagRunsForACoin(t *testing.T) {
	runs := []map[string]any{runRow("project", "done", 4), runRow("social", "done", 3), runRow("contrarian", "done", 1), runRow("synthesis", "failed", 0)}
	s := tagRuns(roles.Crypto, runs, 2)
	if s.Researchers != 2 || s.Claims != 7 || s.Objections != 2 || s.FailedTries != 1 {
		t.Fatalf("summary = %+v", s)
	}
	if runs[2]["stage"] != roles.Challenge {
		t.Fatal("contrarian stage")
	}
}

func TestBenchmarkByMarket(t *testing.T) {
	if benchmarkFor(roles.Equity) != "SPY" || benchmarkFor(roles.Crypto) != "BTC" {
		t.Fatal("benchmark")
	}
}
