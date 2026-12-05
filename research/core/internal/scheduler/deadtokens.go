package scheduler

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// The dead token rule (the roadmap's corpse rule): a watched or candidate
// token with no DexScreener pair for dead_token_days is dropped, with the
// reason on its row and in subject_events. Nothing is deleted: watchlist
// items, price history and reports stay, and a user's own lists keep the
// coin (shown as dropped). A held coin (an open portfolio position or an
// open trading position) is never dropped. dead_token_days 0 is off.

// DeadTokensEvery is the pass interval; DeadTokensPerPass bounds the
// tokens checked per pass (30 per DexScreener call).
const (
	DeadTokensEvery   = time.Hour
	DeadTokensPerPass = 300
	deadTokensLoop    = "scheduler.dead_tokens"
)

// DeadTokens runs the rule every hour until ctx ends.
func DeadTokens(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients) {
	t := time.NewTicker(DeadTokensEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if knobs.Int(ctx, pool, "dead_token_days") <= 0 || controls.Halted(ctx, pool) {
			continue
		}
		_ = loops.Run(ctx, pool, deadTokensLoop, loops.Now, func() error {
			checked, dropped, err := DeadTokensOnce(ctx, pool, c, DeadTokensPerPass)
			if checked > 0 || dropped > 0 {
				log.Printf("dead tokens: checked %d, dropped %d", checked, dropped)
			}
			return err
		})
	}
}

type liveToken struct{ chain, address string }

// deadTokenTargets are the tokens the rule watches: candidates not yet
// dropped, and token subjects at candidate or beyond or on a watchlist,
// that were not checked in the last 20 hours.
const deadTokenTargets = `with t as (
		select lower(c.chain) as chain, c.identifier as address from candidates c
		where c.kind in ('token', 'memecoin') and c.status <> 'dropped' and c.chain is not null and c.identifier is not null
		union
		select lower(s.chain), s.identifier from subjects s
		where s.kind in ('token', 'memecoin') and s.status <> 'dropped' and s.chain is not null and s.identifier is not null
		  and (s.status in ('candidate', 'scouted', 'researched', 'watchlist', 'promoted', 'position')
		       or exists (select 1 from watchlist_items w where w.subject_id = s.id))
	)
	select t.chain, t.address from t left join token_liveness l on l.chain = t.chain and l.address = t.address
	where l.last_checked_at is null or l.last_checked_at < now() - interval '20 hours'
	order by l.last_checked_at nulls first limit $1`

// DeadTokensOnce checks up to limit tokens against DexScreener, records
// what it saw, then drops what has been without a pair for the setting's
// days. Returns how many tokens were checked and how many rows dropped.
func DeadTokensOnce(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, limit int) (int, int, error) {
	days := knobs.Int(ctx, pool, "dead_token_days")
	if days <= 0 {
		return 0, 0, nil
	}
	rows, err := pool.Query(ctx, deadTokenTargets, limit)
	if err != nil {
		return 0, 0, err
	}
	byChain := map[string][]string{}
	for rows.Next() {
		var t liveToken
		if err := rows.Scan(&t.chain, &t.address); err != nil {
			rows.Close()
			return 0, 0, err
		}
		byChain[t.chain] = append(byChain[t.chain], t.address)
	}
	rows.Close()
	checked := 0
	for chain, addrs := range byChain {
		for i := 0; i < len(addrs); i += 30 {
			batch := addrs[i:min(i+30, len(addrs))]
			pairs, _, err := c.DexScreener.TokensPairs(ctx, chain, batch)
			if err != nil {
				// a failed call says nothing about the tokens: no row moves
				log.Printf("dead tokens: dexscreener %s: %v", chain, err)
				continue
			}
			for _, a := range batch {
				n := len(pairs[a])
				if err := recordLiveness(ctx, pool, chain, a, n); err != nil {
					return checked, 0, err
				}
				checked++
			}
		}
	}
	dropped, err := dropDead(ctx, pool, days)
	return checked, dropped, err
}

