// Package asks is Ask Mandate (migration 0062, 6 Nov 2026): a question
// the operator types on an asset's page, optionally against a second asset
// and with fresh web research, answered by one asset_ask job
// (worker/worker/asks.py) into a structured answer. The core validates and
// queues the question, quotes its cost before anything runs, reads the
// answers back, and records the operator's Accept or Deny on what an answer
// proposes.
//
// Nothing an answer proposes runs. Accepting a proposal records the
// decision and names where the operator acts (the watchlist, the book, the
// thesis); Mandate never buys, sells, closes or writes a condition on
// its own. Why not the lead's chains (package lead): a lead step belongs to
// a lead run and its daily reading, its allowlist has no thesis condition,
// and accepting one queues work through the workflow engine. An answer's
// proposals are advice on one asset, so a lighter record that only ever
// records the decision is the safer fit.
package asks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// JobKind is the worker job that answers one question.
const JobKind = "asset_ask"

// QuestionMax is the most characters a question may have.
const QuestionMax = 1000

// OpenMax is the most questions in the queue at once, across every asset.
const OpenMax = 3

// ProposalDays is how long a proposal waits for a decision.
const ProposalDays = 7

// Errors the API words; a Refusal carries its own sentence.
var (
	ErrNotFound = errors.New("not found")
)

// Refusal is a request the core will not take, with the sentence the page
// shows and the HTTP status it answers with.
type Refusal struct {
	Code int
	Text string
}

func (r Refusal) Error() string { return r.Text }

func refuse(code int, format string, a ...any) error {
	return Refusal{Code: code, Text: fmt.Sprintf(format, a...)}
}

// Estimates are the planning figures a question of each shape is quoted at
// before it runs: the median of the last month's answered questions of the
// same shape once three exist, else these, never above the cap.
var Estimates = map[string]float64{"plain": 0.03, "compare": 0.05, "fresh": 0.09, "fresh_compare": 0.12}

// Shape names a question's shape for Estimates.
func Shape(fresh, compare bool) string {
	switch {
	case fresh && compare:
		return "fresh_compare"
	case fresh:
		return "fresh"
	case compare:
		return "compare"
	}
	return "plain"
}

// Quote is what a question costs and whether one can be asked now.
type Quote struct {
	Enabled bool `json:"enabled"`
	// Ready: switched on, a budget with room, nothing stopped.
	Ready       bool     `json:"ready"`
	Line        string   `json:"line,omitempty"` // why not, in plain words, when not Ready
	Fix         string   `json:"fix,omitempty"`  // where to change it: "settings"
	BudgetUSD   *float64 `json:"budget_usd"`
	SpentUSD    float64  `json:"spent_usd"`
	LeftUSD     *float64 `json:"left_usd"`
	CapUSD      float64  `json:"cap_usd"`
	CapFreshUSD float64  `json:"cap_fresh_usd"`
	// Estimates per shape (plain, compare, fresh, fresh_compare) and
	// whether they come from answered questions.
	Estimates map[string]float64 `json:"estimates"`
	Typical   bool               `json:"typical"`
	ResetsAt  string             `json:"resets_at"`
}

// Cap is the most a question of this kind may cost.
func (q Quote) Cap(fresh bool) float64 {
	if fresh {
		return q.CapFreshUSD
	}
	return q.CapUSD
}

// ReadQuote reads the switch, the Asks budget against today's spend, the
// caps and the estimates.
func ReadQuote(ctx context.Context, pool *pgxpool.Pool, now time.Time) Quote {
	q := Quote{Enabled: knobs.Bool(ctx, pool, "asks_enabled"), CapUSD: knobs.Float(ctx, pool, "asks_cap_usd"),
		CapFreshUSD: knobs.Float(ctx, pool, "asks_cap_fresh_usd"), Estimates: map[string]float64{}}
	if l, err := controls.LoadLedger(ctx, pool, now); err == nil {
		if a, ok := l.Stages["asks"]; ok && a.Has {
			b, left := a.BudgetUSD, a.LeftUSD
			q.BudgetUSD, q.LeftUSD = &b, &left
			q.SpentUSD = a.SpentUSD
		} else if ok {
			q.SpentUSD = a.SpentUSD
		}
		q.ResetsAt = controls.ResetWords(l.ResetsAt)
	}
	q.Estimates, q.Typical = estimates(ctx, pool, q)
	switch {
	case !q.Enabled:
		q.Line, q.Fix = "Asks are switched off. Turn on Answer my questions about an asset in Settings to ask one; nothing is spent until you press Ask.", "settings"
	case q.BudgetUSD != nil && *q.BudgetUSD <= 0:
		q.Line, q.Fix = "Today's Asks budget is $0.00, so no question can be answered. Raise the Asks budget in Settings first.", "settings"
	case controls.Halted(ctx, pool):
		q.Line = "Everything is stopped or paused, so no question is answered now. Resume it in the top bar first."
	case q.LeftUSD != nil && *q.LeftUSD < q.CapUSD-1e-9:
		q.Line, q.Fix = fmt.Sprintf("The Asks budget has %s of its %s left today, less than one question may cost (%s). It resets at %s, or raise it in Settings.",
			controls.Money(*q.LeftUSD), controls.Money(*q.BudgetUSD), controls.Money(q.CapUSD), q.ResetsAt), "settings"
	default:
		q.Ready = true
	}
	return q
}

