package settings

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

func logf(format string, args ...any) { log.Printf(format, args...) }

// API serves /api/settings/*. Writes go through the core's bearer token
// check (api.Server.auth) like every other write.
type API struct {
	Pool    *pgxpool.Pool
	Catalog *Catalog
}

// RegisterRoutes adds the settings routes to mux.
func (a *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings/catalog", a.getCatalog)
	mux.HandleFunc("POST /api/settings/catalog/refresh", a.refreshCatalog)
	mux.HandleFunc("POST /api/settings/catalog/seen", a.catalogSeen)
	mux.HandleFunc("GET /api/settings/policy", a.getPolicy)
	mux.HandleFunc("PUT /api/settings/policy", a.putPolicy)
	mux.HandleFunc("GET /api/settings/policy/resolved", a.getResolved)
	mux.HandleFunc("GET /api/settings/policy/versions", a.getVersions)
	mux.HandleFunc("GET /api/settings/policy/sizes", a.getSizes)
	mux.HandleFunc("POST /api/settings/policy/preview", a.previewPolicy)
	mux.HandleFunc("POST /api/settings/policy/bulk", a.bulkPolicy)
	mux.HandleFunc("GET /api/settings/providers", a.getProviders)
	mux.HandleFunc("GET /api/settings/providers/{id}", a.getProvider)
	mux.HandleFunc("PUT /api/settings/providers/{id}", a.putProvider)
	mux.HandleFunc("GET /api/settings/budgets", a.getBudgets)
	mux.HandleFunc("PUT /api/settings/budgets", a.putBudgets)
	mux.HandleFunc("GET /api/settings/prices", a.getPrices)
	mux.HandleFunc("GET /api/settings/prices/{provider}/{model}", a.getPriceHistory)
	mux.HandleFunc("PUT /api/settings/prices/{provider}/{model}", a.putPrice)
	mux.HandleFunc("GET /api/settings/knobs", a.getKnobs)
	mux.HandleFunc("PUT /api/settings/knobs/{key}", a.putKnob)
	mux.HandleFunc("GET /api/settings/history", a.getHistory)
	mux.HandleFunc("POST /api/settings/history/{id}/revert", a.revert)
	mux.HandleFunc("GET /api/settings/gate", a.getGate)
	mux.HandleFunc("PUT /api/settings/gate", a.putGate)
	mux.HandleFunc("POST /api/settings/gate/preview", a.previewGate)
	mux.HandleFunc("GET /api/settings/trading", a.getTrading)
	mux.HandleFunc("PUT /api/settings/trading", a.putTrading)
	mux.HandleFunc("GET /api/settings/research-team", a.getTeam)
	mux.HandleFunc("GET /api/settings/connections", a.getConnections)
	mux.HandleFunc("GET /api/settings/export", a.export)
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var pr *PolicyRefusal
	if errors.As(err, &pr) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": pr.Msg, "problems": pr.Problems})
		return
	}
	var r *Refusal
	if errors.As(err, &r) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": r.Msg})
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
		return
	}
	log.Printf("settings: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "database error"})
}

// envelope is what every write answers: the audit id (so the page can
// offer Undo, which is a revert of that id) and the new value.
func written(w http.ResponseWriter, id int64, v any) {
	writeJSON(w, http.StatusOK, map[string]any{"audit_id": id, "value": v})
}

// changeFrom reads the optional actor and reason from a body's envelope.
type meta struct {
	Actor  string `json:"actor"`
	Reason string `json:"reason"`
}

func (m meta) change() Change { return Change{Actor: m.Actor, Reason: m.Reason} }

func decode(r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(into); err != nil {
		return refuse("The request body could not be read as JSON.")
	}
	return nil
}

// emit narrates a settings change on the tape (routing only; no verb).
func (a *API) emit(ctx context.Context, area, key string, id int64, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	payload["area"], payload["key"], payload["audit_id"] = area, key, id
	events.Emit(ctx, a.Pool, "settings.changed", "settings", key, payload)
}

// --- catalog ---

