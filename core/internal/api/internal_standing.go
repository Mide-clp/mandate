package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/review"
	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/store"
)

// standingRead decodes a worker body, ignoring fields this side does not use
// (the worker adds team_id and refs to every body). An empty body is {}.
func standingRead(r *http.Request, v any) error {
	err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// standingClaimTries bounds how many queued items a claim skips (paused teams).
const standingClaimTries = 5

func (s *Server) standingInternal(mux *http.ServeMux, svc *standing.Service) {
	mux.HandleFunc("POST /internal/reviews/claim", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		for i := 0; i < standingClaimTries; i++ {
			rv, err := s.Store.ClaimReview(ctx, s.now())
			if errors.Is(err, store.ErrNotFound) {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if err != nil {
				internalError(w, err)
				return
			}
			if halted, why := s.Store.Halted(ctx, rv.TeamID, "watch"); halted {
				_ = s.Store.FinishReview(ctx, rv.TeamID, rv.ID, "skipped", why, nil, "", 0, why, nil, s.now())
				continue
			}
			var d review.Digest
			_ = json.Unmarshal(rv.Digest, &d)
			var wake any
			if len(rv.Wake) > 0 {
				wake = json.RawMessage(rv.Wake)
			}
			_, mp := s.Store.ActiveModelPolicy(ctx)
			writeJSON(w, http.StatusOK, map[string]any{"team_id": rv.TeamID,
				"review": map[string]any{"id": rv.ID, "team_id": rv.TeamID, "trigger": rv.Trigger, "wake": wake, "step": rv.Step, "model_policy": mp},
				"digest": d})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /internal/reviews/{id}/answer", func(w http.ResponseWriter, r *http.Request) {
		id, ok := standingID(w, r, "id")
		if !ok {
			return
		}
		var in struct {
			TeamID int64 `json:"team_id"`
			standing.AnswerIn
		}
		if err := standingRead(r, &in); err != nil || in.TeamID <= 0 {
			problem(w, http.StatusBadRequest, "bad_body", "Send team_id, items, model and cost_usd.")
			return
		}
		res, err := svc.Answer(r.Context(), in.TeamID, id, in.AnswerIn)
		if err != nil {
			standingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": res.Status == review.StatusDone, "status": res.Status, "refused": res.Refused,
			"number_check": res.NumberCheck, "summary": res.Summary})
	})

	mux.HandleFunc("POST /internal/drafts/claim", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		for i := 0; i < standingClaimTries; i++ {
			d, err := s.Store.ClaimDraft(ctx, s.now())
			if errors.Is(err, store.ErrNotFound) {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if err != nil {
				internalError(w, err)
				return
			}
			if halted, why := s.Store.Halted(ctx, d.TeamID, "investigate"); halted {
				_ = s.Store.FinishDraft(ctx, d.TeamID, d.ID, "failed", why, nil, 0, why, nil)
				continue
			}
			metrics := []map[string]any{}
			for _, m := range reading.Metrics() {
				metrics = append(metrics, map[string]any{"metric": m.Key, "label": m.Label, "unit": m.Unit, "ops": m.Ops, "help": m.Help})
			}
			_, mp := s.Store.ActiveModelPolicy(ctx)
			writeJSON(w, http.StatusOK, map[string]any{"team_id": d.TeamID,
				"draft": map[string]any{"id": d.ID, "team_id": d.TeamID, "model_policy": mp}, "digest": standing.DraftDigest(d), "metrics": metrics})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /internal/drafts/{id}/answer", func(w http.ResponseWriter, r *http.Request) {
		id, ok := standingID(w, r, "id")
		if !ok {
			return
		}
		var in struct {
			TeamID  int64                    `json:"team_id"`
			Clauses []standing.DraftClauseIn `json:"clauses"`
			Model   string                   `json:"model"`
			CostUSD float64                  `json:"cost_usd"`
			Error   string                   `json:"error"`
		}
		if err := standingRead(r, &in); err != nil || in.TeamID <= 0 || len(in.Clauses) > 20 {
			problem(w, http.StatusBadRequest, "bad_body", "Send team_id, clauses (at most 20), model and cost_usd.")
			return
		}
		d, err := svc.AnswerDraft(r.Context(), in.TeamID, id, in.Clauses, in.Model, in.CostUSD, in.Error)
		if err != nil {
			standingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": d.Status == "ready", "status": d.Status, "accepted": d.Accepted,
			"refused": d.Refused, "offences": d.Offences, "sentence": d.Sentence})
	})

	mux.HandleFunc("POST /internal/cases/claim", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		c, err := s.Store.ClaimCase(ctx, s.now())
		if errors.Is(err, store.ErrNotFound) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			internalError(w, err)
			return
		}
		_, mp := s.Store.ActiveModelPolicy(ctx)
		writeJSON(w, http.StatusOK, map[string]any{"team_id": c.TeamID, "run_id": c.RunID, "case": standing.CasePayload(c.Case), "model_policy": mp})
	})

	mux.HandleFunc("POST /internal/cases/{case_id}/reply", func(w http.ResponseWriter, r *http.Request) {
		id, ok := standingID(w, r, "case_id")
		if !ok {
			return
		}
		var in struct {
			TeamID int64 `json:"team_id"`
			standing.CaseReplyIn
		}
		if err := standingRead(r, &in); err != nil || in.TeamID <= 0 || in.RunID <= 0 {
			problem(w, http.StatusBadRequest, "bad_body", "Send team_id, run_id, action, plan_id, reason, model and cost_usd.")
			return
		}
		sc, done, err := svc.ReplyCase(r.Context(), in.TeamID, id, in.CaseReplyIn)
		if err != nil {
			standingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "passed": sc.Agent.Passed, "run_done": done})
	})
}
