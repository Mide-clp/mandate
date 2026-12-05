package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/core/internal/themes"
	"github.com/mide-clp/mandate/research/core/internal/validated"
	"github.com/mide-clp/mandate/research/core/internal/workflow"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// Applier carries out accepted steps for the workflow engine (the
// lead_apply builtin). Every step it runs is a proposal the operator
// accepted, or one of a type the operator switched to accept itself; it
// checks that again, refuses anything outside the allowlist (tier 3) and
// only ever calls Mandate's own queue and action functions. Spending
// steps queue jobs that pay from their stage's budget and wait for it.
type Applier struct {
	Pool *pgxpool.Pool
	// Refresher prices a watchlist add; nil uses the shared one.
	Refresher *prices.Refresher
}

var _ workflow.LeadApplier = (*Applier)(nil)

// Held is the kill switch, Pause everything and the lead's own switch.
func (a *Applier) Held(ctx context.Context, step map[string]any) string {
	if controls.Halted(ctx, a.Pool) {
		return "everything is stopped or paused; it starts when you resume"
	}
	if !knobs.Bool(ctx, a.Pool, "lead_enabled") {
		return "the lead is switched off; it starts when you switch it on"
	}
	return ""
}

// proposal is the row a step carries out.
type proposal struct {
	ID, ChainID, Action, Status, SubjectID, ThemeID, JobID, Line string
	Params                                                       map[string]any
	Auto                                                         bool
	Seq                                                          int
	Label                                                        string
}

func loadProposal(ctx context.Context, q Querier, id string) (*proposal, error) {
	var p proposal
	err := q.QueryRow(ctx, `select p.id::text, p.chain_id::text, p.action_type, p.status, coalesce(p.subject_id::text, ''), coalesce(p.theme_id::text, ''),
			coalesce(p.job_id::text, ''), coalesce(p.result_line, ''), p.params, p.auto_accepted, p.seq,
			coalesce((select coalesce(s.symbol, s.name, s.identifier) from subjects s where s.id = p.subject_id), (select t.name from themes t where t.id = p.theme_id), '')
		from lead_proposals p where p.id = $1`, id).
		Scan(&p.ID, &p.ChainID, &p.Action, &p.Status, &p.SubjectID, &p.ThemeID, &p.JobID, &p.Line, &p.Params, &p.Auto, &p.Seq, &p.Label)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("no proposal %s", id)
	}
	return &p, err
}

// Apply carries a step out once. A step that already queued its job (a
// crash between the queue and the stage's checkpoint) answers with that
// job, so nothing is queued twice.
func (a *Applier) Apply(ctx context.Context, step map[string]any) (workflow.LeadStep, error) {
	pid, _ := step["proposal_id"].(string)
	p, err := loadProposal(ctx, a.Pool, pid)
	if err != nil {
		return workflow.LeadStep{}, err
	}
	if p.JobID != "" {
		return workflow.LeadStep{JobID: p.JobID, Line: p.Line}, nil
	}
	switch p.Status {
	case "done":
		return workflow.LeadStep{Done: true, Line: p.Line}, nil
	case "accepted", "queued", "running":
	default:
		return workflow.LeadStep{}, fmt.Errorf("the step is %s, not accepted; nothing was run", p.Status)
	}
	act, err := Find(p.Action)
	if err != nil {
		a.finish(ctx, p, "failed", "", "Refused: "+err.Error(), "")
		return workflow.LeadStep{}, err
	}
	if act.Heavy && act.Target == TargetAsset {
		why, verr := validated.Reason(ctx, a.Pool, p.SubjectID)
		if verr != nil {
			return workflow.LeadStep{}, verr
		}
		if why == "" {
			err := errors.New("the asset is no longer validated, so the lead does not spend on it")
			a.finish(ctx, p, "failed", "", err.Error(), "")
			return workflow.LeadStep{}, err
		}
	}
	res, err := a.do(ctx, act, p)
	if err != nil {
		a.finish(ctx, p, "failed", "", "Failed: "+oneLine(err.Error(), 300), "")
		return workflow.LeadStep{}, err
	}
	if res.jobID != "" {
		_, _ = a.Pool.Exec(ctx, `update jobs set queued_by = 'lead' where id = $1 and queued_by is distinct from 'lead'`, res.jobID)
		a.finish(ctx, p, "queued", res.jobID, res.line, res.undo)
		return workflow.LeadStep{JobID: res.jobID, Line: res.line}, nil
	}
	a.finish(ctx, p, "done", "", res.line, res.undo)
	return workflow.LeadStep{Done: true, Line: res.line, Output: map[string]any{"action": p.Action}}, nil
}

