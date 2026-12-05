package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/reading"
)

// SaveAnswer stores a CoinGecko answer under its hash (cg.Sink). Answers are
// public market data shared by every team; the facts read from them are each
// team's own.
func (s *Store) SaveAnswer(ctx context.Context, a cg.Answer) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded)
		values ($1, 'coingecko', $2, $3, $4, $5, $6, '', $7, $8) on conflict (hash) do nothing`,
		a.Hash, a.URL, a.Endpoint, a.Status, a.FetchedAt, len(a.Body), a.Body, a.Recorded)
	return err
}

// SaveRaw stores a non-CoinGecko answer (a Solana RPC reply) the same way.
func (s *Store) SaveRaw(ctx context.Context, source, url, endpoint, hash string, body []byte, at time.Time, recorded bool) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded)
		values ($1, $2, $3, $4, 200, $5, $6, '', $7, $8) on conflict (hash) do nothing`,
		hash, source, url, endpoint, at, len(body), body, recorded)
	return err
}

// Scope says which team, check, run or review a fact belongs to.
type Scope struct {
	TeamID  int64
	CheckID int64
	RunID   int64
	// CheckupID marks a fact made for a public check-up (no team). Team
	// queries never read such a fact and a check-up reads only its own.
	CheckupID string
}

func nz(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func display(v *float64, text *string, unit string) string {
	if v != nil {
		if unit == "usd" {
			// a fact is the number as read: a price under a dollar keeps four significant figures
			return reading.Price(*v)
		}
		return reading.Display(*v, unit)
	}
	if text != nil {
		return *text
	}
	return ""
}

// AddDraft stores a fact read from an answer and returns its id.
func (s *Store) AddDraft(ctx context.Context, sc Scope, d cg.Draft) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.fact (team_id, name, label, subject, subject_label, value, text_value, unit, as_of,
		response_hash, json_path, display, source, check_id, run_id, checkup_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'coingecko',$13,$14,$15) returning id`,
		nz(sc.TeamID), d.Name, d.Label, d.Subject, d.SubjectLabel, d.Value, d.Text, d.Unit, d.AsOf,
		d.ResponseHash, d.JSONPath, display(d.Value, d.Text, d.Unit), nz(sc.CheckID), nz(sc.RunID), nzs(sc.CheckupID)).Scan(&id)
	return id, err
}

// ChainFact is a value read from Solana.
type ChainFact struct {
	Name, Label, Subject, SubjectLabel, Unit string
	Value                                    *float64
	Text                                     *string
	Slot                                     uint64
	At                                       time.Time
	ResponseHash, JSONPath                   string
}

// AddChain stores a fact read from Solana.
func (s *Store) AddChain(ctx context.Context, sc Scope, f ChainFact) (int64, error) {
	var id int64
	var hash any
	if f.ResponseHash != "" {
		hash = f.ResponseHash
	}
	err := s.Pool.QueryRow(ctx, `insert into mandate.fact (team_id, name, label, subject, subject_label, value, text_value, unit, as_of,
		response_hash, json_path, display, source, slot, check_id, run_id, checkup_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'solana_rpc',$13,$14,$15,$16) returning id`,
		nz(sc.TeamID), f.Name, f.Label, f.Subject, f.SubjectLabel, f.Value, f.Text, f.Unit, f.At, hash, nzs(f.JSONPath),
		display(f.Value, f.Text, f.Unit), int64(f.Slot), nz(sc.CheckID), nz(sc.RunID), nzs(sc.CheckupID)).Scan(&id)
	return id, err
}

func nzs(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Derived is a worked-out fact: a value computed from parent facts.
type Derived struct {
	Name, Label, Subject, SubjectLabel, Unit string
	Value                                    *float64
	Text                                     *string
	Formula, Worked                          string
	Parents                                  []int64
	Source                                   string // derived (default) or declared
	At                                       time.Time
}

// AddDerived stores a worked-out or declared fact.
func (s *Store) AddDerived(ctx context.Context, sc Scope, d Derived) (int64, error) {
	src := d.Source
	if src == "" {
		src = "derived"
	}
	if d.At.IsZero() {
		d.At = time.Now().UTC()
	}
	if d.Parents == nil {
		d.Parents = []int64{}
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.fact (team_id, name, label, subject, subject_label, value, text_value, unit, as_of,
		derived_from, formula, worked, display, source, check_id, run_id, checkup_id)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) returning id`,
		nz(sc.TeamID), d.Name, d.Label, d.Subject, d.SubjectLabel, d.Value, d.Text, d.Unit, d.At, d.Parents,
		nzs(d.Formula), nzs(d.Worked), display(d.Value, d.Text, d.Unit), src, nz(sc.CheckID), nz(sc.RunID), nzs(sc.CheckupID)).Scan(&id)
	return id, err
}

// Fact is a stored fact as the API returns it (docs/API.md Fact).
type Fact struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Label        string     `json:"label"`
	Subject      string     `json:"subject"`
	SubjectLabel string     `json:"subject_label"`
	Value        *float64   `json:"value"`
	TextValue    *string    `json:"text_value"`
	Unit         string     `json:"unit"`
	Display      string     `json:"display"`
	AsOf         time.Time  `json:"as_of"`
	Source       string     `json:"source"`
	Endpoint     *string    `json:"endpoint"`
	URL          *string    `json:"url"`
	FetchedAt    *time.Time `json:"fetched_at"`
	ResponseHash *string    `json:"response_hash"`
	JSONPath     *string    `json:"json_path"`
	Formula      *string    `json:"formula"`
	Worked       *string    `json:"worked"`
	Parents      []Fact     `json:"parents"`
	Recorded     bool       `json:"recorded"`
	Slot         *int64     `json:"slot"`
	parentIDs    []int64
}

