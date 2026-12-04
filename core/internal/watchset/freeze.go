package watchset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/cg"
)

// Getter is the CoinGecko call the freeze makes (internal/cg's Client):
// every answer is stored under its hash.
type Getter interface {
	Get(ctx context.Context, endpoint, path string, query url.Values) (cg.Answer, error)
}

// Errors the freeze tells apart.
var (
	ErrFrozen  = errors.New("the watch set is already frozen; it is frozen once")
	ErrTooSoon = errors.New("the watch set is frozen on its day, not before")
	ErrNotLive = errors.New("no live CoinGecko key: the watch set is frozen only from live answers")
)

// List is a list as chosen (frozen, or a preview).
type List struct {
	FrozenAt       time.Time         `json:"frozen_at"`
	Coins          []Coin            `json:"coins"`
	Dropped        []Dropped         `json:"dropped"`
	MarketsURL     string            `json:"markets_url"`
	MarketsHash    string            `json:"markets_hash"`
	ListHash       string            `json:"coin_list_hash"`
	CategoryHashes map[string]string `json:"category_hashes"`
}

// Freezer chooses and freezes the list.
type Freezer struct {
	CG   Getter
	Pool *pgxpool.Pool
	// Live says whether CoinGecko answers live (a key); nil is live.
	Live func() bool
	// Day is the first UTC day the list may be frozen (5 Dec 2026).
	Day time.Time
	Now func() time.Time
}

func (f *Freezer) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

// MarketsQuery is the one call the list is chosen from.
func MarketsQuery(category string) url.Values {
	return url.Values{"vs_currency": {"usd"}, "category": {category}, "order": {"market_cap_desc"}, "per_page": {"250"}}
}

// Build calls CoinGecko and applies the rule: the solana-ecosystem
// markets (1 call, and a second page only if the first 250 run out before
// 60 are kept), each drop category (1 call each), the coin list with
// platforms (1 call) and the candidates' Solana pools (1 call for 30, as
// many as it takes, usually 3 to 5). Nothing is frozen. A list shorter
// than 60 (CoinGecko had too few) is kept if it fills one batch.
func (f *Freezer) Build(ctx context.Context) (*List, error) {
	if f.Live != nil && !f.Live() {
		return nil, ErrNotLive
	}
	l := &List{FrozenAt: f.now(), CategoryHashes: map[string]string{}}
	a, err := f.CG.Get(ctx, EPMarkets, MarketsPath, MarketsQuery(Category))
	if err != nil {
		return nil, err
	}
	markets, err := ParseMarkets(a.Body)
	if err != nil {
		return nil, err
	}
	if len(markets) < Size {
		return nil, fmt.Errorf("CoinGecko's %s category gave %d coins, fewer than %d", Category, len(markets), Size)
	}
	l.MarketsURL, l.MarketsHash = cg.TrimHost(a.URL), a.Hash
	cats := map[string]map[string]bool{}
	for _, c := range DropCategories {
		ca, err := f.CG.Get(ctx, EPMarkets, MarketsPath, MarketsQuery(c.ID))
		if err != nil {
			return nil, err
		}
		ids, err := IDs(ca.Body)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("CoinGecko's %s category came back empty", c.ID)
		}
		cats[c.ID], l.CategoryHashes[c.ID] = ids, ca.Hash
	}
	la, err := f.CG.Get(ctx, EPCoinsList, CoinsListPath, url.Values{"include_platform": {"true"}})
	if err != nil {
		return nil, err
	}
	homes, err := ParseHomes(la.Body)
	if err != nil {
		return nil, err
	}
	l.ListHash = la.Hash
	pools := map[string]float64{}
	page2 := false
	for i := 1; ; i++ {
		kept, dropped, need := Select(markets, homes, cats, pools)
		if len(need) == 0 && len(kept) < Size && !page2 {
			// the first 250 ran out before 60 were kept: CoinGecko's next 250
			page2 = true
			q := MarketsQuery(Category)
			q.Set("page", "2")
			pa, err := f.CG.Get(ctx, EPMarkets, MarketsPath, q)
			if err != nil {
				return nil, err
			}
			more, err := ParseMarkets(pa.Body)
			if err != nil {
				return nil, err
			}
			for j := range more {
				more[j].Position += len(markets)
			}
			markets = append(markets, more...)
			l.CategoryHashes[Category+"-page-2"] = pa.Hash
			continue
		}
		if len(need) == 0 {
			l.Coins, l.Dropped = kept, dropped
			break
		}
		if i > 20 {
			return nil, errors.New("the Solana pools of too many coins had to be read")
		}
		pa, err := f.CG.Get(ctx, EPTokensMulti, MultiPath+strings.Join(need, ","), nil)
		if err != nil {
			return nil, err
		}
		got, err := ParsePools(pa.Body, need)
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			pools[k] = v
		}
		l.CategoryHashes[fmt.Sprintf("solana-pools-%d", i)] = pa.Hash
	}
	if len(l.Coins) < MinSize {
		return nil, fmt.Errorf("the rule kept %d coins, fewer than %d", len(l.Coins), MinSize)
	}
	return l, nil
}

