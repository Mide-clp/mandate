package labels

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is the part of a pool or transaction the writers need.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func cgPairs() (cats, ls []string) {
	for _, c := range CGTagCategories() {
		cats = append(cats, c)
		ls = append(ls, CGCategory[c])
	}
	return cats, ls
}

// coinTags is a coin id's labels from its category tags (coin_categories).
const coinTags = `select cc.coin_id, array_agg(distinct m.label order by m.label) as labels
	from coin_categories cc join unnest($1::text[], $2::text[]) as m(cat, label) on m.cat = cc.category_id
	group by cc.coin_id`

// ApplyCoinTags adds each coin's category labels to the coin finds the
// Scout has not read yet (the Scout's labels are left as it set them) and
// to every coin asset. Labels already there stay.
func ApplyCoinTags(ctx context.Context, db Execer) error {
	cats, ls := cgPairs()
	if _, err := db.Exec(ctx, `update candidates c set labels = (select array(select distinct x from unnest(c.labels || t.labels) as x))
		from (`+coinTags+`) t
		where c.kind = 'coin' and c.identifier = t.coin_id and c.scout is null and not (c.labels @> t.labels)`, cats, ls); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `update subjects s set labels = (select array(select distinct x from unnest(s.labels || t.labels) as x))
		from (`+coinTags+`) t
		where s.kind = 'coin' and s.identifier = t.coin_id and not (s.labels @> t.labels)`, cats, ls)
	return err
}

// FillSubjects labels the assets that have none: from the newest find
// with labels that became them, Stock for a stock, and the category tags
// for a coin.
func FillSubjects(ctx context.Context, db Execer) error {
	if _, err := db.Exec(ctx, `update subjects s set labels = c.labels
		from (select distinct on (subject_id) subject_id, labels from candidates
			where subject_id is not null and labels <> '{}' order by subject_id, last_seen desc) c
		where c.subject_id = s.id and s.labels = '{}'`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `update subjects set labels = '{Stock}' where kind = 'stock' and labels = '{}'`); err != nil {
		return err
	}
	return ApplyCoinTags(ctx, db)
}

// FromCandidate gives an asset its find's labels when it has none yet
// (the safety check, when a find passes and becomes an asset).
func FromCandidate(ctx context.Context, db Execer, subjectID, candidateID string) error {
	_, err := db.Exec(ctx, `update subjects s set labels = c.labels from candidates c
		where s.id = $1 and c.id = $2 and s.labels = '{}' and c.labels <> '{}'`, subjectID, candidateID)
	return err
}

// FillSubject labels one asset that has none yet, the way FillSubjects does
// for all (an asset you add to a watchlist gets its labels at once).
func FillSubject(ctx context.Context, db Execer, subjectID string) error {
	if _, err := db.Exec(ctx, `update subjects s set labels = coalesce(
			(select c.labels from candidates c where c.subject_id = s.id and c.labels <> '{}' order by c.last_seen desc limit 1),
			case when s.kind = 'stock' then '{Stock}'::text[] end, s.labels)
		where s.id = $1 and s.labels = '{}'`, subjectID); err != nil {
		return err
	}
	cats, ls := cgPairs()
	_, err := db.Exec(ctx, `update subjects s set labels = (select array(select distinct x from unnest(s.labels || t.labels) as x))
		from (`+coinTags+`) t
		where s.id = $3 and s.kind = 'coin' and s.identifier = t.coin_id and not (s.labels @> t.labels)`, cats, ls, subjectID)
	return err
}
