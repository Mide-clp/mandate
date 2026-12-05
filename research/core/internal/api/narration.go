package api

// The narration surface: the digest Home shows, the operator read marker,
// the Needs you queue and the tape. Every sentence comes from narrate; the
// handlers here only pick the rows and the numbers.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

const (
	readMarkerKey = "last_read_at"
	markerCap     = 7 * 24 * time.Hour
	digestLimit   = 5000
)

func (s *Server) narrationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/digest", s.digest)
	mux.HandleFunc("GET /api/read_marker", s.getReadMarker)
	mux.HandleFunc("PUT /api/read_marker", s.putReadMarker)
	mux.HandleFunc("GET /api/read-marker", s.getReadMarker)
	mux.HandleFunc("PUT /api/read-marker", s.putReadMarker)
	mux.HandleFunc("GET /api/needs_you", s.needsYou)
	mux.HandleFunc("GET /api/tape", s.tape)
}

// readMarker returns the operator's last_read_at and whether it is set.
func (s *Server) readMarker(ctx context.Context) (time.Time, bool) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `select value from settings where key = $1`, readMarkerKey).Scan(&raw); err != nil {
		return time.Time{}, false
	}
	var v string
	if json.Unmarshal(raw, &v) != nil || v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// mandateStart is the first visit's window start: the oldest event.
func (s *Server) mandateStart(ctx context.Context) time.Time {
	var t *time.Time
	_ = s.pool.QueryRow(ctx, `select min(ts) from events where app = 'research'`).Scan(&t)
	if t == nil {
		return time.Now().UTC().Add(-24 * time.Hour)
	}
	return t.UTC()
}

func (s *Server) getReadMarker(w http.ResponseWriter, r *http.Request) {
	at, set := s.readMarker(r.Context())
	out := map[string]any{"set": set, "cap_days": 7}
	if set {
		out["at"] = at
	} else {
		out["at"] = nil
	}
	writeJSON(w, http.StatusOK, out)
}

// putReadMarker sets last_read_at, capped at seven days back and never in
// the future, and tells every open stream so a second tab agrees.
func (s *Server) putReadMarker(w http.ResponseWriter, r *http.Request) {
	var in struct {
		At string `json:"at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.At == "" {
		writeErr(w, http.StatusBadRequest, "body must be {at: rfc3339 time}")
		return
	}
	at, err := time.Parse(time.RFC3339Nano, in.At)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "at must be an RFC 3339 time")
		return
	}
	now := time.Now().UTC()
	capped := false
	if at.Before(now.Add(-markerCap)) {
		at, capped = now.Add(-markerCap), true
	}
	if at.After(now) {
		at = now
	}
	at = at.UTC()
	b, _ := json.Marshal(at.Format(time.RFC3339Nano))
	if _, err := s.pool.Exec(r.Context(), `insert into settings (key, value) values ($1, $2)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, readMarkerKey, b); err != nil {
		writeDBErr(w, err)
		return
	}
	events.Broadcast("read_marker", map[string]any{"at": at})
	writeJSON(w, http.StatusOK, map[string]any{"at": at, "capped": capped})
}

// decision is one Needs you row, in the Claude Code permission card shape:
// a one-line reason with the one number that justifies it, the exact
// action, the consequence, then the labelled verbs.
type decision struct {
	Kind        string   `json:"kind"`
	Reason      string   `json:"reason"`
	Number      string   `json:"number"`
	Action      string   `json:"action"`
	Consequence string   `json:"consequence"`
	Verbs       []string `json:"verbs"`
	Entity      string   `json:"entity"`
	EntityID    string   `json:"entity_id"`
	// Label is the entity's display name, At when the row became a decision
	// (the report's time for promote), Cost what reaching it cost in the
	// ledger. Cost is null when the ledger holds nothing for it (research
	// from before the ledger existed), never a guess.
	Label string `json:"label,omitempty"`
	// Title and Why are the row's two lines (component-plain-language): the
	// name, or "Anthropic is paused", over a short plain reason. Reason stays
	// the full sentence for screen readers, titles and the tape.
	Title string `json:"title,omitempty"`
	Why   string `json:"why,omitempty"`
	// Score is the evidence score 0 to 100 for the row's score rule; nil
	// when the row has none (a paused AI, the budget).
	Score *float64       `json:"score,omitempty"`
	At    *time.Time     `json:"at,omitempty"`
	Cost  *costAggregate `json:"cost"`
	// Value is the report's value axis: how attractive, beside the
	// evidence Score; nil before the report has one.
	Value *valueAxis `json:"value,omitempty"`
}

