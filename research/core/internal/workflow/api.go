package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// RegisterRoutes adds the workflow, gate, proposal and retro routes. Add it
// to api.Server.Handler with `workflow.RegisterRoutes(mux, s.pool, s.guard)`.
// Writes follow the core's write rule (package authz).
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) {
	store := NewPGStore(pool)
	registerRoutes(mux, store, store, guard, func(ctx context.Context) (*Engine, error) {
		return NewEngine(ctx, Deps{Store: store})
	})
}

type workflowAPI struct {
	store  Store
	list   Lister
	guard  *authz.Guard
	newEng func(context.Context) (*Engine, error)

	mu  sync.Mutex
	eng *Engine
}

func registerRoutes(mux *http.ServeMux, store Store, list Lister, guard *authz.Guard, newEng func(context.Context) (*Engine, error)) *workflowAPI {
	a := &workflowAPI{store: store, list: list, guard: guard, newEng: newEng}
	mux.HandleFunc("GET /api/workflows", a.definitions)
	mux.HandleFunc("GET /api/workflows/runs", a.listRuns)
	mux.HandleFunc("GET /api/workflows/runs/{id}", a.getRun)
	mux.HandleFunc("POST /api/workflows/runs/{id}/topup", a.write(a.topUp))
	mux.HandleFunc("POST /api/workflows/{name}/runs", a.write(a.start))
	mux.HandleFunc("GET /api/gates", a.listGates)
	mux.HandleFunc("PUT /api/gates/{id}", a.write(a.decide))
	mux.HandleFunc("GET /api/proposals", a.listProposals)
	mux.HandleFunc("POST /api/proposals", a.write(a.createProposal))
	mux.HandleFunc("GET /api/retro/metrics", a.retroMetrics)
	mux.HandleFunc("GET /api/retro/outcomes", a.retroOutcomes)
	return a
}

// engine is built on first use, so a definition error surfaces as a 503
// on the routes that need it rather than at registration.
func (a *workflowAPI) engine(ctx context.Context) (*Engine, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng != nil {
		return a.eng, nil
	}
	e, err := a.newEng(ctx)
	if err != nil {
		return nil, err
	}
	a.eng = e
	return e, nil
}

// write applies the core\'s one write rule (package authz) to a handler.
func (a *workflowAPI) write(next http.HandlerFunc) http.HandlerFunc { return a.guard.Wrap(next) }

func (a *workflowAPI) definitions(w http.ResponseWriter, r *http.Request) {
	e, err := a.engine(r.Context())
	if err != nil {
		jsonErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	var out []*Definition
	for _, n := range e.reg.Names() {
		d, _ := e.reg.Get(n)
		out = append(out, d)
	}
	jsonOut(w, http.StatusOK, out)
}

func (a *workflowAPI) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := a.list.ListRuns(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("name"), limitParam(r, 50))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOut(w, http.StatusOK, runs)
}

// RunDetail is a run with its stage runs and gates, for the console's stage
// strip.
type RunDetail struct {
	Run       Run        `json:"run"`
	StageRuns []StageRun `json:"stage_runs"`
	Gates     []Gate     `json:"gates"`
}

func (a *workflowAPI) getRun(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	run, err := a.store.GetRun(ctx, r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		jsonErr(w, http.StatusNotFound, "no such run")
		return
	}
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	srs, err := a.store.StageRuns(ctx, run.ID)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	gates, err := a.store.GatesForRun(ctx, run.ID)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOut(w, http.StatusOK, RunDetail{Run: run, StageRuns: srs, Gates: gates})
}

func (a *workflowAPI) start(w http.ResponseWriter, r *http.Request) {
	var req StartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, "body must be JSON with subject, subject_id or proposal_id")
		return
	}
	e, err := a.engine(r.Context())
	if err != nil {
		jsonErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	run, err := e.Start(r.Context(), r.PathValue("name"), req)
	if err != nil {
		jsonErr(w, statusFor(err), err.Error())
		return
	}
	jsonOut(w, http.StatusCreated, run)
}

