package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
)

// capsPolicy is a fictional policy: research and the devil's advocate on
// DeepSeek then Anthropic, the final review on DeepSeek then Gemini, the
// Scout on Gemini then DeepSeek.
const capsPolicy = `[{"task": "agent_research", "entries": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"}, {"provider": "anthropic", "model": "claude-haiku-5-5", "tier": "standard"}]},
	{"task": "contrarian", "entries": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"}, {"provider": "anthropic", "model": "claude-haiku-5-5", "tier": "standard"}]},
	{"task": "compile", "entries": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"}, {"provider": "google", "model": "gemini-3.8-flash", "tier": "standard"}]},
	{"task": "classify", "entries": [{"provider": "google", "model": "gemini-3.8-flash", "tier": "cheap"}, {"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}]}]`

const capsRaw = "waiting: agent_research: deepseek/deepseek-flash: service over its own cap; anthropic/claude-haiku-5-5: turned off by you"

// A capped morning in fictional names: Deep research has $0.69 of its
// $2.65 left, but DeepSeek spent $2.09 of its own $2.00 across the stages
// and Anthropic is off, so six approved deep dives wait. Every page says so
// in plain words and keeps the raw reason for the detail. With
// CAPS_FIXTURE_OUT set, the answers are written there for the console's
// Playwright fixture.
// capsMorning sets up the capped morning in fictional names (see
// TestServiceCapsAcrossThePages) and puts back what it changes. fallback is
// the ai_fallback setting.
func capsMorning(t *testing.T, fallback bool) (caller, func(string, ...any)) {
	// whether a service has a key is read from the environment; nothing is
	// called, so a stand-in lets these run on a machine with no provider key
	for _, k := range []string{"ANTHROPIC_API_KEY", "DEEPSEEK_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(k, "fake-provider-key")
		t.Setenv(k+"_FILE", "")
	}
	c, exec := controlsServer(t)
	ctx := context.Background()
	pool := testPool(t)
	// put back what this test changes, so the package's other tests see the
	// database as they left it
	var policyID *int64
	_ = pool.QueryRow(ctx, `select id from model_policy_versions where active`).Scan(&policyID)
	var provs, perBundle []byte
	_ = pool.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(p)), '[]') from (select provider, enabled, daily_cap_usd, monthly_cap_usd, credit, credit_at from provider_settings) p`).Scan(&provs)
	_ = pool.QueryRow(ctx, `select to_jsonb(per_bundle_usd) from budgets where id = 1`).Scan(&perBundle)
	var daily []byte
	_ = pool.QueryRow(ctx, `select to_jsonb(daily_usd) from budgets where id = 1`).Scan(&daily)
	var bundles []string
	if rows, err := pool.Query(ctx, `select id::text from run_bundles where status = 'done'`); err == nil {
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			bundles = append(bundles, id)
		}
		rows.Close()
	}
	t.Cleanup(func() {
		x := func(sql string, args ...any) { _, _ = pool.Exec(context.Background(), sql, args...) }
		x(`update model_policy_versions set active = false where active`)
		if policyID != nil {
			x(`update model_policy_versions set active = true where id = $1`, *policyID)
		}
		x(`delete from provider_settings`)
		x(`insert into provider_settings (provider, enabled, daily_cap_usd, monthly_cap_usd, credit, credit_at)
			select provider, enabled, daily_cap_usd, monthly_cap_usd, credit, credit_at
			from jsonb_to_recordset($1::jsonb) as p(provider text, enabled boolean, daily_cap_usd numeric, monthly_cap_usd numeric, credit jsonb, credit_at timestamptz)`, string(provs))
		x(`update budgets set per_bundle_usd = ($1::jsonb #>> '{}')::numeric where id = 1`, string(perBundle))
		x(`update budgets set daily_usd = ($1::jsonb #>> '{}')::numeric where id = 1`, string(daily))
		x(`update run_bundles set status = 'done' where id::text = any($1)`, bundles)
		x(`delete from settings where key like 'budget\_%'`)
		x(`update jobs set status = 'cancelled' where status = 'queued' and error = $1`, capsRaw)
	})
	exec(`update jobs set status = 'cancelled' where status in ('queued', 'running')`)
	exec(`update candidates set status = 'dropped' where status in ('awaiting_signoff', 'signoff_rejected', 'picked')`)
	exec(`update candidates set signoff_decision = null where signoff_decision = 'approved'`)
	exec(`delete from cost_ledger`)
	exec(`delete from settings where key like 'budget\_%'`)
	exec(`delete from provider_status`)
	exec(`insert into settings (key, value) values ('ai_fallback', $1) on conflict (key) do update set value = excluded.value`, fmt.Sprint(fallback))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from settings where key = 'ai_fallback'`) })
	exec(`insert into provider_settings (provider, enabled, daily_cap_usd, monthly_cap_usd) values ('deepseek', true, 2.00, null), ('anthropic', false, null, null), ('google', true, 1.00, null)
		on conflict (provider) do update set enabled = excluded.enabled, daily_cap_usd = excluded.daily_cap_usd, monthly_cap_usd = excluded.monthly_cap_usd`)
	exec(`update provider_settings set credit = '{"available": true, "balances": [{"currency": "USD", "total": "4.12", "granted": "0", "topped_up": "4.12"}]}', credit_at = now() - interval '2 hours' where provider = 'deepseek'`)
	exec(`update model_policy_versions set active = false where active`)
	exec(`insert into model_policy_versions (policy, active, author, source) values ($1::jsonb, true, 'test', 'test')`, capsPolicy)
	// the test's own day: a $3 cap whatever an app's migration set (Mandate's
	// 0064 sets $2, under the $2.29 spent below)
	exec(`update budgets set per_bundle_usd = 0.50, daily_usd = 3 where id = 1`)
	exec(`update run_bundles set status = 'failed' where status = 'done'`)
	if _, _, err := controls.SetBudget(ctx, pool, "research", 2.65, "you"); err != nil {
		t.Fatal(err)
	}
	// today's spend: a finished deep dive on DeepSeek ($1.96) and a scout
	// read whose price is an estimate ($0.13)
	var dd, sc string
	_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status, finished_at) values ('research', '{"name": "Spent Coin"}', 'done', now()) returning id::text`).Scan(&dd)
	_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status, finished_at) values ('scout', '{"name": "Scouted Coin"}', 'done', now()) returning id::text`).Scan(&sc)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from cost_ledger where job_id::text = any($1)`, []string{dd, sc})
	})
	exec(`insert into cost_ledger (job_id, provider, model, kind, cost_usd, estimated_usd, unpriced_reason, called_at, usage_raw) values
		($1::uuid, 'deepseek', 'deepseek-flash', 'project', 1.96, null, null, now(), '{}'),
		($2::uuid, 'deepseek', 'deepseek-flash', 'scout', null, 0.13, 'no_price_row', now(), '{}'),
		($2::uuid, 'google', 'gemini-3.8-flash', 'scout', 0.20, null, null, now(), '{}')`, dd, sc)

	// six finds approved at sign-off; their deep dives wait with the raw reason
	var ids []string
	for i := 1; i <= 6; i++ {
		var cid string
		if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, symbol, feed, kind, status, priority, scout, signoff_at)
			values ('solana', $1, $2, $3, 'test', 'token', 'awaiting_signoff', 3, '{"one_line": "A fictional token", "confidence": 0.7}'::jsonb, now() - interval '3 hours')
			returning id::text`, fmt.Sprintf("CAPS%d%d", i, time.Now().UnixNano()), fmt.Sprintf("Example Coin %d", i), fmt.Sprintf("exc%d", i)).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, cid)
	}
	if _, err := signoff.Decide(ctx, pool, signoff.Approve, ids, "you"); err != nil {
		t.Fatal(err)
	}
	exec(`update jobs set error = $1, not_before = now() + interval '20 minutes', deferrals = 3 where status = 'queued' and kind = 'research' and queued_by = 'you'`, capsRaw)
	return c, exec
}

func TestServiceCapsAcrossThePages(t *testing.T) {
	// the step's own list alone (the automatic fallback off): Gemini is not
	// in research's list, so the deep dives wait
	c, exec := capsMorning(t, false)
	ctx := context.Background()
	pool := testPool(t)

	get := func(path string) map[string]any {
		t.Helper()
		code, body := c.do("GET", path, nil, false)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", path, code, body)
		}
		return body
	}
	dump := map[string]any{}

	// Controls: the services with their caps, and the research row's words
	ctl := get("/api/controls")
	dump["GET /api/controls"] = ctl
	svcs, _ := ctl["services"].([]any)
	if len(svcs) != 3 {
		t.Fatalf("services %v", ctl["services"])
	}
	var deepseek map[string]any
	for _, x := range svcs {
		if m := x.(map[string]any); m["provider"] == "deepseek" {
			deepseek = m
		}
	}
	if deepseek["state"] != "daily_cap" || deepseek["spent"] != "$2.09 of its own $2.00 today" || deepseek["credit_text"] != "$4.12 credit left" {
		t.Fatalf("deepseek %v", deepseek)
	}
	var research map[string]any
	for _, x := range ctl["stages"].([]any) {
		if m := x.(map[string]any); m["key"] == "research" {
			research = m
		}
	}
	sv, _ := research["service"].(map[string]any)
	if sv == nil || research["spent"] != "$1.96 of $2.65 today" {
		t.Fatalf("research %v", research)
	}
	if got := sv["waiting"]; got != "Waiting: $0.69 left, but DeepSeek's own $2.00 daily cap is reached and Anthropic is off. Raise DeepSeek's cap or turn Anthropic on, or it starts again at "+controls.ResetWords(controls.NextReset(ctx, pool, time.Now()))+"." {
		t.Fatalf("waiting %q", got)
	}
	if !strings.HasPrefix(research["state"].(string), "Waiting for an AI service") {
		t.Fatalf("state %v", research["state"])
	}
	one := get("/api/controls/research")
	dump["GET /api/controls/research"] = one
	if one["service"] == nil || one["state"] != research["state"] {
		t.Fatalf("one stage %v", one)
	}
	if !strings.Contains(ctl["sentence"].(string), "Deep research waits for an AI service: DeepSeek's cap is reached and Anthropic is off.") {
		t.Fatalf("sentence %v", ctl["sentence"])
	}
	for _, x := range ctl["stages"].([]any) {
		if m := x.(map[string]any); m["key"] == "scout" && m["service"] != nil {
			t.Fatal("the Scout has Gemini: no service wait")
		}
	}

	// the queue: held with the plain sentence, the raw reason kept
	q := get("/api/queue")
	dump["GET /api/queue"] = q
	wait := q["waiting"].([]any)
	if len(wait) != 6 {
		t.Fatalf("waiting %d", len(wait))
	}
	w0 := wait[0].(map[string]any)
	if w0["service"] != true || w0["held"] != true || w0["raw"] != capsRaw || !strings.HasPrefix(w0["sentence"].(string), "Waiting for an AI service: DeepSeek reached its own $2.00 cap for today and Anthropic is turned off. It starts at ") {
		t.Fatalf("row %v", w0)
	}
	if q["service_wait"] != "6 deep dives wait for an AI service: DeepSeek's cap is reached and Anthropic is off." {
		t.Fatalf("service wait %v", q["service_wait"])
	}

	// Activity: a service group, not "waiting for an AI service" with no cause
	act := get("/api/activity")
	dump["GET /api/activity"] = act
	g := act["queue"].(map[string]any)["groups"].([]any)[0].(map[string]any)
	if g["state"] != "service" || g["count"] != float64(6) || g["sentence"] != "6 deep dives wait: DeepSeek's own $2.00 daily cap is reached and Anthropic is off" {
		t.Fatalf("group %v", g)
	}
	if l := act["lede"].(map[string]any); !strings.Contains(fmt.Sprint(l["head"]), "wait for an AI service") {
		t.Fatalf("lede %v", l)
	}

	// the stage rail and What needs you; the stage page's queued rows
	st := get("/api/stages")
	dump["GET /api/stages"] = st
	if sw := st["service_wait"].(map[string]any); sw["count"] != float64(6) || sw["pill"] != "6 wait for AI" || sw["fix"] != "Raise DeepSeek's cap or turn Anthropic on" {
		t.Fatalf("service wait %v", sw)
	}
	page := get("/api/stages/research")
	dump["GET /api/stages/research"] = page
	for _, gr := range page["groups"].([]any) {
		gm := gr.(map[string]any)
		if gm["key"] != "queued" {
			continue
		}
		it := gm["items"].([]any)[0].(map[string]any)
		if !strings.HasPrefix(it["why"].(string), "Deep dive: waiting for an AI service: DeepSeek reached its own $2.00 cap for today") || !strings.HasPrefix(it["next"].(string), "Starts at ") || it["error"] != capsRaw {
			t.Fatalf("queued item %v", it)
		}
	}

	// sign-off: each approved find says what its deep dive waits for
	so := get("/api/signoff")
	dump["GET /api/signoff"] = so
	ap := so["approved"].([]any)
	if len(ap) != 6 {
		t.Fatalf("approved %d", len(ap))
	}
	a0 := ap[0].(map[string]any)
	if a0["job_state"] != "queued" || !strings.HasPrefix(fmt.Sprint(a0["job_wait"]), "Waiting for an AI service: DeepSeek reached") || a0["job_raw"] != capsRaw {
		t.Fatalf("approved row %v", a0)
	}

	// the top bar reads Needs you
	ny := get("/api/needs_you")
	dump["GET /api/needs_you"] = ny
	if sw, _ := ny["service_wait"].(map[string]any); sw == nil || sw["sentence"] != "6 deep dives wait for an AI service: DeepSeek's cap is reached and Anthropic is off." {
		t.Fatalf("needs you %v", ny["service_wait"])
	}

	// raise DeepSeek's cap: nothing waits on the services any more, and the
	// old reason reads as history
	exec(`update provider_settings set daily_cap_usd = 3.00 where provider = 'deepseek'`)
	q = get("/api/queue")
	if q["service_wait"] != nil {
		t.Fatalf("still waiting %v", q["service_wait"])
	}
	w0 = q["waiting"].([]any)[0].(map[string]any)
	if w0["service"] == true || w0["resolved"] != true || !strings.HasPrefix(w0["reason"].(string), "DeepSeek was at its own cap (it has room now)") {
		t.Fatalf("after the raise %v", w0)
	}
	if out := os.Getenv("CAPS_FIXTURE_OUT"); out != "" {
		b, _ := json.MarshalIndent(dump, "", "  ")
		if err := os.WriteFile(out, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
