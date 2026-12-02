package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// FailedBackfill is what BackfillFailedRuns did (or, in a dry run, would do).
type FailedBackfill struct {
	Runs          int             `json:"runs"`           // runs with no ledger row looked at
	Priced        int             `json:"priced"`         // rows priced from the run's stored usage
	Estimated     int             `json:"estimated"`      // rows carrying the run's old figure as an estimate
	Skipped       int             `json:"skipped"`        // no usage and no figure: nothing to record
	PricedUSD     decimal.Decimal `json:"priced_usd"`     // the priced rows' sum
	EstimatedUSD  decimal.Decimal `json:"estimated_usd"`  // the estimated rows' sum
	ByStatus      map[string]int  `json:"by_status"`      // rows written per run status
	MissingBefore decimal.Decimal `json:"missing_before"` // sum(runs.cost_usd) over runs with no ledger row, before
}

// BackfillFailedRuns closes the gap the first backfill left: it ran once,
// over runs that stored a usage object or were SDK sessions, and the worker
// only wrote rows when a run closed normally, so failed, timed out and
// reaped runs kept a cost figure in runs.cost_usd with nothing in the
// ledger. For every run (any status) with no ledger row and a real model:
//
//   - a stored usage object is priced with the table (a normal priced row;
//     the run's cache is refreshed from it),
//   - else a cost figure on the run becomes one unpriced row carrying that
//     figure as its estimate (sdk_estimate_only for an SDK session,
//     legacy_run_cost otherwise); runs.cost_usd keeps the figure,
//   - else nothing (no call is known to have billed).
//
// Idempotent: a run that has a row is never visited again. Pass a
// transaction to dry run and roll back.
func BackfillFailedRuns(ctx context.Context, q DBTX, table *Table) (FailedBackfill, error) {
	out := FailedBackfill{ByStatus: map[string]int{}}
	var missing *string
	if err := q.QueryRow(ctx, `select sum(r.cost_usd)::text from runs r where r.model not like 'code:%'
		and not exists (select 1 from cost_ledger l where l.run_id = r.id)`).Scan(&missing); err != nil {
		return out, err
	}
	out.MissingBefore = mustDec(missing)
	rows, err := q.Query(ctx, `select r.id::text, r.job_id::text, r.bundle_id::text, r.subject_id::text, r.model, coalesce(r.provider, ''),
		coalesce(r.role, ''), r.prompt_version, r.status, r.started_at, r.cost_usd::text, r.turns, r.report->'usage', coalesce(r.loop, '')
		from runs r where r.model not like 'code:%'
		and not exists (select 1 from cost_ledger l where l.run_id = r.id) order by r.started_at`)
	if err != nil {
		return out, err
	}
	type src struct {
		id, job, bundle, subject, model, provider, role, pv, status, loop string
		started                                                           time.Time
		cost                                                              *string
		turns                                                             *int
		usage                                                             []byte
	}
	var srcs []src
	for rows.Next() {
		var s src
		var job, bundle, subject *string
		if err := rows.Scan(&s.id, &job, &bundle, &subject, &s.model, &s.provider, &s.role, &s.pv, &s.status, &s.started,
			&s.cost, &s.turns, &s.usage, &s.loop); err != nil {
			rows.Close()
			return out, err
		}
		s.job, s.bundle, s.subject = deref(job), deref(bundle), deref(subject)
		srcs = append(srcs, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, s := range srcs {
		out.Runs++
		provider := s.provider
		if provider == "" {
			provider = providerOfModel(s.model)
		}
		if provider == "" {
			out.Skipped++
			continue
		}
		var r Row
		figure := parseDec(s.cost)
		hasUsage := len(s.usage) > 0 && string(s.usage) != "null" && string(s.usage) != "{}"
		switch {
		case hasUsage:
			var usage map[string]any
			_ = json.Unmarshal(s.usage, &usage)
			r = PriceCall(provider, s.model, usage, s.started, table)
		case figure != nil && figure.IsPositive():
			reason := LegacyRunCost
			if s.loop == "claude_sdk" {
				reason = SDKEstimateOnly
			}
			r = Row{Provider: provider, Model: s.model, CalledAt: s.started.UTC(), Turn: 1, UnpricedReason: ptrS(reason)}
			r.UsageRaw, _ = json.Marshal(map[string]any{"run_cost_usd": figure.String(), "run_status": s.status,
				"note": "backfilled from the run's own cost figure: the run ended before its calls were written to the ledger"})
		default:
			out.Skipped++
			continue
		}
		if r.CostUSD == nil && r.EstimatedUSD == nil && figure != nil && figure.IsPositive() {
			e := *figure
			r.EstimatedUSD = &e
		}
		if s.turns != nil && *s.turns > 0 {
			r.Turn = *s.turns
		}
		r.Kind = kindOfRun(s.role, s.pv)
		r.RunID = ptrS(s.id)
		r.JobID = nilIfEmpty(s.job)
		r.BundleID = nilIfEmpty(s.bundle)
		r.SubjectID = nilIfEmpty(s.subject)
		if err := Insert(ctx, q, &r); err != nil {
			return out, fmt.Errorf("run %s: %w", s.id, err)
		}
		out.ByStatus[s.status]++
		if r.CostUSD != nil {
			out.Priced++
			out.PricedUSD = out.PricedUSD.Add(*r.CostUSD)
			if err := RefreshRunCache(ctx, q, s.id); err != nil {
				return out, err
			}
			if s.bundle != "" {
				if err := RefreshBundleCache(ctx, q, s.bundle); err != nil {
					return out, err
				}
			}
		} else {
			out.Estimated++
			if r.EstimatedUSD != nil {
				out.EstimatedUSD = out.EstimatedUSD.Add(*r.EstimatedUSD)
			}
		}
	}
	return out, nil
}
