package feeds

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/labels"
)

// backfillBatch is how many finds one pass labels before it looks again.
const backfillBatch = 500

// Backfill gives every find with no reason yet (rows from before
// migration 0035, and any row a path outside the feeds inserted) its
// reason and rule labels, from what was stored when it was found: the
// first feed, the signals, the links, the first sighting's raw body (a
// DexScreener profile's description, a DefiLlama category) and any
// CoinGecko category tags. A find the Scout already labelled keeps those
// labels. Then every asset with no labels gets them (labels.FillSubjects).
// No AI, no service calls. It returns how many finds it labelled.
func Backfill(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	total := 0
	for {
		n, err := backfillOnce(ctx, pool)
		total += n
		if err != nil {
			return total, err
		}
		if n < backfillBatch {
			break
		}
	}
	return total, labels.FillSubjects(ctx, pool)
}

func backfillOnce(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `select c.id::text, coalesce(c.feed, c.feeds[1], ''), coalesce(c.feeds, '{}'), coalesce(c.kind, ''), coalesce(c.chain, ''),
			c.identifier, coalesce(c.name, ''), coalesce(c.symbol, ''), coalesce(c.signals, '{}'::jsonb), coalesce(c.links, '{}'::jsonb), c.first_seen,
			coalesce(c.raw->>'description', ''), coalesce(c.raw->>'category', ''),
			coalesce(c.scout->'labels', '[]'::jsonb),
			coalesce((select array_agg(cc.category_id) from coin_categories cc where c.kind = 'coin' and cc.coin_id = c.identifier), '{}')
		from candidates c where c.reason is null order by c.first_seen desc limit $1`, backfillBatch)
	if err != nil {
		return 0, err
	}
	type row struct {
		id, reason string
		labels     []string
	}
	var todo []row
	for rows.Next() {
		var id, feed, kind, chain, ident, name, symbol, desc, cat string
		var feedList, tags []string
		var sigRaw, linkRaw, scoutRaw []byte
		var first time.Time
		if err := rows.Scan(&id, &feed, &feedList, &kind, &chain, &ident, &name, &symbol, &sigRaw, &linkRaw, &first, &desc, &cat, &scoutRaw, &tags); err != nil {
			rows.Close()
			return 0, err
		}
		sig := map[string]float64{}
		_ = json.Unmarshal(sigRaw, &sig)
		links := map[string]string{}
		_ = json.Unmarshal(linkRaw, &links)
		var scout []string
		_ = json.Unmarshal(scoutRaw, &scout)
		rules := labels.Derive(labels.Input{Kind: kind, Feeds: feedList, Chain: chain, Identifier: ident, Name: name, Symbol: symbol,
			Description: desc, Category: cat, CGTags: tags, Links: links})
		todo = append(todo, row{id: id, reason: ReasonFor(feed, sig, first), labels: labels.Merge(rules, scout)})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range todo {
		// the empty reason still marks the row done, so a feed with no words is not read again
		if _, err := pool.Exec(ctx, `update candidates set reason = $2, labels = $3 where id = $1 and reason is null`, r.id, r.reason, r.labels); err != nil {
			return 0, err
		}
	}
	return len(todo), nil
}

// LabelLoop runs Backfill at start and then every interval, so a find
// inserted outside the feeds is labelled within minutes.
func LabelLoop(ctx context.Context, pool *pgxpool.Pool, every time.Duration) {
	for {
		if n, err := Backfill(ctx, pool); err != nil {
			log.Printf("labels: backfill: %v", err)
		} else if n > 0 {
			log.Printf("labels: labelled %d find(s)", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
