package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// The price table lives in model_prices since migration 0016 (the embedded
// JSON files are its seed and the fallback when the database has no rows).
// A database table's version is "db-<id>": the newest model_prices id it
// includes, so a ledger row's price_table_version still names exactly the
// prices it was charged at, and GET /api/prices/db-<id> rebuilds them.

// DBVersionPrefix starts every database price table version.
const DBVersionPrefix = "db-"

// LoadDBTable builds the price table in force from model_prices: for every
// provider and model, the newest row already in effect. asOf limits the rows
// to ids at or below it (0 is no limit), which rebuilds an older version.
// It returns nil, nil when the table is empty.
func LoadDBTable(ctx context.Context, pool *pgxpool.Pool, asOf int64) (*Table, error) {
	rows, err := pool.Query(ctx, `select distinct on (provider, model) id, provider, model, tiers,
			coalesce(web_search_per_1000::text, '')
		from model_prices where effective_from <= now() and ($1 = 0 or id <= $1)
		order by provider, model, effective_from desc, id desc`, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	base := Current()
	t := &Table{Unit: "usd_per_1m_tokens", DeepSeekHolidays: []string{}}
	if base != nil {
		t.DeepSeekHolidays = append(t.DeepSeekHolidays, base.DeepSeekHolidays...)
		t.VerifiedOn = base.VerifiedOn
	}
	var maxID int64
	for rows.Next() {
		var id int64
		var provider, model, web string
		var tiers []byte
		if err := rows.Scan(&id, &provider, &model, &tiers, &web); err != nil {
			return nil, err
		}
		mp := ModelPrice{Model: model, Provider: provider, Tiers: map[string]Rates{}}
		if err := json.Unmarshal(tiers, &mp.Tiers); err != nil {
			return nil, fmt.Errorf("model_prices %d: %w", id, err)
		}
		if web != "" {
			if d, err := decimal.NewFromString(web); err == nil {
				mp.WebSearchUSDPer1000 = &d
			}
		}
		t.Models = append(t.Models, mp)
		if id > maxID {
			maxID = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(t.Models) == 0 {
		return nil, nil
	}
	if asOf > 0 && asOf > maxID {
		maxID = asOf
	}
	t.Version = DBVersionPrefix + strconv.FormatInt(maxID, 10)
	return t, nil
}

// InForce is the database table when it has rows, else the newest embedded
// one. The ledger, the API and the backfill price with this.
func InForce(ctx context.Context, pool *pgxpool.Pool) *Table {
	if pool != nil {
		if t, err := LoadDBTable(ctx, pool, 0); err == nil && t != nil {
			return t
		}
	}
	return Current()
}

// Lookup returns a version by name: an embedded file version, or a database
// version rebuilt as of its id.
func Lookup(ctx context.Context, pool *pgxpool.Pool, version string) (*Table, bool) {
	if t, ok := Get(version); ok {
		return t, true
	}
	if id, ok := strings.CutPrefix(version, DBVersionPrefix); ok && pool != nil {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 {
			return nil, false
		}
		t, err := LoadDBTable(ctx, pool, n)
		if err != nil || t == nil {
			return nil, false
		}
		t.Version = version
		return t, true
	}
	return nil, false
}
