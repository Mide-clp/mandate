package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Track record and trust. Every type starts propose only.
// A tier 1 type may be switched to accept itself only once its record
// passes the threshold (by default 4 weeks of proposals, at least 20 of
// them decided, at least 85% accepted), only by the operator, one type at
// a time, logged and reversible. Types marked never_auto (closing prompts,
// thesis accept, theme adopt and the rest) and anything tier 3 are refused
// in code, whatever the record.

// Threshold is the bar a type must pass before it may be trusted.
type Threshold struct {
	MinDays      int     `json:"min_days"`
	MinProposals int     `json:"min_proposals"`
	MinAcceptPct float64 `json:"min_accept_pct"`
}

// ReadThreshold reads the knobs.
func ReadThreshold(ctx context.Context, q knobs.Querier) Threshold {
	return Threshold{MinDays: knobs.Int(ctx, q, "lead_trust_min_days"), MinProposals: knobs.Int(ctx, q, "lead_trust_min_proposals"),
		MinAcceptPct: knobs.Float(ctx, q, "lead_trust_min_accept_pct")}
}

// Record is one type's track record.
type Record struct {
	Made       int      `json:"made"`
	Accepted   int      `json:"accepted"`
	Denied     int      `json:"denied"`
	Expired    int      `json:"expired"`
	Decided    int      `json:"decided"`
	AcceptRate *float64 `json:"accept_rate"`
	FirstDays  int      `json:"first_days"` // days since its first proposal
	Edited     int      `json:"edited"`
	Outcomes   Outcomes `json:"outcomes"`
}

// Outcomes count accepted proposals by how they turned out.
type Outcomes struct {
	Scored7  int      `json:"scored_7d"`
	Scored30 int      `json:"scored_30d"`
	Good     int      `json:"good"`
	Neutral  int      `json:"neutral"`
	Poor     int      `json:"poor"`
	Lines    []string `json:"lines"`
}

// TypeView is one row of the trust panel.
type TypeView struct {
	Type       string     `json:"action_type"`
	Label      string     `json:"label"`
	Tier       int        `json:"tier"`
	NeverAuto  bool       `json:"never_auto"`
	AutoAccept bool       `json:"auto_accept"`
	DailyCap   int        `json:"daily_cap"`
	OptedInBy  string     `json:"opted_in_by,omitempty"`
	OptedInAt  *time.Time `json:"opted_in_at,omitempty"`
	Eligible   bool       `json:"eligible"`
	NotYet     []string   `json:"not_yet"`
	Record     Record     `json:"record"`
	Undo       string     `json:"undo"`
	Threshold  Threshold  `json:"threshold"`
}

