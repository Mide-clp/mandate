package controls

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// The 12 Oct day: deep dives spent $2.06 against a $1.70 research budget
// and scouting $0.01 of its $0.10. The cap counts research only up to its
// budget, so scouting keeps its allowance and the day is not at the cap.
func TestComputeProtectsCheapStages(t *testing.T) {
	b := map[string]Budget{"scout": {USD: 0.10}, "research": {USD: 1.70}, "portfolio": {USD: 0.20}}
	l := Compute(2.00, b, Spend{ByStage: map[string]float64{"research": 2.06, "scout": 0.0102}, Total: 2.0702})
	if !near(l.Counted, 1.7102) || l.AtCap || l.Over || !near(l.Sum, 2.00) {
		t.Fatalf("counted %v at cap %v over %v sum %v", l.Counted, l.AtCap, l.Over, l.Sum)
	}
	if !l.Stages["research"].AtBudget || l.Stages["scout"].AtBudget || l.Stages["portfolio"].AtBudget {
		t.Fatalf("at budget %+v", l.Stages)
	}
	if !near(l.Stages["scout"].LeftUSD, 0.0898) || l.Stages["research"].LeftUSD != 0 {
		t.Fatalf("left %+v", l.Stages)
	}
	l.ResetsAt = time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	h := l.Holds()
	for _, k := range []string{"research", "research_single", "synthesis"} {
		if h[k].Stage != "research" || h[k].Headroom {
			t.Fatalf("%s hold %+v", k, h[k])
		}
	}
	if _, ok := h["scout"]; ok {
		t.Fatal("scouting is under its budget and must flow")
	}
	if got := h["research"].Sentence; got != "Deep research reached its $1.70 for today, so it waits until 00:00 UTC (1:00 pm NZ)." {
		t.Fatalf("sentence %q", got)
	}
}

// Spend outside the stages counts in full; a stage with no budget row
// counts in full too; the cap is reached on counted spend.
func TestComputeCapAndOverAllocation(t *testing.T) {
	b := map[string]Budget{"scout": {USD: 1}, "research": {USD: 2}}
	l := Compute(2.00, b, Spend{ByStage: map[string]float64{"research": 1.5, "portfolio": 0.3}, Other: 0.2})
	if !near(l.Counted, 2.0) || !l.AtCap || !l.Over || l.Stages["portfolio"].Has {
		t.Fatalf("%+v", l)
	}
	if l.Stages["scout"].AtBudget {
		t.Fatal("scouting spent nothing")
	}
}

// Rule 3: a new deep dive needs what one usually costs left; a single
// researcher or a final review needs one session's cap.
func TestHoldsHeadroom(t *testing.T) {
	b := map[string]Budget{"research": {USD: 1.70}}
	l := Compute(2.00, b, Spend{ByStage: map[string]float64{"research": 1.62}})
	l.DeepDiveUSD, l.DeepDiveTyp, l.SessionUSD = 0.13, true, 0.10
	l.ResetsAt = time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	h := l.Holds()
	if !h["research"].Headroom || !strings.Contains(h["research"].Sentence, "a deep dive costs usually about $0.13") {
		t.Fatalf("research %+v", h["research"])
	}
	if !strings.HasPrefix(h["research"].Sentence, "Deep research has $0.08 of its $1.70 left today") {
		t.Fatalf("research %q", h["research"].Sentence)
	}
	if !h["synthesis"].Headroom || !h["research_single"].Headroom {
		t.Fatalf("session holds %+v", h)
	}
	l = Compute(2.00, b, Spend{ByStage: map[string]float64{"research": 1.55}})
	l.DeepDiveUSD, l.SessionUSD = 0.13, 0.10
	if h = l.Holds(); len(h) != 0 {
		t.Fatalf("$0.15 left covers a $0.13 deep dive and a $0.10 session: %+v", h)
	}
	// the daily cap's room counts too when the stage budgets add up to more
	l = Compute(2.00, map[string]Budget{"research": {USD: 2}, "scout": {USD: 1}}, Spend{ByStage: map[string]float64{"research": 1.0, "scout": 0.95}})
	l.DeepDiveUSD = 0.13
	if h = l.Holds(); !h["research"].Headroom {
		t.Fatalf("$0.05 left under the cap: %+v", h)
	}
}