func estimates(ctx context.Context, pool *pgxpool.Pool, q Quote) (map[string]float64, bool) {
	out := map[string]float64{}
	for k, v := range Estimates {
		out[k] = v
	}
	typical := false
	rows, err := pool.Query(ctx, `select fresh, compare_subject_id is not null, count(*)::int,
		percentile_cont(0.5) within group (order by cost_usd)::float8
		from asset_asks where status = 'done' and cost_usd is not null and created_at > now() - interval '30 days' group by 1, 2`)
	if err == nil {
		for rows.Next() {
			var fresh, compare bool
			var n int
			var med float64
			if rows.Scan(&fresh, &compare, &n, &med) == nil && n >= 3 && med > 0 {
				out[Shape(fresh, compare)] = med
				typical = true
			}
		}
		rows.Close()
	}
	for k, v := range out {
		capUSD := q.Cap(strings.HasPrefix(k, "fresh"))
		if capUSD > 0 {
			v = math.Min(v, capUSD)
		}
		out[k] = math.Round(v*10000) / 10000
	}
	return out, typical
}

// Input is a question as the console sends it.
type Input struct {
	Question         string `json:"question"`
	CompareSubjectID string `json:"compare_subject_id"`
	Fresh            *bool  `json:"fresh"`
}

// Queued is what a question queued.
type Queued struct {
	Ask   *Ask   `json:"ask"`
	JobID string `json:"job_id"`
	Line  string `json:"line"`
}

