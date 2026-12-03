package standing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/draft"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/review"
	"github.com/mide-clp/mandate/internal/store"
)

// LineInput is a clause as the API writes it (docs/API.md LineInput).
type LineInput struct {
	LineID            string         `json:"line_id,omitempty"`
	Metric            string         `json:"metric"`
	Params            map[string]any `json:"params,omitempty"`
	Op                string         `json:"op"`
	Threshold         float64        `json:"threshold"`
	Unit              string         `json:"unit"`
	Severity          string         `json:"severity"`
	ConsecutiveChecks int            `json:"consecutive_checks"`
	MinHours          float64        `json:"min_hours"`
}

// DraftClauseIn is one clause of the drafter's answer.
type DraftClauseIn struct {
	Input     LineInput `json:"input"`
	Rationale string    `json:"rationale"`
	FactIDs   []int64   `json:"fact_ids"`
}

// StartDraft starts a draft for the team: computed by code from the vault
// when there is no AI key (finished at once), else queued for the drafter.
// It returns the draft id and its status.
func (s *Service) StartDraft(ctx context.Context, team store.Team) (int64, string, error) {
	busy, err := s.Store.DraftInFlight(ctx, team.ID)
	if err != nil {
		return 0, "", err
	}
	if busy {
		return 0, "", ErrBusy
	}
	var in measures.Inputs
	if _, err := s.Store.LatestInputs(ctx, team.ID, &in); errors.Is(err, store.ErrNotFound) {
		return 0, "", ErrNoVault
	} else if err != nil {
		return 0, "", err
	}
	now := s.now()
	if !s.aiOn() {
		d := draft.Template(in)
		id, err := s.Store.NewDraft(ctx, team.ID, d.Status, draft.SourceTemplate, nil, d.Sentence, now)
		if err != nil {
			return 0, "", err
		}
		if err := s.Store.AddDraftClauses(ctx, team.ID, id, clauseRows(d, in)); err != nil {
			return id, "", err
		}
		_, _ = s.Store.Emit(ctx, team.ID, "draft_ready", fmt.Sprintf("draft:%d", id), "Suggested rules, worked out from the treasury, are ready.")
		return id, d.Status, nil
	}
	if halted, why := s.Store.Halted(ctx, team.ID, "investigate"); halted {
		return 0, "", fmt.Errorf("%w: %s", ErrHalted, why)
	}
	step, lim, err := s.Step(ctx, team.ID)
	if err != nil {
		return 0, "", err
	}
	spent, err := s.Store.AISpentToday(ctx, team.ID)
	if err != nil {
		return 0, "", err
	}
	if ok, why := budgetsteps.Allows(step, budgetsteps.CallDraft, budgetsteps.Manual, spent, 0, lim); !ok {
		return 0, "", fmt.Errorf("%w: %s", ErrHalted, why)
	}
	dg, _, err := s.Digest(ctx, team.ID, step, nil)
	if err != nil {
		return 0, "", err
	}
	id, err := s.Store.NewDraft(ctx, team.ID, "drafting", draft.SourceAgent, dg, "The agent is suggesting rules from the treasury.", now)
	if err != nil {
		return 0, "", err
	}
	_, _ = s.Store.Emit(ctx, team.ID, "draft_started", fmt.Sprintf("draft:%d", id), "The agent is suggesting rules from the treasury.")
	return id, "drafting", nil
}

func clauseRows(d draft.Draft, in measures.Inputs) []store.DraftClauseRow {
	var out []store.DraftClauseRow
	for _, c := range d.Clauses {
		li := LineInput{LineID: c.Metric, Metric: c.Metric, Params: c.Params, Op: c.Op, Threshold: c.Threshold, Unit: c.Unit,
			Severity: c.Severity, ConsecutiveChecks: c.ConsecutiveChecks}
		ib, _ := json.Marshal(li)
		rd := map[string]any{"value": c.Reading.Value, "display": nil, "sentence": readingSentence(c.Reading),
			"reason": nilIf(c.Reading.Reason), "fact": nil, "fact_ids": orIDs(c.Reading.FactIDs), "at": in.Now}
		if c.Reading.Value != nil {
			rd["display"] = reading.Display(*c.Reading.Value, c.Reading.Unit)
		}
		rb, _ := json.Marshal(rd)
		row := store.DraftClauseRow{N: c.N, Input: ib, Sentence: c.Sentence, Rationale: c.Rationale, Reading: rb, Accepted: c.Accepted, FactIDs: c.FactIDs}
		if c.Refused != "" {
			r := c.Refused
			row.Refused = &r
		}
		out = append(out, row)
	}
	return out
}

