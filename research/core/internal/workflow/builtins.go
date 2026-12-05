package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

func timeHours(h int) time.Duration { return time.Duration(h) * time.Hour }

// agentRunIDs lists the agent runs of the named stages that finished.
func agentRunIDs(c *tickCtx, stages ...string) []string {
	var ids []string
	for _, name := range stages {
		for _, list := range c.v.rows[name] {
			if len(list) == 0 {
				continue
			}
			if sr := list[len(list)-1]; sr.Status == StageDone && sr.AgentRunID != "" {
				ids = append(ids, sr.AgentRunID)
			}
		}
	}
	return ids
}

// builtinScore scores the run's evidence: every agent run of the research
// fan-out and the Contrarian, through the live scorer.
func builtinScore(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	var stages []string
	for _, s := range c.def.Stages {
		if s.Type == TypeFanOut || s.Type == TypeAgent {
			stages = append(stages, s.Name)
		}
	}
	rows, err := e.store.EvidenceForRuns(ctx, agentRunIDs(c, stages...))
	if err != nil {
		return nil, err
	}
	res := scoring.Score(rows)
	out := toMap(res)
	out["evidence_rows"] = len(rows)
	return out, nil
}

// builtinCommit writes the report: the synthesis output with the score,
// against the subject, and moves the subject to researched. The insert is
// keyed on the synthesis run, so a re-run finds its own row.
func builtinCommit(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	report := asMap(c.run.State["synthesis"])
	if report == nil {
		return nil, fmt.Errorf("%w: no synthesis output to commit", ErrValidation)
	}
	ids := agentRunIDs(c, "synthesis")
	if len(ids) == 0 {
		return nil, errors.New("no synthesis run recorded")
	}
	subjectID := c.run.SubjectID
	if subjectID == "" {
		if c.run.Subject == nil {
			return nil, errors.New("run has no subject")
		}
		id, err := e.store.UpsertSubject(ctx, c.run.Subject)
		if err != nil {
			return nil, err
		}
		subjectID = id
	}
	var score *scoring.Result
	if m := asMap(c.run.State["score"]); m != nil {
		var s scoring.Result
		if f, ok := number(m["total"]); ok {
			s.Total = f
			s.Version = str(m["version"])
			s.Penalty, _ = number(m["penalty"])
			if rr, ok := number(m["risk_rows"]); ok {
				s.RiskRows = int(rr)
			}
			s.Components = map[string]scoring.ComponentResult{}
			for k, v := range asMap(m["components"]) {
				cm := asMap(v)
				var cr scoring.ComponentResult
				cr.Points, _ = number(cm["points"])
				cr.Max, _ = number(cm["max"])
				cr.Support, _ = number(cm["support"])
				cr.Contra, _ = number(cm["contra"])
				cr.Coverage, _ = number(cm["coverage"])
				if r, ok := number(cm["rows"]); ok {
					cr.Rows = int(r)
				}
				cr.Why = str(cm["why"])
				s.Components[k] = cr
			}
			score = &s
		}
	}
	id, err := e.store.InsertReport(ctx, ReportRow{SubjectID: subjectID, RunID: ids[0], Report: report, Score: score})
	if err != nil {
		return nil, err
	}
	if err := e.store.SetSubjectStatus(ctx, subjectID, "researched"); err != nil {
		return nil, err
	}
	out := map[string]any{"report_id": id, "subject_id": subjectID}
	if score != nil {
		out["score"] = score.Total
		payload := map[string]any{"score": score.Total, "score_total": score.Total, "version": score.Version, "subject_id": subjectID,
			"subject_name": subjectName(c.run.Subject), "direction": str(report["direction"]), "workflow_run_id": c.run.ID}
		if conf, ok := number(report["confidence"]); ok {
			payload["confidence"] = conf
		}
		e.store.Emit(ctx, events.ActorSynthesis, events.Synthesised, "report.scored", "report", id, payload)
	}
	return out, nil
}

