package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// ExchangeListingsFeed takes a snapshot of Binance, Coinbase and OKX spot
// markets (one public call each) and remembers every base asset in
// exchange_assets. The first snapshot of an exchange only seeds: nothing it
// holds is new. A base asset that appears in a later snapshot is a new
// listing; it is matched to a CoinGecko coin by its ticker (CoinGecko's coin
// list, cached in cg_coins for a day; a ticker several coins share is
// settled by the largest market cap and said so in the reason) and becomes
// a find of kind coin. A listing whose ticker matches no coin yet is tried
// again on each poll for 7 days.
type ExchangeListingsFeed struct {
	pool *pgxpool.Pool
	c    *clients.Clients
	// MinGap skips an exchange whose last snapshot is younger than this, so
	// a core restart does not fetch whole markets again (the poller runs
	// every feed once at start).
	MinGap time.Duration
}

// NewExchangeListings builds the feed on the database.
func NewExchangeListings(pool *pgxpool.Pool, c *clients.Clients) *ExchangeListingsFeed {
	return &ExchangeListingsFeed{pool: pool, c: c, MinGap: 12 * time.Hour}
}

func (f *ExchangeListingsFeed) Name() string            { return "exchange_listings" }
func (f *ExchangeListingsFeed) Interval() time.Duration { return 24 * time.Hour }

// Exchanges in the order they are read, with their names in reasons.
var exchangeOrder = []string{"binance", "coinbase", "okx"}
var exchangeWord = map[string]string{"binance": "Binance", "coinbase": "Coinbase", "okx": "OKX"}

// MaxNewPerSnapshot: a snapshot that adds more base assets than this at
// once is a changed API or a renamed market, not a day of listings; its new
// rows are kept as seeded and nothing is emitted.
const MaxNewPerSnapshot = 40

// pendingDays is how long an unmatched listing is retried.
const pendingDays = 7

// fiat and quote-only codes that are never a find.
var notACoin = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`usd eur gbp try brl jpy aud cad chf pln ars mxn zar uah idr ngn rub krw sgd hkd aed sek nok dkk czk huf ron inr php vnd thb`) {
		notACoin[s] = true
	}
}

func (f *ExchangeListingsFeed) fetch(ctx context.Context, ex string) (clients.Listing, *clients.Resp, error) {
	switch ex {
	case "binance":
		return f.c.Exchanges.Binance(ctx)
	case "coinbase":
		return f.c.Exchanges.Coinbase(ctx)
	}
	return f.c.Exchanges.OKX(ctx)
}

func (f *ExchangeListingsFeed) Poll(ctx context.Context) ([]Event, error) {
	ctx = clients.NoSnapshot(clients.Fresh(ctx)) // whole markets: the table is the record, not a snapshot file
	var errs []string
	for _, ex := range exchangeOrder {
		if f.MinGap > 0 {
			var recent bool
			_ = f.pool.QueryRow(ctx, `select exists (select 1 from exchange_snapshots where exchange = $1 and taken_at > now() - make_interval(secs => $2))`,
				ex, f.MinGap.Seconds()).Scan(&recent)
			if recent {
				continue
			}
		}
		l, _, err := f.fetch(ctx, ex)
		if err == nil && len(l) == 0 {
			err = fmt.Errorf("the market list came back empty")
		}
		if err != nil {
			errs = append(errs, exchangeWord[ex]+": "+err.Error())
			continue
		}
		if err := f.snapshot(ctx, ex, l); err != nil {
			errs = append(errs, exchangeWord[ex]+": "+err.Error())
		}
	}
	events, err := f.emit(ctx)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return events, fmt.Errorf("exchange listings: %s", strings.Join(errs, "; "))
	}
	return events, nil
}