// Create validates a question and queues its one asset_ask job. Nothing
// is spent here; the worker spends only within the question's cap.
func Create(ctx context.Context, pool *pgxpool.Pool, subjectID string, in Input, now time.Time) (*Queued, error) {
	question := strings.Join(strings.Fields(in.Question), " ")
	if question == "" {
		return nil, refuse(400, "Type a question first.")
	}
	if n := utf8.RuneCountInString(question); n > QuestionMax {
		return nil, refuse(400, "The question has %d characters; shorten it to %d or fewer.", n, QuestionMax)
	}
	fresh := true // the operator asked for fresh web research by default
	if in.Fresh != nil {
		fresh = *in.Fresh
	}
	var kind, name string
	if err := pool.QueryRow(ctx, `select kind, coalesce(nullif(name, ''), identifier, '') from subjects where id::text = $1`, subjectID).Scan(&kind, &name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if kind == "theme" {
		return nil, refuse(400, "Ask works on a coin or a stock; a theme has its own page.")
	}
	compare := strings.TrimSpace(in.CompareSubjectID)
	if compare != "" {
		if compare == subjectID {
			return nil, refuse(400, "Pick a different asset to compare with.")
		}
		var ckind string
		if err := pool.QueryRow(ctx, `select kind from subjects where id::text = $1`, compare).Scan(&ckind); err != nil || ckind == "theme" {
			return nil, refuse(400, "The asset to compare with was not found.")
		}
	}
	// The same question about the same coin, already answered today, is
	// answered again from that answer: no job and no AI spend, so it works
	// whatever the budget or a pause says.
	if out, err := reuse(ctx, pool, subjectID, compare, question, fresh, now); err != nil || out != nil {
		return out, err
	}
	q := ReadQuote(ctx, pool, now)
	if !q.Enabled {
		return nil, refuse(409, "Asks are switched off. Turn on Answer my questions about an asset in Settings first; nothing was queued or spent.")
	}
	if q.BudgetUSD != nil && *q.BudgetUSD <= 0 {
		return nil, refuse(409, "Today's Asks budget is $0.00. Raise the Asks budget in Settings first; nothing was queued or spent.")
	}
	if controls.Halted(ctx, pool) {
		return nil, refuse(409, "Everything is stopped or paused, so nothing new is queued. Resume it in the top bar first; nothing was spent.")
	}
	capUSD := q.Cap(fresh)
	if q.LeftUSD != nil && *q.LeftUSD < capUSD-1e-9 {
		how := "Ask again after the budget resets at " + q.ResetsAt + ", or raise it in Settings."
		if fresh && *q.LeftUSD >= q.CapUSD-1e-9 {
			how = "Turn off Fresh web research to ask within it, or ask again after the budget resets at " + q.ResetsAt + "."
		}
		return nil, refuse(409, "The Asks budget has %s of its %s left today, less than this question may cost (%s). %s",
			controls.Money(*q.LeftUSD), controls.Money(*q.BudgetUSD), controls.Money(capUSD), how)
	}
	est := q.Estimates[Shape(fresh, compare != "")]
	var cmp any
	if compare != "" {
		cmp = compare
	}
	out := &Queued{}
	var askID string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// one question at a time per asset, and a few at most in the queue
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('asset_ask'))`); err != nil {
			return err
		}
		var mine, open int
		if err := tx.QueryRow(ctx, `select count(*) filter (where subject_id::text = $1)::int, count(*)::int
			from asset_asks where status in ('queued', 'running')`, subjectID).Scan(&mine, &open); err != nil {
			return err
		}
		if mine > 0 {
			return refuse(409, "A question about %s is still being answered. Ask the next one once it lands.", name)
		}
		if open >= OpenMax {
			return refuse(409, "%d questions are already waiting to be answered. Ask again once one lands.", open)
		}
		if err := tx.QueryRow(ctx, `insert into asset_asks (subject_id, compare_subject_id, question, fresh, est_cost_usd, cap_usd)
			values ($1::uuid, $2::uuid, $3, $4, $5, $6) returning id::text`, subjectID, cmp, question, fresh, est, capUSD).Scan(&askID); err != nil {
			return err
		}
		subj, _ := json.Marshal(map[string]any{"ask_id": askID, "fresh": fresh, "name": name, "subject_id": subjectID})
		if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ($1, $2, $3, $4::uuid, 'you')
			returning id::text`, JobKind, subj, queue.PriorityYou, subjectID).Scan(&out.JobID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `update asset_asks set job_id = $2::uuid where id = $1::uuid`, askID, out.JobID)
		return err
	})
	if err != nil {
		return nil, err
	}
	a, err := Get(ctx, pool, askID, now)
	if err != nil {
		return nil, err
	}
	out.Ask = a
	out.Line = "Question sent. The answer will appear on this page."
	if a.Held != "" {
		out.Line = "Question sent. " + a.Held
	}
	return out, nil
}

// Proposal is one action an answer proposes, waiting for the operator.
type Proposal struct {
	ID          string          `json:"id"`
	Seq         int             `json:"seq"`
	Action      string          `json:"action"`
	SubjectID   *string         `json:"subject_id"`
	SubjectName string          `json:"subject_name"`
	Title       string          `json:"title"`
	Reason      string          `json:"reason"`
	Detail      json.RawMessage `json:"detail"`
	Status      string          `json:"status"`
	DecidedBy   *string         `json:"decided_by"`
	DecidedAt   *time.Time      `json:"decided_at"`
	ExpiresAt   time.Time       `json:"expires_at"`
}

// Ask is one question and, once answered, its answer.
type Ask struct {
	ID          string          `json:"id"`
	SubjectID   string          `json:"subject_id"`
	SubjectName string          `json:"subject_name"`
	CompareID   *string         `json:"compare_subject_id"`
	CompareName *string         `json:"compare_name"`
	Question    string          `json:"question"`
	Fresh       bool            `json:"fresh"`
	Status      string          `json:"status"`
	State       string          `json:"state"`
	Held        string          `json:"held,omitempty"`
	EstCostUSD  *float64        `json:"est_cost_usd"`
	CapUSD      float64         `json:"cap_usd"`
	CostUSD     *float64        `json:"cost_usd"`
	Model       *string         `json:"model"`
	Error       *string         `json:"error"`
	Answer      json.RawMessage `json:"answer"`
	JobID       *string         `json:"job_id"`
	CreatedAt   time.Time       `json:"created_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	Proposals   []Proposal      `json:"proposals"`
	jobError    string
}

const askCols = `a.id::text, a.subject_id::text, coalesce(nullif(s.name, ''), s.identifier, ''), a.compare_subject_id::text,
	nullif(coalesce(nullif(c.name, ''), c.identifier, ''), ''), a.question, a.fresh, a.status, a.est_cost_usd::float8, a.cap_usd::float8,
	a.cost_usd::float8, a.model, a.error, a.answer, a.job_id::text, a.created_at, a.finished_at, coalesce(j.error, '')
	from asset_asks a join subjects s on s.id = a.subject_id left join subjects c on c.id = a.compare_subject_id
	left join jobs j on j.id = a.job_id`

func scanAsk(r pgx.Row) (*Ask, error) {
	a := &Ask{Proposals: []Proposal{}}
	var answer []byte
	if err := r.Scan(&a.ID, &a.SubjectID, &a.SubjectName, &a.CompareID, &a.CompareName, &a.Question, &a.Fresh, &a.Status,
		&a.EstCostUSD, &a.CapUSD, &a.CostUSD, &a.Model, &a.Error, &answer, &a.JobID, &a.CreatedAt, &a.FinishedAt, &a.jobError); err != nil {
		return nil, err
	}
	if len(answer) > 0 {
		a.Answer = answer
	}
	return a, nil
}

// Get reads one question with its proposals.
func Get(ctx context.Context, pool *pgxpool.Pool, id string, now time.Time) (*Ask, error) {
	a, err := scanAsk(pool.QueryRow(ctx, `select `+askCols+` where a.id::text = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out := []*Ask{a}
	if err := finish(ctx, pool, out, now); err != nil {
		return nil, err
	}
	return a, nil
}

