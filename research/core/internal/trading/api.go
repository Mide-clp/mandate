package trading

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/confirm"
)

// RegisterRoutes adds the trading API to the core's mux. Writes need the
// core's write rule (package authz: the bearer token or a signed-in console); reads do not.
// Every id is text; every reply is JSON.
//
// Three commits also need a confirm token from GET /api/confirm/{action}
// in the X-Confirm-Token header (package confirm): halting trading (PUT
// /api/trading/halt with value true), raising the trading budget (POST
// /api/trading/policy/versions when max_position_sol, max_exposure_sol or
// daily_loss_sol rises) and moving to live (PUT /api/trading/policy/mode
// with mode live). The confirm store is shared with the core API, which
// serves the GET. A nil store refuses those commits outright.
//
// In core/internal/api/server.go, after the existing routes:
//
//	trading.RegisterRoutes(mux, s.pool, s.guard, s.confirms)
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard, confirms *confirm.Store) {
	a := &api{pool: pool, guard: guard, jup: clients.NewJupiter(clients.JupiterKeyFromEnv()), confirms: confirms}
	mux.HandleFunc("GET /api/trading/policy", a.getPolicy)
	mux.HandleFunc("GET /api/trading/policy/versions", a.listVersions)
	mux.HandleFunc("POST /api/trading/policy/versions", a.write(a.insertVersion))
	mux.HandleFunc("GET /api/trading/policy/gate", a.getGate)
	mux.HandleFunc("PUT /api/trading/policy/mode", a.write(a.setMode))
	mux.HandleFunc("GET /api/trading/authorizations", a.listAuthorizations)
	mux.HandleFunc("GET /api/trading/authorizations/{id}", a.getAuthorization)
	mux.HandleFunc("POST /api/trading/authorizations/{id}/veto", a.write(a.veto))
	mux.HandleFunc("POST /api/trading/authorizations/{id}/accept", a.write(a.acceptPrompt))
	mux.HandleFunc("POST /api/trading/authorizations/{id}/dismiss", a.write(a.dismissPrompt))
	mux.HandleFunc("POST /api/trading/promote", a.write(a.promote))
	mux.HandleFunc("GET /api/trading/positions", a.listPositions)
	mux.HandleFunc("GET /api/trading/orders", a.listOrders)
	mux.HandleFunc("GET /api/trading/fills", a.listFills)
	mux.HandleFunc("GET /api/trading/risk-events", a.listRiskEvents)
	mux.HandleFunc("GET /api/trading/profit", a.profit)
	mux.HandleFunc("GET /api/trading/halt", a.getHalt)
	mux.HandleFunc("PUT /api/trading/halt", a.write(a.setHalt))
}

type api struct {
	pool     *pgxpool.Pool
	guard    *authz.Guard
	jup      *clients.Jupiter
	confirms *confirm.Store
}

// redeem spends the request's confirm token for action and binding. On
// failure it writes 428 with the sentence that says what to do and returns
// false.
func (a *api) redeem(w http.ResponseWriter, r *http.Request, action, binding, query string) bool {
	if a.confirms == nil {
		writeErr(w, http.StatusServiceUnavailable, "no confirm store configured; this change is disabled")
		return false
	}
	err := a.confirms.Redeem(r.Header.Get(confirm.Header), action, binding)
	if err == nil {
		return true
	}
	path := "/api/confirm/" + action + query
	writeJSON(w, http.StatusPreconditionRequired, map[string]any{
		"error":   "This change needs confirming: read GET " + path + " first and send its confirm_token in the " + confirm.Header + " header (" + err.Error() + ").",
		"confirm": path,
		"action":  action,
	})
	return false
}

// write applies the core's one write rule (package authz) to a handler.
func (a *api) write(next http.HandlerFunc) http.HandlerFunc { return a.guard.Wrap(next) }

