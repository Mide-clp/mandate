package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CatalogModel is one model as a service lists it, normalised.
type CatalogModel struct {
	Provider     string         `json:"provider"`
	Model        string         `json:"model"`
	DisplayName  string         `json:"display_name"`
	Line         string         `json:"line"`
	MaxInput     *int64         `json:"max_input_tokens"`
	MaxOutput    *int64         `json:"max_output_tokens"`
	Capabilities map[string]any `json:"capabilities"`
	Lifecycle    string         `json:"lifecycle"`
	DeprecatedAt *time.Time     `json:"deprecated_at"`
	RetiresAt    *time.Time     `json:"retires_at"`
}

// Lister asks one service for its models. Read-only; never a chat call.
type Lister interface {
	Provider() string
	List(ctx context.Context) ([]CatalogModel, error)
}

// Credit is what a service says is left (DeepSeek only today).
type Credit struct {
	Available bool            `json:"available"`
	Balances  []CreditBalance `json:"balances"`
}

// CreditBalance is one currency's balance.
type CreditBalance struct {
	Currency string `json:"currency"`
	Total    string `json:"total"`
	Granted  string `json:"granted"`
	ToppedUp string `json:"topped_up"`
}

// CreditChecker reads a service's credit.
type CreditChecker interface {
	Credit(ctx context.Context) (*Credit, error)
}

// HTTPDoer is the part of http.Client the clients need.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

func getJSON(ctx context.Context, c HTTPDoer, u string, headers map[string]string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the service: %w", scrub(err))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the service answered %d: %s", resp.StatusCode, serviceMessage(body))
	}
	return json.Unmarshal(body, into)
}

// scrub drops the URL from a transport error, which may carry a query key.
func scrub(err error) error {
	var ue *url.Error
	if e, ok := err.(*url.Error); ok {
		ue = e
		return fmt.Errorf("%s", ue.Err.Error())
	}
	return err
}

// serviceMessage is the service's own error sentence, never the request.
func serviceMessage(body []byte) string {
	var v struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &v) == nil && v.Error != nil {
		switch e := v.Error.(type) {
		case string:
			return trim(e)
		case map[string]any:
			if m, ok := e["message"].(string); ok {
				return trim(m)
			}
		}
	}
	return trim(string(body))
}

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func i64p(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

// --- Anthropic: GET /v1/models, paged with after_id ---

// Anthropic lists Claude models.
type Anthropic struct {
	BaseURL     string
	Key         string
	WorkspaceID string
	HTTP        HTTPDoer
}

func (a *Anthropic) Provider() string { return "anthropic" }

type anthropicPage struct {
	Data []struct {
		ID           string         `json:"id"`
		DisplayName  string         `json:"display_name"`
		Line         string         `json:"line"`
		MaxInput     int64          `json:"max_input_tokens"`
		MaxTokens    int64          `json:"max_tokens"`
		Capabilities map[string]any `json:"capabilities"`
		Lifecycle    string         `json:"lifecycle"`
		DeprecatedAt *time.Time     `json:"deprecated_at"`
		RetiresAt    *time.Time     `json:"retires_at"`
	} `json:"data"`
	HasMore bool   `json:"has_more"`
	LastID  string `json:"last_id"`
}

func (a *Anthropic) List(ctx context.Context) ([]CatalogModel, error) {
	headers := map[string]string{"x-api-key": a.Key, "anthropic-version": "2023-06-01"}
	if a.WorkspaceID != "" {
		headers["anthropic-workspace-id"] = a.WorkspaceID
	}
	var out []CatalogModel
	after := ""
	for page := 0; page < 20; page++ {
		q := url.Values{"limit": {"1000"}}
		if after != "" {
			q.Set("after_id", after)
		}
		var p anthropicPage
		if err := getJSON(ctx, a.HTTP, strings.TrimRight(a.BaseURL, "/")+"/v1/models?"+q.Encode(), headers, &p); err != nil {
			return nil, err
		}
		for _, m := range p.Data {
			out = append(out, CatalogModel{Provider: "anthropic", Model: m.ID, DisplayName: m.DisplayName, Line: m.Line,
				MaxInput: i64p(m.MaxInput), MaxOutput: i64p(m.MaxTokens), Capabilities: anthropicCaps(m.Capabilities),
				Lifecycle: lifecycleOf(m.Lifecycle), DeprecatedAt: m.DeprecatedAt, RetiresAt: m.RetiresAt})
		}
		if !p.HasMore || p.LastID == "" {
			return out, nil
		}
		after = p.LastID
	}
	return out, nil
}

func supported(m map[string]any, path ...string) bool {
	cur := any(m)
	for _, k := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		cur = mm[k]
	}
	if mm, ok := cur.(map[string]any); ok {
		b, _ := mm["supported"].(bool)
		return b
	}
	return false
}

