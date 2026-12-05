// Package signoff is the operator's sign-off before deep research
// (migration 0032). While the knob deep_dive_signoff is on, a find the Scout
// rates priority 2 or more waits in candidates.status 'awaiting_signoff'
// instead of queueing its deep dive (worker/worker/scout.py). The operator
// decides from the console: Research this queues the deep dive in the
// operator's lane and records the approval; Not worth it marks the find
// 'signoff_rejected', where it stays listed with the date and who; a
// rejection can be sent back to wait.
//
// Research the operator starts any other way (POST /api/jobs, Research this
// coin, Watch picks, Try this step again, re-research) never comes through
// here. With the knob off the Scout queues research itself, as before.
package signoff

import (
	"github.com/mide-clp/mandate/research/core/internal/labels"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Candidate statuses.
const (
	Waiting  = "awaiting_signoff"
	Rejected = "signoff_rejected"
)

// Knob is the setting that turns sign-off on.
const Knob = "deep_dive_signoff"

// On reports whether finds wait for sign-off.
func On(ctx context.Context, q knobs.Querier) bool { return knobs.Bool(ctx, q, Knob) }

// stuck is a find picked before sign-off existed whose research was never
// queued; it waits like the others (nothing moved it at the migration).
const stuck = `(c.status = 'picked' and c.scout is not null and coalesce(c.priority, 0) >= 2
	and not exists (select 1 from jobs j where j.kind = 'research' and j.subject->>'candidate_id' = c.id::text))`

// WaitingWhere is every find waiting for sign-off (candidates as c).
const WaitingWhere = `(c.status = 'awaiting_signoff' or ` + stuck + `)`

// Row is one find on the sign-off list.
type Row struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Label      string         `json:"label"` // $SYMBOL, the name, or a short address
	Symbol     string         `json:"symbol,omitempty"`
	Kind       string         `json:"kind"`
	Chain      string         `json:"chain,omitempty"`
	Identifier string         `json:"identifier"`
	URL        string         `json:"url,omitempty"`
	Links      map[string]any `json:"links"`
	Feeds      []string       `json:"feeds"`
	SubjectID  string         `json:"subject_id,omitempty"`
	// State is waiting, rejected or approved.
	State     string   `json:"state"`
	Priority  int      `json:"priority"`
	Rating    string   `json:"rating"` // "high", "very high"
	Score     int      `json:"score"`  // the Scout's 0 to 100 (priority three quarters, confidence the rest)
	Band      string   `json:"band"`   // strong, fair, weak
	OneLine   string   `json:"one_line"`
	Why       []string `json:"why"`
	RedFlags  []string `json:"red_flags"`
	Questions []string `json:"questions"`
	// Labels are the find's labels in chip order, Reason why a feed listed
	// it, Thesis the Scout's one line on why it could matter.
	Labels []string `json:"labels"`
	Reason string   `json:"reason,omitempty"`
	Thesis string   `json:"thesis,omitempty"`
	// ScoutCostUSD is what the Scout's read cost, from its verdict.
	ScoutCostUSD *float64   `json:"scout_cost_usd"`
	WaitingSince time.Time  `json:"waiting_since"`
	WaitedS      int        `json:"waited_s"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	DecidedBy    string     `json:"decided_by,omitempty"`
	// Stuck: picked before sign-off existed, never researched.
	Stuck bool `json:"stuck"`
	// InResearch: a deep dive on the same coin is already queued or
	// running (you started one another way); approving adds no second one.
	InResearch bool   `json:"in_research"`
	JobID      string `json:"job_id,omitempty"` // approved: its deep dive
	// Approved and still queued: its deep dive's state (queued, running,
	// done, failed), what it waits for in plain words and when it starts
	// (api.jobWaitWords), and the raw reason for the detail.
	JobState string `json:"job_state,omitempty"`
	JobWait  string `json:"job_wait,omitempty"`
	JobNext  string `json:"job_next,omitempty"`
	JobRaw   string `json:"job_raw,omitempty"`
}

// Estimate is what one deep dive costs. USD is what one usually costs: the
// median of the deep dives finished in the last 14 days, when at least
// MinSamples did; else the policy's estimate (settings.DeepDiveCost), which
// prices every session at a full one and so reads high. MaxUSD is the most
// one may cost (the estimate, or the dearest recent one when there is none).
type Estimate struct {
	USD      *float64 `json:"usd"`
	MaxUSD   *float64 `json:"max_usd"`
	Typical  bool     `json:"typical"` // USD is from recent actuals
	Samples  int      `json:"samples"` // finished deep dives it was measured on
	Text     string   `json:"text"`    // "usually about $0.13, at most $0.84", "about $0.84", "not sized yet"
	Each     string   `json:"each"`    // "usually about $0.13 each, at most $0.84"
	Partial  bool     `json:"partial"`
	Waiting  bool     `json:"waiting"` // nothing usable now: it would wait in the queue
	Sentence string   `json:"sentence,omitempty"`
}

// MinSamples is how many finished deep dives the median needs.
const MinSamples = 5

// Board is GET /api/signoff.
type Board struct {
	On             bool     `json:"on"`
	Waiting        []Row    `json:"waiting"`
	Rejected       []Row    `json:"rejected"`
	Approved       []Row    `json:"approved"` // the last seven days
	Estimate       Estimate `json:"estimate"`
	TotalText      string   `json:"total_text"` // "about $2.52 for all 3"
	Head           string   `json:"head"`
	Detail         string   `json:"detail"`
	ResearchPaused bool     `json:"research_paused"`
}

const rowCols = `c.id::text, coalesce(c.name, ''), coalesce(c.symbol, ''), coalesce(c.kind, 'project'), coalesce(c.chain, ''), c.identifier,
	coalesce(c.url, ''), coalesce(c.links, '{}'::jsonb), coalesce(c.feeds, '{}'), coalesce(c.subject_id::text, ''), c.status,
	coalesce(c.priority, 0), coalesce(c.scout, '{}'::jsonb),
	coalesce(c.signoff_at, c.picked_at, c.scouted_at, c.last_seen), c.signoff_decided_at, coalesce(c.signoff_by, ''),
	` + stuck + `,
	exists (select 1 from jobs j where j.kind in ('research', 'research_single') and j.status in ('queued', 'running')
		and (j.subject->>'candidate_id' = c.id::text or (c.subject_id is not null and j.subject_id = c.subject_id))),
	coalesce((select j.id::text from jobs j where j.kind = 'research' and j.subject->>'candidate_id' = c.id::text
		order by j.created_at desc limit 1), ''),
	coalesce(c.labels, '{}'), coalesce(c.reason, '')`

func scanRows(rows pgx.Rows, now time.Time) ([]Row, error) {
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		var links, scout []byte
		var status string
		if err := rows.Scan(&r.ID, &r.Name, &r.Symbol, &r.Kind, &r.Chain, &r.Identifier, &r.URL, &links, &r.Feeds, &r.SubjectID, &status,
			&r.Priority, &scout, &r.WaitingSince, &r.DecidedAt, &r.DecidedBy, &r.Stuck, &r.InResearch, &r.JobID,
			&r.Labels, &r.Reason); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(links, &r.Links)
		if r.Links == nil {
			r.Links = map[string]any{}
		}
		if r.Feeds == nil {
			r.Feeds = []string{}
		}
		var v struct {
			OneLine    string   `json:"one_line"`
			Why        []string `json:"why"`
			RedFlags   []string `json:"red_flags"`
			Questions  []string `json:"research_questions"`
			Confidence float64  `json:"confidence"`
			CostUSD    *float64 `json:"cost_usd"`
			Thesis     string   `json:"thesis"`
		}
		_ = json.Unmarshal(scout, &v)
		r.OneLine, r.Why, r.RedFlags, r.Questions, r.ScoutCostUSD = v.OneLine, nz(v.Why), nz(v.RedFlags), nz(v.Questions), v.CostUSD
		r.Thesis, r.Labels = v.Thesis, labels.Normalise(r.Labels)
		r.Score = int(math.Min(100, math.Round(float64(r.Priority)*25+v.Confidence*25)))
		r.Band = "weak"
		if r.Score >= 70 {
			r.Band = "strong"
		} else if r.Score >= 40 {
			r.Band = "fair"
		}
		r.Rating = narrate.SignoffRating(r.Priority)
		r.Label = Label(r.Symbol, r.Name, r.Identifier)
		r.WaitingSince = r.WaitingSince.UTC()
		r.WaitedS = int(math.Max(0, now.Sub(r.WaitingSince).Seconds()))
		switch status {
		case Rejected:
			r.State = "rejected"
		case Waiting:
			r.State = "waiting"
		default:
			r.State = "approved"
			if r.Stuck {
				r.State = "waiting"
			}
		}
		if r.State != "approved" {
			r.JobID = ""
		}
		if r.DecidedAt != nil {
			u := r.DecidedAt.UTC()
			r.DecidedAt = &u
		}
		if r.DecidedBy != "" {
			r.DecidedBy = controls.Who(r.DecidedBy)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func nz(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// Label is how a find is named in sentences: $SYMBOL, its name, or the
// first seven characters of its address (the Scout's own rule).
func Label(symbol, name, identifier string) string {
	if symbol != "" {
		return "$" + strings.ToUpper(symbol)
	}
	if name != "" {
		return name
	}
	if len(identifier) > 7 {
		return identifier[:7]
	}
	if identifier == "" {
		return "n/a"
	}
	return identifier
}

// Quote prices one deep dive now in the list's words. A failure is "not
// sized yet", never a guess.
func Quote(ctx context.Context, pool *pgxpool.Pool) Estimate {
	e := Estimate{Text: "not sized yet", Each: "not sized yet"}
	var med, top *float64
	_ = pool.QueryRow(ctx, `select count(*)::int, percentile_cont(0.5) within group (order by cost_usd)::float8, max(cost_usd)::float8
		from run_bundles where status = 'done' and cost_usd is not null and finished_at > now() - interval '14 days'`).Scan(&e.Samples, &med, &top)
	var est *float64
	if q, err := settings.DeepDiveCost(ctx, pool); err == nil {
		e.Partial, e.Waiting, e.Sentence = q.Partial, q.Waiting, q.Sentence
		if q.USD != nil {
			f, _ := q.USD.Float64()
			est = &f
		}
	}
	switch {
	case e.Samples >= MinSamples && med != nil:
		e.USD, e.Typical, e.MaxUSD = med, true, est
		if e.MaxUSD == nil || *e.MaxUSD < *top {
			e.MaxUSD = top
		}
	case est != nil:
		e.USD = est
	default:
		return e
	}
	mx := 0.0
	if e.MaxUSD != nil {
		mx = *e.MaxUSD
	}
	e.Text = narrate.CostWords(*e.USD, mx, e.Typical)
	head, tail, _ := strings.Cut(e.Text, ", ")
	e.Each = head + " each"
	if tail != "" {
		e.Each += ", " + tail
	}
	return e
}

// Count is how many finds wait for sign-off (for the badge and Needs you).
func Count(ctx context.Context, q knobs.Querier) (n int, oldest *time.Time) {
	_ = q.QueryRow(ctx, `select count(*), min(coalesce(c.signoff_at, c.picked_at, c.scouted_at, c.last_seen)) from candidates c where `+WaitingWhere).Scan(&n, &oldest)
	return n, oldest
}

// Read builds the board: every waiting find (longest wait first), every
// rejected one (newest decision first) and the last week's approvals.
func Read(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Board, error) {
	b := Board{On: On(ctx, pool), Waiting: []Row{}, Rejected: []Row{}, Approved: []Row{}}
	var err error
	rows, err := pool.Query(ctx, `select `+rowCols+` from candidates c where `+WaitingWhere+`
		order by coalesce(c.signoff_at, c.picked_at, c.scouted_at, c.last_seen), c.id limit 500`)
	if err != nil {
		return b, err
	}
	if b.Waiting, err = scanRows(rows, now); err != nil {
		return b, err
	}
	rows, err = pool.Query(ctx, `select `+rowCols+` from candidates c where c.status = 'signoff_rejected'
		order by c.signoff_decided_at desc nulls last, c.id limit 500`)
	if err != nil {
		return b, err
	}
	if b.Rejected, err = scanRows(rows, now); err != nil {
		return b, err
	}
	rows, err = pool.Query(ctx, `select `+rowCols+` from candidates c where c.signoff_decision = 'approved'
		and c.signoff_decided_at > now() - interval '7 days' order by c.signoff_decided_at desc limit 50`)
	if err != nil {
		return b, err
	}
	if b.Approved, err = scanRows(rows, now); err != nil {
		return b, err
	}
	b.Estimate = Quote(ctx, pool)
	b.ResearchPaused = controls.IsPaused(ctx, pool, "research") || controls.Halted(ctx, pool)
	n := len(b.Waiting)
	if b.Estimate.USD != nil && n > 0 {
		word := "about"
		if b.Estimate.Typical {
			word = "usually about"
		}
		b.TotalText = fmt.Sprintf("%s %s for all %d", word, narrate.Money(*b.Estimate.USD*float64(n)), n)
		if n == 1 {
			b.TotalText = b.Estimate.Text
		}
	}
	b.Head, b.Detail = head(b)
	return b, nil
}

func head(b Board) (string, string) {
	n := len(b.Waiting)
	var h string
	switch {
	case n == 0 && !b.On:
		h = "Research approval is off: ideas that rate high at the initial screen go straight to deep research."
	case n == 0:
		h = "Nothing is waiting for research approval."
	case n == 1:
		h = "1 idea waits for research approval."
	default:
		h = fmt.Sprintf("%d ideas wait for research approval.", n)
	}
	var d []string
	if b.Estimate.USD != nil {
		if b.Estimate.Typical {
			d = append(d, fmt.Sprintf("A deep dive costs %s, from the last %d finished.", b.Estimate.Text, b.Estimate.Samples))
		} else {
			d = append(d, "A deep dive is estimated at "+b.Estimate.Text+".")
		}
	}
	if b.ResearchPaused && n > 0 {
		d = append(d, "Deep research is paused, so an approved find waits in the queue until you resume it.")
	}
	if !b.On && n > 0 {
		d = append(d, "Research approval is off; these were waiting before it was turned off.")
	}
	return h, strings.Join(d, " ")
}

// Outcome is what a decision did to one find.
type Outcome struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	JobID  string `json:"job_id,omitempty"`
	Reason string `json:"reason,omitempty"` // why nothing changed
}

// Decision is approve, reject or reopen.
type Decision string

const (
	Approve Decision = "approve"
	Reject  Decision = "reject"
	Reopen  Decision = "reopen"
)

// ErrBadDecision is a decision that is not one of the three.
var ErrBadDecision = errors.New("decision must be approve, reject or reopen")

type locked struct {
	id, name, symbol, identifier, status, subjectID string
	stuck                                           bool
	priority                                        int
}

// Decide applies one decision to each id in its own transaction and
// narrates each change. by is who decided ("you").
func Decide(ctx context.Context, pool *pgxpool.Pool, d Decision, ids []string, by string) ([]Outcome, error) {
	if d != Approve && d != Reject && d != Reopen {
		return nil, ErrBadDecision
	}
	if by == "" {
		by = "you"
	}
	var est Estimate
	if d == Approve {
		est = Quote(ctx, pool)
	}
	out := make([]Outcome, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		o := Outcome{ID: id}
		var c locked
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `select c.id::text, coalesce(c.name, ''), coalesce(c.symbol, ''), c.identifier, c.status,
				coalesce(c.subject_id::text, ''), `+stuck+`, coalesce(c.priority, 0)
				from candidates c where c.id::text = $1 for update`, id).
				Scan(&c.id, &c.name, &c.symbol, &c.identifier, &c.status, &c.subjectID, &c.stuck, &c.priority)
			if errors.Is(err, pgx.ErrNoRows) {
				o.Reason = "There is no idea with that id."
				return nil
			}
			if err != nil {
				return err
			}
			o.Label = Label(c.symbol, c.name, c.identifier)
			waiting := c.status == Waiting || c.stuck
			switch d {
			case Approve:
				if !waiting && c.status != Rejected {
					o.Reason = o.Label + " is not waiting for research approval any more."
					return nil
				}
				jobID, err := queueResearch(ctx, tx, c.id, c.subjectID)
				if err != nil {
					return err
				}
				o.JobID = jobID
				_, err = tx.Exec(ctx, `update candidates set status = 'picked', picked_at = coalesce(picked_at, now()),
					signoff_at = coalesce(signoff_at, picked_at, now()), signoff_announced_at = coalesce(signoff_announced_at, now()),
					signoff_decision = 'approved', signoff_by = $2, signoff_decided_at = now() where id::text = $1`, c.id, by)
				o.OK = err == nil
				return err
			case Reject:
				if !waiting {
					o.Reason = o.Label + " is not waiting for research approval."
					return nil
				}
				_, err := tx.Exec(ctx, `update candidates set status = 'signoff_rejected',
					signoff_at = coalesce(signoff_at, picked_at, now()), signoff_announced_at = coalesce(signoff_announced_at, now()),
					signoff_decision = 'rejected', signoff_by = $2, signoff_decided_at = now() where id::text = $1`, c.id, by)
				o.OK = err == nil
				return err
			default:
				if c.status != Rejected {
					o.Reason = o.Label + " was not turned down."
					return nil
				}
				_, err := tx.Exec(ctx, `update candidates set status = 'awaiting_signoff', signoff_decision = null, signoff_by = null,
					signoff_decided_at = null, signoff_announced_at = now() where id::text = $1`, c.id)
				o.OK = err == nil
				return err
			}
		})
		if err != nil {
			return out, err
		}
		if o.OK {
			emit(ctx, pool, d, c, o, est)
		}
		out = append(out, o)
	}
	return out, nil
}

// queueResearch queues the deep dive for an approved find in the operator's
// lane (priority 3, queued by you), with the Scout's questions; once: a
// deep dive already queued, running or done for the find, or queued or
// running for the same coin, is reused.
func queueResearch(ctx context.Context, tx pgx.Tx, candID, subjectID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select j.id::text from jobs j where j.kind in ('research', 'research_single')
		and ((j.kind = 'research' and j.subject->>'candidate_id' = $1 and j.status in ('queued', 'running', 'done'))
		  or ($2 <> '' and j.subject_id::text = $2 and j.status in ('queued', 'running')))
		order by j.created_at desc limit 1`, candID, subjectID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	err = tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by)
		select 'research', jsonb_build_object('kind', coalesce(c.kind, 'project'), 'chain', c.chain, 'identifier', c.identifier,
		       'name', c.name, 'url', c.url, 'candidate_id', c.id::text, 'trigger', 'signoff',
		       'research_questions', coalesce(c.scout->'research_questions', '[]'::jsonb)),
		       3, c.subject_id, 'you'
		from candidates c where c.id::text = $1 returning id::text`, candID).Scan(&id)
	return id, err
}

func emit(ctx context.Context, pool *pgxpool.Pool, d Decision, c locked, o Outcome, est Estimate) {
	p := map[string]any{"name": c.name, "subject": o.Label, "candidate_id": c.id, "priority": c.priority}
	if c.subjectID != "" {
		p["subject_id"] = c.subjectID
	}
	switch d {
	case Approve:
		p["signoff"], p["job_id"] = "approved", o.JobID
		costInto(p, est)
		events.EmitAs(ctx, pool, events.ActorYou, events.Approved, "candidate.signoff", "candidate", c.id, p)
	case Reject:
		p["signoff"] = "rejected"
		events.EmitAs(ctx, pool, events.ActorYou, events.Rejected, "candidate.signoff", "candidate", c.id, p)
	default:
		p["signoff"] = "reopened"
		events.EmitAs(ctx, pool, events.ActorYou, events.Gated, "candidate.signoff", "candidate", c.id, p)
	}
}

// costInto puts a quote on an event for the narration (narrate.CostWords).
func costInto(p map[string]any, e Estimate) {
	if e.USD == nil {
		return
	}
	p["cost_usd"], p["cost_typical"] = *e.USD, e.Typical
	if e.MaxUSD != nil {
		p["cost_max_usd"] = *e.MaxUSD
	}
}

// Announce narrates each find that began waiting since the last pass, once:
// "$PEPE waits for your sign-off (scout rated it high, about $0.840 to
// research)". The worker cannot price a deep dive, so the core does it here.
func Announce(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `select c.id::text, coalesce(c.name, ''), coalesce(c.symbol, ''), c.identifier, coalesce(c.priority, 0),
		coalesce(c.subject_id::text, ''), coalesce(c.scout->>'one_line', '')
		from candidates c where c.status = 'awaiting_signoff' and c.signoff_announced_at is null order by c.signoff_at nulls first limit 50`)
	if err != nil {
		return 0, err
	}
	type due struct {
		c       locked
		oneLine string
	}
	var todo []due
	for rows.Next() {
		var x due
		if err := rows.Scan(&x.c.id, &x.c.name, &x.c.symbol, &x.c.identifier, &x.c.priority, &x.c.subjectID, &x.oneLine); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, x)
	}
	rows.Close()
	if len(todo) == 0 {
		return 0, nil
	}
	est := Quote(ctx, pool)
	n := 0
	for _, x := range todo {
		tag, err := pool.Exec(ctx, `update candidates set signoff_announced_at = now() where id::text = $1 and signoff_announced_at is null`, x.c.id)
		if err != nil {
			return n, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		label := Label(x.c.symbol, x.c.name, x.c.identifier)
		p := map[string]any{"name": x.c.name, "subject": label, "candidate_id": x.c.id, "priority": x.c.priority,
			"signoff": "waiting", "one_line": x.oneLine}
		if x.c.subjectID != "" {
			p["subject_id"] = x.c.subjectID
		}
		costInto(p, est)
		events.EmitAs(ctx, pool, events.ActorScout, events.Gated, "candidate.signoff", "candidate", x.c.id, p)
		n++
	}
	return n, nil
}

// Loop narrates new waits every `every` until ctx ends. It spends nothing,
// so no pause holds it.
func Loop(ctx context.Context, pool *pgxpool.Pool, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := Announce(ctx, pool); err != nil {
				log.Printf("signoff: announce: %v", err)
			} else if n > 0 {
				log.Printf("signoff: %d find(s) wait for sign-off", n)
			}
		}
	}
}
