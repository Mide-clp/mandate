package api

import (
	"net/http"

	"github.com/mide-clp/mandate/research/core/internal/signoff"
)

// Research area read endpoints (console revamp, research screens). The lists behind /research, /candidates,
// /evidence and /runs are capped (200, 200, 200 and 50 rows), so their ledes need true totals from somewhere:
// GET /api/research/counts returns every total and per-status breakdown in one read-only query.
func (s *Server) researchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/research/counts", s.researchCounts)
}

const researchCountsSQL = `select
	(select count(*) from subjects) as subjects,
	(select coalesce(jsonb_object_agg(status, n), '{}'::jsonb) from (select status, count(*) as n from subjects group by status) t) as subjects_by_status,
	(select count(*) from candidates) as candidates,
	(select count(*) from candidates c where ` + signoff.WaitingWhere + `) as signoff,
	(select coalesce(jsonb_object_agg(status, n), '{}'::jsonb) from (select status, count(*) as n from candidates group by status) t) as candidates_by_status,
	(select count(*) from evidence) as evidence,
	(select count(*) from evidence where supports) as evidence_for,
	(select coalesce(jsonb_object_agg(r, n), '{}'::jsonb) from (select coalesce(reliability, 'unknown') as r, count(*) as n from evidence group by 1) t) as evidence_by_reliability,
	(select count(*) from runs) as runs,
	(select count(*) from runs where status = 'failed') as runs_failed,
	(select count(*) from runs where model like 'code:%') as runs_code,
	(select count(*) from run_bundles) as bundles,
	(select coalesce(jsonb_object_agg(status, n), '{}'::jsonb) from (select status, count(*) as n from run_bundles group by status) t) as bundles_by_status`

func (s *Server) researchCounts(w http.ResponseWriter, r *http.Request) {
	s.row(w, r, http.StatusOK, researchCountsSQL)
}
