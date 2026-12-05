package scheduler

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the part of a pool or a transaction these helpers use.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// EnqueueScouts queues one scout job per gated candidate that has none yet
// (none queued or running, none in the last six hours). Returns how many.
func EnqueueScouts(ctx context.Context, q Querier) (int64, error) {
	tag, err := q.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id)
		select 'scout', jsonb_build_object('candidate_id', c.id::text, 'kind', c.kind, 'chain', c.chain,
		       'identifier', c.identifier, 'name', c.name), 1, c.subject_id
		from candidates c
		where c.status = 'gated' and c.scout is null
		  and not exists (select 1 from jobs j where j.kind = 'scout'
		                  and j.subject->>'candidate_id' = c.id::text
		                  and (j.status in ('queued', 'running') or j.created_at > now() - interval '6 hours'))
		limit 20`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// stuckPicked is a candidate the scout picked (priority 2 or more) whose
// research job was never queued: a scout that crashed on its own verdict
// after marking the candidate picked left the research insert unrun and
// nothing re-queued it.
const stuckPicked = `from candidates c
	where c.status = 'picked' and c.scout is not null and coalesce(c.priority, 0) >= 2
	  and not exists (select 1 from jobs j where j.kind = 'research' and j.subject->>'candidate_id' = c.id::text)`

// aiOn is true when at least one AI service is switched on.
const aiOn = `exists (select 1 from provider_settings where enabled)`

// StuckPicked counts the candidates RequeueStuckPicked would queue, and
// whether any AI service is on (it queues nothing while every one is off).
func StuckPicked(ctx context.Context, q Querier) (n int, on bool, err error) {
	err = q.QueryRow(ctx, `select (select count(*) `+stuckPicked+`), `+aiOn).Scan(&n, &on)
	return n, on, err
}

// RequeueStuckPicked queues the research job a stuck picked candidate never
// got, a few per tick, oldest pick first, and only while an AI service is
// switched on: with every service off nothing is queued, so turning AI back
// on is what starts them (and the per tick limit keeps that gentle). The
// subject is the one the scout would have queued, with its questions.
func RequeueStuckPicked(ctx context.Context, q Querier, limit int) (int64, error) {
	tag, err := q.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id)
		select 'research', jsonb_build_object('kind', coalesce(c.kind, 'project'), 'chain', c.chain, 'identifier', c.identifier,
		       'name', c.name, 'url', c.url, 'candidate_id', c.id::text,
		       'research_questions', coalesce(c.scout->'research_questions', '[]'::jsonb)),
		       2, c.subject_id
		`+stuckPicked+` and `+aiOn+`
		  and not exists (select 1 from settings where key = 'kill_switch' and value::text = 'true')
		order by c.picked_at nulls first, c.id
		limit $1`, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