func readingSentence(r measures.Result) string {
	if r.Value == nil {
		if r.Reason != "" {
			return r.Reason
		}
		return "Could not check."
	}
	s := "Reads " + reading.Display(*r.Value, r.Unit)
	if r.Subject != "" {
		s += " for " + r.Subject
	}
	return s + " today."
}

func nilIf(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func orIDs(x []int64) []int64 {
	if x == nil {
		return []int64{}
	}
	return x
}

// DraftDigest returns the digest a drafting draft was made with.
func DraftDigest(d store.DraftRow) review.Digest {
	var dg review.Digest
	_ = json.Unmarshal(d.Digest, &dg)
	return dg
}

// AnswerDraft checks and stores the drafter's clauses.
func (s *Service) AnswerDraft(ctx context.Context, teamID, draftID int64, clauses []DraftClauseIn, model string, cost float64, errText string) (draft.Draft, error) {
	d, err := s.Store.Draft(ctx, teamID, draftID)
	if err != nil {
		return draft.Draft{}, err
	}
	if d.Status != "drafting" {
		return draft.Draft{}, store.ErrNotFound
	}
	var mp *string
	if model != "" {
		mp = &model
	}
	cost = math.Max(0, cost)
	if e := strings.TrimSpace(errText); e != "" {
		if len(e) > 500 {
			e = e[:500]
		}
		out := draft.Draft{Source: draft.SourceAgent, Status: "failed", Sentence: "The suggested rules did not finish: " + e}
		return out, s.Store.FinishDraft(ctx, teamID, draftID, "failed", out.Sentence, mp, cost, e, nil)
	}
	var in measures.Inputs
	if _, err := s.Store.LatestInputs(ctx, teamID, &in); err != nil {
		return draft.Draft{}, err
	}
	var cs []draft.Clause
	for _, c := range clauses {
		cs = append(cs, draft.Clause{Metric: c.Input.Metric, Params: c.Input.Params, Op: c.Input.Op, Threshold: c.Input.Threshold, Unit: c.Input.Unit,
			Severity: c.Input.Severity, ConsecutiveChecks: c.Input.ConsecutiveChecks, Rationale: c.Rationale, FactIDs: c.FactIDs})
	}
	out := draft.Validate(draft.SourceAgent, cs, in, DraftDigest(d).Facts())
	if err := s.Store.FinishDraft(ctx, teamID, draftID, out.Status, out.Sentence, mp, cost, "", clauseRows(out, in)); err != nil {
		return out, err
	}
	_, _ = s.Store.Emit(ctx, teamID, "draft_"+out.Status, fmt.Sprintf("draft:%d", draftID), out.Sentence)
	return out, nil
}

// Decision is a person's decision on one drafted clause.
type Decision struct {
	N        int        `json:"n"`
	Decision string     `json:"decision"`
	Input    *LineInput `json:"input"`
}

// Decide records decisions on a ready draft. Adopting clauses saves a new
// policy version: the policy in force plus the adopted clauses (a clause on
// a measure the policy already has replaces it). It returns the new policy
// when one was saved.
func (s *Service) Decide(ctx context.Context, team store.Team, draftID int64, ds []Decision, by string) (*store.Policy, error) {
	d, err := s.Store.Draft(ctx, team.ID, draftID)
	if err != nil {
		return nil, err
	}
	if d.Status != "ready" {
		return nil, fmt.Errorf("%w: the draft is %s, not ready", ErrHalted, d.Status)
	}
	clauses, err := s.Store.DraftClauses(ctx, team.ID, draftID)
	if err != nil {
		return nil, err
	}
	byN := map[int]store.DraftClauseRow{}
	for _, c := range clauses {
		byN[c.N] = c
	}
	var adopted []LineInput
	for _, x := range ds {
		c, ok := byN[x.N]
		if !ok {
			return nil, fmt.Errorf("%w: there is no clause %d in the draft", ErrHalted, x.N)
		}
		switch x.Decision {
		case "adopted", "rejected":
		default:
			return nil, fmt.Errorf("%w: a decision is adopted or rejected", ErrHalted)
		}
		var li LineInput
		_ = json.Unmarshal(c.Input, &li)
		var edited []byte
		if x.Input != nil && x.Decision == "adopted" {
			li = *x.Input
			if li.LineID == "" {
				li.LineID = li.Metric
			}
			edited, _ = json.Marshal(li)
		}
		if x.Decision == "adopted" {
			if !c.Accepted && x.Input == nil {
				return nil, fmt.Errorf("%w: clause %d was refused by code: %s", ErrHalted, x.N, deref(c.Refused))
			}
			if p := measures.Validate(li.Metric, li.Op, li.Threshold, li.Unit); p != "" {
				return nil, fmt.Errorf("%w: clause %d: %s", ErrHalted, x.N, p)
			}
			adopted = append(adopted, li)
		}
		if err := s.Store.DecideClause(ctx, team.ID, draftID, x.N, x.Decision, edited); err != nil {
			return nil, err
		}
	}
	// Close the draft once every clause is decided.
	clauses, err = s.Store.DraftClauses(ctx, team.ID, draftID)
	if err != nil {
		return nil, err
	}
	pending, any := 0, false
	for _, c := range clauses {
		if c.Decision == "pending" {
			pending++
		}
		if c.Decision == "adopted" {
			any = true
		}
	}
	if pending == 0 {
		st := "rejected"
		if any {
			st = "adopted"
		}
		if err := s.Store.SetDraftStatus(ctx, team.ID, draftID, st); err != nil {
			return nil, err
		}
	}
	if len(adopted) == 0 {
		return nil, nil
	}
	return s.adopt(ctx, team, adopted, by)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) adopt(ctx context.Context, team store.Team, adopted []LineInput, by string) (*store.Policy, error) {
	tr, err := s.Store.EnsureTreasury(ctx, team)
	if err != nil {
		return nil, err
	}
	var lines []store.NewLine
	burn := 0.0
	var stables []string
	replaced := map[string]bool{}
	for _, a := range adopted {
		replaced[a.Metric] = true
	}
	if p, err := s.Store.ActivePolicy(ctx, team.ID); err == nil {
		burn, stables = p.MonthlyBurnUSD, p.StableMints
		for _, l := range p.Lines {
			if replaced[l.Metric] {
				continue
			}
			lines = append(lines, store.NewLine{LineID: l.LineID, Metric: l.Metric, Params: l.Params, Op: l.Op, Threshold: l.Threshold,
				Unit: l.Unit, Sentence: l.Sentence, Severity: l.Severity, ConsecutiveChecks: l.ConsecutiveChecks, MinHours: l.MinHours})
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	} else {
		var in measures.Inputs
		if _, err := s.Store.LatestInputs(ctx, team.ID, &in); err == nil {
			stables = in.StableMints
		}
	}
	used := map[string]bool{}
	for _, l := range lines {
		used[l.LineID] = true
	}
	for _, a := range adopted {
		id := a.LineID
		if id == "" {
			id = a.Metric
		}
		for n := 2; used[id]; n++ {
			id = fmt.Sprintf("%s-%d", a.Metric, n)
		}
		used[id] = true
		sev := a.Severity
		if sev == "" {
			sev = draft.DefaultSeverity
		}
		cc := a.ConsecutiveChecks
		if cc < 1 {
			cc = draft.DefaultChecks
		}
		lines = append(lines, store.NewLine{LineID: id, Metric: a.Metric, Params: a.Params, Op: a.Op, Threshold: a.Threshold, Unit: a.Unit,
			Sentence: reading.Clause(a.Metric, a.Op, a.Threshold, a.Unit), Severity: sev, ConsecutiveChecks: cc, MinHours: a.MinHours})
	}
	p, err := s.Store.SavePolicy(ctx, team.ID, tr.ID, burn, stables, lines, by)
	if err != nil {
		return nil, err
	}
	_, _ = s.Store.Emit(ctx, team.ID, "policy_saved", fmt.Sprintf("policy:%d", p.Version),
		fmt.Sprintf("Your rules changed: %s from the suggestions.", adoptedWords(len(adopted))))
	return &p, nil
}

// adoptedWords: "1 rule taken", "3 rules taken", "none taken".
func adoptedWords(n int) string {
	switch n {
	case 0:
		return "none taken"
	case 1:
		return "1 rule taken"
	}
	return fmt.Sprintf("%d rules taken", n)
}