// builtinRetroSummary is the improve workflow's first stage: the retro
// metrics over the 30-day outcomes, whole and by split, for the proposer.
func builtinRetroSummary(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	graded, err := e.store.RetroOutcomes(ctx, 30)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"horizon_days": 30, "outcomes": len(graded), "metrics": toMap(retro.Metrics(graded))}
	if items, err := e.store.EvalItems(ctx, settingString(c.settings, "eval_set_tag")); err == nil {
		train, held := SplitItems(items)
		out["train_items"], out["heldout_items"] = len(train), len(held)
	}
	out["score_version"] = scoring.Version
	out["weights"] = scoring.Weights
	return out, nil
}

// builtinPropose records proposals. In the improve workflow it writes the
// proposer's one proposal, or passes through the proposal the run started
// with. In the weekly watch it writes one proposal per approved analyst
// item, source watch, each to be started as its own improve run.
func builtinPropose(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	if c.run.Name == "weekly_watch" {
		var ids []any
		for _, raw := range toList(asMap(c.run.State["analyst"])["proposals"]) {
			m := asMap(raw)
			p, err := proposalFrom(m, "watch", c.run.ID)
			if err != nil {
				continue
			}
			created, err := e.store.CreateProposal(ctx, p)
			if err != nil {
				return nil, err
			}
			e.emitProposed(ctx, ActorWorkflow, *c.run, created)
			ids = append(ids, created.ID)
		}
		return map[string]any{"proposal_ids": ids, "count": len(ids)}, nil
	}
	if c.run.ProposalID != "" {
		p, err := e.store.GetProposal(ctx, c.run.ProposalID)
		if err != nil {
			return nil, err
		}
		return p.Map(), nil
	}
	p, err := proposalFrom(asMap(c.run.State["proposer"]), "retro", c.run.ID)
	if err != nil {
		return nil, err
	}
	created, err := e.store.CreateProposal(ctx, p)
	if err != nil {
		return nil, err
	}
	if err := e.store.SetRunProposal(ctx, c.run.ID, created.ID); err != nil {
		return nil, err
	}
	e.emitProposed(ctx, ActorWorkflow, *c.run, created)
	c.run.ProposalID = created.ID
	created.ImproveRunID = c.run.ID
	_ = e.store.UpdateProposal(ctx, created)
	return created.Map(), nil
}

// proposalFrom turns an agent's proposal object into a row, refusing one
// without a known primary metric.
func proposalFrom(m map[string]any, source, runID string) (Proposal, error) {
	if m == nil {
		return Proposal{}, fmt.Errorf("%w: no proposal", ErrValidation)
	}
	p := Proposal{RunID: runID, Source: source, Title: str(m["title"]), Rationale: str(m["rationale"]), Metric: str(m["metric"]),
		ChangeKind: str(m["change_kind"]), Scope: asMap(m["scope"])}
	p.ExpectedDelta, _ = number(m["expected_delta"])
	if strings.TrimSpace(p.Title) == "" {
		return p, fmt.Errorf("%w: proposal has no title", ErrValidation)
	}
	if !KnownMetric(p.Metric) {
		return p, fmt.Errorf("%w: proposal metric %q is not one the eval measures", ErrValidation, p.Metric)
	}
	switch p.ChangeKind {
	case "", "weights", "scorer", "prompt", "code":
	default:
		return p, fmt.Errorf("%w: unknown change kind %q", ErrValidation, p.ChangeKind)
	}
	return p, nil
}

