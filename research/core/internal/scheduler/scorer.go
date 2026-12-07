package scheduler

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// ScoreReports runs until ctx ends, scoring every report that has no score
// yet: the evidence axis from the evidence rows of its run, the value axis
// from its stored valuation. Idempotent and versioned. Reports scored
// before the value axis existed get it only from the backfill (-value-backfill).
func ScoreReports(ctx context.Context, pool *pgxpool.Pool, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Verdict paused (or everything): finished reports wait unscored
			if controls.Stopped(ctx, pool, "verdict") {
				continue
			}
			if n, err := scoreOnce(ctx, pool); err != nil {
				log.Printf("scorer: %v", err)
			} else if n > 0 {
				log.Printf("scorer: scored %d report(s)", n)
			}
		}
	}
}

// ScoreOnce scores up to 20 unscored reports; the loop's one tick. A claim a
// researcher recorded twice counts once: a doubled risk claim took points
// off twice before.
func ScoreOnce(ctx context.Context, pool *pgxpool.Pool) (int, error) { return scoreOnce(ctx, pool) }

func scoreOnce(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `select id::text, run_id::text, coalesce(bundle_id::text, '') from reports where score_total is null order by created_at limit 20`)
	if err != nil {
		return 0, err
	}
	type pending struct{ id, runID, bundleID string }
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.runID, &p.bundleID); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, p)
	}
	rows.Close()
	n := 0
	for _, p := range todo {
		var ev pgx.Rows
		if p.bundleID != "" {
			ev, err = pool.Query(ctx, `select distinct on (coalesce(role, ''), coalesce(claim_id, id::text))
					coalesce(component, ''), coalesce(reliability, 'unknown'), supports, coalesce(claim, '') from evidence
				where run_id in (select id from runs where bundle_id = $1)
				order by coalesce(role, ''), coalesce(claim_id, id::text), created_at`, p.bundleID)
		} else {
			ev, err = pool.Query(ctx, `select distinct on (coalesce(role, ''), coalesce(claim_id, id::text))
					coalesce(component, ''), coalesce(reliability, 'unknown'), supports, coalesce(claim, '') from evidence where run_id = $1
				order by coalesce(role, ''), coalesce(claim_id, id::text), created_at`, p.runID)
		}
		if err != nil {
			return n, err
		}
		var rows []claimRow
		for ev.Next() {
			var r claimRow
			if err := ev.Scan(&r.Component, &r.Reliability, &r.Supports, &r.text); err != nil {
				ev.Close()
				return n, err
			}
			rows = append(rows, r)
		}
		ev.Close()
		in := oneFactOnce(rows)
		var kind string
		_ = pool.QueryRow(ctx, `select coalesce(s.kind, '') from reports r left join subjects s on s.id = r.subject_id where r.id = $1`, p.id).Scan(&kind)
		res := scoring.ScoreFor(kind, in)
		b, _ := json.Marshal(res)
		if _, err := pool.Exec(ctx, `update reports set score_total = $1, score_components = $2, score_version = $3, scored_at = now() where id = $4`,
			res.Total, b, res.Version, p.id); err != nil {
			return n, err
		}
		// The value axis, from the same report's stored valuation. A
		// failure here leaves the evidence axis written and the value for
		// the backfill; it never blocks the score.
		val, anchor, verr := ValueFor(ctx, pool, p.id, res)
		if verr == nil {
			verr = writeValue(ctx, func(ctx context.Context, sql string, args ...any) error {
				_, err := pool.Exec(ctx, sql, args...)
				return err
			}, p.id, val, anchor)
		}
		if verr != nil {
			log.Printf("scorer: value axis for report %s: %v", p.id, verr)
		}
		var subjectID, name, direction string
		var confidence, cost *float64
		_ = pool.QueryRow(ctx, `select coalesce(r.subject_id::text, ''), coalesce(s.name, ''), coalesce(r.direction, ''), r.confidence::float8, x.cost_usd::float8
			from reports r left join subjects s on s.id = r.subject_id left join runs x on x.id = r.run_id where r.id = $1`, p.id).
			Scan(&subjectID, &name, &direction, &confidence, &cost)
		payload := map[string]any{"score_total": res.Total, "score": res.Total, "version": res.Version, "subject_id": subjectID,
			"subject_name": name, "direction": direction, "cost_usd": cost, "bundle_id": p.bundleID}
		if verr == nil {
			payload["evidence"] = res.Total
			payload["value"] = val.Score
			payload["value_word"] = val.Word
			payload["value_band"] = val.Band
		}
		// Below the operator's promote_floor the find does not ask: the
		// narration fold closes its Needs you row on this flag.
		if floor := knobs.Int(ctx, pool, "promote_floor"); floor > 0 && res.Total < float64(floor) {
			payload["below_floor"] = true
			payload["promote_floor"] = floor
		}
		if confidence != nil {
			payload["confidence"] = *confidence
		}
		events.EmitAs(ctx, pool, events.ActorSynthesis, events.Synthesised, "report.scored", "report", p.id, payload)
		n++
	}
	return n, nil
}
