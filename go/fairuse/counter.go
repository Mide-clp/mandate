package fairuse

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MemCounter counts in memory (one process; lost on restart).
type MemCounter struct {
	mu sync.Mutex
	n  map[string]int
}

// NewMemCounter returns an empty counter.
func NewMemCounter() *MemCounter { return &MemCounter{n: map[string]int{}} }

func memKey(day time.Time, subject, resource string) string {
	return day.Format("2006-01-02") + "\x00" + subject + "\x00" + resource
}

func (m *MemCounter) Incr(_ context.Context, day time.Time, subject, resource string, max int) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(day, subject, resource)
	if m.n[k] >= max {
		return m.n[k], false, nil
	}
	m.n[k]++
	return m.n[k], true, nil
}

func (m *MemCounter) Count(_ context.Context, day time.Time, subject, resource string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.n[memKey(day, subject, resource)], nil
}

// PGCounter counts in usage_daily (base migration 0004), shared by every
// process and kept across restarts. The increment is one statement, so two
// processes can never both take the last call of an allowance.
type PGCounter struct{ Pool *pgxpool.Pool }

func (p PGCounter) Incr(ctx context.Context, day time.Time, subject, resource string, max int) (int, bool, error) {
	var n int
	err := p.Pool.QueryRow(ctx, `
insert into usage_daily (day, subject, resource, calls) values ($1, $2, $3, 1)
on conflict (day, subject, resource) do update
   set calls = usage_daily.calls + 1, updated_at = now()
 where usage_daily.calls < $4
returning calls`, day, subject, resource, max).Scan(&n)
	if err == nil {
		return n, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		c, cerr := p.Count(ctx, day, subject, resource)
		return c, false, cerr
	}
	return 0, false, err
}

func (p PGCounter) Count(ctx context.Context, day time.Time, subject, resource string) (int, error) {
	var n int
	err := p.Pool.QueryRow(ctx, `select coalesce((select calls from usage_daily where day = $1 and subject = $2 and resource = $3), 0)`, day, subject, resource).Scan(&n)
	return n, err
}
