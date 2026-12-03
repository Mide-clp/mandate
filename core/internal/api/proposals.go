package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// proposalRoutes serves /api/proposals (F10, F23) over the filing station.
type proposalRoutes struct {
	s     *Server
	filer *filing.Filer
}

// UseProposals wires the proposal station: its routes and, when tickEvery
// is positive, a loop that files ready plans and polls filed proposals.
// Filing is on only when live (not replay) and MANDATE_PROPOSE=on, read at
// each use; the proposer is MANDATE_PROPOSER_URL (default
// http://proposer:7070); the RPC URL is read from its key file at each use.
func UseProposals(ctx context.Context, s *Server, live func() bool, tickEvery time.Duration) *filing.Filer {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(filing.ProposerURLEnv)), "/")
	if base == "" {
		base = filing.DefaultProposerURL
	}
	f := &filing.Filer{
		Store:    s.Store,
		Proposer: &proposal.Proposer{BaseURL: base},
		On: func() bool {
			return live() && strings.EqualFold(strings.TrimSpace(os.Getenv(filing.ProposeEnv)), "on")
		},
		Chain: func() (filing.Chain, error) {
			u := keys.Value(keys.SolanaRPC)
			if u == "" {
				return nil, errors.New("no Solana RPC is configured")
			}
			return vault.NewClient(u, nil), nil
		},
		SealKey: s.SealKey,
		PostCheck: func(ctx context.Context, team store.Team) error {
			if s.Runner == nil {
				return errors.New("no check runner")
			}
			_, err := s.Runner.Run(ctx, team, "post_execution")
			return err
		},
		Now: s.Now,
		// Swap fixes route through Jupiter (MANDATE_JUPITER_URL, default lite-api).
		Jupiter: &jupiter.Client{BaseURL: os.Getenv(jupiter.BaseURLEnv)},
	}
	proposalUse(ctx, s, f, tickEvery)
	return f
}

// proposalUse registers the routes over a given filer (tests pass fakes).
func proposalUse(ctx context.Context, s *Server, f *filing.Filer, tickEvery time.Duration) {
	pr := &proposalRoutes{s: s, filer: f}
	s.AddPublic(pr.public)
	if tickEvery > 0 {
		loops.Go(ctx, "proposals", func(ctx context.Context) {
			t := time.NewTicker(tickEvery)
			defer t.Stop()
			for {
				if _, err := f.Tick(ctx); err != nil {
					log.Printf("proposals: %v", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		})
	}
}

func (pr *proposalRoutes) public(mux *http.ServeMux) {
	s := pr.s
	mux.HandleFunc("GET /api/proposals", s.read(pr.list))
	mux.HandleFunc("GET /api/proposals/{id}", s.read(pr.get))
	mux.HandleFunc("POST /api/proposals/{id}/recheck", s.write(pr.recheck))
	mux.HandleFunc("POST /api/proposals/{id}/cancel", s.write(pr.cancel))
}

var proposalStamps = map[string]string{
	"drafted": "drafted", "guard_failed": "not_filed", "held": "held", "not_filed": "not_filed", "filed": "proposed",
	"approved": "approved", "rejected": "rejected", "executed": "executed", "cancelled": "cancelled", "expired": "expired", "failed": "failed",
}

func proposalSentence(p store.ProposalRow, threshold int) string {
	idx := ""
	if p.TransactionIndex != nil {
		idx = fmt.Sprintf(" as transaction %d", *p.TransactionIndex)
	}
	reason := ""
	if p.NotFiledReason != nil {
		reason = " " + *p.NotFiledReason
	}
	switch p.Status {
	case "drafted":
		return "Passed its checks; being filed in Squads."
	case "guard_failed":
		return "Refused by a check before filing; nothing was sent." + reason
	case "not_filed":
		return "Not filed." + reason
	case "held":
		return "Held before filing." + reason
	case "filed":
		return fmt.Sprintf("Filed in Squads%s; %d of %d approvals.", idx, p.Approvals, threshold)
	case "approved":
		return fmt.Sprintf("Approved by %d of %d signers; waits to be executed.", p.Approvals, threshold)
	case "executed":
		return "Executed by the signers."
	case "rejected":
		return "Rejected by the signers in Squads."
	case "cancelled":
		return "Cancelled; Mandate no longer tracks it."
	case "expired":
		return "Expired without enough approvals."
	case "failed":
		return "Passed its checks but could not be filed." + reason
	}
	return ""
}

func proposalRow(p store.ProposalRow, threshold int) map[string]any {
	return map[string]any{"id": p.ID, "run_id": p.RunID, "title": p.Title, "status": p.Status, "stamp": proposalStamps[p.Status],
		"approvals": p.Approvals, "threshold": threshold, "created_at": p.CreatedAt, "expires_at": p.ExpiresAt,
		"sentence": proposalSentence(p, threshold)}
}

func proposalThreshold(r *http.Request, s *Server, teamID int64) int {
	t, err := s.Store.TreasuryOf(r.Context(), teamID)
	if err != nil {
		return 0
	}
	return t.Threshold
}

func (pr *proposalRoutes) list(w http.ResponseWriter, r *http.Request, c Ctx) {
	status := r.URL.Query().Get("status")
	if status != "" {
		if _, ok := proposalStamps[status]; !ok {
			problem(w, http.StatusBadRequest, "bad_status", "There is no such proposal status.")
			return
		}
	}
	ps, err := pr.s.Store.Proposals(r.Context(), c.Team.ID, status)
	if err != nil {
		internalError(w, err)
		return
	}
	th := proposalThreshold(r, pr.s, c.Team.ID)
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, proposalRow(p, th))
	}
	if err := withFixes(r.Context(), pr.s.Store, c.Team.ID, ps, out); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func proposalID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return 0, false
	}
	return id, true
}