func anthropicCaps(c map[string]any) map[string]any {
	effort := []string{}
	for _, l := range []string{"low", "medium", "high", "xhigh", "max"} {
		if supported(c, "effort", l) {
			effort = append(effort, l)
		}
	}
	return map[string]any{
		"tools": true, "thinking": supported(c, "thinking"), "web_search": supported(c, "server_tools", "web_search"),
		"structured_outputs": supported(c, "structured_outputs"), "images": supported(c, "image_input"),
		"pdfs": supported(c, "pdf_input"), "batch": supported(c, "batch"), "effort": effort,
	}
}

func lifecycleOf(s string) string {
	switch s {
	case "deprecated", "retired":
		return s
	}
	return "active"
}

// --- Google: GET /v1beta/models, paged with pageToken ---

// Gemini lists Google models that can generate content.
type Gemini struct {
	BaseURL string
	Key     string
	HTTP    HTTPDoer
}

func (g *Gemini) Provider() string { return "google" }

type geminiPage struct {
	Models []struct {
		Name             string   `json:"name"`
		DisplayName      string   `json:"displayName"`
		InputTokenLimit  int64    `json:"inputTokenLimit"`
		OutputTokenLimit int64    `json:"outputTokenLimit"`
		Methods          []string `json:"supportedGenerationMethods"`
		Thinking         bool     `json:"thinking"`
	} `json:"models"`
	NextPageToken string `json:"nextPageToken"`
}

func (g *Gemini) List(ctx context.Context) ([]CatalogModel, error) {
	headers := map[string]string{"x-goog-api-key": g.Key}
	var out []CatalogModel
	token := ""
	for page := 0; page < 40; page++ {
		q := url.Values{"pageSize": {"1000"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		var p geminiPage
		if err := getJSON(ctx, g.HTTP, strings.TrimRight(g.BaseURL, "/")+"/v1beta/models?"+q.Encode(), headers, &p); err != nil {
			return nil, err
		}
		for _, m := range p.Models {
			if !contains(m.Methods, "generateContent") {
				continue
			}
			id := strings.TrimPrefix(m.Name, "models/")
			chat := geminiChat(id)
			out = append(out, CatalogModel{Provider: "google", Model: id, DisplayName: m.DisplayName, Line: geminiLine(id),
				MaxInput: i64p(m.InputTokenLimit), MaxOutput: i64p(m.OutputTokenLimit), Lifecycle: geminiLifecycle(id),
				Capabilities: map[string]any{"tools": chat, "thinking": m.Thinking, "web_search": chat, "text": chat,
					"batch": contains(m.Methods, "batchGenerateContent")}})
		}
		if p.NextPageToken == "" {
			return out, nil
		}
		token = p.NextPageToken
	}
	return out, nil
}

// geminiChat is false for the speech, image, music and robotics models the
// list also carries under generateContent: they cannot hold a research turn.
func geminiChat(id string) bool {
	for _, w := range []string{"tts", "image", "lyria", "robotics", "computer-use", "transcribe", "banana", "embedding", "aqa"} {
		if strings.Contains(id, w) {
			return false
		}
	}
	return true
}

func geminiLine(id string) string {
	switch {
	case strings.HasPrefix(id, "gemma"):
		return "gemma"
	case strings.Contains(id, "flash-lite"):
		return "flash-lite"
	case strings.Contains(id, "flash"):
		return "flash"
	case strings.Contains(id, "pro"):
		return "pro"
	}
	return ""
}

func geminiLifecycle(string) string { return "active" }

// --- DeepSeek: GET /models and GET /user/balance ---

// DeepSeek lists DeepSeek models and reads the balance.
type DeepSeek struct {
	BaseURL string
	Key     string
	HTTP    HTTPDoer
}

func (d *DeepSeek) Provider() string { return "deepseek" }

func (d *DeepSeek) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + d.Key}
}

