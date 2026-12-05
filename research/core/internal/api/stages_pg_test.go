package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// stageOf finds a stage on the rail by key.
func stageOf(t *testing.T, body map[string]any, key string) map[string]any {
	t.Helper()
	for _, s := range body["stages"].([]any) {
		if m := s.(map[string]any); m["key"] == key {
			return m
		}
	}
	t.Fatalf("no stage %s on the rail: %v", key, body)
	return nil
}

func num(m map[string]any, path ...string) int {
	var v any = m
	for _, p := range path {
		v = v.(map[string]any)[p]
	}
	if v == nil {
		return -1
	}
	return int(v.(float64))
}

func groupOf(t *testing.T, page map[string]any, key string) map[string]any {
	t.Helper()
	for _, g := range page["groups"].([]any) {
		if m := g.(map[string]any); m["key"] == key {
			return m
		}
	}
	t.Fatalf("no group %s: %v", key, page["groups"])
	return nil
}

func itemNamed(g map[string]any, name string) map[string]any {
	for _, it := range g["items"].([]any) {
		if m := it.(map[string]any); strings.HasPrefix(m["name"].(string), name) {
			return m
		}
	}
	return nil
}

// The rail and each stage page, against rows seeded at every stage: counts
// move by what was seeded, a paused stage reads paused, the failing safety
// check is in plain words, and nothing is written.
func TestStagesAPI(t *testing.T) {
	c, exec := controlsServer(t)
	pool := testPool(t)
	tag := fmt.Sprintf("Stagetest %d", time.Now().UnixNano())

	code, before := c.do("GET", "/api/stages", nil, false)
	if code != http.StatusOK {
		t.Fatalf("GET /api/stages: %d %v", code, before)
	}
	keys := []string{}
	for _, s := range before["stages"].([]any) {
		keys = append(keys, s.(map[string]any)["key"].(string))
	}
	if got := strings.Join(keys, ","); got != "find,screen,scout,signoff,research,verdict,portfolio,themes" {
		t.Fatalf("flow order %s", got)
	}

	// Find new and the safety check: one new, one passed, one dropped on holders.
	exec(`insert into candidates (chain, identifier, name, symbol, feed, feeds, kind, status, signals)
		values ('solana', $1, $2, 'NEWA', 'dexscreener', array['dexscreener'], 'token', 'new', '{"liquidity_usd": 125000}')`, tag+"-new", tag+" New")
	exec(`insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed, gate_at)
		values ('solana', $1, $2, 'dexscreener', array['dexscreener'], 'token', 'gated', true, now())`, tag+"-pass", tag+" Pass")
	exec(`insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed, gate_at, gate_result)
		values ('solana', $1, $2, 'dexscreener', array['dexscreener'], 'token', 'dropped', false, now(),
		'{"reasons": ["holder_count: fewer than 100 holders (40 seen)"]}')`, tag+"-drop", tag+" Drop")
	// Scouting: one high (waiting for sign-off), one low.
	exec(`insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed, gate_at, priority, scouted_at, scout, signoff_at)
		values ('base', $1, $2, 'coingecko', array['coingecko'], 'coin', 'awaiting_signoff', true, now(), 3, now(),
		'{"one_line": "Fees up four weeks running", "why": ["real fees"], "red_flags": ["anonymous team"], "confidence": 0.8}', now())`, tag+"-hi", tag+" High")
	exec(`insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed, gate_at, priority, scouted_at, scout)
		values ('base', $1, $2, 'coingecko', array['coingecko'], 'coin', 'dropped', true, now(), 0, now(),
		'{"one_line": "A copy of a bigger project", "confidence": 0.6}')`, tag+"-lo", tag+" Low")
	// Deep research: one finished with a report (and so waiting for a verdict), one interrupted, one queued.
	var subj, bundle, job, run string
	if err := pool.QueryRow(t.Context(), `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, $2, 'researched') returning id::text`,
		tag+"-subj", tag+" Researched").Scan(&subj); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `insert into jobs (kind, subject, status, subject_id, finished_at) values ('research', '{}', 'done', $1, now()) returning id::text`, subj).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `insert into run_bundles (subject_id, job_id, status, cost_usd, finished_at) values ($1, $2, 'done', 0.13, now()) returning id::text`, subj, job).Scan(&bundle); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `insert into runs (id, job_id, status, model, prompt_version, bundle_id) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2) returning id::text`, job, bundle).Scan(&run); err != nil {
		t.Fatal(err)
	}
	exec(`insert into reports (subject_id, run_id, bundle_id, summary, score_total, confidence) values ($1, $2, $3, 'Real fees and a working product. More detail.', 42.5, 0.6)`, subj, run, bundle)
	exec(`insert into run_bundles (subject_id, status, cost_usd, finished_at, error) values ($1, 'failed', 0.02, now(), 'interrupted by a restart')`, subj)
	exec(`insert into jobs (kind, subject, status) values ('research', jsonb_build_object('name', $1::text), 'queued')`, tag+" Queued")
	// Verdict: one watched today.
	var watched string
	if err := pool.QueryRow(t.Context(), `insert into subjects (kind, name, status) values ('token', $1, 'watchlist') returning id::text`, tag+" Watched").Scan(&watched); err != nil {
		t.Fatal(err)
	}
	exec(`insert into subject_events (subject_id, from_status, to_status, actor) values ($1, 'researched', 'watchlist', 'console')`, watched)
	exec(`insert into settings (key, value) values ('pause_scout', '{"paused": true, "by": "console"}')`)

	_, after := c.do("GET", "/api/stages", nil, false)
	delta := func(key string, path ...string) int {
		return num(stageOf(t, after, key), path...) - num(stageOf(t, before, key), path...)
	}
	for _, d := range []struct {
		key  string
		path []string
		want int
	}{
		{"find", []string{"today", "in"}, 5},
		{"screen", []string{"today", "in"}, 4},
		{"screen", []string{"today", "passed"}, 3},
		{"screen", []string{"today", "dropped"}, 1},
		{"screen", []string{"waiting"}, 1},
		{"scout", []string{"today", "passed"}, 1},
		{"scout", []string{"today", "dropped"}, 1},
		{"signoff", []string{"waiting"}, 1},
		{"research", []string{"today", "passed"}, 1},
		{"research", []string{"today", "dropped"}, 1},
		{"research", []string{"waiting"}, 1},
		{"verdict", []string{"today", "in"}, 1},
		{"verdict", []string{"today", "passed"}, 1},
		{"verdict", []string{"waiting"}, 1},
	} {
		if got := delta(d.key, d.path...); got != d.want {
			t.Errorf("%s %v moved by %d, want %d", d.key, d.path, got, d.want)
		}
	}
	if num(stageOf(t, after, "find"), "today", "passed") != -1 {
		t.Errorf("Find new has no passed count: %v", stageOf(t, after, "find")["today"])
	}
	sc := stageOf(t, after, "scout")
	if sc["paused"] != true || !strings.HasPrefix(sc["state"].(string), "Paused by you") {
		t.Errorf("scout should read paused: %v %v", sc["paused"], sc["state"])
	}
	if so := stageOf(t, after, "signoff"); so["on"] == nil || so["paused"] != false {
		t.Errorf("sign-off carries its knob, never a pause: %v", so)
	}
	if !strings.HasSuffix(stageOf(t, after, "find")["line"].(string), "sources on.") {
		t.Errorf("find line: %v", stageOf(t, after, "find")["line"])
	}

	// The pages.
	_, screen := c.do("GET", "/api/stages/screen", nil, false)
	drop := itemNamed(groupOf(t, screen, "dropped"), tag+" Drop")
	if drop == nil || drop["why"] != "Too few holders: fewer than 100 holders (40 seen)" || drop["state"] != "dropped" {
		t.Fatalf("dropped find: %v", drop)
	}
	if itemNamed(groupOf(t, screen, "passed"), tag+" Pass") == nil {
		t.Fatal("passed find missing")
	}
	nw := itemNamed(groupOf(t, screen, "waiting"), tag+" New")
	if nw == nil || nw["value"].(float64) != 125000 || nw["unit"] != "usd" || nw["next"] != "Waits for the safety check" {
		t.Fatalf("waiting find: %v", nw)
	}

	_, scout := c.do("GET", "/api/stages/scout", nil, false)
	hi := itemNamed(groupOf(t, scout, "high"), tag+" High")
	if hi == nil || hi["why"] != "Fees up four weeks running" || hi["value"].(float64) != 95 || hi["next"] != "Waits for research approval" {
		t.Fatalf("high: %v", hi)
	}
	if lo := itemNamed(groupOf(t, scout, "low"), tag+" Low"); lo == nil || lo["next"] != "Screened out: a low screen rating" {
		t.Fatalf("low: %v", lo)
	}

	_, research := c.do("GET", "/api/stages/research", nil, false)
	if research["estimate"] == nil {
		t.Error("research page carries the deep dive estimate")
	}
	done := itemNamed(groupOf(t, research, "done"), tag+" Researched")
	if done == nil || done["why"] != "Real fees and a working product." || done["cost_usd"].(float64) != 0.13 || done["href"] != "/deep-dives/"+bundle {
		t.Fatalf("finished deep dive: %v", done)
	}
	if f := itemNamed(groupOf(t, research, "failed"), tag+" Researched"); f == nil || f["state"] != "interrupted" {
		t.Fatalf("interrupted deep dive: %v", f)
	}
	if q := itemNamed(groupOf(t, research, "queued"), tag+" Queued"); q == nil {
		t.Fatal("queued deep dive missing")
	}

	_, verdict := c.do("GET", "/api/stages/verdict", nil, false)
	v := itemNamed(groupOf(t, verdict, "waiting"), tag+" Researched")
	if v == nil || v["value"].(float64) != 42.5 || v["next"] != "Watch or Reject" || v["href"] != "/assets/"+subj {
		t.Fatalf("verdict waiting: %v", v)
	}
	if w := itemNamed(groupOf(t, verdict, "decided"), tag+" Watched"); w == nil || w["next"] != "You are watching it" {
		t.Fatalf("verdict decided: %v", w)
	}

	_, find := c.do("GET", "/api/stages/find", nil, false)
	if len(find["feeds"].([]any)) < 4 {
		t.Fatalf("find feeds: %v", find["feeds"])
	}
	if it := itemNamed(groupOf(t, find, "today"), tag+" New"); it == nil || it["why"] != "Listed by DexScreener" {
		t.Fatalf("found today: %v", it)
	}

	if code, _ := c.do("GET", "/api/stages/portfolio", nil, false); code != http.StatusOK {
		t.Fatalf("portfolio page: %d", code)
	}
	if code, body := c.do("GET", "/api/stages/signoff", nil, false); code != http.StatusNotFound || !strings.Contains(body["error"].(string), "/api/signoff") {
		t.Fatalf("signoff page points at its own endpoint: %d %v", code, body)
	}
	if code, _ := c.do("GET", "/api/stages/nothing", nil, false); code != http.StatusNotFound {
		t.Fatalf("unknown stage: %d", code)
	}

	exec(`delete from subject_events where subject_id = $1`, watched)
	exec(`delete from reports where subject_id = $1`, subj)
	exec(`delete from runs where id = $1`, run)
	exec(`delete from run_bundles where subject_id = $1`, subj)
	exec(`delete from jobs where subject_id = $1 or subject->>'name' = $2`, subj, tag+" Queued")
	exec(`delete from subjects where id in ($1, $2)`, subj, watched)
	exec(`delete from candidates where identifier like $1`, tag+"%")
}
