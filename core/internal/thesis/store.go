// Package thesis is the core's side of the thesis engine: the queue of its
// four job kinds (fact_pack, thesis_build, predicate_check, book_review),
// the stored fact packs, theses, conditions, events and book reviews, and
// the worker's routes to them. The engine itself (the fact pack, research,
// compile, freeze, monitor and review) runs in the worker, which reaches
// data only through these routes; CoinGecko only through the core, on the
// notes' own daily ceiling.
package thesis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds of job.
const (
	FactPack       = "fact_pack"
	ThesisBuild    = "thesis_build"
	PredicateCheck = "predicate_check"
	BookReview     = "book_review"
)

// Kinds lists every job kind.
var Kinds = []string{FactPack, ThesisBuild, PredicateCheck, BookReview}

// AIKinds are the kinds that may call the AI model.
var AIKinds = map[string]bool{ThesisBuild: true, PredicateCheck: true, BookReview: true}

// ErrNotFound means there is no such row.
var ErrNotFound = errors.New("not found")

// StaleAfter is how long a claimed job runs before another claim may take it.
const StaleAfter = 30 * time.Minute

// MaxAttempts is how many claims a job gets.
const MaxAttempts = 3

// DB is the thesis engine's tables.
type DB struct{ Pool *pgxpool.Pool }

// Job is one queued job.
type Job struct {
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"`
	Mint     string          `json:"mint"`
	NoteID   *int64          `json:"note_id"`
	Subject  json.RawMessage `json:"subject"`
	Status   string          `json:"status"`
	Attempts int             `json:"attempts"`
}

const jobCols = `id, kind, mint, note_id, subject, status, attempts`

