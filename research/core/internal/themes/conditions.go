package themes

// A theme condition that broke on its own (20 Oct 2026). Perpetual futures'
// volume condition read 0.749 against its 0.8 floor three checks running
// and broke, but one watch condition does not move a theme's status (two
// do), so nothing told the operator. Now every broken condition that is not
// behind the theme's status gets a worth knowing notification (kind
// theme_condition), open while it stays broken and resolved when it holds
// again or when the status takes it up (the status notification says it).

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/figures"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// ConditionKey is the dedupe key of one condition's notification.
func ConditionKey(thesisID, predID string) string {
	return string(notify.ThemeCondition) + ":" + thesisID + ":" + predID
}

// ConditionNotices opens a notification for each broken condition of the
// theme's thesis that is not among why (the conditions behind its status)
// and resolves the ones that no longer apply.
func ConditionNotices(ctx context.Context, pool *pgxpool.Pool, themeID, thesisID string, why []PredState) error {
	t, err := Get(ctx, pool, themeID)
	if err != nil {
		return err
	}
	behind := map[string]bool{}
	for _, p := range why {
		behind[p.ID] = true
	}
	rows, err := pool.Query(ctx, `select predicate_id, claim, severity, kind, spec, coalesce(last_value, ''), trip_count
		from thesis_predicate where thesis_id = $1 and state = 'breached' order by id`, thesisID)
	if err != nil {
		return err
	}
	type broke struct {
		id, claim, severity, kind, last string
		spec                            []byte
		trips                           int
	}
	var bs []broke
	for rows.Next() {
		var b broke
		if err := rows.Scan(&b.id, &b.claim, &b.severity, &b.kind, &b.spec, &b.last, &b.trips); err != nil {
			rows.Close()
			return err
		}
		bs = append(bs, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	keep := []string{}
	for _, b := range bs {
		if behind[b.id] {
			continue
		}
		key := ConditionKey(thesisID, b.id)
		keep = append(keep, key)
		claim := strings.TrimSuffix(strings.TrimSpace(b.claim), ".")
		title := fmt.Sprintf("%s theme: \"%s\" is broken", t.Name, claim)
		body := ConditionBody(t, b.severity, b.kind, b.spec, b.last)
		if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.ThemeCondition, Title: title, Body: body,
			Href: "/themes/" + t.Slug, Entity: "theme", EntityID: t.ID, DedupeKey: key, Condition: true,
			Payload: map[string]any{"condition": string(notify.ThemeCondition), "theme_id": t.ID, "thesis_id": thesisID, "predicate_id": b.id,
				"severity": b.severity, "status": t.Status}}); err != nil {
			return err
		}
	}
	_, err = notify.ResolveMatching(ctx, pool, notify.ThemeCondition, `payload->>'thesis_id' = $2 and not (dedupe_key = any($3))`, thesisID, keep)
	return err
}

// ConditionBody says what a broken condition read against its rule and
// why the status did not move.
func ConditionBody(t Theme, severity, kind string, rawSpec []byte, last string) string {
	var parts []string
	if kind == "hard" {
		sp := figures.ParseSpec(rawSpec)
		unit := figures.MetricUnit(sp.Metric, sp.Unit)
		if v, err := strconv.ParseFloat(strings.TrimSpace(last), 64); err == nil && sp.Threshold != nil {
			parts = append(parts, fmt.Sprintf("%s read %s; the rule %s %s.", upperFirst(figures.MetricLabel(sp.Metric)), figures.Value(v, unit),
				figures.OpWords(sp.Op), figures.Value(*sp.Threshold, unit)))
		}
	} else if last != "" {
		parts = append(parts, "The judge's last verdict: "+last+".")
	}
	word := strings.ToLower(StatusWord(t.Status))
	switch severity {
	case "watch":
		parts = append(parts, fmt.Sprintf("It is a watch condition, so on its own it does not change the theme, which stays %s; a second failing watch condition would mark it weakening.", word))
	default:
		parts = append(parts, fmt.Sprintf("The theme stays %s.", word))
	}
	return strings.Join(parts, " ")
}

// CondFlag is a hard condition of a theme thesis that is no fair test:
// Faulty why it could never have been one (figures.Faults: its claim and
// metric disagree, or it broke its own rule when written), Loose why it can
// hardly ever fail (figures.Loose).
type CondFlag struct {
	ID     string `json:"predicate_id"`
	Claim  string `json:"claim"`
	State  string `json:"state"`
	Faulty string `json:"faulty,omitempty"`
	Loose  string `json:"loose,omitempty"`
}

// FaultWhen is how a theme condition's kept reading is named in a fault.
const FaultWhen = "when written"

// ConditionFlags reads every hard condition of a thesis and returns the
// faulty and loose ones; days is the theme's basket over the last 90 days
// (BasketDays), the history the distance check reads.
func ConditionFlags(ctx context.Context, q DB, thesisID string, days []BasketReading) ([]CondFlag, error) {
	rows, err := q.Query(ctx, `select predicate_id, kind, claim, state, spec from thesis_predicate where thesis_id = $1 and kind = 'hard' order by id`, thesisID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CondFlag
	for rows.Next() {
		var f CondFlag
		var kind string
		var raw []byte
		if err := rows.Scan(&f.ID, &kind, &f.Claim, &f.State, &raw); err != nil {
			return nil, err
		}
		f.Faulty = figures.FaultReason(figures.Faults(kind, f.Claim, raw, FaultWhen))
		f.Loose = figures.LooseOf(kind, raw, MetricHistory(figures.ParseSpec(raw).Metric, days))
		if f.Faulty != "" || f.Loose != "" {
			out = append(out, f)
		}
	}
	return out, rows.Err()
}
