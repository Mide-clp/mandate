package settings

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Size is the median tokens of one job's AI sessions over the last 30
// days, so the page can price any model for that job ("about $0.004 a
// quick screen"). Runs is 0 when nothing ran (the page says so).
type Size struct {
	Task       string  `json:"task"`
	Label      string  `json:"label"`
	Per        string  `json:"per"`
	Sessions   int     `json:"sessions_per_job"`
	Runs       int     `json:"runs"`
	Input      float64 `json:"uncached_input"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Output     float64 `json:"output"`
}

// Sizes reads the medians per job from cost_ledger.
func Sizes(ctx context.Context, pool *pgxpool.Pool) ([]Size, error) {
	roles := len(knobs.Strings(ctx, pool, "research_roles"))
	if roles == 0 {
		roles = 4
	}
	out := []Size{}
	for _, t := range Tasks {
		s := Size{Task: t.Task, Label: t.Label, Per: "a session", Sessions: 1}
		switch t.Task {
		case "agent_research":
			s.Per, s.Sessions = "a case", roles
		case "classify":
			s.Per = "a quick screen"
		case "compile":
			s.Per = "a report"
		case "contrarian":
			s.Per = "a case"
		}
		err := pool.QueryRow(ctx, `select count(*)::int,
				coalesce(percentile_cont(0.5) within group (order by ui), 0)::float8,
				coalesce(percentile_cont(0.5) within group (order by cr), 0)::float8,
				coalesce(percentile_cont(0.5) within group (order by cw), 0)::float8,
				coalesce(percentile_cont(0.5) within group (order by o), 0)::float8
			from (select coalesce(run_id::text, id::text) as k, sum(coalesce(uncached_input, 0)) as ui, sum(coalesce(cache_read, 0)) as cr,
			             sum(coalesce(cache_write_5m, 0) + coalesce(cache_write_1h, 0)) as cw, sum(coalesce(output, 0) + coalesce(thoughts, 0)) as o
			      from cost_ledger where kind = any($1) and called_at > now() - interval '30 days' group by 1) r`, t.Kinds).
			Scan(&s.Runs, &s.Input, &s.CacheRead, &s.CacheWrite, &s.Output)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (a *API) getSizes(w http.ResponseWriter, r *http.Request) {
	out, err := Sizes(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
