package cmc

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The identity pass: the id map is read at most once a day (2 credits for
// about 10,000 active coins) and kept in cmc_map; every match is made
// locally against it and costs nothing.
const (
	MapEvery = 24 * time.Hour
	// Recheck is how old a match may grow; an asset with no match is looked
	// at again after NoMatchRecheck, since a coin may be listed meanwhile.
	Recheck        = 7 * 24 * time.Hour
	NoMatchRecheck = 24 * time.Hour
	MatchPerPass   = 200
)

// RefreshMap reads the id map when the stored one is older than MapEvery
// (or empty) and replaces it. A partial read is kept beside the old rows,
// never in place of them. Returns the rows stored.
func RefreshMap(ctx context.Context, pool *pgxpool.Pool, c *Client) (int, error) {
	if !c.On() || pool == nil {
		return 0, nil
	}
	var newest *time.Time
	var n int
	if err := pool.QueryRow(ctx, `select max(fetched_at), count(*) from cmc_map`).Scan(&newest, &n); err != nil {
		return 0, err
	}
	if n > 0 && newest != nil && time.Since(*newest) < MapEvery {
		return 0, nil
	}
	all, err := c.Map(ctx, Optional)
	if len(all) == 0 {
		return 0, err
	}
	stored, serr := StoreMap(ctx, pool, all, err == nil)
	if serr != nil {
		return stored, serr
	}
	return stored, err
}

// StoreMap upserts map rows; complete drops rows the read did not return
// (delisted from the active map).
func StoreMap(ctx context.Context, pool *pgxpool.Pool, all []MapEntry, complete bool) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	start := time.Now().UTC()
	b := &pgx.Batch{}
	for _, e := range all {
		if e.ID <= 0 || !ValidSlug(e.Slug) {
			continue
		}
		b.Queue(`insert into cmc_map (id, name, symbol, slug, rank, platform_slug, token_address, fetched_at)
			values ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), $8)
			on conflict (id) do update set name = excluded.name, symbol = excluded.symbol, slug = excluded.slug, rank = excluded.rank,
				platform_slug = excluded.platform_slug, token_address = excluded.token_address, fetched_at = excluded.fetched_at`,
			e.ID, e.Name, e.Symbol, e.Slug, e.Rank, e.PlatformSlug(), e.TokenAddress(), start)
	}
	n := b.Len()
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return 0, err
	}
	if complete {
		if _, err := tx.Exec(ctx, `delete from cmc_map where fetched_at < $1`, start); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit(ctx)
}

// dueRow is one subject to match.
type dueRow struct {
	ID string
	Asset
}

// Due lists crypto subjects with a resolution whose CoinMarketCap match is
// missing or old. A match the operator chose (cmc_source 'operator') is
// never due.
func Due(ctx context.Context, pool *pgxpool.Pool, limit int) ([]dueRow, error) {
	rows, err := pool.Query(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.name, ''),
			coalesce(nullif(s.symbol, ''), t.symbol, ''), coalesce(t.coingecko_id, nullif(s.meta->>'coingecko_id', ''), ''),
			coalesce(t.home_chain, ''), coalesce(t.home_address, ''), t.platforms
		from subjects s join subject_tokens t on t.subject_id = s.id
		where s.kind in ('coin', 'token', 'memecoin', 'protocol', 'project')
		  and coalesce(t.cmc_source, '') <> 'operator'
		  and (t.cmc_checked_at is null
		       or t.cmc_checked_at < now() - make_interval(secs => $1)
		       or (t.cmc_id is null and t.cmc_checked_at < now() - make_interval(secs => $2)))
		order by t.cmc_checked_at nulls first limit $3`, Recheck.Seconds(), NoMatchRecheck.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dueRow
	for rows.Next() {
		var r dueRow
		var plats []byte
		if err := rows.Scan(&r.ID, &r.Kind, &r.Chain, &r.Identifier, &r.Name, &r.Symbol, &r.CoinGeckoID, &r.HomeChain, &r.HomeAddress, &plats); err != nil {
			return nil, err
		}
		if len(plats) > 0 {
			_ = json.Unmarshal(plats, &r.Platforms)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Candidates reads the map rows that could be the asset: its ticker, its
// CoinGecko id or name as a slug, or one of its addresses.
func Candidates(ctx context.Context, pool *pgxpool.Pool, a Asset) ([]MapEntry, error) {
	var addrs []string
	for addr := range a.Addresses() {
		addrs = append(addrs, strings.ToLower(addr))
	}
	cg := strings.ToLower(strings.TrimSpace(a.CoinGeckoID))
	if cg == "" && strings.EqualFold(a.Kind, "coin") {
		cg = strings.ToLower(strings.TrimSpace(a.Identifier))
	}
	rows, err := pool.Query(ctx, `select id, name, symbol, slug, rank, coalesce(platform_slug, ''), coalesce(token_address, '') from cmc_map
		where ($1 <> '' and lower(symbol) = lower($1)) or ($2 <> '' and slug = $2) or ($3 <> '' and slug = $3)
		   or (token_address is not null and lower(token_address) = any($4::text[]))
		order by rank nulls last, id limit 200`, strings.TrimSpace(a.Symbol), cg, Slugify(a.Name), addrs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MapEntry
	for rows.Next() {
		var e MapEntry
		var plat, addr string
		if err := rows.Scan(&e.ID, &e.Name, &e.Symbol, &e.Slug, &e.Rank, &plat, &addr); err != nil {
			return nil, err
		}
		if plat != "" || addr != "" {
			e.Platform = &struct {
				Slug         string `json:"slug"`
				Name         string `json:"name"`
				TokenAddress string `json:"token_address"`
			}{Slug: plat, TokenAddress: addr}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// StoreMatch writes a match (or its absence) unless the operator chose one.
// A different coin than before resets the price streak, since the streak
// was about the old one.
func StoreMatch(ctx context.Context, pool *pgxpool.Pool, subjectID string, m Match) error {
	var id *int
	var slug *string
	src := ""
	if m.OK() {
		id, slug, src = &m.ID, &m.Slug, "map"
	}
	_, err := pool.Exec(ctx, `update subject_tokens set
			cmc_main_since = case when cmc_id is distinct from $2 then null else cmc_main_since end,
			cmc_id = $2, cmc_slug = $3, cmc_source = nullif($4, ''), cmc_note = nullif($5, ''), cmc_checked_at = now()
		where subject_id = $1 and coalesce(cmc_source, '') <> 'operator'`, subjectID, id, slug, src, m.Note)
	return err
}

// IdentityPass refreshes the map when due and matches up to limit due
// subjects locally. Off (0, nil) with no key. Returns how many it matched.
func IdentityPass(ctx context.Context, pool *pgxpool.Pool, c *Client, limit int) (int, error) {
	if !c.On() || pool == nil {
		return 0, nil
	}
	RefreshKeyInfo(ctx, pool, c)
	if _, err := RefreshMap(ctx, pool, c); err != nil {
		log.Printf("cmc: map: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from cmc_map`).Scan(&n); err != nil || n == 0 {
		return 0, err
	}
	due, err := Due(ctx, pool, limit)
	if err != nil {
		return 0, err
	}
	matched := 0
	for _, d := range due {
		if ctx.Err() != nil {
			return matched, ctx.Err()
		}
		cands, err := Candidates(ctx, pool, d.Asset)
		if err != nil {
			return matched, err
		}
		m := MatchAsset(d.Asset, cands)
		if err := StoreMatch(ctx, pool, d.ID, m); err != nil {
			return matched, err
		}
		if m.OK() {
			matched++
		}
	}
	return matched, nil
}
