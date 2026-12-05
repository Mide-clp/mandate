package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// JobKind is the worker job that makes the lead's one AI call.
const JobKind = "lead_plan"

// Errors a run start returns; the API words them.
var (
	ErrOff     = errors.New("the lead is switched off")
	ErrHalted  = errors.New("everything is stopped or paused, so the lead does not read the day")
	ErrBudget  = errors.New("the lead's budget for today is spent")
	ErrRunning = errors.New("the lead is already reading the day")
)

// Config is the lead's switches and money now.
type Config struct {
	Enabled     bool    `json:"enabled"`
	MaxChains   int     `json:"max_chains"`
	ExpiryHours int     `json:"expiry_hours"`
	BudgetUSD   float64 `json:"budget_usd"`
	HasBudget   bool    `json:"has_budget"`
	SpentUSD    float64 `json:"spent_usd"`
	Schedule    string  `json:"schedule"`
}

// ReadConfig reads the knobs and the Lead budget against today's spend.

// MaxChainsCeiling is the most chains a day the operator may allow (22 Oct
// 2026: "allow for raising it"); the default stays 3. The worker's
// MAX_CHAINS (worker/worker/lead.py) is the same figure.
const MaxChainsCeiling = 10

func ReadConfig(ctx context.Context, pool *pgxpool.Pool, now time.Time) Config {
	c := Config{Enabled: knobs.Bool(ctx, pool, "lead_enabled"), MaxChains: knobs.Int(ctx, pool, "lead_max_chains"),
		ExpiryHours: knobs.Int(ctx, pool, "lead_expiry_hours"), Schedule: knobs.String(ctx, pool, "schedule_lead")}
	if c.MaxChains > MaxChainsCeiling {
		c.MaxChains = MaxChainsCeiling
	}
	if c.ExpiryHours <= 0 {
		c.ExpiryHours = 48
	}
	if l, err := controls.LoadLedger(ctx, pool, now); err == nil {
		if a, ok := l.Stages["lead"]; ok {
			c.BudgetUSD, c.HasBudget, c.SpentUSD = a.BudgetUSD, a.Has, a.SpentUSD
		}
	}
	return c
}

// RunResult is what a start did.
type RunResult struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
	JobID  string `json:"job_id,omitempty"`
	Line   string `json:"line"`
}

