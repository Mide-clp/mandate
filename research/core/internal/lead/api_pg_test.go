package lead

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPGSwitchConfirmAndBudgetGate(t *testing.T) {
	f := setup(t)
	f.set("lead_enabled", `false`)
	mux := http.NewServeMux()
	RegisterRoutes(mux, f.pool, nil)
	do := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := do("PUT", "/api/lead/settings", `{"enabled": true}`)
	if code != http.StatusConflict || out["cost_usd"] != 0.15 || !strings.Contains(fmt.Sprint(out["error"]), "$0.15") {
		t.Fatalf("on without the cost: %d %v", code, out)
	}
	code, _ = do("PUT", "/api/lead/settings", `{"enabled": true, "confirm_cost_usd": 0.05}`)
	if code != http.StatusConflict {
		t.Fatal("a stale cost was accepted")
	}
	code, out = do("PUT", "/api/lead/settings", `{"enabled": true, "confirm_cost_usd": 0.15}`)
	if code != http.StatusOK || out["config"].(map[string]any)["enabled"] != true {
		t.Fatalf("on: %d %v", code, out)
	}
	if f.one(`select count(*)::text from settings_audit where key = 'lead_enabled' and reason like '%$0.15 a day%'`) == "0" {
		t.Fatal("the switch was not audited with its cost")
	}
	f.set("budget_lead", `{"usd": 0}`)
	if code, out = do("POST", "/api/lead/runs", ``); code != http.StatusConflict || !strings.Contains(fmt.Sprint(out["error"]), "budget") {
		t.Fatalf("over budget: %d %v", code, out)
	}
	f.set("budget_lead", `{"usd": 0.15}`)
	code, _ = do("PUT", "/api/lead/settings", `{"enabled": false}`)
	if code != http.StatusOK {
		t.Fatal("off")
	}
	if code, out = do("POST", "/api/lead/runs", ``); code != http.StatusConflict || !strings.Contains(fmt.Sprint(out["error"]), "switched off") {
		t.Fatalf("off run: %d %v", code, out)
	}
	if code, _ = do("GET", "/api/lead", ``); code != http.StatusOK {
		t.Fatal("header")
	}
}
