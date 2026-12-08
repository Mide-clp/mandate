package roles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func keys(rs []Role) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Key)
	}
	return out
}

func TestPlanPerMarket(t *testing.T) {
	if got := strings.Join(keys(Plan(Equity)), ","); got != "business,fundamentals,ownership,news,technicals,contrarian_equity,synthesis" {
		t.Fatalf("equity plan = %s", got)
	}
	if got := strings.Join(keys(Plan(Crypto)), ","); got != "project,social,narrative,onchain,contrarian,synthesis" {
		t.Fatalf("crypto plan = %s", got)
	}
	if got := strings.Join(keys(Plan("")), ","); got != strings.Join(keys(Plan(Crypto)), ",") {
		t.Fatalf("unknown market should be crypto, got %s", got)
	}
	if MarketOf("stock") != Equity || MarketOf("Stock ") != Equity || MarketOf("token") != Crypto || MarketOf("") != Crypto {
		t.Fatal("MarketOf")
	}
}

func TestStagesAndResearchers(t *testing.T) {
	for key, want := range map[string]string{"contrarian_equity": Challenge, "contrarian": Challenge, "synthesis": Review,
		"business": Research, "technicals": Research, "something_new": Research} {
		if got := StageOf(key); got != want {
			t.Errorf("StageOf(%s) = %s, want %s", key, got, want)
		}
	}
	for key, want := range map[string]bool{"business": true, "news": true, "onchain": true, "technicals": false, "contrarian_equity": false, "synthesis": false, "": false} {
		if got := IsResearcher(key); got != want {
			t.Errorf("IsResearcher(%s) = %v", key, got)
		}
	}
	if ChallengeOf(Equity) != "contrarian_equity" || ReviewOf(Equity) != "synthesis" || ChallengeOf(Crypto) != "contrarian" {
		t.Fatal("challenge or review key")
	}
	if strings.Join(Researchers(Equity), ",") != "business,fundamentals,ownership,news" {
		t.Fatalf("equity researchers = %v", Researchers(Equity))
	}
	if Label("contrarian_equity") != "Devil's advocate" || Short("technicals") != "Technicals" || Short("odd_role") != "Odd role" || Short("") != "Researcher" {
		t.Fatal("words")
	}
	if LedgerKind("contrarian_equity") != "contrarian" || LedgerKind("fundamentals") != "fundamentals" || LedgerKind("technicals") != "" {
		t.Fatal("ledger kinds")
	}
	if r, _ := LookupIn(Equity, "synthesis"); r.Agent != "synthesis_equity" {
		t.Fatalf("equity review agent = %s", r.Agent)
	}
}

// TestRegistryMatchesTheAgentFiles reads the worker's agent files, the
// source of truth, and checks every deep dive agent is here with the same
// market and the stage its task class implies.
func TestRegistryMatchesTheAgentFiles(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "worker", "agents", "*.yaml"))
	if len(files) == 0 {
		t.Skip("worker/agents not found next to the core")
	}
	byAgent := map[string]Role{}
	for _, r := range registry {
		if r.Agent != "" {
			byAgent[r.Agent] = r
		}
	}
	seen := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var a struct {
			Name      string `yaml:"name"`
			Market    string `yaml:"market"`
			TaskClass string `yaml:"task_class"`
		}
		if err := yaml.Unmarshal(raw, &a); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if a.Market == "" {
			a.Market = Crypto
		}
		stage := ""
		switch {
		case a.TaskClass == "agent_research" || a.TaskClass == "agent_research_light": // light: the cheaper researchers (0065)
			stage = Research
		case a.TaskClass == "contrarian":
			stage = Challenge
		case strings.HasPrefix(a.Name, "synthesis"):
			stage = Review
		default:
			continue // not a deep dive role (scout, proposer, watch_analyst)
		}
		seen[a.Name] = true
		r, ok := byAgent[a.Name]
		if !ok {
			t.Errorf("agent %s (%s, %s) is not in the roles registry", a.Name, a.Market, stage)
			continue
		}
		if r.Market != a.Market || r.Stage != stage {
			t.Errorf("agent %s: registry says %s/%s, the agent file %s/%s", a.Name, r.Market, r.Stage, a.Market, stage)
		}
	}
	for name := range byAgent {
		if !seen[name] {
			t.Errorf("registry names agent %s but there is no deep dive agent file for it", name)
		}
	}
}
