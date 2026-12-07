package api

import (
	"context"
	"encoding/json"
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
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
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

// The list says why each proposal was made and when it ended, and carries
// the times Mandate looked at a broken rule and proposed nothing; with a
// status filter those rows are left out.
func TestProposalsWhyAndNothing(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tr, err := f.s.TreasuryOf(ctx, f.teamA.ID)
	if err != nil {
		t.Fatal(err)
	}
	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := f.pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return id
	}
	pol := one(`insert into mandate.policy (team_id, treasury_id, version, status) values ($1, $2, 99, 'retired') returning id`, f.teamA.ID, tr.ID)
	line := one(`insert into mandate.policy_line (team_id, policy_id, line_id, metric, op, threshold, unit, number, severity, sentence)
		values ($1, $2, 'why1', 'concentration', 'lte', 0.3, 'share', 4, 'act', 'No coin above 30% of the treasury.') returning id`, f.teamA.ID, pol)
	breach := one(`insert into mandate.breach (team_id, treasury_id, policy_line_id) values ($1, $2, $3) returning id`, f.teamA.ID, tr.ID, line)
	run := one(`insert into mandate.run (team_id, treasury_id, policy_line_id, breach_id, status, finished_at)
		values ($1, $2, $3, $4, 'done', now() - interval '1 hour') returning id`, f.teamA.ID, tr.ID, line, breach)
	id, err := f.s.InsertProposal(ctx, f.teamA.ID, store.ProposalIn{TreasuryID: tr.ID, BreachID: &breach, Status: "not_filed", NotFiledReason: filing.FilingOff,
		Title: "Sell some", Reason: "A test proposal.", Evidence: []int64{1}, ExpiresAt: time.Now().Add(72 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: f.s, Guard: auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }}
	proposalUse(ctx, srv, &filing.Filer{Store: f.s}, 0)
	h := srv.Handler()
	cookie := f.session(walletA)
	list := func(path string) []map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out []map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return out
	}
	rows := list("/api/proposals")
	if len(rows) != 2 {
		t.Fatalf("rows: %v", rows)
	}
	// newest first: the proposal, then the earlier time nothing was proposed
	p, n := rows[0], rows[1]
	why, _ := p["why"].(map[string]any)
	if p["id"] != float64(id) || why["kind"] != "rule" || why["rule_number"] != float64(4) || why["line"] != "No coin above 30% of the treasury." || p["ended_at"] == nil {
		t.Fatalf("the proposal: %v", p)
	}
	nwhy, _ := n["why"].(map[string]any)
	if n["id"] != nil || n["run_id"] != float64(run) || n["stamp"] != "nothing" || n["status"] != "nothing" || nwhy["rule_number"] != float64(4) || n["sentence"] == "" {
		t.Fatalf("the nothing row: %v", n)
	}
	if rows := list("/api/proposals?status=not_filed"); len(rows) != 1 || rows[0]["id"] != float64(id) {
		t.Fatalf("filtered: %v", rows)
	}
}
