package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/feeds"
	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Feeds starts one poller goroutine per source: the listing feeds, the
// snapshot feeds (exchange listings, CoinGecko categories) and the
// mispricing feed (its own switch, off by default).
func Feeds(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients) {
	for _, src := range append(feeds.All(c, pool), feeds.NewMispricing(pool), feeds.NewTheme(pool)) {
		loops.Go(ctx, "feeds", func(ctx context.Context) { feeds.Run(ctx, pool, src) })
	}
	// labels and a reason for the finds from before migration 0035, then for
	// any find a path outside the feeds inserts; no AI, no service calls
	loops.Go(ctx, "feeds.labels", func(ctx context.Context) { feeds.LabelLoop(ctx, pool, 10*time.Minute) })
}

// GatingTimeout is how long a candidate may sit in 'gating' before the next
// discovery tick treats its gate as lost (a crash, a restart) and queues
// it again.
const GatingTimeout = 10 * time.Minute

// Gate claims new candidates and runs the gate on them, a few at a time.
// Each tick first reclaims candidates a lost gate left in 'gating'.
func Gate(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Safety check paused, or everything (0032; feeds_enabled
			// used to switch this loop and no longer does)
			if controls.Stopped(ctx, pool, "screen") {
				continue
			}
			if n, err := ReclaimGating(ctx, pool, GatingTimeout); err != nil {
				log.Printf("gate: reclaim: %v", err)
			} else if n > 0 {
				log.Printf("gate: reclaimed %d candidate(s) stuck in gating", n)
			}
			ids, err := ClaimForGate(ctx, pool, 5)
			if err != nil {
				log.Printf("gate: claim: %v", err)
				continue
			}
			for _, id := range ids {
				cand, err := gate.LoadCandidate(ctx, pool, id)
				if err != nil {
					log.Printf("gate: load %s: %v", id, err)
					continue
				}
				v, err := gate.Run(ctx, pool, c, cand)
				if err != nil {
					// the transaction rolled back: nothing of this run is
					// stored; the candidate waits five minutes and goes again
					log.Printf("gate: %s: %v", id, err)
					_, _ = pool.Exec(ctx, `update candidates set status = 'new', gating_since = null,
						gate_retry_at = now() + interval '5 minutes' where id = $1 and status = 'gating'`, id)
					continue
				}
				log.Printf("gate: %s %s passed=%v retry=%v soft=%.2f reasons=%v waiting=%v", cand.Kind, cand.Identifier, v.Passed, v.Retry, v.SoftShare, v.Reasons, v.Waiting)
			}
		}
	}
}

// ClaimForGate moves up to limit new candidates whose retry time has come
// to 'gating', stamping when, and returns their ids.
func ClaimForGate(ctx context.Context, pool *pgxpool.Pool, limit int) ([]string, error) {
	rows, err := pool.Query(ctx, `update candidates set status = 'gating', gating_since = now() where id in (
		select id from candidates where status = 'new' and (gate_retry_at is null or gate_retry_at <= now())
		order by last_seen desc limit $1 for update skip locked)
		returning id::text`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ReclaimGating puts candidates that have been in 'gating' longer than
// older back to 'new'. One with no stamp was left there before the stamp
// existed and is reclaimed at once.
func ReclaimGating(ctx context.Context, pool *pgxpool.Pool, older time.Duration) (int64, error) {
	tag, err := pool.Exec(ctx, `update candidates set status = 'new', gating_since = null
		where status = 'gating' and (gating_since is null or gating_since < now() - make_interval(secs => $1))`,
		older.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Scout enqueues one scout job per gated candidate that has none yet, and,
// with sign-off off, research for picked candidates that never got theirs
// (RequeueStuckPicked).
func Scout(ctx context.Context, pool *pgxpool.Pool, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if controls.Stopped(ctx, pool, "scout") {
				continue
			}
			if n, err := EnqueueScouts(ctx, pool); err != nil {
				log.Printf("scout: enqueue: %v", err)
			} else if n > 0 {
				log.Printf("scout: enqueued %d job(s)", n)
			}
			// With sign-off on, a picked find waits for the operator and
			// nothing is backfilled (it shows on the sign-off list).
			if signoff.On(ctx, pool) {
				continue
			}
			if n, err := RequeueStuckPicked(ctx, pool, 3); err != nil {
				log.Printf("scout: requeue picked: %v", err)
			} else if n > 0 {
				log.Printf("scout: queued research for %d picked candidate(s) that never got it", n)
			}
		}
	}
}

func killSwitch(ctx context.Context, pool *pgxpool.Pool) bool {
	var on bool
	if err := pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&on); err != nil {
		return false
	}
	return on
}
