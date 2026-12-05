package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/store"
)

// The proposal's "fix" object: the swap's figures, the price check and the
// ladder's rung, on the detail and on the list; null for a proposal with
// no fix stored.
func TestProposalFix(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(title string) int64 {
		id, err := f.s.InsertProposal(ctx, f.teamA.ID, store.ProposalIn{TreasuryID: tr.ID, Status: "not_filed", NotFiledReason: filing.FilingOff,
			Title: title, Reason: "A test proposal.", Evidence: []int64{1}, ExpiresAt: time.Now().Add(72 * time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	swapID, oldID := insert("Sell 3,790,000 ORBT for at least 153,960 USDC"), insert("An older proposal")
	sell, min, exp := 3_790_000.0, 153_960.0, 155_100.0
	if err := f.s.SetProposalFix(ctx, f.teamA.ID, swapID, store.ProposalFix{Kind: "swap", SellMint: "Tok1111111111111111111111111111111111111111",
		SellSymbol: "ORBT", SellAmount: &sell, BuyMint: filing.USDC.String(), BuySymbol: "USDC", MinReceived: &min, ExpectedOut: &exp,
		Rung: filing.RungMaxAccounts30, RungReason: "A swap through 2 pools fits: the fix is 1,067 bytes of 1,232.",
		Ladder: json.RawMessage(`[{"rung":"max_accounts_40","used":false,"why":"too big","bytes":1290},{"rung":"max_accounts_30","used":true,"why":"fits","bytes":1067}]`),
		Price:  json.RawMessage(`{"ok":true,"sentence":"The swap promises at least 153,960 USDC.","figures":{"shortfall_pct":0.92,"max_gap_pct":1.5}}`),
		Route:  json.RawMessage(`{"hops":2,"amms":["Orca","Raydium"]}`)}); err != nil {
		t.Fatal(err)
	}
	// Another team cannot write a fix on this team's proposal.
	if err := f.s.SetProposalFix(ctx, f.teamB.ID, oldID, store.ProposalFix{Kind: "swap"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ProposalFixOf(ctx, f.teamA.ID, oldID); err != store.ErrNotFound {
		t.Fatalf("a fix was written across teams: %v", err)
	}

	srv := &Server{Store: f.s, Guard: auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "replay"} }}
	proposalUse(ctx, srv, &filing.Filer{Store: f.s}, 0)
	h := srv.Handler()
	cookie := f.session(walletA)
	get := func(path string, out any) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	type fix struct {
		Kind        string   `json:"kind"`
		SellSymbol  string   `json:"sell_symbol"`
		SellAmount  float64  `json:"sell_amount"`
		BuySymbol   string   `json:"buy_symbol"`
		MinReceived *float64 `json:"min_received"`
		ExpectedOut float64  `json:"expected_out"`
		Sentence    string   `json:"sentence"`
		PriceCheck  struct {
			OK      bool               `json:"ok"`
			Figures map[string]float64 `json:"figures"`
		} `json:"price_check"`
		Ladder struct {
			Rung   string `json:"rung"`
			Reason string `json:"reason"`
			Steps  []struct {
				Rung string `json:"rung"`
				Used bool   `json:"used"`
			} `json:"steps"`
		} `json:"ladder"`
		Route struct {
			Hops int `json:"hops"`
		} `json:"route"`
	}
	var detail struct {
		Fix *fix `json:"fix"`
	}
	get(fmt.Sprintf("/api/proposals/%d", swapID), &detail)
	x := detail.Fix
	if x == nil || x.Kind != "swap" || x.SellSymbol != "ORBT" || x.SellAmount != sell || x.BuySymbol != "USDC" || x.MinReceived == nil ||
		*x.MinReceived != min || x.ExpectedOut != exp || x.Sentence != "Sell 3,790,000 ORBT for at least 153,960 USDC." ||
		!x.PriceCheck.OK || x.PriceCheck.Figures["shortfall_pct"] != 0.92 || x.Ladder.Rung != filing.RungMaxAccounts30 ||
		len(x.Ladder.Steps) != 2 || !x.Ladder.Steps[1].Used || x.Route.Hops != 2 {
		t.Fatalf("fix %+v", x)
	}
	var old struct {
		Fix *fix `json:"fix"`
	}
	get(fmt.Sprintf("/api/proposals/%d", oldID), &old)
	if old.Fix != nil {
		t.Fatalf("old proposal fix %+v", old.Fix)
	}
	var list []struct {
		ID  int64 `json:"id"`
		Fix *fix  `json:"fix"`
	}
	get("/api/proposals", &list)
	seen := 0
	for _, p := range list {
		switch p.ID {
		case swapID:
			if p.Fix == nil || p.Fix.Kind != "swap" || *p.Fix.MinReceived != min {
				t.Fatalf("list fix %+v", p.Fix)
			}
			seen++
		case oldID:
			if p.Fix != nil {
				t.Fatalf("list old fix %+v", p.Fix)
			}
			seen++
		}
	}
	if seen != 2 {
		t.Fatalf("listed %d of 2", seen)
	}
}
