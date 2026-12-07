// Package api is the HTTP surface of Mandate: jobs, runs, evidence,
// settings and provider status, plus the static console.
package api

import (
	"context"
	"encoding/json"
	"io"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/asks"
	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/labels"
	"github.com/mide-clp/mandate/research/core/internal/lead"
	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/safety"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/core/internal/themes"
	"github.com/mide-clp/mandate/research/core/internal/tokens"
	"github.com/mide-clp/mandate/research/core/internal/trading"
	"github.com/mide-clp/mandate/research/core/internal/workflow"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

type Server struct {
	pool       *pgxpool.Pool
	guard      *authz.Guard
	token      string // the operator's bearer, sent on to meme-core for a session-signed write
	consoleDir string
	ledger     *ledger.Service
	settings   *settings.API
	clients    *clients.Clients
	retro      retroState
	quote      portfolio.Quoter
	market     *prices.Market
	marketOnce sync.Once
}

// WithQuoter sets how Watch prices a coin for Mandate picks (tests pass a
// fixture; the core quotes through the shared price sources).
func (s *Server) WithQuoter(q portfolio.Quoter) *Server {
	s.quote = q
	return s
}

func (s *Server) quoter() portfolio.Quoter {
	if s.quote == nil {
		s.quote = portfolio.LiveQuoter(prices.Shared(s.pool).Sources())
	}
	return s.quote
}

// WithSettings attaches the settings API (its catalog refresher is shared
// with the daily loop).
func (s *Server) WithSettings(a *settings.API) *Server {
	s.settings = a
	return s
}

func (s *Server) settingsAPI() *settings.API {
	if s.settings == nil {
		s.settings = &settings.API{Pool: s.pool, Catalog: settings.NewCatalog(s.pool)}
	}
	return s.settings
}

// New builds the API. token is the core_token secret: the bearer for scripts
// and the password a browser signs in with (package authz).
func New(pool *pgxpool.Pool, token, consoleDir string) *Server {
	return &Server{pool: pool, guard: authz.New(token, authz.PGStore{Pool: pool}), token: token, consoleDir: consoleDir}
}

// SessionLoop prunes expired console sign-ins once a day.
func (s *Server) SessionLoop(ctx context.Context) { s.guard.PruneLoop(ctx) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/jobs", s.listJobs)
	mux.HandleFunc("POST /api/jobs", s.createJob)
	mux.HandleFunc("GET /api/jobs/{id}", s.getJob)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	mux.HandleFunc("GET /api/evidence", s.listEvidence)
	mux.HandleFunc("GET /api/subjects", s.listSubjects)
	mux.HandleFunc("GET /api/subjects/{id}", s.getSubject)
	mux.HandleFunc("GET /api/reports", s.listReports)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("GET /api/snapshots", s.listSnapshots)
	mux.HandleFunc("GET /api/settings", s.listSettings)
	mux.HandleFunc("PUT /api/settings/{key}", s.putSetting)
	mux.HandleFunc("GET /api/providers", s.listProviders)
	mux.HandleFunc("PUT /api/providers/{name}", s.putProvider)
	s.discoveryRoutes(mux)
	s.narrationRoutes(mux)
	s.pulseRoutes(mux)
	s.killRoutes(mux)
	s.settingsReadRoutes(mux)
	s.settingsAPI().RegisterRoutes(mux)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/events", events.Handler(s.pool, func(e events.Event) any { return narrate.Message(e) }))
	mux.HandleFunc("GET /api/subjects/{id}/events", s.subjectEvents)
	mux.HandleFunc("PUT /api/subjects/{id}/status", s.putSubjectStatus)
	mux.HandleFunc("PUT /api/kept-subjects", s.putKept)
	s.ledgerRoutes(mux)
	s.undoRoutes(mux)
	s.activityRoutes(mux)
	s.opsRoutes(mux)
	s.researchRoutes(mux)
	s.detailRoutes(mux)
	s.marketRoutes(mux)
	s.cmcRoutes(mux)
	s.retroRoutes(mux)
	s.qualityRoutes(mux)
	s.retryRoutes(mux)
	s.guard.RegisterRoutes(mux)
	s.queueRoutes(mux)
	s.controlsRoutes(mux)
	s.stagesRoutes(mux)
	trading.RegisterRoutes(mux, s.pool, s.guard, confirms)
	portfolio.RegisterRoutes(mux, s.pool, s.guard)
	notify.RegisterRoutes(mux, s.pool, s.guard, notify.Options{SyncExternal: s.syncAlertEvent})
	equity.RegisterRoutes(mux, s.pool)
	safety.RegisterRoutes(mux, safety.New(s.pool, s.clients))
	workflow.RegisterRoutes(mux, s.pool, s.guard)
	themes.RegisterRoutes(mux, s.pool, s.guard)
	themes.RegisterPeerRoutes(mux, s.pool, s.guard, s.clients)
	lead.RegisterRoutes(mux, s.pool, s.guard)
	asks.RegisterRoutes(mux, s.pool, s.guard)
	s.platformRoutes(mux)
	mux.Handle("/", spa(s.consoleDir))
	return logRequests(s.guard.Middleware(mux))
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dbOK := s.pool.Ping(ctx) == nil
	code := http.StatusOK
	if !dbOK {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{"ok": dbOK, "db": dbOK, "time": time.Now().UTC()})
}

// listJobs serves the newest 100 jobs, narrowed by ?status=, ?kind= and
// ?subject_id= when given. With ?envelope=1 the body is {rows,
// next_expected}, the empty states skill's next expected event beside the
// rows; without it the bare array the existing screens read.
func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := many(r.Context(), s.pool, `select id::text, kind, subject, subject_id::text, priority, status, attempts, not_before, created_at, started_at,
		finished_at, worker, run_id::text, error from jobs where ($1 = '' or status = $1) and ($2 = '' or kind = $2)
		and ($3 = '' or subject_id::text = $3)
		order by created_at desc limit 100`, q.Get("status"), q.Get("kind"), q.Get("subject_id"))
	if err != nil {
		writeDBErr(w, err)
		return
	}
	if v := r.URL.Query().Get("envelope"); v == "1" || v == "true" {
		writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "next_expected": s.nextExpected(r.Context())})
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string          `json:"kind"`
		Subject  json.RawMessage `json:"subject"`
		Priority int             `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Subject) == 0 {
		writeErr(w, http.StatusBadRequest, "body must be {subject: object, priority?: int, kind?: string}") // words-ok: names the JSON field
		return
	}
	if in.Kind == "" {
		in.Kind = "research"
	}
	if !knownJobKind(in.Kind) {
		writeErr(w, http.StatusBadRequest, "unknown job kind "+strconv.Quote(in.Kind)+"; known kinds: "+strings.Join(JobKinds, ", "))
		return
	}
	// A job queued here is the operator's own: it goes in the operator's lane
	// (queue.PriorityYou) unless the caller names a lower priority.
	if in.Priority <= 0 || in.Priority > queue.PriorityYou {
		in.Priority = queue.PriorityYou
	}
	s.row(w, r, http.StatusCreated, `insert into jobs (kind, subject, priority, queued_by) values ($1, $2, $3, 'you')
		returning id::text, kind, subject, priority, status, created_at, queued_by`, in.Kind, in.Subject, in.Priority)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	s.row(w, r, http.StatusOK, `select id::text, kind, subject, priority, status, attempts, not_before, created_at, started_at,
		finished_at, worker, run_id::text, error from jobs where id = $1`, r.PathValue("id"))
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select r.id::text, r.job_id::text, r.status, r.model, r.prompt_version, r.started_at, r.finished_at,
		r.cost_usd, r.turns, left(r.error, 200) as error,
		(select count(*) from tool_calls t where t.run_id = r.id) as tool_calls,
		(select count(*) from evidence e where e.run_id = r.id) as evidence_rows
		from runs r order by r.started_at desc limit 50`)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	run, err := one(ctx, s.pool, `select id::text, job_id::text, status, model, prompt_version, started_at, finished_at,
		cost_usd, turns, report, error from runs where id = $1`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	calls, err := many(ctx, s.pool, `select id, ts, tool, input from tool_calls where run_id = $1 order by ts`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	ev, err := many(ctx, s.pool, `select id, source_type, source_url, retrieved_at, claim, excerpt, supports,
		reliability from evidence where run_id = $1 order by id`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "tool_calls": calls, "evidence": ev})
}

