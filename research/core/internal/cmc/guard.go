package cmc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The daily credit guard, like the worker's Blockscout one: the day's
// credits are counted in api_calls (host Host), and calls stop before the
// plan's limits rather than at them.
//
//   - DailyCeiling: no call past it. 450 a day for 31 days is 13,950, under
//     the 15,000 month, so the day alone keeps the month.
//   - DailyReserve: the last 150 of the day are kept for the scheduled price
//     check (Essential); the id map, DEX prices and watchlist views
//     (Optional) stop at 300.
//   - MonthReserve: Optional calls stop when fewer than 1,500 of the month
//     are left, and every call stops under MonthFloor (100). The month's use
//     is the larger of Mandate's own count and what /v1/key/info last
//     said, so use of the key elsewhere is counted too.
const (
	DailyCeiling = 450
	DailyReserve = 150
	MonthReserve = 1500
	MonthFloor   = 100
)

// PGGuard is the guard over the database.
type PGGuard struct{ Pool *pgxpool.Pool }

// Usage is what the guard knows of the key's credits, for Settings.
type Usage struct {
	Today      int        `json:"today"`
	Month      int        `json:"month"`
	MonthLimit int        `json:"month_limit"`
	DayCeiling int        `json:"day_ceiling"`
	DayReserve int        `json:"day_reserve"`
	KeyInfoAt  *time.Time `json:"key_info_at,omitempty"`
}

// ReadUsage reads the day's and the month's credits: Mandate's own
// count, raised to /v1/key/info's when that was read this month and is
// higher, and the month's limit from /v1/key/info when known.
func ReadUsage(ctx context.Context, pool *pgxpool.Pool) (Usage, error) {
	u := Usage{MonthLimit: MonthlyCredits, DayCeiling: DailyCeiling, DayReserve: DailyReserve}
	if pool == nil {
		return u, nil
	}
	err := pool.QueryRow(ctx, `select
			coalesce((select calls from api_calls where host = $1 and day = (now() at time zone 'utc')::date), 0),
			coalesce((select sum(calls) from api_calls where host = $1
				and day >= date_trunc('month', now() at time zone 'utc')::date), 0)::int`, Host).Scan(&u.Today, &u.Month)
	if err != nil {
		return u, err
	}
	var dayUsed, monthUsed, monthLimit *int
	var at time.Time
	if pool.QueryRow(ctx, `select day_used, month_used, month_limit, read_at from cmc_key_usage where one`).
		Scan(&dayUsed, &monthUsed, &monthLimit, &at) == nil {
		u.KeyInfoAt = &at
		now := time.Now().UTC()
		if at.UTC().Year() == now.Year() && at.UTC().Month() == now.Month() {
			if monthUsed != nil && *monthUsed > u.Month {
				u.Month = *monthUsed
			}
			if monthLimit != nil && *monthLimit > 0 {
				u.MonthLimit = *monthLimit
			}
		}
		if at.UTC().Format("2006-01-02") == now.Format("2006-01-02") && dayUsed != nil && *dayUsed > u.Today {
			u.Today = *dayUsed
		}
	}
	return u, nil
}

// Allow is the guard's rule, apart from the database: whether a call of a
// class costing credits may go ahead given the usage, and why not.
func Allow(u Usage, class Class, credits int) (bool, string) {
	left := u.MonthLimit - u.Month
	if left-credits < MonthFloor {
		return false, fmt.Sprintf("the month's credits are nearly spent (%d of %d used); calls stop under %d left", u.Month, u.MonthLimit, MonthFloor)
	}
	if class == Optional && left-credits < MonthReserve {
		return false, fmt.Sprintf("%d of the month's %d credits are left; below %d only the scheduled price check may call", left, u.MonthLimit, MonthReserve)
	}
	ceiling := DailyCeiling
	if class == Optional {
		ceiling = DailyCeiling - DailyReserve
	}
	if u.Today+credits > ceiling {
		if class == Optional {
			return false, fmt.Sprintf("%d credits used today; the last %d of the day's %d are kept for the scheduled price check", u.Today, DailyReserve, DailyCeiling)
		}
		return false, fmt.Sprintf("the day's %d credits are used; the next UTC day starts again", DailyCeiling)
	}
	return true, ""
}

// Take checks the rule, then reserves the credits in api_calls in one
// statement that refuses to pass the day's ceiling for the class.
func (g PGGuard) Take(ctx context.Context, class Class, credits int) (bool, string, error) {
	if g.Pool == nil {
		return false, "no database to count credits in", nil
	}
	u, err := ReadUsage(ctx, g.Pool)
	if err != nil {
		return false, "", err
	}
	if ok, why := Allow(u, class, credits); !ok {
		return false, why, nil
	}
	ceiling := DailyCeiling
	if class == Optional {
		ceiling = DailyCeiling - DailyReserve
	}
	var n int
	err = g.Pool.QueryRow(ctx, `insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, $1, $2)
		on conflict (day, host) do update set calls = api_calls.calls + excluded.calls, updated_at = now()
		where api_calls.calls + excluded.calls <= $3
		returning calls`, Host, credits, ceiling).Scan(&n)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Sprintf("the day's credits for this kind of call are used (ceiling %d)", ceiling), nil
		}
		return false, "", err
	}
	return true, "", nil
}

// Settle moves the day's count from the reservation to what the call cost.
func (g PGGuard) Settle(ctx context.Context, reserved, actual int) {
	if g.Pool == nil || reserved == actual {
		return
	}
	_, _ = g.Pool.Exec(ctx, `update api_calls set calls = greatest(0, calls + $2), updated_at = now()
		where host = $1 and day = (now() at time zone 'utc')::date`, Host, actual-reserved)
}

// SaveKeyInfo keeps what /v1/key/info said, for the guard and Settings.
func SaveKeyInfo(ctx context.Context, pool *pgxpool.Pool, k *KeyInfo) error {
	if pool == nil || k == nil {
		return nil
	}
	_, err := pool.Exec(ctx, `insert into cmc_key_usage (one, day_used, month_used, month_limit, minute_limit, read_at)
		values (true, $1, $2, nullif($3, 0), nullif($4, 0), now())
		on conflict (one) do update set day_used = excluded.day_used, month_used = excluded.month_used,
			month_limit = excluded.month_limit, minute_limit = excluded.minute_limit, read_at = now()`,
		k.DayUsed, k.MonthUsed, k.MonthLimit, k.MinuteLimit)
	return err
}

// KeyInfoEvery is how often the usage is read from /v1/key/info (no credits).
const KeyInfoEvery = time.Hour

// RefreshKeyInfo reads /v1/key/info when the last read is older than
// KeyInfoEvery, and keeps it.
func RefreshKeyInfo(ctx context.Context, pool *pgxpool.Pool, c *Client) {
	if !c.On() || pool == nil {
		return
	}
	var at time.Time
	if pool.QueryRow(ctx, `select read_at from cmc_key_usage where one`).Scan(&at) == nil && time.Since(at) < KeyInfoEvery {
		return
	}
	k, err := c.KeyUsage(ctx)
	if err != nil {
		return
	}
	_ = SaveKeyInfo(ctx, pool, k)
}
