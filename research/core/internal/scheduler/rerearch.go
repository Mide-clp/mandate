package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// The re-research trigger. A watched coin that was researched before is
// researched again only when a condition broke after its last research:
// one of its active thesis's conditions (a thesis_event of kind breach:
// thesis_breach), or one of its daily note's, which Mandate checks and
// reports here when it goes from holding to broken (note_breaks:
// note_condition_broken; a coin with no report yet is left alone). It never
// starts a coin's first research (that starts only when a signed-in Mandate
// user presses Research it now), and a change in the facts alone starts
// nothing.
//
// And only within limits, all read live from Settings: rerearch_enabled
// (off by default, as 0013 ships it), at most rerearch_daily_cap new cases
// a UTC day, never sooner than rerearch_min_gap_hours after the coin's last
// case or research job, never while one is queued or running, never under
// the kill switch, and never while every AI service is off (a queued job
// would only wait). "Watched" is on a watchlist, at status watchlist, or
// held in the portfolio. A theme (subjects of kind theme) is never
// researched again this way: its breach changes its status instead
// (core/internal/themes), and its coins are researched only on sign-off. Every case it starts is a rerearch_log row.

// RerearchEvery is the trigger's tick.
const RerearchEvery = 30 * time.Minute

const rerearchLoop = "scheduler.rerearch"

// Rerearch runs the trigger every thirty minutes until ctx ends.
func Rerearch(ctx context.Context, pool *pgxpool.Pool) {
	t := time.NewTicker(RerearchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !knobs.Bool(ctx, pool, "rerearch_enabled") {
			continue
		}
		_ = loops.Run(ctx, pool, rerearchLoop, loops.Now, func() error {
			n, why, err := RerearchOnce(ctx, pool)
			if n > 0 {
				log.Printf("rerearch: queued %d case(s)", n)
			} else if why != "" {
				log.Printf("rerearch: %s", why)
			}
			return err
		})
	}
}

// NoteConditionBroken is the reason of a case queued because a condition of
// the coin's daily note broke.
const NoteConditionBroken = "note_condition_broken"

// RerearchDue is one coin the trigger would research again.
type RerearchDue struct {
	SubjectID string
	Name      string
	Reason    string // thesis_breach or note_condition_broken
	At        time.Time
	Detail    map[string]any
}

// rerearchDue lists watched coins a user still has (settings.Kept) with a trigger newer than their last
// research, past the gap and with nothing queued, oldest trigger first.
var rerearchDue = `with watched as (
		select s.* from subjects s
		where s.status <> 'dropped' and coalesce(s.identifier, s.name) is not null and s.kind <> 'theme'
		  and ` + settings.Kept("s.id") + `
		  and (s.status = 'watchlist'
		       or exists (select 1 from watchlist_items w where w.subject_id = s.id)
		       or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))
	), last as (
		select w.id, greatest(
			(select max(r.created_at) from reports r where r.subject_id = w.id),
			(select max(j.created_at) from jobs j where j.subject_id = w.id and j.kind in ('research', 'research_single'))) as at
		from watched w
	), triggers as (
		select t.subject_id, 'thesis_breach' as reason, e.created_at as at,
		       jsonb_build_object('thesis_id', t.id::text, 'predicate_id', e.predicate_id, 'detail', e.detail) as detail
		from thesis t join thesis_event e on e.thesis_id = t.id
		where t.status = 'active' and e.kind = 'breach'
		union all
		select b.subject_id, '` + NoteConditionBroken + `', b.broke_at,
		       jsonb_build_object('condition_id', b.condition_id, 'sentence', b.sentence, 'limit', b.limit_text,
		                          'reading', b.reading, 'broke_at', b.broke_at)
		from note_breaks b
		where b.cleared_at is null and exists (select 1 from reports r where r.subject_id = b.subject_id)
	), firsts as (
		select distinct on (g.subject_id) g.subject_id, g.reason, g.at, g.detail
		from triggers g join last l on l.id = g.subject_id
		where l.at is not null and g.at > l.at
		order by g.subject_id, g.at
	)
	select f.subject_id::text, coalesce(w.name, w.identifier), f.reason, f.at, f.detail
	from firsts f join watched w on w.id = f.subject_id join last l on l.id = f.subject_id
	where l.at < now() - make_interval(hours => $1)
	  and not exists (select 1 from jobs j where j.subject_id = f.subject_id and j.status in ('queued', 'running')
	                  and j.kind in ('research', 'research_single'))
	order by f.at limit $2`

