package controls

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/settings"
)

func f(x float64) *float64 { return &x }

// A fictional policy: research on DeepSeek then Anthropic, the final
// review on DeepSeek then Gemini, the Scout on Gemini then DeepSeek.
var testPolicy = settings.Policy{
	{Task: "agent_research", Entries: []settings.Entry{{Provider: "deepseek", Model: "deepseek-flash"}, {Provider: "anthropic", Model: "claude-haiku-5-5"}}},
	{Task: "contrarian", Entries: []settings.Entry{{Provider: "deepseek", Model: "deepseek-flash"}, {Provider: "anthropic", Model: "claude-haiku-5-5"}}},
	{Task: "compile", Entries: []settings.Entry{{Provider: "deepseek", Model: "deepseek-flash"}, {Provider: "google", Model: "gemini-3.8-flash"}}},
	{Task: "classify", Entries: []settings.Entry{{Provider: "google", Model: "gemini-3.8-flash"}, {Provider: "deepseek", Model: "deepseek-flash"}}},
}

// The 13 Oct morning: DeepSeek spent $2.09 of its own $2.00 across every
// stage and Anthropic is off. Deep dives need research, which only DeepSeek
// and Anthropic can do, so they wait; the final review and the Scout still
// have Gemini, so they flow.
func TestBlocksPerStageFromThePolicy(t *testing.T) {
	svcs := map[string]Service{
		"deepseek":  {ID: "deepseek", Enabled: true, DailyCapUSD: f(2.00), SpentToday: 2.09},
		"anthropic": {ID: "anthropic", Enabled: false},
		"google":    {ID: "google", Enabled: true, DailyCapUSD: f(1.00), SpentToday: 0.20},
	}
	resets := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	b := Blocks(testPolicy, svcs, resets, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	var kinds []string
	for k := range b {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	if strings.Join(kinds, ",") != "research,research_single" {
		t.Fatalf("blocked kinds %v", kinds)
	}
	r := b["research"]
	if r.Stage != "research" || strings.Join(r.Capped, ",") != "deepseek" || strings.Join(r.Off, ",") != "anthropic" {
		t.Fatalf("block %+v", r)
	}
	if r.Waiting != "Waiting: DeepSeek's own $2.00 daily cap is reached and Anthropic is off. Raise DeepSeek's cap or turn Anthropic on, or it starts again at 00:00 UTC (1:00 pm NZ)." {
		t.Fatalf("waiting %q", r.Waiting)
	}
	if r.Sentence != "Waiting for an AI service: DeepSeek reached its own $2.00 cap for today and Anthropic is turned off. It starts at 00:00 UTC (1:00 pm NZ), or when you raise the cap or turn Anthropic on." {
		t.Fatalf("sentence %q", r.Sentence)
	}
	if r.Pill != "DeepSeek's cap is reached and Anthropic is off" || r.Until != "00:00 UTC (1:00 pm NZ)" {
		t.Fatalf("pill %q until %q", r.Pill, r.Until)
	}

	// Raise DeepSeek's cap: nothing waits on the services.
	svcs["deepseek"] = Service{ID: "deepseek", Enabled: true, DailyCapUSD: f(3.00), SpentToday: 2.09}
	if b := Blocks(testPolicy, svcs, resets, time.Time{}); len(b) != 0 {
		t.Fatalf("after the raise %v", b)
	}
	// Gemini off too: the final review and the Scout wait as well, the Scout
	// naming both of its services.
	svcs["deepseek"] = Service{ID: "deepseek", Enabled: true, DailyCapUSD: f(2.00), SpentToday: 2.00}
	svcs["google"] = Service{ID: "google", Enabled: false}
	b = Blocks(testPolicy, svcs, resets, time.Time{})
	if _, ok := b["synthesis"]; !ok {
		t.Fatal("the final review has nothing left")
	}
	sc := b["scout"]
	if sc.Short != "DeepSeek's own $2.00 daily cap is reached and Gemini is off" || sc.Fix != "Raise DeepSeek's cap or turn Gemini on" {
		t.Fatalf("scout %+v", sc)
	}
	// The deep dive lists every service it needs and cannot use, once each.
	if got := b["research"]; strings.Join(got.Capped, ",") != "deepseek" || strings.Join(got.Off, ",") != "anthropic,google" {
		t.Fatalf("research %+v", got)
	}
}

// Only off: no reset frees it; a service with no runner for a task is not
// counted; a service with no row is on.
func TestBlocksOffOnlyAndUnknown(t *testing.T) {
	p := settings.Policy{{Task: "classify", Entries: []settings.Entry{{Provider: "anthropic", Model: "claude-haiku-5-5"}, {Provider: "openai", Model: "x"}}}}
	b := Blocks(p, map[string]Service{}, time.Time{}, time.Time{})
	if _, ok := b["scout"]; ok {
		t.Fatal("a service with no row is on; the Scout can use it")
	}
	p = settings.Policy{{Task: "classify", Entries: []settings.Entry{{Provider: "anthropic", Model: "claude-haiku-5-5"}}}}
	sc := Blocks(p, map[string]Service{"anthropic": {ID: "anthropic"}}, time.Time{}, time.Time{})["scout"]
	if sc.Until != "" || sc.Sentence != "Waiting for an AI service: Anthropic is turned off. It starts when you turn Anthropic on." {
		t.Fatalf("%+v", sc)
	}
	if sc.Waiting != "Waiting: Anthropic is off. Turn Anthropic on." {
		t.Fatalf("waiting %q", sc.Waiting)
	}
	if b := Blocks(settings.Policy{}, map[string]Service{"anthropic": {ID: "anthropic"}}, time.Time{}, time.Time{}); len(b) != 0 {
		t.Fatalf("an empty policy blocks nothing here: %v", b)
	}
}

// Two capped services, and a monthly cap that the day turning does not
// free.
func TestBlocksTwoCapsAndMonthly(t *testing.T) {
	p := settings.Policy{{Task: "compile", Entries: []settings.Entry{{Provider: "deepseek", Model: "a"}, {Provider: "google", Model: "b"}}}}
	svcs := map[string]Service{
		"deepseek": {ID: "deepseek", Enabled: true, DailyCapUSD: f(2), SpentToday: 2.5},
		"google":   {ID: "google", Enabled: true, DailyCapUSD: f(1), SpentToday: 1},
	}
	resets := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	s := Blocks(p, svcs, resets, time.Time{})["synthesis"]
	if s.Short != "DeepSeek's own $2.00 daily cap and Gemini's own $1.00 daily cap are reached" || s.Pill != "DeepSeek's and Gemini's caps are reached" {
		t.Fatalf("%+v", s)
	}
	if !strings.HasSuffix(s.Sentence, "It starts at 00:00 UTC (1:00 pm NZ) or when you raise a cap.") {
		t.Fatalf("sentence %q", s.Sentence)
	}
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	p = settings.Policy{{Task: "compile", Entries: []settings.Entry{{Provider: "deepseek", Model: "a"}}}}
	m := Blocks(p, map[string]Service{"deepseek": {ID: "deepseek", Enabled: true, MonthlyCapUSD: f(50), SpentMonth: 51}}, resets, month)["thesis_build"]
	if !m.Monthly || m.Until != "00:00 UTC on 1 Nov" || m.Short != "DeepSeek's own $50.00 monthly cap is reached" {
		t.Fatalf("%+v", m)
	}
	if !strings.Contains(m.Sentence, "DeepSeek reached its own $50.00 cap for this month") {
		t.Fatalf("sentence %q", m.Sentence)
	}
}

// The reset time follows New Zealand daylight saving: 1:00 pm in October
// (NZDT), 12:00 pm in July (NZST).
func TestResetWordsDaylightSaving(t *testing.T) {
	if got := ResetWords(time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (1:00 pm NZ)" {
		t.Fatal(got)
	}
	if got := ResetWords(time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (12:00 pm NZ)" {
		t.Fatal(got)
	}
	// Daylight saving starts at 02:00 NZST on 27 Sep 2026 (14:00 UTC on 26
	// Sep): midnight UTC on 27 Sep is already NZDT, on 26 Sep not yet.
	if got := ResetWords(time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (1:00 pm NZ)" {
		t.Fatal(got)
	}
	if got := ResetWords(time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (12:00 pm NZ)" {
		t.Fatal(got)
	}
}

// A service card's words: spend against its own cap, the meter, credit.
func TestDescribeService(t *testing.T) {
	resets := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)
	credit, _ := json.Marshal(settings.Credit{Available: true, Balances: []settings.CreditBalance{{Currency: "USD", Total: "4.12"}}})
	s := Service{ID: "deepseek", Enabled: true, DailyCapUSD: f(2), SpentToday: 2.09, Credit: credit}
	describe(&s, resets, time.Time{})
	if s.State != "daily_cap" || s.Spent != "$2.09 of its own $2.00 today" || s.Line != "Over its own $2.00 daily cap until 00:00 UTC (1:00 pm NZ)" {
		t.Fatalf("%+v", s)
	}
	if s.Used == nil || *s.Used != 1 || s.CreditText != "$4.12 credit left" || s.Name != "DeepSeek" {
		t.Fatalf("%+v", s)
	}
	g := Service{ID: "google", Enabled: true, SpentToday: 0.4}
	describe(&g, resets, time.Time{})
	if g.State != "on" || g.Used != nil || g.Spent != "$0.40 today, no daily cap of its own" || g.Line != "Taking jobs; only the daily cap and the stage budgets limit it" {
		t.Fatalf("%+v", g)
	}
	a := Service{ID: "anthropic", Enabled: false}
	describe(&a, resets, time.Time{})
	if a.State != "off" || a.Name != "Anthropic" {
		t.Fatalf("%+v", a)
	}
}

// The worker holds the same kinds from its own table
// (worker/worker/services.py KIND_TASKS).
func TestKindTasksMatchTheWorker(t *testing.T) {
	src, err := os.ReadFile("../../../worker/worker/services.py")
	if err != nil {
		t.Skip("worker tree not checked out here")
	}
	m := regexp.MustCompile(`(?s)KIND_TASKS: dict\[str, tuple\[str, \.\.\.\]\] = \{(.*?)\n\}`).FindSubmatch(src)
	if m == nil {
		t.Fatal("KIND_TASKS not found in worker/worker/services.py")
	}
	worker := map[string]string{}
	for _, line := range regexp.MustCompile(`"([a-z_]+)": \(([^)]*)\)`).FindAllSubmatch(m[1], -1) {
		var tasks []string
		for _, q := range regexp.MustCompile(`"([a-z_]+)"`).FindAllSubmatch(line[2], -1) {
			tasks = append(tasks, string(q[1]))
		}
		worker[string(line[1])] = strings.Join(tasks, ",")
	}
	if len(worker) != len(KindTasks) {
		t.Fatalf("worker %v, core %v", worker, KindTasks)
	}
	for k, v := range KindTasks {
		if worker[k] != strings.Join(v, ",") {
			t.Fatalf("kind %s: worker %q, core %q", k, worker[k], v)
		}
	}
}

// Against Postgres: spend counts estimates the way the worker does, the
// active policy decides, and the board names the blocked stage. The step's
// own list alone (ai_fallback off); the automatic fallback is
// TestLoadServiceBoardWithFallback's.
func TestLoadServiceBoard(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := p.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`delete from cost_ledger`)
	exec(`insert into settings (key, value) values ('ai_fallback', 'false') on conflict (key) do update set value = excluded.value`)
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), `delete from settings where key = 'ai_fallback'`) })
	exec(`insert into provider_settings (provider, enabled, daily_cap_usd) values ('deepseek', true, 2.00), ('anthropic', false, null), ('google', true, null)
		on conflict (provider) do update set enabled = excluded.enabled, daily_cap_usd = excluded.daily_cap_usd`)
	exec(`insert into cost_ledger (provider, model, kind, cost_usd, estimated_usd, unpriced_reason, called_at, usage_raw)
		values ('deepseek', 'deepseek-flash', 'project', 1.96, null, null, now(), '{}'),
		       ('deepseek', 'deepseek-flash', 'scout', null, 0.13, 'no_price_row', now(), '{}')`)
	pol, _ := json.Marshal(testPolicy)
	exec(`update model_policy_versions set active = false where active`)
	exec(`insert into model_policy_versions (policy, active, author, source) values ($1, true, 'test', 'test')`, pol)

	b, err := LoadServiceBoard(ctx, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var ds Service
	for _, s := range b.Services {
		if s.ID == "deepseek" {
			ds = s
		}
	}
	if !near(ds.SpentToday, 2.09) || ds.State != "daily_cap" {
		t.Fatalf("deepseek %+v", ds)
	}
	bl, kinds, ok := b.StageBlock("research")
	if !ok || bl.Kind != "research" || strings.Join(kinds, ",") != "research,research_single" {
		t.Fatalf("research %v %v %+v", ok, kinds, bl)
	}
	if _, _, ok := b.StageBlock("scout"); ok {
		t.Fatal("the Scout has Gemini")
	}
	exec(`update provider_settings set daily_cap_usd = 3.00 where provider = 'deepseek'`)
	if b, _ := LoadServiceBoard(ctx, p, time.Now()); len(b.Blocks) != 0 {
		t.Fatalf("after the raise %v", b.Blocks)
	}
}
