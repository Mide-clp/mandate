package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// PredState is one predicate of a theme's thesis as the monitor left it.
type PredState struct {
	ID        string
	Kind      string
	Severity  string
	State     string
	TripCount int
	Required  int
	Claim     string
	LastValue string
}

// Derive is the theme's status from its thesis's predicates: invalidated when a fatal predicate breached or two structural ones
// did; weakening when a structural predicate is tripping or breached, or two
// watch predicates trip; else active. why names the predicates behind it.
func Derive(ps []PredState) (status string, why []PredState) {
	var fatal, structBreach, structTrip, watchTrip []PredState
	for _, p := range ps {
		switch {
		case p.Severity == "fatal" && p.State == "breached":
			fatal = append(fatal, p)
		case p.Severity == "structural" && p.State == "breached":
			structBreach = append(structBreach, p)
		case p.Severity == "structural" && p.State == "tripping":
			structTrip = append(structTrip, p)
		case p.Severity == "watch" && (p.State == "tripping" || p.State == "breached"):
			watchTrip = append(watchTrip, p)
		case p.Severity == "fatal" && p.State == "tripping":
			structTrip = append(structTrip, p) // a fatal condition on its way counts as structural until it breaches
		}
	}
	switch {
	case len(fatal) > 0:
		return "invalidated", fatal
	case len(structBreach) >= 2:
		return "invalidated", structBreach
	case len(structBreach) == 1 || len(structTrip) > 0:
		return "weakening", append(structBreach, structTrip...)
	case len(watchTrip) >= 2:
		return "weakening", watchTrip
	}
	return "active", nil
}

// StatusLine narrates a status flip in one sentence.
func StatusLine(name, from, to string, why []PredState) string {
	var parts []string
	for _, p := range why {
		claim := strings.TrimSuffix(strings.TrimSpace(p.Claim), ".")
		switch p.State {
		case "tripping":
			parts = append(parts, fmt.Sprintf("%s is failing (%d of %d checks%s)", lowerFirst(claim), p.TripCount, max(p.Required, 1), lastRead(p)))
		case "breached":
			parts = append(parts, fmt.Sprintf("%s broke%s", lowerFirst(claim), lastRead(p)))
		}
		if len(parts) == 2 {
			break
		}
	}
	reason := strings.Join(parts, "; ")
	switch to {
	case "weakening":
		return fmt.Sprintf("%s theme weakening: %s.", name, reason)
	case "invalidated":
		return fmt.Sprintf("%s theme invalidated: %s.", name, reason)
	case "expired":
		return fmt.Sprintf("%s theme reached the end of its horizon with nothing broken; renew it or close it.", name)
	case "active":
		if from == "weakening" {
			return fmt.Sprintf("%s theme back to active: no condition is failing now.", name)
		}
		return fmt.Sprintf("%s theme is active.", name)
	}
	return fmt.Sprintf("%s theme is %s.", name, to)
}

