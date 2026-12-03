package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/store"
)

func TestProposalsTeamScoped(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	id, err := f.s.InsertProposal(ctx, f.teamA.ID, store.ProposalIn{TreasuryID: tr.ID, Status: "not_filed", NotFiledReason: filing.FilingOff,
		Title: "Move tokens to the trading account", Reason: "A test proposal.", Evidence: []int64{1}, ExpiresAt: time.Now().Add(72 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: f.s, Guard: auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "replay"} }}
	proposalUse(ctx, srv, &filing.Filer{Store: f.s}, 0)
	h := srv.Handler()
	call := func(method, path string, c *http.Cookie) int {
		req := httptest.NewRequest(method, path, strings.NewReader(""))
		req.AddCookie(c)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	a, b := f.session(walletA), f.session(walletB)
	path := fmt.Sprintf("/api/proposals/%d", id)
	if code := call("GET", path, a); code != http.StatusOK {
		t.Fatalf("own proposal: %d", code)
	}
	for _, m := range []struct{ method, path string }{{"GET", path}, {"POST", path + "/cancel"}, {"POST", path + "/recheck"}} {
		if code := call(m.method, m.path, b); code != http.StatusNotFound {
			t.Fatalf("%s %s by another team: %d, want 404", m.method, m.path, code)
		}
	}
	// A closed proposal cannot be cancelled.
	if code := call("POST", path+"/cancel", a); code != http.StatusConflict {
		t.Fatalf("cancel a not-filed proposal: %d", code)
	}
}