func (a *api) getPolicy(w http.ResponseWriter, r *http.Request) {
	pv, err := ActivePolicy(r.Context(), a.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policy": pv, "registered": policy.Versions(), "defaults": policy.DefaultParams()})
}

func (a *api) listVersions(w http.ResponseWriter, r *http.Request) {
	a.rows(w, r, `select id::text, version, params, mode, active, activated_at, live_since, paper_gate, author, note, created_at from policy_versions order by created_at desc limit 100`)
}

func (a *api) insertVersion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version string          `json:"version"`
		Params  json.RawMessage `json:"params"`
		Author  string          `json:"author"`
		Note    string          `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {version?: string, params: object, author?: string, note?: string}")
		return
	}
	if in.Version == "" {
		in.Version = policy.Latest
	}
	params, err := OverlayParams(policy.DefaultParams(), in.Params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "params: "+err.Error())
		return
	}
	if in.Author == "" {
		in.Author = "console"
	}
	active, err := ActivePolicy(r.Context(), a.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	next := CapsOf(params)
	if len(CapsOf(active.Params).Raised(next)) > 0 && !a.redeem(w, r, confirm.Budget, next.Binding(), next.Query()) {
		return
	}
	pv, err := InsertPolicyVersion(r.Context(), a.pool, in.Version, params, in.Author, in.Note)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	emit(r.Context(), a.pool, "You", "", "trading.policy", "policy_version", pv.ID, map[string]any{"version": pv.Version, "mode": pv.Mode, "note": in.Note, "actor": "console"})
	writeJSON(w, http.StatusCreated, pv)
}

// OverlayParams decodes a partial params object over a base, so a version
// can be inserted by naming only the parameters that change.
func OverlayParams(base policy.Params, raw json.RawMessage) (policy.Params, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return base, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&base); err != nil {
		return base, err
	}
	return base, nil
}

func (a *api) getGate(w http.ResponseWriter, r *http.Request) {
	report, pv, err := PaperGate(r.Context(), a.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"gate": report, "policy": pv})
}

func (a *api) setMode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Mode != "paper" && in.Mode != "live") {
		writeErr(w, http.StatusBadRequest, "body must be {mode: paper|live, note?: string}")
		return
	}
	if in.Mode == "live" {
		active, err := ActivePolicy(r.Context(), a.pool)
		if err != nil {
			writeDBErr(w, err)
			return
		}
		if !a.redeem(w, r, confirm.Live, active.ID, "") {
			return
		}
	}
	pv, report, err := SetMode(r.Context(), a.pool, in.Mode, "console", in.Note)
	if err != nil {
		code := http.StatusInternalServerError
		if report != nil && !report.Passed {
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"error": err.Error(), "gate": report, "policy": pv})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policy": pv, "gate": report})
}

func (a *api) listAuthorizations(w http.ResponseWriter, r *http.Request) {
	limit := limitParam(r, 100)
	q := `select a.id::text, a.policy_version_id::text, a.policy_code, a.report_id::text, a.subject_id::text, s.name as subject_name, s.identifier as mint,
			a.decision, a.manual, a.actor, a.mode, a.size_sol, a.score_total, a.confidence, a.reasons, a.gates, a.components, a.quote, a.veto, a.veto_reason, a.vetoed_at, a.created_at,
			a.prompt_status, a.prompt_decided_at, a.prompt_authorization_id::text as prompt_authorization_id,
			(select o.id::text from orders o where o.authorization_id = a.id and o.side = 'buy' order by o.created_at desc limit 1) as order_id,
			(select o.status from orders o where o.authorization_id = a.id and o.side = 'buy' order by o.created_at desc limit 1) as order_status
		from authorizations a left join subjects s on s.id = a.subject_id`
	args := []any{}
	if d := r.URL.Query().Get("decision"); d != "" {
		q += ` where a.decision = $1`
		args = append(args, d)
	}
	q += ` order by a.created_at desc limit ` + strconv.Itoa(limit)
	a.rows(w, r, q, args...)
}

func (a *api) getAuthorization(w http.ResponseWriter, r *http.Request) {
	a.row(w, r, `select a.*, a.id::text as id, a.policy_version_id::text as policy_version_id, a.report_id::text as report_id, a.subject_id::text as subject_id,
		(select json_agg(o order by o.created_at) from (select id::text, side, venue, mode, status, amount_in_sol, sell_pct, reason, signature, error, created_at, filled_at from orders where authorization_id = a.id) o) as orders
		from authorizations a where a.id = $1`, r.PathValue("id"))
}

func (a *api) veto(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	res, err := Veto(r.Context(), a.pool, r.PathValue("id"), "console", in.Reason)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// acceptPrompt is Accept on the promoter's prompt: the operator's own
// manual authorization of the same report (AcceptPrompt).
func (a *api) acceptPrompt(w http.ResponseWriter, r *http.Request) {
	out, err := AcceptPrompt(r.Context(), a.pool, a.jup, r.PathValue("id"), "console")
	if err != nil {
		promptErr(w, err)
		return
	}
	code := http.StatusOK
	if out.Decision.Promote() {
		code = http.StatusCreated
	}
	writeJSON(w, code, out)
}

func (a *api) dismissPrompt(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if err := DismissPrompt(r.Context(), a.pool, r.PathValue("id"), "console", in.Reason); err != nil {
		promptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authorization_id": r.PathValue("id"), "prompt_status": "dismissed"})
}

func promptErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrPromptClosed):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, "authorization not found")
	case errors.Is(err, ErrNotTradeable):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusBadGateway, err.Error())
	}
}

func (a *api) promote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReportID string `json:"report_id"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ReportID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {report_id: string, reason?: string}")
		return
	}
	out, err := Authorize(r.Context(), a.pool, a.jup, in.ReportID, &Manual{Actor: "console", Reason: in.Reason})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotTradeable):
			writeErr(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, pgx.ErrNoRows):
			writeErr(w, http.StatusNotFound, "report not found")
		default:
			writeErr(w, http.StatusBadGateway, err.Error())
		}
		return
	}
	code := http.StatusOK
	if out.Decision.Promote() {
		code = http.StatusCreated
	}
	writeJSON(w, code, out)
}

