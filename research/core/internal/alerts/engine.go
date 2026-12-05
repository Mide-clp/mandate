package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// Engine evaluates every enabled rule once per Tick.
type Engine struct {
	Pool   *pgxpool.Pool
	Sender Sender
	Now    func() time.Time
}

const label = `coalesce(s.symbol, s.name, s.identifier, s.id::text)`

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

// Rules loads the enabled rules.
func (e *Engine) Rules(ctx context.Context) ([]Rule, error) {
	rows, err := e.Pool.Query(ctx, `select id::text, scope, coalesce(scope_id::text, ''), type, params, channel, cooldown_seconds
		from alert_rules where enabled order by created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rule
	for rows.Next() {
		var r Rule
		var params []byte
		var cd int
		if err := rows.Scan(&r.ID, &r.Scope, &r.ScopeID, &r.Type, &params, &r.Channel, &cd); err != nil {
			return nil, err
		}
		r.Params = ParseParams(params)
		r.Cooldown = time.Duration(cd) * time.Second
		out = append(out, r)
	}
	return out, rows.Err()
}

// scopeSubjects is the subject set a rule covers; nil means every subject.
func (e *Engine) scopeSubjects(ctx context.Context, r Rule) (map[string]bool, error) {
	var sql string
	switch r.Scope {
	case "global", "":
		return nil, nil
	case "subject":
		return map[string]bool{r.ScopeID: true}, nil
	case "watchlist":
		sql = `select subject_id::text from watchlist_items where watchlist_id = $1`
	case "portfolio":
		sql = `select distinct subject_id::text from position_log where portfolio_id = $1`
	default:
		return map[string]bool{}, nil
	}
	rows, err := e.Pool.Query(ctx, sql, r.ScopeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// Tick evaluates every rule and returns how many alerts fired.
func (e *Engine) Tick(ctx context.Context) (int, error) {
	rules, err := e.Rules(ctx)
	if err != nil {
		return 0, err
	}
	fired := 0
	var errs []error
	for _, r := range rules {
		n, err := e.evaluate(ctx, r)
		fired += n
		if err != nil {
			errs = append(errs, fmt.Errorf("rule %s (%s): %w", r.ID, r.Type, err))
		}
	}
	return fired, errors.Join(errs...)
}

func (e *Engine) evaluate(ctx context.Context, r Rule) (int, error) {
	scope, err := e.scopeSubjects(ctx, r)
	if err != nil {
		return 0, err
	}
	var obs []Observation
	var cursorKey string
	var newCursor int64
	switch r.Type {
	case "price_vs_entry":
		obs, err = e.priceObs(ctx, r)
	case "liquidity_change":
		obs, err = e.liquidityObs(ctx, r)
	case "predicate_breach", "rerearch_result", "exit_logged", "score_change", "new_contradiction", "source_removed", "theme_status", "theme_new":
		cursorKey = "cursor:" + r.ID
		var cursor int64
		var seeded bool
		cursor, seeded, err = e.cursor(ctx, cursorKey)
		if err != nil {
			return 0, err
		}
		obs, newCursor, err = e.eventObs(ctx, r, cursor)
		if err == nil && !seeded {
			// First sight of this rule: start from now rather than replay
			// every migrated event as a fresh alert.
			return 0, e.setCursor(ctx, cursorKey, newCursor)
		}
	case "holder_change":
		return 0, nil // no holder source; the rule ships disabled
	default:
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	now := e.now()
	fired := 0
	for _, o := range obs {
		if scope != nil && !scope[o.SubjectID] {
			continue
		}
		key := StateKey(r.ID, o.SubjectID)
		if o.Event {
			key = StateKey(r.ID, o.SubjectID+":"+o.EventKey)
		}
		prev, err := e.state(ctx, key)
		if err != nil {
			return fired, err
		}
		f := Decide(r, o, prev, now)
		if f.ShouldFire {
			if err := e.write(ctx, f, now); err != nil {
				return fired, err
			}
			fired++
		}
		if f.StateChange || f.ShouldFire {
			if err := e.saveState(ctx, f, now); err != nil {
				return fired, err
			}
		}
	}
	if cursorKey != "" {
		if err := e.setCursor(ctx, cursorKey, newCursor); err != nil {
			return fired, err
		}
	}
	return fired, nil
}

func (e *Engine) state(ctx context.Context, key string) (*State, error) {
	var s State
	err := e.Pool.QueryRow(ctx, `select coalesce(last_state, ''), last_fired_at from alert_state where dedupe_key = $1`, key).Scan(&s.LastState, &s.LastFiredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &s, err
}

func (e *Engine) saveState(ctx context.Context, f Fire, now time.Time) error {
	var firedAt *time.Time
	if f.ShouldFire {
		firedAt = &now
	}
	_, err := e.Pool.Exec(ctx, `insert into alert_state (dedupe_key, last_state, last_fired_at, updated_at) values ($1, $2, $3, $4)
		on conflict (dedupe_key) do update set last_state = excluded.last_state,
		last_fired_at = coalesce(excluded.last_fired_at, alert_state.last_fired_at), updated_at = excluded.updated_at`,
		f.StateKey, f.NewState, firedAt, now)
	return err
}

func (e *Engine) cursor(ctx context.Context, key string) (int64, bool, error) {
	var c int64
	err := e.Pool.QueryRow(ctx, `select cursor from alert_state where dedupe_key = $1`, key).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return c, err == nil, err
}

func (e *Engine) setCursor(ctx context.Context, key string, c int64) error {
	_, err := e.Pool.Exec(ctx, `insert into alert_state (dedupe_key, cursor, updated_at) values ($1, $2, now())
		on conflict (dedupe_key) do update set cursor = greatest(alert_state.cursor, excluded.cursor), updated_at = now()`, key, c)
	return err
}

// write stores the alert and delivers it on the rule's channel.
// The title, body and payload are redacted first: evidence URLs reach them
// (new_contradiction, source_removed) and a stored URL may carry a key.
func (e *Engine) write(ctx context.Context, f Fire, now time.Time) error {
	f.Obs = redactObs(f.Obs)
	payload, _ := json.Marshal(f.Obs.Payload)
	var subj, thesis, pred any
	if f.Obs.SubjectID != "" {
		subj = f.Obs.SubjectID
	}
	if f.Obs.ThesisID != "" {
		thesis = f.Obs.ThesisID
	}
	if f.Obs.PredicateID != "" {
		pred = f.Obs.PredicateID
	}
	var id string
	if err := e.Pool.QueryRow(ctx, `insert into alerts (rule_id, subject_id, thesis_id, predicate_id, dedupe_key, severity, title, body, payload, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) returning id::text`,
		f.Rule.ID, subj, thesis, pred, f.DedupeKey, f.Obs.Severity, f.Obs.Title, f.Obs.Body, payload, now).Scan(&id); err != nil {
		return err
	}
	// every alert is in the console's notifications, whatever its channel
	n := notify.N{Kind: notify.KindOfAlert(f.Rule.Type, ""), Severity: notify.SeverityOfAlert(f.Obs.Severity), Title: f.Obs.Title, Body: f.Obs.Body,
		Href: "/notifications", DedupeKey: "alert:" + f.DedupeKey, SourceAlertID: id, At: now,
		Payload: map[string]any{}}
	for k, v := range f.Obs.Payload {
		n.Payload[k] = v
	}
	n.Payload["rule_type"], n.Payload["alert_severity"] = f.Rule.Type, f.Obs.Severity
	if f.Obs.SubjectID != "" {
		n.SubjectID, n.Entity, n.EntityID, n.Href = f.Obs.SubjectID, "subject", f.Obs.SubjectID, "/assets/"+f.Obs.SubjectID
	}
	inApp(ctx, e.Pool, n)
	switch f.Rule.Channel {
	case "digest":
		return nil // the daily digest delivers it
	case "none":
		b, _ := json.Marshal(Delivery{Channel: "none", OK: true})
		_, err := e.Pool.Exec(ctx, `update alerts set delivery = $2 where id = $1`, id, b)
		return err
	}
	if why := Hold(ctx, e.Pool, EventOf(f.Rule.Type), now); why != "" {
		return held(ctx, e.Pool, id, why)
	}
	if e.Sender == nil {
		return nil
	}
	d := e.Sender.Send(ctx, Message(f.Obs))
	b, _ := json.Marshal(d)
	_, err := e.Pool.Exec(ctx, `update alerts set delivery = $2, delivered_at = case when $3 then now() else null end where id = $1`, id, b, d.OK)
	return err
}

// redactObs strips credentials from everything an alert stores or sends.
func redactObs(o Observation) Observation {
	o.Title = clients.RedactText(o.Title)
	o.Body = clients.RedactText(o.Body)
	o.Label = clients.RedactText(o.Label)
	if o.Payload != nil {
		o.Payload = clients.RedactValue(o.Payload).(map[string]any)
	}
	return o
}

func (e *Engine) priceObs(ctx context.Context, r Rule) ([]Observation, error) {
	rows, err := e.Pool.Query(ctx, `with marks as (
			select distinct on (subject_id) subject_id, price_usd from price_history order by subject_id, ts desc, id desc),
		refs as (
			select subject_id, avg_cost::float8 as ref, 'avg_cost' as kind, 0 as pri from portfolio_positions where status = 'open' and avg_cost > 0
			union all
			select subject_id, entry_price::float8, 'entry', 1 from watchlist_items where entry_price > 0)
		select distinct on (r.subject_id) r.subject_id::text, `+label+`, r.ref, r.kind, m.price_usd
		from refs r join marks m on m.subject_id = r.subject_id join subjects s on s.id = r.subject_id
		order by r.subject_id, r.pri`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Observation
	for rows.Next() {
		var in PriceInput
		if err := rows.Scan(&in.SubjectID, &in.Label, &in.Reference, &in.RefKind, &in.Price); err != nil {
			return nil, err
		}
		out = append(out, PriceVsEntry(r, in))
	}
	return out, rows.Err()
}

func (e *Engine) liquidityObs(ctx context.Context, r Rule) ([]Observation, error) {
	rows, err := e.Pool.Query(ctx, `with latest as (
			select distinct on (subject_id) subject_id, liquidity_usd from price_history
			where liquidity_usd is not null and ts > now() - interval '2 hours' order by subject_id, ts desc),
		dayago as (
			select distinct on (subject_id) subject_id, liquidity_usd from price_history
			where liquidity_usd is not null and ts <= now() - interval '24 hours' and ts > now() - interval '48 hours'
			order by subject_id, ts desc)
		select l.subject_id::text, `+label+`, l.liquidity_usd, d.liquidity_usd
		from latest l join dayago d on d.subject_id = l.subject_id join subjects s on s.id = l.subject_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Observation
	for rows.Next() {
		var in LiquidityInput
		if err := rows.Scan(&in.SubjectID, &in.Label, &in.Now, &in.DayAgo); err != nil {
			return nil, err
		}
		out = append(out, LiquidityChange(r, in))
	}
	return out, rows.Err()
}

// eventObs reads the rows past the cursor for an edge rule and returns the
// observations plus the new cursor (the max id seen, or the max seen
// timestamp in microseconds for score_change).
func (e *Engine) eventObs(ctx context.Context, r Rule, cursor int64) ([]Observation, int64, error) {
	next := cursor
	var out []Observation
	switch r.Type {
	case "predicate_breach", "rerearch_result":
		kinds := []string{"trip", "breach", "untrip"}
		if r.Type == "rerearch_result" {
			kinds = []string{"proposed"}
		}
		rows, err := e.Pool.Query(ctx, `select ev.id, ev.thesis_id::text, t.subject_id::text, `+label+`, ev.kind, coalesce(ev.predicate_id, ''),
			coalesce(p.severity, ''), coalesce(p.claim, ''), t.headline,
			exists (select 1 from trade_theses l where l.subject_id = t.subject_id and l.released_at is null), t.portfolio_id is null,
			coalesce(p.kind, ''), coalesce(p.spec, '{}'::jsonb), ev.detail, ev.created_at,
			exists (select 1 from trade_thesis_predicates lp join trade_theses l on l.id = lp.lock_id and l.released_at is null
				where lp.source_thesis_id = ev.thesis_id and lp.predicate_id = ev.predicate_id and lp.state = 'faulty')
			from thesis_event ev join thesis t on t.id = ev.thesis_id join subjects s on s.id = t.subject_id
			left join thesis_predicate p on p.thesis_id = ev.thesis_id and p.predicate_id = ev.predicate_id
			where ev.id > $1 and ev.kind = any($2) order by ev.id limit 500`, cursor, kinds)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var ev ThesisEvent
			var pkind string
			var spec, detail []byte
			var at time.Time
			if err := rows.Scan(&ev.ID, &ev.ThesisID, &ev.SubjectID, &ev.Label, &ev.Kind, &ev.PredicateID, &ev.Severity, &ev.Claim, &ev.Headline, &ev.Held, &ev.Research,
				&pkind, &spec, &detail, &at, &ev.Faulty); err != nil {
				return nil, cursor, err
			}
			ev.Figures = EventFigures(ev.PredicateID, pkind, spec, detail, at)
			next = max(next, ev.ID)
			var o Observation
			var ok bool
			if r.Type == "rerearch_result" {
				o, ok = RerearchResult(ev)
			} else {
				o, ok = PredicateBreach(ev)
			}
			if ok {
				out = append(out, o)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor {
			_ = e.Pool.QueryRow(ctx, `select coalesce(max(id), $1) from thesis_event`, cursor).Scan(&next)
		}
	case "theme_status", "theme_new":
		kinds := []string{"status"}
		if r.Type == "theme_new" {
			kinds = []string{"drafted"}
		}
		rows, err := e.Pool.Query(ctx, `select ev.id, t.subject_id::text, t.name, ev.kind, coalesce(ev.detail->>'to', ''), coalesce(ev.detail->>'line', '')
			from theme_event ev join themes t on t.id = ev.theme_id where ev.id > $1 and ev.kind = any($2) order by ev.id limit 500`, cursor, kinds)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var ev ThemeEvent
			if err := rows.Scan(&ev.ID, &ev.SubjectID, &ev.Name, &ev.Kind, &ev.To, &ev.Line); err != nil {
				return nil, cursor, err
			}
			next = max(next, ev.ID)
			if o, ok := ThemeAlert(ev); ok {
				out = append(out, o)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor {
			_ = e.Pool.QueryRow(ctx, `select coalesce(max(id), $1) from theme_event`, cursor).Scan(&next)
		}
	case "exit_logged":
		rows, err := e.Pool.Query(ctx, `select l.id, l.subject_id::text, `+label+`, coalesce(l.price_used, 0)::float8, coalesce(pp.realized, 0)::float8
			from position_log l join subjects s on s.id = l.subject_id
			left join portfolio_positions pp on pp.portfolio_id = l.portfolio_id and pp.subject_id = l.subject_id
			where l.id > $1 and l.qty_total = 0 and l.qty_delta < 0 and l.source <> 'migrated' order by l.id limit 500`, cursor)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var in ExitInput
			if err := rows.Scan(&in.LogID, &in.SubjectID, &in.Label, &in.Price, &in.Realized); err != nil {
				return nil, cursor, err
			}
			next = max(next, in.LogID)
			out = append(out, ExitLogged(in))
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor {
			_ = e.Pool.QueryRow(ctx, `select coalesce(max(id), $1) from position_log`, cursor).Scan(&next)
		}
	case "score_change":
		rows, err := e.Pool.Query(ctx, `select p.id::text, p.subject_id::text, `+label+`, p.score_total::float8,
			(select q.score_total::float8 from reports q where q.subject_id = p.subject_id and q.id <> p.id and q.score_total is not null
				and q.scored_at < p.scored_at order by q.scored_at desc limit 1), (extract(epoch from p.scored_at) * 1000000)::bigint
			from reports p join subjects s on s.id = p.subject_id
			where p.score_total is not null and p.scored_at > to_timestamp($1::float8 / 1000000) order by p.scored_at limit 500`, cursor)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var in ScoreInput
			var prev *float64
			var at int64
			if err := rows.Scan(&in.ReportID, &in.SubjectID, &in.Label, &in.Score, &prev, &at); err != nil {
				return nil, cursor, err
			}
			next = max(next, at)
			if prev != nil {
				in.Previous, in.HasPrev = *prev, true
			}
			if o, ok := ScoreChange(r, in); ok {
				out = append(out, o)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor && cursor == 0 {
			next = e.now().UnixMicro()
		}
	case "new_contradiction":
		rows, err := e.Pool.Query(ctx, `select ev.id, ev.subject_id::text, `+label+`, ev.claim, coalesce(ev.source_url, ''), t.id::text
			from evidence ev join subjects s on s.id = ev.subject_id
			join thesis t on t.subject_id = ev.subject_id and t.status = 'active' and t.created_at < ev.created_at
			where ev.id > $1 and not ev.supports and ev.reliability in ('official', 'primary') order by ev.id limit 500`, cursor)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var sid, lbl, claim, src, tid string
			if err := rows.Scan(&id, &sid, &lbl, &claim, &src, &tid); err != nil {
				return nil, cursor, err
			}
			next = max(next, id)
			out = append(out, Observation{SubjectID: sid, Label: lbl, Event: true, EventKey: fmt.Sprintf("evidence:%d", id), Severity: "structural",
				ThesisID: tid, Title: lbl + ": new contradicting evidence", Body: claim + " " + src, Payload: map[string]any{"evidence_id": id, "url": src}})
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor {
			_ = e.Pool.QueryRow(ctx, `select coalesce(max(id), $1) from evidence`, cursor).Scan(&next)
		}
	case "source_removed":
		rows, err := e.Pool.Query(ctx, `select c.id, ev.subject_id::text, `+label+`, c.status, coalesce(ev.source_url, ''), t.id::text
			from source_checks c join evidence ev on ev.id = c.evidence_id join subjects s on s.id = ev.subject_id
			join thesis t on t.subject_id = ev.subject_id and t.status = 'active'
			where c.id > $1 and c.status in ('gone', 'changed') order by c.id limit 500`, cursor)
		if err != nil {
			return nil, cursor, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var sid, lbl, status, src, tid string
			if err := rows.Scan(&id, &sid, &lbl, &status, &src, &tid); err != nil {
				return nil, cursor, err
			}
			next = max(next, id)
			out = append(out, Observation{SubjectID: sid, Label: lbl, Event: true, EventKey: "source:" + src + ":" + status, Severity: "watch",
				ThesisID: tid, Title: fmt.Sprintf("%s: a cited source is %s", lbl, status), Body: src, Payload: map[string]any{"check_id": id, "url": src, "status": status}})
		}
		if err := rows.Err(); err != nil {
			return nil, cursor, err
		}
		if next == cursor {
			_ = e.Pool.QueryRow(ctx, `select coalesce(max(id), $1) from source_checks`, cursor).Scan(&next)
		}
	}
	return out, next, nil
}

// Digest sends every undelivered digest alert as one message.
func (e *Engine) Digest(ctx context.Context) (int, error) {
	// digest rules, plus alerts held through quiet hours
	rows, err := e.Pool.Query(ctx, `select a.id::text, a.severity, a.title from alerts a left join alert_rules r on r.id = a.rule_id
		where (r.channel = 'digest' or a.delivery->>'held' = 'quiet') and a.delivered_at is null order by a.created_at limit 100`)
	if err != nil {
		return 0, err
	}
	var ids []string
	text := "Daily alert digest"
	for rows.Next() {
		var id, sev, title string
		if rows.Scan(&id, &sev, &title) == nil {
			ids = append(ids, id)
			text += "\n- " + title
		}
	}
	rows.Close()
	if len(ids) == 0 || e.Sender == nil {
		return 0, nil
	}
	d := e.Sender.Send(ctx, clients.RedactText(text))
	b, _ := json.Marshal(d)
	_, err = e.Pool.Exec(ctx, `update alerts set delivery = $2, delivered_at = case when $3 then now() else null end where id = any($1::uuid[])`, ids, b, d.OK)
	return len(ids), err
}

// Loop evaluates the rules every minute and sends the digest at the
// digest_time setting in the operator's time zone (08:00 UTC by default).
// Alerts are not research spend, so the kill switch does not stop them.
// DigestLoopName is the daily summary's row in loop_runs.
const DigestLoopName = "alerts.digest"

func Loop(ctx context.Context, pool *pgxpool.Pool) {
	e := &Engine{Pool: pool, Sender: &ChannelSender{Pool: pool, N: NewNotifier()}}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if n, err := e.Tick(ctx); err != nil {
			log.Printf("alerts: %v", err)
		} else if n > 0 {
			log.Printf("alerts: %d fired", n)
		}
		// the summary time is Settings (digest_time, in the operator's zone);
		// its last run is kept in loop_runs, so a restart repeats nothing
		hh, mm, loc := knobs.SlotOf(pool, "digest_time", 8, 0)(ctx)
		if last, known := loops.LastFinished(ctx, pool, DigestLoopName); loops.OverdueIn(last, known, time.Now(), hh, mm, loc) {
			_ = loops.Run(ctx, pool, DigestLoopName, time.Now, func() error {
				n, err := e.Digest(ctx)
				if err == nil && n > 0 {
					log.Printf("alerts: digest of %d sent", n)
				}
				return err
			})
		}
	}
}
