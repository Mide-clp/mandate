package trading

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

func passingCounts() GateCounts {
	now := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	return GateCounts{Version: "v1", Mode: "paper", ActivatedAt: now.Add(-15 * 24 * time.Hour), Now: now,
		Authorizations: 31, PaperFills: 20, Reconciled: 10, ReconciledWithin: 8, TrailingStops: 1, TakeProfits: 1}
}

func TestPaperGate(t *testing.T) {
	if r := EvaluatePaperGate(passingCounts()); !r.Passed || len(r.Reasons) != 0 {
		t.Fatalf("expected pass: %v", r.Reasons)
	}
	cases := []struct {
		name string
		mut  func(*GateCounts)
		want string
	}{
		{"too few days", func(c *GateCounts) { c.ActivatedAt = c.Now.Add(-13 * 24 * time.Hour) }, "days in paper"},
		{"too few authorizations", func(c *GateCounts) { c.Authorizations = 29 }, "authorizations, need 30"},
		{"both must hold: days ok, auths short", func(c *GateCounts) { c.ActivatedAt = c.Now.Add(-60 * 24 * time.Hour); c.Authorizations = 5 }, "authorizations, need 30"},
		{"both must hold: auths ok, days short", func(c *GateCounts) { c.Authorizations = 500; c.ActivatedAt = c.Now.Add(-time.Hour) }, "days in paper"},
		{"nothing reconciled", func(c *GateCounts) { c.Reconciled, c.ReconciledWithin = 0, 0 }, "no paper fill has been reconciled"},
		{"reconcile share low", func(c *GateCounts) { c.ReconciledWithin = 7 }, "need 80%"},
		{"no trailing stop", func(c *GateCounts) { c.TrailingStops = 0 }, "trailing-stop"},
		{"no take profit", func(c *GateCounts) { c.TakeProfits = 0 }, "take-profit"},
		{"order over cap", func(c *GateCounts) { c.OrdersOverCap = 1 }, "escaped the position cap"},
		{"already live", func(c *GateCounts) { c.Mode = "live" }, "already in live"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			counts := passingCounts()
			c.mut(&counts)
			r := EvaluatePaperGate(counts)
			if r.Passed {
				t.Fatal("expected fail")
			}
			if !strings.Contains(strings.Join(r.Reasons, "; "), c.want) {
				t.Fatalf("reasons %v lack %q", r.Reasons, c.want)
			}
			if r.Reconciliation == "" || r.ExitCriteria == "" {
				t.Fatal("reconciliation and exit criteria must always be recorded")
			}
		})
	}
}

func TestOverlayParams(t *testing.T) {
	p, err := OverlayParams(policy.DefaultParams(), json.RawMessage(`{"max_position_sol": 0.05, "size_curve": {"floor": 0.5, "score_full": 90, "confidence_full": 0.95, "exponent": 1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.MaxPositionSOL != 0.05 || p.SizeCurve.Floor != 0.5 || p.MinScore != policy.DefaultParams().MinScore {
		t.Fatalf("overlay %+v", p)
	}
	if _, err := OverlayParams(policy.DefaultParams(), json.RawMessage(`{"max_position": 1}`)); err == nil {
		t.Fatal("unknown field must be refused")
	}
	if err := validateParams(p); err != nil {
		t.Fatal(err)
	}
	p.MaxExposureSOL = 0.01
	if err := validateParams(p); err == nil {
		t.Fatal("exposure under position must be refused")
	}
}

func TestWritesNeedBearer(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, authz.Bearer("secret"), nil)
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/trading/policy/versions"}, {"PUT", "/api/trading/policy/mode"}, {"POST", "/api/trading/promote"},
		{"POST", "/api/trading/authorizations/abc/veto"}, {"PUT", "/api/trading/halt"},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without token: %d", c.method, c.path, rec.Code)
		}
		req = httptest.NewRequest(c.method, c.path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer wrong")
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a wrong token: %d", c.method, c.path, rec.Code)
		}
	}
	mux2 := http.NewServeMux()
	RegisterRoutes(mux2, nil, authz.Bearer(""), nil)
	req := httptest.NewRequest("PUT", "/api/trading/halt", strings.NewReader(`{"value":true}`))
	req.Header.Set("Authorization", "Bearer anything")
	rec := httptest.NewRecorder()
	mux2.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no token configured should refuse writes with 503, got %d", rec.Code)
	}
	// A bad body is refused before any database access.
	req = httptest.NewRequest("PUT", "/api/trading/policy/mode", strings.NewReader(`{"mode":"turbo"}`))
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad mode: %d", rec.Code)
	}
}

func TestTradeable(t *testing.T) {
	mint := "So11111111111111111111111111111111111111112"
	if !Tradeable(policy.Subject{Kind: "memecoin", Chain: "solana", Mint: mint}) {
		t.Fatal("solana memecoin should be tradeable")
	}
	for _, s := range []policy.Subject{
		{Kind: "stock", Chain: "", Mint: "AAPL"}, {Kind: "token", Chain: "ethereum", Mint: "0x0000000000000000000000000000000000000000"},
		{Kind: "project", Chain: "solana", Mint: mint}, {Kind: "token", Chain: "solana", Mint: ""},
	} {
		if Tradeable(s) {
			t.Errorf("%+v should not be tradeable", s)
		}
	}
}

func TestResolvedSubject(t *testing.T) {
	mint := "So11111111111111111111111111111111111111112"
	proj := policy.Subject{Kind: "protocol", Name: "Fixture Swap", Mint: "fixture-swap"}
	if Tradeable(*ResolvedSubject(proj, "")) {
		t.Fatal("a protocol with no resolved mint was tradeable")
	}
	got := ResolvedSubject(proj, mint)
	if !Tradeable(*got) || got.Mint != mint || got.Name != "Fixture Swap" {
		t.Fatalf("%+v", got)
	}
	tok := policy.Subject{Kind: "token", Chain: "solana", Mint: mint}
	if got := ResolvedSubject(tok, "OtherMint"); got.Mint != mint {
		t.Fatalf("a token's own mint was replaced: %+v", got)
	}
}