func (pr *proposalRoutes) get(w http.ResponseWriter, r *http.Request, c Ctx) {
	id, ok := proposalID(w, r)
	if !ok {
		return
	}
	out, err := pr.detail(r, c, id)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (pr *proposalRoutes) recheck(w http.ResponseWriter, r *http.Request, c Ctx) {
	pr.act(w, r, c, func(id int64) error {
		_, err := pr.filer.Recheck(r.Context(), c.Team.ID, id)
		return err
	})
}

func (pr *proposalRoutes) cancel(w http.ResponseWriter, r *http.Request, c Ctx) {
	pr.act(w, r, c, func(id int64) error {
		_, err := pr.filer.Cancel(r.Context(), c.Team.ID, id, by(c))
		return err
	})
}

func (pr *proposalRoutes) act(w http.ResponseWriter, r *http.Request, c Ctx, do func(id int64) error) {
	id, ok := proposalID(w, r)
	if !ok {
		return
	}
	if _, err := pr.s.Store.Proposal(r.Context(), c.Team.ID, id); err != nil {
		internalError(w, err)
		return
	}
	if err := do(id); err != nil {
		if errors.Is(err, filing.ErrNotOpen) {
			problem(w, http.StatusConflict, "not_open", "This proposal is closed, so there is nothing to do with it.")
			return
		}
		problem(w, http.StatusBadGateway, "not_reached", "The proposal's state could not be read just now. Try again in a minute.")
		return
	}
	out, err := pr.detail(r, c, id)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

var proposalSteps = []struct{ step, label string }{
	{"inner_inspection", "What the vault would do"},
	{"simulation", "Simulation"},
	{"price_check", "Price"},
	{"outer_inspection", "What the agent signs"},
}

var proposalEventWords = map[string]string{
	"not_filed": "Not filed.", "guard_failed": "A check refused it; nothing was sent.", "checked": "All four checks passed.",
	"failed": "It could not be filed.", "filed": "The agent filed it in Squads.", "approved": "The signers approved it.",
	"executed": "The signers executed it.", "rejected": "The signers rejected it.", "cancelled": "Cancelled; Mandate stopped tracking it.",
	"expired": "It expired.", "checked_again": "The policy was checked again.", "check_failed": "The check after execution did not run.",
}

func (pr *proposalRoutes) detail(r *http.Request, c Ctx, id int64) (map[string]any, error) {
	ctx := r.Context()
	st := pr.s.Store
	p, err := st.Proposal(ctx, c.Team.ID, id)
	if err != nil {
		return nil, err
	}
	tr, err := st.TreasuryOf(ctx, c.Team.ID)
	if err != nil {
		return nil, err
	}
	out := proposalRow(p, tr.Threshold)
	out["reason"], out["if_ignored"], out["not_filed_reason"] = p.Reason, p.IfIgnored, p.NotFiledReason
	if out["fix"], err = fixOf(ctx, st, c.Team.ID, id); err != nil {
		return nil, err
	}

	// Facts: the evidence and every check's.
	results, err := st.GuardResults(ctx, c.Team.ID, id)
	if err != nil {
		return nil, err
	}
	ids := append([]int64{}, p.Evidence...)
	for _, g := range results {
		ids = append(ids, g.FactIDs...)
	}
	refs, err := st.FactRefs(ctx, c.Team.ID, ids)
	if err != nil {
		return nil, err
	}
	evidence := []store.FactRef{}
	for _, fid := range p.Evidence {
		if f, ok := refs[fid]; ok {
			evidence = append(evidence, f)
		}
	}
	out["evidence"], out["facts"] = evidence, refs

	var lifecycle, plan any
	if p.BreachID != nil {
		if b, err := st.Breach(ctx, c.Team.ID, *p.BreachID); err == nil {
			if line, err := st.LineByID(ctx, c.Team.ID, b.LineID); err == nil {
				lc := lifecycleOf(line, store.OpenBreachRow{BreachID: b.ID, RunID: p.RunID, ProposalID: &p.ID, Station: b.Station})
				lc["exit"] = b.Exit
				lifecycle = lc
			}
		}
	}
	if p.PlanID != nil {
		if pl, err := st.Plan(ctx, c.Team.ID, *p.PlanID); err == nil {
			plan = pl
		}
	}
	out["lifecycle"], out["plan"] = lifecycle, plan

	out["terms"] = []map[string]any{
		{"n": 1, "heading": "What the vault does", "text": p.Title, "fact_ids": []int64{}},
		{"n": 2, "heading": "Why", "text": p.Reason, "fact_ids": p.Evidence},
		{"n": 3, "heading": "If nobody acts", "text": p.IfIgnored, "fact_ids": []int64{}},
		{"n": 4, "heading": "Expiry", "text": "Mandate stops waiting for votes on " + p.ExpiresAt.UTC().Format("Monday 2 January 2006 at 15:04 UTC") + ".",
			"fact_ids": []int64{}},
	}

	byStep := map[string]store.GuardResultRow{}
	for _, g := range results {
		byStep[g.Step] = g // the latest of each step
	}
	checks := make([]map[string]any, 0, 4)
	for i, s := range proposalSteps {
		row := map[string]any{"step": s.step, "n": i + 1, "label": s.label, "ok": nil, "reason": nil,
			"sentence": "Not run.", "detail": map[string]any{}, "fact_ids": []int64{}, "at": nil}
		if g, ok := byStep[s.step]; ok {
			row["ok"], row["reason"], row["sentence"], row["detail"], row["fact_ids"], row["at"] = g.OK, g.Reason, g.Sentence, g.Detail, g.FactIDs, g.At
		}
		checks = append(checks, row)
	}
	out["checks"] = checks

	var squadsURL, explorerURL *string
	if !c.Team.IsDemo && tr.Multisig != "" {
		u := "https://app.squads.so/squads/" + tr.Multisig + "/transactions"
		squadsURL = &u
		if p.Signature != nil {
			e := "https://explorer.solana.com/tx/" + *p.Signature
			explorerURL = &e
		}
	}
	out["squads"] = map[string]any{"multisig": tr.Multisig, "transaction_index": p.TransactionIndex, "transaction": p.SquadsTransaction,
		"proposal": p.SquadsProposal, "signature": p.Signature, "executed_signature": p.ExecutedSignature,
		"squads_url": squadsURL, "explorer_url": explorerURL}
	if len(p.Outcome) > 0 {
		out["outcome"] = p.Outcome
	} else {
		out["outcome"] = nil
	}

	evs, err := st.ProposalEvents(ctx, c.Team.ID, id)
	if err != nil {
		return nil, err
	}
	events := make([]map[string]any, 0, len(evs))
	for _, e := range evs {
		events = append(events, map[string]any{"kind": e.Kind, "actor": e.Actor, "detail": e.Detail, "at": e.At,
			"sentence": proposalEventWords[e.Kind]})
	}
	out["events"] = events
	out["signature"] = proposalSignature(p, tr.Threshold)
	return out, nil
}

func proposalSignature(p store.ProposalRow, threshold int) string {
	switch p.Status {
	case "filed", "approved":
		return fmt.Sprintf("Proposal %d was filed by the agent, which may only propose. It needs %d signers to approve it in Squads.", p.ID, threshold)
	case "executed":
		return fmt.Sprintf("Proposal %d was filed by the agent and executed by the multisig's signers.", p.ID)
	case "not_filed", "guard_failed", "failed", "held":
		return fmt.Sprintf("Proposal %d was written by the agent and not filed; nothing was sent to Squads.", p.ID)
	}
	return fmt.Sprintf("Proposal %d was written by the agent.", p.ID)
}