func (s *Server) listEvidence(w http.ResponseWriter, r *http.Request) {
	runID := r.URL.Query().Get("run_id")
	s.rows(w, r, `select id, run_id::text, subject, source_type, source_url, retrieved_at, claim, excerpt, supports,
		reliability, created_at from evidence where ($1 = '' or run_id::text = $1) and ($2 = '' or subject_id::text = $2)
		order by created_at desc limit 200`, runID, r.URL.Query().Get("subject_id"))
}

// subjectsSQL lists subjects newest first with their latest report's own
// fields (one lateral read), so a score and its chance always come from the
// same report. $1 filters by status (empty for all), $2 is the page size, $3 the
// offset. Themes (kind theme) have their own page and are left out.
const subjectsSQL = `select s.id::text, s.kind, s.chain, s.identifier, s.name, s.url, s.status, s.created_at, s.updated_at,
		(select count(*) from reports p where p.subject_id = s.id) as reports,
		(select max(p.score_total) from reports p where p.subject_id = s.id) as best_score,
		l.id::text as latest_report_id, l.score_total as latest_score, l.confidence as latest_confidence,
		left(l.summary, 160) as latest_summary, l.created_at as latest_rated_at,
		v.value_score::float8 as value_score, v.value_word, v.value_band
		from subjects s
		left join lateral (select p.id, p.score_total, p.confidence, p.summary, p.created_at from reports p
			where p.subject_id = s.id order by p.created_at desc limit 1) l on true
		left join lateral (select value_score, value_word, value_band from reports p
			where p.subject_id = s.id and p.value_version is not null order by p.created_at desc limit 1) v on true
		where ($1 = '' or s.status = $1) and s.kind <> 'theme' order by s.updated_at desc limit $2 offset $3`

