package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/store"
)

// RegisterStanding adds the routes of the vault review (F40), the drafted
// policy (F41) and the replayed cases (F42).
func RegisterStanding(s *Server, svc *standing.Service) {
	s.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/reviews", s.read(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingGetReviews(w, r, c, svc) }))
		mux.HandleFunc("GET /api/reviews/next", s.read(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingNextReview(w, r, c, svc) }))
		mux.HandleFunc("GET /api/reviews/{id}", s.read(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingGetReview(w, r, c) }))
		mux.HandleFunc("POST /api/reviews", s.write(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingPostReview(w, r, c, svc) }))
		mux.HandleFunc("GET /api/policy/draft", s.read(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingGetDraft(w, r, c) }))
		mux.HandleFunc("POST /api/policy/draft", s.write(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingPostDraft(w, r, c, svc) }))
		mux.HandleFunc("PUT /api/policy/draft/{id}", s.write(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingPutDraft(w, r, c, svc) }))
		mux.HandleFunc("GET /api/record/cases", s.read(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingGetCases(w, r, c, svc) }))
		mux.HandleFunc("POST /api/record/cases/build", s.write(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingBuildCases(w, r, c, svc) }))
		mux.HandleFunc("POST /api/record/cases/run", s.write(func(w http.ResponseWriter, r *http.Request, c Ctx) { s.standingRunCases(w, r, c, svc) }))
	})
	s.AddInternal(func(mux *http.ServeMux) { s.standingInternal(mux, svc) })
}

// standingError turns a standing error into a problem.
func standingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
	case errors.Is(err, standing.ErrNoVault):
		problem(w, http.StatusConflict, "no_vault", "Mandate has not checked the treasury yet. Run a check first.")
	case errors.Is(err, standing.ErrBusy):
		problem(w, http.StatusConflict, "busy", "One is already waiting or running for this team.")
	case errors.Is(err, standing.ErrNoAI):
		problem(w, http.StatusConflict, "no_ai", "There is no AI key, so the agent cannot answer. Sample data shows what the code works out.")
	case errors.Is(err, standing.ErrHalted):
		msg := strings.TrimPrefix(err.Error(), standing.ErrHalted.Error()+": ")
		if msg != "" {
			msg = strings.ToUpper(msg[:1]) + msg[1:]
			if !strings.HasSuffix(msg, ".") {
				msg += "."
			}
		}
		problem(w, http.StatusConflict, "refused", msg)
	default:
		internalError(w, err)
	}
}

func standingID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "bad_id", "An id is a number.")
		return 0, false
	}
	return id, true
}

func (s *Server) standingFacts(r *http.Request, teamID int64, ids []int64) (map[int64]store.FactRef, error) {
	refs, err := s.Store.FactRefs(r.Context(), teamID, ids)
	if refs == nil {
		refs = map[int64]store.FactRef{}
	}
	return refs, err
}

func (s *Server) standingReviewsOut(r *http.Request, teamID int64, rows []store.ReviewRow) ([]map[string]any, error) {
	var ids []int64
	for _, x := range rows {
		ids = append(ids, x.ID)
	}
	items, err := s.Store.ReviewItems(r.Context(), teamID, ids)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, x := range rows {
		its := items[x.ID]
		if its == nil {
			its = []store.ReviewItemRow{}
		}
		var fids []int64
		for _, it := range its {
			fids = append(fids, it.FactIDs...)
		}
		facts, err := s.standingFacts(r, teamID, fids)
		if err != nil {
			return nil, err
		}
		var wake, nc any
		if len(x.Wake) > 0 {
			wake = json.RawMessage(x.Wake)
		}
		if len(x.NumberCheck) > 0 {
			nc = json.RawMessage(x.NumberCheck)
		}
		out = append(out, map[string]any{"id": x.ID, "trigger": x.Trigger, "wake": wake, "status": x.Status, "started_at": x.StartedAt,
			"finished_at": x.FinishedAt, "created_at": x.CreatedAt, "model": x.Model, "cost_usd": x.CostUSD, "digest_hash": x.DigestHash,
			"step": x.Step, "summary": x.Summary, "items": its, "number_check": nc, "facts": facts, "error": x.Error})
	}
	return out, nil
}

func (s *Server) standingGetReviews(w http.ResponseWriter, r *http.Request, c Ctx, _ *standing.Service) {
	limit := 20
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	rows, err := s.Store.Reviews(r.Context(), c.Team.ID, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	out, err := s.standingReviewsOut(r, c.Team.ID, rows)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) standingGetReview(w http.ResponseWriter, r *http.Request, c Ctx) {
	id, ok := standingID(w, r, "id")
	if !ok {
		return
	}
	row, err := s.Store.Review(r.Context(), c.Team.ID, id)
	if err != nil {
		standingError(w, err)
		return
	}
	out, err := s.standingReviewsOut(r, c.Team.ID, []store.ReviewRow{row})
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out[0])
}

func (s *Server) standingPostReview(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	id, err := svc.QueueManual(r.Context(), c.Team)
	if err != nil {
		standingError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"review_id": id})
}

// standingNextReview says when the next scheduled closer look is due:
// {"due_at": RFC 3339 or null, "due_words": "16:00 UTC" or ""}. Null when
// none is scheduled (see standing.Service.NextDue), and on sample data,
// where no closer look runs.
func (s *Server) standingNextReview(w http.ResponseWriter, r *http.Request, c Ctx, svc *standing.Service) {
	out := map[string]any{"due_at": nil, "due_words": ""}
	if svc != nil && !c.Team.IsDemo {
		due, err := svc.NextDue(r.Context(), c.Team.ID)
		if err != nil {
			internalError(w, err)
			return
		}
		if !due.IsZero() {
			out["due_at"] = due.UTC().Format(time.RFC3339)
			out["due_words"] = due.UTC().Format("15:04") + " UTC"
		}
	}
	writeJSON(w, http.StatusOK, out)
}