// ErrNotFound is a row that does not exist or belongs to another team.
var ErrNotFound = errors.New("not found")

const factCols = `f.id, f.name, f.label, f.subject, f.subject_label, f.value::float8, f.text_value, f.unit, f.display, f.as_of, f.source,
	r.endpoint, r.url, r.fetched_at, f.response_hash, f.json_path, f.formula, f.worked, coalesce(r.recorded, false), f.slot, coalesce(f.derived_from, '{}')`

func scanFact(row pgx.Row) (Fact, error) {
	var f Fact
	err := row.Scan(&f.ID, &f.Name, &f.Label, &f.Subject, &f.SubjectLabel, &f.Value, &f.TextValue, &f.Unit, &f.Display, &f.AsOf, &f.Source,
		&f.Endpoint, &f.URL, &f.FetchedAt, &f.ResponseHash, &f.JSONPath, &f.Formula, &f.Worked, &f.Recorded, &f.Slot, &f.parentIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrNotFound
	}
	f.Parents = []Fact{}
	return f, err
}

// GetFact returns one of the team's facts with its parents, one level deep.
func (s *Store) GetFact(ctx context.Context, teamID, id int64) (Fact, error) {
	f, err := scanFact(s.Pool.QueryRow(ctx, `select `+factCols+` from mandate.fact f left join mandate.response r on r.hash = f.response_hash
		where f.id = $1 and (f.team_id = $2 or (f.team_id is null and f.checkup_id is null))`, id, teamID))
	if err != nil {
		return f, err
	}
	for _, pid := range f.parentIDs {
		p, err := scanFact(s.Pool.QueryRow(ctx, `select `+factCols+` from mandate.fact f left join mandate.response r on r.hash = f.response_hash
			where f.id = $1 and (f.team_id = $2 or (f.team_id is null and f.checkup_id is null))`, pid, teamID))
		if err == nil {
			f.Parents = append(f.Parents, p)
		}
	}
	return f, nil
}

// FactRef is the short form of a fact used inside other answers.
type FactRef struct {
	ID        int64    `json:"id"`
	Value     *float64 `json:"value"`
	TextValue *string  `json:"text_value"`
	Unit      string   `json:"unit"`
	Display   string   `json:"display"`
	Label     string   `json:"label"`
}

// FactRefs returns the team's facts for ids, keyed by id.
func (s *Store) FactRefs(ctx context.Context, teamID int64, ids []int64) (map[int64]FactRef, error) {
	out := map[int64]FactRef{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `select id, value::float8, text_value, unit, display, label from mandate.fact
		where id = any($1) and (team_id = $2 or (team_id is null and checkup_id is null))`, ids, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r FactRef
		if err := rows.Scan(&r.ID, &r.Value, &r.TextValue, &r.Unit, &r.Display, &r.Label); err != nil {
			return nil, err
		}
		out[r.ID] = r
	}
	return out, rows.Err()
}

// StoredResponse is a saved answer (docs/API.md StoredResponse).
type StoredResponse struct {
	Hash      string          `json:"hash"`
	Source    string          `json:"source"`
	URL       string          `json:"url"`
	Endpoint  string          `json:"endpoint"`
	Status    int             `json:"status"`
	FetchedAt time.Time       `json:"fetched_at"`
	Bytes     int             `json:"bytes"`
	Recorded  bool            `json:"recorded"`
	Body      json.RawMessage `json:"body"`
	// Pruned: the answer's body was removed after RetentionDays; the
	// address, time and size stay (Note says so in a sentence).
	Pruned bool   `json:"pruned"`
	Note   string `json:"note,omitempty"`
}

// GetResponse returns a saved answer, but only one that backs a fact of the
// team (or a public market answer), so a team cannot read another team's
// chain replies by hash.
func (s *Store) GetResponse(ctx context.Context, teamID int64, hash string) (StoredResponse, error) {
	var r StoredResponse
	var body []byte
	err := s.Pool.QueryRow(ctx, `select hash, source, url, endpoint, status, fetched_at, bytes, recorded, body
		from mandate.response r where hash = $1 and ((source = 'coingecko'
			and not exists (select 1 from mandate.fact f where f.response_hash = r.hash and f.checkup_id is not null))
		or exists (select 1 from mandate.fact f where f.response_hash = r.hash and f.team_id = $2))`, hash, teamID).
		Scan(&r.Hash, &r.Source, &r.URL, &r.Endpoint, &r.Status, &r.FetchedAt, &r.Bytes, &r.Recorded, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if body == nil {
		r.Pruned, r.Body = true, json.RawMessage("null")
		r.Note = fmt.Sprintf("The saved answer was removed after %d days; its address, time and size are kept.", RetentionDays)
		return r, nil
	}
	if json.Valid(body) {
		r.Body = body
	} else {
		b, _ := json.Marshal(string(body))
		r.Body = b
	}
	return r, err
}

// AnswerByURL is the latest stored CoinGecko answer for url (a past day's
// prices never change, so one stored answer serves every later ask).
func (s *Store) AnswerByURL(ctx context.Context, url string) (cg.Answer, bool, error) {
	a := cg.Answer{URL: url}
	err := s.Pool.QueryRow(ctx, `select hash, endpoint, status, fetched_at, body, recorded from mandate.response
		where source = 'coingecko' and url = $1 and status = 200 and body is not null order by fetched_at desc limit 1`, url).
		Scan(&a.Hash, &a.Endpoint, &a.Status, &a.FetchedAt, &a.Body, &a.Recorded)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	return a, true, nil
}
