package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// --- list clients against recorded, sanitised fixtures ---

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixtureServer serves the three services' list endpoints and counts
// requests. It refuses anything that is not a list or balance call, so a
// test can never reach a chat or completion endpoint.
func fixtureServer(t *testing.T, hits *int64) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(hits, 1)
		if r.Method != http.MethodGet {
			t.Errorf("non-GET request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(405)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("x-api-key") == "" {
				w.WriteHeader(401)
				return
			}
			if r.URL.Query().Get("after_id") == "claude-sonnet-5-5" {
				_, _ = w.Write(fixture(t, "anthropic_page2.json"))
				return
			}
			_, _ = w.Write(fixture(t, "anthropic_page1.json"))
		case "/v1beta/models":
			if r.Header.Get("x-goog-api-key") == "" {
				w.WriteHeader(401)
				return
			}
			if r.URL.Query().Get("pageToken") == "page-two-token" {
				_, _ = w.Write(fixture(t, "gemini_page2.json"))
				return
			}
			_, _ = w.Write(fixture(t, "gemini_page1.json"))
		case "/models":
			_, _ = w.Write(fixture(t, "deepseek_models.json"))
		case "/user/balance":
			_, _ = w.Write(fixture(t, "deepseek_balance.json"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
}

func TestListersPageAndFilter(t *testing.T) {
	var hits int64
	srv := fixtureServer(t, &hits)
	defer srv.Close()
	ctx := context.Background()
	a := &Anthropic{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()}
	ms, err := a.List(ctx)
	if err != nil || len(ms) != 4 {
		t.Fatalf("anthropic: %v %d", err, len(ms))
	}
	if ms[0].Capabilities["web_search"] != true || ms[3].Lifecycle != "deprecated" || ms[3].RetiresAt == nil {
		t.Fatalf("anthropic caps or lifecycle: %+v", ms[3])
	}
	g := &Gemini{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()}
	gs, err := g.List(ctx)
	if err != nil || len(gs) != 3 { // the embedding model is dropped
		t.Fatalf("gemini: %v %d", err, len(gs))
	}
	for _, m := range gs {
		if m.Model == "gemini-3.8-flash-tts" && m.Capabilities["tools"] != false {
			t.Fatal("a speech model must not count as able to research")
		}
	}
	d := &DeepSeek{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()}
	ds, err := d.List(ctx)
	if err != nil || len(ds) != 2 || ds[0].Capabilities["images"] != true {
		t.Fatalf("deepseek: %v %+v", err, ds)
	}
	c, err := d.Credit(ctx)
	if err != nil || !c.Available || c.Balances[0].Total != "12.34" {
		t.Fatalf("credit: %v %+v", err, c)
	}
	if hits != 6 {
		t.Fatalf("expected 6 requests (2 pages each for two services, 2 for DeepSeek), got %d", hits)
	}
}

func TestServiceErrorNeverEchoesTheRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"error":{"message":"You exceeded your current quota"}}`))
	}))
	defer srv.Close()
	g := &Gemini{BaseURL: srv.URL, Key: "secret-placeholder-value", HTTP: srv.Client()}
	_, err := g.List(context.Background())
	if err == nil || strings.Contains(err.Error(), "secret-placeholder-value") || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("error: %v", err)
	}
}

// --- validation without a database ---

func TestKnobValidation(t *testing.T) {
	cases := []struct {
		key, raw string
		ok       bool
	}{
		{"research_max_turns", `40`, true},
		{"research_max_turns", `0`, false},
		{"research_max_turns", `2.5`, false},
		{"research_allowed_domains", `["https://CoinGecko.com/", "defillama.com"]`, true},
		{"research_allowed_domains", `["*", "x.com"]`, false},
		{"research_allowed_domains", `["not a domain"]`, false},
		{"research_roles", `["project"]`, false},
		{"research_roles", `["project", "onchain"]`, true},
		{"time_zone", `"Pacific/Auckland"`, true},
		{"time_zone", `"Mars/Base"`, false},
		{"schedule_fact_packs", `"21:45"`, true},
		{"schedule_fact_packs", `"25:00"`, false},
		{"quiet_hours_start", `""`, true},
		{"alerts_channel", `"carrier pigeon"`, false},
		{"research_team", `{"scout": {"max_turns": 3}}`, true},
		{"research_team", `{"ghost": {"max_turns": 3}}`, false},
		{"reconciliation_tolerances", `{"inbox_percent": 150}`, false},
	}
	for _, c := range cases {
		k, _ := knobs.Find(c.key)
		_, err := knobs.Validate(k, json.RawMessage(c.raw))
		if (err == nil) != c.ok {
			t.Errorf("%s %s: err=%v want ok=%v", c.key, c.raw, err, c.ok)
		}
	}
	k, _ := knobs.Find("research_allowed_domains")
	v, _ := knobs.Validate(k, json.RawMessage(`["https://CoinGecko.com/"]`))
	if got := v.([]string); got[0] != "coingecko.com" {
		t.Fatalf("normalised domain %v", got)
	}
}

func d(s string) *decimal.Decimal { v := decimal.RequireFromString(s); return &v }

func TestBudgetValidation(t *testing.T) {
	base := Budgets{DailyUSD: d("20"), PerSessionUSD: d("2"), PerBundleUSD: d("6"), TierDeepShare: decimal.NewFromFloat(0.5),
		TierStandardShare: decimal.NewFromFloat(0.2), AtCap: "wait", WarnPercents: []int{50, 80, 100}}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []BudgetsInput{
		{DailyUSD: d("0")},
		{MonthlyUSD: d("10")},
		{PerSessionUSD: d("25")},
		{TierDeepShare: d("0.1")},
		{WarnPercents: []int{50, 50}},
		{AtCap: func() *string { s := "panic"; return &s }()},
	}
	for i, in := range bad {
		if _, err := base.Apply(in); err == nil || !IsRefusal(err) {
			t.Errorf("case %d accepted: %v", i, err)
		}
	}
}

func TestPriceValidation(t *testing.T) {
	if _, err := (PriceInput{Input: d("1"), Output: d("2")}).Normalise("deepseek", "m"); err == nil {
		t.Fatal("DeepSeek needs peak and off-peak")
	}
	if _, err := (PriceInput{Input: d("0"), Output: d("0"), CacheRead: d("0")}).Normalise("anthropic", "m"); err == nil {
		t.Fatal("a free model must be refused")
	}
	if _, err := (PriceInput{Input: d("1"), Output: d("5"), CacheRead: d("0.1")}).Normalise("anthropic", "m"); err != nil {
		t.Fatal(err)
	}
}

func TestParsePolicyBothForms(t *testing.T) {
	obj, err := ParsePolicy([]byte(`{"contrarian": [{"provider": "Anthropic", "model": "m"}], "classify": []}`))
	if err != nil || obj[0].Task != "contrarian" || obj[0].Entries[0].Tier != "standard" || obj[0].Entries[0].Provider != "anthropic" {
		t.Fatalf("object form: %v %+v", err, obj)
	}
	arr, err := ParsePolicy([]byte(`[{"task": "compile", "entries": [{"provider": "deepseek", "model": "x", "tier": "cheap"}]}]`))
	if err != nil || arr[0].Entries[0].Tier != "cheap" {
		t.Fatalf("array form: %v", err)
	}
	sw := SwitchModel(arr, "deepseek", "x", "anthropic", "y")
	if sw[0].Entries[0].Model != "y" {
		t.Fatal("switch")
	}
}

// --- end to end against a throwaway database ---

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`update provider_settings set enabled = true, daily_cap_usd = null, monthly_cap_usd = null, max_concurrent = null, preferred_model = null`,
		`update provider_status set available = true, cooldown_until = null`,
		`delete from settings where key in ('research_max_turns', 'gate_thresholds', 'promote_floor')`,
		`insert into budgets (id, daily_usd) values (1, 20) on conflict (id) do update set daily_usd = 20, monthly_usd = null,
			per_session_usd = 2, per_bundle_usd = 6, tier_deep_share = 0.5, tier_standard_share = 0.2, at_cap = 'wait'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

type client struct {
	t   *testing.T
	mux *http.ServeMux
}

func (c client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func newClient(t *testing.T, pool *pgxpool.Pool) (client, *API) {
	a := &API{Pool: pool, Catalog: NewCatalog(pool)}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return client{t, mux}, a
}

func TestProviderSwitchEndToEnd(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	c, _ := newClient(t, pool)

	code, body := c.do("PUT", "/api/settings/providers/google", map[string]any{"enabled": false, "reason": "quota"})
	if code != 200 {
		t.Fatalf("put: %d %v", code, body)
	}
	auditID := int64(body["audit_id"].(float64))

	var on bool
	_ = pool.QueryRow(context.Background(), `select enabled from provider_settings where provider = 'google'`).Scan(&on)
	if on {
		t.Fatal("google still on")
	}
	// resolution names the reason
	_, res := c.do("GET", "/api/settings/policy/resolved", nil)
	found := false
	for _, j := range res["jobs"].([]any) {
		for _, s := range j.(map[string]any)["skipped"].([]any) {
			sk := s.(map[string]any)
			if sk["entry"].(map[string]any)["provider"] == "google" {
				if sk["reason"] != "turned off by you" {
					t.Fatalf("reason %v", sk["reason"])
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no job skipped google")
	}
	// the card says so
	_, card := c.do("GET", "/api/settings/providers/google", nil)
	if card["state"] != "off" {
		t.Fatalf("card state %v", card["state"])
	}
	// every service may be off: the answer says what it means, and every
	// entry of every job is skipped as turned off, with the jobs waiting
	c.do("PUT", "/api/settings/providers/anthropic", map[string]any{"enabled": false})
	code, body = c.do("PUT", "/api/settings/providers/deepseek", map[string]any{"enabled": false})
	if code != 200 || body["all_off"] != true || body["note"] != NoAI {
		t.Fatalf("all off: %d %v", code, body)
	}
	_, res = c.do("GET", "/api/settings/policy/resolved", nil)
	for _, j := range res["jobs"].([]any) {
		jm := j.(map[string]any)
		if jm["chosen"] != nil || jm["waiting"] != true || !strings.Contains(jm["sentence"].(string), "No AI service is on") {
			t.Fatalf("job with every service off: %v", jm)
		}
		for _, sk := range jm["skipped"].([]any) {
			if r := sk.(map[string]any)["reason"]; r != "turned off by you" {
				t.Fatalf("reason %v", r)
			}
		}
	}
	c.do("PUT", "/api/settings/providers/anthropic", map[string]any{"enabled": true})
	c.do("PUT", "/api/settings/providers/deepseek", map[string]any{"enabled": true})

	// history and revert
	_, _ = c.do("GET", "/api/settings/history?area=provider", nil)
	code, body = c.do("POST", "/api/settings/history/"+itoa(auditID)+"/revert", nil)
	if code != 200 {
		t.Fatalf("revert: %d %v", code, body)
	}
	_ = pool.QueryRow(context.Background(), `select enabled from provider_settings where provider = 'google'`).Scan(&on)
	if !on {
		t.Fatal("revert did not turn google back on")
	}
	var n int
	_ = pool.QueryRow(context.Background(), `select count(*) from settings_audit where reverted_from = $1`, auditID).Scan(&n)
	if n != 1 {
		t.Fatalf("revert audit rows %d", n)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestPolicyValidationAndVersions(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	c, _ := newClient(t, pool)
	ctx := context.Background()
	before, err := Active(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	bad := []map[string]any{
		{"policy": []any{map[string]any{"task": "grounded_search", "entries": []any{map[string]any{"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}}}}},
		{"policy": []any{map[string]any{"task": "classify", "entries": []any{map[string]any{"provider": "deepseek", "model": "no-such-model", "tier": "cheap"}}}}},
		{"policy": []any{map[string]any{"task": "classify", "entries": []any{}}}},
		{"policy": []any{map[string]any{"task": "dance", "entries": []any{map[string]any{"provider": "deepseek", "model": "deepseek-flash"}}}}},
	}
	for i, b := range bad {
		code, body := c.do("PUT", "/api/settings/policy", b)
		if code != 422 || body["problems"] == nil {
			t.Errorf("bad policy %d: %d %v", i, code, body)
		}
	}
	// a model listed but unpriced is refused with the plain sentence
	_, _ = pool.Exec(ctx, `insert into model_catalog (provider, model, source, listed) values ('deepseek', 'deepseek-unpriced-test', 'api', true) on conflict (provider, model) do update set listed = true, last_seen = now() + interval '1 hour'`)
	code, body := c.do("PUT", "/api/settings/policy", map[string]any{"policy": []any{map[string]any{"task": "classify",
		"entries": []any{map[string]any{"provider": "deepseek", "model": "deepseek-unpriced-test", "tier": "cheap"}}}}})
	if code != 422 || !strings.Contains(body["error"].(string), "no price yet") {
		t.Fatalf("unpriced: %d %v", code, body)
	}
	// a good one makes a version; revert brings the old one back
	good := before.Policy
	good = SwitchModel(good, "anthropic", "claude-sonnet-5-5", "anthropic", "claude-haiku-5-5")
	code, body = c.do("PUT", "/api/settings/policy", map[string]any{"policy": good, "note": "test"})
	if code != 200 {
		t.Fatalf("good: %d %v", code, body)
	}
	id := int64(body["audit_id"].(float64))
	code, _ = c.do("POST", "/api/settings/history/"+itoa(id)+"/revert", nil)
	if code != 200 {
		t.Fatalf("revert %d", code)
	}
	after, _ := Active(ctx, pool)
	a, _ := json.Marshal(after.Policy)
	b, _ := json.Marshal(before.Policy)
	if string(a) != string(b) || after.ID == before.ID {
		t.Fatal("revert did not restore the policy as a new version")
	}
	// preview and bulk never save
	_, prev := c.do("POST", "/api/settings/policy/bulk", map[string]any{"action": "preset", "preset": "thrifty"})
	if prev["jobs"] == nil {
		t.Fatalf("bulk: %v", prev)
	}
	still, _ := Active(ctx, pool)
	if still.ID != after.ID {
		t.Fatal("bulk saved a version")
	}
}

func TestBudgetsKnobsPricesAndLegacyRaise(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	c, _ := newClient(t, pool)
	ctx := context.Background()
	code, body := c.do("PUT", "/api/settings/budgets", map[string]any{"daily_usd": "0"})
	if code != 422 {
		t.Fatalf("zero budget accepted: %v", body)
	}
	code, _ = c.do("PUT", "/api/settings/budgets", map[string]any{"daily_usd": "30", "monthly_usd": "400", "warn_percents": []int{80, 50}})
	if code != 200 {
		t.Fatal(code)
	}
	b, _ := GetBudgets(ctx, pool)
	if !b.DailyUSD.Equal(decimal.NewFromInt(30)) || b.WarnPercents[0] != 50 {
		t.Fatalf("budgets %+v", b)
	}
	code, body = c.do("PUT", "/api/settings/knobs/research_max_turns", map[string]any{"value": 9000})
	if code != 422 {
		t.Fatalf("knob range: %v", body)
	}
	code, _ = c.do("PUT", "/api/settings/knobs/research_max_turns", map[string]any{"value": 25})
	if code != 200 || knobs.Int(ctx, pool, "research_max_turns") != 25 {
		t.Fatal("knob not saved")
	}
	code, body = c.do("PUT", "/api/settings/prices/anthropic/claude-haiku-5-5", map[string]any{"input_per_m": "0.2", "output_per_m": "1", "cache_read_per_m": "0.02"})
	if code != 200 {
		t.Fatalf("price: %d %v", code, body)
	}
	p, _ := CurrentPrice(ctx, pool, "anthropic", "claude-haiku-5-5")
	if !p.Input.Equal(decimal.RequireFromString("0.2")) {
		t.Fatalf("price %v", p.Input)
	}
	code, _ = c.do("PUT", "/api/settings/prices/anthropic/claude-not-listed", map[string]any{"input_per_m": "1", "output_per_m": "1", "cache_read_per_m": "0"})
	if code != 422 {
		t.Fatal("a price for an unlisted model was accepted")
	}
	_, _ = c.do("GET", "/api/settings/knobs", nil)
}

func TestCatalogRefreshFromFixtures(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	var hits int64
	srv := fixtureServer(t, &hits)
	defer srv.Close()
	cat := &Catalog{Pool: pool, Build: func() ([]Lister, map[string]CreditChecker, map[string]string) {
		ds := &DeepSeek{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()}
		return []Lister{&Anthropic{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()},
				&Gemini{BaseURL: srv.URL, Key: "test-placeholder", HTTP: srv.Client()}, ds},
			map[string]CreditChecker{"deepseek": ds}, map[string]string{}
	}}
	res := cat.Refresh(context.Background(), "", true)
	for _, r := range res {
		if !r.OK || r.Error != "" {
			t.Fatalf("%s: %s", r.Provider, r.Error)
		}
	}
	a := &API{Pool: pool, Catalog: cat}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	c := client{t, mux}
	_, body := c.do("GET", "/api/settings/catalog", nil)
	models := body["models"].([]any)
	var sawRetiring, sawNoPrice bool
	for _, m := range models {
		mm := m.(map[string]any)
		if mm["model"] == "claude-example-old-1" && mm["retiring_soon"] == true {
			sawRetiring = true
		}
		if mm["model"] == "claude-example-old-1" && mm["why"] == "add a price to use it" {
			sawNoPrice = true
		}
	}
	if !sawRetiring || !sawNoPrice {
		t.Fatal("badges missing")
	}
	var credit []byte
	_ = pool.QueryRow(context.Background(), `select credit from provider_settings where provider = 'deepseek'`).Scan(&credit)
	if !strings.Contains(string(credit), "12.34") {
		t.Fatalf("credit %s", credit)
	}
	// a second click inside a minute does not ask again
	before := hits
	cat.Refresh(context.Background(), "deepseek", false)
	if hits != before {
		t.Fatal("refreshed twice inside the minimum gap")
	}
}

func TestGatePreviewAndSave(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	c, _ := newClient(t, pool)
	code, body := c.do("PUT", "/api/settings/gate", map[string]any{"thresholds": map[string]any{"max_top10_share": 2}})
	if code != 422 {
		t.Fatalf("bad gate accepted: %v", body)
	}
	code, body = c.do("POST", "/api/settings/gate/preview", map[string]any{"preset": "loose"})
	if code != 200 || body["sentence"] == nil {
		t.Fatalf("preview: %d %v", code, body)
	}
	code, _ = c.do("PUT", "/api/settings/gate", map[string]any{"preset": "strict"})
	if code != 200 {
		t.Fatal(code)
	}
}
