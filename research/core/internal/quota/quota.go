// Package quota counts calls to a metered data API per UTC day in one
// table (api_calls, migration 0036), so every part of Mandate that
// spends the same key shares one allowance: the core's price loop, the
// core's stock identity resolver and the worker's research tools all spend
// the one free FMP key (250 calls a day). Each caller takes a call only
// while the day's count is under its own ceiling; the price loop's ceiling
// is lower than research's, so a busy day of quotes never leaves a deep
// dive without its few calls. The worker's twin is worker/worker/quota.py;
// a test keeps the numbers equal.
package quota

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// FMP is the host every FMP call is counted under.
const FMP = "financialmodelingprep.com"

const (
	// FMPDailyLimit is FMP's free tier: 250 calls a day for the key.
	FMPDailyLimit = 250
	// FMPCeiling is what Mandate lets itself use, 20 under the limit
	// for headroom (a retry, a clock skew between the two counters).
	FMPCeiling = 230
	// FMPPriceCeiling is where the price loop stops: 40 calls a day stay
	// for identity and research, which spend one profile call per stock.
	FMPPriceCeiling = 190
)

// Querier is what Take needs: a pool, a connection or a transaction.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Take counts one call to host for today (UTC) when the day's count is
// under ceiling, and answers whether the call may go ahead and the count
// after it. A database error refuses the call: an uncounted call could
// spend the operator's allowance blind.
func Take(ctx context.Context, q Querier, host string, ceiling int) (bool, int, error) {
	var n int
	err := q.QueryRow(ctx, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, 1)
		on conflict (day, host) do update set calls = api_calls.calls + 1, updated_at = now()
		where api_calls.calls < $2
		returning calls`, host, ceiling).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ceiling, nil
	}
	if err != nil {
		return false, 0, err
	}
	if n > ceiling {
		return false, n, nil
	}
	return true, n, nil
}

// Used is today's count for host (0 when nothing was called).
func Used(ctx context.Context, q Querier, host string) int {
	var n int
	_ = q.QueryRow(ctx, `select coalesce((select calls from api_calls where day = (now() at time zone 'utc')::date and host = $1), 0)`, host).Scan(&n)
	return n
}

// Today is the UTC day the counts are kept under.
func Today(now time.Time) string { return now.UTC().Format("2006-01-02") }
