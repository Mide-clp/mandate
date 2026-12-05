package lead

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Querier is the part of a pool or transaction the readers need. The
// validated(subject) rule the lead applies is core/internal/validated, the
// one rule the core and the worker share (migration 0058).
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}
