package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/trading"
	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// --- the safety screen (gate) ---

func (a *API) getGate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur := gate.Load(ctx, a.Pool)
	custom := cur.Version != gate.Defaults.Version
	writeJSON(w, http.StatusOK, map[string]any{"thresholds": cur, "defaults": gate.Defaults, "custom": custom, "presets": gate.Presets()})
}

func (a *API) putGate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		Thresholds json.RawMessage `json:"thresholds"`
		Preset     string          `json:"preset"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	raw := in.Thresholds
	if in.Preset != "" {
		p, ok := gate.Presets()[in.Preset]
		if !ok {
			writeErr(w, refuse("There is no preset called "+in.Preset+"."))
			return
		}
		raw, _ = json.Marshal(p)
	}
	id, err := a.putGateValue(r.Context(), raw, in.change())
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(r.Context(), AreaGate, "gate_thresholds", id, nil)
	written(w, id, gate.Load(r.Context(), a.Pool))
}

// putGateValue validates thresholds, gives them a new version (stored on
// every gate run) and writes them. Null goes back to the defaults.
// PutGateValue is the exported form for the legacy route.
func (a *API) PutGateValue(ctx context.Context, raw json.RawMessage, c Change) (int64, error) {
	return a.putGateValue(ctx, raw, c)
}

func (a *API) putGateValue(ctx context.Context, raw json.RawMessage, c Change) (int64, error) {
	var next any
	if len(raw) > 0 && string(raw) != "null" {
		t := gate.Load(ctx, a.Pool)
		if err := json.Unmarshal(raw, &t); err != nil {
			return 0, refuse("The thresholds must be numbers.")
		}
		if err := t.Validate(); err != nil {
			return 0, refuse("Not saved: " + err.Error() + ".")
		}
		t.Version = "op." + time.Now().UTC().Format("20060102.150405")
		next = t
	}
	var id int64
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var oldRaw []byte
		_ = tx.QueryRow(ctx, `select value from settings where key = 'gate_thresholds' for update`).Scan(&oldRaw)
		var old any
		if len(oldRaw) > 0 {
			old = json.RawMessage(oldRaw)
		}
		if next == nil {
			if _, err := tx.Exec(ctx, `delete from settings where key = 'gate_thresholds'`); err != nil {
				return err
			}
		} else {
			b, _ := json.Marshal(next)
			if _, err := tx.Exec(ctx, `insert into settings (key, value) values ('gate_thresholds', $1)
				on conflict (key) do update set value = excluded.value, updated_at = now()`, b); err != nil {
				return err
			}
		}
		var err error
		id, err = audit(ctx, tx, AreaGate, "gate_thresholds", old, next, c)
		return err
	})
	return id, err
}

// previewGate re-decides last week's finds under proposed thresholds.
func (a *API) previewGate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Thresholds json.RawMessage `json:"thresholds"`
		Preset     string          `json:"preset"`
		Days       int             `json:"days"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	t := gate.Load(ctx, a.Pool)
	if in.Preset != "" {
		p, ok := gate.Presets()[in.Preset]
		if !ok {
			writeErr(w, refuse("There is no preset called "+in.Preset+"."))
			return
		}
		t = p
	} else if len(in.Thresholds) > 0 {
		if err := json.Unmarshal(in.Thresholds, &t); err != nil {
			writeErr(w, refuse("The thresholds must be numbers."))
			return
		}
	}
	if err := t.Validate(); err != nil {
		writeErr(w, refuse(err.Error()))
		return
	}
	days := in.Days
	if days <= 0 || days > 90 {
		days = 7
	}
	rows, err := a.Pool.Query(ctx, `select identifier, gate_passed, gate_result from candidates
		where gate_at > now() - make_interval(days => $1) and gate_result is not null`, days)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	total, before, after := 0, 0, 0
	for rows.Next() {
		var id string
		var passed *bool
		var raw []byte
		if rows.Scan(&id, &passed, &raw) != nil {
			continue
		}
		var v gate.Verdict
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		total++
		if passed != nil && *passed {
			before++
		}
		if gate.Rejudge(v, id, t) {
			after++
		}
	}
	sentence := fmt.Sprintf("With these numbers, %d of the last %d days' %d finds would have passed, against %d that did.", after, days, total, before)
	if total == 0 {
		sentence = fmt.Sprintf("No finds were screened in the last %d days, so there is nothing to compare against.", days)
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "total": total, "passed_before": before, "passed_after": after, "sentence": sentence})
}