func (a *api) listPositions(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	q := `select p.id::text, p.subject_id::text, s.name as subject_name, p.mint, p.symbol, p.mode, p.policy_version_id::text, p.venue, p.quantity::text, p.decimals,
			p.cost_sol, p.average_cost_sol, p.highest_price_sol, p.last_price_sol, p.last_checked_at, p.tp_stage, p.realised_sol, p.status, p.exit_reason, p.opened_at, p.first_fill_at, p.closed_at,
			case when p.average_cost_sol > 0 and p.last_price_sol is not null then ((p.last_price_sol - p.average_cost_sol) / p.average_cost_sol * 100)::numeric(10,2) end as pnl_pct
		from positions p left join subjects s on s.id = p.subject_id`
	args := []any{}
	switch status {
	case "":
		q += ` where p.status <> 'closed'`
	case "all":
	default:
		q += ` where p.status = $1`
		args = append(args, status)
	}
	q += ` order by p.opened_at desc limit ` + strconv.Itoa(limitParam(r, 200))
	a.rows(w, r, q, args...)
}

func (a *api) listOrders(w http.ResponseWriter, r *http.Request) {
	q := `select id::text, authorization_id::text, position_id::text, side, venue, mode, mint, decimals, amount_in::text, amount_in_sol, sell_pct, expected_out::text, min_out::text,
			slippage_bps, reason, status, request_id, signature, error, attempts, claimed_by, claimed_at, submitted_at, filled_at, created_at, updated_at from orders`
	args := []any{}
	if s := r.URL.Query().Get("status"); s != "" {
		q += ` where status = $1`
		args = append(args, s)
	}
	q += ` order by created_at desc limit ` + strconv.Itoa(limitParam(r, 200))
	a.rows(w, r, q, args...)
}

func (a *api) listFills(w http.ResponseWriter, r *http.Request) {
	a.rows(w, r, `select id, order_id::text, position_id::text, mode, side, mint, amount_in::text, amount_out::text, amount_in_sol, amount_out_sol, price_sol, fee_sol, realised_sol,
		slot, signature, source, modelled_slippage_bps, quoted_out::text, reconciled_at, reconciled_out::text, reconciled_within, filled_at
		from fills order by filled_at desc limit `+strconv.Itoa(limitParam(r, 200)))
}

func (a *api) listRiskEvents(w http.ResponseWriter, r *http.Request) {
	a.rows(w, r, `select id, position_id::text, order_id::text, kind, pnl_pct, price_sol, highest_price_sol, stage, detail, ts from risk_events order by ts desc limit `+strconv.Itoa(limitParam(r, 200)))
}

func (a *api) profit(w http.ResponseWriter, r *http.Request) {
	pv, err := ActivePolicy(r.Context(), a.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	days, err := many(r.Context(), a.pool, `select mode, day, profit_sol, realised_sol, fees_sol, buys, sells from trading_daily_profit order by day desc, mode limit 60`)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	var today float64
	_ = a.pool.QueryRow(r.Context(), `select coalesce((select profit_sol::float8 from trading_daily_profit where mode = $1 and day = (now() at time zone 'utc')::date), 0)`, pv.Mode).Scan(&today)
	writeJSON(w, http.StatusOK, map[string]any{"mode": pv.Mode, "today_sol": today, "daily_loss_cap_sol": pv.Params.DailyLossSOL, "days": days})
}

// getHalt returns the trading_halt setting, the kill switch and whether
// trading is halted by either.
func (a *api) getHalt(w http.ResponseWriter, r *http.Request) {
	h, err := ReadHalt(r.Context(), a.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trading_halt": h.TradingHalt, "kill_switch": h.KillSwitch, "halted": h.On(), "reason": h.Reason()})
}

func (a *api) setHalt(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value  *bool  `json:"value"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Value == nil {
		writeErr(w, http.StatusBadRequest, "body must be {value: bool, reason?: string}")
		return
	}
	// Halting needs the confirm step; lifting the halt does not (it is the
	// same as the resume of the kill switch, which has no token either).
	if *in.Value && !a.redeem(w, r, confirm.Halt, "", "") {
		return
	}
	if err := SetHalt(r.Context(), a.pool, *in.Value, "You", in.Reason); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trading_halt": *in.Value})
}

// helpers, the same shape as core/internal/api so the console sees one API

func limitParam(r *http.Request, def int) int {
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 1000 {
		return n
	}
	return def
}

func many(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if out == nil {
		out = []map[string]any{}
	}
	return out, err
}

func (a *api) rows(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	out, err := many(r.Context(), a.pool, sql, args...)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) row(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	rows, err := a.pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	out, err := pgx.CollectOneRow(rows, pgx.RowToMap)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func writeDBErr(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeErr(w, http.StatusInternalServerError, err.Error())
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