// StartRun builds the digest and, when there is something to reason over,
// queues the one lead_plan job. It refuses while the lead is off, while
// everything is halted, once its budget is spent, and while a run plans.
func StartRun(ctx context.Context, pool *pgxpool.Pool, trigger string, now time.Time) (*RunResult, error) {
	cfg := ReadConfig(ctx, pool, now)
	if !cfg.Enabled {
		return nil, ErrOff
	}
	if controls.Halted(ctx, pool) {
		return nil, ErrHalted
	}
	if cfg.HasBudget && cfg.SpentUSD >= cfg.BudgetUSD-1e-9 {
		return nil, ErrBudget
	}
	var planning bool
	_ = pool.QueryRow(ctx, `select exists (select 1 from lead_runs where status = 'planning')`).Scan(&planning)
	if planning {
		return nil, ErrRunning
	}
	d, err := BuildDigest(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	left := cfg.MaxChains - chainsToday(ctx, pool, now)
	digest, _ := json.Marshal(d)
	res := &RunResult{}
	status, line := "planning", "Reading the day: one AI call on the reasoning tier."
	switch {
	case left <= 0:
		status, line = "skipped", fmt.Sprintf("No AI call: the daily limit of %d chains is already reached.", cfg.MaxChains)
	case d.Quiet:
		status, line = "done", "Nothing to propose today: no review item, condition, theme, idea or research approval needs a decision. No AI call made."
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into lead_runs (day, trigger, status, digest_hash, digest, finished_at, error)
			values ($1, $2, $3, $4, $5, case when $3 = 'planning' then null else now() end, nullif($6, '')) returning id::text`,
			d.Day, trigger, status, d.Hash(), digest, map[bool]string{true: line, false: ""}[status == "skipped"]).Scan(&res.RunID); err != nil {
			return err
		}
		if status == "planning" {
			subj, _ := json.Marshal(map[string]any{"lead_run_id": res.RunID, "max_chains": left, "reason": trigger})
			if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, queued_by) values ($1, $2, 1, 'mandate') returning id::text`, JobKind, subj).Scan(&res.JobID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update lead_runs set job_id = $2 where id = $1`, res.RunID, res.JobID); err != nil {
				return err
			}
		}
		return logEvent(ctx, tx, ev{RunID: res.RunID, Kind: "run", Actor: "system", Reason: line,
			Detail: map[string]any{"trigger": trigger, "status": status, "chains_left": left, "quiet": d.Quiet, "missing": d.Missing,
				"removed_texts": d.Counts["removed_texts"]}})
	})
	if err != nil {
		return nil, err
	}
	res.Status, res.Line = status, line
	return res, nil
}

// chainsToday counts the chains proposed since midnight UTC.
func chainsToday(ctx context.Context, q Querier, now time.Time) int {
	var n int
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	_ = q.QueryRow(ctx, `select count(*)::int from lead_chains where created_at >= $1`, day).Scan(&n)
	return n
}

// ev is one lead_events row.
type ev struct {
	RunID, ChainID, ProposalID string
	Kind, Actor, Reason        string
	Detail                     map[string]any
}

func logEvent(ctx context.Context, tx pgx.Tx, e ev) error {
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	b, _ := json.Marshal(e.Detail)
	_, err := tx.Exec(ctx, `insert into lead_events (run_id, chain_id, proposal_id, kind, actor, reason, detail)
		values (nullif($1, '')::uuid, nullif($2, '')::uuid, nullif($3, '')::uuid, $4, $5, nullif($6, ''), $7)`,
		e.RunID, e.ChainID, e.ProposalID, e.Kind, e.Actor, oneLine(e.Reason, 600), b)
	return err
}

// LogEvent writes one event outside a transaction.
func LogEvent(ctx context.Context, pool *pgxpool.Pool, runID, chainID, proposalID, kind, actor, reason string, detail map[string]any) {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return logEvent(ctx, tx, ev{RunID: runID, ChainID: chainID, ProposalID: proposalID, Kind: kind, Actor: actor, Reason: reason, Detail: detail})
	})
	if err != nil {
		log.Printf("lead: event %s: %v", kind, err)
	}
}

// Ingest reads every planning run whose job ended: a plan is validated in
// code and stored as chains, a failure is recorded. It returns the chains
// it stored.
func Ingest(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]string, error) {
	rows, err := pool.Query(ctx, `select r.id::text, coalesce(j.status, 'missing'), coalesce(j.error, ''), r.plan, coalesce(r.model, ''),
			(select x.cost_usd::float8 from runs x where x.id = j.run_id), r.started_at
		from lead_runs r left join jobs j on j.id = r.job_id where r.status = 'planning'`)
	if err != nil {
		return nil, err
	}
	type pr struct {
		id, jstatus, jerr, model string
		plan                     []byte
		cost                     *float64
		started                  time.Time
	}
	var runs []pr
	for rows.Next() {
		var p pr
		if err := rows.Scan(&p.id, &p.jstatus, &p.jerr, &p.plan, &p.model, &p.cost, &p.started); err != nil {
			rows.Close()
			return nil, err
		}
		runs = append(runs, p)
	}
	rows.Close()
	var stored []string
	for _, r := range runs {
		switch {
		case r.jstatus == "done" && len(r.plan) > 0 && string(r.plan) != "null":
			ids, err := ingestPlan(ctx, pool, r.id, r.plan, r.cost, now)
			if err != nil {
				failRun(ctx, pool, r.id, "the plan could not be stored: "+err.Error(), r.cost)
				continue
			}
			stored = append(stored, ids...)
		case r.jstatus == "done":
			failRun(ctx, pool, r.id, "the reading finished without a plan", r.cost)
		case r.jstatus == "failed" || r.jstatus == "cancelled" || r.jstatus == "missing":
			failRun(ctx, pool, r.id, "the reading "+r.jstatus+": "+oneLine(r.jerr, 300), r.cost)
		case now.Sub(r.started) > 12*time.Hour:
			failRun(ctx, pool, r.id, "the reading did not finish within 12 hours", r.cost)
		}
	}
	return stored, nil
}

func failRun(ctx context.Context, pool *pgxpool.Pool, runID, why string, cost *float64) {
	_, _ = pool.Exec(ctx, `update lead_runs set status = 'failed', error = $2, cost_usd = $3, finished_at = now() where id = $1 and status = 'planning'`, runID, why, cost)
	LogEvent(ctx, pool, runID, "", "", "run", "system", why, map[string]any{"status": "failed"})
}

// ingestPlan validates one plan against its run's digest and stores it.
func ingestPlan(ctx context.Context, pool *pgxpool.Pool, runID string, raw []byte, cost *float64, now time.Time) ([]string, error) {
	var digestRaw []byte
	if err := pool.QueryRow(ctx, `select digest from lead_runs where id = $1`, runID).Scan(&digestRaw); err != nil {
		return nil, err
	}
	var d Digest
	if err := json.Unmarshal(digestRaw, &d); err != nil {
		return nil, err
	}
	plan, err := ParsePlan(raw)
	if err != nil {
		return nil, err
	}
	cfg := ReadConfig(ctx, pool, now)
	opts := Options{MaxChains: cfg.MaxChains - chainsToday(ctx, pool, now), Caps: typeCaps(ctx, pool), Pending: pendingKeys(ctx, pool, &d),
		Costs: ReadCosts(ctx, pool, now), Now: now}
	chains, refused := Validate(plan, &d, opts)
	ids, err := SaveChains(ctx, pool, runID, &d, chains, refused, plan.Watch, now.Add(time.Duration(cfg.ExpiryHours)*time.Hour))
	if err != nil {
		return nil, err
	}
	rb, _ := json.Marshal(refused)
	_, err = pool.Exec(ctx, `update lead_runs set status = 'done', chains = $2, refused = $3, cost_usd = $4, finished_at = now() where id = $1`, runID, len(ids), rb, cost)
	return ids, err
}

// typeCaps reads each type's daily cap.
func typeCaps(ctx context.Context, q Querier) map[string]int {
	out := map[string]int{}
	rows, err := q.Query(ctx, `select action_type, daily_cap from lead_action_types`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var n int
		if rows.Scan(&t, &n) == nil {
			out[t] = n
		}
	}
	return out
}

// pendingKeys maps every still pending proposal onto today's digest refs,
// so the same action on the same target is not proposed twice.
func pendingKeys(ctx context.Context, q Querier, d *Digest) map[string]bool {
	out := map[string]bool{}
	byID := map[string]string{}
	for r, t := range d.Index {
		byID[t.Kind+":"+t.ID] = r
	}
	rows, err := q.Query(ctx, `select p.action_type, coalesce(p.subject_id::text, ''), coalesce(p.theme_id::text, ''), coalesce(p.params->>'target_id', ''),
			coalesce(p.params->>'portfolio_id', '')
		from lead_proposals p join lead_chains c on c.id = p.chain_id where p.status = 'pending' and c.status = 'pending'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var at, sid, tid, target, pid string
		if rows.Scan(&at, &sid, &tid, &target, &pid) != nil {
			continue
		}
		a, err := Find(at)
		if err != nil {
			continue
		}
		var key string
		switch a.Target {
		case TargetAsset:
			key = TargetAsset + ":" + sid
		case TargetTheme:
			key = TargetTheme + ":" + tid
		case TargetPortfolio:
			key = TargetPortfolio + ":" + pid
		default:
			key = a.Target + ":" + target
		}
		if r, ok := byID[key]; ok {
			out[at+":"+r] = true
		}
	}
	return out
}

// ReadCosts is what each spending action usually costs.
func ReadCosts(ctx context.Context, q Querier, now time.Time) Costs {
	c := Costs{ThesisBuildUSD: 0.03, BookReviewUSD: 0.05}
	if l, err := controls.LoadLedger(ctx, q, now); err == nil {
		c.DeepDiveUSD = l.DeepDiveUSD
	}
	if c.DeepDiveUSD <= 0 {
		c.DeepDiveUSD = 0.20
	}
	median := func(kind string) *float64 {
		var n int
		var m *float64
		_ = q.QueryRow(ctx, `select count(*)::int, percentile_cont(0.5) within group (order by r.cost_usd)::float8 from runs r join jobs j on j.id = r.job_id
			where j.kind = $1 and r.status = 'done' and r.cost_usd is not null and r.finished_at > now() - interval '14 days'`, kind).Scan(&n, &m)
		if n >= 3 && m != nil && *m > 0 {
			return m
		}
		return nil
	}
	if m := median("thesis_build"); m != nil {
		c.ThesisBuildUSD = *m
	}
	if m := median("book_review"); m != nil {
		c.BookReviewUSD = *m
	}
	return c
}

// SaveChains stores validated chains, their proposals, the refusals and
// the watch list, then raises one needs_you notification per chain.
func SaveChains(ctx context.Context, pool *pgxpool.Pool, runID string, d *Digest, chains []Chain, refused []Refusal, watch []PlanWatch, expires time.Time) ([]string, error) {
	var ids []string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, c := range chains {
			var cid string
			if err := tx.QueryRow(ctx, `insert into lead_chains (run_id, kind, subject_id, title, reason, est_cost_usd, expires_at)
				values ($1, $2, nullif($3, '')::uuid, $4, $5, $6, $7) returning id::text`,
				runID, c.Kind, c.SubjectID, c.Title, c.Reason, c.EstCost, expires).Scan(&cid); err != nil {
				return err
			}
			ids = append(ids, cid)
			for _, s := range c.Steps {
				params, _ := json.Marshal(s.Params)
				evid, _ := json.Marshal(s.Evidence)
				draft, _ := json.Marshal(s.DraftJob)
				deps := s.DependsOn
				if deps == nil {
					deps = []int{}
				}
				var pid string
				if err := tx.QueryRow(ctx, `insert into lead_proposals (chain_id, seq, depends_on, action_type, subject_id, theme_id, params, reason, if_denied,
						evidence, est_cost_usd, budget_stage, draft_job, review_gate, expires_at)
					values ($1, $2, $3, $4, nullif($5, '')::uuid, nullif($6, '')::uuid, $7, $8, $9, $10, $11, nullif($12, ''), $13, $14, $15) returning id::text`,
					cid, s.Seq, deps, s.Action, s.SubjectID, s.ThemeID, params, s.Reason, s.IfDenied, evid, s.EstCost, s.Budget,
					nullJSON(draft), s.ReviewGate, expires).Scan(&pid); err != nil {
					return err
				}
				if err := logEvent(ctx, tx, ev{RunID: runID, ChainID: cid, ProposalID: pid, Kind: "proposed", Actor: "lead", Reason: s.Reason,
					Detail: map[string]any{"action": s.Action, "target": s.TargetRef, "est_cost_usd": s.EstCost, "budget": s.Budget}}); err != nil {
					return err
				}
			}
			if err := logEvent(ctx, tx, ev{RunID: runID, ChainID: cid, Kind: "proposed", Actor: "lead", Reason: c.Reason,
				Detail: map[string]any{"kind": c.Kind, "steps": len(c.Steps), "est_cost_usd": c.EstCost}}); err != nil {
				return err
			}
		}
		for _, r := range refused {
			if err := logEvent(ctx, tx, ev{RunID: runID, Kind: "refused", Actor: "system", Reason: r.Why,
				Detail: map[string]any{"chain": r.Chain, "seq": r.Seq, "action": r.Action, "target": r.Target}}); err != nil {
				return err
			}
		}
		for i, w := range watch {
			if i >= 10 {
				break
			}
			t, ok := d.Index[strings.TrimSpace(w.Target)]
			why, flagged := Clean(w.Why, 300)
			if !ok || flagged || why == "" {
				continue
			}
			var sid, tid string
			switch t.Kind {
			case TargetAsset:
				sid = t.ID
			case TargetTheme:
				tid = t.ID
			default:
				continue
			}
			if _, err := tx.Exec(ctx, `insert into lead_watch (subject_id, theme_id, run_id, why, trigger)
				values (nullif($1, '')::uuid, nullif($2, '')::uuid, $3, $4, '{}')
				on conflict (coalesce(subject_id::text, ''), coalesce(theme_id::text, '')) where cleared_at is null
				do update set why = excluded.why, run_id = excluded.run_id, last_checked_at = now()`, sid, tid, runID, why); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		NotifyChain(ctx, pool, id)
	}
	return ids, nil
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return b
}

// NotifyChain writes or refreshes the chain's one notification row: needs
// you while it waits for a decision or a review, worth knowing while it
// runs, resolved once it ends.
func NotifyChain(ctx context.Context, pool *pgxpool.Pool, chainID string) {
	var title, status, kind string
	var cost float64
	var n, review int
	var auto bool
	if err := pool.QueryRow(ctx, `select c.title, c.status, c.kind, coalesce(c.est_cost_usd, 0)::float8, c.auto_accepted,
			(select count(*)::int from lead_proposals p where p.chain_id = c.id),
			(select count(*)::int from lead_proposals p where p.chain_id = c.id and p.status = 'waiting_review')
		from lead_chains c where c.id = $1`, chainID).Scan(&title, &status, &kind, &cost, &auto, &n, &review); err != nil {
		return
	}
	key := "lead_chain:" + chainID
	switch status {
	case "done", "denied", "expired", "failed", "cancelled":
		if _, err := notify.Resolve(ctx, pool, key); err != nil {
			log.Printf("lead: resolve %s: %v", key, err)
		}
		return
	}
	sev := notify.NeedsYou
	body := fmt.Sprintf("%d %s, about %s if all accepted. Nothing runs until you accept it.", n, plural(n, "step", "steps"), money(cost))
	switch {
	case review > 0:
		body = "A step's result is ready for your review; the chain waits until you continue or stop it."
	case status == "running" || status == "accepted" || status == "partly_accepted":
		sev = notify.WorthKnowing
		body = "Accepted; its steps run through the queue under your budgets."
		if auto {
			body = "Accepted automatically under the trust you switched on; you can undo it on the Lead page."
		}
	}
	res, err := notify.Notify(ctx, pool, notify.N{Kind: notify.LeadChain, Severity: sev, Title: "The lead proposes: " + title, Body: body,
		Href: "/lead#chain-" + chainID, Entity: "lead_chain", EntityID: chainID, DedupeKey: key, Condition: true,
		Payload: map[string]any{"chain_id": chainID, "status": status, "kind": kind, "steps": n, "est_cost_usd": cost}})
	if err != nil {
		log.Printf("lead: notify %s: %v", chainID, err)
		return
	}
	if res.ID != "" {
		_, _ = pool.Exec(ctx, `update lead_chains set notification_id = $2 where id = $1 and notification_id is distinct from $2::uuid`, chainID, res.ID)
		if review > 0 {
			// a result ready for review asks again, unread
			_, _ = pool.Exec(ctx, `update notifications set read_at = null where id = $1`, res.ID)
		}
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
