package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

func newAPI(t *testing.T) (*testRig, *http.ServeMux) {
	h := newMandate(t)
	mux := http.NewServeMux()
	registerRoutes(mux, h.store, h.store, authz.Bearer("tok"), func(context.Context) (*Engine, error) { return h.eng, nil })
	return h, mux
}

func call(mux *http.ServeMux, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAPIStartDecideAndDetail(t *testing.T) {
	h, mux := newAPI(t)
	lowPriority(h)
	if rec := call(mux, "POST", "/api/workflows/research/runs", `{"subject":{"name":"Foo"}}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	rec := call(mux, "POST", "/api/workflows/research/runs", `{"subject":{"name":"Foo","kind":"token"}}`, "tok")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	var run Run
	_ = json.Unmarshal(rec.Body.Bytes(), &run)
	h.drive(3, 0.01, nil)

	rec = call(mux, "GET", "/api/gates", "", "")
	var gates []Gate
	_ = json.Unmarshal(rec.Body.Bytes(), &gates)
	if len(gates) != 1 {
		t.Fatalf("pending gates %d: %s", len(gates), rec.Body)
	}
	if rec := call(mux, "PUT", "/api/gates/"+gates[0].ID, `{"decision":"maybe"}`, "tok"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad decision: %d", rec.Code)
	}
	if rec := call(mux, "PUT", "/api/gates/"+gates[0].ID, `{"decision":"approve","note":"ok"}`, "tok"); rec.Code != http.StatusOK {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body)
	}
	if rec := call(mux, "PUT", "/api/gates/"+gates[0].ID, `{"decision":"reject"}`, "tok"); rec.Code != http.StatusConflict {
		t.Fatalf("second decision: %d", rec.Code)
	}
	rec = call(mux, "GET", "/api/workflows/runs/"+run.ID, "", "")
	var d RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || len(d.StageRuns) < 2 || len(d.Gates) != 1 {
		t.Fatalf("detail %d %s", rec.Code, rec.Body)
	}
	if rec := call(mux, "GET", "/api/workflows/runs/nope", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing run: %d", rec.Code)
	}
	if rec := call(mux, "POST", "/api/workflows/nope/runs", `{}`, "tok"); rec.Code != http.StatusConflict {
		t.Fatalf("unknown workflow: %d", rec.Code)
	}
	if rec := call(mux, "GET", "/api/workflows", "", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "weekly_watch") {
		t.Fatalf("definitions: %d", rec.Code)
	}
	if rec := call(mux, "GET", "/api/retro/metrics", "", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "heldout") {
		t.Fatalf("metrics: %d %s", rec.Code, rec.Body)
	}
}

func TestAPIProposalsAndTopUp(t *testing.T) {
	h, mux := newAPI(t)
	if rec := call(mux, "POST", "/api/proposals", `{"title":"x","metric":"vibes","expected_delta":1}`, "tok"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad metric: %d", rec.Code)
	}
	rec := call(mux, "POST", "/api/proposals", `{"title":"x","metric":"spearman","expected_delta":0.02,"change_kind":"weights"}`, "tok")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := call(mux, "GET", "/api/proposals", "", ""); !strings.Contains(rec.Body.String(), "spearman") {
		t.Fatalf("list: %s", rec.Body)
	}
	r := h.startResearch()
	if rec := call(mux, "POST", "/api/workflows/runs/"+r.ID+"/topup", `{"usd":-1}`, "tok"); rec.Code != http.StatusConflict {
		t.Fatalf("negative top-up: %d", rec.Code)
	}
	if rec := call(mux, "POST", "/api/workflows/runs/"+r.ID+"/topup", `{"usd":2}`, "tok"); rec.Code != http.StatusOK {
		t.Fatalf("top-up: %d %s", rec.Code, rec.Body)
	}
	if got := h.run(r.ID); got.BudgetUSD != 3 {
		t.Fatalf("budget %.2f", got.BudgetUSD)
	}
}

func TestRegisterRoutesDoesNotPanic(t *testing.T) {
	// The real constructor with a nil pool: registration must not touch it.
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, authz.Bearer("t"))
	mux.HandleFunc("GET /api/subjects", func(http.ResponseWriter, *http.Request) {})
}