// costAggregate is the tooltips skill's CostAggregate: the ledger total
// with its call counts.
type costAggregate struct {
	CostUSD       *string `json:"cost_usd"`
	Calls         int64   `json:"calls"`
	UnpricedCalls int64   `json:"unpriced_calls"`
	Scope         string  `json:"scope"`
}

var balanceExhausted = regexp.MustCompile(`(?i)credit|balance|insufficient|quota`)
var statusCode = regexp.MustCompile(`\b([45]\d\d)\b`)

// The closing quote is optional: the worker stores the first few hundred characters of the error, and a long
// message (Gemini's quota text) is cut before it closes.
var providerMessage = regexp.MustCompile(`"message"\s*:\s*"([^"]+)"?`)

// providerPhrase pulls the status code and the provider's own words from a
// stored error string.
func providerPhrase(reason string) (int, string) {
	code := 0
	if m := statusCode.FindStringSubmatch(reason); m != nil {
		code, _ = strconv.Atoi(m[1])
	}
	phrase := reason
	if m := providerMessage.FindStringSubmatch(reason); m != nil {
		phrase = m[1]
	}
	if i := strings.Index(phrase, ". "); i > 0 {
		phrase = phrase[:i]
	}
	phrase = strings.TrimSpace(phrase)
	if len(phrase) > 80 {
		phrase = strings.TrimSpace(phrase[:80])
	}
	return code, phrase
}

