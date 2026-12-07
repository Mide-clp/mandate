package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/store"
)

// A team's proposals by its Squads address.
//
//	GET /api/squads/{address}/proposals  the team's proposals, what waits
//	     first, then newest, with the times Mandate proposed nothing.
//	     Members of the team only

// ProposalsNote is said under a team's proposals.
const ProposalsNote = "A proposal comes from a broken rule. Mandate's key can propose and nothing else: it cannot sign, send or change signers. If nobody signs, nothing moves."

func (s *Server) squadsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/squads/{address}/proposals", s.getSquadsProposals)
}

// squadsTeam finds the team kept for a Squads address and whether the
// request comes from one of its members (or the operator's console session).
func (s *Server) squadsTeam(r *http.Request, address string) (team store.Team, kept, member, signedIn bool) {
	ctx := r.Context()
	t, err := s.Store.TeamByMultisig(ctx, address)
	kept = err == nil
	id, ok := s.Guard.Identify(r)
	signedIn = ok && id.Subject != ""
	if !kept || !signedIn {
		return t, kept, false, signedIn
	}
	if id.IsAdmin() {
		return t, true, true, true
	}
	teams, err := s.Store.TeamsForWallet(ctx, id.Subject)
	if err != nil {
		return t, true, false, true
	}
	for _, x := range teams {
		if x.ID == t.ID {
			return t, true, true, true
		}
	}
	return t, true, false, true
}

func lowerFirstWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// Proposal states as the Proposals page shows them.
const (
	propWaiting = "waiting" // Waiting for signers
	propCarried = "carried" // Approved and carried out
	propLeft    = "left"    // Left by your signers
	propStopped = "stopped" // Stopped before proposing
)

var propWords = map[string]string{propWaiting: "Waiting for signers", propCarried: "Approved and carried out",
	propLeft: "Left by your signers", propStopped: "Stopped before proposing"}

// squadsProposal is one row of a team's proposals: a proposal, or a time
// Mandate looked into a broken rule and proposed nothing.
type squadsProposal struct {
	// Number is the proposal's number (GET /api/proposals/{id}); null for
	// a time Mandate proposed nothing.
	Number     *int64         `json:"number"`
	At         time.Time      `json:"at"`
	What       string         `json:"what"`
	Why        string         `json:"why"`
	State      string         `json:"state"`
	StateWords string         `json:"state_words"`
	Signatures map[string]any `json:"signatures"` // {have, needed, words}; null when nothing was proposed
	Ended      string         `json:"ended"`
	RunID      *int64         `json:"run_id"`
}

func propState(status string) string {
	switch status {
	case "drafted", "filed", "approved":
		return propWaiting
	case "executed":
		return propCarried
	case "rejected", "cancelled", "expired":
		return propLeft
	}
	return propStopped
}

