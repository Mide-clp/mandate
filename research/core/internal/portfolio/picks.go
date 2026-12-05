package portfolio

// Mandate picks: the one list Mandate owns. Watching a coin (the
// lifecycle verb, PUT /api/subjects/{id}/status to watchlist, from Home, the
// case panel, the asset page or Research) puts it on this list with the
// price it had the moment Watch was pressed, so a watched coin shows on the
// Watchlists page. The add is idempotent: a coin already on the list keeps
// its row, its entry price and its history. A coin that is later rejected
// or dropped keeps its row too; the row reads as rejected from the subject's
// status (see selectItems), so nothing is silently deleted.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// MandateListName is the seeded name of Mandate list (0013).
const MandateListName = "Desk watchlist"

// MandateList returns Mandate list's id and name, creating the row if a
// hand edit removed it (0013 seeds it, the unique index keeps it single).
func MandateList(ctx context.Context, q pgx.Tx) (string, string, error) {
	var id, name string
	err := q.QueryRow(ctx, `select id::text, name from watchlists where owner = 'mandate' and purpose is null`).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = q.QueryRow(ctx, `insert into watchlists (owner, name) values ('mandate', $1)
			on conflict (owner) where owner = 'mandate' and purpose is null do update set name = watchlists.name returning id::text, name`, MandateListName).Scan(&id, &name)
	}
	return id, name, err
}

// PickTarget is what the price sources need for a subject: its own identity
// when it has a price route (a coin by CoinGecko id, a token by contract),
// else the resolver's answer (subject_tokens: a CoinGecko id, or a Solana
// mint for DexScreener). ok is false for a subject nothing can price, such
// as a protocol with no token yet; it is still watched, with no entry price.
func PickTarget(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, subjectID string) (prices.Target, bool, error) {
	var t prices.Target
	var cg, mint string
	err := q.QueryRow(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.symbol, ''),
			coalesce(t.coingecko_id, ''), coalesce(t.solana_mint, '')
		from subjects s left join subject_tokens t on t.subject_id = s.id where s.id = $1`, subjectID).
		Scan(&t.SubjectID, &t.Kind, &t.Chain, &t.Identifier, &t.Symbol, &cg, &mint)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, false, ErrNotFound
	}
	if err != nil {
		return t, false, err
	}
	return pickRoute(t, cg, mint)
}

// pickRoute is the pure part of PickTarget.
func pickRoute(t prices.Target, coingeckoID, mint string) (prices.Target, bool, error) {
	kind := strings.ToLower(t.Kind)
	switch {
	case kind == "coin" || kind == "stock" || kind == "fx" || kind == "cash":
		return t, prices.Route(t) != "", nil
	case (kind == "token" || kind == "memecoin") && t.Identifier != "" && t.Chain != "":
		return t, true, nil
	case coingeckoID != "":
		return prices.Target{SubjectID: t.SubjectID, Kind: "coin", Identifier: coingeckoID, Symbol: t.Symbol}, true, nil
	case mint != "":
		return prices.Target{SubjectID: t.SubjectID, Kind: "token", Chain: "solana", Identifier: mint, Symbol: t.Symbol}, true, nil
	}
	return t, false, nil
}

// Entry is a price noted for a new list row.
type Entry struct {
	Price  *float64
	At     *time.Time
	Source string
}

// Quoter prices targets; prices.Quote over the live sources in the core,
// a fixture in tests.
type Quoter func(ctx context.Context, targets []prices.Target, now time.Time) ([]prices.Mark, []string)

// LiveQuoter quotes through the process's shared sources.
func LiveQuoter(src *prices.Sources) Quoter {
	return func(ctx context.Context, targets []prices.Target, now time.Time) ([]prices.Mark, []string) {
		return prices.Quote(ctx, src, targets, now)
	}
}

// QuoteEntry prices a subject now, within a short deadline so a slow source
// never holds the Watch answer for long. No price is an empty Entry, not an
// error: the row is still added and says it has no entry price.
func QuoteEntry(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, quote Quoter, subjectID string, now time.Time) Entry {
	t, ok, err := PickTarget(ctx, q, subjectID)
	if err != nil || !ok || quote == nil {
		return Entry{}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	marks, _ := quote(ctx, []prices.Target{t}, now)
	for _, m := range marks {
		if m.Price > 0 {
			p, at := m.Price, now.UTC()
			return Entry{Price: &p, At: &at, Source: m.Source}
		}
	}
	return Entry{}
}

// AddPick puts a subject on Mandate picks inside the caller's transaction.
// Idempotent: a subject already on the list keeps its row (and its entry
// price) and created is false. actor is "user" when the operator pressed
// Watch, "mandate" when Mandate picked it.
func AddPick(ctx context.Context, tx pgx.Tx, subjectID, actor string, e Entry, note string) (itemID string, created bool, err error) {
	listID, _, err := MandateList(ctx, tx)
	if err != nil {
		return "", false, err
	}
	if actor != "mandate" {
		actor = "user"
	}
	var noteArg any
	if strings.TrimSpace(note) != "" {
		noteArg = strings.TrimSpace(note)
	}
	err = tx.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price, entry_price_at, added_by, note)
		values ($1, $2, $3, $4, $5, $6) on conflict (watchlist_id, subject_id) do nothing returning id::text`,
		listID, subjectID, e.Price, e.At, actor, noteArg).Scan(&itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `select id::text from watchlist_items where watchlist_id = $1 and subject_id = $2`, listID, subjectID).Scan(&itemID)
		return itemID, false, err
	}
	return itemID, err == nil, err
}

// OnList is one list a subject is on, for the asset page.
type OnList struct {
	WatchlistID string     `json:"watchlist_id"`
	Name        string     `json:"name"`
	Owner       string     `json:"owner"`
	ItemID      string     `json:"item_id"`
	AddedAt     time.Time  `json:"added_at"`
	AddedBy     string     `json:"added_by"`
	EntryPrice  *float64   `json:"entry_price"`
	EntryAt     *time.Time `json:"entry_price_at"`
}

// ListsOf returns every list a subject is on, Mandate list first.
func ListsOf(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, subjectID string) ([]OnList, error) {
	rows, err := q.Query(ctx, `select w.id::text, w.name, w.owner, i.id::text, i.added_at, i.added_by, i.entry_price::float8, i.entry_price_at
		from watchlist_items i join watchlists w on w.id = i.watchlist_id where i.subject_id = $1
		order by (w.owner = 'mandate' and w.purpose is null) desc, (w.owner = 'mandate') desc, i.added_at`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OnList{}
	for rows.Next() {
		var o OnList
		if err := rows.Scan(&o.WatchlistID, &o.Name, &o.Owner, &o.ItemID, &o.AddedAt, &o.AddedBy, &o.EntryPrice, &o.EntryAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
