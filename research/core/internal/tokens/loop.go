package tokens

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Every is how often the resolver looks for subjects to resolve; PerPass
// bounds the CoinGecko calls one pass makes (its demo quota is about 350 a
// day, shared with the feeds and prices); Recheck is how old a resolution
// may grow before it is checked again.
const (
	Every   = 6 * time.Hour
	PerPass = 25
	Recheck = 7 * 24 * time.Hour
)

// LoopName is the loop_runs row of a resolver pass.
const LoopName = "tokens.resolve"

// Due lists subjects the trader or the retro could use that have no
// resolution, or one older than Recheck: anything scouted or beyond, and
// anything on a watchlist. A resolution the operator chose (source
// 'operator') is never due: the resolver does not overwrite it.
func Due(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Subject, error) {
	rows, err := pool.Query(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.name, ''), coalesce(s.symbol, ''),
			coalesce(s.meta->>'coingecko_id', '')
		from subjects s left join subject_tokens t on t.subject_id = s.id
		where s.kind in ('protocol', 'project', 'coin', 'token', 'memecoin')
		  and (s.status in ('scouted', 'researched', 'watchlist', 'promoted', 'position')
		       or exists (select 1 from watchlist_items w where w.subject_id = s.id))
		  and coalesce(t.source, '') <> 'operator'
		  and (t.subject_id is null or t.checked_at < now() - make_interval(secs => $1)
		       -- the asset record has since learned its CoinGecko id
		       or (t.coingecko_id is null and coalesce(s.meta->>'coingecko_id', '') <> '')
		       -- where it is issued was never read (migration 0044)
		       or (t.home_checked_at is null and t.native is null
		           and (t.coingecko_id is not null or (s.kind in ('token', 'memecoin') and s.chain = 'evm'))))
		order by t.checked_at nulls first, s.updated_at desc limit $2`, Recheck.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subject
	for rows.Next() {
		var s Subject
		if err := rows.Scan(&s.ID, &s.Kind, &s.Chain, &s.Identifier, &s.Name, &s.Symbol, &s.Listed); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Store writes a resolution. A recheck that finds the same mint only moves
// checked_at; a different answer replaces the row and its resolved_at.
//
// Where it is issued (home_*, native, platforms) is replaced only when it
// was read this time (HomeRead); a pass that could not read it keeps the
// last answer.
func Store(ctx context.Context, pool *pgxpool.Pool, subjectID string, r Resolution) error {
	alts, _ := json.Marshal(r.Alternatives)
	var plats any
	if len(r.Platforms) > 0 {
		b, _ := json.Marshal(r.Platforms)
		plats = string(b)
	}
	_, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, solana_mint, coingecko_id, symbol, source, confidence, alternatives, note,
			home_chain, home_address, home_source, native, platforms, home_checked_at)
		values ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), $5, $6, $7, nullif($8, ''),
			nullif($9, ''), nullif($10, ''), nullif($11, ''), $12, $13::jsonb, case when $14 then now() end)
		on conflict (subject_id) do update set
			resolved_at = case when subject_tokens.solana_mint is not distinct from excluded.solana_mint
			                    and subject_tokens.coingecko_id is not distinct from excluded.coingecko_id
			               then subject_tokens.resolved_at else now() end,
			solana_mint = excluded.solana_mint, coingecko_id = excluded.coingecko_id, symbol = excluded.symbol,
			source = excluded.source, confidence = excluded.confidence, alternatives = excluded.alternatives,
			note = excluded.note, checked_at = now(),
			-- a new CoinGecko id or mint makes the CoinMarketCap match due again (migration 0048)
			cmc_checked_at = case when subject_tokens.coingecko_id is not distinct from excluded.coingecko_id
			                       and subject_tokens.solana_mint is not distinct from excluded.solana_mint
			                  then subject_tokens.cmc_checked_at end,
			home_chain = case when $14 then excluded.home_chain else subject_tokens.home_chain end,
			home_address = case when $14 then excluded.home_address else subject_tokens.home_address end,
			home_source = case when $14 then excluded.home_source else subject_tokens.home_source end,
			native = case when $14 then excluded.native else subject_tokens.native end,
			platforms = case when $14 then excluded.platforms else subject_tokens.platforms end,
			home_checked_at = case when $14 then now() else subject_tokens.home_checked_at end`,
		subjectID, r.SolanaMint, r.CoinGeckoID, r.Symbol, r.Source, r.Confidence, alts, r.Note,
		r.HomeChain, r.HomeAddress, r.HomeSource, r.Native, plats, r.HomeRead)
	return err
}

// Pass resolves up to limit due subjects. The DefiLlama list is read once,
// only when a protocol is due. A subject whose source failed is left for
// the next pass. Returns how many were stored.
func Pass(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, limit int) (int, error) {
	due, err := Due(ctx, pool, limit)
	if err != nil {
		return 0, err
	}
	var llama Llama
	for _, s := range due {
		if k := strings.ToLower(s.Kind); k == "protocol" || k == "project" {
			if llama, err = LoadLlama(ctx, c); err != nil {
				log.Printf("tokens: defillama protocols: %v", err)
			}
			break
		}
	}
	n := 0
	for _, s := range due {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		r, err := Resolve(ctx, c, llama, s)
		if err != nil {
			log.Printf("tokens: %s %s: %v", s.Kind, s.Identifier, err)
			continue
		}
		if err := Store(ctx, pool, s.ID, r); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Loop resolves due subjects every six hours until ctx ends, after a short
// delay at start, then matches resolved subjects to CoinMarketCap (when its
// key is configured: the id map at most once a day, every match made
// locally, cmc.IdentityPass). Data services only: no AI is involved.
func Loop(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients) {
	wait := 2 * time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = Every
		_ = loops.Run(ctx, pool, LoopName, loops.Now, func() error {
			n, err := Pass(ctx, pool, c, PerPass)
			if n > 0 {
				log.Printf("tokens: resolved %d subject(s)", n)
			}
			if m, cerr := cmc.IdentityPass(ctx, pool, cmc.Shared(pool), cmc.MatchPerPass); cerr != nil {
				log.Printf("tokens: coinmarketcap: %v", cerr)
			} else if m > 0 {
				log.Printf("tokens: matched %d subject(s) to CoinMarketCap", m)
			}
			// the research context: the plan probe, weekly profiles and
			// the day's share of the history backfill (migration 0055)
			cmc.ContextPass(ctx, pool, cmc.Shared(pool))
			return err
		})
	}
}

// Of reads a subject's resolution; ok is false when there is none.
func Of(ctx context.Context, pool *pgxpool.Pool, subjectID string) (map[string]any, bool) {
	var mint, cg, sym, src, note *string
	var conf float64
	var alts []byte
	var resolved, checked time.Time
	err := pool.QueryRow(ctx, `select solana_mint, coingecko_id, symbol, source, confidence::float8, alternatives, note, resolved_at, checked_at
		from subject_tokens where subject_id = $1`, subjectID).Scan(&mint, &cg, &sym, &src, &conf, &alts, &note, &resolved, &checked)
	if err != nil {
		return nil, false
	}
	var a any
	_ = json.Unmarshal(alts, &a)
	return map[string]any{"solana_mint": mint, "coingecko_id": cg, "symbol": sym, "source": src, "confidence": conf,
		"tradeable": mint != nil && conf >= MinTradeConfidence, "alternatives": a, "note": note,
		"resolved_at": resolved, "checked_at": checked}, true
}
