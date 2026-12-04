package harness

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Horizon is the harness's record at one horizon, worked out from the
// imported grades.
//
// How the harness decides "right" (its core/internal/retro, DirectionCorrect,
// read 4 Dec 2026): the report's excess return over its benchmark across the
// horizon is compared with a band. An "undervalued" call is right when the
// excess return is above the band; "overvalued" when it is below minus the
// band; "neutral" when it stays inside a narrower band (half the asset's own
// volatility over the horizon, at most the report's band and at least 2%).
// The verdict is stored as retro_outcomes.direction_correct; it is null when
// the report named no direction the grader knows.
type Horizon struct {
	Days int `json:"days"`
	// Right is the grades with direction_correct true.
	Right int `json:"right"`
	// Graded is every grade at this horizon, the plan's "out of".
	Graded int `json:"graded"`
	// Judged is the grades with a verdict (direction_correct not null),
	// the harness's own denominator. Graded minus Judged had no verdict.
	Judged int `json:"judged"`
}

// Figures returns the record at 7 and 30 days, in that order, from the
// imported rows. Grades of the excluded test subject are never counted.
func Figures(ctx context.Context, pool *pgxpool.Pool) ([]Horizon, error) {
	out := []Horizon{{Days: 7}, {Days: 30}}
	for i := range out {
		h := &out[i]
		err := pool.QueryRow(ctx, `select count(*) filter (where o.direction_correct),
				count(*),
				count(o.direction_correct)
			from mandate.harness_outcome o
			join mandate.harness_report r on r.id = o.report_id
			join mandate.harness_subject s on s.id = r.subject_id
			where o.horizon_days = $1 and s.kind in ('coin', 'token', 'protocol') and s.id <> $2::uuid`,
			h.Days, excluded).Scan(&h.Right, &h.Graded, &h.Judged)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
