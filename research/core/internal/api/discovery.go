package api

import (
	"github.com/mide-clp/mandate/research/core/internal/labels"

	"encoding/json"
	"net/http"

	"github.com/mide-clp/mandate/research/core/internal/gate"
)

func (s *Server) discoveryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/candidates", s.listCandidates)
	mux.HandleFunc("GET /api/candidates/{id}", s.getCandidate)
	mux.HandleFunc("POST /api/candidates", s.createCandidate)
	mux.HandleFunc("POST /api/candidates/{id}/gate", s.regate)
	mux.HandleFunc("GET /api/picks", s.listPicks)
	mux.HandleFunc("GET /api/feeds", s.listFeeds)
	mux.HandleFunc("GET /api/gate/thresholds", s.gateThresholds)
	mux.HandleFunc("GET /api/bundles", s.listBundles)
	mux.HandleFunc("GET /api/bundles/{id}", s.getBundle)
}

func (s *Server) listCandidates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.rows(w, r, `select id::text, kind, chain, identifier, name, symbol, url, status, feeds, seen_count, first_seen, last_seen,
		signals, gate_passed, gate_version, gate_at, priority, subject_id::text, scouted_at, picked_at
		from candidates where ($1 = '' or status = $1) and ($2 = '' or $2 = any(feeds))
		order by last_seen desc limit 200`, q.Get("status"), q.Get("feed"))
}

