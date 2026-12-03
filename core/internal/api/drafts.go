package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/store"
)

func (s *Server) standingDraftOut(r *http.Request, teamID int64, d store.DraftRow) (map[string]any, error) {
	clauses, err := s.Store.DraftClauses(r.Context(), teamID, d.ID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, c := range clauses {
		ids = append(ids, c.FactIDs...)
	}
	facts, err := s.standingFacts(r, teamID, ids)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": d.ID, "status": d.Status, "source": d.Source, "created_at": d.CreatedAt, "model": d.Model,
		"cost_usd": d.CostUSD, "sentence": d.Sentence, "error": d.Error, "clauses": clauses, "facts": facts}, nil
}

func (s *Server) standingGetDraft(w http.ResponseWriter, r *http.Request, c Ctx) {
	d, err := s.Store.LatestDraft(r.Context(), c.Team.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	out, err := s.standingDraftOut(r, c.Team.ID, d)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) standingPostDraft(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	id, status, err := svc.StartDraft(r.Context(), c.Team)
	if err != nil {
		standingError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"draft_id": id, "status": status})
}

func (s *Server) standingPutDraft(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	id, ok := standingID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Decisions []standing.Decision `json:"decisions"`
	}
	if err := readJSON(r, &in); err != nil || len(in.Decisions) == 0 || len(in.Decisions) > 20 {
		problem(w, http.StatusBadRequest, "bad_body", "Send decisions: [{n, decision: adopted or rejected, input?}].")
		return
	}
	p, err := svc.Decide(r.Context(), c.Team, id, in.Decisions, by(c))
	if err != nil {
		standingError(w, err)
		return
	}
	d, err := s.Store.Draft(r.Context(), c.Team.ID, id)
	if err != nil {
		internalError(w, err)
		return
	}
	out, err := s.standingDraftOut(r, c.Team.ID, d)
	if err != nil {
		internalError(w, err)
		return
	}
	var policy any
	if p != nil {
		rec := httptest.NewRecorder()
		s.getPolicy(rec, r, c)
		policy = json.RawMessage(rec.Body.Bytes())
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": out, "policy": policy})
}
