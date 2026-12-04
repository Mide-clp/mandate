package store

import (
	"context"
	"time"

	"github.com/mide-clp/mandate/internal/record"
)

// GradeRow is one stored grade (F29) with what it grades.
type GradeRow struct {
	ID             int64      `json:"id"`
	TeamID         int64      `json:"-"`
	RunID          int64      `json:"run_id"`
	LineNumber     int        `json:"line_number"`
	HorizonDays    int        `json:"horizon_days"`
	DueOn          time.Time  `json:"due_on"`
	Status         string     `json:"status"`
	ReadingThen    *float64   `json:"reading_then"`
	InsideLimit    *bool      `json:"inside_limit"`
	TokenChangePct *float64   `json:"token_change_pct"`
	FactIDs        []int64    `json:"fact_ids"`
	Sentence       string     `json:"sentence"`
	GradedAt       *time.Time `json:"graded_at"`
}

// CreateGrades writes the 7- and 30-day grade rows (status due) for a run
// whose memo was written at written. Calling it again changes nothing.
func (s *Store) CreateGrades(ctx context.Context, teamID, runID int64, written time.Time) error {
	for _, h := range record.Horizons {
		if _, err := s.Pool.Exec(ctx, `insert into mandate.grade (team_id, run_id, horizon_days, due_on, status) values ($1, $2, $3, $4, 'due')
			on conflict (run_id, horizon_days) do nothing`, teamID, runID, h, record.DueOn(written, h)); err != nil {
			return err
		}
	}
	return nil
}

const gradeCols = `g.id, g.team_id, g.run_id, coalesce(l.number, 0), g.horizon_days, g.due_on, g.status, g.reading_then::float8, g.inside_limit,
	g.token_change_pct::float8, g.fact_ids, g.sentence, g.graded_at`

const gradeFrom = ` from mandate.grade g join mandate.run r on r.id = g.run_id and r.team_id = g.team_id
	left join mandate.policy_line l on l.id = r.policy_line_id`

func (s *Store) grades(ctx context.Context, q string, args ...any) ([]GradeRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+gradeCols+gradeFrom+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GradeRow{}
	for rows.Next() {
		var g GradeRow
		if err := rows.Scan(&g.ID, &g.TeamID, &g.RunID, &g.LineNumber, &g.HorizonDays, &g.DueOn, &g.Status, &g.ReadingThen, &g.InsideLimit,
			&g.TokenChangePct, &g.FactIDs, &g.Sentence, &g.GradedAt); err != nil {
			return nil, err
		}
		g.DueOn = g.DueOn.UTC()
		out = append(out, g)
	}
	return out, rows.Err()
}

// Grades lists a team's grades, newest memo first; with runID > 0 only
// that run's.
func (s *Store) Grades(ctx context.Context, teamID, runID int64) ([]GradeRow, error) {
	return s.grades(ctx, ` where g.team_id = $1 and ($2 = 0 or g.run_id = $2) order by g.run_id desc, g.horizon_days`, teamID, runID)
}

// DueGrades lists every team's grades still due on or before day, oldest
// first.
func (s *Store) DueGrades(ctx context.Context, day time.Time, limit int) ([]GradeRow, error) {
	return s.grades(ctx, ` where g.status = 'due' and g.due_on <= $1::date order by g.due_on, g.id limit $2`, day.UTC().Format("2006-01-02"), limit)
}

// SaveGrade stores a grade's result. A grade that could not be made stays
// due with its sentence, so it is tried again the next day.
func (s *Store) SaveGrade(ctx context.Context, teamID, id int64, g record.Grade, factIDs []int64, at time.Time) error {
	if factIDs == nil {
		factIDs = []int64{}
	}
	if g.Status != record.Graded {
		_, err := s.Pool.Exec(ctx, `update mandate.grade set sentence = $3 where team_id = $1 and id = $2 and status = 'due'`, teamID, id, g.Sentence)
		return err
	}
	_, err := s.Pool.Exec(ctx, `update mandate.grade set status = 'graded', reading_then = $3, inside_limit = $4, token_change_pct = $5,
		fact_ids = $6, sentence = $7, graded_at = $8 where team_id = $1 and id = $2 and status = 'due'`,
		teamID, id, g.ReadingThen, g.InsideLimit, g.TokenChangePct, factIDs, g.Sentence, at)
	return err
}

// DayValue is one day's value and the fact it came from.
type DayValue struct {
	Day    time.Time
	Value  float64
	FactID int64
}

// PriceDays is one value a day for a token from the team's stored price
// facts: the market price, else the daily close, else the pool price, the
// last of the day.
func (s *Store) PriceDays(ctx context.Context, teamID int64, mint string, from, to time.Time) ([]DayValue, error) {
	rows, err := s.Pool.Query(ctx, `select distinct on (day) day, value, id from (
			select date_trunc('day', as_of at time zone 'utc') as day, value::float8 as value, id, as_of,
				case name when 'price_usd_market' then 0 when 'price_usd_close' then 1 else 2 end as pri
			from mandate.fact where (team_id = $1 or (team_id is null and checkup_id is null)) and subject = $2
				and name in ('price_usd_market', 'price_usd_close', 'price_usd_onchain') and value is not null and value > 0
				and as_of >= $3 and as_of < $4) x
		order by day, pri, as_of desc, id desc`, teamID, mint, from, to)
	if err != nil {
		return nil, err
	}
	return dayValues(rows)
}

// ReadingDays is one reading a day for a clause (any policy version's line
// with the same line id and metric), the last of the day.
func (s *Store) ReadingDays(ctx context.Context, teamID, lineID int64, from, to time.Time) ([]DayValue, error) {
	rows, err := s.Pool.Query(ctx, `select distinct on (day) day, value, fact from (
			select date_trunc('day', rd.at at time zone 'utc') as day, rd.value::float8 as value, coalesce(rd.fact_ids[1], 0) as fact, rd.at, rd.id
			from mandate.reading rd join mandate.policy_line l on l.id = rd.policy_line_id
			join mandate.policy_line me on me.id = $2 and me.line_id = l.line_id and me.metric = l.metric
			join mandate.policy p on p.id = l.policy_id and p.team_id = $1
			where rd.team_id = $1 and rd.value is not null and rd.at >= $3 and rd.at < $4) x
		order by day, at desc, id desc`, teamID, lineID, from, to)
	if err != nil {
		return nil, err
	}
	return dayValues(rows)
}

type dayRows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}

func dayValues(rows dayRows) ([]DayValue, error) {
	defer rows.Close()
	var out []DayValue
	for rows.Next() {
		var d DayValue
		if err := rows.Scan(&d.Day, &d.Value, &d.FactID); err != nil {
			return nil, err
		}
		d.Day = time.Date(d.Day.Year(), d.Day.Month(), d.Day.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, d)
	}
	return out, rows.Err()
}
