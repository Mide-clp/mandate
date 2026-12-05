package api

import (
	"net/http"
	"strconv"
	"time"
)

// pulseRoutes serves the Home pulse (docs/design/wireframes/home.md section 6):
// what Mandate did per hour over the last day, and the daily series the
// Today sparklines draw.
func (s *Server) pulseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/pulse", s.pulse)
}

// pulseHour is one hour of activity in plain buckets: new finds checked
// (sighted plus safety checks), quick screens, deep dives finished, and
// errors (failures and AI pauses).
type pulseHour struct {
	At         time.Time `json:"at"`
	Found      int64     `json:"found"`
	Screened   int64     `json:"screened"`
	Researched int64     `json:"researched"`
	Errors     int64     `json:"errors"`
}

// pulseDay is one UTC day for the sparklines.
type pulseDay struct {
	Day      string `json:"day"`
	SpentUSD string `json:"spent_usd"`
	Sessions int64  `json:"sessions"`
	Ratings  int64  `json:"ratings"`
}

// pulse answers GET /api/pulse?hours=24&days=14 with every hour and every
// day present (zeros included), oldest first, so a chart never has gaps.
func (s *Server) pulse(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hours := clampInt(r.URL.Query().Get("hours"), 24, 1, 168)
	days := clampInt(r.URL.Query().Get("days"), 14, 1, 90)

	hourRows, err := many(ctx, s.pool, `
		with h as (
			select generate_series(date_trunc('hour', now()) - make_interval(hours => $1 - 1), date_trunc('hour', now()), interval '1 hour') as at
		)
		select h.at,
			count(e.seq) filter (where e.verb in ('sighted', 'passed_gate', 'failed_gate')) as found,
			count(e.seq) filter (where e.verb = 'scouted') as screened,
			count(e.seq) filter (where e.verb = 'synthesised') as researched,
			count(e.seq) filter (where e.verb in ('errored', 'cooled_down')) as errors
		from h left join events e on e.ts >= h.at and e.ts < h.at + interval '1 hour' and e.verb is not null and e.app = 'research'
		group by h.at order by h.at`, hours)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	outHours := make([]pulseHour, 0, len(hourRows))
	for _, row := range hourRows {
		at, _ := row["at"].(time.Time)
		p := pulseHour{At: at.UTC()}
		p.Found, _ = row["found"].(int64)
		p.Screened, _ = row["screened"].(int64)
		p.Researched, _ = row["researched"].(int64)
		p.Errors, _ = row["errors"].(int64)
		outHours = append(outHours, p)
	}

	dayRows, err := many(ctx, s.pool, `
		with d as (
			select generate_series((now() at time zone 'utc')::date - ($1 - 1), (now() at time zone 'utc')::date, interval '1 day')::date as day
		)
		select to_char(d.day, 'YYYY-MM-DD') as day,
			coalesce((select sum(cost_usd) from cost_ledger l where l.day_utc = d.day and l.app = 'research'), 0)::text as spent_usd,
			(select count(distinct run_id) from cost_ledger l where l.day_utc = d.day and run_id is not null) as sessions,
			(select count(*) from events e where e.app = 'research' and e.verb in ('scouted', 'synthesised') and (e.ts at time zone 'utc')::date = d.day) as ratings
		from d order by d.day`, days)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	outDays := make([]pulseDay, 0, len(dayRows))
	for _, row := range dayRows {
		p := pulseDay{}
		p.Day, _ = row["day"].(string)
		p.SpentUSD, _ = row["spent_usd"].(string)
		p.Sessions, _ = row["sessions"].(int64)
		p.Ratings, _ = row["ratings"].(int64)
		outDays = append(outDays, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hours": outHours, "days": outDays})
}

// clampInt parses v, falling back to def, and keeps it within lo and hi.
func clampInt(v string, def, lo, hi int) int {
	n, err := strconv.Atoi(v)
	if err != nil {
		n = def
	}
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}
