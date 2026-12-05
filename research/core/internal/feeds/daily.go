package feeds

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Execer is the part of a pool or a transaction the counters use.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// CountFound adds one new candidate to the feed's count for today (UTC).
// A failed count is logged and never fails the poll.
func CountFound(ctx context.Context, db Execer, feed string) {
	if _, err := db.Exec(ctx, `insert into feed_daily (day, feed, found) values ((now() at time zone 'utc')::date, $1, 1)
		on conflict (day, feed) do update set found = feed_daily.found + 1`, feed); err != nil {
		log.Printf("feed %s: count: %v", feed, err)
	}
}

// CountGated adds one gate verdict (not a retry) to every feed that found
// the candidate, and one pass when it passed. Called inside the gate's
// transaction, so a rolled back gate counts nothing.
func CountGated(ctx context.Context, db Execer, feeds []string, passed bool) error {
	p := 0
	if passed {
		p = 1
	}
	for _, f := range feeds {
		if _, err := db.Exec(ctx, `insert into feed_daily (day, feed, gated, passed) values ((now() at time zone 'utc')::date, $1, 1, $2)
			on conflict (day, feed) do update set gated = feed_daily.gated + 1, passed = feed_daily.passed + $2`, f, p); err != nil {
			return err
		}
	}
	return nil
}

// DayCount is one feed's counts for one day.
type DayCount struct {
	Day    string `json:"day"`
	Feed   string `json:"feed"`
	Found  int    `json:"found"`
	Gated  int    `json:"gated"`
	Passed int    `json:"passed"`
}

// Daily reads the counts for the last days days (today included, UTC),
// newest first, with every feed that has a row in the window on every day
// (zeros included) so a chart has no gaps.
func Daily(ctx context.Context, pool *pgxpool.Pool, days int) ([]DayCount, error) {
	if days < 1 {
		days = 1
	}
	rows, err := pool.Query(ctx, `with d as (
			select generate_series((now() at time zone 'utc')::date - ($1::int - 1), (now() at time zone 'utc')::date, interval '1 day')::date as day
		), f as (
			select distinct feed from feed_daily where day >= (now() at time zone 'utc')::date - ($1::int - 1)
			union select feed from feed_status
		)
		select to_char(d.day, 'YYYY-MM-DD'), f.feed, coalesce(x.found, 0), coalesce(x.gated, 0), coalesce(x.passed, 0)
		from d cross join f left join feed_daily x on x.day = d.day and x.feed = f.feed
		order by d.day desc, f.feed`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var c DayCount
		if err := rows.Scan(&c.Day, &c.Feed, &c.Found, &c.Gated, &c.Passed); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
