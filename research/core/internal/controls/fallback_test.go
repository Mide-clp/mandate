package controls

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/settings"
)

// headlineTier is the rate tier model_prices' headline columns hold.
var headlineTier = map[string]string{"deepseek": "peak", "google": "le_200k", "anthropic": "standard"}

// testPrices is the shipped price table's blended prices, as the worker
// computes them from its copy (worker/worker/fallback.py blended).
func testPrices(t *testing.T) map[string]float64 {
	t.Helper()
	raw, err := os.ReadFile("../../../platform/go/ledger/prices/2026-10-09.1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Models []struct {
			Provider string                       `json:"provider"`
			Model    string                       `json:"model"`
			Tiers    map[string]map[string]string `json:"tiers"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	num := func(s string) *float64 {
		if s == "" {
			return nil
		}
		v, _ := strconv.ParseFloat(s, 64)
		return &v
	}
	for _, m := range doc.Models {
		r := m.Tiers[headlineTier[m.Provider]]
		if b, ok := settings.Blend(num(r["uncached_input"]), num(r["cache_read"]), num(r["output"])); ok {
			out[m.Provider+"/"+m.Model] = b
		}
	}
	return out
}

type fallbackCases struct {
	Policy13Oct json.RawMessage `json:"policy_13_oct"`
	Cases       []struct {
		Name     string          `json:"name"`
		Policy   json.RawMessage `json:"policy"`
		Fallback bool            `json:"fallback"`
		Services map[string]struct {
			Enabled    *bool    `json:"enabled"`
			DailyCap   *float64 `json:"daily_cap"`
			SpentToday float64  `json:"spent_today"`
		} `json:"services"`
		Blocked         []string                       `json:"blocked"`
		BlockedServices map[string]map[string][]string `json:"blocked_services"`
		Switches        map[string]string              `json:"switches"`
		Chains          map[string][]string            `json:"chains"`
	} `json:"cases"`
}

// The same answers as the worker (worker/tests/test_provider_fallback.py):
// both read testdata/fallback_cases.json.
func TestFallbackSharedCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/fallback_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc fallbackCases
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	prices := testPrices(t)
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			pr := c.Policy
			if string(pr) == `"policy_13_oct"` {
				pr = doc.Policy13Oct
			}
			p, err := settings.ParsePolicy(pr)
			if err != nil {
				t.Fatal(err)
			}
			svcs := map[string]Service{}
			for id, s := range c.Services {
				on := s.Enabled == nil || *s.Enabled
				svcs[id] = Service{ID: id, Enabled: on, DailyCapUSD: s.DailyCap, SpentToday: s.SpentToday}
			}
			blocks, switches := Plan(p, svcs, time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC), time.Time{}, PlanOptions{Fallback: c.Fallback, Prices: prices})
			var kinds []string
			for k := range blocks {
				kinds = append(kinds, k)
			}
			sort.Strings(kinds)
			if strings.Join(kinds, ",") != strings.Join(c.Blocked, ",") {
				t.Fatalf("blocked %v, want %v", kinds, c.Blocked)
			}
			for k, want := range c.BlockedServices {
				b := blocks[k]
				if strings.Join(b.Capped, ",") != strings.Join(want["capped"], ",") || strings.Join(b.Off, ",") != strings.Join(want["off"], ",") {
					t.Fatalf("%s: capped %v off %v, want %v", k, b.Capped, b.Off, want)
				}
			}
			got := map[string]string{}
			for k, s := range switches {
				got[k] = s.Sentence
			}
			if len(got) != len(c.Switches) {
				t.Fatalf("switches %v, want %v", got, c.Switches)
			}
			for k, want := range c.Switches {
				if got[k] != want {
					t.Fatalf("%s: %q, want %q", k, got[k], want)
				}
			}
			for task, want := range c.Chains {
				var links []string
				for _, e := range settings.Chain(task, p, c.Fallback, prices) {
					s := e.Provider + "/" + e.Model
					if e.Auto {
						s += "*"
					}
					links = append(links, s)
				}
				if strings.Join(links, " ") != strings.Join(want, " ") {
					t.Fatalf("%s: %v, want %v", task, links, want)
				}
			}
		})
	}
}

// The 13 Oct morning in Controls' words: each step's chain, what runs and
// why the earlier ones were passed over.
func TestChainsInWords(t *testing.T) {
	raw, _ := os.ReadFile("testdata/fallback_cases.json")
	var doc fallbackCases
	_ = json.Unmarshal(raw, &doc)
	p, err := settings.ParsePolicy(doc.Policy13Oct)
	if err != nil {
		t.Fatal(err)
	}
	svcs := map[string]Service{
		"deepseek":  {ID: "deepseek", Enabled: true, DailyCapUSD: f(2), SpentToday: 2.09},
		"anthropic": {ID: "anthropic", Enabled: false},
		"google":    {ID: "google", Enabled: true, DailyCapUSD: f(2), SpentToday: 0.11},
	}
	cs := Chains(p, svcs, PlanOptions{Fallback: true, Prices: testPrices(t)})
	by := map[string]StepChain{}
	for _, c := range cs {
		by[c.Task] = c
	}
	r := by["agent_research"]
	if r.Sentence != "Research runs on Gemini 3.8 Flash: DeepSeek reached its cap and Anthropic is off." || r.Runs != 2 {
		t.Fatalf("%+v", r)
	}
	states := []string{}
	for _, l := range r.Links {
		states = append(states, l.State)
	}
	if strings.Join(states, ",") != "daily_cap,off,runs" || !r.Links[2].Auto || r.Links[0].Why != "at its own $2.00 daily cap" {
		t.Fatalf("%+v", r.Links)
	}
	g := by["grounded_search"]
	if g.Sentence != "Web search runs on Gemini 3.8 Flash." {
		t.Fatalf("%+v", g)
	}
	// with the setting off the step's own list alone: research waits
	cs = Chains(p, svcs, PlanOptions{Fallback: false, Prices: testPrices(t)})
	if cs[0].Sentence != "Research waits: DeepSeek reached its cap and Anthropic is off." || cs[0].Runs != -1 {
		t.Fatalf("%+v", cs[0])
	}
}

// A deep dive on a dearer fallback is priced at its rates: the research
// hold names the model and the figure, never more than the per case cap.
func TestHoldsAtTheFallbacksRates(t *testing.T) {
	l := Compute(3, map[string]Budget{"research": {USD: 2.65}}, Spend{ByStage: map[string]float64{"research": 2.45}})
	l.DeepDiveUSD, l.DeepDiveTyp, l.PerBundleUSD = 0.10, true, 0.40
	l.ResetsAt = time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	if _, held := l.Holds()["research"]; held {
		t.Fatal("at the first row's rates $0.20 left is enough for a $0.10 deep dive")
	}
	l.DeepDiveOn, l.DeepDiveScale = "Gemini 3.8 Flash", 3.17
	h, held := l.Holds()["research"]
	if !held {
		t.Fatal("on Gemini a deep dive costs about $0.32, more than the $0.20 left")
	}
	want := "Deep research has $0.20 of its $2.65 left today, and a deep dive on Gemini 3.8 Flash costs about $0.32 at its rates, so new deep dives wait until 00:00 UTC (1:00 pm NZ)."
	if h.Sentence != want {
		t.Fatalf("%q", h.Sentence)
	}
	l.DeepDiveScale = 30
	if h := l.Holds()["research"]; !strings.Contains(h.Sentence, "costs about $0.40 at its rates") {
		t.Fatalf("the per case cap bounds it: %q", h.Sentence)
	}
}

// The tables equal the worker's (worker/worker/fallback.py and services.py).
func TestFallbackTablesMatchTheWorker(t *testing.T) {
	src, err := os.ReadFile("../../../platform/py/research_platform/fallback.py")
	if err != nil {
		t.Skip("worker tree not checked out here")
	}
	block := func(name string) string {
		m := regexp.MustCompile(`(?s)\n` + name + `[^=]*= \{(.*?)\n\}`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s not found in fallback.py", name)
		}
		return string(m[1])
	}
	pair := regexp.MustCompile(`"([a-z0-9_.-]+)": "([a-z0-9_.-]+)"`)
	tm := block("TIER_MODELS")
	for _, p := range settings.ProviderOrder {
		for tier, model := range settings.TierModels[p] {
			if !regexp.MustCompile(`"` + p + `": \{[^}]*"` + tier + `": "` + regexp.QuoteMeta(model) + `"`).MatchString(tm) {
				t.Fatalf("TIER_MODELS %s %s is not %s in the worker", p, tier, model)
			}
		}
	}
	mt := map[string]string{}
	for _, m := range pair.FindAllStringSubmatch(block("MODEL_TIER"), -1) {
		mt[m[1]] = m[2]
	}
	if len(mt) != len(settings.ModelTier) {
		t.Fatalf("MODEL_TIER %v, core %v", mt, settings.ModelTier)
	}
	for k, v := range settings.ModelTier {
		if mt[k] != v {
			t.Fatalf("MODEL_TIER %s: worker %q core %q", k, mt[k], v)
		}
	}
	list := func(table string) map[string]string {
		out := map[string]string{}
		for _, m := range regexp.MustCompile(`"([a-z_]+)": (?:frozenset\(\{|\()([^)}]*)`).FindAllStringSubmatch(block(table), -1) {
			var xs []string
			for _, q := range regexp.MustCompile(`"([a-z_]+)"`).FindAllStringSubmatch(m[2], -1) {
				xs = append(xs, q[1])
			}
			sort.Strings(xs)
			out[m[1]] = strings.Join(xs, ",")
		}
		return out
	}
	needs, can := list("NEEDS"), list("CAN")
	for k, v := range settings.StepNeeds {
		xs := append([]string{}, v...)
		sort.Strings(xs)
		if needs[k] != strings.Join(xs, ",") {
			t.Fatalf("NEEDS %s: worker %q core %q", k, needs[k], xs)
		}
	}
	for k, v := range settings.ServiceCan {
		xs := append([]string{}, v...)
		sort.Strings(xs)
		if can[k] != strings.Join(xs, ",") {
			t.Fatalf("CAN %s: worker %q core %q", k, can[k], xs)
		}
	}
	svc, err := os.ReadFile("../../../worker/worker/services.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)KIND_NOUNS: dict\[str, str\] = \{(.*?)\n\}`).FindSubmatch(svc)
	if m == nil {
		t.Fatal("KIND_NOUNS not found")
	}
	nouns := map[string]string{}
	for _, x := range regexp.MustCompile(`"([a-z_]+)": "([a-z ]+)"`).FindAllSubmatch(m[1], -1) {
		nouns[string(x[1])] = string(x[2])
	}
	if len(nouns) != len(KindNoun) {
		t.Fatalf("KIND_NOUNS %v, core %v", nouns, KindNoun)
	}
	for k, v := range KindNoun {
		if nouns[k] != v {
			t.Fatalf("KIND_NOUNS %s: worker %q core %q", k, nouns[k], v)
		}
	}
}

// Against Postgres: the board reads the setting and the prices, the
// research row moves to Gemini instead of waiting, and the setting off
// brings the wait back.
func TestLoadServiceBoardWithFallback(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := p.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile("testdata/fallback_cases.json")
	var doc fallbackCases
	_ = json.Unmarshal(raw, &doc)
	exec(`delete from cost_ledger`)
	exec(`delete from settings where key = 'ai_fallback'`)
	exec(`insert into provider_settings (provider, enabled, daily_cap_usd) values ('deepseek', true, 2.00), ('anthropic', false, null), ('google', true, 2.00)
		on conflict (provider) do update set enabled = excluded.enabled, daily_cap_usd = excluded.daily_cap_usd`)
	exec(`insert into cost_ledger (provider, model, kind, cost_usd, called_at, usage_raw)
		values ('deepseek', 'deepseek-flash', 'project', 2.09, now(), '{}'), ('google', 'gemini-3.8-flash', 'scout', 0.11, now(), '{}')`)
	exec(`update model_policy_versions set active = false where active`)
	pol, err := settings.ParsePolicy(doc.Policy13Oct)
	if err != nil {
		t.Fatal(err)
	}
	arr, _ := json.Marshal(pol) // the array form keeps the step order, as saved versions do
	exec(`insert into model_policy_versions (policy, active, author, source) values ($1, true, 'test', 'test')`, arr)
	t.Cleanup(func() { _, _ = p.Exec(ctx, `delete from settings where key = 'ai_fallback'`) })

	b, err := LoadServiceBoard(ctx, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !b.Fallback || len(b.Blocks) != 0 {
		t.Fatalf("fallback %v blocks %v", b.Fallback, b.Blocks)
	}
	sw, ok := b.StageSwitch("research")
	if !ok || sw.Sentence != "DeepSeek reached its cap and Anthropic is off; deep dives now run on Gemini 3.8 Flash." || sw.Ratio <= 1 {
		t.Fatalf("%v %+v", ok, sw)
	}
	if len(b.Chains) == 0 || b.Chains[0].Task != "agent_research" || b.Chains[0].Runs != 2 {
		t.Fatalf("%+v", b.Chains)
	}
	exec(`insert into settings (key, value) values ('ai_fallback', 'false')`)
	b, _ = LoadServiceBoard(ctx, p, time.Now())
	if _, _, held := b.StageBlock("research"); held == false || b.Fallback {
		t.Fatalf("with the setting off research waits: %+v", b.Blocks)
	}
}