func scanJob(r pgx.Row) (Job, error) {
	var j Job
	err := r.Scan(&j.ID, &j.Kind, &j.Mint, &j.NoteID, &j.Subject, &j.Status, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

// Queue adds a job; ok is false when one of the same kind is already open
// for the coin.
func (d DB) Queue(ctx context.Context, kind, mint string, noteID *int64, subject any, notBefore time.Time) (int64, bool, error) {
	body, err := json.Marshal(subject)
	if err != nil {
		return 0, false, err
	}
	if subject == nil {
		body = []byte("{}")
	}
	var id int64
	err = d.Pool.QueryRow(ctx, `insert into mandate.thesis_job (kind, mint, note_id, subject, not_before) values ($1,$2,$3,$4,$5)
		on conflict (kind, mint) where status in ('queued', 'running') and mint <> '' do nothing returning id`,
		kind, mint, noteID, body, notBefore.UTC()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// MaxBuildsADay is how many times a coin's thesis may be tried in a UTC day.
const MaxBuildsADay = 2

// BuildStopped is the reason kept on a build stopped by the day's rule.
const BuildStopped = "Stopped: this coin was already tried today."

// Claim takes the oldest due job of the given kinds.
func (d DB) Claim(ctx context.Context, kinds []string, now time.Time) (Job, error) {
	if _, err := d.Pool.Exec(ctx, `update mandate.thesis_job set status = 'failed', finished_at = $2, error = 'No answer after three tries.'
		where status = 'running' and attempts >= $1 and claimed_at < $3`, MaxAttempts, now, now.Add(-StaleAfter)); err != nil {
		return Job{}, err
	}
	// A coin's thesis is built at most once a UTC day and tried at most
	// MaxBuildsADay times, whatever the result: a waiting build past that
	// is stopped here, with its note, before any AI call.
	day := now.UTC().Truncate(24 * time.Hour)
	if _, err := d.Pool.Exec(ctx, `with stopped as (
			update mandate.thesis_job j set status = 'failed', finished_at = $1, error = $5
			where j.kind = 'thesis_build' and (j.status = 'queued' or (j.status = 'running' and j.claimed_at < $2))
			and (exists (select 1 from mandate.thesis_job d where d.mint = j.mint and d.kind = 'thesis_build' and d.status = 'done'
					and d.finished_at >= $3 and d.id <> j.id)
				or (select coalesce(sum(a.attempts), 0) from mandate.thesis_job a where a.mint = j.mint and a.kind = 'thesis_build'
					and a.claimed_at >= $3) >= $4)
			returning j.note_id)
		update mandate.analyst_note n set status = 'failed', error = $5
		where n.status = 'writing' and n.id in (select note_id from stopped where note_id is not null)`,
		now, now.Add(-StaleAfter), day, MaxBuildsADay, BuildStopped); err != nil {
		return Job{}, err
	}
	return scanJob(d.Pool.QueryRow(ctx, `update mandate.thesis_job set status = 'running', claimed_at = $1, attempts = attempts + 1
		where id = (select id from mandate.thesis_job where kind = any($2) and not_before <= $1 and attempts < $3
			and (status = 'queued' or (status = 'running' and claimed_at < $4)) order by not_before, id limit 1 for update skip locked)
		returning `+jobCols, now, kinds, MaxAttempts, now.Add(-StaleAfter)))
}

// Job loads one job.
func (d DB) Job(ctx context.Context, id int64) (Job, error) {
	return scanJob(d.Pool.QueryRow(ctx, `select `+jobCols+` from mandate.thesis_job where id = $1`, id))
}

// Finish closes a running job as done or failed, or puts it back in the
// queue after wait (a provider that is down for a while).
func (d DB) Finish(ctx context.Context, id int64, status string, result any, errText string, wait time.Duration, now time.Time) error {
	body, _ := json.Marshal(result)
	if result == nil {
		body = nil
	}
	if status == "retry" {
		_, err := d.Pool.Exec(ctx, `update mandate.thesis_job set status = 'queued', not_before = $2, error = $3, result = $4
			where id = $1 and status = 'running'`, id, now.Add(wait), errText, body)
		return err
	}
	tag, err := d.Pool.Exec(ctx, `update mandate.thesis_job set status = $2, finished_at = $3, result = $4, error = $5
		where id = $1 and status = 'running'`, id, status, now, body, errText)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}

// Pack is a coin's newest fact pack.
type Pack struct {
	Mint    string           `json:"mint"`
	CoinID  string           `json:"coin_id"`
	Pack    json.RawMessage  `json:"pack"`
	BuiltAt time.Time        `json:"built_at"`
	FactIDs map[string]int64 `json:"fact_ids"`
}

// SavePack stores a coin's newest pack and appends its build run.
func (d DB) SavePack(ctx context.Context, mint, coinID string, jobID *int64, pack json.RawMessage, factHash, triggerHash string,
	buildSeconds *float64, coverage, failures json.RawMessage, changed bool, diff json.RawMessage, factIDs map[string]int64) error {
	ids, _ := json.Marshal(factIDs)
	if len(coverage) == 0 {
		coverage = json.RawMessage("{}")
	}
	if len(failures) == 0 {
		failures = json.RawMessage("[]")
	}
	if len(diff) == 0 {
		diff = json.RawMessage("{}")
	}
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into mandate.subject_facts (mint, coin_id, fact_pack, fact_hash, trigger_hash, built_at, build_seconds,
				coverage, failures, fact_ids) values ($1,$2,$3,$4,$5,now(),$6,$7,$8,$9)
			on conflict (mint) do update set coin_id = excluded.coin_id, fact_pack = excluded.fact_pack, fact_hash = excluded.fact_hash,
				trigger_hash = excluded.trigger_hash, built_at = now(), build_seconds = excluded.build_seconds,
				coverage = excluded.coverage, failures = excluded.failures, fact_ids = excluded.fact_ids`,
			mint, coinID, pack, factHash, triggerHash, buildSeconds, coverage, failures, ids); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into mandate.fact_pack_runs (mint, job_id, fact_hash, trigger_hash, changed, diff) values ($1,$2,$3,$4,$5,$6)`,
			mint, jobID, factHash, triggerHash, changed, diff)
		return err
	})
}

// StoredPack is a coin's pack built within maxAge, or ErrNotFound.
func (d DB) StoredPack(ctx context.Context, mint string, maxAge time.Duration) (Pack, error) {
	var p Pack
	var ids []byte
	err := d.Pool.QueryRow(ctx, `select mint, coin_id, fact_pack, built_at, fact_ids from mandate.subject_facts
		where mint = $1 and built_at > now() - $2::interval`, mint, maxAge.String()).Scan(&p.Mint, &p.CoinID, &p.Pack, &p.BuiltAt, &ids)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if err == nil {
		_ = json.Unmarshal(ids, &p.FactIDs)
	}
	return p, err
}

// Thesis is one stored thesis with its conditions.
type Thesis struct {
	ID              int64           `json:"id"`
	Mint            string          `json:"mint"`
	NoteID          *int64          `json:"note_id"`
	Version         int             `json:"version"`
	Status          string          `json:"status"`
	Stance          string          `json:"stance"`
	Conviction      *int            `json:"conviction"`
	HorizonMonths   *int            `json:"horizon_months"`
	Headline        string          `json:"headline"`
	Body            string          `json:"body"`
	EntryContext    string          `json:"entry_context"`
	CaseFor         string          `json:"case_for"`
	CaseAgainst     string          `json:"case_against"`
	Call            json.RawMessage `json:"call"`
	Confidence      string          `json:"confidence"`
	Valuation       json.RawMessage `json:"valuation"`
	Models          json.RawMessage `json:"models"`
	FactHash        string          `json:"fact_hash"`
	TriggerHash     string          `json:"trigger_hash"`
	CreatedAt       time.Time       `json:"created_at"`
	SupersededAt    *time.Time      `json:"superseded_at"`
	SupersedeReason string          `json:"supersede_reason"`
	Predicates      []Predicate     `json:"predicates"`
	Breaks          []Event         `json:"breaks,omitempty"`
	Trips           int             `json:"trips"`
}

// Predicate is one condition of a thesis.
type Predicate struct {
	ID            int64           `json:"id"`
	PredicateID   string          `json:"predicate_id"`
	Kind          string          `json:"kind"`
	Claim         string          `json:"claim"`
	Spec          json.RawMessage `json:"spec"`
	Severity      string          `json:"severity"`
	State         string          `json:"state"`
	TripCount     int             `json:"trip_count"`
	LastValue     *float64        `json:"last_value"`
	LastCheckedAt *time.Time      `json:"last_checked_at"`
	BreachedAt    *time.Time      `json:"breached_at"`
	ConditionID   *int64          `json:"condition_id"`
	FirstTripAt   *time.Time      `json:"first_trip_at"`
	TripAt        json.RawMessage `json:"trip_at"`
}

// Event is one entry of a thesis's audit trail.
type Event struct {
	ID          int64           `json:"id"`
	PredicateID *string         `json:"predicate_id"`
	Kind        string          `json:"kind"`
	Detail      json.RawMessage `json:"detail"`
	CreatedAt   time.Time       `json:"created_at"`
}

const thesisCols = `id, mint, note_id, version, status, stance, conviction, horizon_months, headline, body, entry_context, case_for,
	case_against, coalesce(call, 'null'), confidence, coalesce(valuation, 'null'), models, fact_hash, trigger_hash, created_at, superseded_at, supersede_reason`

func scanThesis(r pgx.Row) (Thesis, error) {
	var t Thesis
	err := r.Scan(&t.ID, &t.Mint, &t.NoteID, &t.Version, &t.Status, &t.Stance, &t.Conviction, &t.HorizonMonths, &t.Headline, &t.Body,
		&t.EntryContext, &t.CaseFor, &t.CaseAgainst, &t.Call, &t.Confidence, &t.Valuation, &t.Models, &t.FactHash, &t.TriggerHash,
		&t.CreatedAt, &t.SupersededAt, &t.SupersedeReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// NewThesis is a frozen thesis as the worker posts it.
type NewThesis struct {
	Mint            string            `json:"mint"`
	NoteID          *int64            `json:"note_id"`
	Status          string            `json:"status"`
	Stance          string            `json:"stance"`
	Conviction      *int              `json:"conviction"`
	HorizonMonths   *int              `json:"horizon_months"`
	Headline        string            `json:"headline"`
	Body            string            `json:"body"`
	EntryContext    string            `json:"entry_context"`
	CaseFor         string            `json:"case_for"`
	CaseAgainst     string            `json:"case_against"`
	Call            json.RawMessage   `json:"call"`
	Confidence      string            `json:"confidence"`
	Valuation       json.RawMessage   `json:"valuation"`
	ResearchBrief   string            `json:"research_brief"`
	Sources         json.RawMessage   `json:"sources"`
	Models          json.RawMessage   `json:"models"`
	FactHash        string            `json:"fact_hash"`
	TriggerHash     string            `json:"trigger_hash"`
	SupersedeReason string            `json:"supersede_reason"`
	Predicates      []json.RawMessage `json:"predicates"`
	Event           json.RawMessage   `json:"event"`
}

func orJSON(b json.RawMessage, def string) json.RawMessage {
	if len(b) == 0 || string(b) == "null" {
		return json.RawMessage(def)
	}
	return b
}

// SaveThesis stores a new version for a coin, superseding the active one,
// with its conditions and its "created" event. It returns the id and version.
func (d DB) SaveThesis(ctx context.Context, t NewThesis) (int64, int, error) {
	if t.Status == "" {
		t.Status = "active"
	}
	var id int64
	var version int
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if t.Status == "active" {
			reason := t.SupersedeReason
			if reason == "" {
				reason = "superseded by a newer version"
			}
			if _, err := tx.Exec(ctx, `update mandate.thesis set status = 'superseded', superseded_at = now(), supersede_reason = $2
				where mint = $1 and status = 'active'`, t.Mint, reason); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `insert into mandate.thesis (mint, note_id, version, status, stance, conviction, horizon_months, headline,
				body, entry_context, case_for, case_against, call, confidence, valuation, research_brief, sources, models, fact_hash, trigger_hash)
			values ($1,$2,(select coalesce(max(version), 0) + 1 from mandate.thesis where mint = $1),$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
			returning id, version`,
			t.Mint, t.NoteID, t.Status, t.Stance, t.Conviction, t.HorizonMonths, t.Headline, t.Body, t.EntryContext, t.CaseFor, t.CaseAgainst,
			orJSON(t.Call, "null"), t.Confidence, orJSON(t.Valuation, "null"), t.ResearchBrief, orJSON(t.Sources, "[]"), orJSON(t.Models, "{}"),
			t.FactHash, t.TriggerHash).Scan(&id, &version); err != nil {
			return err
		}
		for _, raw := range t.Predicates {
			var p struct {
				ID       string `json:"id"`
				Kind     string `json:"kind"`
				Claim    string `json:"claim"`
				Severity string `json:"severity"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into mandate.thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity)
				values ($1,$2,$3,$4,$5,$6)`, id, p.ID, p.Kind, p.Claim, raw, p.Severity); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `insert into mandate.thesis_event (thesis_id, kind, detail) values ($1, 'created', $2)`, id, orJSON(t.Event, "{}"))
		return err
	})
	return id, version, err
}

// LinkConditions ties a thesis's hard conditions to its note's conditions.
func (d DB) LinkConditions(ctx context.Context, thesisID int64, byPredicate map[string]int64) error {
	for pid, cid := range byPredicate {
		if _, err := d.Pool.Exec(ctx, `update mandate.thesis_predicate set condition_id = $3 where thesis_id = $1 and predicate_id = $2`,
			thesisID, pid, cid); err != nil {
			return err
		}
	}
	return nil
}

// Predicates loads a thesis's conditions.
func (d DB) Predicates(ctx context.Context, thesisID int64) ([]Predicate, error) {
	rows, err := d.Pool.Query(ctx, `select id, predicate_id, kind, claim, spec, severity, state, trip_count, last_value::float8,
		last_checked_at, breached_at, condition_id, first_trip_at, trip_at from mandate.thesis_predicate where thesis_id = $1 order by id`, thesisID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Predicate, error) {
		var p Predicate
		err := r.Scan(&p.ID, &p.PredicateID, &p.Kind, &p.Claim, &p.Spec, &p.Severity, &p.State, &p.TripCount, &p.LastValue,
			&p.LastCheckedAt, &p.BreachedAt, &p.ConditionID, &p.FirstTripAt, &p.TripAt)
		return p, err
	})
}