// List reads an asset's questions, newest first.
func List(ctx context.Context, pool *pgxpool.Pool, subjectID string, limit int, now time.Time) ([]*Ask, error) {
	rows, err := pool.Query(ctx, `select `+askCols+` where a.subject_id::text = $1 order by a.created_at desc limit $2`, subjectID, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Ask, error) { return scanAsk(r) })
	if err != nil {
		return nil, err
	}
	return out, finish(ctx, pool, out, now)
}

// finish adds each question's proposals, its state in words and, for one
// still waiting, why it waits.
func finish(ctx context.Context, pool *pgxpool.Pool, list []*Ask, now time.Time) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	by := map[string]*Ask{}
	for i, a := range list {
		ids[i], by[a.ID] = a.ID, a
	}
	rows, err := pool.Query(ctx, `select p.id::text, p.ask_id::text, p.seq, p.action, p.subject_id::text, coalesce(nullif(s.name, ''), s.identifier, ''),
		p.title, p.reason, p.detail, case when p.status = 'pending' and p.created_at < $2 then 'expired' else p.status end,
		p.decided_by, p.decided_at, p.created_at
		from asset_ask_proposals p left join subjects s on s.id = p.subject_id where p.ask_id::text = any($1) order by p.ask_id, p.seq`,
		ids, now.Add(-ProposalDays*24*time.Hour))
	if err != nil {
		return err
	}
	for rows.Next() {
		var p Proposal
		var ask string
		var created time.Time
		if err := rows.Scan(&p.ID, &ask, &p.Seq, &p.Action, &p.SubjectID, &p.SubjectName, &p.Title, &p.Reason, &p.Detail, &p.Status,
			&p.DecidedBy, &p.DecidedAt, &created); err != nil {
			rows.Close()
			return err
		}
		p.ExpiresAt = created.Add(ProposalDays * 24 * time.Hour)
		by[ask].Proposals = append(by[ask].Proposals, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var held string
	for _, a := range list {
		switch a.Status {
		case "queued":
			a.State = "Waiting to be answered"
			if held == "" {
				held = heldWords(ctx, pool, now)
			}
			a.Held = held
			if a.Held == "" && queue.IsWaiting(a.jobError) {
				a.Held = strings.TrimSuffix(queue.ReadWait(a.jobError, nil).Reason, ".") + "."
			}
		case "running":
			a.State = "Being answered"
		case "done":
			a.State = "Answered"
		case "failed":
			a.State = "Could not be answered"
		case "cancelled":
			a.State = "Not answered"
		}
	}
	return nil
}

// heldWords says why a queued question waits, or "" when it may start.
func heldWords(ctx context.Context, pool *pgxpool.Pool, now time.Time) string {
	var kill, all bool
	_ = pool.QueryRow(ctx, `select coalesce((select value = 'true'::jsonb from settings where key = 'kill_switch'), false),
		coalesce((select (value->>'paused')::boolean from settings where key = 'pause_all'), false)`).Scan(&kill, &all)
	switch {
	case kill:
		return "Everything is stopped (Stop everything), so it waits until you resume it in the top bar."
	case all:
		return "Everything is paused, so it waits until you resume everything."
	case !knobs.Bool(ctx, pool, "asks_enabled"):
		return "Asks are switched off in Settings, so it waits until you switch them on."
	}
	if l, err := controls.LoadLedger(ctx, pool, now); err == nil {
		if h, ok := l.Holds()[JobKind]; ok {
			return h.Sentence
		}
	}
	return ""
}

// Next is where the operator acts on an accepted proposal. The core runs
// nothing: the console offers the operator's own control there.
type Next struct {
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
	// Watch: the console offers its own Add to watchlist (with Undo).
	Watch bool   `json:"watch,omitempty"`
	Line  string `json:"line"`
}

// Decided is a decision recorded.
type Decided struct {
	Proposal Proposal `json:"proposal"`
	Next     *Next    `json:"next,omitempty"`
	Line     string   `json:"line"`
}

// Decide records the operator's Accept or Deny on one proposal. It never
// executes the proposal.
func Decide(ctx context.Context, pool *pgxpool.Pool, askID string, seq int, decision, by string, now time.Time) (*Decided, error) {
	if decision != "accept" && decision != "deny" {
		return nil, refuse(400, "Decide with accept or deny.")
	}
	a, err := Get(ctx, pool, askID, now)
	if err != nil {
		return nil, err
	}
	var p *Proposal
	for i := range a.Proposals {
		if a.Proposals[i].Seq == seq {
			p = &a.Proposals[i]
		}
	}
	if p == nil {
		return nil, ErrNotFound
	}
	switch p.Status {
	case "accepted", "denied":
		return nil, refuse(409, "You already %s this proposal on %s.", p.Status, p.DecidedAt.UTC().Format("2 Jan 15:04 UTC"))
	case "expired":
		_, _ = pool.Exec(ctx, `update asset_ask_proposals set status = 'expired' where id = $1::uuid and status = 'pending'`, p.ID)
		return nil, refuse(409, "This proposal expired after %d days without a decision. Ask again for a fresh answer.", ProposalDays)
	}
	status := map[string]string{"accept": "accepted", "deny": "denied"}[decision]
	tag, err := pool.Exec(ctx, `update asset_ask_proposals set status = $2, decided_by = $3, decided_at = $4 where id = $1::uuid and status = 'pending'`,
		p.ID, status, by, now)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, refuse(409, "This proposal was decided a moment ago; reload to see it.")
	}
	p.Status, p.DecidedBy, p.DecidedAt = status, &by, &now
	out := &Decided{Proposal: *p}
	if status == "denied" {
		out.Line = "Denied. Nothing changes."
		return out, nil
	}
	sid := ""
	if p.SubjectID != nil {
		sid = *p.SubjectID
	}
	switch p.Action {
	case "watch":
		out.Next = &Next{Label: "Add to watchlist", Watch: true, Line: "Accepted. Adding it to the watchlist is yours: it asks first and can be undone."}
	case "buy":
		out.Next = &Next{Label: "Open the book", Href: "/portfolio", Line: "Accepted. Nothing is bought: a paper buy, its quantity and its price are yours, in the book."}
	case "close":
		out.Next = &Next{Label: "Open the position", Href: "/portfolio?position=" + sid, Line: "Accepted. Nothing is closed: closing is yours, in the book, and it asks first."}
	case "add_condition":
		out.Next = &Next{Label: "Open the thesis", Href: "/assets/" + sid + "#thesis", Line: "Accepted. Nothing is written to the thesis: rebuild it there to add the condition."}
	}
	out.Line = out.Next.Line
	return out, nil
}