func (s *Server) getSquadsProposals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	address := strings.TrimSpace(r.PathValue("address"))
	team, kept, member, signedIn := s.squadsTeam(r, address)
	switch {
	case !signedIn:
		problem(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet that can sign for this Squads.")
		return
	case !kept || !member:
		problem(w, http.StatusNotFound, "no_team", "There is no such team, or you are not a member of it.")
		return
	}
	ps, err := s.Store.Proposals(ctx, team.ID, "")
	if err != nil {
		internalError(w, err)
		return
	}
	ids := make([]int64, 0, len(ps))
	proposed := map[int64]bool{} // runs that led to a proposal
	for _, p := range ps {
		ids = append(ids, p.ID)
		if p.RunID != nil {
			proposed[*p.RunID] = true
		}
	}
	fixes, err := s.Store.ProposalFixes(ctx, team.ID, ids)
	if err != nil {
		internalError(w, err)
		return
	}
	rules, err := s.ruleWords(ctx, team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	tr, _ := s.Store.TreasuryOf(ctx, team.ID)
	signers, needed := tr.Signers(), tr.Threshold
	rows := make([]squadsProposal, 0, len(ps))
	counts := map[string]int{}
	for _, p := range ps {
		id := p.ID
		st := propState(p.Status)
		row := squadsProposal{Number: &id, At: p.CreatedAt, What: p.Title, State: st, StateWords: propWords[st], RunID: p.RunID,
			Ended: proposalSentence(p, needed, signers)}
		if f, ok := fixes[p.ID]; ok {
			row.What = strings.TrimSuffix(fixSentence(&f), ".")
		}
		if p.BreachID != nil {
			row.Why = rules.ofBreach[*p.BreachID]
		}
		if st == propStopped {
			row.What = "Nothing proposed"
		} else {
			row.Signatures = map[string]any{"have": p.Approvals, "needed": needed,
				"words": fmt.Sprintf("%d of %s", p.Approvals, plural(needed, "signature", "signatures"))}
		}
		counts[st]++
		rows = append(rows, row)
	}
	runs, err := s.Store.Runs(ctx, team.ID, 200)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, run := range runs {
		if proposed[run.ID] || run.Decision == nil || (*run.Decision != "decline" && *run.Decision != "escalate") {
			continue
		}
		at := run.CreatedAt
		if run.FinishedAt != nil {
			at = *run.FinishedAt
		}
		id := run.ID
		ended := "Mandate proposed nothing and said why."
		if *run.Decision == "escalate" {
			ended = "Mandate proposed nothing and asked your signers to decide."
		}
		rows = append(rows, squadsProposal{At: at, What: "Nothing proposed", Why: rules.ofLine[run.LineID], State: propStopped,
			StateWords: propWords[propStopped], Ended: ended, RunID: &id})
		counts[propStopped]++
	}
	sort.SliceStable(rows, func(a, b int) bool {
		wa, wb := rows[a].State == propWaiting, rows[b].State == propWaiting
		if wa != wb {
			return wa
		}
		return rows[a].At.After(rows[b].At)
	})
	sentence := "Nothing is waiting for your signers."
	switch n := counts[propWaiting]; {
	case n == 1:
		sentence = "One proposal is waiting for your signers."
	case n > 1:
		sentence = fmt.Sprintf("%d proposals are waiting for your signers.", n)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"address": address, "team": map[string]any{"id": team.ID, "name": team.Name}, "sentence": sentence,
		"waiting": counts[propWaiting], "carried": counts[propCarried], "left": counts[propLeft],
		"proposed": counts[propWaiting] + counts[propCarried] + counts[propLeft], "stopped": counts[propStopped],
		"needed": needed, "proposals": rows, "note": ProposalsNote, "fixed": WatchFixed,
		// a coin's broken condition does not lead to a proposal today: proposals come from rules
		"on_condition": map[string]any{"proposes": false}})
}

// ruleWords is "Rule broken: <the rule>." for each of a team's breaches
// and rule lines.
type ruleWords struct {
	ofBreach map[int64]string
	ofLine   map[int64]string
}

func (s *Server) ruleWords(ctx context.Context, teamID int64) (ruleWords, error) {
	out := ruleWords{ofBreach: map[int64]string{}, ofLine: map[int64]string{}}
	say := func(metric, sentence string) string {
		name := strings.TrimSpace(sentence)
		if name == "" {
			name = RuleName(metric)
		}
		name = strings.TrimSuffix(name, ".")
		if name == "" {
			return ""
		}
		return "Rule broken: " + lowerFirstWord(name) + "."
	}
	rows, err := s.Store.Pool.Query(ctx, `select id, metric, sentence from mandate.policy_line where team_id = $1`, teamID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id int64
		var metric, sentence string
		if err := rows.Scan(&id, &metric, &sentence); err != nil {
			rows.Close()
			return out, err
		}
		out.ofLine[id] = say(metric, sentence)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	rows, err = s.Store.Pool.Query(ctx, `select id, policy_line_id from mandate.breach where team_id = $1`, teamID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, line int64
		if err := rows.Scan(&id, &line); err != nil {
			return out, err
		}
		out.ofBreach[id] = out.ofLine[line]
	}
	return out, rows.Err()
}
