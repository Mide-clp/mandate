// Package validated is the core's side of validated(subject), the one rule
// the core and the worker share (migration 0058, subject_validation): an
// asset is validated when it is held, promoted or exited, on a watchlist the
// operator keeps, approved at sign-off, a member of an adopted theme, or at
// status watchlist or theme (a watchlist status only a fresh Portfolio idea
// gave it does not count). The heavier analysis (the history card,
// analogues, the theme upside pick, the sentiment trend) runs only for a
// validated asset; discoveries stay light and cheap. The rule lives in SQL
// so both sides read the same words; this package only calls it.
package validated

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Querier is a pool, a connection or a transaction.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Reason is why the subject is validated, in words, or "" when it is not.
func Reason(ctx context.Context, q Querier, subjectID string) (string, error) {
	var why *string
	if err := q.QueryRow(ctx, `select subject_validation($1::uuid)`, subjectID).Scan(&why); err != nil {
		return "", err
	}
	if why == nil {
		return "", nil
	}
	return *why, nil
}

// Is reports whether the subject is validated; an error reads as not.
func Is(ctx context.Context, q Querier, subjectID string) bool {
	why, err := Reason(ctx, q, subjectID)
	return err == nil && why != ""
}

// Lister is a pool or a transaction that can list rows.
type Lister interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Set is every validated subject with the reason it is, the rule applied to
// each subject (the lead's digest reads the whole set once a day).
func Set(ctx context.Context, q Lister) (map[string]string, error) {
	rows, err := q.Query(ctx, `select id::text, why from (select id, subject_validation(id) as why from subjects) v where why is not null`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, why string
		if err := rows.Scan(&id, &why); err != nil {
			return nil, err
		}
		out[id] = why
	}
	return out, rows.Err()
}
