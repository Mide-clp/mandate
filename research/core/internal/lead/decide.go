package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/core/internal/workflow"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// Refusal errors the API answers 409 with their sentence.
type Conflict string

func (c Conflict) Error() string { return string(c) }

// refusal is a Conflict whose event must outlive the rolled back
// transaction that found it (a cap hit, evidence that moved).
type refusal struct {
	Conflict
	event ev
}

func (r *refusal) Unwrap() error { return r.Conflict }

// logRefusal writes a refusal's event after its transaction rolled back,
// and returns the plain Conflict.
func logRefusal(ctx context.Context, pool *pgxpool.Pool, err error) error {
	var r *refusal
	if errors.As(err, &r) {
		e := r.event
		LogEvent(ctx, pool, e.RunID, e.ChainID, e.ProposalID, e.Kind, e.Actor, e.Reason, e.Detail)
		return r.Conflict
	}
	return err
}

// ErrNotFound is a missing chain or proposal.
var ErrNotFound = errors.New("not found")

// Engine is the part of the workflow engine decisions need.
type Engine interface {
	StartInline(ctx context.Context, d *workflow.Definition, req workflow.StartRequest) (workflow.Run, error)
	DecideGate(ctx context.Context, gateID string, approve bool, amount float64, by, note string) (workflow.Gate, error)
	Store() workflow.Store
}

// stepRow is a proposal as the decisions read it.
type stepRow struct {
	ID, Action, Status string
	Seq                int
	DependsOn          []int
	ReviewGate         bool
	Evidence           []Evidence
}