// --- paper trading rules ---

func (a *API) getTrading(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pv, err := trading.ActivePolicy(ctx, a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	halt, _ := trading.Halted(ctx, a.Pool)
	writeJSON(w, http.StatusOK, map[string]any{"policy": pv, "halt": halt, "defaults": policy.DefaultParams(),
		"mode_note": "Paper or live is not an everyday setting: real money needs its own deliberate, separately confirmed step on the trading page."})
}

func (a *API) putTrading(w http.ResponseWriter, r *http.Request) {
	var in struct {
		meta
		Params *json.RawMessage `json:"params"`
		Halt   *bool            `json:"halt"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	ctx := r.Context()
	var id int64
	var err error
	switch {
	case in.Halt != nil:
		id, err = a.setHalt(ctx, *in.Halt, in.change())
	case in.Params != nil:
		id, err = a.setTradingParams(ctx, *in.Params, in.change())
	default:
		err = refuse("Send params or halt.")
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	a.emit(ctx, AreaTrading, "trading", id, nil)
	pv, _ := trading.ActivePolicy(ctx, a.Pool)
	halt, _ := trading.Halted(ctx, a.Pool)
	written(w, id, map[string]any{"policy": pv, "halt": halt})
}

// SetHalt is the exported form for the legacy route.
func (a *API) SetHalt(ctx context.Context, on bool, c Change) (int64, error) {
	return a.setHalt(ctx, on, c)
}

func (a *API) setHalt(ctx context.Context, on bool, c Change) (int64, error) {
	was, err := trading.Halted(ctx, a.Pool)
	if err != nil {
		return 0, err
	}
	if err := trading.SetHalt(ctx, a.Pool, on, "you", c.Reason); err != nil {
		return 0, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var e error
		id, e = audit(ctx, tx, AreaTrading, "trading_halt", was, on, c)
		return e
	})
	return id, err
}

func (a *API) setTradingParams(ctx context.Context, raw json.RawMessage, c Change) (int64, error) {
	cur, err := trading.ActivePolicy(ctx, a.Pool)
	if err != nil {
		return 0, err
	}
	if cur.Mode == "live" {
		return 0, refuse("Trading is live. Change its rules on the trading page, where real money gets its own confirmation.")
	}
	params := cur.Params
	if err := json.Unmarshal(raw, &params); err != nil {
		return 0, refuse("The trading rules must be numbers.")
	}
	note := c.Reason
	if note == "" {
		note = "changed in Settings"
	}
	next, err := trading.InsertPolicyVersion(ctx, a.Pool, cur.Version, params, c.actor(), note)
	if err != nil {
		return 0, refuse("Not saved: " + err.Error() + ".")
	}
	var id int64
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var e error
		id, e = audit(ctx, tx, AreaTrading, "trading_policy", cur.Params, next.Params, c)
		return e
	})
	return id, err
}

func (a *API) restoreTrading(ctx context.Context, key string, raw json.RawMessage, c Change) (int64, error) {
	switch key {
	case "trading_halt":
		var on bool
		if json.Unmarshal(raw, &on) != nil {
			return 0, refuse("that change cannot be read back")
		}
		return a.setHalt(ctx, on, c)
	case "trading_policy":
		return a.setTradingParams(ctx, raw, c)
	}
	return 0, refuse("This change cannot be undone here.")
}

// --- the research team ---

func (a *API) getTeam(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := a.Pool.Query(ctx, `select name, role, agent_version, runner, task_class, max_turns, budget_share::float8, wall_seconds, updated_at
		from agent_defaults order by array_position(array['scout','project','social','narrative','onchain','contrarian','synthesis'], name), name`)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	type agent struct {
		Name         string    `json:"name"`
		Role         string    `json:"role"`
		AgentVersion string    `json:"agent_version"`
		Runner       string    `json:"runner"`
		TaskClass    string    `json:"task_class"`
		MaxTurns     int       `json:"max_turns"`
		BudgetShare  float64   `json:"budget_share"`
		WallSeconds  int       `json:"wall_seconds"`
		ReportedAt   time.Time `json:"reported_at"`
		Switchable   bool      `json:"switchable"`
		On           bool      `json:"on"`
	}
	roles := knobs.Strings(ctx, a.Pool, "research_roles")
	out := []agent{}
	for rows.Next() {
		var g agent
		if err := rows.Scan(&g.Name, &g.Role, &g.AgentVersion, &g.Runner, &g.TaskClass, &g.MaxTurns, &g.BudgetShare, &g.WallSeconds, &g.ReportedAt); err != nil {
			writeErr(w, err)
			return
		}
		g.Switchable = contains([]string{"project", "social", "narrative", "onchain"}, g.Name)
		g.On = !g.Switchable || contains(roles, g.Name)
		out = append(out, g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": out, "overrides": knobs.Value(ctx, a.Pool, "research_team"), "roles": roles,
		"note": "Defaults come from the worker's agent files as it last loaded them; overrides apply at the start of the next job."})
}

// --- connections: status, never the secret ---

// Connection is one outside service.
type Connection struct {
	Name        string     `json:"name"`
	Label       string     `json:"label"`
	Present     *bool      `json:"present"`
	Detail      string     `json:"detail,omitempty"`
	Advice      string     `json:"advice,omitempty"`
	LastSuccess *time.Time `json:"last_success"`
	LastError   *string    `json:"last_error"`
	LastErrorAt *time.Time `json:"last_error_at"`
	// Credits is a metered key's use (CoinMarketCap: today, this month, the
	// month's limit and the day's ceiling and reserve); nil for the rest.
	Credits *cmc.Usage `json:"credits,omitempty"`
	// Endpoints is what the CoinMarketCap plan probe learned, endpoint by
	// endpoint; Jobs is this month's credits by job. Nil for the rest.
	Endpoints []cmc.Access     `json:"endpoints,omitempty"`
	Jobs      []cmc.JobCredits `json:"jobs,omitempty"`
}

func secretPresent(env string) *bool {
	v := strings.TrimSpace(os.Getenv(env)) != ""
	if f := strings.TrimSpace(os.Getenv(env + "_FILE")); !v && f != "" {
		if b, err := os.ReadFile(f); err == nil && len(bytes.TrimSpace(b)) > 0 {
			v = true
		}
	}
	return &v
}

// tokenKind names a GitHub token's kind from its prefix only.
func tokenKind(env string) string {
	t := strings.TrimSpace(os.Getenv(env))
	if f := strings.TrimSpace(os.Getenv(env + "_FILE")); t == "" && f != "" {
		if b, err := os.ReadFile(f); err == nil {
			t = string(bytes.TrimSpace(b))
		}
	}
	switch {
	case strings.HasPrefix(t, "github_pat_"):
		return "fine-grained"
	case strings.HasPrefix(t, "ghp_"):
		return "classic"
	}
	return ""
}

// workerReportedKeys are data keys the worker reports at the start of every
// job (worker.data.report_data_keys): presence only, never the value.
var workerReportedKeys = map[string]bool{"coingecko": true, "blockscout": true, "solana_rpc": true}

// Connections lists every outside service's status.
func Connections(ctx context.Context, pool *pgxpool.Pool) ([]Connection, error) {
	out := []Connection{}
	views, err := ProviderViews(ctx, pool)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		var present *bool
		switch v.Key {
		case "present":
			t := true
			present = &t
		case "missing":
			f := false
			present = &f
		}
		c := Connection{Name: "key_" + v.Provider, Label: v.Name + " key", Present: present, LastSuccess: v.LastSuccess,
			LastError: v.LastError, LastErrorAt: v.LastErrorAt}
		if v.KeyReportedBy != "" {
			c.Detail = "reported by the " + v.KeyReportedBy
		}
		out = append(out, c)
	}
	gh := Connection{Name: "github", Label: "GitHub token", Present: secretPresent("GITHUB_API_TOKEN")}
	switch tokenKind("GITHUB_API_TOKEN") {
	case "classic":
		gh.Detail = "a classic token"
		gh.Advice = "Swap it for a read-only fine-grained token; the tech team can issue one. A classic token can write to every repository it reaches."
	case "fine-grained":
		gh.Detail = "a fine-grained token"
	}
	out = append(out,
		gh,
		Connection{Name: "solana_rpc", Label: "Solana RPC (Helius)", Present: secretPresent("HELIUS_API_KEY")},
		Connection{Name: "coingecko", Label: "CoinGecko Demo key", Present: secretPresent("COINGECKO_API_KEY"),
			Detail: "prices and the research data tools; Demo plan: 100 calls a minute, 10,000 a month"},
		Connection{Name: "blockscout", Label: "Blockscout PRO key", Present: secretPresent("BLOCKSCOUT_API_KEY"),
			Detail: "research data tools: holders and contract checks on Robinhood Chain; 100,000 credits a day (Base needs a paid plan)"},
		coinMarketCap(ctx, pool),
		Connection{Name: "goplus", Label: "GoPlus key", Present: secretPresent("GOPLUS_APP_KEY")},
		Connection{Name: "anthropic_admin", Label: "Anthropic Admin key (real spend)", Present: secretPresent("ANTHROPIC_ADMIN_KEY"),
			Advice: "Optional. Without it, Anthropic spend comes from our own ledger."},
		Connection{Name: "telegram", Label: "Telegram bot", Present: secretPresent("TELEGRAM_BOT_TOKEN")},
		Connection{Name: "pushover", Label: "Pushover", Present: secretPresent("PUSHOVER_API_TOKEN")},
	)
	// last success and error where something records them; a data key the
	// core does not mount (Blockscout) is present when the worker says so
	for i := range out {
		var ok *time.Time
		var e *string
		var eAt *time.Time
		var reported *bool
		var by string
		if pool.QueryRow(ctx, `select last_success, last_error, last_error_at, present, reported_by from connection_status where name = $1`,
			out[i].Name).Scan(&ok, &e, &eAt, &reported, &by) == nil {
			if out[i].LastSuccess == nil {
				out[i].LastSuccess = ok
			}
			if out[i].LastError == nil {
				out[i].LastError, out[i].LastErrorAt = e, eAt
			}
			if workerReportedKeys[out[i].Name] && by == "worker" && reported != nil && *reported &&
				(out[i].Present == nil || !*out[i].Present) {
				t := true
				out[i].Present = &t
				out[i].Detail = strings.TrimSpace(out[i].Detail + "; reported by the worker")
			}
		}
	}
	rows, err := pool.Query(ctx, `select feed, last_ok, last_error, last_run from feed_status order by feed`)
	if err == nil {
		for rows.Next() {
			var feed string
			var lastOK, lastRun *time.Time
			var lastErr *string
			if rows.Scan(&feed, &lastOK, &lastErr, &lastRun) == nil {
				var at *time.Time
				if lastErr != nil {
					at = lastRun
				}
				t := true
				out = append(out, Connection{Name: "feed_" + feed, Label: "Feed: " + feed, Present: &t, LastSuccess: lastOK, LastError: lastErr, LastErrorAt: at})
			}
		}
		rows.Close()
	}
	st := prices.Shared(pool).StatusAt(time.Now())
	pc := Connection{Name: "price_sources", Label: "Price sources", LastSuccess: st.LastRefresh}
	if st.LastRefreshResult != nil && len(st.LastRefreshResult.Errors) > 0 {
		e := strings.Join(st.LastRefreshResult.Errors, "; ")
		pc.LastError = &e
		pc.LastErrorAt = st.LastRefresh
	}
	out = append(out, pc)
	return out, nil
}

// coinMarketCap is the CoinMarketCap row: present or missing, the credits
// the guard counts (and /v1/key/info reported), never the key.
func coinMarketCap(ctx context.Context, pool *pgxpool.Pool) Connection {
	c := Connection{Name: "coinmarketcap", Label: "CoinMarketCap key", Present: secretPresent(cmc.KeyEnv),
		Detail: fmt.Sprintf("price and identity fallback for crypto, the CoinMarketCap link, and the research context (profiles weekly, quotes and regime daily at 00:30 UTC, a one year history backfill for held and watchlist coins); Basic plan: %s credits a month, 50 calls a minute; Mandate stops at %d a day and keeps the last %d for the scheduled price check",
			thousands(cmc.MonthlyCredits), cmc.DailyCeiling, cmc.DailyReserve)}
	if c.Present != nil && !*c.Present {
		c.Advice = "Optional. Free signup at coinmarketcap.com/api (Basic plan); add the key to the keys folder as coinmarketcap_api_key. Ask the tech team before adding a new data vendor."
		return c
	}
	if u, err := cmc.ReadUsage(ctx, pool); err == nil {
		c.Credits = &u
	}
	if pool != nil {
		if a, err := cmc.ReadAccess(ctx, pool); err == nil {
			c.Endpoints = a
		}
		if j, err := cmc.ReadJobs(ctx, pool); err == nil {
			c.Jobs = j
		}
	}
	return c
}

// thousands writes 15000 as 15,000.
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (a *API) getConnections(w http.ResponseWriter, r *http.Request) {
	out, err := Connections(r.Context(), a.Pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	var backup *string
	if raw, ok := knobs.Raw(r.Context(), a.Pool, "last_backup_at"); ok {
		s := string(raw)
		backup = &s
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": out, "last_backup": backup,
		"backup_note": "No backup runs today. Backups are a job for the tech team: ask them before relying on this Mandate's data."})
}

// --- export ---

func (a *API) export(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]any{"exported_at": time.Now().UTC(), "note": "Settings and the book. No keys or secrets are included."}
	for name, sql := range map[string]string{
		"settings":            `select coalesce(json_agg(t order by key), '[]') from (select key, value, updated_at from settings) t`,
		"budgets":             `select coalesce(json_agg(t), '[]') from budgets t`,
		"provider_settings":   `select coalesce(json_agg(t order by provider), '[]') from (select provider, enabled, daily_cap_usd, monthly_cap_usd, max_concurrent, preferred_model, note from provider_settings) t`,
		"model_policy":        `select coalesce(json_agg(t), '[]') from (select id, policy, note, created_at from model_policy_versions where active) t`,
		"model_prices":        `select coalesce(json_agg(t order by provider, model, id), '[]') from model_prices t`,
		"trading_policy":      `select coalesce(json_agg(t), '[]') from (select version, params, mode, created_at from policy_versions where active) t`,
		"watchlists":          `select coalesce(json_agg(t), '[]') from watchlists t`,
		"watchlist_items":     `select coalesce(json_agg(t), '[]') from watchlist_items t`,
		"portfolios":          `select coalesce(json_agg(t), '[]') from portfolios t`,
		"position_log":        `select coalesce(json_agg(t), '[]') from position_log t`,
		"portfolio_positions": `select coalesce(json_agg(t), '[]') from portfolio_positions t`,
	} {
		var raw []byte
		if err := a.Pool.QueryRow(ctx, sql).Scan(&raw); err != nil {
			out[name] = map[string]string{"error": "could not read"}
			continue
		}
		out[name] = json.RawMessage(raw)
	}
	w.Header().Set("Content-Disposition", `attachment; filename="research-settings-`+time.Now().UTC().Format("2006-01-02")+`.json"`)
	writeJSON(w, http.StatusOK, out)
}