// Poll follows a queued job to its end.
func (a *Applier) Poll(ctx context.Context, step map[string]any, jobID string) (workflow.LeadStep, error) {
	pid, _ := step["proposal_id"].(string)
	p, err := loadProposal(ctx, a.Pool, pid)
	if err != nil {
		return workflow.LeadStep{}, err
	}
	var status, jerr string
	var deferrals int
	if err := a.Pool.QueryRow(ctx, `select status, coalesce(error, ''), coalesce(deferrals, 0) from jobs where id = $1`, jobID).Scan(&status, &jerr, &deferrals); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			a.finish(ctx, p, "failed", jobID, "Its job is gone from the queue.", "")
			return workflow.LeadStep{JobID: jobID, Failed: true, Line: "its job is gone from the queue"}, nil
		}
		return workflow.LeadStep{}, err
	}
	switch status {
	case "done":
		line := a.resultLine(ctx, p, jobID)
		if p.Status != "done" && p.Status != "waiting_review" {
			a.finish(ctx, p, "done", jobID, line, "")
		}
		return workflow.LeadStep{JobID: jobID, Done: true, Line: line, Output: map[string]any{"job_status": status}}, nil
	case "failed", "cancelled":
		line := "Its job " + status + firstNonEmpty(": "+oneLine(jerr, 200), "")
		if jerr == "" {
			line = "Its job " + status + "."
		}
		a.finish(ctx, p, "failed", jobID, line, "")
		return workflow.LeadStep{JobID: jobID, Failed: true, Line: line}, nil
	case "running":
		if p.Status != "running" {
			a.finish(ctx, p, "running", jobID, "Running now.", "")
		}
	}
	return workflow.LeadStep{JobID: jobID}, nil
}

// resultLine says what a finished job produced.
func (a *Applier) resultLine(ctx context.Context, p *proposal, jobID string) string {
	switch p.Action {
	case "research", "signoff_approve":
		var dir, word string
		if err := a.Pool.QueryRow(ctx, `select coalesce(r.direction, ''), coalesce(r.value_word, '') from reports r join jobs j on j.subject_id = r.subject_id
			where j.id = $1 and r.created_at >= j.created_at order by r.created_at desc limit 1`, jobID).Scan(&dir, &word); err == nil {
			return fmt.Sprintf("Deep dive done: %s, %s.", firstNonEmpty(dir, "no direction"), firstNonEmpty(word, "no value word"))
		}
		return "Deep dive done."
	case "thesis_rebuild":
		var ver int
		if err := a.Pool.QueryRow(ctx, `select version from thesis where subject_id = $1 and status = 'proposed' order by created_at desc limit 1`, p.SubjectID).Scan(&ver); err == nil {
			return fmt.Sprintf("Thesis version %d waits for you to accept or reject.", ver)
		}
		return "Thesis build done."
	case "book_review":
		return "Book review written."
	}
	return "Done."
}

func (a *Applier) finish(ctx context.Context, p *proposal, status, jobID, line, undo string) {
	_, _ = a.Pool.Exec(ctx, `update lead_proposals set status = $2, job_id = coalesce(nullif($3, '')::uuid, job_id), result_line = nullif($4, ''),
		undo_ref = coalesce(nullif($5, ''), undo_ref) where id = $1`, p.ID, status, jobID, line, undo)
	kind := map[string]string{"queued": "queued", "running": "started", "done": "result", "failed": "result"}[status]
	if kind != "" {
		LogEvent(ctx, a.Pool, "", p.ChainID, p.ID, kind, "system", line, map[string]any{"status": status, "job_id": jobID})
	}
	p.Status = status
}

type applied struct {
	jobID, line, undo string
}

