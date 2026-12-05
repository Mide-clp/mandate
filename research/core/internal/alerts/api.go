package alerts

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// RegisterRoutes mounts the alert rules and the alert feed. Writes need the
// core's write rule (package authz).
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) {
	a := &api{pool: pool, guard: guard}
	mux.HandleFunc("GET /api/alert-rules", a.listRules)
	mux.HandleFunc("POST /api/alert-rules", a.write(a.createRule))
	mux.HandleFunc("PUT /api/alert-rules/{id}", a.write(a.updateRule))
	mux.HandleFunc("DELETE /api/alert-rules/{id}", a.write(a.deleteRule))
	mux.HandleFunc("GET /api/alerts", a.listAlerts)
	mux.HandleFunc("POST /api/alerts/{id}/ack", a.write(a.ack))
}

type api struct {
	pool  *pgxpool.Pool
	guard *authz.Guard
}

// write applies the core\'s one write rule (package authz) to a handler.
func (a *api) write(next http.HandlerFunc) http.HandlerFunc { return a.guard.Wrap(next) }

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *api) rows(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	rows, err := a.pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) listRules(w http.ResponseWriter, r *http.Request) {
	a.rows(w, r, `select id::text as id, scope, scope_id::text as scope_id, type, params, channel, cooldown_seconds, enabled,
		created_by, created_at from alert_rules order by created_at`)
}

type ruleIn struct {
	Scope           string          `json:"scope"`
	ScopeID         *string         `json:"scope_id"`
	Type            string          `json:"type"`
	Params          json.RawMessage `json:"params"`
	Channel         string          `json:"channel"`
	CooldownSeconds *int            `json:"cooldown_seconds"`
	Enabled         *bool           `json:"enabled"`
}

func (a *api) createRule(w http.ResponseWriter, r *http.Request) {
	var in ruleIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Type == "" {
		writeErr(w, http.StatusBadRequest, "body must be {scope, scope_id?, type, params?, channel?, cooldown_seconds?, enabled?}")
		return
	}
	if in.Scope == "" {
		in.Scope = "global"
	}
	if in.Channel == "" {
		in.Channel = "notify"
	}
	if len(in.Params) == 0 {
		in.Params = json.RawMessage(`{}`)
	}
	cd, en := 0, true
	if in.CooldownSeconds != nil {
		cd = *in.CooldownSeconds
	}
	if in.Enabled != nil {
		en = *in.Enabled
	}
	var id string
	if err := a.pool.QueryRow(r.Context(), `insert into alert_rules (scope, scope_id, type, params, channel, cooldown_seconds, enabled)
		values ($1, $2, $3, $4, $5, $6, $7) returning id::text`, in.Scope, in.ScopeID, in.Type, in.Params, in.Channel, cd, en).Scan(&id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (a *api) updateRule(w http.ResponseWriter, r *http.Request) {
	var in ruleIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	var params any
	if len(in.Params) > 0 {
		params = in.Params
	}
	tag, err := a.pool.Exec(r.Context(), `update alert_rules set params = coalesce($2, params), channel = coalesce(nullif($3, ''), channel),
		cooldown_seconds = coalesce($4, cooldown_seconds), enabled = coalesce($5, enabled) where id = $1`,
		r.PathValue("id"), params, in.Channel, in.CooldownSeconds, in.Enabled)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "rule not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id")})
}

func (a *api) deleteRule(w http.ResponseWriter, r *http.Request) {
	tag, err := a.pool.Exec(r.Context(), `delete from alert_rules where id = $1`, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "rule not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": r.PathValue("id")})
}

func (a *api) listAlerts(w http.ResponseWriter, r *http.Request) {
	open := r.URL.Query().Get("open") == "1"
	a.rows(w, r, `select a.id::text as id, a.rule_id::text as rule_id, a.subject_id::text as subject_id, a.thesis_id::text as thesis_id,
		a.predicate_id, a.dedupe_key, a.severity, a.title, a.body, a.payload, a.created_at, a.delivered_at, a.delivery,
		a.acknowledged_at, r.type as rule_type from alerts a left join alert_rules r on r.id = a.rule_id
		where (not $1 or a.acknowledged_at is null) order by a.created_at desc limit 200`, open)
}

func (a *api) ack(w http.ResponseWriter, r *http.Request) {
	tag, err := a.pool.Exec(r.Context(), `update alerts set acknowledged_at = coalesce(acknowledged_at, now()) where id = $1`, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "alert not found")
		return
	}
	notify.DoneForAlert(r.Context(), a.pool, r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "acknowledged": true})
}