func loadSteps(ctx context.Context, q Querier, chainID string) ([]stepRow, error) {
	rows, err := q.Query(ctx, `select id::text, action_type, status, seq, depends_on, review_gate, evidence from lead_proposals where chain_id = $1 order by seq`, chainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []stepRow
	for rows.Next() {
		var s stepRow
		var evid []byte
		if err := rows.Scan(&s.ID, &s.Action, &s.Status, &s.Seq, &s.DependsOn, &s.ReviewGate, &evid); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(evid, &s.Evidence)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Compile turns a decided chain into the inline definition its run
// follows: one lead_apply stage per step, a review gate after any step
// that asked for one, and a denied or skipped step kept as a stage that is
// always skipped, so the run's shape is the flow the operator saw.
func Compile(chainID string, steps []stepRow) *workflow.Definition {
	d := &workflow.Definition{Name: workflow.LeadChainWorkflow, Version: 1}
	gated := map[int]bool{}
	for _, s := range steps {
		gated[s.Seq] = s.ReviewGate
	}
	for _, s := range steps {
		st := workflow.Stage{Name: fmt.Sprintf("step_%d", s.Seq), Type: workflow.TypeBuiltin, Builtin: workflow.LeadApplyBuiltin,
			Config: map[string]any{"proposal_id": s.ID, "chain_id": chainID, "action_type": s.Action, "seq": s.Seq}}
		for _, dep := range s.DependsOn {
			if gated[dep] {
				st.DependsOn = append(st.DependsOn, fmt.Sprintf("review_%d", dep))
			} else {
				st.DependsOn = append(st.DependsOn, fmt.Sprintf("step_%d", dep))
			}
		}
		live := s.Status == "accepted"
		if !live {
			st.SkipIf = "true"
		}
		d.Stages = append(d.Stages, st)
		if s.ReviewGate && live {
			d.Stages = append(d.Stages, workflow.Stage{Name: fmt.Sprintf("review_%d", s.Seq), Type: workflow.TypeGate, DependsOn: []string{st.Name},
				Gate: &workflow.GateSpec{Kind: workflow.GateKindApprove, ExpiresHours: 168}})
		}
	}
	// a dependency on a gate that does not exist (its step was denied) is
	// pointed back at the skipped step
	names := map[string]bool{}
	for _, s := range d.Stages {
		names[s.Name] = true
	}
	for i := range d.Stages {
		for j, dep := range d.Stages[i].DependsOn {
			if !names[dep] {
				d.Stages[i].DependsOn[j] = strings.Replace(dep, "review_", "step_", 1)
			}
		}
	}
	return d
}

// dayStart is midnight UTC.
func dayStart(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// acceptedToday counts proposals of a type accepted since midnight UTC.
func acceptedToday(ctx context.Context, q Querier, actionType string, now time.Time) int {
	var n int
	_ = q.QueryRow(ctx, `select count(*)::int from lead_proposals where action_type = $1 and decided_at >= $2
		and status not in ('pending', 'denied', 'expired', 'skipped')`, actionType, dayStart(now)).Scan(&n)
	return n
}

// Decision is one accept or deny.
type Decision struct {
	Accept bool
	By     string // "you", or "lead" for an accept under trust
	Note   string
	Auto   bool
}

// DecideChain accepts or denies every still pending step of a chain. An
// accept checks expiry, each type's daily cap and that the evidence still
// stands, then compiles the chain and starts its run. While halted the run
// is created and waits: nothing starts until the operator resumes.
func DecideChain(ctx context.Context, pool *pgxpool.Pool, eng Engine, chainID string, d Decision, now time.Time) error {
	actor := "operator"
	if d.Auto {
		actor = "lead"
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var status string
		var exp time.Time
		if err := tx.QueryRow(ctx, `select status, expires_at from lead_chains where id = $1 for update`, chainID).Scan(&status, &exp); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if status != "pending" {
			return Conflict("This chain is " + status + "; only a pending chain can be decided.")
		}
		if !now.Before(exp) {
			return Conflict("This chain expired; an expired proposal is never run. The lead may propose it again with fresh evidence.")
		}
		steps, err := loadSteps(ctx, tx, chainID)
		if err != nil {
			return err
		}
		if !d.Accept {
			if _, err := tx.Exec(ctx, `update lead_proposals set status = 'denied', decided_by = $2, decided_at = $3 where chain_id = $1 and status = 'pending'`, chainID, d.By, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update lead_chains set status = 'denied', decided_by = $2, decided_at = $3, decision_note = nullif($4, '') where id = $1`, chainID, d.By, now, d.Note); err != nil {
				return err
			}
			return logEvent(ctx, tx, ev{ChainID: chainID, Kind: "denied", Actor: actor, Reason: firstNonEmpty(d.Note, "Denied the whole flow.")})
		}
		return acceptSteps(ctx, tx, chainID, steps, nil, d, now)
	})
	if err != nil {
		return logRefusal(ctx, pool, err)
	}
	if d.Accept {
		if err := startChain(ctx, pool, eng, chainID); err != nil {
			log.Printf("lead: start chain %s: %v (the sweep retries)", chainID, err)
		}
	}
	NotifyChain(ctx, pool, chainID)
	return nil
}

// acceptSteps accepts the pending steps (or just the ones named) and
// settles the chain's status once nothing is pending.
func acceptSteps(ctx context.Context, tx pgx.Tx, chainID string, steps []stepRow, only map[string]bool, d Decision, now time.Time) error {
	actor := "operator"
	if d.Auto {
		actor = "lead"
	}
	counts := map[string]int{}
	for _, s := range steps {
		if s.Status == "pending" && (only == nil || only[s.ID]) {
			counts[s.Action]++
		}
	}
	types := make([]string, 0, len(counts))
	for t := range counts {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		if _, err := Find(t); err != nil {
			return Conflict("Refused: " + err.Error())
		}
		var capN int
		if err := tx.QueryRow(ctx, `select daily_cap from lead_action_types where action_type = $1`, t).Scan(&capN); err != nil {
			return err
		}
		used := acceptedToday(ctx, tx, t, now)
		if used+counts[t] > capN {
			return &refusal{Conflict: Conflict(fmt.Sprintf("Accepting this would pass the daily cap for %s (%d of %d used today). Deny a step, or accept it tomorrow.",
				strings.ReplaceAll(t, "_", " "), used, capN)),
				event: ev{ChainID: chainID, Kind: "cap_hit", Actor: "system", Reason: fmt.Sprintf("%s: %d accepted today, the daily cap is %d", t, used, capN)}}
		}
	}
	for _, s := range steps {
		if s.Status != "pending" || (only != nil && !only[s.ID]) {
			continue
		}
		if moved := movedEvidence(ctx, tx, s.Evidence); len(moved) > 0 {
			return &refusal{Conflict: Conflict(fmt.Sprintf("Step %d's evidence changed since it was proposed (%s). Re-check before accepting; deny it and the lead can propose it again.",
				s.Seq, strings.Join(moved, ", "))),
				event: ev{ChainID: chainID, ProposalID: s.ID, Kind: "evidence_moved", Actor: "system", Reason: "Evidence no longer stands: " + strings.Join(moved, ", ")}}
		}
	}
	tag, err := tx.Exec(ctx, `update lead_proposals set status = 'accepted', decided_by = $2, decided_at = $3, auto_accepted = $4
		where chain_id = $1 and status = 'pending' and ($5::text[] is null or id::text = any($5))`, chainID, d.By, now, d.Auto, onlyList(only))
	if err != nil {
		return err
	}
	for _, s := range steps {
		if s.Status == "pending" && (only == nil || only[s.ID]) {
			if err := logEvent(ctx, tx, ev{ChainID: chainID, ProposalID: s.ID, Kind: map[bool]string{true: "auto_accepted", false: "accepted"}[d.Auto],
				Actor: actor, Reason: firstNonEmpty(d.Note, "Accepted.")}); err != nil {
				return err
			}
		}
	}
	_ = tag
	return settle(ctx, tx, chainID, d, now)
}

func onlyList(only map[string]bool) any {
	if only == nil {
		return nil
	}
	out := []string{}
	for id := range only {
		out = append(out, id)
	}
	return out
}

// settle sets the chain's status once no step is pending: accepted when
// every step was, partly accepted when some were, denied when none were.
func settle(ctx context.Context, tx pgx.Tx, chainID string, d Decision, now time.Time) error {
	var pending, acc, total int
	if err := tx.QueryRow(ctx, `select count(*) filter (where status = 'pending')::int, count(*) filter (where status = 'accepted')::int, count(*)::int
		from lead_proposals where chain_id = $1`, chainID).Scan(&pending, &acc, &total); err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	status := "denied"
	switch {
	case acc == total:
		status = "accepted"
	case acc > 0:
		status = "partly_accepted"
	}
	if _, err := tx.Exec(ctx, `update lead_chains set status = $2, decided_by = $3, decided_at = $4, decision_note = nullif($5, ''), auto_accepted = $6
		where id = $1 and status = 'pending'`, chainID, status, d.By, now, d.Note, d.Auto); err != nil {
		return err
	}
	if status == "denied" {
		return logEvent(ctx, tx, ev{ChainID: chainID, Kind: "denied", Actor: "operator", Reason: "Every step was denied."})
	}
	return logEvent(ctx, tx, ev{ChainID: chainID, Kind: map[bool]string{true: "auto_accepted", false: "accepted"}[d.Auto],
		Actor: map[bool]string{true: "lead", false: "operator"}[d.Auto], Reason: firstNonEmpty(d.Note, "The flow was accepted ("+status+")."),
		Detail: map[string]any{"status": status, "accepted": acc, "steps": total}})
}

// DecideStep accepts or denies one step of a pending chain. A denied step
// skips the steps that depend on it, with the reason. Once no step is
// pending the chain settles, and an accepted chain starts.
func DecideStep(ctx context.Context, pool *pgxpool.Pool, eng Engine, proposalID string, d Decision, now time.Time) error {
	var chainID string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var pstatus, cstatus string
		var exp time.Time
		if err := tx.QueryRow(ctx, `select p.chain_id::text, p.status, c.status, c.expires_at from lead_proposals p join lead_chains c on c.id = p.chain_id
			where p.id = $1 for update of c`, proposalID).Scan(&chainID, &pstatus, &cstatus, &exp); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if cstatus != "pending" || pstatus != "pending" {
			return Conflict("This step is " + pstatus + " in a chain that is " + cstatus + "; only a pending step can be decided.")
		}
		if !now.Before(exp) {
			return Conflict("This chain expired; an expired proposal is never run.")
		}
		steps, err := loadSteps(ctx, tx, chainID)
		if err != nil {
			return err
		}
		if d.Accept {
			return acceptSteps(ctx, tx, chainID, steps, map[string]bool{proposalID: true}, d, now)
		}
		var seq int
		for _, s := range steps {
			if s.ID == proposalID {
				seq = s.Seq
			}
		}
		if _, err := tx.Exec(ctx, `update lead_proposals set status = 'denied', decided_by = $2, decided_at = $3 where id = $1`, proposalID, d.By, now); err != nil {
			return err
		}
		if err := logEvent(ctx, tx, ev{ChainID: chainID, ProposalID: proposalID, Kind: "denied", Actor: "operator", Reason: firstNonEmpty(d.Note, "Denied this step.")}); err != nil {
			return err
		}
		for _, dep := range dependants(steps, seq) {
			if _, err := tx.Exec(ctx, `update lead_proposals set status = 'skipped', decided_by = 'system', decided_at = $2, result_line = $3
				where id = $1 and status in ('pending', 'accepted')`, dep.ID, now, fmt.Sprintf("Skipped: it depends on step %d, which you denied.", seq)); err != nil {
				return err
			}
			if err := logEvent(ctx, tx, ev{ChainID: chainID, ProposalID: dep.ID, Kind: "skipped", Actor: "system",
				Reason: fmt.Sprintf("It depends on step %d, which you denied.", seq)}); err != nil {
				return err
			}
		}
		return settle(ctx, tx, chainID, d, now)
	})
	if err != nil {
		return logRefusal(ctx, pool, err)
	}
	var status string
	_ = pool.QueryRow(ctx, `select status from lead_chains where id = $1`, chainID).Scan(&status)
	if status == "accepted" || status == "partly_accepted" {
		if err := startChain(ctx, pool, eng, chainID); err != nil {
			log.Printf("lead: start chain %s: %v (the sweep retries)", chainID, err)
		}
	}
	NotifyChain(ctx, pool, chainID)
	return nil
}

// dependants are the steps that depend on seq, directly or through others.
func dependants(steps []stepRow, seq int) []stepRow {
	hit := map[int]bool{seq: true}
	var out []stepRow
	for changed := true; changed; {
		changed = false
		for _, s := range steps {
			if hit[s.Seq] {
				continue
			}
			for _, d := range s.DependsOn {
				if hit[d] {
					hit[s.Seq] = true
					out = append(out, s)
					changed = true
					break
				}
			}
		}
	}
	return out
}

// startChain compiles an accepted chain and starts its run, once.
func startChain(ctx context.Context, pool *pgxpool.Pool, eng Engine, chainID string) error {
	if eng == nil {
		return errors.New("no workflow engine")
	}
	var status string
	var runID *string
	if err := pool.QueryRow(ctx, `select status, workflow_run_id::text from lead_chains where id = $1`, chainID).Scan(&status, &runID); err != nil {
		return err
	}
	if runID != nil || (status != "accepted" && status != "partly_accepted") {
		return nil
	}
	steps, err := loadSteps(ctx, pool, chainID)
	if err != nil {
		return err
	}
	def := Compile(chainID, steps)
	run, err := eng.StartInline(ctx, def, workflow.StartRequest{Subject: map[string]any{"name": "lead chain " + chainID[:8]}})
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, `update lead_chains set workflow_run_id = $2, status = 'running' where id = $1 and workflow_run_id is null`, chainID, run.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		LogEvent(ctx, pool, "", chainID, "", "started", "system", "The accepted steps run through the workflow engine and the queue.",
			map[string]any{"workflow_run_id": run.ID, "stages": len(def.Stages)})
	}
	return nil
}

// Patch is an edit of a pending chain: a new order, new parameters for
// steps, review gates switched on or off.
type Patch struct {
	Order  []string                  `json:"order"`
	Params map[string]map[string]any `json:"params"`
	Gates  map[string]bool           `json:"review_gates"`
}

// PatchChain applies an edit to a pending chain. Dependencies are checked
// again: a step may only depend on steps that come before it.
func PatchChain(ctx context.Context, pool *pgxpool.Pool, chainID string, p Patch) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var status, runID string
		if err := tx.QueryRow(ctx, `select status, run_id::text from lead_chains where id = $1 for update`, chainID).Scan(&status, &runID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if status != "pending" {
			return Conflict("Only a pending chain can be edited; this one is " + status + ".")
		}
		steps, err := loadSteps(ctx, tx, chainID)
		if err != nil {
			return err
		}
		byID := map[string]stepRow{}
		for _, s := range steps {
			byID[s.ID] = s
		}
		if len(p.Order) > 0 {
			if len(p.Order) != len(steps) {
				return Conflict("A new order names every step once.")
			}
			oldToID := map[int]string{}
			for _, s := range steps {
				oldToID[s.Seq] = s.ID
			}
			newSeq := map[string]int{}
			for i, id := range p.Order {
				if _, ok := byID[id]; !ok || newSeq[id] != 0 {
					return Conflict("A new order names every step once.")
				}
				newSeq[id] = i + 1
			}
			for _, s := range steps {
				for _, d := range s.DependsOn {
					if newSeq[oldToID[d]] >= newSeq[s.ID] {
						return Conflict(fmt.Sprintf("Step %d depends on step %d, so it cannot come before it.", s.Seq, d))
					}
				}
			}
			if _, err := tx.Exec(ctx, `update lead_proposals set seq = seq + 10 where chain_id = $1`, chainID); err != nil {
				return err
			}
			for _, s := range steps {
				deps := []int{}
				for _, d := range s.DependsOn {
					deps = append(deps, newSeq[oldToID[d]])
				}
				sort.Ints(deps)
				if _, err := tx.Exec(ctx, `update lead_proposals set seq = $2, depends_on = $3 where id = $1`, s.ID, newSeq[s.ID], deps); err != nil {
					return err
				}
			}
			if err := logEvent(ctx, tx, ev{ChainID: chainID, Kind: "reordered", Actor: "operator", Reason: "You changed the order of the steps.",
				Detail: map[string]any{"order": p.Order}}); err != nil {
				return err
			}
		}
		if len(p.Params) > 0 {
			var digestRaw []byte
			if err := tx.QueryRow(ctx, `select digest from lead_runs where id = $1`, runID).Scan(&digestRaw); err != nil {
				return err
			}
			var d Digest
			_ = json.Unmarshal(digestRaw, &d)
			for id, in := range p.Params {
				s, ok := byID[id]
				if !ok {
					return Conflict("That step is not in this chain.")
				}
				if s.Status != "pending" {
					return Conflict("Only a pending step can be edited.")
				}
				a, err := Find(s.Action)
				if err != nil {
					return Conflict(err.Error())
				}
				var cur map[string]any
				if err := tx.QueryRow(ctx, `select params from lead_proposals where id = $1`, id).Scan(&cur); err != nil {
					return err
				}
				// list edits come as a list ref from the same digest; ids the
				// step resolved at proposal time stay
				clean := map[string]any{}
				if err := cleanParams(a, in, &d, clean); err != nil {
					return Conflict("That edit was refused: " + err.Error())
				}
				for _, keep := range []string{"target_id", "portfolio_id", "rebuild_of"} {
					if v, ok := cur[keep]; ok {
						clean[keep] = v
					}
				}
				b, _ := json.Marshal(clean)
				if _, err := tx.Exec(ctx, `update lead_proposals set original_params = coalesce(original_params, params), params = $2 where id = $1`, id, b); err != nil {
					return err
				}
				if err := logEvent(ctx, tx, ev{ChainID: chainID, ProposalID: id, Kind: "edited", Actor: "operator", Reason: "You edited the step's parameters.",
					Detail: map[string]any{"params": clean}}); err != nil {
					return err
				}
			}
		}
		for id, on := range p.Gates {
			if _, ok := byID[id]; !ok {
				return Conflict("That step is not in this chain.")
			}
			if _, err := tx.Exec(ctx, `update lead_proposals set review_gate = $2 where id = $1`, id, on); err != nil {
				return err
			}
			if err := logEvent(ctx, tx, ev{ChainID: chainID, ProposalID: id, Kind: "gated", Actor: "operator",
				Reason: map[bool]string{true: "You asked to review this step's result before the next step.", false: "You removed the review after this step."}[on]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Review continues or stops a chain held at a step's review gate.
func Review(ctx context.Context, pool *pgxpool.Pool, eng Engine, proposalID string, cont bool, note string) error {
	var chainID, runID string
	var seq int
	var gate bool
	if err := pool.QueryRow(ctx, `select p.chain_id::text, coalesce(c.workflow_run_id::text, ''), p.seq, p.review_gate from lead_proposals p
		join lead_chains c on c.id = p.chain_id where p.id = $1`, proposalID).Scan(&chainID, &runID, &seq, &gate); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !gate || runID == "" {
		return Conflict("This step has no review waiting.")
	}
	st := eng.Store()
	srs, err := st.StageRuns(ctx, runID)
	if err != nil {
		return err
	}
	gates, err := st.GatesForRun(ctx, runID)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("review_%d", seq)
	for _, g := range gates {
		for _, sr := range srs {
			if sr.ID == g.StageRunID && sr.Stage == name && (g.Status == workflow.GateOpen || g.Status == workflow.GateExpired) {
				if _, err := eng.DecideGate(ctx, g.ID, cont, 0, "you", note); err != nil {
					return err
				}
				_, _ = pool.Exec(ctx, `update lead_proposals set status = 'done' where id = $1 and status = 'waiting_review'`, proposalID)
				LogEvent(ctx, pool, "", chainID, proposalID, "reviewed", "operator",
					firstNonEmpty(note, map[bool]string{true: "You continued the chain.", false: "You stopped the chain here."}[cont]), map[string]any{"continue": cont})
				return nil
			}
		}
	}
	return Conflict("This step's result is not ready for review yet.")
}

// Undo reverses a carried out step where that is possible, and otherwise
// says why not.
func Undo(ctx context.Context, pool *pgxpool.Pool, proposalID string) (string, error) {
	p, err := loadProposal(ctx, pool, proposalID)
	if err != nil {
		return "", ErrNotFound
	}
	var undo string
	_ = pool.QueryRow(ctx, `select coalesce(undo_ref, '') from lead_proposals where id = $1`, proposalID).Scan(&undo)
	line := ""
	switch {
	case p.Status == "undone":
		return "", Conflict("It is already undone.")
	case p.Status == "pending" || p.Status == "accepted":
		return "", Conflict("Nothing has run yet; deny it instead.")
	case undo == "cancel_job":
		tag, err := pool.Exec(ctx, `update jobs set status = 'cancelled', finished_at = now(), error = 'cancelled: you undid the lead''s step'
			where id = $1 and status = 'queued'`, p.JobID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			a, _ := Find(p.Action)
			return "", Conflict("Its job already started, so the spend is final. " + a.Undo)
		}
		line = "Its job was cancelled before it started; nothing was spent."
	case strings.HasPrefix(undo, "remove_item:"):
		if _, err := portfolio.RemoveItem(ctx, pool, strings.TrimPrefix(undo, "remove_item:"), "user"); err != nil {
			return "", Conflict("It could not be removed: " + err.Error())
		}
		line = "Removed from the list again."
	case strings.HasPrefix(undo, "undo_token:"):
		if _, err := portfolio.Undo(ctx, pool, strings.TrimPrefix(undo, "undo_token:")); err != nil {
			return "", Conflict("The undo window has passed: " + err.Error())
		}
		line = "Put back as it was."
	case strings.HasPrefix(undo, "dismiss:"):
		if _, err := notify.Resolve(ctx, pool, strings.TrimPrefix(undo, "dismiss:")); err != nil {
			return "", err
		}
		line = "The prompt was dismissed."
	case undo == "reopen":
		if _, err := signoff.Decide(ctx, pool, signoff.Reopen, []string{param(p.Params, "target_id")}, "you"); err != nil {
			return "", Conflict("It could not be reopened: " + err.Error())
		}
		line = "The Research approvals decision was reopened."
	default:
		a, _ := Find(p.Action)
		return "", Conflict("This step cannot be undone here. " + a.Undo)
	}
	if _, err := pool.Exec(ctx, `update lead_proposals set status = 'undone', result_line = $2 where id = $1`, proposalID, line); err != nil {
		return "", err
	}
	LogEvent(ctx, pool, "", p.ChainID, proposalID, "undone", "operator", line, nil)
	return line, nil
}

// Sweep expires pending chains past their expiry, starts accepted chains
// whose run was not created, and keeps running chains in step with their
// workflow run.
func Sweep(ctx context.Context, pool *pgxpool.Pool, eng Engine, now time.Time) error {
	rows, err := pool.Query(ctx, `update lead_chains set status = 'expired', decided_by = 'system', decided_at = $1
		where status = 'pending' and expires_at <= $1 returning id::text`, now)
	if err != nil {
		return err
	}
	var expired []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			expired = append(expired, id)
		}
	}
	rows.Close()
	for _, id := range expired {
		_, _ = pool.Exec(ctx, `update lead_proposals set status = 'expired' where chain_id = $1 and status in ('pending', 'accepted')`, id)
		LogEvent(ctx, pool, "", id, "", "expired", "system", "Not decided within its expiry; it will never run.", nil)
		NotifyChain(ctx, pool, id)
	}
	rows, err = pool.Query(ctx, `select id::text from lead_chains where status in ('accepted', 'partly_accepted') and workflow_run_id is null`)
	if err == nil {
		var ids []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			if err := startChain(ctx, pool, eng, id); err != nil {
				log.Printf("lead: start chain %s: %v", id, err)
			}
		}
	}
	return syncRunning(ctx, pool, eng)
}

// syncRunning mirrors each running chain's workflow run onto the chain and
// its review steps.
func syncRunning(ctx context.Context, pool *pgxpool.Pool, eng Engine) error {
	rows, err := pool.Query(ctx, `select c.id::text, c.status, w.id::text, w.status from lead_chains c join workflow_runs w on w.id = c.workflow_run_id
		where c.status in ('running', 'waiting_review', 'accepted', 'partly_accepted')`)
	if err != nil {
		return err
	}
	type cr struct{ id, status, run, wstatus string }
	var list []cr
	for rows.Next() {
		var c cr
		if rows.Scan(&c.id, &c.status, &c.run, &c.wstatus) == nil {
			list = append(list, c)
		}
	}
	rows.Close()
	for _, c := range list {
		next := c.status
		switch c.wstatus {
		case workflow.RunDone:
			next = "done"
			var failed int
			_ = pool.QueryRow(ctx, `select count(*)::int from lead_proposals where chain_id = $1 and status = 'failed'`, c.id).Scan(&failed)
			if failed > 0 {
				next = "failed"
			}
		case workflow.RunFailed:
			next = "failed"
		case workflow.RunRejected:
			next = "cancelled"
			_, _ = pool.Exec(ctx, `update lead_proposals set status = 'skipped', result_line = 'Skipped: you stopped the chain at a review.'
				where chain_id = $1 and status = 'accepted'`, c.id)
		case workflow.RunWaitingGate:
			next = "waiting_review"
		case workflow.RunRunning:
			next = "running"
		}
		if eng != nil && (c.wstatus == workflow.RunWaitingGate || c.wstatus == workflow.RunRunning) {
			markReviews(ctx, pool, eng, c.id, c.run)
		}
		if next != c.status {
			if _, err := pool.Exec(ctx, `update lead_chains set status = $2 where id = $1 and status = $3`, c.id, next, c.status); err == nil {
				switch next {
				case "done", "failed", "cancelled":
					LogEvent(ctx, pool, "", c.id, "", "result", "system", "The chain ended: "+next+".", map[string]any{"status": next})
				}
				NotifyChain(ctx, pool, c.id)
			}
		}
	}
	return nil
}

// markReviews sets the step before an open review gate to waiting_review.
func markReviews(ctx context.Context, pool *pgxpool.Pool, eng Engine, chainID, runID string) {
	st := eng.Store()
	srs, err := st.StageRuns(ctx, runID)
	if err != nil {
		return
	}
	gates, err := st.GatesForRun(ctx, runID)
	if err != nil {
		return
	}
	for _, g := range gates {
		if g.Status != workflow.GateOpen && g.Status != workflow.GateExpired {
			continue
		}
		for _, sr := range srs {
			if sr.ID != g.StageRunID || !strings.HasPrefix(sr.Stage, "review_") {
				continue
			}
			var seq int
			fmt.Sscanf(strings.TrimPrefix(sr.Stage, "review_"), "%d", &seq)
			tag, _ := pool.Exec(ctx, `update lead_proposals set status = 'waiting_review' where chain_id = $1 and seq = $2 and status = 'done'`, chainID, seq)
			if tag.RowsAffected() == 1 {
				LogEvent(ctx, pool, "", chainID, "", "gated", "system", fmt.Sprintf("Step %d's result is ready for your review.", seq), nil)
				NotifyChain(ctx, pool, chainID)
			}
		}
	}
}
