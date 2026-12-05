package feeds

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// CategoriesFeed snapshots every CoinGecko category once a day into
// category_snapshots (market cap, 24 hour change, volume, top coins): the
// raw material of the theme work, which is not built
// yet. It also reads the largest coins of each category the labels use
// (TagCategories) into coin_categories, a coin's category tags, and
// relabels the coins Mandate already knows. It finds nothing itself.
type CategoriesFeed struct {
	pool *pgxpool.Pool
	c    *clients.Clients
	// Relabel runs after the tags are stored (labels, wired in at start).
	Relabel func(ctx context.Context, pool *pgxpool.Pool) error
	// MinGap skips a poll when the last snapshot is younger than this, so a
	// core restart does not take the day's snapshot again.
	MinGap time.Duration
}

// NewCategories builds the feed on the database.
func NewCategories(pool *pgxpool.Pool, c *clients.Clients) *CategoriesFeed {
	return &CategoriesFeed{pool: pool, c: c, Relabel: RelabelCoins, MinGap: 20 * time.Hour}
}

func (f *CategoriesFeed) Name() string            { return "coingecko_categories" }
func (f *CategoriesFeed) Interval() time.Duration { return 24 * time.Hour }

// tagDepth is how many coins of each category are read (one page).
const tagDepth = 250

// tagKeep: a coin that has left a category's top for this long loses the tag.
const tagKeep = 3 * 24 * time.Hour

func (f *CategoriesFeed) Poll(ctx context.Context) ([]Event, error) {
	if f.MinGap > 0 {
		var recent bool
		_ = f.pool.QueryRow(ctx, `select exists (select 1 from category_snapshots where taken_at > now() - make_interval(secs => $1))`, f.MinGap.Seconds()).Scan(&recent)
		if recent {
			return nil, nil
		}
	}
	ctx = clients.Fresh(ctx)
	cats, _, err := f.c.CoinGecko.Categories(ctx)
	if err != nil {
		return nil, err
	}
	if len(cats) == 0 {
		return nil, fmt.Errorf("the category list came back empty")
	}
	err = pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		b := &pgx.Batch{}
		for _, c := range cats {
			if c.ID == "" {
				continue
			}
			b.Queue(`insert into category_snapshots (day, category_id, name, market_cap, change_24h, volume_24h, top_coins)
				values ((now() at time zone 'utc')::date, $1, $2, $3, $4, $5, $6)
				on conflict (day, category_id) do update set name = excluded.name, market_cap = excluded.market_cap,
					change_24h = excluded.change_24h, volume_24h = excluded.volume_24h, top_coins = excluded.top_coins, taken_at = now()`,
				c.ID, c.Name, c.MarketCap, c.MarketCapChange, c.Volume24h, nonNil(c.Top3))
		}
		return tx.SendBatch(ctx, b).Close()
	})
	if err != nil {
		return nil, err
	}
	var errs []string
	for _, cat := range TagCategories() {
		ms, _, err := f.c.CoinGecko.MarketsByCategory(ctx, cat, tagDepth)
		if err != nil {
			errs = append(errs, cat+": "+err.Error())
			if ctx.Err() != nil {
				break
			}
			continue
		}
		ids := make([]string, 0, len(ms))
		ranks := make([]int32, 0, len(ms))
		for i, m := range ms {
			if m.ID != "" {
				ids = append(ids, m.ID)
				ranks = append(ranks, int32(i+1))
			}
		}
		if _, err := f.pool.Exec(ctx, `insert into coin_categories (coin_id, category_id, rank, seen_at)
			select id, $1, r, now() from unnest($2::text[], $3::int[]) as t(id, r)
			on conflict (coin_id, category_id) do update set rank = excluded.rank, seen_at = now()`, cat, ids, ranks); err != nil {
			return nil, err
		}
		if _, err := f.pool.Exec(ctx, `delete from coin_categories where category_id = $1 and seen_at < now() - make_interval(secs => $2)`,
			cat, tagKeep.Seconds()); err != nil {
			return nil, err
		}
	}
	if f.Relabel != nil {
		if err := f.Relabel(ctx, f.pool); err != nil {
			errs = append(errs, "relabel: "+err.Error())
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("coingecko categories: %s", strings.Join(errs, "; "))
	}
	return nil, nil
}

func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
