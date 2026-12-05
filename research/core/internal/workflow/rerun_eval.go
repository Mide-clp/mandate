package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

// The replay eval for prompt and code proposals (Deps.ReplayEval).
//
// The worker's eval_replay job (worker/worker/evals.py) scores the frozen
// eval set from recorded replies, with no AI call, and writes one
// eval_runs row of kind replay with no verdict: its prompt_hash is the hash
// of the prompts and schemas that worker runs, and its metrics carry one
// item per case (the claim rows, the direction call, the outcome). This
// hook compares two such rows: the proposal's (scope.prompt_hash) against
// the newest run of any other prompt set (what is live). Scores come from
// the Go scorer over each item's claim rows, so the replay measures with
// the same rule as the retro; ApplyPassRule then judges it.
//
// When a row is missing the hook queues the worker job and answers
// replay-pending with the reason. A run for the proposal's own prompts
// exists only when a worker running them has recorded replies for them;
// recording needs an AI service, which this never calls.

// DefaultEvalSet is the set the replay reads when the proposal names none.
const DefaultEvalSet = "base-v1"

// replayItem is one case of a worker replay run.
type replayItem struct {
	Slug             string        `json:"slug"`
	Status           string        `json:"status"`
	Rows             []scoring.Row `json:"-"`
	RawRows          []replayRow   `json:"rows"`
	ExcessReturnPct  *float64      `json:"excess_return_pct"`
	Brier            *float64      `json:"brier"`
	DirectionCorrect *bool         `json:"direction_correct"`
	Metrics          struct {
		CostUSD float64 `json:"cost_usd"`
	} `json:"metrics"`
}

type replayRow struct {
	Component   string `json:"component"`
	Reliability string `json:"reliability"`
	Supports    bool   `json:"supports"`
}

type replayRun struct {
	ID         string
	PromptHash string
	Items      []replayItem
	Pending    int
}

func latestReplayRun(ctx context.Context, pool *pgxpool.Pool, setTag, where string, arg string) (*replayRun, error) {
	var r replayRun
	var metrics []byte
	err := pool.QueryRow(ctx, `select id::text, prompt_hash, coalesce(metrics, '{}'::jsonb) from eval_runs
		where kind = 'replay' and verdict is null and prompt_hash is not null and set_tag = $1 and `+where+`
		order by created_at desc limit 1`, setTag, arg).Scan(&r.ID, &r.PromptHash, &metrics)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var body struct {
		Items []replayItem `json:"items"`
	}
	if err := json.Unmarshal(metrics, &body); err != nil {
		return nil, fmt.Errorf("eval run %s: %w", r.ID, err)
	}
	for _, it := range body.Items {
		if it.Status != "scored" {
			r.Pending++
			continue
		}
		for _, row := range it.RawRows {
			it.Rows = append(it.Rows, scoring.Row{Component: row.Component, Reliability: row.Reliability, Supports: row.Supports})
		}
		r.Items = append(r.Items, it)
	}
	return &r, nil
}

// graded turns a run's items into the retro's graded rows, scored by the
// evidence axis.
func (r *replayRun) graded() []retro.Graded {
	out := make([]retro.Graded, 0, len(r.Items))
	for _, it := range r.Items {
		s := scoring.Score(it.Rows).Total
		out = append(out, retro.Graded{ReportID: it.Slug, HorizonDays: 30, Score: &s, ExcessReturnPct: it.ExcessReturnPct,
			Brier: it.Brier, DirectionCorrect: it.DirectionCorrect, CostUSD: it.Metrics.CostUSD})
	}
	return out
}

// queueReplay queues one eval_replay job for the set and prompt hash
// unless one is already queued or running.
func queueReplay(ctx context.Context, pool *pgxpool.Pool, setTag, promptHash, proposalID string) error {
	subject, _ := json.Marshal(map[string]any{"set_tag": setTag, "prompt_hash": promptHash, "proposal_id": proposalID})
	_, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority)
		select 'eval_replay', $1::jsonb, 1
		where not exists (select 1 from jobs where kind = 'eval_replay' and status in ('queued', 'running')
		                  and subject->>'set_tag' = $2 and coalesce(subject->>'prompt_hash', '') = $3)`, subject, setTag, promptHash)
	return err
}

// ReplayEvalFrom is the Deps.ReplayEval hook on the database.
func ReplayEvalFrom(pool *pgxpool.Pool) func(ctx context.Context, p Proposal, run Run) (*EvalResult, error) {
	return func(ctx context.Context, p Proposal, run Run) (*EvalResult, error) {
		setTag := str(p.Scope["set_tag"])
		if setTag == "" {
			setTag = DefaultEvalSet
		}
		pending := func(reason string) *EvalResult {
			return &EvalResult{Kind: "replay", Verdict: VerdictReplayPending, Primary: p.Metric, Expected: p.ExpectedDelta, Reasons: []string{reason}}
		}
		want := str(p.Scope["prompt_hash"])
		if want == "" {
			return pending("the proposal names no prompt_hash (the hash of the prompts it would ship), so there is nothing to replay"), nil
		}
		cand, err := latestReplayRun(ctx, pool, setTag, "prompt_hash = $2", want)
		if err != nil {
			return nil, err
		}
		if cand == nil {
			if err := queueReplay(ctx, pool, setTag, want, p.ID); err != nil {
				return nil, err
			}
			return pending(fmt.Sprintf("no replay of %s on the prompts %s yet; a replay job is queued. Replies for changed prompts must be recorded first, which needs an AI service", setTag, want)), nil
		}
		base, err := latestReplayRun(ctx, pool, setTag, "prompt_hash <> $2", want)
		if err != nil {
			return nil, err
		}
		if base == nil {
			if err := queueReplay(ctx, pool, setTag, "", p.ID); err != nil {
				return nil, err
			}
			return pending(fmt.Sprintf("no baseline replay of %s on other prompts yet; a replay job is queued", setTag)), nil
		}
		res := EvalResult{Kind: "replay", Primary: p.Metric, Expected: p.ExpectedDelta, Items: len(cand.Items),
			Baseline: retro.Metrics(base.graded()), Candidate: retro.Metrics(cand.graded())}
		// CostUSD stays 0: a replay spends nothing (the recorded replies were
		// paid for when recorded). Cases still waiting for replies recorded
		// for these prompts are not items, so the pass rule's item floor
		// counts only what was measured.
		return &res, nil
	}
}
