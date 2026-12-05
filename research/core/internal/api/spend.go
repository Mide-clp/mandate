package api

import (
	"net/http"
)

// spend is the old GET /api/spend, kept as a thin alias over the ledger so
// the current console keeps its numbers. The keys are the ones it printed
// before; every figure is now a ledger sum, and search_fees is the
// web_searches bucket, not an inference from tool calls. Research rows
// only: another app's spend is on Money under its own label.
func (s *Server) spend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]any{}
	totals, err := one(ctx, s.pool, `
		select coalesce(sum(cost_usd), 0)::float8 as all_time,
		       coalesce(sum(cost_usd) filter (where called_at > now() - interval '24 hours'), 0)::float8 as last_24h,
		       coalesce(sum(cost_usd) filter (where day_utc = (now() at time zone 'UTC')::date), 0)::float8 as today_utc,
		       count(distinct run_id) filter (where cost_usd is null) as unpriced_runs,
		       count(distinct run_id) as model_runs
		from cost_ledger where app = 'research'`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for k, v := range totals {
		out[k] = v
	}
	queries := map[string]string{
		"by_day": `select day_utc::text as day, coalesce(sum(cost_usd), 0)::float8 as usd, count(distinct run_id) as runs
		           from cost_ledger where app = 'research' and day_utc > (now() at time zone 'UTC')::date - 14 group by 1 order by 1 desc`,
		"by_kind": `select l.kind, coalesce(sum(l.cost_usd), 0)::float8 as usd, count(distinct l.run_id) as runs,
		              count(distinct l.run_id) filter (where r.status = 'done') as done, count(distinct l.run_id) filter (where r.status = 'failed') as failed
		            from cost_ledger l left join runs r on r.id = l.run_id where l.app = 'research' group by 1 order by 2 desc`,
		"by_model": `select l.provider, l.model, coalesce(sum(l.cost_usd), 0)::float8 as usd, count(distinct l.run_id) as runs,
		               count(distinct l.run_id) filter (where r.status = 'failed') as failed
		             from cost_ledger l left join runs r on r.id = l.run_id where l.app = 'research' group by 1, 2 order by 3 desc`,
		"by_subject": `select s.id::text as subject_id, s.name, coalesce(sum(l.cost_usd), 0)::float8 as usd, count(distinct l.run_id) as runs,
		                 max(l.called_at) as last_run
		               from cost_ledger l join subjects s on s.id = l.subject_id where l.app = 'research' group by 1, 2 having sum(l.cost_usd) > 0 order by 3 desc limit 15`,
		"search_fees": `select coalesce(sum(web_searches), 0) as web_searches, coalesce(sum(cost_tools), 0)::float8 as usd_estimate
		                from cost_ledger where app = 'research'`,
	}
	for key, q := range queries {
		rows, err := many(ctx, s.pool, q)
		if err != nil {
			writeErr(w, 500, key+": "+err.Error())
			return
		}
		if key == "search_fees" && len(rows) == 1 {
			out[key] = rows[0]
			continue
		}
		out[key] = rows
	}
	writeJSON(w, 200, out)
}