func (s *Server) getCandidate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	c, err := one(ctx, s.pool, `select id::text, kind, chain, identifier, name, symbol, url, status, feeds, seen_count,
		first_seen, last_seen, signals, links, gate_passed, gate_version, gate_result, gate_run_id::text, gate_at,
		priority, scout, scouted_at, picked_at, subject_id::text from candidates where id = $1`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	sightings, err := many(ctx, s.pool, `select id, feed, seen_at, source_url from candidate_sightings where candidate_id = $1 order by seen_at desc limit 50`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	var ev []map[string]any
	if runID, ok := c["gate_run_id"].(string); ok && runID != "" {
		ev, err = many(ctx, s.pool, `select id, component, claim, excerpt, supports, reliability, source_url, snapshot_hash
			from evidence where run_id = $1 order by id`, runID)
		if err != nil {
			writeDBErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidate": c, "sightings": sightings, "gate_evidence": ev})
}

func (s *Server) createCandidate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind       string            `json:"kind"`
		Chain      string            `json:"chain"`
		Identifier string            `json:"identifier"`
		Name       string            `json:"name"`
		URL        string            `json:"url"`
		Links      map[string]string `json:"links"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Identifier == "" {
		writeErr(w, http.StatusBadRequest, "body must be {identifier, kind?, chain?, name?, url?, links?}")
		return
	}
	if in.Kind == "" {
		in.Kind = "token"
	}
	if in.Links == nil {
		in.Links = map[string]string{}
	}
	links, _ := json.Marshal(in.Links)
	ls := labels.Derive(labels.Input{Kind: in.Kind, Feeds: []string{"manual"}, Chain: in.Chain, Identifier: in.Identifier, Name: in.Name, Links: in.Links})
	s.row(w, r, http.StatusCreated, `insert into candidates (chain, identifier, name, feed, kind, url, feeds, links, raw, labels, reason)
		values (nullif(lower($1), ''), $2, nullif($3, ''), 'manual', $4, nullif($5, ''), array['manual'], $6, '{}', $7, 'Added by you')
		on conflict (coalesce(chain, ''), lower(identifier)) do update set status = 'new', last_seen = now(),
			feeds = (select array_agg(distinct f) from unnest(candidates.feeds || array['manual']) as f),
			reason = coalesce(candidates.reason, excluded.reason)
		returning id::text, kind, chain, identifier, name, status`, in.Chain, in.Identifier, in.Name, in.Kind, in.URL, links, ls)
}

func (s *Server) regate(w http.ResponseWriter, r *http.Request) {
	s.row(w, r, http.StatusAccepted, `update candidates set status = 'new', scout = null, priority = null
		where id = $1 returning id::text, status`, r.PathValue("id"))
}

func (s *Server) listPicks(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select c.id::text, c.kind, c.chain, c.identifier, c.name, c.priority, c.scout->>'one_line' as one_line,
		c.scout->>'category' as category, c.picked_at, c.subject_id::text,
		(select count(*) from jobs j where j.subject_id = c.subject_id and j.kind = 'research') as research_jobs
		from candidates c where c.status = 'picked' order by c.priority desc, c.picked_at desc limit 100`)
}

func (s *Server) listFeeds(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select feed, last_run, last_ok, last_error, events_total, calls_total from feed_status order by feed`)
}

func (s *Server) gateThresholds(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, gate.Load(r.Context(), s.pool))
}

// listBundles is the newest 100 deep dives, or with ?subject_id= every deep
// dive on one asset (the asset page reads its own, filtered here rather than
// in the browser, so an old deep dive past the newest 100 is never missed).
func (s *Server) listBundles(w http.ResponseWriter, r *http.Request) {
	const cols = `select b.id::text, b.subject_id::text, s.name as subject, b.status, b.budget_usd, b.cost_usd, b.started_at, b.finished_at,
		left(b.error, 160) as error, (select count(*) from runs x where x.bundle_id = b.id) as runs,
		(select p.id::text from reports p where p.bundle_id = b.id order by p.created_at desc limit 1) as report_id
		from run_bundles b left join subjects s on s.id = b.subject_id`
	if sid := r.URL.Query().Get("subject_id"); sid != "" {
		if !reUUID.MatchString(sid) {
			writeJSON(w, http.StatusOK, []map[string]any{})
			return
		}
		s.rows(w, r, cols+` where b.subject_id = $1 order by b.started_at desc`, sid)
		return
	}
	s.rows(w, r, cols+` order by b.started_at desc limit 100`)
}

func (s *Server) getBundle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	b, err := one(ctx, s.pool, `select id::text, subject_id::text, job_id::text, status, budget_usd, cost_usd, started_at, finished_at, error, versions
		from run_bundles where id = $1`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	runs, err := many(ctx, s.pool, `select id::text, role, provider, loop, model, agent_version, status, cost_usd, turns, started_at, finished_at,
		left(error, 200) as error, nullif(report->>'summary', '') as summary,
		(select count(*) from evidence e where e.run_id = runs.id) as evidence_rows,
		(select count(*) from tool_calls t where t.run_id = runs.id) as tool_calls
		from runs where bundle_id = $1 order by started_at`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	attacks, err := many(ctx, s.pool, `select target_claim_id, attack, verdict, resolving_fact, evidence_claim_id from contrarian_attacks where bundle_id = $1 order by id`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	report, _ := one(ctx, s.pool, `select p.id::text, p.score_total, p.confidence, p.direction, p.horizon_days, p.summary,
		nullif(x.report->>'benchmark', '') as benchmark
		from reports p left join runs x on x.id = p.run_id where p.bundle_id = $1 order by p.created_at desc limit 1`, id)
	// the roles this bundle's kind runs, each run's stage, and the counts under the flow
	var kind string
	_ = s.pool.QueryRow(ctx, `select coalesce(s.kind, '') from run_bundles b left join subjects s on s.id = b.subject_id where b.id = $1`, id).Scan(&kind)
	market := bundleMarket(kind, runs)
	b["market"] = market
	plan := bundlePlan(market, runs)
	summary := tagRuns(market, runs, len(attacks))
	if report != nil && report["benchmark"] == nil {
		report["benchmark"] = benchmarkFor(market)
	}
	writeJSON(w, http.StatusOK, map[string]any{"bundle": b, "runs": runs, "attacks": attacks, "report": report, "plan": plan, "summary": summary})
}
