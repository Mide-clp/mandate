// Package watch writes the in-app notifications that used to stay silent
// (operator, 15 Oct 2026: "this keeps us updated till we implement other
// notification channel"). Two passes, both in the core:
//
//   - Events: a cursor over the events table, like the alert engine's edge
//     rules. On its first run it starts at the newest event and never
//     replays history. It turns failed jobs (grouped by reason per hour),
//     jobs a restart interrupted, finished deep dives, new reports, an AI
//     service switch and ledger drift into rows.
//   - Sweep: once a minute it checks conditions and keeps one open row per
//     condition while it holds, resolving it when it clears: the kill switch,
//     a budget stop, a paused stage, finds waiting for sign-off, jobs held by
//     a service cap, a failing feed, an exit-plan target reached, the daily
//     review's escalations, a scheduled pass that failed or never finished,
//     a trade whose locked thesis broke (the exit prompt) or whose locked
//     structural or watch condition failed, and (every half hour, since it
//     may read EDGAR) a thesis out of date.
//
// A rule alert and a condition share a dedupe key where they describe the
// same thing (the budget's 100% warning and the budget stop), so the two
// never make two rows. Nothing here spends money or calls an AI.
package watch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/figures"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// CursorKey is the alert_state row that keeps the events cursor.
const CursorKey = "notify:events"

// StaleEvery is how often the thesis check runs (it may read EDGAR).
const StaleEvery = 30 * time.Minute

// Topics are the event topics the events pass reads.
var Topics = []string{"job.finished", "job.interrupted", "bundle.finished", "report.created", "controls.fallback", "spend.mismatch", "ledger.audit", "theme.upside", "asset.ask"}

// Watcher holds the two passes' state.
type Watcher struct {
	Pool *pgxpool.Pool
	// Cause turns a job's raw error into a plain cause (api.PlainCause in
	// the core); nil uses a trimmed first line.
	Cause func(string) string
	Now   func() time.Time
	// last time the thesis check ran
	staleAt time.Time
}

func (w *Watcher) now() time.Time {
	if w.Now != nil {
		return w.Now().UTC()
	}
	return time.Now().UTC()
}

// Loop runs the events pass every 20 seconds and the sweep every minute.
// Not research spend: the kill switch does not stop it.
func Loop(ctx context.Context, w *Watcher) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	tick := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if n, err := w.Events(ctx); err != nil {
			log.Printf("notify: events: %v", err)
		} else if n > 0 {
			log.Printf("notify: %d from events", n)
		}
		if tick%3 == 0 {
			if err := w.Sweep(ctx); err != nil {
				log.Printf("notify: sweep: %v", err)
			}
		}
		tick++
	}
}

// ---- the events pass ----

// Events reads the events after the cursor and writes their rows; it
// returns how many it wrote. The first run only sets the cursor.
func (w *Watcher) Events(ctx context.Context) (int, error) {
	var cursor int64
	err := w.Pool.QueryRow(ctx, `select cursor from alert_state where dedupe_key = $1`, CursorKey).Scan(&cursor)
	seeded := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var hi int64
	if err := w.Pool.QueryRow(ctx, `select coalesce(max(seq), 0) from events`).Scan(&hi); err != nil {
		return 0, err
	}
	if !seeded {
		return 0, w.setCursor(ctx, hi)
	}
	rows, err := w.Pool.Query(ctx, `select seq, ts, topic, entity, entity_id, coalesce(verb, ''), payload from events
		where seq > $1 and seq <= $2 and topic = any($3) and app = 'research' order by seq limit 500`, cursor, hi, Topics)
	if err != nil {
		return 0, err
	}
	evs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (events.Event, error) {
		var e events.Event
		var v string
		err := r.Scan(&e.Seq, &e.TS, &e.Topic, &e.Entity, &e.EntityID, &v, &e.Payload)
		e.Verb = events.Verb(v)
		return e, err
	})
	if err != nil {
		return 0, err
	}
	next := hi
	if len(evs) == 500 {
		next = evs[len(evs)-1].Seq
	}
	wrote := 0
	for _, e := range evs {
		n, ok := w.FromEvent(e)
		if !ok {
			continue
		}
		if _, err := notify.Notify(ctx, w.Pool, n); err != nil {
			log.Printf("notify: event %d (%s): %v", e.Seq, e.Topic, err)
			continue
		}
		wrote++
	}
	return wrote, w.setCursor(ctx, next)
}

func (w *Watcher) setCursor(ctx context.Context, c int64) error {
	_, err := w.Pool.Exec(ctx, `insert into alert_state (dedupe_key, cursor, updated_at) values ($1, $2, now())
		on conflict (dedupe_key) do update set cursor = greatest(alert_state.cursor, excluded.cursor), updated_at = now()`, CursorKey, c)
	return err
}

var reVolatile = regexp.MustCompile(`(?i)\b(req_[a-z0-9]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|\d+(\.\d+)?)\b`)

