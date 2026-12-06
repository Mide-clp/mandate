package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/store"
)

func TestSquadsProposals(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := f.s.InsertProposal(ctx, f.teamA.ID, store.ProposalIn{TreasuryID: tr.ID, Status: "filed",
		Title: "Sell part of the largest token", Reason: "A test proposal.", Evidence: []int64{1}, ExpiresAt: time.Now().Add(72 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	amt, min := 41000.0, 10870.0
	if err := f.s.SetProposalFix(ctx, f.teamA.ID, waiting, store.ProposalFix{Kind: "swap", SellMint: "MintOrbt", SellSymbol: "ORBT", SellAmount: &amt,
		BuyMint: "MintUsdc", BuySymbol: "USDC", MinReceived: &min}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.InsertProposal(ctx, f.teamA.ID, store.ProposalIn{TreasuryID: tr.ID, Status: "not_filed", NotFiledReason: filing.FilingOff,
		Title: "Move tokens to the trading account", Reason: "A test proposal.", Evidence: []int64{1}, ExpiresAt: time.Now().Add(72 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: f.s, Guard: auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	h := srv.Handler()
	get := func(path string, c *http.Cookie) (int, map[string]any) {
		req := httptest.NewRequest("GET", path, strings.NewReader(""))
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	a, b := f.session(walletA), f.session(walletB)
	base := "/api/squads/" + f.teamA.Multisig

	// proposals: members only
	if code, _ := get(base+"/proposals", nil); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
	if code, _ := get(base+"/proposals", b); code != http.StatusNotFound {
		t.Fatalf("other team: %d", code)
	}
	code, out := get(base+"/proposals", a)
	if code != 200 || out["sentence"] != "One proposal is waiting for your signers." || out["waiting"] != float64(1) || out["stopped"] != float64(1) || out["proposed"] != float64(1) {
		t.Fatalf("proposals: %d %v", code, out)
	}
	rows := out["proposals"].([]any)
	r0, r1 := rows[0].(map[string]any), rows[1].(map[string]any)
	if r0["state"] != "waiting" || r0["what"] != "Sell 41,000 ORBT for at least 10,870 USDC" || r0["number"] != float64(waiting) {
		t.Fatalf("waiting row: %v", r0)
	}
	if r1["state"] != "stopped" || r1["what"] != "Nothing proposed" || r1["signatures"] != nil || r1["state_words"] != "Stopped before proposing" {
		t.Fatalf("stopped row: %v", r1)
	}
}
