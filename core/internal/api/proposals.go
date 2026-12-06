package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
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
// Filing is on only with a CoinGecko key and MANDATE_PROPOSE=on, read at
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

func proposalSentence(p store.ProposalRow, threshold, signers int) string {
	idx := ""
	if p.TransactionIndex != nil {
		idx = fmt.Sprintf(" as transaction %d", *p.TransactionIndex)
	}
	reason := ""
	if p.NotFiledReason != nil {
		reason = " " + notProposedWhy(*p.NotFiledReason)
	}
	switch p.Status {
	case "drafted":
		return "Passed its safety checks; being proposed in Squads."
	case "guard_failed":
		return "Not proposed: a safety check failed. Nothing was signed or moved." + reason
	case "not_filed":
		return "Not proposed." + reason
	case "held":
		return "Held back before it was proposed." + reason
	case "filed":
		return fmt.Sprintf("Proposed in Squads%s. %s", idx, filing.Approvals(p.Approvals, signers, threshold, false))
	case "approved":
		return filing.Approvals(p.Approvals, signers, threshold, true) + " " + filing.CarryOut
	case "executed":
		return "Carried out by the signers."
	case "rejected":
		return "Rejected by the signers in Squads."
	case "cancelled":
		return "Cancelled; Mandate no longer tracks it."
	case "expired":
		return "Expired without enough signatures."
	case "failed":
		return "Passed its safety checks but could not be proposed." + reason
	}
	return ""
}

func proposalRow(p store.ProposalRow, tr store.Treasury) map[string]any {
	threshold := tr.Threshold
	return map[string]any{"id": p.ID, "run_id": p.RunID, "title": p.Title, "status": p.Status, "stamp": proposalStamps[p.Status],
		"approvals": p.Approvals, "threshold": threshold, "signers": tr.Signers(), "created_at": p.CreatedAt, "expires_at": p.ExpiresAt,
		"sentence": proposalSentence(p, threshold, tr.Signers())}
}

func proposalTreasury(r *http.Request, s *Server, teamID int64) store.Treasury {
	t, _ := s.Store.TreasuryOf(r.Context(), teamID)
	return t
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
	th := proposalTreasury(r, pr.s, c.Team.ID)
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, proposalRow(p, th))
	}
	if err := withFixes(r.Context(), pr.s.Store, c.Team.ID, ps, out); err != nil {
		internalError(w, err)
		return
	}
	whys := pr.whys(r.Context(), c.Team.ID)
	for i, p := range ps {
		out[i]["why"] = nil
		if p.BreachID != nil {
			if y, ok := whys[*p.BreachID]; ok {
				out[i]["why"] = y
			}
		}
		out[i]["ended_at"] = nil
		switch p.Status {
		case "executed", "rejected", "cancelled", "expired", "failed", "not_filed", "guard_failed":
			out[i]["ended_at"] = p.UpdatedAt
		}
	}
	if status == "" {
		out = append(out, pr.nothings(r.Context(), c.Team.ID, whys)...)
		sort.SliceStable(out, func(i, j int) bool {
			a, _ := out[i]["created_at"].(time.Time)
			b, _ := out[j]["created_at"].(time.Time)
			return a.After(b)
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// whys is, for each of a team's broken rules, the rule a proposal answers:
// {kind: "rule", line, rule_number}. Only a rule leads to a proposal today.
func (pr *proposalRoutes) whys(ctx context.Context, teamID int64) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	rows, err := pr.s.Store.Pool.Query(ctx, `select b.id, l.number, l.sentence from mandate.breach b
		join mandate.policy_line l on l.id = b.policy_line_id where b.team_id = $1`, teamID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var number int
		var sentence string
		if rows.Scan(&id, &number, &sentence) == nil {
			out[id] = map[string]any{"kind": "rule", "line": sentence, "rule_number": number}
		}
	}
	return out
}

// nothings are the times Mandate looked at a broken rule and proposed
// nothing: a finished look with no proposal, newest first.
func (pr *proposalRoutes) nothings(ctx context.Context, teamID int64, whys map[int64]map[string]any) []map[string]any {
	out := []map[string]any{}
	rows, err := pr.s.Store.Pool.Query(ctx, `select r.id, r.breach_id, r.finished_at from mandate.run r
		where r.team_id = $1 and r.finished_at is not null
		and not exists (select 1 from mandate.proposal p where p.run_id = r.id)
		order by r.finished_at desc limit 100`, teamID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var breach *int64
		var at time.Time
		if rows.Scan(&id, &breach, &at) != nil {
			continue
		}
		row := map[string]any{"id": nil, "run_id": id, "title": "Mandate proposed nothing", "status": "nothing", "stamp": "nothing",
			"approvals": 0, "threshold": 0, "signers": 0, "created_at": at, "expires_at": nil, "ended_at": at, "fix": nil, "why": nil,
			"sentence": "Mandate looked at this and proposed nothing. Nothing was signed or moved."}
		if breach != nil {
			if y, ok := whys[*breach]; ok {
				row["why"] = y
			}
		}
		out = append(out, row)
	}
	return out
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
		problem(w, http.StatusBadGateway, "not_reached", "The fix's state in Squads could not be read. Try again in a minute.")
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
	{"inner_inspection", "The sale does only what it says"},
	{"simulation", "The sale was tried out first"},
	{"price_check", "The two prices agree"},
	{"outer_inspection", "Nothing extra was added"},
}

var proposalEventWords = map[string]string{
	"not_filed": "Not proposed.", "guard_failed": "Not proposed: a safety check failed.", "checked": "All four safety checks passed.",
	"failed": "It could not be proposed.", "filed": "Mandate proposed it in Squads.", "signed": "A signer signed it in Squads.", "approved": "The signers approved it.",
	"executed": "The signers carried it out.", "rejected": "The signers rejected it.", "cancelled": "Cancelled; Mandate stopped tracking it.",
	"expired": "It expired.", "checked_again": "Mandate checked your rules again.", "check_failed": "The check after it was carried out did not run.",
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
	out := proposalRow(p, tr)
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
		{"n": 1, "heading": "What the treasury does", "text": p.Title, "fact_ids": []int64{}},
		{"n": 2, "heading": "Why", "text": p.Reason, "fact_ids": p.Evidence},
		{"n": 3, "heading": "If nobody acts", "text": p.IfIgnored, "fact_ids": []int64{}},
		{"n": 4, "heading": "Expiry", "text": "Mandate stops waiting for signatures on " + p.ExpiresAt.UTC().Format("Monday 2 January 2006 at 15:04 UTC") + ".",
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
	if tr.Multisig != "" {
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
		return fmt.Sprintf("Mandate proposed this fix and can never sign. It needs %d signers to approve it in Squads.", threshold)
	case "executed":
		return "Mandate proposed this fix and your signers carried it out."
	case "not_filed", "guard_failed", "failed", "held":
		return "Mandate wrote this fix and did not propose it; nothing went to Squads."
	}
	return "Mandate wrote this fix."
}

// notProposedWhy says why a fix was not proposed in the app's words: the
// filing package's "Filing is off." reads "Proposing is switched off in
// Controls."
func notProposedWhy(r string) string {
	return strings.ReplaceAll(r, filing.FilingOff, "Proposing is switched off in Controls.")
}
