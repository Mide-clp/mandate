package portfolio

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StaleThesis is one standing thesis version that is out of date, for the
// notifications sweep (core/internal/notify/watch): the version, its asset,
// the asset's ticker, and the short and whole reason the thesis block shows.
type StaleThesis struct {
	ThesisID  string
	SubjectID string
	Label     string
	Short     string
	Sentence  string
}

// StaleTheses decides every standing version (active or broken) at once.
// It may read EDGAR for an asset whose newest report is newer than its
// version (staleIndex), so callers run it every half hour, not every minute.
func StaleTheses(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]StaleThesis, error) {
	rows, err := pool.Query(ctx, `select distinct t.subject_id::text from thesis t join subjects s on s.id = t.subject_id
		where t.status in ('active', 'broken') and s.kind <> 'theme'`)
	if err != nil {
		return nil, err
	}
	var sids []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			sids = append(sids, s)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	idx, err := staleIndex(ctx, pool, sids, now)
	if err != nil || len(idx) == 0 {
		return nil, err
	}
	ids := make([]string, 0, len(idx))
	for id := range idx {
		ids = append(ids, id)
	}
	rows, err = pool.Query(ctx, `select t.id::text, t.subject_id::text, coalesce(s.symbol, s.name, s.identifier, s.id::text)
		from thesis t join subjects s on s.id = t.subject_id where t.id = any($1::uuid[]) order by 3`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StaleThesis
	for rows.Next() {
		var x StaleThesis
		if err := rows.Scan(&x.ThesisID, &x.SubjectID, &x.Label); err != nil {
			return nil, err
		}
		if st := idx[x.ThesisID]; st != nil {
			x.Short, x.Sentence = st.Short, st.Sentence
			var locked bool
			_ = pool.QueryRow(ctx, `select exists (select 1 from trade_theses where thesis_id = $1 and released_at is null)`, x.ThesisID).Scan(&locked)
			if locked {
				x.Sentence = LockedStaleSentence(x.Short)
			}
			out = append(out, x)
		}
	}
	return out, rows.Err()
}