// cause is a failure's reason in plain words, short enough for a title.
func (w *Watcher) cause(raw string) string {
	raw = strings.TrimSpace(clients.RedactText(raw))
	if raw == "" {
		return "No reason was recorded"
	}
	if w.Cause != nil {
		if c := strings.TrimSpace(w.Cause(raw)); c != "" {
			return c
		}
	}
	if i := strings.IndexAny(raw, "\n"); i > 0 {
		raw = raw[:i]
	}
	if len(raw) > 80 {
		raw = strings.TrimSpace(raw[:80])
	}
	return strings.ToUpper(raw[:1]) + raw[1:]
}

// slug makes a group key part from a cause: lower case, numbers and ids
// dropped, so "timed out after 120 s" and "after 90 s" group together.
func slug(s string) string {
	s = strings.ToLower(reVolatile.ReplaceAllString(s, ""))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = out[:60]
	}
	if out == "" {
		return "unknown"
	}
	return out
}

func str(p map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := p[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// kindWords names a job kind for a row's body ("deep dive", "scouting").
func kindWords(k string) string {
	switch k {
	case "research", "research_single", "agent_research":
		return "deep dive"
	case "scout":
		return "scouting"
	case "synthesis":
		return "final review"
	case "":
		return "job"
	}
	return strings.ReplaceAll(k, "_", " ")
}

// FromEvent maps one event to its notification; ok is false for an event
// that tells nothing (a job that finished well).
func (w *Watcher) FromEvent(e events.Event) (notify.N, bool) {
	p := map[string]any{}
	_ = json.Unmarshal(e.Payload, &p)
	name := str(p, "subject", "name", "subject_name")
	if name == "" || name == "n/a" {
		name = "A job"
	}
	at := e.TS
	switch e.Topic {
	case "job.finished":
		if str(p, "status") != "failed" && e.Verb != events.Errored {
			return notify.N{}, false
		}
		raw := str(p, "error", "provider_message", "cause")
		if queue.IsInterrupted(raw) {
			return notify.N{}, false
		}
		c := w.cause(raw)
		return notify.N{Kind: notify.JobFailed, Title: "Jobs failed: " + c, Body: fmt.Sprintf("%s, %s", name, kindWords(str(p, "kind", "role"))),
			Href: "/live", Entity: "job", EntityID: e.EntityID, DedupeKey: notify.Key(notify.JobFailed, e.EntityID),
			GroupKey: "job_failed:" + slug(c), GroupNoun: "jobs failed", At: at, Payload: map[string]any{"event_seq": e.Seq}}, true
	case "theme.upside":
		// the worker emits it only when the top pick changed (worker/worker/themes/upside.py)
		theme, top := str(p, "theme"), str(p, "top_symbol", "top")
		if theme == "" || top == "" {
			return notify.N{}, false
		}
		body := fmt.Sprintf("%s now ranks first on expected upside in %s, by figures computed in code.", top, theme)
		if prev := str(p, "previous_top"); prev != "" {
			body = fmt.Sprintf("%s replaces %s as the best upside in %s, by figures computed in code.", top, prev, theme)
		}
		body += " Nothing is bought: the theme page has the reasoning and the actions."
		return notify.N{Kind: notify.ThemeUpside, Severity: notify.WorthKnowing, Title: "Best upside now in " + theme + ": " + top, Body: body,
			Href: "/themes/" + e.EntityID, SubjectID: str(p, "subject_id"), Entity: "theme", EntityID: e.EntityID,
			DedupeKey: notify.Key(notify.ThemeUpside, e.EntityID, str(p, "day")), At: at,
			Payload: map[string]any{"event_seq": e.Seq, "theme_id": e.EntityID, "top": str(p, "top"), "previous_top": str(p, "previous_top")}}, true
	case "asset.ask":
		// the worker emits it once an answer is stored (worker/worker/asks.py)
		sid, ask := str(p, "subject_id"), str(p, "ask_id")
		if sid == "" || ask == "" {
			return notify.N{}, false
		}
		asset := str(p, "name", "symbol")
		if asset == "" {
			asset = "the asset"
		}
		body := "The answer, its figures and its sources are on the asset's page."
		if q := str(p, "question"); q != "" {
			if r := []rune(q); len(r) > 90 {
				q = strings.TrimSpace(string(r[:90])) + "..."
			}
			body = fmt.Sprintf("You asked: %q. %s", q, body)
		}
		if n, ok := p["proposals"].(float64); ok && n > 0 {
			body += fmt.Sprintf(" It proposes %s; nothing runs until you accept.", queue.Plural(int(n), "action", "actions"))
		}
		return notify.N{Kind: notify.AssetAsk, Severity: notify.WorthKnowing, Title: "Your question about " + asset + " is answered", Body: body,
			Href: "/assets/" + sid + "#asks", SubjectID: sid, Entity: "asset_ask", EntityID: ask,
			DedupeKey: notify.Key(notify.AssetAsk, ask), At: at, Payload: map[string]any{"event_seq": e.Seq, "ask_id": ask}}, true
	case "job.interrupted":
		return notify.N{Kind: notify.JobInterrupted, Title: "A restart interrupted jobs", Body: fmt.Sprintf("%s, %s, went back in line", name, kindWords(str(p, "kind"))),
			Href: "/queue", Entity: "job", EntityID: e.EntityID, DedupeKey: notify.Key(notify.JobInterrupted, e.EntityID),
			GroupKey: "job_interrupted", GroupNoun: "jobs interrupted by a restart", At: at, Payload: map[string]any{"event_seq": e.Seq}}, true
	case "bundle.finished":
		if str(p, "status") != "done" {
			return notify.N{}, false // a failed deep dive is a failed job
		}
		sid := str(p, "subject_id")
		body := "Watch it or reject it."
		if sc, ok := p["score"].(float64); ok {
			body = fmt.Sprintf("Evidence strength %.0f. Add it to the watchlist or pass.", sc)
		}
		n := notify.N{Kind: notify.BundleReady, Title: name + " deep dive is ready for you", Body: body, Href: "/stages/verdict",
			Entity: "bundle", EntityID: e.EntityID, DedupeKey: notify.Key(notify.BundleReady, e.EntityID), At: at, Payload: map[string]any{"event_seq": e.Seq}}
		if sid != "" {
			n.SubjectID, n.Href, n.DedupeKey = sid, "/assets/"+sid, notify.Key(notify.BundleReady, sid)
		}
		return n, true
	case "report.created":
		sid := str(p, "subject_id")
		subj := str(p, "subject_name")
		if subj == "" {
			subj = "an asset"
		}
		n := notify.N{Kind: notify.ReportCreated, Title: "A report on " + subj + " was written", Entity: "report", EntityID: e.EntityID,
			DedupeKey: notify.Key(notify.ReportCreated, e.EntityID), Href: "/researched", At: at}
		if d := str(p, "direction"); d != "" {
			n.Body = "It reads " + strings.ReplaceAll(d, "_", " ") + "."
		}
		if sid != "" {
			n.SubjectID, n.Href = sid, "/assets/"+sid
		}
		return n, true
	case "controls.fallback":
		title := str(p, "sentence")
		if title == "" {
			title = fmt.Sprintf("%s moved to %s", str(p, "label", "stage"), str(p, "to_name", "to"))
		}
		return notify.N{Kind: notify.AISwitched, Title: title, Body: "The service before it in the list reached its own cap; it moves back when the cap resets.",
			Href: "/controls", Entity: "controls", EntityID: e.EntityID, DedupeKey: notify.Key(notify.AISwitched, e.EntityID, str(p, "key")), At: at}, true
	case "spend.mismatch", "ledger.audit":
		title := str(p, "phrase", "error")
		if title == "" {
			return notify.N{}, false
		}
		return notify.N{Kind: notify.LedgerDrift, Title: strings.ToUpper(title[:1]) + title[1:], Body: "Money shows both figures; the ledger is what the budget reads.",
			Href: "/money", Entity: "money", EntityID: e.EntityID, DedupeKey: notify.Key(notify.LedgerDrift, e.Topic, e.EntityID), At: at}, true
	}
	return notify.N{}, false
}

// ---- the sweep ----

// Sweep checks every condition once, opening or refreshing a row for each
// that holds and resolving the ones that cleared. One failing check does
// not stop the others.
func (w *Watcher) Sweep(ctx context.Context) error {
	now := w.now()
	var errs []error
	run := func(k notify.Kind, check func() ([]notify.N, error)) {
		ns, err := check()
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k, err))
			return // keep what is open: an error is not a cleared condition
		}
		keep := make([]string, 0, len(ns))
		for _, n := range ns {
			n.Condition = true
			if n.Kind == "" {
				n.Kind = k
			}
			if _, err := notify.Notify(ctx, w.Pool, n); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", k, err))
			}
			keep = append(keep, n.DedupeKey)
		}
		if _, err := notify.ResolveOthers(ctx, w.Pool, k, keep); err != nil {
			errs = append(errs, err)
		}
	}
	stopped, budgetStop, err := w.stopState(ctx)
	if err != nil {
		errs = append(errs, err)
	} else {
		run(notify.BudgetStop, func() ([]notify.N, error) { return w.budgetStop(ctx, budgetStop) })
		run(notify.KillSwitch, func() ([]notify.N, error) { return killSwitch(stopped && !budgetStop), nil })
	}
	run(notify.StagePaused, func() ([]notify.N, error) { return w.pausedStages(ctx) })
	run(notify.SignoffWaiting, func() ([]notify.N, error) { return w.signoff(ctx) })
	run(notify.JobsHeld, func() ([]notify.N, error) { return w.jobsHeld(ctx, now) })
	run(notify.FeedFailing, func() ([]notify.N, error) { return w.feeds(ctx, now) })
	run(notify.ExitTarget, func() ([]notify.N, error) { return w.exitTargets(ctx) })
	// faulty locked conditions are marked before anything reads the locks
	if _, err := portfolio.CheckFaults(ctx, w.Pool); err != nil {
		errs = append(errs, fmt.Errorf("faulty conditions: %w", err))
	} else if err := w.faultyAlerts(ctx); err != nil {
		errs = append(errs, err)
	}
	run(notify.ExitPrompt, func() ([]notify.N, error) { return w.exitPrompts(ctx) })
	run(notify.ThesisBroken, func() ([]notify.N, error) { return w.tradeConditions(ctx) })
	run(notify.ReviewEscalation, func() ([]notify.N, error) { return w.escalations(ctx) })
	// one row per automatic exit, never a condition: an exit is a thing
	// that happened, and the row stays until you mark it done
	if err := w.autoExits(ctx); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", notify.AutoExit, err))
	}
	run(notify.LoopMissed, func() ([]notify.N, error) { return w.loopRuns(ctx, now) })
	if w.staleAt.IsZero() || now.Sub(w.staleAt) >= StaleEvery {
		w.staleAt = now
		run(notify.ThesisStale, func() ([]notify.N, error) { return w.staleTheses(ctx, now) })
	}
	// a finished deep dive stops needing you once its asset left the verdict
	if _, err := notify.ResolveMatching(ctx, w.Pool, notify.BundleReady,
		`subject_id is not null and not exists (select 1 from subjects s where s.id = notifications.subject_id and s.status = 'researched')`); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// stopState reads the kill switch and whether the newest stop was the