// snapshot records one exchange's market: every base asset upserted, the
// new ones counted, and the snapshot row. The first snapshot of an exchange
// marks its rows seeded, and so does one that adds implausibly many.
func (f *ExchangeListingsFeed) snapshot(ctx context.Context, ex string, l clients.Listing) error {
	bases := make([]string, 0, len(l))
	quotes := make([]string, 0, len(l))
	for b, qs := range l {
		bases = append(bases, b)
		quotes = append(quotes, strings.Join(qs, ","))
	}
	return pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		// one snapshot of an exchange at a time (two cores, a slow poll)
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('exchange_listings:' || $1))`, ex); err != nil {
			return err
		}
		var first bool
		if err := tx.QueryRow(ctx, `select not exists (select 1 from exchange_snapshots where exchange = $1)`, ex).Scan(&first); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `insert into exchange_assets (exchange, base, quotes, seeded)
			select $1, b, string_to_array(q, ','), $4 from unnest($2::text[], $3::text[]) as t(b, q)
			on conflict (exchange, base) do update set quotes = excluded.quotes, last_seen = now()
			returning base, (xmax = 0)`, ex, bases, quotes, first)
		if err != nil {
			return err
		}
		var added []string
		for rows.Next() {
			var b string
			var inserted bool
			if err := rows.Scan(&b, &inserted); err != nil {
				rows.Close()
				return err
			}
			if inserted {
				added = append(added, b)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		seeded := first
		if !first && len(added) > MaxNewPerSnapshot {
			seeded = true
			if _, err := tx.Exec(ctx, `update exchange_assets set seeded = true where exchange = $1 and base = any($2)`, ex, added); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `insert into exchange_snapshots (exchange, assets, added, seeded) values ($1, $2, $3, $4)`, ex, len(bases), len(added), seeded)
		return err
	})
}

type pendingListing struct {
	exchange, base string
	quotes         []string
}

// emit matches the listings not yet emitted to CoinGecko coins and turns
// each matched coin into one event (a coin new on two exchanges the same
// day is one find naming both).
func (f *ExchangeListingsFeed) emit(ctx context.Context) ([]Event, error) {
	rows, err := f.pool.Query(ctx, `select exchange, base, quotes from exchange_assets
		where not seeded and emitted_at is null and first_seen > now() - make_interval(days => $1) order by first_seen, exchange, base`, pendingDays)
	if err != nil {
		return nil, err
	}
	var pending []pendingListing
	for rows.Next() {
		var p pendingListing
		if err := rows.Scan(&p.exchange, &p.base, &p.quotes); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(pending) == 0 {
		return nil, err
	}
	if err := f.refreshCoinList(ctx); err != nil {
		return nil, fmt.Errorf("CoinGecko coin list: %w", err)
	}
	type coin struct {
		id, name, symbol string
		matches          int
		on               []pendingListing
	}
	coins := map[string]*coin{}
	var order []string
	for _, p := range pending {
		if notACoin[strings.ToLower(p.base)] || IsMajor(p.base) {
			_, _ = f.pool.Exec(ctx, `update exchange_assets set seeded = true where exchange = $1 and base = $2`, p.exchange, p.base)
			continue
		}
		id, name, n, err := f.match(ctx, p.base)
		if err != nil {
			return nil, err
		}
		if id == "" {
			if n > 0 {
				_, _ = f.pool.Exec(ctx, `update exchange_assets set cg_matches = $3 where exchange = $1 and base = $2`, p.exchange, p.base, n)
			}
			continue
		}
		if _, err := f.pool.Exec(ctx, `update exchange_assets set cg_id = $3, cg_matches = $4, emitted_at = now() where exchange = $1 and base = $2`,
			p.exchange, p.base, id, n); err != nil {
			return nil, err
		}
		c, ok := coins[id]
		if !ok {
			c = &coin{id: id, name: name, symbol: p.base, matches: n}
			coins[id] = c
			order = append(order, id)
		}
		c.on = append(c.on, p)
	}
	if len(order) == 0 {
		return nil, nil
	}
	markets := map[string]clients.CGMarket{}
	if ms, _, err := f.c.CoinGecko.Markets(ctx, order); err == nil {
		for _, m := range ms {
			markets[m.ID] = m
		}
	}
	now := time.Now().UTC()
	events := make([]Event, 0, len(order))
	for _, id := range order {
		c := coins[id]
		var parts, names []string
		for _, p := range c.on {
			pairs := "pairs"
			if len(p.quotes) == 1 {
				pairs = "pair"
			}
			parts = append(parts, fmt.Sprintf("%s (%s %s)", exchangeWord[p.exchange], strings.Join(p.quotes, ", "), pairs))
			names = append(names, p.exchange)
		}
		reason := "Newly listed on " + andJoin(parts)
		if c.matches > 1 {
			reason += fmt.Sprintf("; the ticker %s matches %d CoinGecko coins, this is the largest", c.symbol, c.matches)
		}
		sig := map[string]float64{"new_listings": float64(len(c.on)), "symbol_matches": float64(c.matches)}
		if m, ok := markets[id]; ok {
			sig["market_cap_usd"], sig["volume_24h_usd"], sig["price_usd"] = m.MarketCap, m.TotalVolume, m.Price
		}
		sort.Strings(names)
		raw, _ := json.Marshal(map[string]any{"coingecko_id": id, "symbol": c.symbol, "exchanges": names, "symbol_matches": c.matches})
		events = append(events, Event{
			Feed: f.Name(), Kind: "coin", Identifier: id, Name: c.name, Symbol: strings.ToLower(c.symbol),
			URL: "https://www.coingecko.com/en/coins/" + id, SourceURL: "mandate:exchange_listings/" + strings.Join(names, ","), SeenAt: now,
			Signals: sig, Links: map[string]string{"coingecko": "https://www.coingecko.com/en/coins/" + id}, Raw: raw, Reason: reason,
		})
	}
	return events, nil
}

// match finds the CoinGecko coin for a ticker: the only coin with it, or,
// when several share it, the largest by market cap among them. n is how
// many coins share the ticker; id is empty when none does or none of the
// sharers trades.
func (f *ExchangeListingsFeed) match(ctx context.Context, symbol string) (id, name string, n int, err error) {
	rows, err := f.pool.Query(ctx, `select id, name from cg_coins where lower(symbol) = lower($1) order by id`, symbol)
	if err != nil {
		return "", "", 0, err
	}
	names := map[string]string{}
	var ids []string
	for rows.Next() {
		var i, nm string
		if err := rows.Scan(&i, &nm); err != nil {
			rows.Close()
			return "", "", 0, err
		}
		names[i] = nm
		ids = append(ids, i)
	}
	rows.Close()
	switch len(ids) {
	case 0:
		return "", "", 0, rows.Err()
	case 1:
		return ids[0], names[ids[0]], 1, nil
	}
	ms, _, err := f.c.CoinGecko.MarketsBySymbol(ctx, symbol)
	if err != nil {
		return "", "", len(ids), nil // tried again on the next poll
	}
	for _, m := range ms { // largest market cap first
		if _, ok := names[m.ID]; ok && m.MarketCap > 0 {
			return m.ID, names[m.ID], len(ids), nil
		}
	}
	return "", "", len(ids), nil
}

// refreshCoinList reloads cg_coins when it is empty or a day old.
func (f *ExchangeListingsFeed) refreshCoinList(ctx context.Context) error {
	var fresh bool
	if err := f.pool.QueryRow(ctx, `select coalesce(max(fetched_at) > now() - interval '24 hours', false) from cg_coins`).Scan(&fresh); err != nil {
		return err
	}
	if fresh {
		return nil
	}
	list, _, err := f.c.CoinGecko.CoinsList(ctx)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("the coin list came back empty")
	}
	return pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from cg_coins`); err != nil {
			return err
		}
		rows := make([][]any, 0, len(list))
		seen := map[string]bool{}
		for _, c := range list {
			if c.ID == "" || seen[c.ID] {
				continue
			}
			seen[c.ID] = true
			rows = append(rows, []any{c.ID, c.Symbol, c.Name})
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"cg_coins"}, []string{"id", "symbol", "name"}, pgx.CopyFromRows(rows))
		return err
	})
}

func andJoin(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