// subjectsCountSQL is the total behind X-Total-Count, under the same filter.
const subjectsCountSQL = `select count(*) from subjects s where ($1 = '' or s.status = $1) and s.kind <> 'theme'`

// Subject list paging: limit defaults to 200 and is clamped to 1..500;
// offset defaults to 0. A value that is not a whole number, or a negative
// offset, is a 400.
const (
	subjectsDefaultLimit = 200
	subjectsMaxLimit     = 500
)

func parsePage(q url.Values) (limit, offset int, err error) {
	limit, offset = subjectsDefaultLimit, 0
	if v := q.Get("limit"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil {
			return 0, 0, fmt.Errorf("limit must be a whole number")
		}
		limit = min(max(n, 1), subjectsMaxLimit)
	}
	if v := q.Get("offset"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n < 0 {
			return 0, 0, fmt.Errorf("offset must be a whole number of 0 or more")
		}
		offset = n
	}
	return limit, offset, nil
}

func (s *Server) listSubjects(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	status := r.URL.Query().Get("status")
	var total int64
	if err := s.pool.QueryRow(r.Context(), subjectsCountSQL, status).Scan(&total); err != nil {
		writeDBErr(w, err)
		return
	}
	out, err := many(r.Context(), s.pool, subjectsSQL, status, limit, offset)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getSubject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	subj, err := one(ctx, s.pool, `select id::text, kind, chain, identifier, name, url, status, created_at, updated_at,
		meta->'dead_token' as dead_token, coalesce(labels, '{}') as labels from subjects where id = $1`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	// labels: the asset's own labels (subjects.labels) in the taxonomy's
	// words and order; never a source's raw categories.
	subj["labels"] = labels.Normalise(textArray(subj["labels"]))
	reports, err := many(ctx, s.pool, `select id::text, run_id::text, created_at, confidence, score_total, score_version, summary,
		`+valueCols+` from reports where subject_id = $1 order by created_at desc`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	// token: the Solana mint and CoinGecko id the resolver found, with its
	// source and confidence; null until the resolver has run on it.
	var token any
	if t, ok := tokens.Of(ctx, s.pool, id); ok {
		token = t
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject": subj, "reports": reports, "token": token})
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select p.id::text, p.subject_id::text, p.run_id::text, s.name as subject, s.kind, p.created_at,
		p.confidence, p.score_total, p.score_version, left(p.summary, 160) as summary, p.value_score::float8 as value_score, p.value_word, p.value_band
		from reports p join subjects s on s.id = p.subject_id where ($1 = '' or p.subject_id::text = $1)
		order by p.created_at desc limit 100`, r.URL.Query().Get("subject_id"))
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	rep, err := one(ctx, s.pool, `select p.id::text, p.subject_id::text, p.run_id::text, p.bundle_id::text, p.created_at, p.summary, p.thesis,
		p.counter_thesis, p.confidence, p.unknowns, p.risks, p.blocked_fetches, p.score_total, p.score_components,
		p.score_version, p.scored_at, `+valueColsP+`, p.value_components from reports p where p.id = $1`, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	runID, _ := rep["run_id"].(string)
	// A deep dive's claims live on its researchers' runs, not on the
	// Synthesis run the report hangs off (a stock's 13 Oct ONDS dive showed
	// "0 claims from 0 sources" with 28 claims in its bundle; every bundled
	// report did). Read every run of the report's bundle, once per claim id
	// (a role can write the same claim twice), the report's own run alone
	// for a single run report.
	ev, err := many(ctx, s.pool, `select id, component, source_type, source_url, retrieved_at, published_at, claim, excerpt,
		supports, reliability, snapshot_hash, role, claim_id from (
			select distinct on (coalesce(e.claim_id, e.id::text)) e.*
			from evidence e
			where e.run_id = $1 or e.run_id in (select r.id from runs r join reports p on p.bundle_id = r.bundle_id where p.id = $2)
			order by coalesce(e.claim_id, e.id::text), e.id) x
		order by component, id`, runID, id)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	snaps, err := many(ctx, s.pool, `select hash, url, fetched_at, bytes, path from snapshots where run_id = $1 order by fetched_at`, runID)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	// call: the report's own call, read from what its final review wrote
	// (the same fields a run's output carries, and only these)
	var raw []byte
	_ = s.pool.QueryRow(ctx, `select report from runs where id::text = $1`, runID).Scan(&raw)
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "evidence": ev, "snapshots": snaps, "call": ReportCall(raw)})
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select hash, url, run_id::text, fetched_at, bytes, path from snapshots
		where ($1 = '' or url = $1) order by fetched_at desc limit 200`, r.URL.Query().Get("url"))
}

func (s *Server) listSettings(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select key, value, updated_at from settings order by key`)
}

func (s *Server) putSetting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Value) == 0 {
		writeErr(w, http.StatusBadRequest, "body must be {value: json}")
		return
	}
	key := r.PathValue("key")
	if s.putSettingTyped(w, r, key, in.Value) {
		return
	}
	was := key == "kill_switch" && s.killState(r.Context())
	s.row(w, r, http.StatusOK, `insert into settings (key, value) values ($1, $2)
		on conflict (key) do update set value = excluded.value, updated_at = now()
		returning key, value, updated_at`, key, in.Value)
	if key == "kill_switch" {
		on := s.killState(r.Context())
		if on != was {
			running, queued := s.jobCounts(r.Context())
			s.emitKill(r.Context(), on, running, queued)
		}
	}
}

func (s *Server) listProviders(w http.ResponseWriter, r *http.Request) {
	// enabled is the Settings switch (provider_settings, 0016): a service
	// turned off is never usable, whatever its cooldown says.
	s.rows(w, r, `select ps.provider, ps.available, ps.reason, ps.cooldown_until, ps.updated_at,
		coalesce(st.enabled, true) as enabled,
		coalesce(st.enabled, true) and (ps.available or ps.cooldown_until is null or ps.cooldown_until < now()) as usable
		from provider_status ps left join provider_settings st on st.provider = ps.provider order by ps.provider`)
}

func (s *Server) putProvider(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Available       *bool  `json:"available"`
		Release         bool   `json:"release"`
		Reason          string `json:"reason"`
		CooldownMinutes int    `json:"cooldown_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err == nil && in.Release {
		yes := true
		in.Available = &yes
	}
	if in.Available == nil {
		writeErr(w, http.StatusBadRequest, "body must be {available: bool, reason?: string, cooldown_minutes?: int} or {release: true}")
		return
	}
	name := r.PathValue("name")
	var wasAvailable bool
	var until *time.Time
	_ = s.pool.QueryRow(r.Context(), `select available, cooldown_until from provider_status where provider = $1`, name).Scan(&wasAvailable, &until)
	s.row(w, r, http.StatusOK, `insert into provider_status (provider, available, reason, cooldown_until, updated_at)
		values ($1, $2, $3, case when $4 > 0 then now() + ($4 || ' minutes')::interval end, now())
		on conflict (provider) do update set available = excluded.available, reason = excluded.reason,
		cooldown_until = excluded.cooldown_until, updated_at = now()
		returning provider, available, reason, cooldown_until`, name, *in.Available, in.Reason, in.CooldownMinutes)
	payload := map[string]any{"available": *in.Available, "reason": in.Reason, "actor": "console", "provider": name}
	if *in.Available {
		if !wasAvailable && until != nil && until.After(time.Now()) {
			payload["early_min"] = int(time.Until(*until).Minutes())
		}
		events.EmitAs(r.Context(), s.pool, events.ActorYou, events.Released, "provider.cooldown", "provider", name, payload)
		return
	}
	code, phrase := providerPhrase(in.Reason)
	payload["minutes"], payload["count"], payload["code"], payload["provider_message"] = in.CooldownMinutes, 1, code, phrase
	events.EmitAs(r.Context(), s.pool, events.ProviderName(name), events.CooledDown, "provider.cooldown", "provider", name, payload)
}

var lifecycle = map[string]bool{"candidate": true, "scouted": true, "researched": true, "watchlist": true, "promoted": true, "position": true, "exited": true, "dropped": true}

func (s *Server) putSubjectStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	err := json.NewDecoder(r.Body).Decode(&in)
	if in.Status == "vetoed" {
		in.Status = "dropped" // Home's Veto verb; the lifecycle word is dropped
	}
	if err != nil || !lifecycle[in.Status] {
		writeErr(w, http.StatusBadRequest, "body must be {status: one of the lifecycle statuses, reason?: string}")
		return
	}
	id := r.PathValue("id")
	var from, name string
	if err := s.pool.QueryRow(r.Context(), `select status, coalesce(name, identifier, '') from subjects where id = $1`, id).Scan(&from, &name); err != nil {
		writeDBErr(w, err)
		return
	}
	if in.Status == "watchlist" || in.Status == "dropped" {
		s.holdSubjectStatus(w, r, id, from, in.Status, in.Reason)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `update subjects set status = $1, updated_at = now() where id = $2`, in.Status, id); err != nil {
		writeDBErr(w, err)
		return
	}
	_, _ = s.pool.Exec(r.Context(), `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, $2, $3, $4, 'console')`, id, from, in.Status, in.Reason)
	payload := map[string]any{"from": from, "to": in.Status, "reason": in.Reason, "actor": "console", "subject": name, "stage": in.Status, "note": in.Reason}
	events.EmitAs(r.Context(), s.pool, events.ActorYou, events.VerbFor("subject.status", payload), "subject.status", "subject", id, payload)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "from": from, "to": in.Status})
}