// CatalogRow is one model for the Models section.
type CatalogRow struct {
	Provider     string         `json:"provider"`
	Model        string         `json:"model"`
	DisplayName  *string        `json:"display_name"`
	Line         *string        `json:"line"`
	MaxInput     *int64         `json:"max_input_tokens"`
	MaxOutput    *int64         `json:"max_output_tokens"`
	Capabilities map[string]any `json:"capabilities"`
	Lifecycle    string         `json:"lifecycle"`
	DeprecatedAt *time.Time     `json:"deprecated_at"`
	RetiresAt    *time.Time     `json:"retires_at"`
	FirstSeen    time.Time      `json:"first_seen"`
	LastSeen     time.Time      `json:"last_seen"`
	Source       string         `json:"source"`
	Listed       bool           `json:"listed"`
	Price        *PriceRow      `json:"price"`
	New          bool           `json:"new"`
	RetiringSoon bool           `json:"retiring_soon"`
	Usable       bool           `json:"usable"`
	Why          string         `json:"why,omitempty"`
	InPolicy     []string       `json:"in_policy"`
}

func (a *API) getCatalog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out, seenAt, err := CatalogRows(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	newCount, retiring := 0, 0
	for _, m := range out {
		if m.New {
			newCount++
		}
		if m.RetiringSoon {
			retiring++
		}
	}
	views, _ := ProviderViews(ctx, a.Pool)
	writeJSON(w, http.StatusOK, map[string]any{"models": out, "seen_at": seenAt, "new": newCount, "retiring_soon": retiring,
		"providers": views, "tasks": Tasks})
}