// ReadTypes reads every allowlisted type with its record and eligibility.
func ReadTypes(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]TypeView, error) {
	th := ReadThreshold(ctx, pool)
	out := []TypeView{}
	for _, a := range Actions {
		v := TypeView{Type: a.Type, Label: a.Label, Tier: int(a.Tier), NeverAuto: a.NeverAuto, Undo: a.Undo, Threshold: th, NotYet: []string{}}
		err := pool.QueryRow(ctx, `select auto_accept, daily_cap, coalesce(opted_in_by, ''), opted_in_at from lead_action_types where action_type = $1`, a.Type).
			Scan(&v.AutoAccept, &v.DailyCap, &v.OptedInBy, &v.OptedInAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		v.Record = ReadRecord(ctx, pool, a.Type, now)
		v.Eligible, v.NotYet = Eligibility(a, v.Record, th)
		out = append(out, v)
	}
	return out, nil
}

// ReadRecord reads one type's record over all time (the first proposal's
// age) and its decisions.
func ReadRecord(ctx context.Context, q Querier, actionType string, now time.Time) Record {
	var r Record
	var first *time.Time
	_ = q.QueryRow(ctx, `select count(*)::int,
			count(*) filter (where status not in ('pending', 'denied', 'expired', 'skipped'))::int,
			count(*) filter (where status = 'denied')::int, count(*) filter (where status = 'expired')::int,
			count(*) filter (where original_params is not null)::int, min(created_at)
		from lead_proposals where action_type = $1`, actionType).Scan(&r.Made, &r.Accepted, &r.Denied, &r.Expired, &r.Edited, &first)
	r.Decided = r.Accepted + r.Denied + r.Expired
	if r.Decided > 0 {
		rate := math.Round(float64(r.Accepted)/float64(r.Decided)*10000) / 10000
		r.AcceptRate = &rate
	}
	if first != nil {
		r.FirstDays = int(now.Sub(*first).Hours() / 24)
	}
	rows, err := q.Query(ctx, `select outcome from lead_proposals where action_type = $1 and outcome <> '{}'::jsonb order by decided_at desc`, actionType)
	if err == nil {
		for rows.Next() {
			var o map[string]any
			if rows.Scan(&o) != nil {
				continue
			}
			if _, ok := o["d7"]; ok {
				r.Outcomes.Scored7++
			}
			if _, ok := o["d30"]; ok {
				r.Outcomes.Scored30++
			}
			switch o["grade"] {
			case "good":
				r.Outcomes.Good++
			case "poor":
				r.Outcomes.Poor++
			default:
				r.Outcomes.Neutral++
			}
			if l, ok := o["line"].(string); ok && len(r.Outcomes.Lines) < 3 {
				r.Outcomes.Lines = append(r.Outcomes.Lines, l)
			}
		}
		rows.Close()
	}
	if r.Outcomes.Lines == nil {
		r.Outcomes.Lines = []string{}
	}
	return r
}

// Eligibility says whether a type may be switched to accept itself, and if
// not, every reason why not yet.
func Eligibility(a Action, r Record, th Threshold) (bool, []string) {
	var why []string
	if a.NeverAuto || a.Tier != 1 {
		return false, []string{"This type always waits for you."}
	}
	if r.FirstDays < th.MinDays {
		why = append(why, fmt.Sprintf("%d of %d days of proposals", r.FirstDays, th.MinDays))
	}
	if r.Decided < th.MinProposals {
		why = append(why, fmt.Sprintf("%d of %d proposals decided", r.Decided, th.MinProposals))
	}
	if r.AcceptRate == nil || *r.AcceptRate*100 < th.MinAcceptPct-1e-9 {
		got := 0.0
		if r.AcceptRate != nil {
			got = *r.AcceptRate * 100
		}
		why = append(why, fmt.Sprintf("%.0f%% accepted of the %.0f%% needed", got, th.MinAcceptPct))
	}
	if why == nil {
		why = []string{}
	}
	return len(why) == 0, why
}

// SetTrust switches one type's auto accept, or its daily cap. Turning it
// on refuses a tier 3 name, a never_auto type and a type that has not
// earned it; turning it off always works.
func SetTrust(ctx context.Context, pool *pgxpool.Pool, actionType string, on *bool, dailyCap *int, by string, now time.Time) (*TypeView, error) {
	a, err := Find(actionType)
	if err != nil {
		return nil, Conflict(err.Error())
	}
	if on != nil && *on {
		if a.NeverAuto || a.Tier != 1 {
			return nil, Conflict(a.Label + " always waits for you; it can never accept itself.")
		}
		ok, why := Eligibility(a, ReadRecord(ctx, pool, a.Type, now), ReadThreshold(ctx, pool))
		if !ok {
			return nil, Conflict("Not eligible yet: " + joinWords(why) + ".")
		}
	}
	if dailyCap != nil && (*dailyCap < 0 || *dailyCap > 20) {
		return nil, Conflict("A daily cap is between 0 and 20.")
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if on != nil {
			if _, err := tx.Exec(ctx, `update lead_action_types set auto_accept = $2, opted_in_by = case when $2 then $3 else opted_in_by end,
				opted_in_at = case when $2 then $4 else opted_in_at end, updated_at = $4 where action_type = $1`, a.Type, *on, by, now); err != nil {
				return err
			}
			kind, words := "opt_out", "You switched "+a.Label+" back to always ask."
			if *on {
				kind, words = "opt_in", "You let "+a.Label+" accept itself within its daily cap."
			}
			if err := logEvent(ctx, tx, ev{Kind: kind, Actor: "operator", Reason: words, Detail: map[string]any{"action_type": a.Type}}); err != nil {
				return err
			}
		}
		if dailyCap != nil {
			if _, err := tx.Exec(ctx, `update lead_action_types set daily_cap = $2, updated_at = $3 where action_type = $1`, a.Type, *dailyCap, now); err != nil {
				return err
			}
			if err := logEvent(ctx, tx, ev{Kind: "edited", Actor: "operator", Reason: fmt.Sprintf("You set %s's daily cap to %d.", a.Label, *dailyCap),
				Detail: map[string]any{"action_type": a.Type, "daily_cap": *dailyCap}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	views, err := ReadTypes(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Type == a.Type {
			return &v, nil
		}
	}
	return nil, ErrNotFound
}

func joinWords(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	out := ""
	for i, x := range xs {
		switch {
		case i == 0:
			out = x
		case i == len(xs)-1:
			out += " and " + x
		default:
			out += ", " + x
		}
	}
	return out
}

// AutoAccept accepts, on the lead's own say, every new pending chain whose
// steps are all of types the operator switched to accept themselves and
// that asks for no review. Caps apply; a chain over a cap stays pending.
func AutoAccept(ctx context.Context, pool *pgxpool.Pool, eng Engine, chainIDs []string, now time.Time) int {
	auto := map[string]bool{}
	rows, err := pool.Query(ctx, `select action_type from lead_action_types where auto_accept and not never_auto and enabled`)
	if err != nil {
		return 0
	}
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil && AutoEligible(t) {
			auto[t] = true
		}
	}
	rows.Close()
	if len(auto) == 0 {
		return 0
	}
	n := 0
	for _, id := range chainIDs {
		steps, err := loadSteps(ctx, pool, id)
		if err != nil || len(steps) == 0 {
			continue
		}
		ok := true
		for _, s := range steps {
			if !auto[s.Action] || s.ReviewGate || s.Status != "pending" {
				ok = false
			}
		}
		if !ok {
			continue
		}
		if err := DecideChain(ctx, pool, eng, id, Decision{Accept: true, By: "lead", Auto: true, Note: "Accepted automatically under the trust you switched on."}, now); err == nil {
			n++
		}
	}
	return n
}

// Score grades accepted proposals at 7 and 30 days against what happened,
// once each. It reads only stored rows.
func Score(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	rows, err := pool.Query(ctx, `select id::text, action_type, coalesce(subject_id::text, ''), coalesce(job_id::text, ''), decided_at, outcome, coalesce(params, '{}'::jsonb)
		from lead_proposals where decided_at is not null and status in ('done', 'waiting_review', 'failed', 'undone')
		  and ((decided_at <= $1::timestamptz - interval '7 days' and not outcome ? 'd7') or (decided_at <= $1::timestamptz - interval '30 days' and not outcome ? 'd30'))
		limit 200`, now)
	if err != nil {
		return 0, err
	}
	type row struct {
		id, action, sid, job string
		at                   time.Time
		outcome, params      map[string]any
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.action, &r.sid, &r.job, &r.at, &r.outcome, &r.params) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	n := 0
	for _, r := range list {
		for _, h := range []int{7, 30} {
			key := fmt.Sprintf("d%d", h)
			if _, done := r.outcome[key]; done || now.Sub(r.at) < time.Duration(h)*24*time.Hour {
				continue
			}
			res := gradeOne(ctx, pool, r.action, r.sid, r.job, r.at, h)
			r.outcome[key] = res
			r.outcome["grade"] = res["grade"]
			r.outcome["line"] = res["line"]
			b, _ := json.Marshal(r.outcome)
			if _, err := pool.Exec(ctx, `update lead_proposals set outcome = $2 where id = $1`, r.id, b); err != nil {
				return n, err
			}
			LogEvent(ctx, pool, "", "", r.id, "scored", "system", fmt.Sprint(res["line"]), map[string]any{"horizon_days": h, "grade": res["grade"]})
			n++
		}
	}
	return n, nil
}

// gradeOne says how one accepted proposal turned out after h days.
func gradeOne(ctx context.Context, q Querier, action, sid, job string, at time.Time, h int) map[string]any {
	end := at.Add(time.Duration(h) * 24 * time.Hour)
	move := func() (float64, bool) {
		var p0, p1 *float64
		_ = q.QueryRow(ctx, `select (select price_usd from price_history where subject_id = $1 and ts <= $2 order by ts desc limit 1),
			(select price_usd from price_history where subject_id = $1 and ts <= $3 order by ts desc limit 1)`, sid, at, end).Scan(&p0, &p1)
		if p0 == nil || p1 == nil || *p0 <= 0 {
			return 0, false
		}
		return (*p1 / *p0 - 1) * 100, true
	}
	out := map[string]any{"horizon_days": h, "grade": "neutral"}
	switch action {
	case "research", "signoff_approve":
		var before, after string
		_ = q.QueryRow(ctx, `select coalesce((select coalesce(direction, '') || '/' || coalesce(value_word, '') from reports where subject_id = $1 and created_at < $2 order by created_at desc limit 1), ''),
			coalesce((select coalesce(direction, '') || '/' || coalesce(value_word, '') from reports where subject_id = $1 and created_at >= $2 and created_at <= $3 order by created_at limit 1), '')`,
			sid, at, end).Scan(&before, &after)
		switch {
		case after == "":
			out["grade"], out["line"] = "poor", fmt.Sprintf("No report landed within %d days.", h)
		case before != "" && before != after:
			out["grade"], out["line"], out["verdict_changed"] = "good", fmt.Sprintf("The deep dive changed the verdict (%s to %s).", before, after), true
		default:
			out["line"], out["verdict_changed"] = "The deep dive kept the verdict.", false
		}
	case "thesis_rebuild":
		var accepted bool
		_ = q.QueryRow(ctx, `select exists (select 1 from thesis_event e join thesis t on t.id = e.thesis_id where t.subject_id = $1 and e.kind = 'accepted' and e.created_at between $2 and $3)`, sid, at, end).Scan(&accepted)
		if accepted {
			out["grade"], out["line"] = "good", "You accepted the rebuilt version."
		} else {
			out["line"] = "The rebuilt version was not accepted in time."
		}
	case "watchlist_add", "idea_accept", "paper_open_prompt":
		if m, ok := move(); ok {
			out["move_pct"] = math.Round(m*100) / 100
			out["line"] = fmt.Sprintf("%+.1f%% in %d days since you accepted.", m, h)
			if m > 5 {
				out["grade"] = "good"
			} else if m < -10 {
				out["grade"] = "poor"
			}
		} else {
			out["line"] = "No price to grade it on."
		}
		if action == "paper_open_prompt" {
			var opened bool
			_ = q.QueryRow(ctx, `select exists (select 1 from portfolio_positions where subject_id = $1 and opened_at between $2 and $3)`, sid, at, end).Scan(&opened)
			out["you_opened"] = opened
		}
	case "paper_close_prompt":
		var closed bool
		_ = q.QueryRow(ctx, `select exists (select 1 from portfolio_positions where subject_id = $1 and closed_at between $2 and $3)`, sid, at, end).Scan(&closed)
		out["you_closed"] = closed
		if m, ok := move(); ok {
			out["move_pct"] = math.Round(m*100) / 100
			out["line"] = fmt.Sprintf("%+.1f%% in %d days after the prompt.", m, h)
			if m < -5 {
				out["grade"] = "good"
			} else if m > 10 {
				out["grade"] = "poor"
			}
		}
	default:
		out["line"] = "Carried out."
	}
	if _, ok := out["line"]; !ok {
		out["line"] = "Carried out."
	}
	_ = job
	return out
}