// Frozen reports whether the list is frozen.
func Frozen(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var n int
	err := pool.QueryRow(ctx, `select count(*) from mandate.watchset`).Scan(&n)
	return n > 0, err
}

// Freeze chooses the list and freezes it, once ever and not before Day.
func (f *Freezer) Freeze(ctx context.Context) (*List, error) {
	if frozen, err := Frozen(ctx, f.Pool); err != nil {
		return nil, err
	} else if frozen {
		return nil, ErrFrozen
	}
	if !f.Day.IsZero() && f.now().Before(f.Day) {
		return nil, fmt.Errorf("%w (%s)", ErrTooSoon, f.Day.Format("2 Jan 2006"))
	}
	l, err := f.Build(ctx)
	if err != nil {
		return nil, err
	}
	cj, _ := json.Marshal(l.CategoryHashes)
	err = pgx.BeginFunc(ctx, f.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into mandate.watchset (one, frozen_at, rule, drop_rule, mint_source, markets_url, markets_hash, list_hash, category_hashes)
			values (true, $1, $2, $3, $4, $5, $6, $7, $8) on conflict (one) do nothing`,
			l.FrozenAt, Rule, strings.Join(DropRule, " "), MintSource, l.MarketsURL, l.MarketsHash, l.ListHash, cj)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrFrozen
		}
		for _, c := range l.Coins {
			if _, err := tx.Exec(ctx, `insert into mandate.watchset_coin (rank, coin_id, symbol, name, mint, market_cap_usd, market_cap_rank, price_usd, frozen_at, response_hash, pool_usd)
				values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, c.Rank, c.CoinID, c.Symbol, c.Name, c.Mint, c.MarketCapUSD, c.MarketCapRank, c.PriceUSD,
				l.FrozenAt, l.MarketsHash, c.PoolUSD); err != nil {
				return err
			}
		}
		for _, d := range l.Dropped {
			if _, err := tx.Exec(ctx, `insert into mandate.watchset_dropped (position, coin_id, symbol, name, market_cap_usd, reason)
				values ($1,$2,$3,$4,$5,$6)`, d.Position, d.CoinID, d.Symbol, d.Name, d.MarketCapUSD, d.Reason); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}

// Load reads the frozen list, or nil when it is not frozen yet.
func Load(ctx context.Context, pool *pgxpool.Pool) (*List, error) {
	l := &List{CategoryHashes: map[string]string{}}
	var cj []byte
	err := pool.QueryRow(ctx, `select frozen_at, markets_url, markets_hash, list_hash, category_hashes from mandate.watchset`).
		Scan(&l.FrozenAt, &l.MarketsURL, &l.MarketsHash, &l.ListHash, &cj)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l.FrozenAt = l.FrozenAt.UTC()
	_ = json.Unmarshal(cj, &l.CategoryHashes)
	rows, err := pool.Query(ctx, `select rank, coin_id, symbol, name, mint, market_cap_usd::float8, market_cap_rank, price_usd::float8,
		coalesce(pool_usd, 0)::float8 from mandate.watchset_coin order by rank`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c Coin
		if err := rows.Scan(&c.Rank, &c.CoinID, &c.Symbol, &c.Name, &c.Mint, &c.MarketCapUSD, &c.MarketCapRank, &c.PriceUSD, &c.PoolUSD); err != nil {
			rows.Close()
			return nil, err
		}
		l.Coins = append(l.Coins, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = pool.Query(ctx, `select position, coin_id, symbol, name, market_cap_usd::float8, reason from mandate.watchset_dropped order by position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Dropped
		if err := rows.Scan(&d.Position, &d.CoinID, &d.Symbol, &d.Name, &d.MarketCapUSD, &d.Reason); err != nil {
			return nil, err
		}
		l.Dropped = append(l.Dropped, d)
	}
	return l, rows.Err()
}

// WSOL stands for SOL in mint lists; it is never collected for a note.
const WSOL = "So11111111111111111111111111111111111111112"

// CollectMints are the mints the daily collection covers for the notes
// (internal/collect's NoteTokens): the watch set in rank order, then every
// other token with a note written or being written.
func CollectMints(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `select mint from (
			select mint, rank as o, '' as s from mandate.watchset_coin
			union all
			select mint, 1000, min(symbol) from mandate.analyst_note where status in ('ready', 'writing') group by mint
		) x where mint <> $1 order by o, s, mint`, WSOL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out, rows.Err()
}