// CatalogRows lists every model with its price and badges.
func CatalogRows(ctx context.Context, pool *pgxpool.Pool) ([]CatalogRow, *time.Time, error) {
	var seenAt *time.Time
	if raw, ok := knobs.Raw(ctx, pool, "catalog_seen_at"); ok {
		var t time.Time
		if json.Unmarshal(raw, &t) == nil {
			seenAt = &t
		}
	}
	prices, err := CurrentPrices(ctx, pool)
	if err != nil {
		return nil, nil, err
	}
	used := map[string][]string{}
	if v, err := Active(ctx, pool); err == nil {
		for _, t := range v.Policy {
			info, _ := taskInfo(t.Task)
			for _, e := range t.Entries {
				k := e.Provider + "/" + e.Model
				if !contains(used[k], info.Label) {
					used[k] = append(used[k], info.Label)
				}
			}
		}
	}
	rows, err := pool.Query(ctx, `select provider, model, display_name, line, max_input_tokens, max_output_tokens, capabilities,
		lifecycle, deprecated_at, retires_at, first_seen, last_seen, source, listed from model_catalog
		order by provider, listed desc, coalesce(line, ''), model`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []CatalogRow{}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	if seenAt != nil {
		cutoff = *seenAt
	}
	for rows.Next() {
		var m CatalogRow
		var caps []byte
		if err := rows.Scan(&m.Provider, &m.Model, &m.DisplayName, &m.Line, &m.MaxInput, &m.MaxOutput, &caps, &m.Lifecycle,
			&m.DeprecatedAt, &m.RetiresAt, &m.FirstSeen, &m.LastSeen, &m.Source, &m.Listed); err != nil {
			return nil, nil, err
		}
		m.Capabilities = map[string]any{}
		_ = json.Unmarshal(caps, &m.Capabilities)
		if p, ok := prices[m.Provider+"/"+m.Model]; ok {
			pc := p
			m.Price = &pc
		}
		m.New = m.Source == "api" && m.FirstSeen.After(cutoff)
		m.RetiringSoon = m.Lifecycle == "deprecated" || (m.RetiresAt != nil && m.RetiresAt.Before(time.Now().Add(60*24*time.Hour)))
		m.InPolicy = used[m.Provider+"/"+m.Model]
		if m.InPolicy == nil {
			m.InPolicy = []string{}
		}
		switch {
		case m.Lifecycle == "retired":
			m.Why = "retired by the service"
		case m.Source == "api" && !m.Listed:
			m.Why = "no longer listed by the service"
		case m.Price == nil:
			m.Why = "add a price to use it"
		default:
			m.Usable = true
		}
		out = append(out, m)
	}
	return out, seenAt, rows.Err()
}

func (a *API) refreshCatalog(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider != "" && !knownProvider(provider) {
		writeErr(w, refuse("There is no AI service called "+provider+"."))
		return
	}
	res := a.Catalog.Refresh(r.Context(), provider, false)
	writeJSON(w, http.StatusOK, map[string]any{"results": res})
}

func (a *API) catalogSeen(w http.ResponseWriter, r *http.Request) {
	b, _ := json.Marshal(time.Now().UTC())
	if _, err := a.Pool.Exec(r.Context(), `insert into settings (key, value) values ('catalog_seen_at', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, b); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"seen_at": time.Now().UTC()})
}

// --- policy ---

func (a *API) getPolicy(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	v, err := Active(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	st, err := LoadState(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	// The fields the earlier Tune screen reads (source, tasks, providers,
	// tier_share) stay, beside the version.
	providers := []map[string]any{}
	for _, name := range Providers {
		p := st.Providers[name]
		key := map[string]string{"present": "mounted", "missing": "missing"}[p.Key]
		if key == "" {
			key = "unknown"
		}
		providers = append(providers, map[string]any{"provider": name, "usable": p.Usable, "available": p.State != "cooldown",
			"enabled": p.Enabled, "state": p.State, "reason": p.Why, "cooldown_until": p.CooldownUntil, "key": key, "last_call": p.LastSuccess})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source": "database", "file": "", "file_error": "", "updated_at": v.CreatedAt, "version": v,
		"tasks": v.Policy, "providers": providers, "tier_share": st.TierShare, "task_info": Tasks, "tiers": Tiers,
		"presets": Presets,
	})
}

type policyBody struct {
	meta
	Policy json.RawMessage `json:"policy"`
	Value  json.RawMessage `json:"value"`
	Note   string          `json:"note"`
}

func (b policyBody) raw() json.RawMessage {
	if len(b.Policy) > 0 {
		return b.Policy
	}
	return b.Value
}

func (a *API) putPolicy(w http.ResponseWriter, r *http.Request) {
	var in policyBody
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	p, err := ParsePolicy(in.raw())
	if err != nil {
		writeErr(w, err)
		return
	}
	id, v, err := SavePolicy(r.Context(), a.Pool, p, "console", in.Note, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaPolicy, "model_policy", id, map[string]any{"version": v.ID})
	written(w, id, v)
}

func (a *API) getResolved(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	v, err := Active(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	st, err := LoadState(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v.ID, "share_left": st.ShareLeft, "jobs": Resolve(ctx, a.Pool, v.Policy, st)})
}

func (a *API) getVersions(w http.ResponseWriter, r *http.Request) {
	vs, err := Versions(r.Context(), a.Pool, 50)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, vs)
}

// preview answers what a proposal would do, without saving it.
func (a *API) preview(ctx context.Context, p Policy) (map[string]any, error) {
	probs, err := Validate(ctx, a.Pool, p)
	if err != nil {
		return nil, err
	}
	st, err := LoadState(ctx, a.Pool)
	if err != nil {
		return nil, err
	}
	return map[string]any{"policy": p, "problems": probs, "valid": len(probs) == 0, "jobs": Resolve(ctx, a.Pool, p, st)}, nil
}

func (a *API) previewPolicy(w http.ResponseWriter, r *http.Request) {
	var in policyBody
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	p, err := ParsePolicy(in.raw())
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := a.preview(r.Context(), p)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) bulkPolicy(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Action       string `json:"action"` // switch, cheapest, preset
		FromProvider string `json:"from_provider"`
		FromModel    string `json:"from_model"`
		ToProvider   string `json:"to_provider"`
		ToModel      string `json:"to_model"`
		Preset       string `json:"preset"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	v, err := Active(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	var p Policy
	switch in.Action {
	case "switch":
		if in.FromModel == "" || in.ToModel == "" {
			writeErr(w, refuse("Pick the model to replace and the model to use instead."))
			return
		}
		if err := modelUsable(ctx, a.Pool, in.ToProvider, in.ToModel); err != nil {
			writeErr(w, err)
			return
		}
		p = SwitchModel(v.Policy, in.FromProvider, in.FromModel, in.ToProvider, in.ToModel)
	case "cheapest":
		p, err = Cheapest(ctx, a.Pool, v.Policy)
	case "preset":
		p, err = Preset(ctx, a.Pool, in.Preset, v.Policy)
	default:
		err = refuse("The action must be switch, cheapest or preset.")
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := a.preview(ctx, p)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- providers ---

func (a *API) getProviders(w http.ResponseWriter, r *http.Request) {
	views, err := ProviderViews(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views)
}

func (a *API) getProvider(w http.ResponseWriter, r *http.Request) {
	views, err := ProviderViews(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, v := range views {
		if v.Provider == r.PathValue("id") {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeErr(w, pgx.ErrNoRows)
}

func (a *API) putProvider(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		ProviderInput
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	name := r.PathValue("id")
	id, v, err := PutProvider(r.Context(), a.Pool, name, in.ProviderInput, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaProvider, name, id, map[string]any{"enabled": v.Enabled})
	out := map[string]any{"audit_id": id, "value": v, "all_off": false}
	if AllOff(r.Context(), a.Pool) {
		out["all_off"], out["note"] = true, NoAI
	}
	writeJSON(w, http.StatusOK, out)
}

// --- budgets ---

func (a *API) getBudgets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	b, err := GetBudgets(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	spend, err := SpendNow(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"budgets": b, "spend": spend})
}

func (a *API) putBudgets(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		BudgetsInput
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	id, b, err := PutBudgets(r.Context(), a.Pool, in.BudgetsInput, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaBudgets, "budgets", id, nil)
	written(w, id, b)
}

// --- prices ---

func (a *API) getPrices(w http.ResponseWriter, r *http.Request) {
	m, err := CurrentPrices(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]PriceRow, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"prices": out, "tiers": requiredTiers, "optional_tiers": optionalTiers})
}

func (a *API) getPriceHistory(w http.ResponseWriter, r *http.Request) {
	out, err := PriceHistory(r.Context(), a.Pool, r.PathValue("provider"), r.PathValue("model"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) putPrice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		PriceInput
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	provider, model := r.PathValue("provider"), r.PathValue("model")
	id, row, err := PutPrice(r.Context(), a.Pool, provider, model, in.PriceInput, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaPrice, provider+"/"+model, id, nil)
	written(w, id, row)
}

// --- knobs ---

func (a *API) getKnobs(w http.ResponseWriter, r *http.Request) {
	out, err := Knobs(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": out})
}

func (a *API) putKnob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		Value json.RawMessage `json:"value"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	key := r.PathValue("key")
	id, v, err := PutKnob(r.Context(), a.Pool, key, in.Value, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaKnob, key, id, nil)
	written(w, id, v)
}

// --- history ---

func (a *API) getHistory(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := History(r.Context(), a.Pool, r.URL.Query().Get("area"), before, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) revert(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, refuse("That is not a change number."))
		return
	}
	row, err := GetAudit(ctx, a.Pool, n)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in meta
	_ = json.NewDecoder(r.Body).Decode(&in)
	c := Change{Actor: in.Actor, Reason: strings.TrimSpace("Undo of change " + strconv.FormatInt(n, 10) + ". " + in.Reason), RevertedFrom: &n}
	id, err := a.Revert(ctx, row, c)
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(ctx, row.Area, row.Key, id, map[string]any{"reverted_from": n})
	writeJSON(w, http.StatusOK, map[string]any{"audit_id": id, "reverted_from": n})
}

// Revert writes a change's old value back as a new change.
func (a *API) Revert(ctx context.Context, row *AuditRow, c Change) (int64, error) {
	switch row.Area {
	case AreaKnob:
		id, _, err := PutKnob(ctx, a.Pool, row.Key, row.OldValue, c)
		return id, err
	case AreaBudgets:
		return restoreBudgets(ctx, a.Pool, row.OldValue, c)
	case AreaProvider:
		return restoreProvider(ctx, a.Pool, row.Key, row.OldValue, c)
	case AreaPolicy:
		return restorePolicy(ctx, a.Pool, row.OldValue, c)
	case AreaPrice:
		return restorePrice(ctx, a.Pool, row.Key, row.OldValue, c)
	case AreaGate:
		return a.putGateValue(ctx, row.OldValue, c)
	case AreaTrading:
		return a.restoreTrading(ctx, row.Key, row.OldValue, c)
	}
	return 0, refuse("This change cannot be undone here.")
}
