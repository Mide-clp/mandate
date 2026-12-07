// Package yours keeps what a signed-in wallet did itself (research in depth
// it started, coins it added to or took off its list) and reads it back with
// the questions it asked. Only that wallet ever sees these: callers check
// that the wallet signed in is the wallet asked about.
package yours

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/notes"
)

// Kinds of thing a wallet did.
const (
	Dive       = "dive"
	ListAdd    = "list_add"
	ListRemove = "list_remove"
	Ask        = "ask"
	// Pattern: Mandate found the wallet's pattern (the event's symbol is
	// the exit's key). Sale: Mandate prepared a sale that follows it.
	Pattern = "pattern"
	Sale    = "sale"
)

// Event is one thing a wallet did on a coin.
type Event struct {
	ID     string
	Kind   string
	Mint   string
	Symbol string
	At     time.Time
}

// Record keeps one thing wallet did. A failure is returned for logging only:
// what the wallet did has already happened.
func Record(ctx context.Context, pool *pgxpool.Pool, wallet, kind, mint, symbol string) error {
	if pool == nil || wallet == "" || mint == "" {
		return nil
	}
	_, err := pool.Exec(ctx, `insert into mandate.user_event (wallet_hash, kind, mint, symbol) values ($1, $2, $3, $4)`,
		notes.WalletHash(wallet), kind, mint, symbol)
	return err
}

// Of is what wallet did, newest first, at most limit: its events and the
// questions it asked about coins.
func Of(ctx context.Context, pool *pgxpool.Pool, wallet string, limit int) ([]Event, error) {
	wh := notes.WalletHash(wallet)
	rows, err := pool.Query(ctx, `select id, kind, mint, symbol, at from (
			select 'e' || e.id::text as id, e.kind, e.mint, e.symbol, e.at
			from mandate.user_event e where e.wallet_hash = $1
			union all
			select 'a' || a.ask_id, 'ask', s.mint,
				coalesce((select n.symbol from mandate.analyst_note n where n.mint = s.mint and n.symbol <> '' order by n.id desc limit 1), ''),
				a.asked_at
			from mandate.research_ask a join mandate.research_subject s on s.subject_id = a.subject_id
			where a.wallet_hash = $1
		) x order by at desc, id desc limit $2`, wh, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.Mint, &e.Symbol, &e.At); err != nil {
			return nil, err
		}
		e.At = e.At.UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// Forget removes everything kept on what wallet did, and whose its questions
// were (DELETE /api/me).
func Forget(ctx context.Context, pool *pgxpool.Pool, wallet string) error {
	wh := notes.WalletHash(wallet)
	if _, err := pool.Exec(ctx, `delete from mandate.user_event where wallet_hash = $1`, wh); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `delete from mandate.wallet_pattern where wallet_hash = $1`, wh); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `delete from mandate.research_ask where wallet_hash = $1`, wh)
	return err
}