// budget's (as What needs you reads it).
func (w *Watcher) stopState(ctx context.Context) (stopped, budget bool, err error) {
	if err := w.Pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&stopped); err != nil {
		return false, false, err
	}
	var verb, actor string
	err = w.Pool.QueryRow(ctx, `select verb, actor from events where verb in ('stopped', 'resumed', 'topped_up') and app = 'research' and entity is distinct from 'controls'
		order by ts desc, seq desc limit 1`).Scan(&verb, &actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return stopped, false, nil
	}
	if err != nil {
		return stopped, false, err
	}
	return stopped, verb == string(events.Stopped) && actor == events.ActorBudget, nil
}

func killSwitch(on bool) []notify.N {
	if !on {
		return nil
	}
	return []notify.N{{Kind: notify.KillSwitch, Title: "Everything is stopped", Body: "The kill switch is on: no job starts until you resume.",
		Href: "/controls", Entity: "settings", EntityID: "kill_switch", DedupeKey: notify.Key(notify.KillSwitch)}}
}

// budgetStop shares its key with the budget's 100% warning for the same
// budget day (alerts.Raise, "budget:day:<day>:100"), so the warning and the
// stop are one row.
func (w *Watcher) budgetStop(ctx context.Context, on bool) ([]notify.N, error) {
	if !on {
		return nil, nil
	}
	sp, err := settings.SpendNow(ctx, w.Pool)
	if err != nil {
		return nil, err
	}
	day := w.now().Format("2006-01-02")
	if sp.BudgetDay == "local" {
		day = w.now().In(knobs.Location(ctx, w.Pool)).Format("2006-01-02")
	}
	return []notify.N{{Kind: notify.BudgetStop, Title: "Today's budget is spent; everything stopped", Body: "It waits for you: raise the budget or resume on Money.",
		Href: "/money", Entity: "budget", EntityID: "budget", DedupeKey: "alert:budget:day:" + day + ":100"}}, nil
}