func (d *DeepSeek) List(ctx context.Context) ([]CatalogModel, error) {
	var p struct {
		Data []struct {
			ID              string   `json:"id"`
			Name            string   `json:"name"`
			ContextWindow   int64    `json:"context_window"`
			MaxOutputTokens int64    `json:"max_output_tokens"`
			InputModalities []string `json:"input_modalities"`
			Effort          struct {
				Levels []string `json:"supported_levels"`
			} `json:"effort"`
		} `json:"data"`
	}
	if err := getJSON(ctx, d.HTTP, strings.TrimRight(d.BaseURL, "/")+"/models", d.headers(), &p); err != nil {
		return nil, err
	}
	out := []CatalogModel{}
	for _, m := range p.Data {
		line := ""
		switch {
		case strings.Contains(m.ID, "flash"):
			line = "flash"
		case strings.Contains(m.ID, "pro"):
			line = "pro"
		}
		levels := m.Effort.Levels
		if levels == nil {
			levels = []string{}
		}
		name := m.Name
		if name == "" {
			name = m.ID
		}
		out = append(out, CatalogModel{Provider: "deepseek", Model: m.ID, DisplayName: name, Line: line,
			MaxInput: i64p(m.ContextWindow), MaxOutput: i64p(m.MaxOutputTokens), Lifecycle: "active",
			Capabilities: map[string]any{"tools": true, "thinking": len(levels) > 0, "web_search": false,
				"images": contains(m.InputModalities, "image"), "effort": levels}})
	}
	return out, nil
}

