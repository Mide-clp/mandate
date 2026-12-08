// Package usercoins says which coins Mandate may work on: only coins a
// person brought. A coin is still had while it is in the latest holdings
// read of a wallet someone signed in with or entered (a team's vault too),
// or on someone's list. Mandate starts no note, research or check on any
// other coin, and lists none.
package usercoins

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SQL selects the mints still had (one column, mint), for "mint in (...)".
const SQL = `select h.mint from mandate.analyst_holding h
	join (select wallet_hash, max(read_at) as at from mandate.analyst_holding group by wallet_hash) l
	  on l.wallet_hash = h.wallet_hash and l.at = h.read_at
	where h.judged
	union select mint from mandate.user_list`

// Mints are the coins still had.
func Mints(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, SQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Has says whether a coin is still had.
func Has(ctx context.Context, pool *pgxpool.Pool, mint string) bool {
	var ok bool
	_ = pool.QueryRow(ctx, `select exists (select 1 from (`+SQL+`) x where mint = $1)`, mint).Scan(&ok)
	return ok
}

// NotesSQL selects the ids of the notes people brought (one column, id):
// every note but those the daily watch-set rounds wrote, which ran until
// 7 December 2026. Those are never counted in Mandate's overall figures; a
// person's own Record and Activity, scoped to the coins they brought, show
// every note on those coins.
const NotesSQL = `select n.id from mandate.analyst_note n where not exists (
		select 1 from mandate.analyst_note o
		join mandate.watchset_batch b on o.created_at >= b.started_at and o.created_at <= coalesce(b.finished_at, b.started_at + interval '3 hours')
		where o.mint in (select mint from mandate.watchset_coin) and (o.id = n.id or o.id = n.retry_note_id))`
