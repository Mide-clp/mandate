package api

// Try this step again (11 Oct 2026). The operator's words: "it'd be great to
// have the ability to queue back a step myself from the website in case I
// see a good in it, so everything doesn't end up marked as failed".
//
//	GET  /api/bundles/{id}/retry?step=&role=  what a retry of the deep dive would redo, keep and cost
//	POST /api/bundles/{id}/retry {step, role?} queue it
//	GET  /api/runs/{id}/retry                 the same for one AI session, mapped to its step
//	POST /api/runs/{id}/retry {}              queue the mapped step
//	POST /api/retries/{id}/undo               take a retry back while its job has not started
//
// Each step is the smallest job that redoes only that step:
//
//	synthesis     the final review again, from the stored role reports and evidence: a new job of the
//	              synthesis kind (worker pipeline.resynthesize), one model call
//	failed_roles  the researchers that failed or never ran (and any whose instructions changed since), then
//	              the devil's advocate when it did not finish, then the final review: the deep dive's own
//	              research job queued again; the worker reopens its bundle and reuses every role that finished
//	              (pipeline.run_bundle and db.resumable_bundle, the 9 Oct spend fix)
//	role          one named researcher: the same job as failed_roles, because the reopen runs every role that
//	              did not finish; the answer names each role that runs, so the confirm never undersells it
//	scout         the scout again on a candidate it dropped or stopped on: a new scout job
//	gate          the safety checks again on a candidate they dropped: the candidate goes back to new and
//	              the next discovery pass checks it; code, no AI
//
// Every retry refuses while a job for the same deep dive (or candidate) is
// queued or running, and under the kill switch. The preview carries the
// expected cost (the policy's model now, today's prices, last week's session
// sizes, as the Watchlists research confirm prices a deep dive) and the AI
// state, so the console's confirm says what it costs and whether it waits.
// Queueing writes a row on the tape, keeps what each record looked like
// before (step_retries.prev, for Undo) and moves the bundle and the job out
// of failed to queued with the reason "queued again by you". Every sentence
// is composed here, in plain words; the console formats nothing of its own.
// Nothing here calls an AI service.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/roles"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// The steps a retry can name.
const (
	StepSynthesis   = "synthesis"
	StepFailedRoles = "failed_roles"
	StepRole        = "role"
	StepScout       = "scout"
	StepGate        = "gate"
)

// queuedAgain is the reason a retried bundle and job carry while they wait.
const queuedAgain = "queued again by you"

// researchers are the research roles in the registry's order.
var researchers = []string{"project", "social", "narrative", "onchain"}

var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var (
	errRetryNotFound  = errors.New("not found")
	errRetryKill      = errors.New("The kill switch is on, so nothing new is queued. Resume first.")
	errRetryDuplicate = errors.New("A job for this is already queued or running, so a second one would only pay twice.")
	errRetryTooLate   = errors.New("It has started already, so it cannot be taken back.")
)

// retryBlocked is a step that cannot run, with the plain reason.
type retryBlocked struct{ why string }

func (e retryBlocked) Error() string { return e.why }

// retryBad is a request that names a step or role that does not exist.
type retryBad struct{ why string }

func (e retryBad) Error() string { return e.why }

func (s *Server) retryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bundles/{id}/retry", s.bundleRetryPreview)
	mux.HandleFunc("POST /api/bundles/{id}/retry", s.bundleRetry)
	mux.HandleFunc("GET /api/runs/{id}/retry", s.runRetryPreview)
	mux.HandleFunc("POST /api/runs/{id}/retry", s.runRetry)
	mux.HandleFunc("POST /api/retries/{id}/undo", s.undoRetry)
}

// --- the state a plan is made from ---

type retryRun struct {
	ID, Role, Status, Version, Error string
	Report                           bool
}

type retryBundle struct {
	ID, SubjectID, Subject, JobID, JobKind, JobStatus, Status, Error string
	Market                                                           string // crypto or equity (roles registry), from the subject's kind
	HasReport                                                        bool
	Expected                                                         []string          // research_roles, registry order
	Current                                                          map[string]string // agent version in force per role (agent_defaults)
	Runs                                                             []retryRun        // in start order
}

// roleState is where each role of a deep dive stands. A role is done when a
// run of it finished with a report, stale when that run was made by
// instructions that have changed since (the worker's reopen runs it again),
// skipped when the capability check left it out, failed when it ran and
// never finished, missing when it never ran.
type roleState struct {
	Done, Stale, Failed, Missing, Skipped []string
	Contrarian                            string // done, stale, failed, missing
	Synthesis                             string // done, failed, missing
}

func stateOf(b retryBundle, role string) string {
	var done *retryRun
	ran, skipped := false, false
	for i := range b.Runs {
		r := &b.Runs[i]
		if r.Role != role {
			continue
		}
		switch {
		case r.Status == "done" && r.Report:
			done = r
		case r.Status == "skipped":
			skipped = true
		default:
			ran = true
		}
	}
	switch {
	case done != nil:
		if cur := b.Current[role]; cur != "" && done.Version != "" && done.Version != cur {
			return "stale"
		}
		return "done"
	case skipped:
		return "skipped"
	case ran:
		return "failed"
	}
	return "missing"
}

func rolesOf(b retryBundle) roleState {
	var st roleState
	for _, r := range b.Expected {
		switch stateOf(b, r) {
		case "done":
			st.Done = append(st.Done, r)
		case "stale":
			st.Stale = append(st.Stale, r)
		case "skipped":
			st.Skipped = append(st.Skipped, r)
		case "failed":
			st.Failed = append(st.Failed, r)
		default:
			st.Missing = append(st.Missing, r)
		}
	}
	st.Contrarian = stateOf(b, challengeOf(b))
	if st.Contrarian == "skipped" {
		st.Contrarian = "missing"
	}
	switch {
	case b.HasReport:
		st.Synthesis = "done"
	case stateOf(b, "synthesis") == "missing":
		st.Synthesis = "missing"
	default:
		st.Synthesis = "failed"
	}
	return st
}

// stepPlan is what a retry redoes and what it keeps, and the sessions it pays for.
type stepPlan struct {
	Step  string
	Role  string
	Runs  []string // role keys that run again, the final review last
	Kept  []string // role keys whose work is kept
	Parts []settings.StepPart
}