func (w *Watcher) pausedStages(ctx context.Context) ([]notify.N, error) {
	ps, err := controls.Read(ctx, w.Pool)
	if err != nil {
		return nil, err
	}
	var out []notify.N
	for key, p := range ps {
		if !p.Paused || p.Default {
			continue
		}
		label := "Everything"
		if st, ok := controls.Find(key); ok {
			label = st.Label
		} else if key != controls.All {
			label = key
		}
		body := "Paused"
		if p.By != "" {
			body += " by " + controls.Who(p.By)
		}
		if p.At != nil {
			body += " at " + p.At.UTC().Format("15:04") + " UTC"
		}
		body += "."
		if p.Note != "" {
			body += " " + p.Note
		}
		out = append(out, notify.N{Kind: notify.StagePaused, Title: label + " is paused", Body: body, Href: "/controls",
			Entity: "controls", EntityID: key, DedupeKey: notify.Key(notify.StagePaused, key)})
	}
	return out, nil
}

func (w *Watcher) signoff(ctx context.Context) ([]notify.N, error) {
	n, oldest := signoff.Count(ctx, w.Pool)
	if n == 0 {
		return nil, nil
	}
	title := fmt.Sprintf("%d ideas wait for research approval", n)
	if n == 1 {
		title = "1 idea waits for research approval"
	}
	body := "Nothing is researched until you say so."
	if oldest != nil {
		body = "The oldest has waited since " + oldest.UTC().Format("2 Jan 15:04") + " UTC. " + body
	}
	return []notify.N{{Kind: notify.SignoffWaiting, Title: title, Body: body, Href: "/signoff", Entity: "signoff", EntityID: "signoff",
		DedupeKey: notify.Key(notify.SignoffWaiting)}}, nil
}