// reuse answers a question from today's answer to the same question (same
// coin, same compare coin, same fresh setting; letter case and spacing
// aside). It writes a new finished row at no cost, or returns nil when
// there is no such answer.
func reuse(ctx context.Context, pool *pgxpool.Pool, subjectID, compare, question string, fresh bool, now time.Time) (*Queued, error) {
	day := now.UTC().Truncate(24 * time.Hour)
	var askID string
	err := pool.QueryRow(ctx, `insert into asset_asks (subject_id, compare_subject_id, question, fresh, status, est_cost_usd, cap_usd, answer, model, cost_usd, finished_at)
		select subject_id, compare_subject_id, $3, fresh, 'done', 0, cap_usd, answer, model, 0, $5
		from asset_asks
		where subject_id::text = $1 and coalesce(compare_subject_id::text, '') = $2 and fresh = $4
		  and status = 'done' and answer is not null and finished_at >= $6
		  and lower(regexp_replace(btrim(question), '[[:space:]?.!]+$', '')) = lower(regexp_replace(btrim($3), '[[:space:]?.!]+$', ''))
		order by finished_at desc limit 1
		returning id::text`, subjectID, compare, question, fresh, now, day).Scan(&askID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a, err := Get(ctx, pool, askID, now)
	if err != nil {
		return nil, err
	}
	return &Queued{Ask: a, Line: "Answered from today's answer to the same question."}, nil
}