// decisions computes the Needs you queue in the narration skill's three
// kinds: promote (a researched subject with a report), release (a provider
// on cooldown with jobs parked on it; the parked jobs are the row's
// consequence, never rows of their own) and budget (Mandate stopped by
// its daily cap and not yet resumed). Every row's third verb is Later.
func (s *Server) decisions(ctx context.Context) ([]decision, error) {
	out := []decision{}
	// promote_floor: a find scoring below it never asks you (0 asks about
	// every find; an unscored find waits for its score when a floor is set).
	floor := knobs.Int(ctx, s.pool, "promote_floor")
	subjects, err := many(ctx, s.pool, `select s.id::text as id, s.name, s.identifier, s.kind,
		p.score_total::float8 as score, p.direction, p.confidence::float8 as confidence, p.bundle_id::text as bundle_id,
		p.value_score::float8 as value_score, p.value_word, p.value_band, p.value_low_pct, p.value_high_pct, p.value_gap_pct,
		p.created_at as reported_at, l.cost_usd::text as cost_usd, coalesce(l.calls, 0) as calls, coalesce(l.unpriced, 0) as unpriced
		from subjects s join lateral (select score_total, direction, confidence, bundle_id, created_at, value_score, value_word,
			value_band, value_low_pct, value_high_pct, value_gap_pct from reports
			where subject_id = s.id order by created_at desc limit 1) p on true
		left join lateral (select sum(cost_usd) as cost_usd, count(*) as calls, count(*) filter (where cost_usd is null) as unpriced
			from cost_ledger where subject_id = s.id) l on l.calls > 0
		where s.status = 'researched' and ($1::int = 0 or p.score_total >= $1::int)
		order by p.score_total desc nulls last, s.updated_at desc`, floor)
	if err != nil {
		return nil, err
	}
	for _, row := range subjects {
		name := subjectName(row)
		score, hasScore := row["score"].(float64)
		direction, _ := row["direction"].(string)
		conf, hasConf := row["confidence"].(float64)
		number := "n/a"
		if hasScore {
			number = narrate.Score(score)
		}
		d := decision{
			Kind: "promote", Reason: narrate.PromoteReason(name, score, direction, conf, hasConf), Number: number,
			Action:      "Watch " + name,
			Consequence: narrate.PromoteConsequence,
			Verbs:       []string{"Watch", "Reject", "Not now"}, Entity: "subject", EntityID: row["id"].(string), Label: name,
			Title: name, Why: narrate.PromoteWhy(direction, conf, hasConf),
		}
		if hasScore {
			d.Score = &score
		}
		d.Value = valueFromRow(row)
		if at, ok := row["reported_at"].(time.Time); ok {
			d.At = &at
		}
		if calls, _ := row["calls"].(int64); calls > 0 {
			c := &costAggregate{Calls: calls, Scope: "subject"}
			c.UnpricedCalls, _ = row["unpriced"].(int64)
			if v, ok := row["cost_usd"].(string); ok {
				c.CostUSD = &v
			}
			d.Cost = c
		}
		out = append(out, d)
	}

	if d, ok := s.signoffDecision(ctx); ok {
		out = append(out, d)
	}

	providers, err := many(ctx, s.pool, `select p.provider, coalesce(p.reason, '') as reason, p.cooldown_until, p.updated_at,
		(select count(*) from jobs j where j.status = 'queued' and j.error ilike 'waiting:%'
			and j.error ~* (p.provider || '/[^:;]+: provider in cooldown')) as waiting
		from provider_status p where not p.available and (p.cooldown_until is null or p.cooldown_until > now()) order by p.provider`)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for _, row := range providers {
		waiting, _ := row["waiting"].(int64)
		if waiting <= 0 {
			continue // the fallback did its job; nothing waits, nothing to decide
		}
		id := row["provider"].(string)
		code, phrase := providerPhrase(row["reason"].(string))
		cause := narrate.Cause(code, phrase)
		updated, _ := row["updated_at"].(time.Time)
		forMin := int(math.Round(now.Sub(updated).Minutes()))
		until, _ := row["cooldown_until"].(time.Time)
		jobs := strconv.FormatInt(waiting, 10) + " jobs parked on it"
		if waiting == 1 {
			jobs = "1 job parked on it"
		}
		at := updated
		out = append(out, decision{
			Kind: "release", Reason: narrate.ProviderReason(id, cause, until), Number: strconv.Itoa(forMin) + " min",
			Action:      "Use " + events.ProviderName(id) + " now",
			Consequence: jobs + "; they retry at once, and another failure pauses it again.",
			Verbs:       []string{"Use it now", "Not now"}, Entity: "provider", EntityID: id,
			Label: events.ProviderName(id), Title: narrate.ProviderTitle(id), Why: narrate.ProviderWhy(cause, int(waiting)), At: &at,
		})
	}

	if b, ok, err := s.budgetDecision(ctx); err != nil {
		return nil, err
	} else if ok {
		out = append(out, b)
	}
	return out, nil
}

// signoffDecision is one row for every find waiting for sign-off before
// its deep dive (migration 0032): the count, what one deep dive costs and
// the oldest wait. Its one verb opens the sign-off list.
func (s *Server) signoffDecision(ctx context.Context) (decision, bool) {
	n, oldest := signoff.Count(ctx, s.pool)
	if n == 0 {
		return decision{}, false
	}
	est := signoff.Quote(ctx, s.pool)
	title := fmt.Sprintf("%d ideas wait for research approval", n)
	if n == 1 {
		title = "1 idea waits for research approval"
	}
	why := []string{}
	reason := title + " before their deep dive"
	if n == 1 {
		reason = title + " before its deep dive"
	}
	if est.USD != nil {
		why = append(why, est.Each)
		reason += "; a deep dive costs " + est.Text
	}
	if oldest != nil {
		why = append(why, "oldest waited "+narrate.FormatDuration(time.Since(*oldest)))
	}
	why = append(why, "nothing is researched until you say so")
	d := decision{
		Kind: "signoff", Reason: reason + ".", Number: strconv.Itoa(n),
		Action:      "Review the waiting ideas",
		Consequence: "Research this queues the deep dive first in line; Pass keeps the idea listed as passed.",
		Verbs:       []string{"Review"}, Entity: "signoff", EntityID: "signoff", Label: "Research approvals",
		Title: title, Why: strings.Join(why, " · "), At: oldest,
	}
	return d, true
}

