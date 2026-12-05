package api

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GET /api/reports/{id} returns the claims a report rests on (the asset
// page's "N claims from M sources"), against a throwaway Postgres
// (MANDATE_RESEARCH_TEST_DSN, never Mandate database). A deep dive's claims live
// on its researchers' runs, not on the Synthesis run the report hangs off:
// before this a stock's dive (ONDS, 13 Oct 2026) and every bundled coin's
// read "0 claims from 0 sources". A single run report keeps its own run's
// claims. Fictional subjects and hosts only.

func reportClaims(t *testing.T, pool *pgxpool.Pool, rid string) []map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	(&Server{pool: pool}).Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reports/"+rid, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("report %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Evidence []map[string]any `json:"evidence"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Evidence
}

func hostsOf(ev []map[string]any) int {
	seen := map[string]bool{}
	for _, e := range ev {
		u, _ := e["source_url"].(string)
		if len(u) > 8 {
			u = u[8:]
		}
		for i := range u {
			if u[i] == '/' {
				u = u[:i]
				break
			}
		}
		seen[u] = true
	}
	return len(seen)
}

// seedDive writes a finished deep dive: one run per role with its claims
// (claim ids role-n, on the given hosts), a Synthesis run with none, and
// the report on the Synthesis run.
func seedDive(t *testing.T, pool *pgxpool.Pool, kind string, roles map[string]int, hosts []string, dupes int) (string, string) {
	t.Helper()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	subject := one1(t, pool, `insert into subjects (kind, chain, identifier, name, status) values ($1, '', $2, $2, 'researched') returning id::text`, kind, "claims-"+tag)
	job := one1(t, pool, `insert into jobs (kind, subject, subject_id, status) values ('research', '{}', $1, 'done') returning id::text`, subject)
	bundle := one1(t, pool, `insert into run_bundles (subject_id, job_id, status, finished_at) values ($1, $2, 'done', now()) returning id::text`, subject, job)
	k := 0
	for role, n := range roles {
		run := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2, $3, $4) returning id::text`,
			job, subject, bundle, role)
		for i := 1; i <= n; i++ {
			url := fmt.Sprintf("https://%s/page-%d", hosts[k%len(hosts)], k)
			k++
			copies := 1
			if i == 1 && dupes > 0 {
				copies = 1 + dupes // the same claim written twice by one role
			}
			for c := 0; c < copies; c++ {
				one1(t, pool, `insert into evidence (run_id, subject, subject_id, source_type, source_url, claim, supports, reliability, role, claim_id, component)
					values ($1, '{}', $2, 'web', $3, 'a fictional claim', true, 'primary', $4, $5, 'fundamentals') returning id::text`, run, subject, url, role, fmt.Sprintf("%s-%d", role, i))
			}
		}
	}
	synth := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2, $3, 'synthesis') returning id::text`,
		job, subject, bundle)
	rid := one1(t, pool, `insert into reports (subject_id, run_id, bundle_id, direction) values ($1, $2, $3, 'overvalued') returning id::text`, subject, synth, bundle)
	return subject, rid
}

func TestReportClaimsCountTheWholeDive(t *testing.T) {
	pool := testPool(t)

	// A stock: four equity researchers' claims, 10 + 8 + 10 + 0, on three hosts.
	_, rid := seedDive(t, pool, "stock", map[string]int{"business": 10, "fundamentals": 8, "news": 10, "ownership": 0},
		[]string{"filings.example.gov", "data.example.gov", "ir.fictional-co.example"}, 0)
	ev := reportClaims(t, pool, rid)
	if len(ev) != 28 || hostsOf(ev) != 3 {
		t.Fatalf("stock dive: %d claims from %d sources, want 28 from 3", len(ev), hostsOf(ev))
	}
	if ev[0]["claim_id"] == nil || ev[0]["role"] == nil {
		t.Fatalf("claim rows carry their id and role: %+v", ev[0])
	}

	// A coin: the crypto roles, a claim the devil's advocate wrote twice counted once.
	_, rid = seedDive(t, pool, "coin", map[string]int{"project": 8, "social": 8, "narrative": 8, "onchain": 10, "contrarian": 3},
		[]string{"docs.fictional-coin.example", "explorer.example.org"}, 1)
	ev = reportClaims(t, pool, rid)
	if len(ev) != 37 || hostsOf(ev) != 2 {
		t.Fatalf("coin dive: %d claims from %d sources, want 37 from 2", len(ev), hostsOf(ev))
	}

	// A single run report (no bundle): its own run's claims, as before.
	subject := one1(t, pool, `insert into subjects (kind, identifier, name, status) values ('coin', $1, $1, 'researched') returning id::text`, fmt.Sprintf("single-%d", time.Now().UnixNano()))
	job := one1(t, pool, `insert into jobs (kind, subject, subject_id, status) values ('research', '{}', $1, 'done') returning id::text`, subject)
	run := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), $1, 'done', 'recorded', 'test', $2) returning id::text`, job, subject)
	for i := 0; i < 3; i++ {
		one1(t, pool, `insert into evidence (run_id, subject, source_type, source_url, claim) values ($1, '{}', 'web', $2, 'a fictional claim') returning id::text`, run, fmt.Sprintf("https://single.example/%d", i))
	}
	rid = one1(t, pool, `insert into reports (subject_id, run_id) values ($1, $2) returning id::text`, subject, run)
	if ev = reportClaims(t, pool, rid); len(ev) != 3 {
		t.Fatalf("single run report: %d claims, want 3", len(ev))
	}
}
