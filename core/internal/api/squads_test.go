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

	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

func TestSquadsSuggestions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	tr.Vault = "VauLtAAAA"
	line := store.Line{Number: 1, Metric: "largest_position_share", Op: "lte", Threshold: 0.4, Unit: "share",
		Sentence: "No token is more than 40% of the treasury."}
	v := 0.62
	at := time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)
	line.LastValue, line.LastCheckedAt = &v, &at
	after := 0.38
	title, card := suggest.SellCard(store.PlanRow{SellMint: "MintOrbt", SellSymbol: "ORBT", SellAmount: 41000.5, ExpectedOut: 10925, ReadingAfter: &after, RestoresLine: true}, tr, line)
	if title != "Sell 41,000 ORBT from Vault 1 for about 10,925 USDC" || card.Values[1].Copy != "41000" || card.After != "Selling 41,000 ORBT brings it to about 38%, within your limit." {
		t.Fatalf("title: %q", title)
	}
	if card.Now != "62%" || card.Target != "about 38%" {
		t.Fatalf("short figures: %q → %q", card.Now, card.Target)
	}
	if card.Reading != "Read on 7 Dec 13:00 UTC from Solana and CoinGecko: 62%. The rule allows at most 40%." {
		t.Fatalf("reading: %q", card.Reading)
	}
	sell, err := f.s.InsertSuggestion(ctx, f.teamA.ID, store.SuggestionIn{TreasuryID: tr.ID, Kind: "sell", Title: title, Reason: card.Reading,
		Evidence: []int64{}, Card: card})
	if err != nil {
		t.Fatal(err)
	}

	srv := &Server{Store: f.s, Guard: auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	g := UseSuggestions(ctx, srv, nil, 0)
	h := srv.Handler()
	call := func(method, path string, c *http.Cookie) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(""))
		if c != nil {
			req.AddCookie(c)
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	a, b := f.session(walletA), f.session(walletB)
	base := "/api/squads/" + f.teamA.Multisig

	// members only
	if code, _ := call("GET", base+"/suggestions", nil); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
	if code, _ := call("GET", base+"/suggestions", b); code != http.StatusNotFound {
		t.Fatalf("other team: %d", code)
	}
	code, out := call("GET", base+"/suggestions", a)
	if code != 200 || out["sentence"] != "Mandate suggests one change." || out["open"] != float64(1) || out["line"] != suggest.Line {
		t.Fatalf("suggestions: %d %v", code, out)
	}
	r0 := out["suggestions"].([]any)[0].(map[string]any)
	vals := r0["values"].([]any)
	last := vals[len(vals)-2].(map[string]any)
	if r0["state"] != "open" || r0["squads_url"] != "https://app.squads.so/squads/"+f.teamA.Multisig+"/home" ||
		last["label"] != "Accept at least" || last["copy"] != "10870" || len(r0["steps"].([]any)) != 4 {
		t.Fatalf("row: %v", r0)
	}

	// the threshold: one member of two is enough today
	tr.Status, tr.Threshold = "ok", 1
	tr.Members = json.RawMessage(`[{"address":"a","permissions":["vote"]},{"address":"b","permissions":["vote"]}]`)
	if tt, c, ok := suggest.ThresholdCard(tr); !ok || tt != "Add a signer, then raise the threshold to 2 of 3" || c.From != "1 of 2" || len(c.Values) != 2 || len(c.Steps) != 6 || strings.Contains(strings.Join(c.Steps, " "), "execute") || !strings.Contains(c.Reading, "never lets one signer move money alone") {
		t.Fatalf("threshold: %v %q %v", ok, tt, c)
	}
	tr.Threshold = 2
	if _, _, ok := suggest.ThresholdCard(tr); ok {
		t.Fatal("2 of 2 needs no threshold suggestion")
	}

	// a member dismisses it; a second time is a conflict; another team's member cannot
	q := "/api/suggestions/" + itoa(int(sell)) + "/dismiss?team=" + itoa(int(f.teamA.ID))
	if code, _ := call("POST", q, b); code == 200 {
		t.Fatalf("other team dismissed: %d", code)
	}
	code, out = call("POST", q, a)
	if code != 200 || out["state"] != "dismissed" || !strings.HasPrefix(out["state_words"].(string), "Dismissed by ") {
		t.Fatalf("dismiss: %d %v", code, out)
	}
	if code, _ := call("POST", q, a); code != http.StatusConflict {
		t.Fatalf("again: %d", code)
	}

	// a stored threshold suggestion is done once Solana shows the new threshold
	setTh := func(n int) {
		if _, err := f.pool.Exec(ctx, `update mandate.treasury set threshold = $2, status = 'ok',
			members = '[{"address":"a","permissions":["vote"]},{"address":"b","permissions":["vote"]},{"address":"c","permissions":["vote"]}]'
			where team_id = $1`, f.teamA.ID, n); err != nil {
			t.Fatal(err)
		}
	}
	setTh(1)
	lookedAtSigners(t, f.s, f.teamA.ID, "1 of 3", "propose", "One signer alone can move all of the money.", nil)
	th, err := g.Threshold(ctx, f.teamA.ID)
	if err != nil || th == 0 {
		t.Fatalf("threshold suggestion: %d %v", th, err)
	}
	if again, err := g.Threshold(ctx, f.teamA.ID); err != nil || again != 0 {
		t.Fatalf("a second one: %d %v", again, err)
	}
	if err := g.Settle(ctx, f.teamA.ID); err != nil {
		t.Fatal(err)
	}
	if x, _ := f.s.Suggestion(ctx, f.teamA.ID, th); x.Status != "open" || x.Title != "Raise the threshold to 2 of 3" {
		t.Fatalf("still 1 of 3: %+v", x)
	}
	setTh(2)
	if err := g.Settle(ctx, f.teamA.ID); err != nil {
		t.Fatal(err)
	}
	if x, _ := f.s.Suggestion(ctx, f.teamA.ID, th); x.Status != "done" || x.EndedAt == nil {
		t.Fatalf("after 2 of 3: %+v", x)
	}
}