// jobsHeld is the top bar's "6 wait for AI": your own queued jobs whose
// every AI service is at its own cap or off.
func (w *Watcher) jobsHeld(ctx context.Context, now time.Time) ([]notify.N, error) {
	sb, err := controls.LoadServiceBoard(ctx, w.Pool, now)
	if err != nil {
		return nil, err
	}
	if len(sb.Blocks) == 0 {
		return nil, nil
	}
	kinds := make([]string, 0, len(sb.Blocks))
	for k := range sb.Blocks {
		kinds = append(kinds, k)
	}
	rows, err := w.Pool.Query(ctx, `select kind, count(*)::int from jobs where status = 'queued' and queued_by = 'you' and kind = any($1) group by kind`, kinds)
	if err != nil {
		return nil, err
	}
	by := map[string]int{}
	total, top, topN := 0, "", 0
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) == nil {
			by[k], total = n, total+n
			if n > topN || (n == topN && k < top) {
				top, topN = k, n
			}
		}
	}
	rows.Close()
	if total == 0 {
		return nil, rows.Err()
	}
	return []notify.N{{Kind: notify.JobsHeld, Title: queue.ServiceWaitSentence(by, sb.Blocks), Body: sb.Blocks[top].Fix, Href: "/controls",
		Entity: "controls", EntityID: "services", DedupeKey: notify.Key(notify.JobsHeld)}}, nil
}

// FeedGrace is how long a feed must have failed before it is worth a row.
const FeedGrace = 30 * time.Minute

func (w *Watcher) feeds(ctx context.Context, now time.Time) ([]notify.N, error) {
	rows, err := w.Pool.Query(ctx, `select feed, last_error, last_ok from feed_status where last_error is not null
		and (last_ok is null or last_ok < $1)`, now.Add(-FeedGrace))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notify.N
	for rows.Next() {
		var feed, msg string
		var ok *time.Time
		if err := rows.Scan(&feed, &msg, &ok); err != nil {
			return nil, err
		}
		body := "Its last read failed: " + w.cause(msg) + "."
		if ok != nil {
			body += " The last good read was " + ok.UTC().Format("2 Jan 15:04") + " UTC."
		}
		out = append(out, notify.N{Kind: notify.FeedFailing, Title: "The " + feedName(feed) + " feed is failing", Body: body, Href: "/stages/find",
			Entity: "feed", EntityID: feed, DedupeKey: notify.Key(notify.FeedFailing, feed)})
	}
	return out, rows.Err()
}

func feedName(f string) string {
	switch strings.ToLower(f) {
	case "dexscreener":
		return "DexScreener"
	case "coingecko":
		return "CoinGecko"
	case "defillama":
		return "DefiLlama"
	case "geckoterminal":
		return "GeckoTerminal"
	}
	return f
}