// budgetDecision opens the budget row while the newest stop, resume or top
// up is a stop by Budget.
func (s *Server) budgetDecision(ctx context.Context) (decision, bool, error) {
	var verb, actor string
	err := s.pool.QueryRow(ctx, `select verb, actor from events where verb in ('stopped', 'resumed', 'topped_up') and app = 'research' and entity is distinct from 'controls'
		order by ts desc, seq desc limit 1`).Scan(&verb, &actor)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decision{}, false, nil
		}
		return decision{}, false, err
	}
	if verb != string(events.Stopped) || actor != events.ActorBudget {
		return decision{}, false, nil
	}
	home, err := ledger.HomeNumbers(ctx, s.pool, time.Now())
	if err != nil {
		return decision{}, false, err
	}
	spent, _ := decimal.NewFromString(home.SpentToday)
	capUSD, _ := decimal.NewFromString(home.BudgetToday)
	var queued int
	_ = s.pool.QueryRow(ctx, `select count(*) from jobs where status = 'queued'`).Scan(&queued)
	perJob := s.averageJobCost(ctx)
	raise := capUSD.Mul(decimal.NewFromFloat(1.5)).Round(2)
	sp, _ := spent.Float64()
	cp, _ := capUSD.Float64()
	return decision{
		Kind: "budget", Reason: narrate.BudgetReason(sp, cp, queued, perJob*float64(queued)), Number: ledger.FormatUSD(spent),
		Action:      "Raise the daily budget to " + ledger.FormatUSD(raise),
		Consequence: "Queued jobs start again once everything is resumed under the new cap.",
		Verbs:       []string{"Raise to " + ledger.FormatUSD(raise), "Not now"}, Entity: "budget", EntityID: "budget",
		Title: "Today's budget is spent", Why: fmt.Sprintf("%s of %s · %d jobs waiting · raise it to carry on", ledger.FormatUSD(spent), ledger.FormatUSD(capUSD), queued),
	}, true, nil
}

// averageJobCost is the mean ledger cost per job over the last seven UTC
// days, the estimate the budget and resume sentences use; 0 when unknown.
func (s *Server) averageJobCost(ctx context.Context) float64 {
	var avg *float64
	_ = s.pool.QueryRow(ctx, `select (sum(cost_usd) / nullif(count(distinct job_id), 0))::float8 from cost_ledger
		where job_id is not null and day_utc > (now() at time zone 'UTC')::date - 7`).Scan(&avg)
	if avg == nil {
		return 0
	}
	return *avg
}

func subjectName(row map[string]any) string {
	if n, _ := row["name"].(string); n != "" {
		return n
	}
	if id, _ := row["identifier"].(string); id != "" {
		if len(id) > 12 {
			return id[:7]
		}
		return id
	}
	return "n/a"
}

// lastDecisionBody is the cleared queue's last decision.
type lastDecisionBody struct {
	Verb     events.Verb `json:"verb"`
	Subject  string      `json:"subject"`
	At       time.Time   `json:"at"`
	Sentence string      `json:"sentence"`
}

// nextExpectedBody is the next thing Mandate has scheduled, from the
// closed enum the empty states skill fixes.
type nextExpectedBody struct {
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	Subject  string    `json:"subject,omitempty"`
	Provider string    `json:"provider,omitempty"`
}

