package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

// A team's suggestions by its Squads address.
//
//	GET /api/squads/{address}/suggestions  the team's suggested changes,
//	     open ones first, then newest. Members of the team only

func (s *Server) squadsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/squads/{address}/suggestions", s.getSquadsSuggestions)
	mux.HandleFunc("GET /api/teams/{address}/suggestions", s.getSquadsSuggestions) // the same, by the Squads' address
}

// squadsTeam finds the team kept for a Squads address and whether the
// request comes from one of its members (or the operator's console session).
func (s *Server) squadsTeam(r *http.Request, address string) (team store.Team, kept, member, signedIn bool) {
	ctx := r.Context()
	t, err := s.Store.TeamByMultisig(ctx, address)
	kept = err == nil
	if kept && r.Method == http.MethodGet && s.Operator(r) {
		return t, true, true, true // the operator's own read, with the admin token
	}
	id, ok := s.Guard.Identify(r)
	signedIn = ok && id.Subject != ""
	if !kept || !signedIn {
		return t, kept, false, signedIn
	}
	if id.IsAdmin() {
		return t, true, true, true
	}
	teams, err := s.Store.TeamsForWallet(ctx, id.Subject)
	if err != nil {
		return t, true, false, true
	}
	for _, x := range teams {
		if x.ID == t.ID {
			return t, true, true, true
		}
	}
	return t, true, false, true
}

func lowerFirstWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (s *Server) getSquadsSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	address := strings.TrimSpace(r.PathValue("address"))
	team, kept, member, signedIn := s.squadsTeam(r, address)
	switch {
	case !signedIn:
		problem(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet that can sign for this Squads.")
		return
	case !kept || !member:
		problem(w, http.StatusNotFound, "no_team", "There is no such team, or you are not a member of it.")
		return
	}
	gs, err := s.Store.Suggestions(ctx, team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	tr, _ := s.Store.TreasuryOf(ctx, team.ID)
	sort.SliceStable(gs, func(a, b int) bool {
		oa, ob := gs[a].Status == "open", gs[b].Status == "open"
		if oa != ob {
			return oa
		}
		return gs[a].CreatedAt.After(gs[b].CreatedAt)
	})
	rows := make([]map[string]any, 0, len(gs))
	counts := map[string]int{}
	for _, g := range gs {
		counts[g.Status]++
		rows = append(rows, suggestionView(g, tr))
	}
	sentence := "No change is suggested right now."
	switch n := counts["open"]; {
	case n == 1:
		sentence = "Mandate suggests one change."
	case n > 1:
		sentence = fmt.Sprintf("Mandate suggests %d changes.", n)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"address": address, "team": map[string]any{"id": team.ID, "name": team.Name}, "sentence": sentence,
		"open": counts["open"], "done": counts["done"], "dismissed": counts["dismissed"],
		"suggestions": rows, "line": suggest.Line, "fixed": WatchFixed})
}
