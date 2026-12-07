package settings

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// KeptKey is the setting that holds the subjects Mandate's users still
// have (in a wallet, a Squad or on a list), as a JSON array of subject
// ids. Mandate's core writes it (PUT /api/kept-subjects); the daily data
// snapshots, the daily condition check and research again are limited to
// it. Before the core has written it, nothing is held back.
const KeptKey = "kept_subjects"

// Kept is a SQL condition, true when the subject whose id is idExpr is
// kept, or when the core has not written the list yet.
func Kept(idExpr string) string {
	return `(not exists (select 1 from settings where key = '` + KeptKey + `') or ` + idExpr +
		`::text in (select jsonb_array_elements_text(value) from settings where key = '` + KeptKey + `'))`
}

// SetKept stores the kept subjects, replacing the list before.
func SetKept(ctx context.Context, pool *pgxpool.Pool, ids []string) error {
	if ids == nil {
		ids = []string{}
	}
	b, _ := json.Marshal(ids)
	_, err := pool.Exec(ctx, `insert into settings (key, value) values ($1, $2)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, KeptKey, b)
	return err
}
