package feeds

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/labels"
)

// TagCategories are the CoinGecko categories whose largest coins are read
// into coin_categories each day: the ones the labels use.
func TagCategories() []string { return labels.CGTagCategories() }

// RelabelCoins applies the category tags to the coins Mandate knows:
// coin finds the Scout has not read, and every coin asset.
func RelabelCoins(ctx context.Context, pool *pgxpool.Pool) error {
	return labels.ApplyCoinTags(ctx, pool)
}
