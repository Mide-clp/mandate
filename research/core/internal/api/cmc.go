package api

// CoinMarketCap's research context, as the core stored it (migration 0055,
// package cmc). Read only: nothing here calls CoinMarketCap.
//
//   - GET /api/subjects/{id}/cmc: the asset's match, its stored profile
//     (tags, links one per kind, contracts by chain, dates, the notice and
//     the self reported figures, which are the project's own words), the
//     newest daily quote and how many days of history are held, and the
//     newest regime day.
//   - GET /api/cmc/regime: the newest 30 days of the market regime:
//     CoinMarketCap's fear and greed (not alternative.me's), dominance and
//     the market wide caps.

import (
	"errors"
	"log"
	"net/http"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
)

func (s *Server) cmcRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/subjects/{id}/cmc", s.subjectCMC)
	mux.HandleFunc("GET /api/cmc/regime", s.cmcRegime)
}

func (s *Server) subjectCMC(w http.ResponseWriter, r *http.Request) {
	v, err := cmc.ReadSubject(r.Context(), s.pool, r.PathValue("id"))
	if errors.Is(err, cmc.ErrNoSubject) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		log.Printf("cmc view: %v", err)
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) cmcRegime(w http.ResponseWriter, r *http.Request) {
	rs, err := cmc.ReadRegimes(r.Context(), s.pool, 30)
	if err != nil {
		log.Printf("cmc regime: %v", err)
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	var latest *cmc.Regime
	if len(rs) > 0 {
		latest = &rs[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{"latest": latest, "days": rs,
		"source": "coinmarketcap.com (global metrics and CoinMarketCap fear and greed, a different index from alternative.me)"})
}