// RerearchPlan returns what one pass would queue now, and why nothing
// would when that is the answer; it writes nothing.
func RerearchPlan(ctx context.Context, pool *pgxpool.Pool) ([]RerearchDue, string, error) {
	if !knobs.Bool(ctx, pool, "rerearch_enabled") {
		return nil, "off (rerearch_enabled)", nil
	}
	if killSwitch(ctx, pool) {
		return nil, "the kill switch is on", nil
	}
	if controls.Halted(ctx, pool) {
		return nil, "everything is paused", nil
	}
	if controls.IsPaused(ctx, pool, "research") {
		return nil, "deep research is paused", nil
	}
	var on bool
	if err := pool.QueryRow(ctx, `select `+aiOn).Scan(&on); err != nil {
		return nil, "", err
	}
	if !on {
		return nil, "every AI service is off; nothing is queued", nil
	}
	limit := knobs.Int(ctx, pool, "rerearch_daily_cap")
	var used int
	if err := pool.QueryRow(ctx, `select count(*) from rerearch_log where created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`).Scan(&used); err != nil {
		return nil, "", err
	}
	left := limit - used
	if left <= 0 {
		return nil, fmt.Sprintf("today's limit of %d reached", limit), nil
	}
	rows, err := pool.Query(ctx, rerearchDue, knobs.Int(ctx, pool, "rerearch_min_gap_hours"), left)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []RerearchDue
	for rows.Next() {
		var d RerearchDue
		var detail []byte
		if err := rows.Scan(&d.SubjectID, &d.Name, &d.Reason, &d.At, &detail); err != nil {
			return nil, "", err
		}
		_ = json.Unmarshal(detail, &d.Detail)
		out = append(out, d)
	}
	return out, "", rows.Err()
}

// RerearchOnce queues what RerearchPlan lists, each in one transaction: the
// research job, the rerearch_log row and, when the coin has an active
// thesis, a rerearch_queued thesis event.
func RerearchOnce(ctx context.Context, pool *pgxpool.Pool) (int, string, error) {
	due, why, err := RerearchPlan(ctx, pool)
	if err != nil || len(due) == 0 {
		return 0, why, err
	}
	n := 0
	for _, d := range due {
		var jobID string
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id)
				select 'research', jsonb_build_object('kind', coalesce(s.kind, 'project'), 'chain', s.chain, 'identifier', s.identifier,
				       'name', s.name, 'url', s.url, 'trigger', 'rerearch', 'reason', $2::text), 2, s.id
				from subjects s where s.id = $1 returning id::text`, d.SubjectID, d.Reason).Scan(&jobID); err != nil {
				return err
			}
			detail, _ := json.Marshal(d.Detail)
			if _, err := tx.Exec(ctx, `insert into rerearch_log (subject_id, job_id, reason, detail) values ($1, $2, $3, $4)`,
				d.SubjectID, jobID, d.Reason, detail); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail)
				select t.id, 'rerearch_queued', jsonb_build_object('job_id', $2::text, 'reason', $3::text)
				from thesis t where t.subject_id = $1 and t.status = 'active'`, d.SubjectID, jobID, d.Reason)
			return err
		})
		if err != nil {
			return n, "", fmt.Errorf("subject %s: %w", d.SubjectID, err)
		}
		events.EmitAs(ctx, pool, events.ActorScheduler, "", "rerearch.queued", "subject", d.SubjectID, map[string]any{
			"subject": d.Name, "reason": d.Reason, "job_id": jobID, "trigger_at": d.At})
		n++
	}
	return n, "", nil
}
