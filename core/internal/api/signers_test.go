package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/review"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

// lookedAtSigners stores a finished closer look that answered on the
// signers for the threshold read as from ("1 of 3").
func lookedAtSigners(t *testing.T, s *store.Store, teamID int64, from, decision, why string, factIDs []int64) int64 {
	t.Helper()
	ctx := context.Background()
	d := review.Digest{Team: &review.Team{From: from, BelowStandard: true, Members: []string{}}}
	d.Hash = review.Hash(d)
	id, err := s.QueueReview(ctx, teamID, "manual", nil, "done", "normal", d, d.Hash, "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetReviewSigners(ctx, teamID, id, review.SignersAnswer{Decision: decision, Why: why, FactIDs: factIDs}); err != nil {
		t.Fatal(err)
	}
	return id
}

// A threshold suggestion comes only from the closer look's propose for
// the same reading, and carries its reasons with sources and date; a
// decline suggests nothing, withdraws a suggestion written from the rule
// alone, and shows on Rules as "suggests no change".
func TestSignersFollowTheCloserLook(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	members := `[{"key":"` + walletA + `","permissions":["initiate","vote","execute"]},{"key":"S2","permissions":["vote"]},{"key":"S3","permissions":["vote"]}]`
	if _, err := f.pool.Exec(ctx, `update mandate.treasury set threshold = 1, members = $2::jsonb, status = 'ok', read_at = now() where team_id = $1`,
		f.teamA.ID, members); err != nil {
		t.Fatal(err)
	}
	g := &suggest.Suggester{Store: f.s}
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: f.s, Guard: guard, Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	UseSuggestions(ctx, srv, nil, 0)
	h := srv.Handler()
	a := f.session(walletA)
	get := func(path string, out any) int {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(a)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		_ = json.Unmarshal(rec.Body.Bytes(), out)
		return rec.Code
	}
	one := func(path string) (int, map[string]any) {
		var m map[string]any
		return get(path, &m), m
	}
	many := func(path string) (int, []map[string]any) {
		var m []map[string]any
		return get(path, &m), m
	}

	// no closer look yet: nothing
	if id, err := g.Threshold(ctx, f.teamA.ID); err != nil || id != 0 {
		t.Fatalf("before any look: %d %v", id, err)
	}
	// a look that proposed for another reading: nothing
	lookedAtSigners(t, f.s, f.teamA.ID, "1 of 2", "propose", "Old reading.", nil)
	if id, err := g.Threshold(ctx, f.teamA.ID); err != nil || id != 0 {
		t.Fatalf("other reading: %d %v", id, err)
	}

	// a suggestion written from the rule alone, before this change
	tr, _ := f.s.TreasuryOf(ctx, f.teamA.ID)
	_, card, _ := suggest.ThresholdCard(tr)
	old, err := f.s.InsertSuggestion(ctx, f.teamA.ID, store.SuggestionIn{TreasuryID: tr.ID, Kind: "threshold", Title: "Raise the threshold to 2 of 3", Reason: "r", Card: card})
	if err != nil {
		t.Fatal(err)
	}
	// decline: withdrawn, nothing new, and Rules says why
	lookedAtSigners(t, f.s, f.teamA.ID, "1 of 3", "decline", "The team signs almost every day, so one more approval would slow it more than it protects.", nil)
	if err := g.FollowSigners(ctx, f.teamA.ID); err != nil {
		t.Fatal(err)
	}
	if x, _ := f.s.Suggestion(ctx, f.teamA.ID, old); x.Status != "dismissed" {
		t.Fatalf("rule-only suggestion still %s", x.Status)
	}
	code, out := one(fmt.Sprintf("/api/t/%d/suggestions/%d", f.teamA.ID, old))
	if code != 200 || !strings.Contains(out["state_words"].(string), "Mandate looked into it and suggests no change") {
		t.Fatalf("withdrawn words: %d %v", code, out)
	}
	code, list := many(fmt.Sprintf("/api/t/%d/looked-into", f.teamA.ID))
	if code != 200 || len(list) != 1 || list[0]["kind"] != "signers" ||
		list[0]["sentence"] != "Mandate looked into it and suggests no change: The team signs almost every day, so one more approval would slow it more than it protects." {
		t.Fatalf("looked into: %d %v", code, list)
	}

	// propose: the card carries the look's reasons, figures written out
	v := 3.0
	fid, err := f.s.AddChain(ctx, store.Scope{TeamID: f.teamA.ID}, store.ChainFact{Name: "signers", Label: "Members who can approve", Subject: "x", Unit: "count", Value: &v, At: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	lookedAtSigners(t, f.s, f.teamA.ID, "1 of 3", "propose", fmt.Sprintf("Any one of the {fact:%d} members can move all of the money alone.", fid), []int64{fid})
	if err := g.FollowSigners(ctx, f.teamA.ID); err != nil {
		t.Fatal(err)
	}
	gs, _ := f.s.Suggestions(ctx, f.teamA.ID)
	var id int64
	for _, x := range gs {
		if x.Kind == "threshold" && x.Status == "open" {
			id = x.ID
		}
	}
	if id == 0 {
		t.Fatal("no threshold suggestion after propose")
	}
	code, out = one(fmt.Sprintf("/api/t/%d/suggestions/%d", f.teamA.ID, id))
	inv, _ := out["why"].(map[string]any)["investigation"].(map[string]any)
	if code != 200 || inv == nil || inv["heading"] != "Why Mandate suggests this" || inv["text"] != "Any one of the 3 members can move all of the money alone." {
		t.Fatalf("card: %d %v", code, out["why"])
	}
	srcs := inv["sources"].([]any)
	if len(srcs) != 1 || srcs[0].(map[string]any)["name"] != "Solana" || inv["at_words"] == "" {
		t.Fatalf("sources: %v", inv)
	}
	if code, list := many(fmt.Sprintf("/api/t/%d/looked-into", f.teamA.ID)); code != 200 || len(list) != 0 {
		t.Fatalf("looked into after propose: %d %v", code, list)
	}
}
