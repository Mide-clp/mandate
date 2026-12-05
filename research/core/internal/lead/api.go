package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/core/internal/workflow"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

// API serves the Lead page. Reads are GET and open like
// the rest of the API; every write goes through the guard.
type API struct {
	Pool  *pgxpool.Pool
	Guard *authz.Guard
	Now   func() time.Time

	mu  sync.Mutex
	eng *workflow.Engine
}

// RegisterRoutes adds the lead routes.
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) *API {
	a := &API{Pool: pool, Guard: guard}
	mux.HandleFunc("GET /api/lead", a.header)
	mux.HandleFunc("GET /api/lead/chains", a.chains)
	mux.HandleFunc("GET /api/lead/chains/{id}", a.chain)
	mux.HandleFunc("POST /api/lead/chains/{id}/decide", a.write(a.decideChain))
	mux.HandleFunc("PATCH /api/lead/chains/{id}", a.write(a.patchChain))
	mux.HandleFunc("POST /api/lead/proposals/{id}/decide", a.write(a.decideStep))
	mux.HandleFunc("POST /api/lead/proposals/{id}/review", a.write(a.review))
	mux.HandleFunc("POST /api/lead/proposals/{id}/undo", a.write(a.undo))
	mux.HandleFunc("GET /api/lead/watching", a.watching)
	mux.HandleFunc("GET /api/lead/track-record", a.trackRecord)
	mux.HandleFunc("GET /api/lead/cost", a.cost)
	mux.HandleFunc("GET /api/lead/events", a.events)
	mux.HandleFunc("GET /api/lead/runs", a.runs)
	mux.HandleFunc("PUT /api/lead/action-types/{type}", a.write(a.putType))
	mux.HandleFunc("POST /api/lead/runs", a.write(a.runNow))
	mux.HandleFunc("PUT /api/lead/settings", a.write(a.putSettings))
	return a
}

func (a *API) write(next http.HandlerFunc) http.HandlerFunc {
	if a.Guard == nil {
		return next
	}
	return a.Guard.Wrap(next)
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now().UTC()
	}
	return time.Now().UTC()
}

// engine is built on first use.
func (a *API) engine(ctx context.Context) (Engine, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		e, err := workflow.NewEngine(ctx, workflow.Deps{Store: workflow.NewPGStore(a.Pool)})
		if err != nil {
			return nil, err
		}
		a.eng = e
	}
	return a.eng, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func fail(w http.ResponseWriter, err error) {
	var c Conflict
	switch {
	case errors.As(err, &c):
		writeErr(w, http.StatusConflict, c.Error())
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, "Not found: no such chain or step.")
	case errors.Is(err, ErrOff), errors.Is(err, ErrHalted), errors.Is(err, ErrBudget), errors.Is(err, ErrRunning):
		writeErr(w, http.StatusConflict, upperFirst(err.Error())+".")
	default:
		log.Printf("lead api: %v", err)
		writeErr(w, http.StatusInternalServerError, "Something went wrong reading or writing the lead's records.")
	}
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func decode(r *http.Request, into any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16))
	if err := dec.Decode(into); err != nil && err.Error() != "EOF" {
		return err
	}
	return nil
}

func (a *API) header(w http.ResponseWriter, r *http.Request) {
	h, err := ReadHeader(r.Context(), a.Pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (a *API) chains(w http.ResponseWriter, r *http.Request) {
	which := r.URL.Query().Get("status")
	if which != "history" {
		which = "pending"
	}
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	out, err := ListChains(r.Context(), a.Pool, which, limit)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": which, "chains": out})
}

func (a *API) chain(w http.ResponseWriter, r *http.Request) {
	c, err := ReadChain(r.Context(), a.Pool, r.PathValue("id"), true)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type decideBody struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func (b decideBody) accept() (bool, error) {
	switch b.Decision {
	case "accept":
		return true, nil
	case "deny":
		return false, nil
	}
	return false, Conflict("A decision is accept or deny.")
}

func (a *API) decideChain(w http.ResponseWriter, r *http.Request) {
	var in decideBody
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "The body is not JSON.")
		return
	}
	acc, err := in.accept()
	if err != nil {
		fail(w, err)
		return
	}
	eng, err := a.engine(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	note, _ := Clean(in.Note, 300)
	if err := DecideChain(r.Context(), a.Pool, eng, r.PathValue("id"), Decision{Accept: acc, By: "you", Note: note}, a.now()); err != nil {
		fail(w, err)
		return
	}
	a.chain(w, r)
}

func (a *API) decideStep(w http.ResponseWriter, r *http.Request) {
	var in decideBody
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "The body is not JSON.")
		return
	}
	acc, err := in.accept()
	if err != nil {
		fail(w, err)
		return
	}
	eng, err := a.engine(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	note, _ := Clean(in.Note, 300)
	if err := DecideStep(r.Context(), a.Pool, eng, r.PathValue("id"), Decision{Accept: acc, By: "you", Note: note}, a.now()); err != nil {
		fail(w, err)
		return
	}
	var chainID string
	_ = a.Pool.QueryRow(r.Context(), `select chain_id::text from lead_proposals where id = $1`, r.PathValue("id")).Scan(&chainID)
	c, err := ReadChain(r.Context(), a.Pool, chainID, true)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) patchChain(w http.ResponseWriter, r *http.Request) {
	var p Patch
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "The body is not JSON.")
		return
	}
	if err := PatchChain(r.Context(), a.Pool, r.PathValue("id"), p); err != nil {
		fail(w, err)
		return
	}
	a.chain(w, r)
}