func (d *DeepSeek) Credit(ctx context.Context) (*Credit, error) {
	var p struct {
		IsAvailable bool `json:"is_available"`
		Infos       []struct {
			Currency string `json:"currency"`
			Total    string `json:"total_balance"`
			Granted  string `json:"granted_balance"`
			ToppedUp string `json:"topped_up_balance"`
		} `json:"balance_infos"`
	}
	if err := getJSON(ctx, d.HTTP, strings.TrimRight(d.BaseURL, "/")+"/user/balance", d.headers(), &p); err != nil {
		return nil, err
	}
	c := &Credit{Available: p.IsAvailable, Balances: []CreditBalance{}}
	for _, b := range p.Infos {
		c.Balances = append(c.Balances, CreditBalance{Currency: b.Currency, Total: b.Total, Granted: b.Granted, ToppedUp: b.ToppedUp})
	}
	return c, nil
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// --- Refresh ---

// Catalog refreshes the model lists. Clients are built per refresh from the
// secret files, so a key mounted later is used without a restart.
type Catalog struct {
	Pool *pgxpool.Pool
	// Build returns the listers to ask now; tests replace it.
	Build func() ([]Lister, map[string]CreditChecker, map[string]string)

	mu   sync.Mutex
	last map[string]time.Time
}

// Base URLs; tests point them at fixture servers.
var (
	AnthropicURL = "https://api.anthropic.com"
	GeminiURL    = "https://generativelanguage.googleapis.com"
	DeepSeekURL  = "https://api.deepseek.com"
)

// NewCatalog builds the refresher with live clients.
func NewCatalog(pool *pgxpool.Pool) *Catalog {
	return &Catalog{Pool: pool, Build: LiveListers, last: map[string]time.Time{}}
}

// LiveListers builds one lister per service with a key the core can read;
// the third value names each service that has none.
func LiveListers() ([]Lister, map[string]CreditChecker, map[string]string) {
	hc := &http.Client{Timeout: 20 * time.Second}
	var ls []Lister
	credit := map[string]CreditChecker{}
	missing := map[string]string{}
	if k := readKey("anthropic"); k != "" {
		ws := ""
		ws = strings.TrimSpace(os.Getenv("ANTHROPIC_WORKSPACE_ID"))
		if f := os.Getenv("ANTHROPIC_WORKSPACE_ID_FILE"); ws == "" && f != "" {
			if b, err := os.ReadFile(f); err == nil {
				ws = strings.TrimSpace(string(b))
			}
		}
		ls = append(ls, &Anthropic{BaseURL: AnthropicURL, Key: k, WorkspaceID: ws, HTTP: hc})
	} else {
		missing["anthropic"] = "The core cannot read an Anthropic key (ANTHROPIC_API_KEY or ANTHROPIC_API_KEY_FILE), so it cannot ask for the list."
	}
	if k := readKey("google"); k != "" {
		ls = append(ls, &Gemini{BaseURL: GeminiURL, Key: k, HTTP: hc})
	} else {
		missing["google"] = "The core cannot read a Google key (GEMINI_API_KEY or GEMINI_API_KEY_FILE), so it cannot ask for the list."
	}
	if k := readKey("deepseek"); k != "" {
		d := &DeepSeek{BaseURL: DeepSeekURL, Key: k, HTTP: hc}
		ls = append(ls, d)
		credit["deepseek"] = d
	} else {
		missing["deepseek"] = "The core cannot read a DeepSeek key (DEEPSEEK_API_KEY or DEEPSEEK_API_KEY_FILE), so it cannot ask for the list."
	}
	return ls, credit, missing
}

// RefreshResult is one service's outcome.
type RefreshResult struct {
	Provider string  `json:"provider"`
	OK       bool    `json:"ok"`
	Models   int     `json:"models"`
	New      int     `json:"new"`
	Gone     int     `json:"gone"`
	Error    string  `json:"error,omitempty"`
	Credit   *Credit `json:"credit,omitempty"`
	Skipped  string  `json:"skipped,omitempty"`
}

// minGap stops a double click from asking a service twice.
const minGap = 60 * time.Second

// Refresh asks every service (or only one when provider is set) for its
// list and records the outcome on provider_settings.
func (c *Catalog) Refresh(ctx context.Context, provider string, force bool) []RefreshResult {
	listers, credit, missing := c.Build()
	out := []RefreshResult{}
	for p, why := range missing {
		if provider != "" && p != provider {
			continue
		}
		_, _ = c.Pool.Exec(ctx, `update provider_settings set catalog_checked_at = now(), catalog_error = $2 where provider = $1`, p, why)
		out = append(out, RefreshResult{Provider: p, Error: why})
	}
	for _, l := range listers {
		p := l.Provider()
		if provider != "" && p != provider {
			continue
		}
		c.mu.Lock()
		if c.last == nil {
			c.last = map[string]time.Time{}
		}
		if t, ok := c.last[p]; ok && !force && time.Since(t) < minGap {
			c.mu.Unlock()
			out = append(out, RefreshResult{Provider: p, OK: true, Skipped: "checked less than a minute ago"})
			continue
		}
		c.last[p] = time.Now()
		c.mu.Unlock()
		res := c.refreshOne(ctx, l)
		if cc, ok := credit[p]; ok {
			cr, err := cc.Credit(ctx)
			if err == nil {
				b, _ := json.Marshal(cr)
				_, _ = c.Pool.Exec(ctx, `update provider_settings set credit = $2, credit_at = now() where provider = $1`, p, b)
				res.Credit = cr
			} else if res.Error == "" {
				res.Error = "credit: " + err.Error()
			}
		}
		out = append(out, res)
	}
	return out
}

func (c *Catalog) refreshOne(ctx context.Context, l Lister) RefreshResult {
	p := l.Provider()
	res := RefreshResult{Provider: p}
	models, err := l.List(ctx)
	if err != nil {
		res.Error = err.Error()
		_, _ = c.Pool.Exec(ctx, `update provider_settings set catalog_checked_at = now(), catalog_error = $2 where provider = $1`, p, res.Error)
		markConnection(ctx, c.Pool, "catalog_"+p, false, res.Error)
		return res
	}
	if len(models) == 0 {
		res.Error = "the service listed no models; keeping the last list"
		_, _ = c.Pool.Exec(ctx, `update provider_settings set catalog_checked_at = now(), catalog_error = $2 where provider = $1`, p, res.Error)
		return res
	}
	err = pgx.BeginFunc(ctx, c.Pool, func(tx pgx.Tx) error {
		start := time.Now().UTC()
		for _, m := range models {
			caps, _ := json.Marshal(m.Capabilities)
			var inserted bool
			if err := tx.QueryRow(ctx, `insert into model_catalog (provider, model, display_name, line, max_input_tokens, max_output_tokens,
					capabilities, lifecycle, deprecated_at, retires_at, first_seen, last_seen, source, listed)
				values ($1, $2, nullif($3, ''), nullif($4, ''), $5, $6, $7, $8, $9, $10, $11, $11, 'api', true)
				on conflict (provider, model) do update set display_name = excluded.display_name, line = excluded.line,
					max_input_tokens = excluded.max_input_tokens, max_output_tokens = excluded.max_output_tokens,
					capabilities = excluded.capabilities, lifecycle = excluded.lifecycle, deprecated_at = excluded.deprecated_at,
					retires_at = excluded.retires_at, last_seen = excluded.last_seen, source = 'api', listed = true
				returning (xmax = 0)`, p, m.Model, m.DisplayName, m.Line, m.MaxInput, m.MaxOutput, caps, m.Lifecycle,
				m.DeprecatedAt, m.RetiresAt, start).Scan(&inserted); err != nil {
				return err
			}
			if inserted {
				res.New++
			}
		}
		tag, err := tx.Exec(ctx, `update model_catalog set listed = false where provider = $1 and source = 'api' and listed and last_seen < $2`, p, start)
		if err != nil {
			return err
		}
		res.Gone = int(tag.RowsAffected())
		_, err = tx.Exec(ctx, `update provider_settings set catalog_checked_at = now(), catalog_ok_at = now(), catalog_error = null where provider = $1`, p)
		return err
	})
	if err != nil {
		res.Error = "could not save the list: " + err.Error()
		return res
	}
	res.OK, res.Models = true, len(models)
	markConnection(ctx, c.Pool, "catalog_"+p, true, "")
	return res
}

// LastRefresh is the oldest successful catalog check across services.
func (c *Catalog) LastRefresh(ctx context.Context) *time.Time {
	var t *time.Time
	_ = c.Pool.QueryRow(ctx, `select min(coalesce(catalog_checked_at, 'epoch'::timestamptz)) from provider_settings`).Scan(&t)
	return t
}

// Loop refreshes once a day: a minute after start when the last check is
// older than a day, then hourly checks of that age.
func (c *Catalog) Loop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Minute):
	}
	for {
		if t := c.LastRefresh(ctx); t == nil || time.Since(*t) > 23*time.Hour {
			// a service the operator turned off is not asked on the daily
			// pass either; "Check for new models" on its card still works
			var results []RefreshResult
			for _, p := range Providers {
				var on = true
				_ = c.Pool.QueryRow(ctx, `select enabled from provider_settings where provider = $1`, p).Scan(&on)
				if on {
					results = append(results, c.Refresh(ctx, p, true)...)
				} else {
					_, _ = c.Pool.Exec(ctx, `update provider_settings set catalog_checked_at = now() where provider = $1`, p)
				}
			}
			for _, r := range results {
				if r.Error != "" {
					logf("settings: catalog %s: %s", r.Provider, r.Error)
				} else {
					logf("settings: catalog %s: %d models, %d new, %d gone", r.Provider, r.Models, r.New, r.Gone)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func markConnection(ctx context.Context, pool *pgxpool.Pool, name string, ok bool, errText string) {
	if ok {
		_, _ = pool.Exec(ctx, `insert into connection_status (name, present, last_success, updated_at) values ($1, true, now(), now())
			on conflict (name) do update set present = true, last_success = now(), updated_at = now()`, name)
		return
	}
	_, _ = pool.Exec(ctx, `insert into connection_status (name, present, last_error, last_error_at, updated_at) values ($1, true, $2, now(), now())
		on conflict (name) do update set last_error = excluded.last_error, last_error_at = now(), updated_at = now()`, name, trim(errText))
}
