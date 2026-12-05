package ledger

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Drift is one cache that disagrees with its ledger sum.
type Drift struct {
	Entity string  `json:"entity"`
	ID     string  `json:"id"`
	Cache  *string `json:"cache"`
	Ledger *string `json:"ledger"`
}

// Audit asserts runs.cost_usd and run_bundles.cost_usd equal the ledger
// sums for every run and bundle that has ledger rows, repairs the caches,
// and emits one errored tape row when anything drifted.
func Audit(ctx context.Context, pool *pgxpool.Pool) ([]Drift, error) {
	var drifts []Drift
	rows, err := pool.Query(ctx, `select r.id::text, r.cost_usd::text, l.s::text from runs r
		join (select run_id, sum(cost_usd) as s from cost_ledger where run_id is not null group by run_id) l on l.run_id = r.id
		where r.cost_usd is distinct from l.s`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d Drift
		if err := rows.Scan(&d.ID, &d.Cache, &d.Ledger); err != nil {
			rows.Close()
			return nil, err
		}
		d.Entity = "run"
		drifts = append(drifts, d)
	}
	rows.Close()
	rows, err = pool.Query(ctx, `select b.id::text, b.cost_usd::text, l.s::text from run_bundles b
		join (select bundle_id, sum(cost_usd) as s from cost_ledger where bundle_id is not null group by bundle_id) l on l.bundle_id = b.id
		where b.cost_usd is distinct from l.s`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d Drift
		if err := rows.Scan(&d.ID, &d.Cache, &d.Ledger); err != nil {
			rows.Close()
			return nil, err
		}
		d.Entity = "bundle"
		drifts = append(drifts, d)
	}
	rows.Close()
	for _, d := range drifts {
		if d.Entity == "run" {
			_ = RefreshRunCache(ctx, pool, d.ID)
		} else {
			_ = RefreshBundleCache(ctx, pool, d.ID)
		}
	}
	if len(drifts) > 0 {
		phrase := fmt.Sprintf("ledger audit: %d cached cost figures drifted from the ledger and were rewritten", len(drifts))
		log.Printf("%s", phrase)
		sample := drifts
		if len(sample) > 10 {
			sample = sample[:10]
		}
		events.EmitAs(ctx, pool, events.ActorBudget, events.Errored, "ledger.audit", "money", "audit",
			map[string]any{"phrase": phrase, "error": phrase, "count": len(drifts), "sample": sample, "subject": "the ledger"})
	}
	return drifts, nil
}
