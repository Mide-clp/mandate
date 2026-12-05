package api

// Read endpoints for the console's detail pages (the Subject, Deep dive and
// AI session pages). Everything else those pages show comes from the
// existing subject, report, run and bundle endpoints; this file adds only
// what no endpoint serves: the cost to date of one subject, summed from the
// cost ledger.

import (
	"errors"
	"log"
	"net/http"

	"github.com/mide-clp/mandate/research/core/internal/identity"
)

func (s *Server) detailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/subjects/{id}/cost", s.subjectCost)
	mux.HandleFunc("GET /api/subjects/{id}/identity", s.subjectIdentity)
}

// subjectIdentity is what the console needs to find and verify an asset by
// hand (package identity): the full address and chain, its pools, direct
// links by chain and address, the project's own links with where each was
// found, where the asset came from, and plain warnings when the identity is
// ambiguous. Read only; nothing remote is fetched.
func (s *Server) subjectIdentity(w http.ResponseWriter, r *http.Request) {
	in, err := identity.Load(r.Context(), s.pool, r.PathValue("id"))
	if errors.Is(err, identity.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		log.Printf("identity: %v", err)
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, identity.Build(in))
}

// subjectCost sums the cost ledger for one subject: the priced total, the
// number of calls, how many are not priced yet (with the SDK's own list-price
// estimate for those when it recorded one), the AI sessions and deep dives
// that spent it, and the first and last call. Amounts are decimal strings to
// eight places, as the money endpoints send them; a subject that never ran
// returns zeros, which is a known zero, not an unknown.
func (s *Server) subjectCost(w http.ResponseWriter, r *http.Request) {
	s.row(w, r, http.StatusOK, `select
		$1::text as subject_id,
		coalesce(sum(cost_usd), 0)::numeric(14,8)::text as cost_usd,
		count(*) as calls,
		count(*) filter (where cost_usd is null) as unpriced_calls,
		coalesce(sum((usage_raw->>'sdk_total_cost_usd')::numeric) filter (where cost_usd is null), 0)::numeric(14,8)::text as estimated_unpriced_usd,
		count(distinct run_id) as sessions,
		count(distinct bundle_id) as deep_dives,
		min(called_at) as first_at,
		max(called_at) as last_at
		from cost_ledger where subject_id::text = $1`, r.PathValue("id"))
}