// A question waits while the Asks budget (or the daily cap) has less than
// one question's cap left; the stage at its budget holds it like any other.
func TestHoldsAskHeadroom(t *testing.T) {
	b := map[string]Budget{"asks": {USD: 1.00}}
	l := Compute(5.00, b, Spend{ByStage: map[string]float64{"asks": 0.95}})
	l.AskUSD = 0.10
	l.ResetsAt = time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	h := l.Holds()
	if !h["asset_ask"].Headroom || h["asset_ask"].Sentence != "Asks has $0.05 of its $1.00 left today, less than one question may cost ($0.10), so it waits until 00:00 UTC (1:00 pm NZ)." {
		t.Fatalf("asks %+v", h["asset_ask"])
	}
	l = Compute(5.00, b, Spend{ByStage: map[string]float64{"asks": 0.85}})
	l.AskUSD = 0.10
	if h = l.Holds(); len(h) != 0 {
		t.Fatalf("$0.15 left covers a $0.10 question: %+v", h)
	}
	l = Compute(5.00, b, Spend{ByStage: map[string]float64{"asks": 1.00}})
	l.AskUSD = 0.10
	if h = l.Holds(); h["asset_ask"].Headroom || !strings.HasPrefix(h["asset_ask"].Reason, "Asks reached its $1.00") {
		t.Fatalf("at its budget %+v", h["asset_ask"])
	}
}

// New Zealand daylight saving: 00:00 UTC is 1:00 pm in October (NZDT) and
// noon in June (NZST); local budget days reset at local midnight.
func TestResetWords(t *testing.T) {
	if got := ResetWords(time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (1:00 pm NZ)" {
		t.Fatalf("october %q", got)
	}
	if got := ResetWords(time.Date(2026, 6, 13, 0, 0, 0, 0, time.UTC)); got != "00:00 UTC (12:00 pm NZ)" {
		t.Fatalf("june %q", got)
	}
	if got := Money(0.004); got != "$0.004" {
		t.Fatalf("money %q", got)
	}
	if got := Money(1.7); got != "$1.70" {
		t.Fatalf("money %q", got)
	}
}

// Only the stages that spend on AI have a budget; the themes stage got one
// by being an AI stage with kinds (theme_draft), the lead by lead_plan, Asks by asset_ask.
func TestBudgetKeys(t *testing.T) {
	if got := strings.Join(BudgetKeys(), ","); got != "scout,research,portfolio,themes,lead,asks" {
		t.Fatalf("budget keys %s", got)
	}
	for _, k := range []string{"find", "screen", "verdict", All} {
		if Budgeted(k) {
			t.Fatalf("%s has no AI", k)
		}
	}
}

// Stored with who and when, audited, read back; the same amount is no
// change; a stage with no AI and a negative amount are refused. Spend is
// attributed by the job's kind on the budget day.
func TestSetBudgetAndSpend(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	resetBudgets := func() { _, _ = p.Exec(ctx, `delete from settings where key like 'budget\_%'`) }
	resetBudgets()
	t.Cleanup(resetBudgets)
	var before int64
	_ = p.QueryRow(ctx, `select coalesce(max(id), 0) from settings_audit`).Scan(&before)
	got, changed, err := SetBudget(ctx, p, "scout", 0.25, "you")
	if err != nil || !changed || got.USD != 0.25 || got.By != "you" || got.At == nil {
		t.Fatalf("set: %+v %v %v", got, changed, err)
	}
	if _, changed, _ := SetBudget(ctx, p, "scout", 0.25, "you"); changed {
		t.Fatal("the same amount changed it")
	}
	if _, changed, err := SetBudget(ctx, p, "scout", 0.1, "you"); err != nil || !changed {
		t.Fatalf("lower: %v %v", changed, err)
	}
	var n int
	var reason string
	if err := p.QueryRow(ctx, `select count(*), max(reason) filter (where new_value->>'usd' = '0.1') from settings_audit
		where area = 'stage_budget' and key = 'budget_scout' and actor = 'you' and id > $1`, before).Scan(&n, &reason); err != nil || n != 2 {
		t.Fatalf("audit rows %d %v", n, err)
	}
	if reason != "Controls: Initial screen budget from $0.25 to $0.10 a day" {
		t.Fatalf("reason %q", reason)
	}
	for _, c := range []struct {
		stage string
		usd   float64
	}{{"screen", 1}, {"scout", -1}, {"scout", 20000}} {
		if _, _, err := SetBudget(ctx, p, c.stage, c.usd, "you"); err == nil {
			t.Fatalf("%s %v accepted", c.stage, c.usd)
		}
	}
	if _, _, err := SetBudget(ctx, p, "nope", 1, "you"); err == nil {
		t.Fatal("unknown stage accepted")
	}
	bs, err := ReadBudgets(ctx, p)
	if err != nil || len(bs) != 1 || bs["scout"].USD != 0.1 {
		t.Fatalf("read %+v %v", bs, err)
	}

	// spend: one scout job and one research job today, one retro, one yesterday
	if _, err := p.Exec(ctx, `delete from cost_ledger where day_utc >= (now() at time zone 'UTC')::date - 1`); err != nil {
		t.Fatal(err)
	}
	var scout, research, retro string
	for kind, id := range map[string]*string{"scout": &scout, "research": &research, "retro": &retro} {
		if err := p.QueryRow(ctx, `insert into jobs (kind, subject, status) values ($1, '{}', 'done') returning id::text`, kind).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	ins := `insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd, unpriced_reason, estimated_usd)
		values ($1, 'other', 'deepseek', 'm', $2, '{}', $3, $4, $5)`
	now := time.Now().UTC()
	for _, r := range []struct {
		job    string
		at     time.Time
		cost   any
		reason any
		est    any
	}{
		{scout, now, 0.004, nil, nil},
		{scout, now, nil, "no_price_row", 0.002},
		{research, now, 0.5, nil, nil},
		{research, now.Add(-30 * time.Hour), 9.0, nil, nil},
		{retro, now, 0.01, nil, nil},
	} {
		if _, err := p.Exec(ctx, ins, r.job, r.at, r.cost, r.reason, r.est); err != nil {
			t.Fatal(err)
		}
	}
	sp, err := SpendToday(ctx, p)
	if err != nil || !near(sp.ByStage["scout"], 0.006) || !near(sp.ByStage["research"], 0.5) || !near(sp.Other, 0.01) || !near(sp.Total, 0.516) {
		t.Fatalf("spend %+v %v", sp, err)
	}
	l, err := LoadLedger(ctx, p, now)
	if err != nil || !l.Stages["scout"].Has || l.Stages["research"].Has || !near(l.Counted, 0.516) {
		t.Fatalf("ledger %+v %v", l, err)
	}
	if want := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC); !l.ResetsAt.Equal(want) {
		t.Fatalf("resets %v", l.ResetsAt)
	}
	if _, err := p.Exec(ctx, `delete from cost_ledger where job_id in ($1, $2, $3)`, scout, research, retro); err != nil {
		t.Fatal(err)
	}
}

