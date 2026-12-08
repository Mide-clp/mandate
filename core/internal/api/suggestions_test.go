package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

// A team whose Squads reads 1 of 3 gets a threshold suggestion; its member
// reads it at /api/t/{team}/suggestions (what, why, the values, the steps,
// the Squads link, its state) and dismisses another; anyone else is
// refused; the operator's admin token reads but never dismisses; once
// Solana reads 2 of 3, the suggestion is done.
func TestSuggestionsForAMember(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	members := `[{"key":"` + walletA + `","permissions":["initiate","vote","execute"]},{"key":"S2","permissions":["vote"]},{"key":"S3","permissions":["vote"]}]`
	if _, err := f.pool.Exec(ctx, `update mandate.treasury set threshold = 1, members = $2::jsonb, status = 'ok', read_at = now() where team_id = $1`,
		f.teamA.ID, members); err != nil {
		t.Fatal(err)
	}
	g := &suggest.Suggester{Store: f.s}
	lookedAtSigners(t, f.s, f.teamA.ID, "1 of 3", "propose", "One signer alone can move all of the money.", nil)
	id, err := g.Threshold(ctx, f.teamA.ID)
	if err != nil || id == 0 {
		t.Fatalf("threshold suggestion: %d %v", id, err)
	}
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.s.InsertSuggestion(ctx, f.teamA.ID, store.SuggestionIn{TreasuryID: tr.ID, Kind: "sell", Title: "Sell 16 SOL from Vault 1 for about 2,280 USDC",
		Reason: "r", Card: suggest.Card{Reading: "Read from Solana."}})
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("/api/t/%d/suggestions", f.teamA.ID)
	a := f.session(walletA)

	adminTok := strings.Repeat("a", AdminTokenMin)
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: f.s, Guard: guard, AdminToken: func() string { return adminTok },
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	UseSuggestions(ctx, srv, nil, 0)
	h := srv.Handler()
	call := func(method, path string, c *http.Cookie, token string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		if c != nil {
			req.AddCookie(c)
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	list := func(c *http.Cookie, token string) (int, []map[string]any) {
		code, b := call("GET", base, c, token)
		var rows []map[string]any
		_ = json.Unmarshal(b, &rows)
		return code, rows
	}
	code, rows := list(a, "")
	if code != 200 || len(rows) != 2 {
		t.Fatalf("member list: %d %v", code, rows)
	}
	var th map[string]any
	for _, r := range rows {
		if r["kind"] == "threshold" {
			th = r
		}
	}
	why, _ := th["why"].(map[string]any)
	if th == nil || th["state"] != "open" || th["title"] != "Raise the threshold to 2 of 3" || th["squads_url"] != suggest.SquadsURL(tr.Multisig) ||
		len(th["values"].([]any)) == 0 || len(th["steps"].([]any)) == 0 || why == nil || !strings.Contains(why["reading"].(string), "1 of 3") ||
		th["line"] != suggest.Line || why["now"] != "1 of 3" || why["target"] != "2 of 3" {
		t.Fatalf("threshold card: %v", th)
	}
	if code, _ := call("GET", base, f.session(walletB), ""); code != http.StatusNotFound {
		t.Fatalf("another team's member: %d", code)
	}
	if code, _ := call("GET", base, nil, ""); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
	// the operator's own read, with the admin token; never a change
	if code, rows := list(nil, adminTok); code != 200 || len(rows) != 2 {
		t.Fatalf("operator read: %d %v", code, rows)
	}
	if code, _ := list(nil, strings.Repeat("x", AdminTokenMin)); code != http.StatusUnauthorized {
		t.Fatalf("a wrong token: %d", code)
	}
	if code, _ := call("POST", fmt.Sprintf("%s/%d/dismiss", base, other), nil, adminTok); code == 200 {
		t.Fatal("the admin token dismissed a suggestion")
	}
	// a member dismisses one
	one := func(method, path string) (int, map[string]any) {
		code, b := call(method, path, a, "")
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return code, out
	}
	if code, out := one("POST", fmt.Sprintf("%s/%d/dismiss", base, other)); code != 200 || out["state"] != "dismissed" {
		t.Fatalf("dismiss: %d %v", code, out)
	}
	if code, _ := one("POST", fmt.Sprintf("%s/%d/dismiss", base, other)); code != http.StatusConflict {
		t.Fatalf("dismiss twice: %d", code)
	}
	// Solana now reads 2 of 3: done
	if _, err := f.pool.Exec(ctx, `update mandate.treasury set threshold = 2 where team_id = $1`, f.teamA.ID); err != nil {
		t.Fatal(err)
	}
	if err := g.Settle(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if code, out := one("GET", fmt.Sprintf("%s/%d", base, id)); code != 200 || out["state"] != "done" ||
		!strings.HasPrefix(out["state_words"].(string), "Done: Solana shows the change") {
		t.Fatalf("after 2 of 3: %d %v", code, out)
	}
}
