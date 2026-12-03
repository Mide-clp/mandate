package api

import (
	"encoding/json"
	"net/http"

	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/store"
)

func (s *Server) standingGetCases(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	ctx := r.Context()
	cases, err := s.Store.Cases(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	runs, err := s.Store.CaseRuns(ctx, c.Team.ID, 20)
	if err != nil {
		internalError(w, err)
		return
	}
	var runIDs []int64
	for _, x := range runs {
		runIDs = append(runIDs, x.ID)
	}
	reps, err := s.Store.CaseReplies(ctx, c.Team.ID, runIDs)
	if err != nil {
		internalError(w, err)
		return
	}
	answered := map[int64]bool{}
	byRun := map[int64][]store.CaseReplyRow{}
	for _, x := range reps {
		answered[x.CaseID] = true
		byRun[x.RunID] = append(byRun[x.RunID], x)
	}
	caseOut := []map[string]any{}
	for _, x := range cases {
		in := standing.CaseInput(x)
		var outcomes any
		if answered[x.ID] { // outcomes are shown only once the agent has answered
			outcomes = json.RawMessage(x.Outcomes)
		}
		caseOut = append(caseOut, map[string]any{"id": x.ID, "mint": x.Mint, "symbol": x.Symbol, "moment": x.Moment, "title": x.Title,
			"line": json.RawMessage(x.Line), "facts_before": len(in.Facts), "hidden_after_days": x.HiddenAfterDays,
			"limits": orEmpty(x.Limits), "outcomes": outcomes})
	}
	runOut := []map[string]any{}
	var latest any
	for i, x := range runs {
		b := standing.Tally(byRun[x.ID])
		runOut = append(runOut, map[string]any{"id": x.ID, "started_at": x.StartedAt, "status": x.Status, "passed": b.Passed,
			"total": b.Total, "do_nothing_passed": b.DoNothingPassed})
		if i == 0 {
			replies := []map[string]any{}
			for _, rp := range byRun[x.ID] {
				replies = append(replies, map[string]any{"case_id": rp.CaseID, "action": rp.Action, "passed": rp.Passed, "reason": rp.Reason})
			}
			latest = map[string]any{"id": x.ID, "status": x.Status, "started_at": x.StartedAt, "finished_at": x.FinishedAt,
				"agent_version": x.AgentVersion, "model_policy_version": x.ModelPolicyVersion, "passed": b.Passed, "total": b.Total,
				"do_nothing_passed": b.DoNothingPassed, "cost_usd": x.CostUSD, "replies": replies, "sentence": b.Sentence}
		}
	}
	note := "Each practice run is a past day when \"No token too big\" or the 30-day price change rule would have broken. " +
		"The agent sees only what was known that day; what happened in the 30 days after is hidden until it answers. Doing nothing is scored on the same days."
	writeJSON(w, http.StatusOK, map[string]any{"cases": caseOut, "latest_run": latest, "runs": runOut, "note": note})
}

func (s *Server) standingBuildCases(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	if !s.limit(w, r, "team:"+itoa(int(c.Team.ID)), "check") {
		return
	}
	n, err := svc.BuildCases(r.Context(), c.Team)
	if err != nil {
		standingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cases": n, "sentence": plural(n, "practice run is ready.", "practice runs are ready.")})
}

func (s *Server) standingRunCases(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	id, err := svc.StartCaseRun(r.Context(), c.Team)
	if err != nil {
		standingError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run_id": id})
}