func lastRead(p PredState) string {
	if p.LastValue == "" {
		return ""
	}
	return "; last read " + p.LastValue
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// StatusPass derives every adopted theme's status from its thesis and
// writes the flips: themes.status, a theme_event, an Activity line, and on
// invalidation the thesis goes broken and every watched or held member coin
// with a thesis of its own gets a theme_invalidated event on it. It returns
// how many themes changed.
func StatusPass(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	rows, err := pool.Query(ctx, `select t.id::text, th.id::text, th.status, th.created_at, th.horizon_months from themes t
		join lateral (select * from thesis x where x.subject_id = t.subject_id and x.status in ('active', 'broken') order by x.version desc limit 1) th on true
		where t.status in ('active', 'weakening')`)
	if err != nil {
		return 0, err
	}
	type cand struct {
		theme, thesis, status string
		created               time.Time
		horizon               int
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.theme, &c.thesis, &c.status, &c.created, &c.horizon); err != nil {
			rows.Close()
			return 0, err
		}
		cs = append(cs, c)
	}
	rows.Close()
	changed := 0
	for _, c := range cs {
		ps, err := predicates(ctx, pool, c.thesis)
		if err != nil {
			return changed, err
		}
		to, why := Derive(ps)
		if c.status == "broken" && to != "invalidated" {
			to = "invalidated"
		}
		if to == "active" && c.horizon > 0 && now.After(c.created.AddDate(0, c.horizon, 0)) {
			to = "expired"
		}
		ok, err := SetStatus(ctx, pool, c.theme, to, why, "monitor")
		if err != nil {
			return changed, err
		}
		if ok {
			changed++
		}
		if err := ConditionNotices(ctx, pool, c.theme, c.thesis, why); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

func predicates(ctx context.Context, q DB, thesisID string) ([]PredState, error) {
	rows, err := q.Query(ctx, `select predicate_id, kind, severity, state, trip_count, coalesce((spec->'persistence'->>'consecutive_checks')::int, 3),
		claim, coalesce(last_value, '') from thesis_predicate where thesis_id = $1 order by id`, thesisID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PredState
	for rows.Next() {
		var p PredState
		if err := rows.Scan(&p.ID, &p.Kind, &p.Severity, &p.State, &p.TripCount, &p.Required, &p.Claim, &p.LastValue); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetStatus moves a theme to a status (a no-op when it is there already)
// with its event, its narration and the invalidation's consequences.
func SetStatus(ctx context.Context, pool *pgxpool.Pool, themeID, to string, why []PredState, by string) (bool, error) {
	t, err := Get(ctx, pool, themeID)
	if err != nil {
		return false, err
	}
	if t.Status == to {
		return false, nil
	}
	from := t.Status
	line := StatusLine(t.Name, from, to, why)
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update themes set status = $2, status_at = now(), status_reason = $3 where id = $1`, t.ID, to, line); err != nil {
			return err
		}
		var preds []string
		for _, p := range why {
			preds = append(preds, p.ID)
		}
		if err := AddEvent(ctx, tx, t.ID, "status", map[string]any{"from": from, "to": to, "line": line, "predicates": preds, "by": by}); err != nil {
			return err
		}
		if to != "invalidated" {
			return nil
		}
		// the thesis breaks (the monitor may have done it already)
		var thesis string
		if err := tx.QueryRow(ctx, `select id::text from thesis where subject_id = $1 and status in ('active', 'broken') order by version desc limit 1`, t.SubjectID).Scan(&thesis); err == nil {
			if _, err := tx.Exec(ctx, `update thesis set status = 'broken' where id = $1 and status = 'active'`, thesis); err != nil {
				return err
			}
		}
		// every watched or held member coin or stock with a thesis of its own hears of it
		detail, _ := json.Marshal(map[string]any{"theme_id": t.ID, "theme": t.Name, "slug": t.Slug, "line": line})
		_, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail)
			select x.id, 'theme_invalidated', $2::jsonb from theme_members m
			join subjects s on (s.id = m.subject_id or (s.kind = 'coin' and s.identifier = m.coingecko_id)
				or (s.kind = 'stock' and m.coingecko_id = 'us:' || upper(replace(s.identifier, '.', '-'))))
			join thesis x on x.subject_id = s.id and x.status = 'active'
			where m.theme_id = $1 and m.removed_at is null and m.role <> 'excluded'
			  and (s.status in ('watchlist', 'promoted', 'position')
			       or exists (select 1 from watchlist_items w where w.subject_id = s.id)
			       or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))`, t.ID, detail)
		return err
	})
	if err != nil {
		return false, err
	}
	t.Status = to
	verb := map[string]events.Verb{"weakening": events.Gated, "invalidated": events.Vetoed, "active": events.Promoted, "expired": events.Gated}[to]
	if verb != "" {
		Narrate(ctx, pool, "Themes", verb, t, line, map[string]any{"from": from, "to": to})
	}
	return true, nil
}