func (s *Server) subjectEvents(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select id, from_status, to_status, reason, actor, ts from subject_events where subject_id = $1 order by ts desc limit 100`, r.PathValue("id"))
}

// helpers

func one(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) (map[string]any, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	row, err := pgx.CollectOneRow(rows, pgx.RowToMap)
	if err == nil {
		redactRow(row)
	}
	return row, err
}

func many(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if out == nil {
		out = []map[string]any{}
	}
	for _, row := range out {
		redactRow(row)
	}
	return out, err
}

func (s *Server) rows(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	out, err := many(r.Context(), s.pool, sql, args...)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) row(w http.ResponseWriter, r *http.Request, code int, sql string, args ...any) {
	out, err := one(r.Context(), s.pool, sql, args...)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, code, out)
}

func writeDBErr(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	log.Printf("db error: %v", err)
	writeErr(w, http.StatusInternalServerError, "database error")
}

// putKept stores the subjects Mandate's users still have
// ({subject_ids: [...]}, settings.KeptKey): only those get the daily data
// snapshot, the daily condition check and research again.
func (s *Server) putKept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SubjectIDs []string `json:"subject_ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil || in.SubjectIDs == nil {
		writeErr(w, http.StatusBadRequest, "body must be {subject_ids: [...]}")
		return
	}
	if err := settings.SetKept(r.Context(), s.pool, in.SubjectIDs); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"kept": len(in.SubjectIDs)})
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"error": "could not encode the response"})
		code = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(redactJSON(b), '\n'))
}