func (a *workflowAPI) topUp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		USD  float64 `json:"usd"`
		Note string  `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonErr(w, http.StatusBadRequest, "body must be JSON with usd")
		return
	}
	e, err := a.engine(r.Context())
	if err != nil {
		jsonErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	run, err := e.TopUp(r.Context(), r.PathValue("id"), body.USD, "console", body.Note)
	if err != nil {
		jsonErr(w, statusFor(err), err.Error())
		return
	}
	jsonOut(w, http.StatusOK, run)
}

func (a *workflowAPI) listGates(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	} else if status == "all" {
		status = ""
	}
	gates, err := a.list.ListGates(r.Context(), status, limitParam(r, 100))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOut(w, http.StatusOK, gates)
}

// decide is PUT /api/gates/{id} with {"decision": "approve"|"reject",
// "note": "...", "usd": n}; usd is the amount for a top-up gate.
func (a *workflowAPI) decide(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision string  `json:"decision"`
		Note     string  `json:"note"`
		USD      float64 `json:"usd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonErr(w, http.StatusBadRequest, "body must be JSON with decision")
		return
	}
	var approve bool
	switch body.Decision {
	case "approve", "approved":
		approve = true
	case "reject", "rejected":
	default:
		jsonErr(w, http.StatusBadRequest, "decision must be approve or reject")
		return
	}
	e, err := a.engine(r.Context())
	if err != nil {
		jsonErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	g, err := e.DecideGate(r.Context(), r.PathValue("id"), approve, body.USD, "console", body.Note)
	if err != nil {
		jsonErr(w, statusFor(err), err.Error())
		return
	}
	jsonOut(w, http.StatusOK, g)
}

func (a *workflowAPI) listProposals(w http.ResponseWriter, r *http.Request) {
	ps, err := a.list.ListProposals(r.Context(), r.URL.Query().Get("status"), limitParam(r, 100))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOut(w, http.StatusOK, ps)
}

func (a *workflowAPI) createProposal(w http.ResponseWriter, r *http.Request) {
	var m map[string]any
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		jsonErr(w, http.StatusBadRequest, "body must be a JSON proposal")
		return
	}
	p, err := proposalFrom(m, "manual", "")
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := a.store.CreateProposal(r.Context(), p)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.store.Emit(r.Context(), events.ActorYou, events.Proposed, "workflow.proposed", "proposal", created.ID, map[string]any{
		"title": created.Title, "metric": created.Metric, "expected_delta": created.ExpectedDelta, "change_kind": created.ChangeKind, "source": created.Source})
	jsonOut(w, http.StatusCreated, created)
}

// retroMetrics is the calibration numbers: retro.Metrics over every graded
// outcome at the horizon, and over the train and held-out halves.
func (a *workflowAPI) retroMetrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	horizon := 30
	if h, err := strconv.Atoi(r.URL.Query().Get("horizon")); err == nil && (h == 7 || h == 30 || h == 90) {
		horizon = h
	}
	graded, err := a.store.RetroOutcomes(ctx, horizon)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{"horizon_days": horizon, "all": retro.Metrics(graded)}
	var train, held []retro.Graded
	items, err := a.store.EvalItems(ctx, "")
	if err == nil && horizon == 30 {
		tr, he := SplitItems(items)
		for _, it := range tr {
			train = append(train, it.Outcome)
		}
		for _, it := range he {
			held = append(held, it.Outcome)
		}
		out["train"], out["heldout"] = retro.Metrics(train), retro.Metrics(held)
	} else if err != nil {
		log.Printf("workflow: retro metrics: eval items: %v", err)
	}
	jsonOut(w, http.StatusOK, out)
}

func (a *workflowAPI) retroOutcomes(w http.ResponseWriter, r *http.Request) {
	horizon, _ := strconv.Atoi(r.URL.Query().Get("horizon"))
	rows, err := a.list.OutcomeRows(r.Context(), horizon, limitParam(r, 200))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOut(w, http.StatusOK, rows)
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrRefused):
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func limitParam(r *http.Request, def int) int {
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 1000 {
		return n
	}
	return def
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	jsonOut(w, code, map[string]string{"error": msg})
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