// builtinEval is the eval gate. A weight or scorer change is rescored in Go
// on the held-out half; a prompt or code change goes to the replay hook,
// and without one the verdict is replay-pending. Either way the verdict is
// recorded on the proposal and the PR stage labels a failure.
func builtinEval(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	p := e.runProposal(ctx, c)
	setTag := settingString(c.settings, "eval_set_tag")
	var res EvalResult
	switch p.ChangeKind {
	case "weights", "scorer":
		items, err := e.store.EvalItems(ctx, setTag)
		if err != nil {
			return nil, err
		}
		res = EvaluateRescore(items, p)
	default:
		var r *EvalResult
		if e.deps.ReplayEval != nil {
			var err error
			if r, err = e.deps.ReplayEval(ctx, p, *c.run); err != nil {
				return nil, err
			}
		}
		if r != nil {
			if r.Verdict == VerdictReplayPending {
				res = *r // the hook queued what it needs and says why
			} else {
				res = ApplyPassRule(*r)
			}
			res.Kind = "replay"
		} else {
			res = EvalResult{Kind: "replay", Verdict: VerdictReplayPending, Primary: p.Metric, Expected: p.ExpectedDelta,
				Reasons: []string{"prompt and code changes need the worker's replay mode, not built yet"}}
		}
	}
	if res.Verdict != VerdictReplayPending {
		id, err := e.store.RecordEval(ctx, p.ID, setTag, res)
		if err != nil {
			return nil, err
		}
		if p.ID != "" {
			p.EvalRunID = id
		}
	}
	if p.ID != "" {
		p.EvalVerdict = res.Verdict
		_ = e.store.UpdateProposal(ctx, p)
	}
	return res.Map(), nil
}

// builtinWatchFetch fetches each configured URL, compares the body hash
// with the last one seen and stores a diff for every change. A URL that
// fails is reported, not fatal.
func builtinWatchFetch(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error) {
	var changed, errs []any
	checked := 0
	for _, raw := range toList(st.Config["urls"]) {
		m := asMap(raw)
		u, label := str(m["url"]), str(m["label"])
		if u == "" {
			continue
		}
		body, err := e.deps.Fetch(ctx, u)
		if err != nil {
			errs = append(errs, map[string]any{"url": u, "label": label, "error": err.Error()})
			continue
		}
		checked++
		hash := hashOf(body)
		oldHash, oldBody, err := e.store.WatchLast(ctx, u)
		if err != nil {
			return nil, err
		}
		isChanged := hash != oldHash
		diff := ""
		if isChanged {
			diff = LineDiff(oldBody, string(body), 200)
		}
		if err := e.store.WatchRecord(ctx, u, label, hash, string(body), diff, c.run.ID, isChanged, e.now()); err != nil {
			return nil, err
		}
		if isChanged {
			changed = append(changed, map[string]any{"url": u, "label": label, "first_seen": oldHash == "", "diff": truncate(diff, 20000)})
		}
	}
	return map[string]any{"checked": checked, "changed": changed, "errors": errs}, nil
}

// LineDiff is a small added and removed line listing, capped at max lines:
// enough for the analyst to read what a changelog gained.
func LineDiff(old, cur string, max int) string {
	oldSet := map[string]int{}
	for _, l := range strings.Split(old, "\n") {
		oldSet[l]++
	}
	curSet := map[string]int{}
	for _, l := range strings.Split(cur, "\n") {
		curSet[l]++
	}
	var out []string
	for _, l := range strings.Split(cur, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if oldSet[l] > 0 {
			oldSet[l]--
			continue
		}
		out = append(out, "+ "+l)
		if len(out) >= max {
			return strings.Join(out, "\n") + "\n(truncated)"
		}
	}
	for _, l := range strings.Split(old, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if curSet[l] > 0 {
			curSet[l]--
			continue
		}
		out = append(out, "- "+l)
		if len(out) >= max {
			return strings.Join(out, "\n") + "\n(truncated)"
		}
	}
	return strings.Join(out, "\n")
}

func settingString(settings map[string]any, key string) string {
	v, ok := settings[key]
	if !ok || v == nil {
		return ""
	}
	return str(v)
}

// emitProposed puts a written proposal on the tape.
func (e *Engine) emitProposed(ctx context.Context, actor string, run Run, p Proposal) {
	e.emitOn(ctx, actor, events.Proposed, "workflow.proposed", "proposal", p.ID, run, map[string]any{
		"title": p.Title, "metric": p.Metric, "expected_delta": p.ExpectedDelta, "change_kind": p.ChangeKind, "source": p.Source})
}