// needsYou serves the queue as the empty states skill's object.
func (s *Server) needsYou(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.decisions(ctx)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	rows = s.queueRows(ctx, rows)
	// Settings: the most decisions shown at once; the rest are counted
	more := 0
	if n := knobs.Int(ctx, s.pool, "queue_rows"); n > 0 && len(rows) > n {
		more, rows = len(rows)-n, rows[:n]
	}
	var running int
	_ = s.pool.QueryRow(ctx, `select count(*) from run_bundles where status = 'running'`).Scan(&running)
	writeJSON(w, http.StatusOK, map[string]any{
		"rows": rows, "more": more, "running_bundles": running, "first_run": s.firstRun(ctx),
		"last_decision": s.lastDecision(ctx), "next_expected": s.nextExpected(ctx), "lede": ledeOf(rows),
		// the operator's own jobs held by the AI services' own caps or
		// switches (13 Oct 2026), for the top bar's pill
		"service_wait": s.yourWait(ctx, s.serviceBoard(ctx, time.Now())),
	})
}

// ledeOf composes the Home lede from the open rows: the strongest Watch
// row and the paused AI services, with their shared cause when they share
// one.
func ledeOf(rows []decision) narrate.Lede {
	leader, best := "", -1.0
	var paused []string
	causes := map[string]bool{}
	for _, r := range rows {
		switch r.Kind {
		case "promote":
			if r.Score != nil && *r.Score > best {
				leader, best = r.Label, *r.Score
			}
		case "release":
			paused = append(paused, r.EntityID)
			if c, _, ok := strings.Cut(r.Why, " · "); ok {
				causes[strings.ToLower(c)] = true
			}
		}
	}
	cause := ""
	if len(causes) == 1 {
		for c := range causes {
			cause = c
		}
	}
	if best < 0 {
		best = 0
	}
	return narrate.LedeFor(len(rows), leader, best, paused, cause)
}

// firstRun is true while no model policy has been saved and nothing has
// ever run: the policy file in the worker image counts as a policy once a
// run exists, so a Mandate already researching never shows "Nothing has run
// yet."
func (s *Server) firstRun(ctx context.Context) bool {
	var saved, ran bool
	_ = s.pool.QueryRow(ctx, `select coalesce((select value is not null and value <> 'null'::jsonb from settings where key = 'model_policy'), false)`).Scan(&saved)
	_ = s.pool.QueryRow(ctx, `select exists (select 1 from runs)`).Scan(&ran)
	return !saved && !ran
}

// lastDecision is the operator's newest promoted or vetoed row, with the
// sentence narrate renders for it; nil when there is none.
func (s *Server) lastDecision(ctx context.Context) *lastDecisionBody {
	var verb, payload string
	var ts time.Time
	err := s.pool.QueryRow(ctx, `select verb, payload::text, ts from events where verb in ('promoted', 'vetoed') and app = 'research' order by ts desc limit 1`).Scan(&verb, &payload, &ts)
	if err != nil {
		return nil
	}
	var p map[string]any
	_ = json.Unmarshal([]byte(payload), &p)
	subject, _ := p["subject"].(string)
	if subject == "" {
		subject = "an asset"
	}
	return &lastDecisionBody{Verb: events.Verb(verb), Subject: subject, At: ts.UTC(), Sentence: narrate.LastDecision(events.Verb(verb), subject)}
}

// killState reads the kill switch.
func (s *Server) killState(ctx context.Context) bool {
	var on bool
	_ = s.pool.QueryRow(ctx, `select coalesce((select value = 'true'::jsonb from settings where key = 'kill_switch'), false)`).Scan(&on)
	return on
}

