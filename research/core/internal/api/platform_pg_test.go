package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// A small schema in the shape of an app's settings.schema.json: two plain
// keys (one needing the meme.budget confirm on a raise) and a versioned key.
const testSchema = `{"app": "meme", "title": "Memecoin app",
 "groups": [{"id": "ai", "title": "AI budget", "fields": [
   {"key": "meme.ai_line_usd", "label": "Daily AI budget", "type": "number", "unit": "USD", "min": 0, "max": 50, "confirm": "meme.budget"},
   {"key": "meme.watch_rows", "label": "Watchlist rows", "type": "integer", "min": 5, "max": 50},
   {"key": "meme.models_tier", "label": "Model tier", "type": "choice", "options": [{"value": "cheapest_usable"}, {"value": "next"}]}]},
  {"id": "mode", "title": "Mode", "fields": [
   {"key": "meme.mode", "label": "Mode", "type": "mode_switch", "options": [{"value": "paper"}, {"value": "live"}]}]}],
 "versioned": {"key": "meme.rails", "label": "Risk limits", "fields": [
   {"key": "entry_size_sol", "label": "Entry size", "type": "number", "min": 0, "max": 10, "unit": "SOL", "confirm": "meme.budget"},
   {"key": "breakers.loss_streak", "label": "Loss streak breaker", "type": "integer", "min": 1, "max": 50, "confirm": "meme.budget"}]}}`

type platformRig struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    http.Handler
	mu   sync.Mutex
	seen []*http.Request // what the stand-in meme-core received
}