// recordLiveness notes one check. A token checked for the first time takes
// its last pair from the price marks DexScreener gave before, when any.
func recordLiveness(ctx context.Context, pool *pgxpool.Pool, chain, address string, pairs int) error {
	_, err := pool.Exec(ctx, `insert into token_liveness (chain, address, first_checked_at, last_checked_at, last_pair_at, pairs)
		values ($1, $2, now(), now(),
			case when $3 > 0 then now() else (
				select max(ts) from (
					select h.ts from price_history h join subjects s on s.id = h.subject_id
					where lower(s.chain) = $1 and s.identifier = $2 and h.source = 'dexscreener'
					union all
					select m.day::timestamptz from market_snapshots m join subjects s on s.id = m.subject_id
					where lower(s.chain) = $1 and s.identifier = $2 and m.source = 'dexscreener') x) end, $3)
		on conflict (chain, address) do update set last_checked_at = now(), pairs = excluded.pairs,
			last_pair_at = case when excluded.pairs > 0 then now() else token_liveness.last_pair_at end`, chain, address, pairs)
	return err
}

// deadSince is when a token's pairless spell started: its last pair, or
// its first check when it never had one we saw.
const deadWhere = `l.pairs = 0 and l.last_checked_at > now() - interval '2 days'
	and coalesce(l.last_pair_at, l.first_checked_at) < now() - make_interval(days => $1)`

// dropDead drops candidates and subjects whose token has been without a
// pair for days. Held coins are kept.
func dropDead(ctx context.Context, pool *pgxpool.Pool, days int) (int, error) {
	reason := func(since time.Time) string {
		return fmt.Sprintf("dead token: no DexScreener pair since %s, over the %d day rule in Settings", since.UTC().Format("2 Jan 2006"), days)
	}
	n := 0
	crow, err := pool.Query(ctx, `select c.id::text, coalesce(c.name, c.identifier), coalesce(l.last_pair_at, l.first_checked_at)
		from candidates c join token_liveness l on l.chain = lower(c.chain) and l.address = c.identifier
		where c.status <> 'dropped' and c.kind in ('token', 'memecoin') and `+deadWhere+`
		  and not exists (select 1 from subjects s where s.id = c.subject_id and `+heldSubject+`)`, days)
	if err != nil {
		return 0, err
	}
	type row struct {
		id, name string
		since    time.Time
	}
	var cands []row
	for crow.Next() {
		var r row
		if err := crow.Scan(&r.id, &r.name, &r.since); err != nil {
			crow.Close()
			return 0, err
		}
		cands = append(cands, r)
	}
	crow.Close()
	for _, r := range cands {
		if _, err := pool.Exec(ctx, `update candidates set status = 'dropped', drop_reason = $1, dropped_at = now() where id = $2 and status <> 'dropped'`,
			reason(r.since), r.id); err != nil {
			return n, err
		}
		n++
	}

	srow, err := pool.Query(ctx, `select s.id::text, coalesce(s.name, s.identifier), s.status, coalesce(l.last_pair_at, l.first_checked_at)
		from subjects s join token_liveness l on l.chain = lower(s.chain) and l.address = s.identifier
		where s.status <> 'dropped' and s.kind in ('token', 'memecoin') and `+deadWhere+` and not `+heldSubject, days)
	if err != nil {
		return n, err
	}
	type subj struct {
		id, name, from string
		since          time.Time
	}
	var subs []subj
	for srow.Next() {
		var s subj
		if err := srow.Scan(&s.id, &s.name, &s.from, &s.since); err != nil {
			srow.Close()
			return n, err
		}
		subs = append(subs, s)
	}
	srow.Close()
	for _, s := range subs {
		why := reason(s.since)
		if _, err := pool.Exec(ctx, `update subjects set status = 'dropped', updated_at = now(),
			meta = meta || jsonb_build_object('dead_token', jsonb_build_object('since', $2::timestamptz, 'reason', $3::text, 'dropped_at', now()))
			where id = $1 and status <> 'dropped'`, s.id, s.since, why); err != nil {
			return n, err
		}
		if _, err := pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, $2, 'dropped', $3, 'mandate')`,
			s.id, s.from, why); err != nil {
			return n, err
		}
		payload := map[string]any{"from": s.from, "to": "dropped", "reason": why, "note": why, "actor": "mandate",
			"subject": s.name, "stage": "dropped", "rule": "dead_token_days"}
		events.EmitAs(ctx, pool, events.ActorScheduler, events.VerbFor("subject.status", payload), "subject.status", "subject", s.id, payload)
		n++
	}
	return n, nil
}

// heldSubject is true for a subject (aliased s) the operator or the
// trader holds.
var heldSubject = strings.TrimSpace(`(exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open')
	or exists (select 1 from positions t where t.mint = s.identifier and t.status <> 'closed'))`)
