package portfolio

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QueueMissingRetros queues the retro job (worker/retro.py) for every closed
// position that never got one, and returns how many it queued.
//
// position_retros had 0 rows on 22 Oct 2026 with five closed positions: the
// ledger queues a retro only when a logged change takes the quantity from
// above zero to zero (InsertLog), and these closed before that path existed,
// arrived closed from the legacy import, or closed through an edit or a
// delete of a log row, which rebuilds the cache without the exit step. The
// sweep grades them from the same log, once: a closed streak with a retro
// job already queued for its closing time is skipped, as is one with no
// priced buy and sell to grade. It writes nothing else: no thesis is
// closed and no status changes. The daily review calls it.
func QueueMissingRetros(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `select p.portfolio_id::text, p.subject_id::text, coalesce(s.symbol, s.name, s.identifier, ''), p.realized::float8
		from portfolio_positions p join subjects s on s.id = p.subject_id
		where p.status = 'closed' and p.qty <= $1
		order by p.closed_at nulls first`, Epsilon)
	if err != nil {
		return 0, err
	}
	type closed struct {
		pid, sid, name string
		realized       float64
	}
	var all []closed
	for rows.Next() {
		var c closed
		if err := rows.Scan(&c.pid, &c.sid, &c.name, &c.realized); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, c := range all {
		logRows, err := loadRows(ctx, pool, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts, id`, c.pid, c.sid)
		if err != nil {
			return n, err
		}
		if len(logRows) == 0 || logRows[len(logRows)-1].QtyTotal > Epsilon {
			continue
		}
		streak := lastStreak(logRows)
		payload := retroPayload(c.sid, c.name, c.pid, streak, c.realized, nil, nil)
		if !gradeable(payload) {
			continue
		}
		closedAt := payload["closed_at"].(time.Time)
		var thesisID *string
		_ = pool.QueryRow(ctx, `select id::text from thesis where subject_id = $1 and portfolio_id = $2 and created_at <= $3
			order by version desc limit 1`, c.sid, c.pid, closedAt).Scan(&thesisID)
		payload["thesis_id"] = thesisID
		payload["predicate_states"] = []map[string]any{}
		payload["sweep"] = true
		b, _ := json.Marshal(payload)
		queued := false
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			// one retro per closed streak, by its closing time
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('retro:' || $1 || ':' || $2))`, c.pid, c.sid); err != nil {
				return err
			}
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from jobs where kind = 'retro' and subject_id = $1
					and subject->>'portfolio_id' = $2 and (subject->>'closed_at')::timestamptz = $3)`, c.sid, c.pid, closedAt).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return nil
			}
			_, err := tx.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id) values ('retro', $1, 1, $2)`, b, c.sid)
			queued = err == nil
			return err
		})
		if err != nil {
			return n, err
		}
		if queued {
			n++
		}
	}
	return n, nil
}

// gradeable: a streak with a priced buy and a priced sell.
func gradeable(p map[string]any) bool {
	entry, _ := p["entry_avg"].(float64)
	exit, _ := p["exit_avg"].(float64)
	return entry > 0 && exit > 0
}