func newPlatformRig(t *testing.T) *platformRig {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meme.settings.schema.json"), []byte(testSchema), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLATFORM_SCHEMAS_DIR", dir)
	rig := &platformRig{t: t, pool: pool}
	desk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rig.mu.Lock()
		rig.seen = append(rig.seen, r.Clone(context.Background()))
		rig.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/healthz" {
			_, _ = w.Write([]byte(`{"ok": true, "state": "halted"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"path": r.URL.Path, "auth": r.Header.Get("Authorization")})
	}))
	t.Cleanup(desk.Close)
	t.Setenv("MEME_CORE_URL", desk.URL)
	rig.h = New(pool, "tok", "/nonexistent").Handler()
	return rig
}

func (g *platformRig) do(method, path, body string, hdr map[string]string) (int, map[string]any) {
	g.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

var bearer = map[string]string{"Authorization": "Bearer tok"}

func (g *platformRig) budgetToken(key, value string) string {
	g.t.Helper()
	code, out := g.do(http.MethodGet, "/api/confirm/meme.budget?key="+url.QueryEscape(key)+"&value="+url.QueryEscape(value), "", nil)
	tok, _ := out["token"].(string)
	if code != http.StatusOK || tok == "" {
		g.t.Fatalf("meme.budget confirm for %s: %d %v", key, code, out)
	}
	return tok
}

// The platform settings routes: the schema as
// registered, the segment's values and rule sets, plain key writes and new
// rule sets, with the meme.budget confirm on a raise and none on a cut.
func TestPlatformSettingsRoutes(t *testing.T) {
	g := newPlatformRig(t)

	if code, out := g.do(http.MethodGet, "/api/platform/settings/schema?app=meme", "", nil); code != http.StatusOK || out["title"] != "Memecoin app" {
		t.Fatalf("schema: %d %v", code, out)
	}
	if code, _ := g.do(http.MethodGet, "/api/platform/settings/schema?app=research", "", nil); code != http.StatusNotFound {
		t.Fatalf("research schema: %d, want 404 (its settings stay in public.settings)", code)
	}

	// plain keys
	if code, _ := g.do(http.MethodPut, "/api/platform/settings/meme.watch_rows", `{"value": 12}`, nil); code != http.StatusUnauthorized {
		t.Fatalf("write without the bearer: %d", code)
	}
	if code, out := g.do(http.MethodPut, "/api/platform/settings/meme.watch_rows", `{"value": 12, "note": "test"}`, bearer); code != http.StatusOK {
		t.Fatalf("watch_rows: %d %v", code, out)
	}
	for _, bad := range []struct{ key, body string }{
		{"meme.watch_rows", `{"value": 500}`},
		{"meme.watch_rows", `{"value": 7.5}`},
		{"meme.models_tier", `{"value": "best"}`},
		{"meme.not_a_key", `{"value": 1}`},
		{"meme.rails", `{"value": {}}`},
		{"research.x", `{"value": 1}`},
	} {
		if code, _ := g.do(http.MethodPut, "/api/platform/settings/"+bad.key, bad.body, bearer); code != http.StatusBadRequest && code != http.StatusNotFound {
			t.Errorf("PUT %s %s: %d, want refused", bad.key, bad.body, code)
		}
	}
	// the Chats group's refresh request: the one internal key the operator
	// writes, an RFC 3339 time only; the other chat internals stay closed
	if code, out := g.do(http.MethodPut, "/api/platform/settings/meme.tg.refresh_requested_at", `{"value": "2026-11-08T12:00:00Z"}`, bearer); code != http.StatusOK {
		t.Fatalf("refresh request: %d %v", code, out)
	}
	for _, bad := range []struct{ key, body string }{
		{"meme.tg.refresh_requested_at", `{"value": "soon"}`},
		{"meme.tg.refresh_requested_at", `{"value": 5}`},
		{"meme.tg.available", `{"value": []}`},
		{"meme.tg.notify_chat", `{"value": null}`},
	} {
		if code, _ := g.do(http.MethodPut, "/api/platform/settings/"+bad.key, bad.body, bearer); code != http.StatusBadRequest {
			t.Errorf("PUT %s %s: %d, want 400", bad.key, bad.body, code)
		}
	}
	// a raise needs the confirm, bound to the exact value
	if code, out := g.do(http.MethodPut, "/api/platform/settings/meme.ai_line_usd", `{"value": 4}`, bearer); code != http.StatusPreconditionRequired || out["confirm"] != "meme.budget" {
		t.Fatalf("raise without confirm: %d %v", code, out)
	}
	tok := g.budgetToken("meme.ai_line_usd", "5")
	if code, _ := g.do(http.MethodPut, "/api/platform/settings/meme.ai_line_usd", `{"value": 4}`,
		map[string]string{"Authorization": "Bearer tok", "X-Confirm-Token": tok}); code != http.StatusConflict {
		t.Fatalf("a token for 5 saved 4: %d", code)
	}
	tok = g.budgetToken("meme.ai_line_usd", "4")
	if code, out := g.do(http.MethodPut, "/api/platform/settings/meme.ai_line_usd", `{"value": 4.0}`,
		map[string]string{"Authorization": "Bearer tok", "X-Confirm-Token": tok}); code != http.StatusOK {
		t.Fatalf("raise with confirm: %d %v", code, out)
	}
	if code, out := g.do(http.MethodPut, "/api/platform/settings/meme.ai_line_usd", `{"value": 3}`, bearer); code != http.StatusOK {
		t.Fatalf("a cut needs no confirm: %d %v", code, out)
	}
	var audits int
	if err := g.pool.QueryRow(context.Background(), `select count(*) from platform.settings_audit where app = 'meme' and actor = 'operator'`).Scan(&audits); err != nil || audits != 4 { // three money writes and the refresh request
		t.Fatalf("audit rows %d %v", audits, err)
	}

	// rule sets
	rails := `{"entry_size_sol": 0.05, "breakers": {"loss_streak": 5}, "extra": "kept"}`
	if code, _ := g.do(http.MethodPost, "/api/platform/settings/meme.rails", `{"value": `+rails+`}`, bearer); code != http.StatusBadRequest {
		t.Fatalf("a rule set without a note: %d", code)
	}
	if code, _ := g.do(http.MethodPost, "/api/platform/settings/meme.rails", `{"value": {"entry_size_sol": 0.05}, "note": "x"}`, bearer); code != http.StatusBadRequest {
		t.Fatalf("a rule set missing a field: %d", code)
	}
	if code, _ := g.do(http.MethodPost, "/api/platform/settings/meme.rails", `{"value": `+rails+`, "note": "first"}`, bearer); code != http.StatusPreconditionRequired {
		t.Fatalf("first rule set without confirm: %d", code)
	}
	tok = g.budgetToken("meme.rails", rails)
	if code, out := g.do(http.MethodPost, "/api/platform/settings/meme.rails", `{"value": `+rails+`, "note": "first"}`,
		map[string]string{"Authorization": "Bearer tok", "X-Confirm-Token": tok}); code != http.StatusCreated || out["version"] != float64(1) {
		t.Fatalf("v1: %d %v", code, out)
	}
	cut := `{"entry_size_sol": 0.04, "breakers": {"loss_streak": 4}}`
	if code, out := g.do(http.MethodPost, "/api/platform/settings/meme.rails", `{"value": `+cut+`, "note": "smaller"}`, bearer); code != http.StatusCreated || out["version"] != float64(2) {
		t.Fatalf("v2 (a cut): %d %v", code, out)
	}
	code, seg := g.do(http.MethodGet, "/api/platform/settings?app=meme", "", nil)
	if code != http.StatusOK {
		t.Fatalf("segment: %d", code)
	}
	vals, _ := seg["values"].(map[string]any)
	if vals["meme.ai_line_usd"] != float64(3) || vals["meme.watch_rows"] != float64(12) {
		t.Fatalf("values %v", vals)
	}
	v, _ := seg["versioned"].(map[string]any)
	active, _ := v["active"].(map[string]any)
	versions, _ := v["versions"].([]any)
	if active["version"] != float64(2) || len(versions) != 2 {
		t.Fatalf("versioned %v", v)
	}
}

// The switcher contract and the proxy.
func TestPlatformAppsAndMemeProxy(t *testing.T) {
	g := newPlatformRig(t)

	code, out := g.do(http.MethodGet, "/api/platform/apps", "", nil)
	if code != http.StatusOK {
		t.Fatalf("apps: %d", code)
	}
	apps, _ := out["apps"].([]any)
	if len(apps) != 2 {
		t.Fatalf("apps %v", out)
	}
	states := map[string]any{}
	for _, a := range apps {
		m := a.(map[string]any)
		states[m["id"].(string)] = m["state"]
	}
	if states["research"] != "running" || states["meme"] != "halted" {
		t.Fatalf("states %v", states)
	}
	if k, _ := out["kill"].(map[string]any); k["stopped"] != false {
		t.Fatalf("kill %v", out["kill"])
	}
	// The switcher's platform links are the neutral platform pages, and
	// the bell is every app's unread split by group.
	hrefs := map[string]any{}
	for _, sv := range out["services"].([]any) {
		m := sv.(map[string]any)
		hrefs[m["id"].(string)] = m["href"]
	}
	if hrefs["alerts"] != "/platform/notifications" || hrefs["settings"] != "/platform/settings" || hrefs["money"] != "/platform/spend" {
		t.Fatalf("services %v", hrefs)
	}
	if p, _ := out["platform"].(map[string]any); p["href"] != "/platform" {
		t.Fatalf("platform %v", out["platform"])
	}
	if b, _ := out["bell"].(map[string]any); b["by_app"] == nil {
		t.Fatalf("bell %v", out["bell"])
	}

	// /meme/* reaches meme-core with the path unchanged and no cookie
	code, out = g.do(http.MethodGet, "/meme/api/home", "", map[string]string{"Cookie": "mandate_research_session=abc"})
	if code != http.StatusOK || out["path"] != "/meme/api/home" {
		t.Fatalf("proxy: %d %v", code, out)
	}
	g.mu.Lock()
	last := g.seen[len(g.seen)-1]
	g.mu.Unlock()
	if last.Header.Get("Cookie") != "" {
		t.Fatal("the platform session cookie reached meme-core")
	}
	if code, _ := g.do(http.MethodPost, "/meme/api/supervisor/run", `{}`, nil); code != http.StatusUnauthorized {
		t.Fatalf("an unsigned write through the proxy: %d", code)
	}
	if code, out := g.do(http.MethodPost, "/meme/api/supervisor/run", `{}`, bearer); code != http.StatusOK || out["auth"] != "Bearer tok" {
		t.Fatalf("a bearer write through the proxy: %d %v", code, out)
	}
	// the desk's own confirms go to meme-core; meme.budget is the platform's
	if code, out := g.do(http.MethodGet, "/api/confirm/meme.halt_off", "", bearer); code != http.StatusOK || out["path"] != "/api/confirm/meme.halt_off" {
		t.Fatalf("meme.halt_off: %d %v", code, out)
	}
	// The meme.live confirm (and every meme.* confirm) is checked as a
	// write and sent on with the operator's bearer, so the console's signed
	// in session gets its token; with neither a bearer nor a session it is
	// refused here and never reaches meme-core.
	g.mu.Lock()
	before := len(g.seen)
	g.mu.Unlock()
	if code, _ := g.do(http.MethodGet, "/api/confirm/meme.live", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("an unsigned meme.live confirm: %d", code)
	}
	g.mu.Lock()
	if len(g.seen) != before {
		g.mu.Unlock()
		t.Fatal("an unsigned meme.live confirm reached meme-core")
	}
	g.mu.Unlock()
	if code, out := g.do(http.MethodGet, "/api/confirm/meme.live", "", bearer); code != http.StatusOK || out["auth"] != "Bearer tok" ||
		out["path"] != "/api/confirm/meme.live" {
		t.Fatalf("meme.live with the bearer: %d %v", code, out)
	}
	// the console's case: a signed in session (no bearer) from its own page
	sreq := httptest.NewRequest(http.MethodPost, "/api/session", bytes.NewBufferString(`{"token": "tok"}`))
	sreq.Header.Set("Content-Type", "application/json")
	sreq.Header.Set("Origin", "http://127.0.0.1:8787")
	srec := httptest.NewRecorder()
	g.h.ServeHTTP(srec, sreq)
	var cookie string
	for _, c := range srec.Result().Cookies() {
		if c.Name == "mandate_research_session" || strings.Contains(c.Name, "session") {
			cookie = c.Name + "=" + c.Value
		}
	}
	if srec.Code != http.StatusOK || cookie == "" {
		t.Fatalf("sign in: %d", srec.Code)
	}
	if code, out := g.do(http.MethodGet, "/api/confirm/meme.live", "", map[string]string{"Cookie": cookie,
		"Referer": "http://127.0.0.1:8787/platform/settings"}); code != http.StatusOK || out["auth"] != "Bearer tok" {
		t.Fatalf("meme.live from a signed in session: %d %v", code, out)
	}
	g.mu.Lock()
	if last := g.seen[len(g.seen)-1]; last.Header.Get("Cookie") != "" {
		g.mu.Unlock()
		t.Fatal("the session cookie reached meme-core")
	}
	g.mu.Unlock()
	if code, _ := g.do(http.MethodGet, "/api/confirm/meme.live", "", map[string]string{"Cookie": cookie,
		"Referer": "http://evil.example/"}); code != http.StatusForbidden {
		t.Fatalf("meme.live from a foreign page: %d", code)
	}
	// an OPTIONS skips the write check, so it is never sent on with the bearer
	if _, out := g.do(http.MethodOptions, "/meme/api/home", "", nil); out["auth"] != "" {
		t.Fatalf("OPTIONS carried the bearer: %v", out)
	}
}

// The research routes read only research rows: another app's events,
// spend and notifications never reach the tape, Money or the bell unless
// asked for by name.
func TestResearchRoutesFilterApp(t *testing.T) {
	g := newPlatformRig(t)
	ctx := context.Background()
	must := func(q string) {
		t.Helper()
		if _, err := g.pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`insert into platform.verbs (app, verb) values ('meme', 'screened') on conflict do nothing`)
	must(`insert into cost_ledger (kind, provider, model, called_at, usage_raw, cost_usd, request_id, app)
		values ('meme_supervisor', 'deepseek', 'deepseek-flash', now(), '{}', 0.5, 'filter_test', 'meme'),
		       ('other', 'deepseek', 'deepseek-flash', now(), '{}', 0.25, 'filter_test', 'research')`)
	must(`insert into notifications (kind, severity, title, entity, dedupe_key, app)
		values ('meme_halt', 'needs_you', 'desk', 'filter_test', 'meme:filter-1', 'meme')`)

	money := func(app string) map[string]any {
		_, out := g.do(http.MethodGet, "/api/money/home"+app, "", nil)
		return out
	}
	if r := money(""); r["spent_today"] != "0.25000000" && r["spent_today"] != "0.25" {
		by := r["by_app"]
		t.Fatalf("research spend %v (by_app %v)", r["spent_today"], by)
	}
	if r := money("?app=all"); r["by_app"].(map[string]any)["meme"] == nil {
		t.Fatalf("by_app %v", r["by_app"])
	}
	if code, _ := g.do(http.MethodGet, "/api/money/home?app=crypto", "", nil); code != http.StatusBadRequest {
		t.Fatalf("unknown app: %d", code)
	}
	_, c := g.do(http.MethodGet, "/api/notifications/count", "", nil)
	if c["needs_you"] != float64(0) {
		t.Fatalf("the research bell counted a desk row: %v", c)
	}
	_, c = g.do(http.MethodGet, "/api/notifications/count?app=meme", "", nil)
	if c["needs_you"] != float64(1) {
		t.Fatalf("the desk's bell: %v", c)
	}
	_, l := g.do(http.MethodGet, "/api/money/ledger?group_by=app&app=all", "", nil)
	if rows, _ := l["rows"].([]any); len(rows) != 2 {
		t.Fatalf("ledger by app %v", l)
	}
}

// TestModeSwitchNotWritable: a mode_switch field is never written
// through the platform settings API, whatever the value or the token: the
// Mode control runs the desk's own switch (PUT /meme/api/policy/mode), and
// the database refuses the key from this caller too (platform 0005).
func TestModeSwitchNotWritable(t *testing.T) {
	g := newPlatformRig(t)
	for _, body := range []string{`{"value": "live"}`, `{"value": "paper"}`} {
		code, out := g.do(http.MethodPut, "/api/platform/settings/meme.mode", body, bearer)
		msg, _ := out["error"].(string)
		if code != http.StatusConflict || !strings.Contains(msg, "Mode control") || !strings.Contains(msg, "/meme/api/policy/mode") {
			t.Fatalf("PUT meme.mode %s: %d %v", body, code, out)
		}
	}
	var n int
	if err := g.pool.QueryRow(context.Background(), `select count(*) from platform.settings_audit where app = 'meme' and key = 'meme.mode' and actor = 'operator'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d operator writes of meme.mode", n)
	}
	// The schema still serves the field, so the console can draw the control.
	code, out := g.do(http.MethodGet, "/api/platform/settings/schema?app=meme", "", nil)
	if code != http.StatusOK || !strings.Contains(fmt.Sprint(out["groups"]), "mode_switch") {
		t.Fatalf("schema: %d %v", code, out)
	}
}
