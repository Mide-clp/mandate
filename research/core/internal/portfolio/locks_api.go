package portfolio

import (
	"errors"
	"net/http"
	"strings"
)

// lockRoutes are the trade thesis endpoints (locks.go): one position's
// locked thesis with its proposal and research view, the operator's
// actions on a lock, and the warning the add confirm shows.
func (a *api) lockRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/portfolio/positions/{subject}/trade-thesis", a.tradeThesis)
	mux.HandleFunc("POST /api/portfolio/positions/{subject}/lock", a.write(a.lockNow))
	mux.HandleFunc("POST /api/portfolio/trade-theses/{id}/tighten", a.write(a.tightenLock))
	mux.HandleFunc("POST /api/portfolio/trade-theses/{id}/relock", a.write(a.relock))
	mux.HandleFunc("POST /api/portfolio/trade-theses/{id}/dismiss-exit", a.write(a.dismissExit))
	mux.HandleFunc("POST /api/portfolio/trade-theses/{id}/drop-condition", a.write(a.dropCondition))
	mux.HandleFunc("GET /api/portfolio/entry-check", a.entryCheck)
}

func lockFail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrReasonRequired) {
		writeErr(w, http.StatusBadRequest, "a reason is required: say why, in a few words")
		return
	}
	fail(w, err)
}

func (a *api) tradeThesis(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), pid)
	if err != nil {
		fail(w, err)
		return
	}
	v, err := TradeThesis(r.Context(), a.pool, pid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) lockNow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PortfolioID string `json:"portfolio_id"`
		ThesisID    string `json:"thesis_id"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	pid, err := a.portfolioID(ctx, in.PortfolioID)
	if err != nil {
		fail(w, err)
		return
	}
	sid, err := a.subjectRef(ctx, r.PathValue("subject"), pid)
	if err != nil {
		fail(w, err)
		return
	}
	id, err := LockNow(ctx, a.pool, pid, sid, strings.TrimSpace(in.ThesisID))
	if err != nil {
		lockFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"lock_id": id})
}

func (a *api) tightenLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThesisID string `json:"thesis_id"`
	}
	if err := decode(r, &in); err != nil || in.ThesisID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {thesis_id}")
		return
	}
	id, err := TightenLock(r.Context(), a.pool, r.PathValue("id"), in.ThesisID)
	if err != nil {
		lockFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lock_id": id})
}

func (a *api) relock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThesisID string `json:"thesis_id"`
		Reason   string `json:"reason"`
	}
	if err := decode(r, &in); err != nil || in.ThesisID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {thesis_id, reason}")
		return
	}
	id, err := Relock(r.Context(), a.pool, r.PathValue("id"), in.ThesisID, in.Reason)
	if err != nil {
		lockFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lock_id": id})
}

func (a *api) dismissExit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {reason}")
		return
	}
	if err := DismissExit(r.Context(), a.pool, r.PathValue("id"), in.Reason); err != nil {
		lockFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lock_id": r.PathValue("id"), "dismissed": true})
}

// dropCondition is POST /api/portfolio/trade-theses/{id}/drop-condition
// {predicate_id, note?}: a faulty condition leaves the lock, which re-locks
// on the same thesis without it, the reason kept.
func (a *api) dropCondition(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PredicateID string `json:"predicate_id"`
		Note        string `json:"note"`
	}
	if err := decode(r, &in); err != nil || strings.TrimSpace(in.PredicateID) == "" {
		writeErr(w, http.StatusBadRequest, "body must be {predicate_id, note?}")
		return
	}
	id, err := DropCondition(r.Context(), a.pool, r.PathValue("id"), in.PredicateID, in.Note)
	if err != nil {
		lockFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lock_id": id, "dropped": strings.TrimSpace(in.PredicateID)})
}

// entryCheck is GET /api/portfolio/entry-check?portfolioId=&subject=
// (an id or a ticker) &asset_type= (for a ticker Mandate has never
// seen): {warning} or {warning: null}.
func (a *api) entryCheck(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ref, kind := strings.TrimSpace(q.Get("subject")), strings.TrimSpace(q.Get("asset_type"))
	if ref == "" {
		writeErr(w, http.StatusBadRequest, "subject is required") // words-ok: names the JSON field
		return
	}
	sid, err := a.subjectRef(r.Context(), ref, pid)
	if errors.Is(err, ErrNotFound) {
		sid, err = "", nil
		switch {
		case strings.EqualFold(ref, "USD"):
			kind = "cash"
		case kind == "crypto" || kind == "":
			kind = "coin"
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	warn, err := EntryCheck(r.Context(), a.pool, pid, sid, kind)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"warning": warn})
}
