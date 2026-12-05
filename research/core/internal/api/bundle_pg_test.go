package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GET /api/bundles/{id} for a stock's deep dive against a throwaway Postgres
// (MANDATE_RESEARCH_TEST_DSN, never Mandate database): only the seven roles a
// stock runs, the equity devil's advocate in the challenge stage, the equity
// researchers' claims counted, and the call measured against SPY. A coin's
// deep dive keeps its six roles and BTC. Fictional subjects only.

func seedBundle(t *testing.T, pool *pgxpool.Pool, kind, name string, runs []struct {
	role, status string
	claims       int
}, attacks int, benchmark string) string {
	t.Helper()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	subject := one1(t, pool, `insert into subjects (kind, chain, identifier, name, status) values ($1, '', $2, $3, 'scouted') returning id::text`, kind, "dive-"+tag, name)
	job := one1(t, pool, `insert into jobs (kind, subject, priority, subject_id, status, started_at, finished_at)
		values ('research', jsonb_build_object('kind', $1::text, 'identifier', $2::text), 2, $3, 'done', now(), now()) returning id::text`, kind, "dive-"+tag, subject)
	bundle := one1(t, pool, `insert into run_bundles (subject_id, job_id, status, finished_at, budget_usd) values ($1, $2, 'done', now(), 0.4) returning id::text`, subject, job)
	var synth string
	for i, r := range runs {
		rep := `{"summary": "synthetic"}`
		if r.role == "synthesis" && benchmark != "" {
			rep = fmt.Sprintf(`{"summary": "synthetic", "benchmark": %q}`, benchmark)
		}
		id := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, provider, agent_version, started_at, finished_at, report)
			values (gen_random_uuid(), $1, $2, 'deepseek-flash', $3, $4, $5, $3, 'deepseek', $3 || '-v1', now() + make_interval(secs => $6), now() + make_interval(secs => $6 + 1), $7::jsonb) returning id::text`,
			job, r.status, r.role, subject, bundle, i, rep)
		for c := 0; c < r.claims; c++ {
			one1(t, pool, `insert into evidence (run_id, subject, source_type, claim) values ($1, '{}'::jsonb, 'web', 'a synthetic claim') returning id::text`, id)
		}
		if strings.HasPrefix(r.role, "contrarian") {
			for a := 0; a < attacks; a++ {
				one1(t, pool, `insert into contrarian_attacks (bundle_id, run_id, target_claim_id, attack, verdict) values ($1, $2, 'bundle-1', 'synthetic', 'unverifiable') returning id::text`, bundle, id)
			}
		}
		if r.role == "synthesis" {
			synth = id
		}
	}
	one1(t, pool, `insert into reports (subject_id, run_id, bundle_id, summary, direction, horizon_days, confidence, score_total) values ($1, $2, $3, 'synthetic', 'neutral', 180, 0.2, 56) returning id::text`, subject, synth, bundle)
	return bundle
}

type seedRun = struct {
	role, status string
	claims       int
}

func TestBundleAPIForAStockDeepDive(t *testing.T) {
	pool, srv := retrySrv(t)
	b := seedBundle(t, pool, "stock", "Harbor Lantern Systems", []seedRun{
		{"business", "done", 10}, {"fundamentals", "done", 0}, {"ownership", "done", 9}, {"news", "done", 10},
		{"technicals", "done", 0}, {"contrarian_equity", "done", 0}, {"synthesis", "done", 0},
	}, 5, "")
	code, out := call(t, srv, "GET", "/api/bundles/"+b, nil)
	if code != 200 {
		t.Fatalf("GET: %d %v", code, out)
	}
	if m := out["bundle"].(map[string]any)["market"]; m != "equity" {
		t.Fatalf("market = %v", m)
	}
	var plan []string
	for _, p := range out["plan"].([]any) {
		r := p.(map[string]any)
		plan = append(plan, fmt.Sprintf("%s:%s", r["role"], r["stage"]))
	}
	if got := strings.Join(plan, ","); got != "business:research,fundamentals:research,ownership:research,news:research,technicals:research,contrarian_equity:challenge,synthesis:review" {
		t.Fatalf("plan = %s", got)
	}
	s := out["summary"].(map[string]any)
	if s["researchers"] != float64(4) || s["claims"] != float64(29) || s["objections"] != float64(5) {
		t.Fatalf("summary = %v", s)
	}
	for _, r := range out["runs"].([]any) {
		run := r.(map[string]any)
		switch run["role"] {
		case "contrarian_equity":
			if run["stage"] != "challenge" || run["label"] != "Devil's advocate" {
				t.Fatalf("contrarian_equity run = %v", run)
			}
		case "technicals":
			if run["note"] != "computed in code, no AI" {
				t.Fatalf("technicals run = %v", run)
			}
		}
	}
	// no benchmark in the review's output: a stock is measured against SPY
	if bm := out["report"].(map[string]any)["benchmark"]; bm != "SPY" {
		t.Fatalf("benchmark = %v", bm)
	}
}

func TestBundleAPIForACoinIsUnchanged(t *testing.T) {
	pool, srv := retrySrv(t)
	b := seedBundle(t, pool, "token", "Fictional Lantern Token", []seedRun{
		{"project", "done", 3}, {"social", "done", 2}, {"narrative", "done", 1}, {"onchain", "done", 4}, {"contrarian", "done", 0}, {"synthesis", "done", 0},
	}, 2, "ETH")
	_, out := call(t, srv, "GET", "/api/bundles/"+b, nil)
	if m := out["bundle"].(map[string]any)["market"]; m != "crypto" {
		t.Fatalf("market = %v", m)
	}
	if n := len(out["plan"].([]any)); n != 6 {
		t.Fatalf("plan has %d roles", n)
	}
	if s := out["summary"].(map[string]any); s["researchers"] != float64(4) || s["claims"] != float64(10) {
		t.Fatalf("summary = %v", s)
	}
	// the review named its own benchmark: kept
	if bm := out["report"].(map[string]any)["benchmark"]; bm != "ETH" {
		t.Fatalf("benchmark = %v", bm)
	}
}

// GET /api/bundles?subject_id= lists one asset's deep dives only, filtered in
// the core (the asset page no longer loads the newest 100 to pick its own).
func TestBundlesFilteredBySubject(t *testing.T) {
	pool, srv := retrySrv(t)
	a := seedBundle(t, pool, "token", "[Coin A]", []seedRun{{"synthesis", "done", 0}}, 0, "")
	_ = seedBundle(t, pool, "token", "[Coin B]", []seedRun{{"synthesis", "done", 0}}, 0, "")
	var sid string
	if err := pool.QueryRow(context.Background(), `select subject_id::text from run_bundles where id = $1`, a).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	get := func(q string) []map[string]any {
		resp, err := http.Get(srv.URL + "/api/bundles" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	rows := get("?subject_id=" + sid)
	if len(rows) != 1 || rows[0]["id"] != a {
		t.Fatalf("one asset's deep dives: %v", rows)
	}
	if rows := get("?subject_id=not-an-id"); len(rows) != 0 {
		t.Fatalf("not an id lists nothing: %v", rows)
	}
	if rows := get(""); len(rows) < 2 {
		t.Fatalf("unfiltered keeps the newest: %d", len(rows))
	}
}
