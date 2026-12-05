package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is an unknown subject.
var ErrNotFound = errors.New("not found")

// MaxSources bounds the evidence URLs read per subject.
const MaxSources = 400

// MaxTwins bounds the same symbol list.
const MaxTwins = 8

// Load reads everything Build needs for one subject. Read only.
func Load(ctx context.Context, pool *pgxpool.Pool, id string) (Input, error) {
	var in Input
	s := &in.Subject
	var meta []byte
	err := pool.QueryRow(ctx, `select id::text, kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, ''),
		coalesce(symbol, ''), coalesce(url, ''), status, created_at, meta from subjects where id::text = $1`, id).
		Scan(&s.ID, &s.Kind, &s.Chain, &s.Identifier, &s.Name, &s.Symbol, &s.URL, &s.Status, &s.CreatedAt, &meta)
	if errors.Is(err, pgx.ErrNoRows) {
		return in, ErrNotFound
	}
	if err != nil {
		return in, err
	}
	_ = json.Unmarshal(meta, &s.Meta)

	rows, err := pool.Query(ctx, `select id::text, feed, coalesce(chain, ''), coalesce(identifier, ''), coalesce(symbol, ''),
		coalesce(name, ''), coalesce(url, ''), feeds, first_seen, seen_count, signals, links, gate_result, gate_at
		from candidates where subject_id = $1 order by first_seen limit 20`, s.ID)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var c Candidate
		var sig, links []byte
		if err := rows.Scan(&c.ID, &c.Feed, &c.Chain, &c.Identifier, &c.Symbol, &c.Name, &c.URL, &c.Feeds, &c.FirstSeen,
			&c.SeenCount, &sig, &links, &c.Gate, &c.GateAt); err != nil {
			rows.Close()
			return in, err
		}
		_ = json.Unmarshal(sig, &c.Signals)
		c.Links = map[string]string{}
		var raw map[string]any
		if json.Unmarshal(links, &raw) == nil {
			for k, v := range raw {
				if sv, ok := v.(string); ok {
					c.Links[k] = sv
				}
			}
		}
		in.Candidates = append(in.Candidates, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	var t Resolution
	var alts []byte
	err = pool.QueryRow(ctx, `select coalesce(solana_mint, ''), coalesce(coingecko_id, ''), source, confidence::float8,
		alternatives, coalesce(note, ''), coalesce(home_chain, ''), coalesce(home_address, ''), coalesce(home_source, ''), native,
		coalesce(cmc_slug, '')
		from subject_tokens where subject_id = $1`, s.ID).
		Scan(&t.Mint, &t.CoinGeckoID, &t.Source, &t.Confidence, &alts, &t.Note, &t.HomeChain, &t.HomeAddress, &t.HomeSource, &t.Native, &t.CMCSlug)
	if err == nil {
		_ = json.Unmarshal(alts, &t.Alternatives)
		in.Token = &t
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}

	// Research sources: one row per URL, its newest sighting, from the
	// roles that read the project itself and its story.
	rows, err = pool.Query(ctx, `select source_url, reliability, role, created_at from (
			select distinct on (source_url) source_url, coalesce(reliability, source_type, '') as reliability,
				coalesce(role, '') as role, created_at
			from evidence where subject_id = $1 and source_url ~* '^https?://'
				and coalesce(role, '') in ('project', 'narrative', 'social', 'synthesis', '')
				and coalesce(reliability, source_type, '') in ('official', 'primary')
			order by source_url, created_at desc) e
		order by created_at limit $2`, s.ID, MaxSources)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var e Source
		if err := rows.Scan(&e.URL, &e.Reliability, &e.Role, &e.At); err != nil {
			rows.Close()
			return in, err
		}
		in.Sources = append(in.Sources, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	rows, err = pool.Query(ctx, `select w.id::text, w.name, w.owner, i.added_at, i.added_by, i.entry_price::float8
		from watchlist_items i join watchlists w on w.id = i.watchlist_id where i.subject_id = $1 order by i.added_at`, s.ID)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var l OnList
		if err := rows.Scan(&l.ListID, &l.List, &l.Owner, &l.AddedAt, &l.AddedBy, &l.EntryPrice); err != nil {
			rows.Close()
			return in, err
		}
		in.Lists = append(in.Lists, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	var fp PricePoint
	err = pool.QueryRow(ctx, `select price_usd, liquidity_usd, source, ts from price_history
		where subject_id = $1 and price_usd > 0 order by ts limit 1`, s.ID).Scan(&fp.Price, &fp.Liquidity, &fp.Source, &fp.At)
	if err == nil {
		in.FirstPrice = &fp
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}

	r := &in.Research
	err = pool.QueryRow(ctx, `select id::text, created_at from reports where subject_id = $1 order by created_at desc limit 1`, s.ID).
		Scan(&r.ReportID, &r.ReportAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}
	err = pool.QueryRow(ctx, `select id::text, status, started_at, finished_at from run_bundles where subject_id = $1
		order by started_at desc limit 1`, s.ID).Scan(&r.BundleID, &r.BundleStatus, &r.BundleAt, &r.BundleDone)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}

	sym := strings.TrimSpace(s.Symbol)
	if sym == "" && len(in.Candidates) > 0 {
		sym = in.Candidates[0].Symbol
	}
	if sym != "" && s.Kind != "stock" && s.Kind != "fx" && s.Kind != "cash" {
		rows, err = pool.Query(ctx, `select id::text, coalesce(name, ''), kind, coalesce(chain, ''), coalesce(identifier, '')
			from subjects where upper(symbol) = upper($1) and id <> $2 and kind in ('token', 'coin', 'protocol', 'memecoin', 'project')
			order by created_at limit $3`, sym, s.ID, MaxTwins)
		if err != nil {
			return in, err
		}
		for rows.Next() {
			var t Twin
			if err := rows.Scan(&t.SubjectID, &t.Name, &t.Kind, &t.Chain, &t.Identifier); err != nil {
				rows.Close()
				return in, err
			}
			in.Twins = append(in.Twins, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return in, err
		}
	}
	return in, nil
}