func has(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// planBundle decides the step for a deep dive and what it redoes. step ""
// picks the natural one: the final review alone when every researcher that
// could run finished, else the researchers that did not. A bad step or role
// is a retryBad; a step that cannot run now is a retryBlocked.
func planBundle(b retryBundle, step, role string) (stepPlan, error) {
	st := rolesOf(b)
	notDone := append(append([]string{}, st.Failed...), st.Missing...)
	contrOK := st.Contrarian == "done" || st.Contrarian == "stale"
	switch b.Status {
	case "running":
		return stepPlan{}, retryBlocked{"It is running now."}
	case "waiting":
		return stepPlan{}, retryBlocked{"It is waiting for an AI service already and runs again when one is back."}
	case "queued":
		return stepPlan{}, retryBlocked{"It is queued again already."}
	}
	partial := len(notDone) > 0 || !contrOK
	if b.Status == "done" && st.Synthesis == "done" && !partial {
		return stepPlan{}, retryBlocked{"It finished with a report, so there is no failed step to run again."}
	}
	if step == "" {
		if len(notDone) == 0 && contrOK && st.Synthesis != "done" {
			step = StepSynthesis
		} else {
			step = StepFailedRoles
		}
	}
	switch step {
	case StepSynthesis:
		if st.Synthesis == "done" {
			return stepPlan{}, retryBlocked{"The final review already wrote a report for it."}
		}
		kept := append(append([]string{}, st.Done...), st.Stale...)
		kept = inOrder(kept, b.Expected)
		if len(kept) == 0 {
			return stepPlan{}, retryBlocked{"No researcher finished, so the final review would have nothing to read. Run the researchers again instead."}
		}
		if contrOK {
			kept = append(kept, challengeOf(b))
		}
		return stepPlan{Step: StepSynthesis, Runs: []string{"synthesis"}, Kept: kept,
			Parts: []settings.StepPart{{Task: "compile", Sessions: 1}}}, nil
	case StepRole:
		known := append(roles.Researchers(b.market()), challengeOf(b))
		if role == "" {
			return stepPlan{}, retryBad{"step role needs a role: " + strings.Join(known, ", ")}
		}
		if !has(known, role) {
			return stepPlan{}, retryBad{"unknown role " + fmt.Sprintf("%q", role) + "; known roles: " + strings.Join(known, ", ")}
		}
		if (role == challengeOf(b) && contrOK) || has(st.Done, role) {
			return stepPlan{}, retryBlocked{capFirst(noun(role)) + " finished, so its work is kept."}
		}
		if has(st.Skipped, role) {
			return stepPlan{}, retryBlocked{capFirst(noun(role)) + " was left out because none of its data covers this chain, so running it again would find nothing."}
		}
		p, err := planFailedRoles(b, st)
		p.Step, p.Role = StepRole, role
		return p, err
	case StepFailedRoles:
		return planFailedRoles(b, st)
	}
	return stepPlan{}, retryBad{"unknown step " + fmt.Sprintf("%q", step) + "; known steps: synthesis, failed_roles, role"}
}

func planFailedRoles(b retryBundle, st roleState) (stepPlan, error) {
	if b.JobID == "" || b.JobKind != "research" {
		return stepPlan{}, retryBlocked{"This deep dive was not started by a research job, so only its final review can run again."}
	}
	run := inOrder(append(append(append([]string{}, st.Failed...), st.Missing...), st.Stale...), b.Expected)
	n := len(run)
	if st.Contrarian != "done" {
		run = append(run, challengeOf(b))
	}
	if len(run) == 0 {
		return stepPlan{}, retryBlocked{"Every researcher finished, so only the final review can run again."}
	}
	kept := inOrder(st.Done, b.Expected)
	if st.Contrarian == "done" {
		kept = append(kept, challengeOf(b))
	}
	parts := []settings.StepPart{}
	if n > 0 {
		parts = append(parts, settings.StepPart{Task: "agent_research", Sessions: n})
	}
	if st.Contrarian != "done" {
		parts = append(parts, settings.StepPart{Task: "contrarian", Sessions: 1})
	}
	parts = append(parts, settings.StepPart{Task: "compile", Sessions: 1})
	return stepPlan{Step: StepFailedRoles, Runs: append(run, "synthesis"), Kept: kept, Parts: parts}, nil
}

// market is the bundle's market, crypto when unknown.
func (b retryBundle) market() string {
	if b.Market == roles.Equity {
		return roles.Equity
	}
	return roles.Crypto
}

// challengeOf is the bundle's devil's advocate role (contrarian_equity for a stock).
func challengeOf(b retryBundle) string { return roles.ChallengeOf(b.market()) }

// expectedFor is the researchers a deep dive should have: the operator's
// choice (research_roles) for a coin, every equity researcher for a stock.
func expectedFor(b retryBundle, chosen []string) []string {
	if b.market() == roles.Equity {
		return roles.Researchers(roles.Equity)
	}
	return chosen
}

func inOrder(xs, order []string) []string {
	out := []string{}
	for _, o := range order {
		if has(xs, o) {
			out = append(out, o)
		}
	}
	for _, x := range xs {
		if !has(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// --- words ---

// noun is a role as a sentence names it.
func noun(role string) string {
	switch role {
	case "project":
		return "the project researcher"
	case "social":
		return "the social media researcher"
	case "narrative":
		return "the market story researcher"
	case "onchain":
		return "the wallet data researcher"
	case "contrarian":
		return "the devil's advocate"
	case "synthesis":
		return "the final review"
	case "scout":
		return "the initial screen"
	case "gate":
		return "the safety checks"
	}
	// a stock's roles, from the roles registry: "the devil's advocate" for contrarian_equity
	if r, ok := roles.Lookup(role); ok {
		return "the " + strings.ToLower(r.Label[:1]) + r.Label[1:]
	}
	return "the " + role
}

func nouns(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, r := range keys {
		out = append(out, noun(r))
	}
	return out
}

// costWords is a figure as the confirm says it: about 5 cents, about $1.20,
// and under half a cent the figure itself, about $0.004 or about $0.0003
// (ledger.EstimateUSD), so a scout's small cost still says how small.
func costWords(usd *decimal.Decimal) string {
	if usd == nil {
		return ""
	}
	v, _ := usd.Float64()
	switch {
	case v < 0.005:
		return "about " + ledger.EstimateUSD(*usd)
	case v < 1:
		c := int(v*100 + 0.5)
		if c == 1 {
			return "about 1 cent"
		}
		return fmt.Sprintf("about %d cents", c)
	}
	return "about $" + usd.StringFixed(2)
}

// costClause is "about 5 cents with DeepSeek V4 Pro", or why there is no figure.
func costClause(q settings.DeepDiveQuote) string {
	with := ""
	if q.Model != "" {
		with = " with " + q.Model
	}
	if c := costWords(q.USD); c != "" {
		if q.Partial {
			return c + with + ", part of it not sized"
		}
		return c + with
	}
	return "the cost is not known yet, as nothing like it ran last week" + strings.Replace(with, " with ", "; it runs with ", 1)
}

// keptClause names the work a retry keeps.
func keptClause(kept []string) string {
	n, contr := 0, false
	for _, k := range kept {
		if roles.IsChallenge(k) {
			contr = true
		} else {
			n++
		}
	}
	switch {
	case n > 0 && contr:
		return "the work of " + plainN(n, "researcher") + " and the devil's advocate is kept"
	case n > 0:
		return "the work of " + plainN(n, "researcher") + " is kept"
	case contr:
		return "the devil's advocate's work is kept"
	}
	return "nothing finished before, so nothing is kept"
}

// stateLines are the sentences after the cost: the AI state and Undo.
func stateLines(q settings.DeepDiveQuote, free bool) []string {
	var out []string
	switch {
	case q.KillSwitch:
		out = append(out, "The kill switch is on, so nothing new is queued. Resume first.")
	case free:
	case q.AllOff:
		out = append(out, "No AI service is on: it waits in the queue until you turn one on, and nothing is spent until then.")
	case q.Waiting:
		out = append(out, "Nothing can run it right now, so it waits in the queue and tries again.")
	}
	if !q.KillSwitch {
		out = append(out, "You can take it back until it starts.")
	}
	return out
}

// retryWhy is why the step stopped: a plain cause, a fix when one is known,
// and the raw error for a disclosure.
type retryWhy struct {
	Cause string `json:"cause"`
	Fix   string `json:"fix,omitempty"`
	Raw   string `json:"raw,omitempty"`
	Code  int    `json:"code,omitempty"`
}

func whyOf(raw string) *retryWhy {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	cause, fix, _, code := plainError(raw)
	if len(raw) > 600 {
		raw = raw[:600]
	}
	return &retryWhy{Cause: cause, Fix: fix, Raw: raw, Code: code}
}

// --- the preview ---

type retryOpen struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

// retryPending is the newest retry on this target: its job, how it is going
// in one sentence, and whether it can still be taken back.
type retryPending struct {
	ID        string    `json:"id"`
	Step      string    `json:"step"`
	JobID     string    `json:"job_id,omitempty"`
	State     string    `json:"state"` // queued, waiting, running, done, failed
	CreatedAt time.Time `json:"created_at"`
	Undoable  bool      `json:"undoable"`
	Progress  string    `json:"progress"`
	Place     string    `json:"place,omitempty"` // "4th in line, about 30 minutes" while it waits its turn
}

type retryPreview struct {
	Target      string                 `json:"target"` // bundle, run
	ID          string                 `json:"id"`
	BundleID    string                 `json:"bundle_id,omitempty"`
	CandidateID string                 `json:"candidate_id,omitempty"`
	SubjectID   string                 `json:"subject_id,omitempty"`
	Subject     string                 `json:"subject"`
	Step        string                 `json:"step,omitempty"`
	Role        string                 `json:"role,omitempty"`
	RunsAgain   []string               `json:"runs_again"`
	Kept        []string               `json:"kept"`
	Retryable   bool                   `json:"retryable"`
	Blocked     string                 `json:"blocked,omitempty"`
	Why         *retryWhy              `json:"why"`
	Title       string                 `json:"title,omitempty"`
	Sentence    string                 `json:"sentence,omitempty"`
	Hint        string                 `json:"hint,omitempty"` // what the button does, without the cost, for beside it
	Lines       []string               `json:"lines"`
	Confirm     string                 `json:"confirm,omitempty"`
	Free        bool                   `json:"free"`
	Open        *retryOpen             `json:"open"`
	Pending     *retryPending          `json:"pending"`
	Cost        settings.DeepDiveQuote `json:"cost"`
	plan        stepPlan
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadBundle(ctx context.Context, q querier, id string) (retryBundle, error) {
	b := retryBundle{ID: id, Current: map[string]string{}}
	var kind string
	err := q.QueryRow(ctx, `select coalesce(b.subject_id::text, ''), coalesce(s.name, s.symbol, s.identifier, ''), coalesce(b.job_id::text, ''),
		coalesce(j.kind, ''), coalesce(j.status, ''), b.status, coalesce(b.error, ''),
		exists (select 1 from reports p where p.bundle_id = b.id), coalesce(s.kind, '')
		from run_bundles b left join subjects s on s.id = b.subject_id left join jobs j on j.id = b.job_id where b.id = $1`, id).
		Scan(&b.SubjectID, &b.Subject, &b.JobID, &b.JobKind, &b.JobStatus, &b.Status, &b.Error, &b.HasReport, &kind)
	b.Market = roles.MarketOf(kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, errRetryNotFound
	}
	if err != nil {
		return b, err
	}
	rows, err := q.Query(ctx, `select id::text, coalesce(role, ''), status, coalesce(agent_version, ''), coalesce(error, ''), report is not null
		from runs where bundle_id = $1 order by started_at, id`, id)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var r retryRun
		if err := rows.Scan(&r.ID, &r.Role, &r.Status, &r.Version, &r.Error, &r.Report); err != nil {
			rows.Close()
			return b, err
		}
		b.Runs = append(b.Runs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}
	vrows, err := q.Query(ctx, `select name, agent_version from agent_defaults`)
	if err == nil {
		for vrows.Next() {
			var n, v string
			if vrows.Scan(&n, &v) == nil {
				b.Current[n] = v
			}
		}
		vrows.Close()
	}
	return b, nil
}

// expectedRoles is the operator's researchers (research_roles), in registry order; four when unset.
func (s *Server) expectedRoles(ctx context.Context) []string {
	chosen := knobs.Strings(ctx, s.pool, "research_roles")
	if len(chosen) == 0 {
		return append([]string{}, researchers...)
	}
	out := inOrder(chosen, researchers)
	if len(out) == 0 {
		return append([]string{}, researchers...)
	}
	return out
}

// openForBundle is the job already queued or running for the deep dive: its
// own job, or a final review queued for it.
func openForBundle(ctx context.Context, q querier, bundleID, jobID string) (*retryOpen, error) {
	var o retryOpen
	err := q.QueryRow(ctx, `select id::text, kind, status, created_at, started_at from jobs
		where status in ('queued', 'running') and (id = nullif($2, '')::uuid or (kind = 'synthesis' and subject->>'bundle_id' = $1))
		order by created_at limit 1`, bundleID, jobID).Scan(&o.ID, &o.Kind, &o.Status, &o.CreatedAt, &o.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func hhmm(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }

// pendingFor is the newest retry on a bundle or candidate that was not taken back, with how it is going.
func (s *Server) pendingFor(ctx context.Context, col, id string) *retryPending {
	var p retryPending
	var jobStatus, jobErr, cand string
	var started *time.Time
	err := s.pool.QueryRow(ctx, `select r.id::text, r.step, coalesce(r.job_id::text, ''), r.created_at, coalesce(j.status, ''), coalesce(j.error, ''),
		j.started_at, coalesce(c.status, '')
		from step_retries r left join jobs j on j.id = r.job_id left join candidates c on c.id = r.candidate_id
		where r.`+col+` = $1 and r.undone_at is null order by r.created_at desc limit 1`, id).
		Scan(&p.ID, &p.Step, &p.JobID, &p.CreatedAt, &jobStatus, &jobErr, &started, &cand)
	if err != nil {
		return nil
	}
	at := hhmm(p.CreatedAt)
	if p.Step == StepGate {
		switch cand {
		case "new", "gating":
			p.State, p.Undoable = "queued", cand == "new"
			p.Progress = "Queued again by you at " + at + ". It waits for the next safety check."
		case "dropped":
			p.State, p.Progress = "failed", "The safety checks you queued at "+at+" dropped it again."
		default:
			p.State, p.Progress = "done", "The safety checks you queued at "+at+" passed it."
		}
		return &p
	}
	switch jobStatus {
	case "queued":
		p.State, p.Undoable = "queued", started == nil
		p.Progress = "Queued again by you at " + at + ". It waits its turn."
		spot := s.spotFor(ctx, p.JobID)
		if spot != nil {
			p.Place = spot.Words
		}
		switch {
		case settings.AllOff(ctx, s.pool) || (spot != nil && spot.State == "waiting") || (spot == nil && strings.HasPrefix(jobErr, "waiting:")):
			p.State = "waiting"
			p.Progress = "Queued again by you at " + at + ". It waits for an AI service."
		case spot != nil && spot.State == "next":
			// its place in the line, so "no update yet" has an answer
			p.Progress = "Queued again by you at " + at + ". " + spot.Words + "."
		}
		if s.killState(ctx) {
			p.State = "waiting"
			p.Progress = "Queued again by you at " + at + ". It waits until you resume."
		}
	case "running":
		p.State, p.Progress = "running", "Running again now; you queued it at "+at+"."
	case "done":
		p.State, p.Progress = "done", "The step you queued again at "+at+" finished."
	case "failed":
		p.State, p.Progress = "failed", "The step you queued again at "+at+" stopped too."
	default:
		return nil
	}
	return &p
}

// bundlePreview builds the preview of a deep dive retry. runID and the
// target name it when the retry is asked from one AI session.
func (s *Server) bundlePreview(ctx context.Context, bundleID, step, role string) (*retryPreview, error) {
	b, err := loadBundle(ctx, s.pool, bundleID)
	if err != nil {
		return nil, err
	}
	b.Expected = expectedFor(b, s.expectedRoles(ctx))
	p := &retryPreview{Target: "bundle", ID: bundleID, BundleID: bundleID, SubjectID: b.SubjectID, Subject: b.Subject,
		RunsAgain: []string{}, Kept: []string{}, Lines: []string{}}
	if p.Subject == "" {
		p.Subject = "this coin"
	}
	if p.Open, err = openForBundle(ctx, s.pool, bundleID, b.JobID); err != nil {
		return nil, err
	}
	p.Pending = s.pendingFor(ctx, "bundle_id", bundleID)
	plan, perr := planBundle(b, step, role)
	var bad retryBad
	if errors.As(perr, &bad) {
		return nil, perr
	}
	p.Why = bundleWhy(b, plan)
	if perr != nil {
		p.Blocked = perr.Error()
		if p.Open != nil {
			p.Blocked = openWords(p.Open)
		}
		p.Cost, _ = settings.StepCost(ctx, s.pool, nil)
		return p, nil
	}
	p.plan = plan
	p.Step, p.Role, p.RunsAgain, p.Kept = plan.Step, plan.Role, plan.Runs, plan.Kept
	if p.Cost, err = settings.StepCost(ctx, s.pool, plan.Parts); err != nil {
		return nil, err
	}
	what := andList(nouns(plan.Runs))
	p.Hint = "Runs " + what + " again; " + keptClause(plan.Kept) + "."
	if plan.Step == StepSynthesis {
		p.Title = "Run the final review again for " + p.Subject + "?"
		p.Sentence = "Run the final review again for " + p.Subject + ": " + costClause(p.Cost) + "; " + keptClause(plan.Kept) + "."
	} else {
		p.Title = "Run " + what + " again for " + p.Subject + "?"
		p.Sentence = "Run " + what + " again for " + p.Subject + ": " + costClause(p.Cost) + "; " + keptClause(plan.Kept) + "."
		if plan.Step == StepRole && len(plan.Runs) > 2 {
			p.Lines = append(p.Lines, "The other roles that did not finish run too, because a deep dive reopens all of them at once.")
		}
		if cap := costWords(p.Cost.CapUSD); cap != "" {
			p.Lines = append(p.Lines, "Your per deep dive cap is "+strings.TrimPrefix(cap, "about ")+", so it stops there whatever happens.")
		}
	}
	p.Lines = append(p.Lines, stateLines(p.Cost, false)...)
	p.Confirm = "Run it again"
	p.Retryable = true
	switch {
	case p.Cost.KillSwitch:
		p.Retryable, p.Blocked = false, errRetryKill.Error()
	case p.Open != nil:
		p.Retryable, p.Blocked = false, openWords(p.Open)
	}
	return p, nil
}

func openWords(o *retryOpen) string {
	if o.Status == "running" {
		return "A job for it is running now, so a second one would only pay twice."
	}
	return "A job for it has waited in the queue since " + hhmm(o.CreatedAt) + ", so a second one would only pay twice."
}

// bundleWhy is why the deep dive stopped: the final review's own error when
// that is the step, else the bundle's, else the newest failed session's.
func bundleWhy(b retryBundle, plan stepPlan) *retryWhy {
	var lastFailed, lastSynth string
	for _, r := range b.Runs {
		if r.Status == "failed" && r.Error != "" {
			lastFailed = r.Error
			if r.Role == "synthesis" {
				lastSynth = r.Error
			}
		}
	}
	if plan.Step == StepSynthesis && lastSynth != "" {
		return whyOf(lastSynth)
	}
	if b.Error != "" && !strings.HasPrefix(b.Error, queuedAgain) {
		return whyOf(b.Error)
	}
	if lastFailed != "" {
		return whyOf(lastFailed)
	}
	return nil
}

// --- runs: which step a session maps to ---

type retryRunTarget struct {
	ID, Status, Role, BundleID, Model, Error, JobKind, CandidateID, GateCandidate string
}

func (s *Server) loadRunTarget(ctx context.Context, id string) (retryRunTarget, error) {
	var t retryRunTarget
	err := s.pool.QueryRow(ctx, `select r.id::text, r.status, coalesce(r.role, ''), coalesce(r.bundle_id::text, ''), coalesce(r.model, ''),
		coalesce(r.error, ''), coalesce(j.kind, ''), coalesce(j.subject->>'candidate_id', ''),
		coalesce((select c.id::text from candidates c where c.gate_run_id = r.id limit 1), '')
		from runs r left join jobs j on j.id = r.job_id where r.id = $1`, id).
		Scan(&t.ID, &t.Status, &t.Role, &t.BundleID, &t.Model, &t.Error, &t.JobKind, &t.CandidateID, &t.GateCandidate)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, errRetryNotFound
	}
	return t, err
}

// runStep maps one AI session to the step that redoes it: a final review to
// synthesis, a researcher or the devil's advocate to that role (the deep
// dive reopen), a scout session to the scout, a safety check run to the gate.
func runStep(t retryRunTarget) (step, role string, ok bool) {
	switch {
	case t.BundleID != "" && t.Role == "synthesis":
		return StepSynthesis, "", true
	case t.BundleID != "" && t.Role != "":
		return StepRole, t.Role, true
	case t.JobKind == "scout" && t.CandidateID != "":
		return StepScout, "", true
	case t.GateCandidate != "" || t.Model == "code:gate":
		return StepGate, "", true
	}
	return "", "", false
}

func (s *Server) runPreview(ctx context.Context, runID string) (*retryPreview, error) {
	t, err := s.loadRunTarget(ctx, runID)
	if err != nil {
		return nil, err
	}
	step, role, ok := runStep(t)
	if !ok {
		p := &retryPreview{Target: "run", ID: runID, RunsAgain: []string{}, Kept: []string{}, Lines: []string{}, Why: whyOf(t.Error),
			Blocked: "This kind of session cannot be queued again from here."}
		p.Cost, _ = settings.StepCost(ctx, s.pool, nil)
		return p, nil
	}
	var p *retryPreview
	switch step {
	case StepScout, StepGate:
		cid := t.CandidateID
		if step == StepGate && t.GateCandidate != "" {
			cid = t.GateCandidate
		}
		p, err = s.candidatePreview(ctx, cid, step, t)
	default:
		p, err = s.bundlePreview(ctx, t.BundleID, step, role)
		if err != nil {
			break
		}
		if (t.Status == "done" || t.Status == "skipped") && step == StepRole && p.Retryable {
			// a finished session of a deep dive that stopped later: its own work is kept
			p.Retryable, p.Blocked = false, "This session finished, so its work is kept."
		}
		// asked from one session, that session's own error is the most exact why
		if t.Status != "done" && t.Error != "" {
			p.Why = whyOf(t.Error)
		}
	}
	if err != nil {
		return nil, err
	}
	p.Target, p.ID = "run", runID
	return p, nil
}

// --- candidates: the scout and the safety checks ---

type retryCandidate struct {
	ID, SubjectID, Name, Status, Kind, Chain, Identifier string
	GatePassed                                           *bool
	HasScout                                             bool
}

func loadCandidate(ctx context.Context, q querier, id string, lock bool) (retryCandidate, error) {
	var c retryCandidate
	sql := `select id::text, coalesce(subject_id::text, ''), coalesce(name, symbol, identifier, ''), status, coalesce(kind, ''), coalesce(chain, ''),
		coalesce(identifier, ''), gate_passed, scout is not null from candidates where id = $1`
	if lock {
		sql += ` for update`
	}
	err := q.QueryRow(ctx, sql, id).Scan(&c.ID, &c.SubjectID, &c.Name, &c.Status, &c.Kind, &c.Chain, &c.Identifier, &c.GatePassed, &c.HasScout)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errRetryNotFound
	}
	return c, err
}

func openScout(ctx context.Context, q querier, candidateID string) (*retryOpen, error) {
	var o retryOpen
	err := q.QueryRow(ctx, `select id::text, kind, status, created_at, started_at from jobs
		where kind = 'scout' and status in ('queued', 'running') and subject->>'candidate_id' = $1 order by created_at limit 1`, candidateID).
		Scan(&o.ID, &o.Kind, &o.Status, &o.CreatedAt, &o.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// candidateBlocked says why the scout or the safety checks cannot run again on the candidate now, or "".
func candidateBlocked(c retryCandidate, step string) string {
	switch step {
	case StepScout:
		switch c.Status {
		case "gated", "dropped":
			if c.Status == "dropped" && c.GatePassed != nil && !*c.GatePassed {
				return "The safety checks dropped it, not the initial screen. Run the safety checks again instead."
			}
			return ""
		case "new", "gating":
			return "It is waiting for the safety checks, and the initial screen follows them."
		case "picked", "promoted":
			return "The initial screen picked it already, so it went on to research."
		case "scouted":
			return "The initial screen rated it already and it stays on watch."
		}
		return "The initial screen cannot look at it again from where it is now."
	case StepGate:
		switch {
		case c.Status == "new" || c.Status == "gating":
			return "It is waiting for the safety checks already."
		case c.Status != "dropped":
			return "It passed the safety checks."
		case c.GatePassed != nil && *c.GatePassed:
			return "It passed the safety checks; the initial screen dropped it. Screen it again instead."
		}
	}
	return ""
}

func (s *Server) candidatePreview(ctx context.Context, candidateID, step string, t retryRunTarget) (*retryPreview, error) {
	c, err := loadCandidate(ctx, s.pool, candidateID, false)
	if err != nil {
		return nil, err
	}
	name := c.Name
	if name == "" {
		name = "this coin"
	}
	p := &retryPreview{Target: "run", ID: t.ID, CandidateID: c.ID, SubjectID: c.SubjectID, Subject: name, Step: step,
		RunsAgain: []string{step}, Kept: []string{}, Lines: []string{}, Why: whyOf(t.Error), Free: step == StepGate}
	if p.Why == nil && c.Status == "dropped" {
		if step == StepScout {
			p.Why = &retryWhy{Cause: "The initial screen dropped it"}
		} else {
			p.Why = &retryWhy{Cause: "The safety checks dropped it"}
		}
	}
	p.Pending = s.pendingFor(ctx, "candidate_id", c.ID)
	if step == StepScout {
		if p.Open, err = openScout(ctx, s.pool, c.ID); err != nil {
			return nil, err
		}
		if p.Cost, err = settings.StepCost(ctx, s.pool, []settings.StepPart{{Task: "classify", Sessions: 1}}); err != nil {
			return nil, err
		}
		p.Title = "Screen " + name + " again?"
		p.Sentence = "Screen " + name + " again: " + costClause(p.Cost) + "; its last screen rating stays on record until the new one lands."
		p.Hint = "Runs the initial screen again; its last screen rating stays on record until the new one lands."
	} else {
		if p.Cost, err = settings.StepCost(ctx, s.pool, nil); err != nil {
			return nil, err
		}
		p.Title = "Run the safety checks on " + name + " again?"
		p.Sentence = "Run the safety checks on " + name + " again: no AI cost, the checks are code; the next discovery pass picks it up."
		p.Hint = "Runs the safety checks again; no AI cost."
	}
	p.Lines = stateLines(p.Cost, step == StepGate)
	p.Confirm = "Run it again"
	if step == StepScout {
		p.Confirm = "Ask again"
	}
	p.Retryable = true
	switch {
	case p.Cost.KillSwitch:
		p.Blocked = errRetryKill.Error()
	case p.Open != nil:
		p.Blocked = openWords(p.Open)
	case candidateBlocked(c, step) != "":
		p.Blocked = candidateBlocked(c, step)
	case step == StepScout && t.Status != "failed" && t.Status != "cancelled" && c.Status != "dropped":
		p.Blocked = "This session finished; there is nothing to run again."
	}
	if p.Blocked != "" {
		p.Retryable = false
	}
	return p, nil
}

// --- queueing ---

type retryResult struct {
	Retry struct {
		ID        string    `json:"id"`
		Step      string    `json:"step"`
		JobID     string    `json:"job_id,omitempty"`
		NewJob    bool      `json:"new_job"`
		CreatedAt time.Time `json:"created_at"`
	} `json:"retry"`
	Waiting bool          `json:"waiting"`
	Message string        `json:"message"`
	Preview *retryPreview `json:"preview"`
}

// queueBundle queues a deep dive step under a lock on the bundle row, so two
// presses cannot both queue it.
func (s *Server) queueBundle(ctx context.Context, bundleID, step, role, runID string) (*retryResult, *retryOpen, error) {
	if s.killState(ctx) {
		return nil, nil, errRetryKill
	}
	expected := s.expectedRoles(ctx)
	var res retryResult
	var plan stepPlan
	var subject, subjectID string
	var open *retryOpen
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select 1 from run_bundles where id = $1 for update`, bundleID); err != nil {
			return err
		}
		b, err := loadBundle(ctx, tx, bundleID)
		if err != nil {
			return err
		}
		b.Expected = expectedFor(b, expected)
		subject, subjectID = b.Subject, b.SubjectID
		if open, err = openForBundle(ctx, tx, bundleID, b.JobID); err != nil {
			return err
		}
		if open != nil {
			return errRetryDuplicate
		}
		if plan, err = planBundle(b, step, role); err != nil {
			return err
		}
		var prev map[string]any
		if err := tx.QueryRow(ctx, `select jsonb_build_object('bundle', jsonb_build_object('status', status, 'error', error, 'finished_at', finished_at))
			from run_bundles where id = $1`, bundleID).Scan(&prev); err != nil {
			return err
		}
		what := andList(nouns(plan.Runs))
		reason := queuedAgain + ": " + what
		var jobID string
		newJob := plan.Step == StepSynthesis
		if newJob {
			if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by)
				select 'synthesis', jsonb_build_object('bundle_id', b.id::text, 'name', s.name, 'kind', s.kind, 'chain', s.chain,
				       'identifier', s.identifier, 'trigger', 'retry'), $2::int, b.subject_id, 'you'
				from run_bundles b left join subjects s on s.id = b.subject_id where b.id = $1 returning id::text`, bundleID, queue.PriorityYou).Scan(&jobID); err != nil {
				return err
			}
		} else {
			jobID = b.JobID
			var job map[string]any
			if err := tx.QueryRow(ctx, `select jsonb_build_object('status', status, 'error', error, 'started_at', started_at, 'finished_at', finished_at,
				'worker', worker, 'attempts', attempts, 'deferrals', deferrals, 'not_before', not_before, 'parked_at', parked_at, 'run_id', run_id,
				'priority', priority, 'queued_by', queued_by)
				from jobs where id = $1 for update`, jobID).Scan(&job); err != nil {
				return err
			}
			prev["job"] = job
			// queued again by the operator: it joins the operator's lane
			if _, err := tx.Exec(ctx, `update jobs set status = 'queued', error = $2, started_at = null, finished_at = null, worker = null,
				attempts = 0, deferrals = 0, not_before = null, parked_at = null, priority = $3, queued_by = 'you' where id = $1`,
				jobID, reason, queue.PriorityYou); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update run_bundles set status = 'queued', error = $2, finished_at = null where id = $1`, bundleID, reason); err != nil {
			return err
		}
		prevJSON, _ := json.Marshal(prev)
		var est any
		if q, qerr := settings.StepCost(ctx, s.pool, plan.Parts); qerr == nil && q.USD != nil {
			est = q.USD.String()
		}
		return tx.QueryRow(ctx, `insert into step_retries (step, role, bundle_id, run_id, subject_id, job_id, new_job, prev, expected_usd)
			values ($1, nullif($2, ''), $3, nullif($4, '')::uuid, nullif($5, '')::uuid, $6, $7, $8, $9::numeric) returning id::text, created_at`,
			storedStep(plan.Step), plan.Role, bundleID, runID, subjectID, jobID, newJob, prevJSON, est).
			Scan(&res.Retry.ID, &res.Retry.CreatedAt)
	})
	if err != nil {
		return nil, open, err
	}
	p, perr := s.bundlePreview(ctx, bundleID, "", "")
	if perr != nil {
		return nil, nil, perr
	}
	res.Retry.Step, res.Retry.NewJob = plan.Step, plan.Step == StepSynthesis
	if p.Pending != nil {
		res.Retry.JobID = p.Pending.JobID
	}
	q, _ := settings.StepCost(ctx, s.pool, plan.Parts)
	what := andList(nouns(plan.Runs))
	s.finishQueue(ctx, &res, p, q, "bundle", bundleID, subject, subjectID, plan.Step, what)
	return &res, nil, nil
}

// storedStep is the step as step_retries keeps it: one role is the failed roles job.
func storedStep(step string) string {
	if step == StepRole {
		return StepFailedRoles
	}
	return step
}

func (s *Server) finishQueue(ctx context.Context, res *retryResult, p *retryPreview, q settings.DeepDiveQuote, entity, entityID, subject, subjectID, step, what string) {
	if subject == "" {
		subject = "this coin"
	}
	res.Preview = p
	res.Waiting = q.AllOff || q.Waiting
	verb := "Queued " + what + " again for " + subject + "."
	switch {
	case step == StepGate:
		res.Message = verb + " The next discovery pass checks it."
		res.Waiting = false
	case res.Waiting:
		res.Message = verb + " It waits in the queue until an AI service can run it."
	default:
		res.Message = verb + " This page shows how it goes."
	}
	expected := ""
	if step != StepGate {
		expected = costClause(q)
	} else {
		expected = "no AI cost"
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, events.Retried, "retry.queued", entity, entityID, map[string]any{
		"step": step, "what": what, "subject": subject, "subject_id": subjectID, "job_id": res.Retry.JobID,
		"retry_id": res.Retry.ID, "expected": expected, "bundle_id": p.BundleID, "candidate_id": p.CandidateID})
}

// queueCandidate queues the scout or the safety checks again on a candidate.
func (s *Server) queueCandidate(ctx context.Context, candidateID, step, runID string) (*retryResult, *retryOpen, error) {
	if s.killState(ctx) {
		return nil, nil, errRetryKill
	}
	var res retryResult
	var c retryCandidate
	var open *retryOpen
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if c, err = loadCandidate(ctx, tx, candidateID, true); err != nil {
			return err
		}
		if step == StepScout {
			if open, err = openScout(ctx, tx, c.ID); err != nil {
				return err
			}
			if open != nil {
				return errRetryDuplicate
			}
		}
		if why := candidateBlocked(c, step); why != "" {
			if step == StepGate && (c.Status == "new" || c.Status == "gating") {
				return errRetryDuplicate
			}
			return retryBlocked{why}
		}
		var prev map[string]any
		if err := tx.QueryRow(ctx, `select jsonb_build_object('candidate', jsonb_build_object('status', status, 'drop_reason', drop_reason,
			'dropped_at', dropped_at, 'gate_attempts', gate_attempts, 'gate_retry_at', gate_retry_at)) from candidates where id = $1`, c.ID).Scan(&prev); err != nil {
			return err
		}
		var jobID *string
		if step == StepScout {
			var id string
			if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by)
				select 'scout', jsonb_build_object('candidate_id', c.id::text, 'kind', c.kind, 'chain', c.chain, 'identifier', c.identifier,
				       'name', c.name, 'trigger', 'retry'), $2::int, c.subject_id, 'you'
				from candidates c where c.id = $1 returning id::text`, c.ID, queue.PriorityYou).Scan(&id); err != nil {
				return err
			}
			jobID = &id
			if _, err := tx.Exec(ctx, `update candidates set status = 'gated', drop_reason = null, dropped_at = null where id = $1`, c.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `update candidates set status = 'new', gate_attempts = 0, gate_retry_at = null, drop_reason = null,
				dropped_at = null where id = $1`, c.ID); err != nil {
				return err
			}
		}
		prevJSON, _ := json.Marshal(prev)
		var est any
		if step == StepScout {
			if q, qerr := settings.StepCost(ctx, s.pool, []settings.StepPart{{Task: "classify", Sessions: 1}}); qerr == nil && q.USD != nil {
				est = q.USD.String()
			}
		}
		if err := tx.QueryRow(ctx, `insert into step_retries (step, candidate_id, run_id, subject_id, job_id, new_job, prev, expected_usd)
			values ($1, $2, nullif($3, '')::uuid, nullif($4, '')::uuid, $5, $6, $7, $8::numeric) returning id::text, created_at`,
			step, c.ID, runID, c.SubjectID, jobID, jobID != nil, prevJSON, est).Scan(&res.Retry.ID, &res.Retry.CreatedAt); err != nil {
			return err
		}
		if jobID != nil {
			res.Retry.JobID = *jobID
		}
		return nil
	})
	if err != nil {
		return nil, open, err
	}
	res.Retry.Step, res.Retry.NewJob = step, step == StepScout
	t, _ := s.loadRunTarget(ctx, runID)
	p, perr := s.candidatePreview(ctx, candidateID, step, t)
	if perr != nil {
		return nil, nil, perr
	}
	var q settings.DeepDiveQuote
	if step == StepScout {
		q, _ = settings.StepCost(ctx, s.pool, []settings.StepPart{{Task: "classify", Sessions: 1}})
	}
	s.finishQueue(ctx, &res, p, q, "candidate", c.ID, c.Name, c.SubjectID, step, noun(step))
	return &res, nil, nil
}

// --- Undo ---

// undoStep takes a retry back while its job has not started: a new job is
// cancelled, a queued again job and its bundle get back what they had, a
// candidate goes back where it was.
func (s *Server) undoStep(ctx context.Context, id string) (map[string]any, error) {
	var step, bundleID, candidateID, jobID, subject string
	var newJob bool
	var prev []byte
	var created time.Time
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var undone *time.Time
		err := tx.QueryRow(ctx, `select step, coalesce(bundle_id::text, ''), coalesce(candidate_id::text, ''), coalesce(job_id::text, ''), new_job, prev,
			created_at, undone_at from step_retries where id = $1 for update`, id).
			Scan(&step, &bundleID, &candidateID, &jobID, &newJob, &prev, &created, &undone)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRetryNotFound
		}
		if err != nil {
			return err
		}
		if undone != nil {
			return retryBlocked{"It was taken back already."}
		}
		var tag interface{ RowsAffected() int64 }
		switch {
		case step == StepGate:
			tag, err = tx.Exec(ctx, `update candidates set status = $2::jsonb->'candidate'->>'status', drop_reason = $2::jsonb->'candidate'->>'drop_reason',
				dropped_at = ($2::jsonb->'candidate'->>'dropped_at')::timestamptz, gate_attempts = coalesce(($2::jsonb->'candidate'->>'gate_attempts')::int, 0),
				gate_retry_at = ($2::jsonb->'candidate'->>'gate_retry_at')::timestamptz
				where id = $1 and status = 'new'`, candidateID, prev)
		case newJob:
			tag, err = tx.Exec(ctx, `update jobs set status = 'cancelled', finished_at = now(), error = 'taken back by you before it started'
				where id = $1 and status = 'queued' and started_at is null`, jobID)
		default:
			tag, err = tx.Exec(ctx, `update jobs set status = $2::jsonb->'job'->>'status', error = $2::jsonb->'job'->>'error',
				started_at = ($2::jsonb->'job'->>'started_at')::timestamptz, finished_at = ($2::jsonb->'job'->>'finished_at')::timestamptz,
				worker = $2::jsonb->'job'->>'worker', attempts = coalesce(($2::jsonb->'job'->>'attempts')::int, 0),
				deferrals = coalesce(($2::jsonb->'job'->>'deferrals')::int, 0), not_before = ($2::jsonb->'job'->>'not_before')::timestamptz,
				parked_at = ($2::jsonb->'job'->>'parked_at')::timestamptz, run_id = ($2::jsonb->'job'->>'run_id')::uuid,
				priority = coalesce(($2::jsonb->'job'->>'priority')::int, priority), queued_by = $2::jsonb->'job'->>'queued_by'
				where id = $1 and status = 'queued' and started_at is null`, jobID, prev)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errRetryTooLate
		}
		if bundleID != "" {
			if _, err := tx.Exec(ctx, `update run_bundles set status = $2::jsonb->'bundle'->>'status', error = $2::jsonb->'bundle'->>'error',
				finished_at = ($2::jsonb->'bundle'->>'finished_at')::timestamptz where id = $1 and status = 'queued'`, bundleID, prev); err != nil {
				return err
			}
			_ = tx.QueryRow(ctx, `select coalesce(s.name, s.identifier, '') from run_bundles b join subjects s on s.id = b.subject_id where b.id = $1`, bundleID).Scan(&subject)
		}
		if step == StepScout {
			if _, err := tx.Exec(ctx, `update candidates set status = $2::jsonb->'candidate'->>'status', drop_reason = $2::jsonb->'candidate'->>'drop_reason',
				dropped_at = ($2::jsonb->'candidate'->>'dropped_at')::timestamptz where id = $1 and status = 'gated'`, candidateID, prev); err != nil {
				return err
			}
		}
		if candidateID != "" {
			_ = tx.QueryRow(ctx, `select coalesce(name, symbol, identifier, '') from candidates where id = $1`, candidateID).Scan(&subject)
		}
		_, err = tx.Exec(ctx, `update step_retries set undone_at = now() where id = $1`, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if subject == "" {
		subject = "this coin"
	}
	what := noun(step)
	if step == StepFailedRoles {
		what = "the researchers"
	}
	entity, entityID := "job", jobID
	if jobID == "" {
		entity, entityID = "candidate", candidateID
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, events.Cancelled, "retry.undone", entity, entityID, map[string]any{
		"subject": subject, "job_id": jobID, "retry_id": id, "step": step, "reason": "taken back by you before it started",
		"queued_min": int(time.Since(created).Minutes())})
	return map[string]any{"id": id, "undone": true, "message": "Taken back. " + capFirst(what) + " for " + subject + " will not run again."}, nil
}

// --- handlers ---

func (s *Server) bundleRetryPreview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	p, err := s.bundlePreview(r.Context(), id, r.URL.Query().Get("step"), r.URL.Query().Get("role"))
	if err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) runRetryPreview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	p, err := s.runPreview(r.Context(), id)
	if err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type retryBody struct {
	Step string `json:"step"`
	Role string `json:"role"`
}

func readRetryBody(r *http.Request) (retryBody, error) {
	var in retryBody
	if r.ContentLength == 0 {
		return in, nil
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return in, retryBad{"body must be {step?: synthesis | failed_roles | role, role?: string}"}
	}
	return in, nil
}

func (s *Server) bundleRetry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	in, err := readRetryBody(r)
	if err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	if in.Step != "" && in.Step != StepSynthesis && in.Step != StepFailedRoles && in.Step != StepRole {
		writeRetryErr(w, retryBad{"unknown step " + fmt.Sprintf("%q", in.Step) + "; known steps: synthesis, failed_roles, role"}, nil)
		return
	}
	res, open, err := s.queueBundle(r.Context(), id, in.Step, in.Role, "")
	if err != nil {
		writeRetryErr(w, err, open)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

func (s *Server) runRetry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if _, err := readRetryBody(r); err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	t, err := s.loadRunTarget(ctx, id)
	if err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	step, role, ok := runStep(t)
	if !ok {
		writeRetryErr(w, retryBlocked{"This kind of session cannot be queued again from here."}, nil)
		return
	}
	var res *retryResult
	var open *retryOpen
	switch step {
	case StepScout:
		res, open, err = s.queueCandidate(ctx, t.CandidateID, step, id)
	case StepGate:
		cid := t.GateCandidate
		if cid == "" {
			cid = t.CandidateID
		}
		res, open, err = s.queueCandidate(ctx, cid, step, id)
	default:
		if step == StepRole && (t.Status == "done" || t.Status == "skipped") {
			writeRetryErr(w, retryBlocked{"This session finished, so its work is kept."}, nil)
			return
		}
		res, open, err = s.queueBundle(ctx, t.BundleID, step, role, id)
	}
	if err != nil {
		writeRetryErr(w, err, open)
		return
	}
	res.Preview.Target, res.Preview.ID = "run", id
	writeJSON(w, http.StatusAccepted, res)
}

func (s *Server) undoRetry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	out, err := s.undoStep(r.Context(), id)
	if err != nil {
		writeRetryErr(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// writeRetryErr answers an error in plain words: 404 for a target that does
// not exist, 400 for a bad step, 409 for a step that cannot run now (a job
// already open, the kill switch, nothing to run, too late to take back).
func writeRetryErr(w http.ResponseWriter, err error, open *retryOpen) {
	var bad retryBad
	var blocked retryBlocked
	switch {
	case errors.Is(err, errRetryNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.As(err, &bad):
		writeErr(w, http.StatusBadRequest, bad.why)
	case errors.Is(err, errRetryDuplicate):
		body := map[string]any{"error": err.Error(), "reason": "duplicate"}
		if open != nil {
			body["error"] = openWords(open)
			body["open"] = open
		}
		writeJSON(w, http.StatusConflict, body)
	case errors.Is(err, errRetryKill):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "reason": "kill_switch"})
	case errors.Is(err, errRetryTooLate):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "reason": "started"})
	case errors.As(err, &blocked):
		writeJSON(w, http.StatusConflict, map[string]any{"error": blocked.why, "reason": "blocked"})
	default:
		writeDBErr(w, err)
	}
}
