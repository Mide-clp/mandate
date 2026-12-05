package api

// Read endpoints for the Settings screen (console revamp, 11 Oct 2026):
//
//	GET /api/settings/policy   which AI does each job: the policy in force
//	                           (the settings override, else the worker's
//	                           policy file), in the operator's order, with
//	                           each AI service's state and whether its key
//	                           is mounted or has been seen working.
//	GET /api/settings/prompts  each role's instructions versions from the
//	                           runs that used them, with run counts, first
//	                           and last use and the spend they carried.
//
// Both are read only. Writes stay on PUT /api/settings/{key}.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func (s *Server) settingsReadRoutes(mux *http.ServeMux) {
	// GET /api/settings/policy is served by package settings since 0016
	// (the policy lives in model_policy_versions); settingsPolicy below
	// stays for the file fallback tests.
	mux.HandleFunc("GET /api/settings/prompts", s.settingsPrompts)
}

// PolicyEntry is one line of a task's ordered list.
type PolicyEntry struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Tier     string `json:"tier"`
}

// PolicyTask keeps the task order of the source, which a JSON object would lose.
type PolicyTask struct {
	Task    string        `json:"task"`
	Entries []PolicyEntry `json:"entries"`
}

type policyProvider struct {
	Provider      string     `json:"provider"`
	Usable        bool       `json:"usable"`
	Available     bool       `json:"available"`
	Reason        string     `json:"reason"`
	CooldownUntil *time.Time `json:"cooldown_until"`
	// Key is "mounted" (the core can read the key file), "seen" (the worker
	// made a priced call with it in the last 30 days) or "unknown".
	Key      string     `json:"key"`
	LastCall *time.Time `json:"last_call"`
}

// tierShare mirrors worker/worker/models.py TIER_MIN_SHARE: the share of the
// daily budget that must be left for a tier to be tried.
var tierShare = map[string]float64{"deep": 0.5, "standard": 0.2, "cheap": 0}

func policyFile() string {
	if p := strings.TrimSpace(os.Getenv("MANDATE_RESEARCH_MODEL_POLICY_FILE")); p != "" {
		return p
	}
	return "/app/config/models.yaml"
}

// parsePolicyYAML reads the worker's models.yaml shape, keeping task order.
func parsePolicyYAML(b []byte) ([]PolicyTask, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("policy file is not a mapping")
	}
	m := doc.Content[0]
	out := []PolicyTask{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		var entries []PolicyEntry
		if err := m.Content[i+1].Decode(&entries); err != nil {
			return nil, fmt.Errorf("task %s: %w", m.Content[i].Value, err)
		}
		out = append(out, PolicyTask{Task: m.Content[i].Value, Entries: normalise(entries)})
	}
	return out, nil
}

// parsePolicyJSON reads the settings override ({task: [entry...]}), keeping
// the key order the operator saved.
func parsePolicyJSON(raw []byte) ([]PolicyTask, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("model_policy is not an object")
	}
	out := []PolicyTask{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := kt.(string)
		var entries []PolicyEntry
		if err := dec.Decode(&entries); err != nil {
			return nil, fmt.Errorf("task %s: %w", key, err)
		}
		out = append(out, PolicyTask{Task: key, Entries: normalise(entries)})
	}
	return out, nil
}

func normalise(es []PolicyEntry) []PolicyEntry {
	if es == nil {
		return []PolicyEntry{}
	}
	for i := range es {
		if es[i].Tier == "" {
			es[i].Tier = "standard"
		}
	}
	return es
}

func (s *Server) settingsPolicy(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	source := "none"
	var tasks []PolicyTask
	var updated *time.Time
	var raw []byte
	var at time.Time
	if err := s.pool.QueryRow(ctx, `select value, updated_at from settings where key = 'model_policy'`).Scan(&raw, &at); err == nil {
		if t := bytes.TrimSpace(raw); len(t) > 0 && string(t) != "null" {
			if parsed, err := parsePolicyJSON(t); err == nil {
				tasks, source, updated = parsed, "settings", &at
			}
		}
	}
	file := policyFile()
	fileErr := ""
	if tasks == nil {
		if b, err := os.ReadFile(file); err == nil {
			if parsed, err := parsePolicyYAML(b); err == nil {
				tasks, source = parsed, "file"
			} else {
				fileErr = err.Error()
			}
		} else {
			fileErr = "the core cannot read " + file
		}
	}
	if tasks == nil {
		tasks = []PolicyTask{}
	}
	providers, err := s.policyProviders(ctx)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source": source, "file": file, "file_error": fileErr, "updated_at": updated,
		"tasks": tasks, "providers": providers, "tier_share": tierShare,
	})
}

// policyProviders joins provider_status with the ledger's newest priced call
// per provider and the key files the core itself can see.
func (s *Server) policyProviders(ctx context.Context) ([]policyProvider, error) {
	rows, err := s.pool.Query(ctx, `select p.name,
		coalesce(ps.available, true), coalesce(ps.reason, ''), ps.cooldown_until,
		coalesce(ps.available, true) or ps.cooldown_until is null or ps.cooldown_until < now(),
		(select max(called_at) from cost_ledger l where l.provider = p.name and l.cost_usd is not null and l.called_at > now() - interval '30 days')
		from (values ('anthropic'), ('deepseek'), ('google')) as p(name)
		left join provider_status ps on ps.provider = p.name order by p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []policyProvider{}
	for rows.Next() {
		var p policyProvider
		if err := rows.Scan(&p.Provider, &p.Available, &p.Reason, &p.CooldownUntil, &p.Usable, &p.LastCall); err != nil {
			return nil, err
		}
		p.Key = "unknown"
		if keyMounted(p.Provider) {
			p.Key = "mounted"
		} else if p.LastCall != nil {
			p.Key = "seen"
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func keyMounted(provider string) bool {
	env := map[string]string{"anthropic": "ANTHROPIC_API_KEY", "deepseek": "DEEPSEEK_API_KEY", "google": "GEMINI_API_KEY"}[provider]
	if env == "" {
		return false
	}
	if strings.TrimSpace(os.Getenv(env)) != "" {
		return true
	}
	if f := strings.TrimSpace(os.Getenv(env + "_FILE")); f != "" {
		if b, err := os.ReadFile(f); err == nil && len(bytes.TrimSpace(b)) > 0 {
			return true
		}
	}
	return false
}

func (s *Server) settingsPrompts(w http.ResponseWriter, r *http.Request) {
	s.rows(w, r, `select coalesce(nullif(r.role, ''), j.kind, 'agent') as role, r.prompt_version as version,
		count(*)::int as runs, min(r.started_at) as first_used, max(r.started_at) as last_used,
		count(*) filter (where r.status = 'failed')::int as failed,
		coalesce(sum(l.cost), 0)::text as cost_usd,
		array_agg(distinct r.model) filter (where r.model is not null) as models
		from runs r
		left join jobs j on j.id = r.job_id
		left join (select run_id, sum(cost_usd) as cost from cost_ledger group by run_id) l on l.run_id = r.id
		where r.prompt_version is not null
		group by 1, 2 order by 1, max(r.started_at) desc`)
}
