package api

import (
	"net/http"
)

// stageOf folds a breach's station into the five stages the design names:
// 1 Found, 2 Looked into, 3 Fix waiting, 4 Signed, 5 Back within limit.
func stageOf(station string) int {
	switch station {
	case "investigated", "sized", "guarded":
		return 2
	case "proposed":
		return 3
	case "signed", "executed":
		return 4
	case "checked_again":
		return 5
	}
	return 1
}

// getProblems lists the team's problems (GET /api/problems): each broken rule
// by name, when it was found and closed, the stage it reached, how it ended,
// the agent's latest look at it and the fix that came of it. Words for the
// endings live in the web app; this returns their codes.
func (s *Server) getProblems(w http.ResponseWriter, r *http.Request, c Ctx) {
	rows, err := s.Store.Problems(r.Context(), c.Team.ID, 100)
	if err != nil {
		internalError(w, err)
		return
	}
	out := []map[string]any{}
	for _, p := range rows {
		ending := any(nil)
		switch {
		case p.Exit != nil:
			ending = *p.Exit
		case p.ClosedAt != nil && p.RunID == nil:
			ending = "recovered" // back inside its limit before the agent looked
		case p.ClosedAt != nil:
			ending = "fixed"
		}
		out = append(out, map[string]any{
			"id": p.BreachID, "line_id": p.LineID, "metric": p.Metric, "name": RuleName(p.Metric), "rule": p.Sentence,
			"open": p.ClosedAt == nil, "opened_at": p.OpenedAt, "closed_at": p.ClosedAt,
			"station": p.Station, "stage": stageOf(p.Station), "status": p.Status, "ending": ending,
			"cost_usd": p.SpentUSD, "run_id": p.RunID, "run_status": p.RunStatus, "decision": p.RunDecision,
			"proposal_id": p.ProposalID, "proposal_status": p.ProposalStatus, "approvals": p.Approvals, "symbol": p.Symbol,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