func param(p map[string]any, k string) string {
	s, _ := p[k].(string)
	return strings.TrimSpace(s)
}

// do runs one allowlisted action through Mandate's own functions.
func (a *Applier) do(ctx context.Context, act Action, p *proposal) (applied, error) {
	ref := a.Refresher
	switch act.Type {
	case "research":
		res, err := portfolio.QueueDeepDive(ctx, a.Pool, p.SubjectID, "lead", "mandate")
		if errors.Is(err, portfolio.ErrAlreadyQueued) && res != nil && res.Job != nil {
			return applied{jobID: res.Job.ID, line: "A deep dive was already in the queue; following it."}, nil
		}
		if err != nil {
			return applied{}, err
		}
		return applied{jobID: res.Job.ID, line: "Deep dive queued; it pays from the Deep research budget.", undo: "cancel_job"}, nil
	case "thesis_rebuild":
		id, err := portfolio.QueueThesisBuild(ctx, a.Pool, portfolio.ThesisBuildRequest{SubjectID: p.SubjectID, RebuildOf: param(p.Params, "rebuild_of"),
			UserReason: param(p.Params, "reason"), Trigger: "lead"})
		if err != nil {
			return applied{}, err
		}
		return applied{jobID: id, line: "Thesis rebuild queued as a proposal; it pays from the Portfolio jobs budget.", undo: "cancel_job"}, nil
	case "thesis_accept":
		err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error { return portfolio.AcceptThesis(ctx, tx, param(p.Params, "target_id")) })
		if err != nil {
			return applied{}, err
		}
		return applied{line: "The waiting thesis version is now the active one."}, nil
	case "thesis_reject":
		err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
			return portfolio.RejectThesis(ctx, tx, param(p.Params, "target_id"), firstNonEmpty(param(p.Params, "reason"), "rejected after the lead's proposal"))
		})
		if err != nil {
			return applied{}, err
		}
		return applied{line: "The waiting thesis version was rejected."}, nil
	case "watchlist_add":
		if ref == nil {
			ref = prices.Shared(a.Pool)
		}
		it, err := portfolio.AddItem(ctx, a.Pool, ref, portfolio.AddItemInput{WatchlistID: param(p.Params, "list_id"), SubjectID: p.SubjectID,
			Actor: "user", Note: "Added after you accepted the lead's proposal."})
		if err != nil {
			return applied{}, err
		}
		return applied{line: "Added to " + param(p.Params, "list_name") + ".", undo: "remove_item:" + it.ID}, nil
	case "watchlist_remove":
		var item string
		if err := a.Pool.QueryRow(ctx, `select id::text from watchlist_items where watchlist_id = $1 and subject_id = $2`, param(p.Params, "list_id"), p.SubjectID).Scan(&item); err != nil {
			return applied{}, errors.New("it is no longer on that list")
		}
		t, err := portfolio.RemoveItem(ctx, a.Pool, item, "user")
		if err != nil {
			return applied{}, err
		}
		return applied{line: "Removed from " + param(p.Params, "list_name") + ".", undo: "undo_token:" + t.Token}, nil
	case "idea_accept":
		if ref == nil {
			ref = prices.Shared(a.Pool)
		}
		var sid string
		if err := a.Pool.QueryRow(ctx, `select subject_id::text from watchlist_items where id = $1`, param(p.Params, "target_id")).Scan(&sid); err != nil {
			return applied{}, errors.New("the idea is no longer on Portfolio ideas")
		}
		it, err := portfolio.AddItem(ctx, a.Pool, ref, portfolio.AddItemInput{WatchlistID: param(p.Params, "list_id"), SubjectID: sid,
			Actor: "user", Note: "Accepted from Portfolio ideas after the lead's proposal."})
		if err != nil {
			return applied{}, err
		}
		return applied{line: "The idea is now on " + param(p.Params, "list_name") + ".", undo: "remove_item:" + it.ID}, nil
	case "idea_dismiss":
		t, err := portfolio.RemoveItem(ctx, a.Pool, param(p.Params, "target_id"), "mandate")
		if err != nil {
			return applied{}, err
		}
		return applied{line: "The idea was taken off Portfolio ideas.", undo: "undo_token:" + t.Token}, nil
	case "signoff_approve", "signoff_reject":
		d := signoff.Approve
		if act.Type == "signoff_reject" {
			d = signoff.Reject
		}
		outs, err := signoff.Decide(ctx, a.Pool, d, []string{param(p.Params, "target_id")}, "you")
		if err != nil {
			return applied{}, err
		}
		if len(outs) == 0 || !outs[0].OK {
			why := "nothing changed"
			if len(outs) > 0 && outs[0].Reason != "" {
				why = outs[0].Reason
			}
			return applied{}, errors.New(why)
		}
		if d == signoff.Approve {
			if outs[0].JobID != "" {
				return applied{jobID: outs[0].JobID, line: "Approved; its deep dive is queued under the Deep research budget.", undo: "reopen"}, nil
			}
			return applied{line: "Approved.", undo: "reopen"}, nil
		}
		return applied{line: "Passed in Research approvals.", undo: "reopen"}, nil
	case "theme_adopt":
		if _, err := themes.Adopt(ctx, a.Pool, p.ThemeID, "you"); err != nil {
			return applied{}, err
		}
		return applied{line: "Theme adopted; its thesis build is queued under the Portfolio jobs budget."}, nil
	case "theme_dismiss":
		if _, err := themes.Dismiss(ctx, a.Pool, p.ThemeID, "you", firstNonEmpty(param(p.Params, "reason"), "dismissed after the lead's proposal")); err != nil {
			return applied{}, err
		}
		return applied{line: "Theme dismissed."}, nil
	case "book_review":
		b, _ := json.Marshal(map[string]any{"portfolio_id": param(p.Params, "portfolio_id"), "trigger": "lead"})
		var id string
		if err := a.Pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, queued_by) values ('book_review', $1, 3, 'lead') returning id::text`, b).Scan(&id); err != nil {
			return applied{}, err
		}
		return applied{jobID: id, line: "Book review queued; it pays from the Portfolio jobs budget.", undo: "cancel_job"}, nil
	case "paper_open_prompt", "paper_close_prompt":
		return a.prompt(ctx, act, p)
	}
	return applied{}, fmt.Errorf("%w: %s has no runner", ErrUnknown, act.Type)
}

// prompt raises the operator's own open or close prompt. The lead never
// opens or closes a position: the prompt links to the book, where the
// operator decides size, entry and whether to act at all.
func (a *Applier) prompt(ctx context.Context, act Action, p *proposal) (applied, error) {
	key := "lead_prompt:" + p.ID
	title := "Open a paper position in " + firstNonEmpty(p.Label, "this asset") + "?"
	body := "The lead suggests it; you decide the size and entry on the book, or dismiss this."
	if act.Type == "paper_close_prompt" {
		title = "Close your paper position in " + firstNonEmpty(p.Label, "this asset") + "?"
		body = "The lead suggests closing it. Nothing closes on its own: close it on the book, or dismiss this."
		if r := param(p.Params, "reason"); r != "" {
			body = r + " " + body
		}
	} else {
		parts := []string{}
		if f, ok := p.Params["size_pct"].(float64); ok {
			parts = append(parts, fmt.Sprintf("suggested size about %.1f%% of the book", f))
		}
		if e := param(p.Params, "entry"); e != "" {
			parts = append(parts, "entry "+e)
		}
		if inv := param(p.Params, "invalidation"); inv != "" {
			parts = append(parts, "wrong if "+inv)
		}
		if len(parts) > 0 {
			body = strings.Join(parts, "; ") + ". " + body
		}
	}
	_, err := notify.Notify(ctx, a.Pool, notify.N{Kind: notify.LeadChain, Severity: notify.NeedsYou, Title: title, Body: body,
		Href: "/portfolio", SubjectID: p.SubjectID, Entity: "lead_prompt", EntityID: p.ID, DedupeKey: key,
		Payload: map[string]any{"proposal_id": p.ID, "action": act.Type, "params": p.Params}})
	if err != nil {
		return applied{}, err
	}
	return applied{line: "Your prompt is raised on the bell; the lead does not trade.", undo: "dismiss:" + key}, nil
}
