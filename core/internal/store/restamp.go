package store

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Anchor pairs a moment on the database's clock with the story time it
// stands for. The sample team is played through the normal routes in a
// few seconds; Restamp then moves every time written during that play to
// the moment of the story it belongs to.
type Anchor struct {
	Wall  time.Time
	Story time.Time
}

// Clock is the database's clock now (clock_timestamp, not the
// transaction's start), the clock every default now() writes with.
func (s *Store) Clock(ctx context.Context) (time.Time, error) {
	var t time.Time
	err := s.Pool.QueryRow(ctx, `select clock_timestamp()`).Scan(&t)
	return t.UTC(), err
}

// Restamp rewrites the team's times written at or after since: each one
// becomes the story time of the last anchor at or before it, plus how long
// after that anchor it was written. Dates (a grade's due day, a day of
// usage) move back by the days between since and storyDay. Every table of
// the mandate schema with a team_id is covered, and the saved answers the
// team's facts cite. Times before since (a check's own time, a price's
// recorded time) are left as they are.
func (s *Store) Restamp(ctx context.Context, teamID int64, since time.Time, storyDay time.Time, anchors []Anchor) error {
	if len(anchors) == 0 {
		return nil
	}
	sort.SliceStable(anchors, func(i, j int) bool { return anchors[i].Wall.Before(anchors[j].Wall) })
	if anchors[0].Wall.After(since) {
		anchors = append([]Anchor{{Wall: since, Story: anchors[0].Story}}, anchors...)
	}
	walls := make([]time.Time, len(anchors))
	stories := make([]time.Time, len(anchors))
	for i, a := range anchors {
		walls[i], stories[i] = a.Wall, a.Story
	}
	// Only what was written while playing: a time set ahead on purpose (a
	// fix's expiry) is past the end of the play and stays.
	until, err := s.Clock(ctx)
	if err != nil {
		return err
	}
	days := int(since.UTC().Truncate(24*time.Hour).Sub(storyDay.UTC().Truncate(24*time.Hour)).Hours() / 24)

	rows, err := s.Pool.Query(ctx, `select c.table_name, c.column_name, c.data_type from information_schema.columns c
		where c.table_schema = 'mandate' and c.data_type in ('timestamp with time zone', 'date')
		and exists (select 1 from information_schema.columns t where t.table_schema = 'mandate' and t.table_name = c.table_name
			and t.column_name = 'team_id')
		and exists (select 1 from information_schema.tables b where b.table_schema = 'mandate' and b.table_name = c.table_name
			and b.table_type = 'BASE TABLE')
		order by c.table_name, c.column_name`)
	if err != nil {
		return err
	}
	type col struct{ table, column, kind string }
	var cols []col
	for rows.Next() {
		var c col
		if err := rows.Scan(&c.table, &c.column, &c.kind); err != nil {
			rows.Close()
			return err
		}
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// The anchors as a table: each covers the times from its wall moment to
	// the next one's.
	const anchorsSQL = `(select w as wall, st as story, lead(w) over (order by w) as next
		from unnest($3::timestamptz[], $4::timestamptz[]) as u(w, st))`
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, c := range cols {
		var q string
		var args []any
		if c.kind == "date" {
			if days <= 0 {
				continue
			}
			q = fmt.Sprintf(`update mandate.%q set %q = %q - $3::int where team_id = $1 and %q >= $2::date`, c.table, c.column, c.column, c.column)
			args = []any{teamID, since, days}
		} else {
			q = fmt.Sprintf(`update mandate.%q x set %q = a.story + (x.%q - a.wall) from %s a
				where x.team_id = $1 and x.%q >= $2 and x.%q <= $5 and x.%q >= a.wall and (a.next is null or x.%q < a.next)`,
				c.table, c.column, c.column, anchorsSQL, c.column, c.column, c.column, c.column)
			args = []any{teamID, since, walls, stories, until}
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return fmt.Errorf("restamp %s.%s: %w", c.table, c.column, err)
		}
	}
	if _, err := tx.Exec(ctx, `update mandate.response x set fetched_at = a.story + (x.fetched_at - a.wall) from `+anchorsSQL+` a
		where x.hash in (select response_hash from mandate.fact where team_id = $1 and response_hash is not null)
		and x.fetched_at >= $2 and x.fetched_at <= $5 and x.fetched_at >= a.wall and (a.next is null or x.fetched_at < a.next)`,
		teamID, since, walls, stories, until); err != nil {
		return fmt.Errorf("restamp saved answers: %w", err)
	}
	return tx.Commit(ctx)
}