// nextExpected picks the earliest scheduled event: a provider's cooldown
// ending, a running bundle's expected finish, or the next feed check. While
// Mandate is stopped by the budget it is the budget reset at 00:00 UTC;
// stopped by the operator it is null (the console prints the stopped copy).
func (s *Server) nextExpected(ctx context.Context) *nextExpectedBody {
	now := time.Now().UTC()
	if s.killState(ctx) {
		if _, ok, _ := s.budgetDecision(ctx); ok {
			midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Add(24 * time.Hour)
			return &nextExpectedBody{Kind: "budget_reset", At: midnight}
		}
		return nil
	}
	var best *nextExpectedBody
	consider := func(n nextExpectedBody) {
		if !n.At.After(now) {
			return
		}
		if best == nil || n.At.Before(best.At) {
			c := n
			best = &c
		}
	}
	if rows, err := many(ctx, s.pool, `select provider, cooldown_until from provider_status
		where not available and cooldown_until > now() order by cooldown_until limit 3`); err == nil {
		for _, row := range rows {
			if until, ok := row["cooldown_until"].(time.Time); ok {
				consider(nextExpectedBody{Kind: "cooldown_end", At: until.UTC(), Provider: events.ProviderName(row["provider"].(string))})
			}
		}
	}
	if rows, err := many(ctx, s.pool, `select b.started_at, coalesce(s.name, s.identifier, 'n/a') as subject,
		(select extract(epoch from avg(d.finished_at - d.started_at))::float8 from (select started_at, finished_at from run_bundles
			where status = 'done' and finished_at is not null order by finished_at desc limit 20) d) as typical
		from run_bundles b left join subjects s on s.id = b.subject_id where b.status = 'running' order by b.started_at limit 5`); err == nil {
		for _, row := range rows {
			started, _ := row["started_at"].(time.Time)
			typical, ok := row["typical"].(float64)
			if !ok || typical <= 0 {
				continue
			}
			consider(nextExpectedBody{Kind: "bundle_finish", At: started.UTC().Add(time.Duration(typical * float64(time.Second))), Subject: row["subject"].(string)})
		}
	}
	if os.Getenv("FEEDS_ENABLED") != "false" {
		consider(nextExpectedBody{Kind: "feed_check", At: s.nextFeedAfter(ctx, now)})
	}
	return best
}

// nextFeedAfter is the next feed poll strictly after now.
func (s *Server) nextFeedAfter(ctx context.Context, now time.Time) time.Time {
	next := s.nextFeedCheck(ctx)
	for !next.After(now) {
		next = next.Add(10 * time.Minute)
	}
	return next
}

// nextFeedCheck is the earliest next poll: the newest feed run plus the
// shortest feed interval.
func (s *Server) nextFeedCheck(ctx context.Context) time.Time {
	var last *time.Time
	_ = s.pool.QueryRow(ctx, `select max(last_run) from feed_status`).Scan(&last)
	if last == nil {
		return time.Now().UTC().Add(10 * time.Minute)
	}
	return last.UTC().Add(10 * time.Minute)
}

// window resolves the digest window: ?since, else the read marker, else
// Mandate start; capped at seven days.
func (s *Server) window(r *http.Request) (since time.Time, firstVisit, away bool) {
	ctx := r.Context()
	now := time.Now().UTC()
	if v := r.URL.Query().Get("since"); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			since = t.UTC()
		}
	}
	if since.IsZero() {
		at, set := s.readMarker(ctx)
		if set {
			since = at
		} else {
			since, firstVisit = s.mandateStart(ctx), true
		}
	}
	if since.Before(now.Add(-markerCap)) {
		since, away = now.Add(-markerCap), true
	}
	return since, firstVisit, away
}

func (s *Server) loadEvents(ctx context.Context, since time.Time) ([]narrate.Event, error) {
	evs, err := events.Since(ctx, s.pool, since, digestLimit)
	if err != nil {
		return nil, err
	}
	in := make([]narrate.Event, 0, len(evs))
	for _, e := range evs {
		in = append(in, narrate.FromEvent(e))
	}
	return in, nil
}

func (s *Server) loadRows(ctx context.Context, since time.Time) ([]narrate.Row, error) {
	evs, err := s.loadEvents(ctx, since)
	if err != nil {
		return nil, err
	}
	return narrate.RenderAll(evs), nil
}