func (a *API) review(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "The body is not JSON.")
		return
	}
	if in.Decision != "continue" && in.Decision != "stop" {
		writeErr(w, http.StatusConflict, "A review is continue or stop.")
		return
	}
	eng, err := a.engine(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	note, _ := Clean(in.Note, 300)
	if err := Review(r.Context(), a.Pool, eng, r.PathValue("id"), in.Decision == "continue", note); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "decision": in.Decision})
}

func (a *API) undo(w http.ResponseWriter, r *http.Request) {
	line, err := Undo(r.Context(), a.Pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "line": line})
}

func (a *API) watching(w http.ResponseWriter, r *http.Request) {
	out, err := ListWatching(r.Context(), a.Pool)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watching": out})
}

func (a *API) trackRecord(w http.ResponseWriter, r *http.Request) {
	out, err := ReadTypes(r.Context(), a.Pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": out, "threshold": ReadThreshold(r.Context(), a.Pool)})
}

func (a *API) cost(w http.ResponseWriter, r *http.Request) {
	v, err := ReadCost(r.Context(), a.Pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	out, err := ListEvents(r.Context(), a.Pool, r.URL.Query().Get("chain"), 200)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

func (a *API) runs(w http.ResponseWriter, r *http.Request) {
	out, err := ListRuns(r.Context(), a.Pool, 30)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (a *API) putType(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AutoAccept *bool `json:"auto_accept"`
		DailyCap   *int  `json:"daily_cap"`
		Confirm    bool  `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "The body is not JSON.")
		return
	}
	if in.AutoAccept != nil && *in.AutoAccept && !in.Confirm {
		writeErr(w, http.StatusConflict, "Letting a type accept itself needs your confirmation.")
		return
	}
	v, err := SetTrust(r.Context(), a.Pool, r.PathValue("type"), in.AutoAccept, in.DailyCap, "you", a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) runNow(w http.ResponseWriter, r *http.Request) {
	res, err := StartRun(r.Context(), a.Pool, "manual", a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

// putSettings switches the lead on or off. On needs the daily cost it was
// shown: the confirm states the cost first, and a stale figure is refused
// with the current one, so the operator never switches it on blind.
func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled        *bool    `json:"enabled"`
		ConfirmCostUSD *float64 `json:"confirm_cost_usd"`
	}
	if err := decode(r, &in); err != nil || in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "Send {\"enabled\": true or false}.")
		return
	}
	ctx := r.Context()
	cfg := ReadConfig(ctx, a.Pool, a.now())
	if *in.Enabled {
		if !cfg.HasBudget {
			writeErr(w, http.StatusConflict, "The Lead has no daily budget in Controls; set one first.")
			return
		}
		if in.ConfirmCostUSD == nil || math.Abs(*in.ConfirmCostUSD-cfg.BudgetUSD) > 0.005 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": fmt.Sprintf("Confirm the daily cost first: up to %s a day.", money(cfg.BudgetUSD)),
				"cost_usd": cfg.BudgetUSD})
			return
		}
	}
	reason := "Lead page: switched off"
	if *in.Enabled {
		reason = fmt.Sprintf("Lead page: switched on after confirming up to %s a day", money(cfg.BudgetUSD))
	}
	if _, _, err := settings.PutKnob(ctx, a.Pool, "lead_enabled", json.RawMessage(strconv.FormatBool(*in.Enabled)), settings.Change{Actor: "you", Reason: reason}); err != nil {
		fail(w, err)
		return
	}
	kind := map[bool]string{true: "enabled", false: "disabled"}[*in.Enabled]
	LogEvent(ctx, a.Pool, "", "", "", kind, "operator", reason, map[string]any{"budget_usd": cfg.BudgetUSD})
	h, err := ReadHeader(ctx, a.Pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}