// exitTargets: an open position whose price now is at or past a rung of
// its exit plan (subjects.meta exit_ladder). It is a plan only: nothing
// sells on its own, so it needs you.
func (w *Watcher) exitTargets(ctx context.Context) ([]notify.N, error) {
	rows, err := w.Pool.Query(ctx, `with marks as (
			select distinct on (subject_id) subject_id, price_usd from price_history order by subject_id, ts desc, id desc)
		select distinct on (p.subject_id) p.subject_id::text, coalesce(s.symbol, s.name, s.identifier, s.id::text), s.meta->'exit_ladder', m.price_usd::float8
		from portfolio_positions p join subjects s on s.id = p.subject_id join marks m on m.subject_id = p.subject_id
		where p.status = 'open' and p.qty > 0 and jsonb_typeof(s.meta->'exit_ladder') = 'array' and m.price_usd > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notify.N
	for rows.Next() {
		var sid, label string
		var raw []byte
		var px float64
		if err := rows.Scan(&sid, &label, &raw, &px); err != nil {
			return nil, err
		}
		var ladder []struct {
			Label string  `json:"label"`
			Price float64 `json:"price"`
			Sell  string  `json:"sell"`
		}
		if json.Unmarshal(raw, &ladder) != nil {
			continue
		}
		for _, r := range ladder {
			if r.Price <= 0 || px < r.Price {
				continue
			}
			what := strings.TrimSpace(r.Label)
			if what == "" {
				what = "an exit"
			}
			body := "The price is " + money(px) + "."
			if s := strings.TrimSpace(r.Sell); s != "" {
				body += " The plan sells " + s + " there."
			}
			body += " Nothing sells on its own."
			out = append(out, notify.N{Kind: notify.ExitTarget, Title: fmt.Sprintf("%s reached %s at %s", label, what, money(r.Price)), Body: body,
				Href: "/portfolio", SubjectID: sid, Entity: "subject", EntityID: sid, DedupeKey: notify.Key(notify.ExitTarget, sid, fmt.Sprintf("%g", r.Price))})
		}
	}
	return out, rows.Err()
}

// exitPrompts: an open trade whose locked thesis broke (a fatal locked
// condition failed on two checks in a row; portfolio/locks.go). It needs
// you and stays open until the position closes or you dismiss it with a
// reason (or mark it done); a condition that breaks after that prompts
// again. Nothing closes on its own. A faulty condition (migration 0046)
// never counts, so a lock broken only by faulty conditions raises none and
// its prompt resolves. The body says what was compared ("Revenue floor:
// total value locked read $347.5M on 16 Oct, below the $400.0M floor (2
// checks in a row). At lock it read $349.7M."), and the payload carries the
// same readings so the console never parses the words.
func (w *Watcher) exitPrompts(ctx context.Context) ([]notify.N, error) {
	locks, err := portfolio.OpenLocks(ctx, w.Pool)
	if err != nil {
		return nil, err
	}
	labels, err := w.lockLabels(ctx, locks)
	if err != nil {
		return nil, err
	}
	var out []notify.N
	for _, l := range locks {
		if len(l.Broken) == 0 {
			continue
		}
		var last *time.Time
		for _, p := range l.Broken {
			if p.BrokenAt != nil && (last == nil || p.BrokenAt.After(*last)) {
				t := *p.BrokenAt
				last = &t
			}
		}
		var acted *time.Time
		if err := w.Pool.QueryRow(ctx, `select max(acted_at) from notifications where dedupe_key = $1 and acted_at is not null`, portfolio.ExitPromptKey(l.ID)).Scan(&acted); err != nil {
			return nil, err
		}
		skip := false
		// dismissed (with a reason, or marked done) after the newest break
		for _, t := range []*time.Time{l.ExitDismissedAt, acted} {
			if t != nil && (last == nil || !t.Before(*last)) {
				skip = true
			}
		}
		if skip {
			continue
		}
		lines := make([]string, 0, len(l.Broken))
		for _, p := range l.Broken {
			lines = append(lines, p.Reading.Words.Line)
		}
		lead := "The locked condition failed on two checks in a row. "
		if len(l.Broken) > 1 {
			lead = "The locked conditions failed on two checks in a row. "
		}
		body := lead + strings.Join(lines, " ") + " Close the position from the book; nothing closes on its own."
		if len(l.Faulty) > 0 {
			body += " " + faultyNote(len(l.Faulty))
		}
		label := labels[l.SubjectID]
		out = append(out, notify.N{Kind: notify.ExitPrompt, Severity: notify.NeedsYou, Title: label + " thesis broken: close the position", Body: body,
			Href: "/portfolio?position=" + l.SubjectID, SubjectID: l.SubjectID, Entity: "trade_thesis", EntityID: l.ID,
			DedupeKey: portfolio.ExitPromptKey(l.ID), Payload: map[string]any{"portfolio_id": l.PortfolioID, "lock_id": l.ID, "readings": readingsOf(l.Broken)}})
	}
	return out, nil
}

func faultyNote(n int) string {
	if n == 1 {
		return "One faulty condition is not counted."
	}
	return fmt.Sprintf("%d faulty conditions are not counted.", n)
}

// lockLabels names each lock's asset as the notifications do.
func (w *Watcher) lockLabels(ctx context.Context, locks []*portfolio.TradeLock) (map[string]string, error) {
	ids := make([]string, 0, len(locks))
	for _, l := range locks {
		ids = append(ids, l.SubjectID)
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := w.Pool.Query(ctx, `select id::text, coalesce(symbol, name, identifier, id::text) from subjects where id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, err
		}
		out[id] = label
	}
	return out, rows.Err()
}

// Reading is one condition's figures in a notification's payload.
type Reading struct {
	PredicateID string          `json:"predicate_id"`
	Name        string          `json:"name"`
	Claim       string          `json:"claim"`
	Severity    string          `json:"severity"`
	State       string          `json:"state"`
	Faulty      string          `json:"faulty_reason,omitempty"`
	Reading     figures.Reading `json:"reading"`
}

func readingsOf(ps []portfolio.LockPredicate) []Reading {
	out := make([]Reading, 0, len(ps))
	for _, p := range ps {
		out = append(out, Reading{PredicateID: p.ID, Name: p.Name, Claim: p.Claim, Severity: p.Severity, State: p.State, Faulty: p.FaultyReason, Reading: p.Reading})
	}
	return out
}

