// Package promoter watches for newly scored reports and puts each through
// the authorization path once. It is the only automatic caller of the
// policy; the trader never decides, it executes what this loop queued.
//
// It never queues a buy: a
// report the policy would promote becomes a prompt (decision prompt, a
// needs_you notification with Accept and Dismiss), and only the operator's
// Accept buys. Each pass also expires prompts past trading.PromptTTL.
package promoter

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/trading"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Interval between passes.
const Interval = 20 * time.Second

// Loop runs until ctx ends. Add to core/cmd/core/main.go beside the other loops:
//
//	go promoter.Loop(ctx, pool, svc)
//
// The clients argument carries the shared HTTP conventions; the Jupiter
// client is built here from JUPITER_API_KEY_FILE because the trading loop is
// the only core caller of api.jup.ag.
func Loop(ctx context.Context, pool *pgxpool.Pool, svc *clients.Clients) {
	jup := clients.NewJupiter(clients.JupiterKeyFromEnv())
	if _, err := trading.ActivePolicy(ctx, pool); err != nil {
		log.Printf("promoter: policy: %v", err)
	}
	t := time.NewTicker(Interval)
	defer t.Stop()
	retry := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := Once(ctx, pool, jup, retry)
			if err != nil {
				log.Printf("promoter: %v", err)
			} else if n > 0 {
				log.Printf("promoter: decided %d report(s)", n)
			}
		}
	}
}

// pending lists scored reports on tradeable subjects with no automatic
// decision yet. Subjects the trader cannot buy (coins, stocks, projects,
// other chains) never get a row; the authorizations table is for decisions
// the policy could have taken.
// A project, protocol or coin counts when the resolver found its Solana
// mint at or above the trading floor (0.8, tokens.MinTradeConfidence).
const pending = `select r.id::text from reports r join subjects s on s.id = r.subject_id
	where r.score_total is not null
	  and ((lower(coalesce(s.chain, '')) = 'solana' and length(coalesce(s.identifier, '')) >= 32 and s.kind in ('token', 'memecoin'))
	       or (s.kind in ('project', 'protocol', 'coin')
	           and exists (select 1 from subject_tokens t where t.subject_id = s.id and t.solana_mint is not null and t.confidence >= 0.8)))
	  and not exists (select 1 from authorizations a where a.report_id = r.id and not a.manual)
	order by coalesce(r.scored_at, r.created_at) desc limit 20`

// Once is one pass: it returns at once while trading is halted, else it
// authorizes every pending report not waiting out a retry.
func Once(ctx context.Context, pool *pgxpool.Pool, jup *clients.Jupiter, retry map[string]time.Time) (int, error) {
	// During a halt (trading_halt or the kill switch) the policy would say
	// no to everything; pausing instead keeps the reports for when the halt
	// lifts. Manual promotes through the API still run and record the halt
	// as the reason.
	if halt, err := trading.Halted(ctx, pool); err != nil {
		return 0, err
	} else if halt {
		return 0, nil
	}
	if n, err := trading.ExpirePrompts(ctx, pool, time.Now()); err != nil {
		log.Printf("promoter: expiring prompts: %v", err)
	} else if n > 0 {
		log.Printf("promoter: %d prompt(s) expired unbought", n)
	}
	rows, err := pool.Query(ctx, pending)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	n := 0
	now := time.Now()
	for _, id := range ids {
		if until, ok := retry[id]; ok && now.Before(until) {
			continue
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		out, err := trading.Authorize(ctx, pool, jup, id, nil)
		if err != nil {
			// Transient (Jupiter down, a lost connection): try again in five
			// minutes; the report stays pending and no row blames the token.
			retry[id] = now.Add(5 * time.Minute)
			log.Printf("promoter: report %s: %v", id, err)
			continue
		}
		delete(retry, id)
		n++
		log.Printf("promoter: report %s: %s %.4f SOL (%s)", id, out.Decision.Decision, out.Decision.SizeSOL, firstReason(out.Decision.Reasons))
	}
	for id, until := range retry {
		if now.After(until.Add(time.Hour)) {
			delete(retry, id)
		}
	}
	return n, nil
}

func firstReason(rs []string) string {
	if len(rs) == 0 {
		return ""
	}
	return rs[0]
}
