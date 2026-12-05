package store

import (
	"context"
	"time"
)

// RetentionDays is how long clause readings and saved CoinGecko answers are
// kept (FEATURES "Personal data"): older ones are pruned unless they back a
// proposal.
const RetentionDays = 180

// Pruned counts what one Prune removed.
type Pruned struct {
	Readings int64 `json:"readings"`
	Answers  int64 `json:"answers"`
}

// Prune removes, before cutoff, clause readings and the bodies of saved
// answers, keeping whatever backs a proposal: the readings of the check a
// proposed run was sized from, and every answer behind a fact that run
// fetched, planned or was opened on. A pruned answer keeps its row (address,
// time, size), so a fact still names its source.
func (s *Store) Prune(ctx context.Context, cutoff time.Time) (Pruned, error) {
	var p Pruned
	tag, err := s.Pool.Exec(ctx, `delete from mandate.reading r where r.at < $1
		and not exists (select 1 from mandate.proposal p join mandate.run u on u.id = p.run_id
			where u.check_id = r.check_id or u.sized_from_check = r.check_id)`, cutoff)
	if err != nil {
		return p, err
	}
	p.Readings = tag.RowsAffected()
	tag, err = s.Pool.Exec(ctx, `with backed as (
			select u.id as run_id, u.team_id from mandate.run u where exists (select 1 from mandate.proposal p where p.run_id = u.id)
		), keep as (
			select f.id from mandate.fact f join backed b on f.team_id = b.team_id and f.run_id = b.run_id
			union select unnest(t.fact_ids) from mandate.tool_call t join backed b on t.team_id = b.team_id and t.run_id = b.run_id
			union select unnest(l.fact_ids) from mandate.plan l join backed b on l.team_id = b.team_id and l.run_id = b.run_id
			union select unnest(r.fact_ids) from mandate.reading r join mandate.run u on u.check_id = r.check_id or u.sized_from_check = r.check_id
				join backed b on b.run_id = u.id
		)
		update mandate.response set body = null
		where fetched_at < $1 and body is not null and not snapshot
		and hash not in (select f.response_hash from mandate.fact f where f.id in (select id from keep) and f.response_hash is not null)`, cutoff)
	if err != nil {
		return p, err
	}
	p.Answers = tag.RowsAffected()
	return p, nil
}