// tradeConditions: a locked structural or watch condition of an open trade
// failed. Worth knowing, with no exit prompt, and with its figures. A
// faulty condition is never "failed": it is not counted.
func (w *Watcher) tradeConditions(ctx context.Context) ([]notify.N, error) {
	locks, err := portfolio.OpenLocks(ctx, w.Pool)
	if err != nil {
		return nil, err
	}
	labels, err := w.lockLabels(ctx, locks)
	if err != nil {
		return nil, err
	}
	var out []notify.N
	for _, l := range locks {
		for _, p := range l.Conditions {
			if p.Severity == "fatal" || p.State != "broken" {
				continue
			}
			label := labels[l.SubjectID]
			body := fmt.Sprintf("A %s condition of the locked trade thesis failed. %s Worth knowing; only a fatal condition breaks the trade.", p.Severity, p.Reading.Words.Line)
			out = append(out, notify.N{Kind: notify.ThesisBroken, Severity: notify.WorthKnowing, Title: label + ": a locked " + p.Severity + " condition failed", Body: body,
				Href: "/portfolio?position=" + l.SubjectID, SubjectID: l.SubjectID, Entity: "trade_thesis", EntityID: l.ID,
				DedupeKey: notify.Key(notify.ThesisBroken, "trade", l.ID, p.ID), Payload: map[string]any{"lock_id": l.ID, "readings": readingsOf([]portfolio.LockPredicate{p})}})
		}
	}
	return out, nil
}

// faultyAlerts resolves the alert notifications (a thesis condition tripped
// or breached) of a condition that is faulty in an open lock: they rest on
// a condition that never counted. A capped "more" row folds several alerts
// and is left alone.
func (w *Watcher) faultyAlerts(ctx context.Context) error {
	_, err := notify.ResolveMatching(ctx, w.Pool, notify.ThesisBroken, `payload ? 'event_id' and coalesce(group_key, '') not like 'cap:%' and exists (
		select 1 from thesis_event e
		join trade_thesis_predicates p on p.source_thesis_id = e.thesis_id and p.predicate_id = e.predicate_id and p.state = 'faulty'
		join trade_theses l on l.id = p.lock_id and l.released_at is null
		where e.id = case when jsonb_typeof(notifications.payload->'event_id') = 'number' then (notifications.payload->>'event_id')::bigint end)`)
	return err
}

func money(v float64) string {
	switch {
	case v >= 1000:
		return fmt.Sprintf("$%.0f", v)
	case v >= 1:
		return fmt.Sprintf("$%.2f", v)
	}
	return fmt.Sprintf("$%.4g", v)
}