// Versions lists a coin's theses, newest first, with their conditions and
// the breaches each one recorded.
func (d DB) Versions(ctx context.Context, mint string) ([]Thesis, error) {
	rows, err := d.Pool.Query(ctx, `select `+thesisCols+` from mandate.thesis where mint = $1 order by version desc limit 10`, mint)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Thesis, error) { return scanThesis(r) })
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Predicates, err = d.Predicates(ctx, out[i].ID); err != nil {
			return nil, err
		}
		for _, p := range out[i].Predicates {
			out[i].Trips += p.TripCount
		}
		evs, err := d.Pool.Query(ctx, `select id, predicate_id, kind, detail, created_at from mandate.thesis_event
			where thesis_id = $1 and kind = 'breach' order by created_at desc limit 20`, out[i].ID)
		if err != nil {
			return nil, err
		}
		if out[i].Breaks, err = pgx.CollectRows(evs, func(r pgx.CollectableRow) (Event, error) {
			var e Event
			err := r.Scan(&e.ID, &e.PredicateID, &e.Kind, &e.Detail, &e.CreatedAt)
			return e, err
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Active lists the active theses (optionally of one coin), with their
// conditions.
func (d DB) Active(ctx context.Context, mint string) ([]Thesis, error) {
	rows, err := d.Pool.Query(ctx, `select `+thesisCols+` from mandate.thesis where status = 'active' and ($1 = '' or mint = $1) order by mint`, mint)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Thesis, error) { return scanThesis(r) })
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Predicates, err = d.Predicates(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Check is one condition's result of a predicate check, as the worker posts it.
type Check struct {
	PredicateID string          `json:"predicate_id"`
	State       string          `json:"state"`
	TripCount   int             `json:"trip_count"`
	Value       *float64        `json:"value"`
	Why         string          `json:"why"`
	Breach      json.RawMessage `json:"breach"`
	Trace       json.RawMessage `json:"trace"`
	FirstTripAt *time.Time      `json:"first_trip_at"`
	TripAt      json.RawMessage `json:"trip_at"`
}

// RecordChecks stores a pass over one thesis: each condition's state, the
// breach events, and the thesis broken when a fatal condition breached.
// It returns the note conditions to read again with their new states.
func (d DB) RecordChecks(ctx context.Context, thesisID int64, checks []Check, at time.Time) (map[int64]Check, error) {
	out := map[int64]Check{}
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		for _, c := range checks {
			var cid *int64
			var severity string
			if err := tx.QueryRow(ctx, `update mandate.thesis_predicate set state = $3, trip_count = $4, last_value = coalesce($5, last_value),
					last_checked_at = $6, breached_at = case when $3 = 'breached' and breached_at is null then $6 else breached_at end,
					first_trip_at = $7, trip_at = $8
				where thesis_id = $1 and predicate_id = $2 returning condition_id, severity`,
				thesisID, c.PredicateID, c.State, c.TripCount, c.Value, at, c.FirstTripAt, orJSON(c.TripAt, "[]")).Scan(&cid, &severity); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				return err
			}
			if len(c.Trace) > 0 && string(c.Trace) != "null" {
				if _, err := tx.Exec(ctx, `insert into mandate.thesis_event (thesis_id, predicate_id, kind, detail, created_at) values ($1,$2,'check',$3,$4)`,
					thesisID, c.PredicateID, c.Trace, at); err != nil {
					return err
				}
			}
			if len(c.Breach) > 0 && string(c.Breach) != "null" {
				if _, err := tx.Exec(ctx, `insert into mandate.thesis_event (thesis_id, predicate_id, kind, detail, created_at) values ($1,$2,'breach',$3,$4)`,
					thesisID, c.PredicateID, c.Breach, at); err != nil {
					return err
				}
				if severity == "fatal" {
					if _, err := tx.Exec(ctx, `update mandate.thesis set status = 'broken', superseded_at = $2,
						supersede_reason = 'a fatal condition breached' where id = $1 and status = 'active'`, thesisID, at); err != nil {
						return err
					}
				}
			}
			if cid != nil {
				out[*cid] = c
			}
		}
		return nil
	})
	return out, err
}

// SaveReview stores a book review.
func (d DB) SaveReview(ctx context.Context, jobID *int64, review json.RawMessage) (int64, error) {
	var id int64
	err := d.Pool.QueryRow(ctx, `insert into mandate.book_review (job_id, review) values ($1,$2) returning id`, jobID, review).Scan(&id)
	return id, err
}

// LatestReview is the newest book review, or ErrNotFound.
func (d DB) LatestReview(ctx context.Context) (json.RawMessage, time.Time, error) {
	var r json.RawMessage
	var at time.Time
	err := d.Pool.QueryRow(ctx, `select review, created_at from mandate.book_review order by id desc limit 1`).Scan(&r, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, at, ErrNotFound
	}
	return r, at, err
}

// CheckedToday lists the coins whose active thesis had a predicate check
// queued or run since day began.
func (d DB) CheckedToday(ctx context.Context, day time.Time) (map[string]bool, error) {
	rows, err := d.Pool.Query(ctx, `select distinct mint from mandate.thesis_job where kind = 'predicate_check' and created_at >= $1`, day)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return nil, err
		}
		out[m] = true
	}
	return out, rows.Err()
}