// digest serves the desk note: narrate.Digest over the collapsed rows in
// the window, with the headline counts from narrate.CountsFrom and the
// ledger's spend for the UTC day, plus Home's Runs and Verdicts tiles.
// NeedsYou is the queue's own count, so the headline and the queue agree on
// screen even when a row was opened before the window.
func (s *Server) digest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now().UTC()
	since, firstVisit, away := s.window(r)
	evs, err := s.loadEvents(ctx, since)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	decisions, err := s.decisions(ctx)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	home, err := ledger.HomeNumbers(ctx, s.pool, now)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	spent, _ := decimal.NewFromString(home.SpentToday)
	spentUSD, _ := spent.Float64()
	counts := narrate.CountsFrom(evs, spentUSD, now)
	counts.NeedsYou = len(decisions)
	next := s.nextFeedAfter(ctx, now)
	note := narrate.Digest(narrate.Collapse(narrate.RenderAll(evs)), since, counts, next, firstVisit)
	if away {
		note = narrate.Away(note, since, counts, next)
	}
	tiles, err := s.tiles(ctx, now)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	lines := note.Lines
	if lines == nil {
		lines = []narrate.Row{}
	}
	footer := note.Footer
	if footer == nil {
		footer = []narrate.FooterLink{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"since": since, "until": now, "first_visit": firstVisit, "away": away,
		"label": note.Label, "headline": note.Headline, "quiet": note.Quiet, "sentences": lines,
		"footer": footer, "mark": note.Mark, "link": note.Link, "text": note.Text(),
		"counts": counts, "tiles": tiles,
	})
}

// tiles are Home's Runs and Verdicts for the UTC day: runs is the distinct
// ledger run_id count, verdicts the scouted plus synthesised rows.
func (s *Server) tiles(ctx context.Context, now time.Time) (narrate.Tiles, error) {
	var runs int
	if err := s.pool.QueryRow(ctx, `select count(distinct run_id) from cost_ledger where day_utc = $1::date and run_id is not null`,
		ledger.Today(now)).Scan(&runs); err != nil {
		return narrate.Tiles{}, err
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	evs, err := events.Since(ctx, s.pool, day, digestLimit)
	if err != nil {
		return narrate.Tiles{}, err
	}
	in := make([]narrate.Event, 0, len(evs))
	for _, e := range evs {
		in = append(in, narrate.FromEvent(e))
	}
	return narrate.TilesFrom(in, runs), nil
}

// tape serves the collapsed rows for the Activity log: ?tab=priority keeps
// the priority verbs plus finished rows whose subject needs a decision;
// ?since bounds the window (default 24 hours); ?until ends it (the digest's
// "before" link: with until and no since the window is the 7 days before
// it); both take RFC 3339 or a UTC date; unread is against the marker.
func (s *Server) tape(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	since := time.Now().UTC().Add(-24 * time.Hour)
	until, hasUntil := parseWhen(r.URL.Query().Get("until"))
	if hasUntil {
		since = until.Add(-7 * 24 * time.Hour)
	}
	if t, ok := parseWhen(r.URL.Query().Get("since")); ok {
		since = t
	}
	rows, err := s.loadRows(ctx, since)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	if hasUntil {
		kept := rows[:0]
		for _, row := range rows {
			if row.At.Before(until) {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	marker, set := s.readMarker(ctx)
	for i := range rows {
		rows[i].Unread = !set || rows[i].At.After(marker)
	}
	rows = narrate.Collapse(rows)
	if r.URL.Query().Get("tab") == "priority" {
		var keep []narrate.Row
		for _, row := range rows {
			if narrate.Priority[row.Verb] {
				keep = append(keep, row)
			}
		}
		rows = keep
	}
	if rows == nil {
		rows = []narrate.Row{}
	}
	out := map[string]any{"since": since, "rows": rows, "enum_version": narrate.EnumVersion}
	if hasUntil {
		out["until"] = until
	}
	writeJSON(w, http.StatusOK, out)
}

// parseWhen reads a window bound: RFC 3339 (with or without fractions) or a
// bare UTC date, which means that day's midnight.
func parseWhen(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}