func (w *Watcher) escalations(ctx context.Context) ([]notify.N, error) {
	rows, err := w.Pool.Query(ctx, `select e.id::text, e.subject_id::text, coalesce(s.symbol, s.name, s.identifier, s.id::text), e.reason, coalesce(e.detail, ''), e.status
		from portfolio_escalations e join subjects s on s.id = e.subject_id where e.status in ('pending', 'queued') order by e.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notify.N
	for rows.Next() {
		var id, sid, label, reason, detail, status string
		if err := rows.Scan(&id, &sid, &label, &reason, &detail, &status); err != nil {
			return nil, err
		}
		body := "Why: " + portfolio.EscalationWord(reason)
		if detail != "" {
			body += " (" + detail + ")"
		}
		if status == "queued" {
			body += ". Its deep dive is queued."
		} else {
			body += ". It waits for today's cap and the Deep research budget."
		}
		out = append(out, notify.N{Kind: notify.ReviewEscalation, Title: "The daily review asked for a deep dive on " + label, Body: body,
			Href: "/portfolio/review", SubjectID: sid, Entity: "portfolio_escalation", EntityID: id, DedupeKey: notify.Key(notify.ReviewEscalation, id)})
	}
	return out, rows.Err()
}

// AutoExitWindow is how far back the sweep looks for automatic exits; an
// older one was either told already or predates migration 0057.
const AutoExitWindow = 24 * time.Hour

var exitWords = map[string]string{"stop_loss": "stop loss", "trailing_stop": "trailing stop"}

// autoExits tells the operator about every exit the trader's risk loop
// queued on its own (trader/internal/loops/risk.go: stop loss, trailing
// stop, take profit stages). They stay automatic, with a notification each;
// one
// worth_knowing row per sell order, written once.
func (w *Watcher) autoExits(ctx context.Context) error {
	rows, err := w.Pool.Query(ctx, `select o.id::text, o.reason, o.mode, coalesce(o.sell_pct, 100)::float8,
			coalesce(s.symbol, s.name, p.symbol, p.mint), coalesce(p.subject_id::text, ''),
			case when p.average_cost_sol > 0 and p.last_price_sol is not null
			     then ((p.last_price_sol - p.average_cost_sol) / p.average_cost_sol * 100)::float8 end
		from orders o join positions p on p.id = o.position_id left join subjects s on s.id = p.subject_id
		where o.side = 'sell' and (o.reason in ('stop_loss', 'trailing_stop') or o.reason like 'take\_profit\_%')
		  and o.created_at > $1
		  and not exists (select 1 from notifications n where n.dedupe_key = 'auto_exit:' || o.id::text)
		order by o.created_at`, w.now().Add(-AutoExitWindow))
	if err != nil {
		return err
	}
	type exit struct {
		id, reason, mode, label, sid string
		pct                          float64
		pnl                          *float64
	}
	var exits []exit
	for rows.Next() {
		var e exit
		if err := rows.Scan(&e.id, &e.reason, &e.mode, &e.pct, &e.label, &e.sid, &e.pnl); err != nil {
			rows.Close()
			return err
		}
		exits = append(exits, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range exits {
		what := exitWords[e.reason]
		if what == "" {
			what = "take profit stage " + strings.TrimPrefix(e.reason, "take_profit_")
		}
		title := fmt.Sprintf("The %s trader sold %.0f%% of %s on its %s", e.mode, e.pct, e.label, what)
		body := "This exit is automatic and already queued; nothing waits for you."
		if e.pnl != nil {
			body = fmt.Sprintf("At the last check it stood %+.1f%% against its average cost. ", *e.pnl) + body
		}
		if _, err := notify.Notify(ctx, w.Pool, notify.N{Kind: notify.AutoExit, Title: title, Body: body, Href: "/money", SubjectID: e.sid,
			Entity: "order", EntityID: e.id, DedupeKey: notify.Key(notify.AutoExit, e.id),
			Payload: map[string]any{"order_id": e.id, "reason": e.reason, "mode": e.mode, "sell_pct": e.pct}}); err != nil {
			return err
		}
	}
	return nil
}

// StuckAfter is how long a scheduled pass may run before it counts as one
// that never finished.
const StuckAfter = 2 * time.Hour

// loopRuns: a scheduled pass whose last run failed, or one that started
// and never finished (the core stopped under it).
func (w *Watcher) loopRuns(ctx context.Context, now time.Time) ([]notify.N, error) {
	rows, err := w.Pool.Query(ctx, `select name, coalesce(last_ok, true), coalesce(last_error, ''), last_started, last_finished from loop_runs
		where last_ok = false or (last_started is not null and last_started > coalesce(last_finished, '-infinity') and last_started < $1)`, now.Add(-StuckAfter))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notify.N
	for rows.Next() {
		var name, msg string
		var ok bool
		var started, finished *time.Time
		if err := rows.Scan(&name, &ok, &msg, &started, &finished); err != nil {
			return nil, err
		}
		if started != nil && (finished == nil || started.After(*finished)) && started.Before(now.Add(-StuckAfter)) {
			out = append(out, notify.N{Kind: notify.LoopMissed, Title: "The " + passName(name) + " pass never finished",
				Body: "It started at " + started.UTC().Format("2 Jan 15:04") + " UTC; a restart may have stopped it. It runs again at its next slot.",
				Href: "/ops", Entity: "loop", EntityID: name, DedupeKey: notify.Key(notify.LoopMissed, "stuck", name)})
			continue
		}
		if !ok {
			out = append(out, notify.N{Kind: notify.LoopMissed, Title: "The " + passName(name) + " pass failed", Body: w.cause(msg) + ". It runs again at its next slot.",
				Href: "/ops", Entity: "loop", EntityID: name, DedupeKey: notify.Key(notify.LoopMissed, "failed", name)})
		}
	}
	return out, rows.Err()
}

// passName is a loop_runs or loop name in words ("portfolio.review" is
// "portfolio review").
func passName(n string) string { return strings.NewReplacer(".", " ", "_", " ").Replace(n) }

func (w *Watcher) staleTheses(ctx context.Context, now time.Time) ([]notify.N, error) {
	xs, err := portfolio.StaleTheses(ctx, w.Pool, now)
	if err != nil {
		return nil, err
	}
	out := make([]notify.N, 0, len(xs))
	for _, x := range xs {
		body := x.Sentence
		if body == "" {
			body = x.Short
		}
		out = append(out, notify.N{Kind: notify.ThesisStale, Title: x.Label + "'s thesis is out of date", Body: body, Href: "/assets/" + x.SubjectID,
			SubjectID: x.SubjectID, Entity: "thesis", EntityID: x.ThesisID, DedupeKey: notify.Key(notify.ThesisStale, x.ThesisID)})
	}
	return out, nil
}

// ---- the loops' own notices ----

// LoopRestarted is loops.OnRestart: a loop panicked and starts again.
func LoopRestarted(pool *pgxpool.Pool) func(name, why string) {
	return func(name, why string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.LoopMissed, Title: "The " + passName(name) + " loop crashed and restarted",
			Body: "It stopped on an error and started again on its own: " + clients.RedactText(why), Href: "/ops", Entity: "loop", EntityID: name,
			DedupeKey: notify.Key(notify.LoopMissed, "restarted", name)}); err != nil {
			log.Printf("notify: loop restart: %v", err)
		}
	}
}

// LoopOverdue is loops.OnOverdue: a daily pass ran late because its slot
// went by while the core was down.
func LoopOverdue(pool *pgxpool.Pool) func(name string, last time.Time) {
	return func(name string, last time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.LoopMissed, Title: "The " + passName(name) + " pass missed its slot and ran late",
			Body: "It last finished " + last.UTC().Format("2 Jan 15:04") + " UTC; the core was down at its time, so it ran when the core came back.",
			Href: "/ops", Entity: "loop", EntityID: name, DedupeKey: notify.Key(notify.LoopMissed, "missed", name, last.UTC().Format("20060102"))}); err != nil {
			log.Printf("notify: loop overdue: %v", err)
		}
	}
}