// Migration 0033's defaults do not raise total spend: scout $0.10,
// portfolio $0.20, research the rest of the daily cap ($1.70 of $2.00), each
// with its history row; a small cap is split 5/10/85; present rows stay.
func TestMigrationDefaults(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	sql, err := os.ReadFile("../db/migrations/0033_stage_budgets.sql")
	if err != nil {
		t.Fatal(err)
	}
	var daily *float64
	_ = p.QueryRow(ctx, `select daily_usd::float8 from budgets where id = 1`).Scan(&daily)
	t.Cleanup(func() {
		_, _ = p.Exec(ctx, `update budgets set daily_usd = $1 where id = 1`, daily)
		_, _ = p.Exec(ctx, `delete from settings where key like 'budget\_%'`)
	})
	read := func() map[string]float64 {
		bs, err := ReadBudgets(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for k, b := range bs {
			out[k] = b.USD
			if b.By != "mandate" {
				t.Fatalf("%s by %q", k, b.By)
			}
		}
		return out
	}
	for _, c := range []struct {
		daily                     float64
		scout, research, portfoli float64
	}{{2.00, 0.10, 1.70, 0.20}, {0.40, 0.02, 0.34, 0.04}} {
		if _, err := p.Exec(ctx, `delete from settings where key like 'budget\_%'`); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Exec(ctx, `insert into budgets (id, daily_usd) values (1, $1) on conflict (id) do update set daily_usd = excluded.daily_usd`, c.daily); err != nil {
			t.Fatal(err)
		}
		var before int64
		_ = p.QueryRow(ctx, `select coalesce(max(id), 0) from settings_audit`).Scan(&before)
		if _, err := p.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
		got := read()
		if !near(got["scout"], c.scout) || !near(got["research"], c.research) || !near(got["portfolio"], c.portfoli) {
			t.Fatalf("daily %v: %v", c.daily, got)
		}
		if !near(got["scout"]+got["research"]+got["portfolio"], c.daily) {
			t.Fatalf("daily %v: the defaults add up to more", c.daily)
		}
		var n int
		_ = p.QueryRow(ctx, `select count(*) from settings_audit where area = 'stage_budget' and actor = 'mandate' and id > $1`, before).Scan(&n)
		if n != 3 {
			t.Fatalf("audit rows %d", n)
		}
	}
	// re-run: present rows are left alone, no new history
	if _, _, err := SetBudget(ctx, p, "scout", 0.3, "you"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	if bs, _ := ReadBudgets(ctx, p); bs["scout"].USD != 0.3 {
		t.Fatalf("re-run changed scout to %v", bs["scout"].USD)
	}
}