// spa serves the static console. Real files are served as they are; every
// other path, including the root, gets 200.html so client routes resolve.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p != "/" {
			if st, err := os.Stat(dir + p); err == nil && !st.IsDir() {
				fs.ServeHTTP(w, r)
				return
			}
		}
		if _, err := os.Stat(dir + "/200.html"); err == nil {
			http.ServeFile(w, r, dir+"/200.html")
			return
		}
		fs.ServeHTTP(w, r)
	})
}

// putSettingTyped routes the legacy PUT /api/settings/{key} writes that now
// have a typed home, so earlier screens keep working and every such write is
// validated and audited: daily_budget_usd (Home's "Raise to") updates the
// budgets row the worker stops at, model_policy becomes a new policy
// version, gate_thresholds and trading_halt go through their own rules, and
// any registered knob is validated. It reports whether it answered.
func (s *Server) putSettingTyped(w http.ResponseWriter, r *http.Request, key string, value json.RawMessage) bool {
	ctx := r.Context()
	c := settings.Change{Actor: "console"}
	answer := func(id int64, v any, err error) bool {
		if err != nil {
			if settings.IsRefusal(err) {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			} else {
				writeDBErr(w, err)
			}
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{"key": key, "value": v, "audit_id": id, "updated_at": time.Now().UTC()})
		return true
	}
	switch key {
	case "daily_budget_usd":
		var d decimal.Decimal
		if err := json.Unmarshal(value, &d); err != nil {
			var str string
			if json.Unmarshal(value, &str) != nil {
				return answer(0, nil, settings.Refuse("The daily budget must be a number."))
			}
			if d, err = decimal.NewFromString(str); err != nil {
				return answer(0, nil, settings.Refuse("The daily budget must be a number."))
			}
		}
		id, b, err := settings.PutBudgets(ctx, s.pool, settings.BudgetsInput{DailyUSD: &d}, c)
		if err == nil {
			// keep the legacy row in step for anything still reading it
			_, _ = s.pool.Exec(ctx, `insert into settings (key, value) values ('daily_budget_usd', $1)
				on conflict (key) do update set value = excluded.value, updated_at = now()`, d.InexactFloat64())
		}
		return answer(id, b.DailyUSD, err)
	case "model_policy":
		var p settings.Policy
		var err error
		if len(value) == 0 || string(value) == "null" {
			var v *settings.Version
			v, err = settings.SeedPolicy(ctx, s.pool)
			if err == nil {
				p = v.Policy
			}
		} else {
			p, err = settings.ParsePolicy(value)
		}
		if err != nil {
			return answer(0, nil, err)
		}
		id, v, err := settings.SavePolicy(ctx, s.pool, p, "console", "", c)
		if err != nil {
			return answer(0, nil, err)
		}
		return answer(id, v.Policy.Object(), nil)
	case "gate_thresholds":
		id, err := s.settingsAPI().PutGateValue(ctx, value, c)
		return answer(id, value, err)
	case "trading_halt":
		var on bool
		if json.Unmarshal(value, &on) != nil {
			return answer(0, nil, settings.Refuse("Halt trading is on or off."))
		}
		id, err := s.settingsAPI().SetHalt(ctx, on, c)
		return answer(id, on, err)
	case "kill_switch", "last_read_at":
		return false // their own rules below and in narration; not settings the page edits
	}
	if _, ok := knobs.Find(key); ok {
		id, v, err := settings.PutKnob(ctx, s.pool, key, value, c)
		return answer(id, v, err)
	}
	// Anything else is not a setting: refuse it rather than store a row
	// nothing reads (the Settings audit, 11 Oct 2026).
	return answer(0, nil, settings.Refuse("There is no setting called "+key+"."))
}

// textArray reads a text[] column from a RowToMap row, whichever shape pgx
// gave it.
func textArray(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if t, ok := e.(string); ok {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}

// syncAlertEvent keeps the alert_events setting equal to the Notify me
// grid's Later channels column: a kind switched there adds or removes its
// event, through the audited settings write.
func (s *Server) syncAlertEvent(ctx context.Context, event string, on bool) error {
	cur := knobs.Strings(ctx, s.pool, "alert_events")
	next := make([]string, 0, len(cur)+1)
	has := false
	for _, e := range cur {
		if e == event {
			has = true
			if !on {
				continue
			}
		}
		next = append(next, e)
	}
	if on == has {
		return nil
	}
	if on {
		next = append(next, event)
	}
	b, _ := json.Marshal(next)
	_, _, err := settings.PutKnob(ctx, s.pool, "alert_events", b, settings.Change{Actor: "console", Reason: "Notify me: Later channels"})
	return err
}
