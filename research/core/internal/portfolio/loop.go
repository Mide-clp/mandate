package portfolio

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// SnapshotLoop values every portfolio right after each price refresh lands
// (the legacy refresh then snapshot_all_portfolios), with a 35 minute
// fallback so a stalled price loop still leaves a point on the chart.
func SnapshotLoop(ctx context.Context, pool *pgxpool.Pool) {
	refreshed := prices.Shared(pool).Subscribe()
	fallback := time.NewTimer(35 * time.Minute)
	defer fallback.Stop()
	for {
		var ts time.Time
		select {
		case <-ctx.Done():
			return
		case ts = <-refreshed:
		case ts = <-fallback.C:
			ts = ts.UTC()
		}
		if !fallback.Stop() {
			select {
			case <-fallback.C:
			default:
			}
		}
		fallback.Reset(35 * time.Minute)
		snaps, err := SnapshotAll(ctx, pool, ts)
		if err != nil {
			logf("snapshot: %v", err)
			continue
		}
		logf("snapshot: %d portfolio(s) valued at %s", len(snaps), ts.Format(time.RFC3339))
	}
}
