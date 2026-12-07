package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SnapshotView is the latest vault snapshot with its holdings.
type SnapshotView struct {
	ID          int64
	TakenAt     time.Time
	Slot        int64
	Status      string
	TotalUSD    *float64
	TotalFactID *int64
	TotalNote   *string
	Holdings    []HoldingView
}

// HoldingView is one stored holding.
type HoldingView struct {
	Mint, Symbol, Name string
	Amount             float64
	Decimals           int
	Stable             bool
	AmountFact         *int64
	PriceAFact         *int64
	PriceBFact         *int64
	ValueFact          *int64
	PriceUSD, ValueUSD *float64
	Share, GapPct      *float64
	Flag               string
	FlagSentence       *string
	Safety             json.RawMessage
}

// LatestSnapshot returns the team's newest vault snapshot.
func (s *Store) LatestSnapshot(ctx context.Context, teamID int64) (SnapshotView, error) {
	var v SnapshotView
	err := s.Pool.QueryRow(ctx, `select id, taken_at, slot, status, total_usd::float8, total_fact_id, total_note from mandate.vault_snapshot
		where team_id = $1 order by taken_at desc, id desc limit 1`, teamID).Scan(&v.ID, &v.TakenAt, &v.Slot, &v.Status, &v.TotalUSD, &v.TotalFactID, &v.TotalNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	rows, err := s.Pool.Query(ctx, `select mint, symbol, name, amount::float8, decimals, stable, amount_fact_id, price_a_fact_id, price_b_fact_id, value_fact_id,
		price_usd::float8, value_usd::float8, share::float8, gap_pct::float8, flag, flag_sentence, safety
		from mandate.holding where vault_snapshot_id = $1 and team_id = $2 order by value_usd desc nulls last, symbol`, v.ID, teamID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	v.Holdings = []HoldingView{}
	for rows.Next() {
		var h HoldingView
		if err := rows.Scan(&h.Mint, &h.Symbol, &h.Name, &h.Amount, &h.Decimals, &h.Stable, &h.AmountFact, &h.PriceAFact, &h.PriceBFact, &h.ValueFact,
			&h.PriceUSD, &h.ValueUSD, &h.Share, &h.GapPct, &h.Flag, &h.FlagSentence, &h.Safety); err != nil {
			return v, err
		}
		v.Holdings = append(v.Holdings, h)
	}
	return v, rows.Err()
}

// CheckRow is one check in the list.
type CheckRow struct {
	ID         int64      `json:"id"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Error      *string    `json:"error"`
	Readings   int        `json:"readings"`
}

// Checks lists a team's checks, newest first.
func (s *Store) Checks(ctx context.Context, teamID int64, limit int) ([]CheckRow, error) {
	rows, err := s.Pool.Query(ctx, `select c.id, c.trigger, c.status, c.started_at, c.finished_at, c.error,
		(select count(*) from mandate.reading r where r.check_id = c.id)
		from mandate."check" c where c.team_id = $1 order by c.started_at desc, c.id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CheckRow{}
	for rows.Next() {
		var c CheckRow
		if err := rows.Scan(&c.ID, &c.Trigger, &c.Status, &c.StartedAt, &c.FinishedAt, &c.Error, &c.Readings); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ReadingRow is one stored reading.
type ReadingRow struct {
	ID       int64     `json:"-"`
	CheckID  int64     `json:"check_id"`
	LineID   int64     `json:"-"`
	At       time.Time `json:"at"`
	Value    *float64  `json:"value"`
	Unit     string    `json:"-"`
	State    string    `json:"state"`
	Counted  bool      `json:"counted"`
	Reason   *string   `json:"-"`
	Sentence string    `json:"sentence"`
	FactIDs  []int64   `json:"fact_ids"`
}

const readingCols = `id, check_id, policy_line_id, at, value::float8, unit, state, counted, reason, sentence, fact_ids`

func scanReadings(rows pgx.Rows) ([]ReadingRow, error) {
	defer rows.Close()
	out := []ReadingRow{}
	for rows.Next() {
		var r ReadingRow
		if err := rows.Scan(&r.ID, &r.CheckID, &r.LineID, &r.At, &r.Value, &r.Unit, &r.State, &r.Counted, &r.Reason, &r.Sentence, &r.FactIDs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestReadings returns the newest reading of each line of a policy.
func (s *Store) LatestReadings(ctx context.Context, teamID, policyID int64) (map[int64]ReadingRow, error) {
	rows, err := s.Pool.Query(ctx, `select distinct on (r.policy_line_id) `+prefix("r.", readingCols)+`
		from mandate.reading r join mandate.policy_line l on l.id = r.policy_line_id
		where r.team_id = $1 and l.policy_id = $2 order by r.policy_line_id, r.at desc, r.id desc`, teamID, policyID)
	if err != nil {
		return nil, err
	}
	rs, err := scanReadings(rows)
	out := map[int64]ReadingRow{}
	for _, r := range rs {
		out[r.LineID] = r
	}
	return out, err
}

// LineReadings returns a line's readings, newest first.
func (s *Store) LineReadings(ctx context.Context, teamID, lineID int64, limit int) ([]ReadingRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+readingCols+` from mandate.reading where team_id = $1 and policy_line_id = $2
		order by at desc, id desc limit $3`, teamID, lineID, limit)
	if err != nil {
		return nil, err
	}
	return scanReadings(rows)
}

// LineEventRow is one line event.
type LineEventRow struct {
	Kind   string          `json:"kind"`
	At     time.Time       `json:"at"`
	Detail json.RawMessage `json:"detail"`
}

// LineEvents returns a line's events, newest first.
func (s *Store) LineEvents(ctx context.Context, teamID, lineID int64, limit int) ([]LineEventRow, error) {
	rows, err := s.Pool.Query(ctx, `select kind, at, detail from mandate.line_event where team_id = $1 and policy_line_id = $2
		order by at desc, id desc limit $3`, teamID, lineID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LineEventRow{}
	for rows.Next() {
		var e LineEventRow
		if err := rows.Scan(&e.Kind, &e.At, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// OpenBreachRow is a clause's open breach.
type OpenBreachRow struct {
	BreachID   int64  `json:"breach_id"`
	RunID      *int64 `json:"run_id"`
	ProposalID *int64 `json:"suggestion_id"` // the newest suggestion (or older proposal) for it
	Station    string `json:"station"`
}

// OpenBreaches returns the open breach of each line that has one.
func (s *Store) OpenBreaches(ctx context.Context, teamID int64) (map[int64]OpenBreachRow, error) {
	rows, err := s.Pool.Query(ctx, `select b.policy_line_id, b.id, b.station,
		(select max(r.id) from mandate.run r where r.breach_id = b.id),
		(select max(p.id) from mandate.proposal p where p.breach_id = b.id)
		from mandate.breach b where b.team_id = $1 and b.closed_at is null`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]OpenBreachRow{}
	for rows.Next() {
		var line int64
		var b OpenBreachRow
		if err := rows.Scan(&line, &b.BreachID, &b.Station, &b.RunID, &b.ProposalID); err != nil {
			return nil, err
		}
		out[line] = b
	}
	return out, rows.Err()
}

// LastCheck is the team's newest finished or running check.
func (s *Store) LastCheck(ctx context.Context, teamID int64) (*CheckRow, error) {
	cs, err := s.Checks(ctx, teamID, 1)
	if err != nil || len(cs) == 0 {
		return nil, err
	}
	return &cs[0], nil
}

// EventRow is one activity event.
type EventRow struct {
	ID       int64     `json:"id"`
	Kind     string    `json:"kind"`
	Ref      string    `json:"ref"`
	Sentence string    `json:"sentence"`
	At       time.Time `json:"at"`
}

// Events returns a team's events after id (oldest first) or, with
// after < 0, the newest limit events (newest first).
func (s *Store) Events(ctx context.Context, teamID, after int64, limit int) ([]EventRow, error) {
	q := `select id, kind, ref, sentence, at from mandate.event where team_id = $1 and id > $2 order by id limit $3`
	if after < 0 {
		// The newest first by when each thing happened, so events written
		// with their own time (a check written late) sort by that time.
		q = `select id, kind, ref, sentence, at from mandate.event where team_id = $1 and $2 < 0 order by at desc, id desc limit $3`
	}
	rows, err := s.Pool.Query(ctx, q, teamID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventRow{}
	for rows.Next() {
		var e EventRow
		if err := rows.Scan(&e.ID, &e.Kind, &e.Ref, &e.Sentence, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LastEventID is a team's newest event id.
func (s *Store) LastEventID(ctx context.Context, teamID int64) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `select coalesce(max(id), 0) from mandate.event where team_id = $1`, teamID).Scan(&id)
	return id, err
}

func prefix(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// SnapshotPoint is one past vault snapshot, as the Treasury's history strip
// draws it: when, the priced total, and each holding's share.
type SnapshotPoint struct {
	ID       int64           `json:"id"`
	At       time.Time       `json:"at"`
	Status   string          `json:"status"`
	TotalUSD *float64        `json:"total_usd"`
	Holdings []SnapshotShare `json:"holdings"`
}

// SnapshotShare is one holding in a past snapshot. A holding with no price
// has a nil share and value: it is left out, never counted as zero.
type SnapshotShare struct {
	Symbol   string   `json:"symbol"`
	Stable   bool     `json:"stable"`
	Share    *float64 `json:"share"`
	ValueUSD *float64 `json:"value_usd"`
}

// Snapshots returns the team's vault snapshots taken since a time, oldest
// first, at most limit of them.
func (s *Store) Snapshots(ctx context.Context, teamID int64, since time.Time, limit int) ([]SnapshotPoint, error) {
	rows, err := s.Pool.Query(ctx, `select id, taken_at, status, total_usd::float8 from (
		select id, taken_at, status, total_usd from mandate.vault_snapshot where team_id = $1 and taken_at >= $2
		order by taken_at desc, id desc limit $3) x order by taken_at, id`, teamID, since, limit)
	if err != nil {
		return nil, err
	}
	out := []SnapshotPoint{}
	idx := map[int64]int{}
	for rows.Next() {
		var p SnapshotPoint
		if err := rows.Scan(&p.ID, &p.At, &p.Status, &p.TotalUSD); err != nil {
			rows.Close()
			return nil, err
		}
		p.Holdings = []SnapshotShare{}
		idx[p.ID] = len(out)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]int64, 0, len(out))
	for _, p := range out {
		ids = append(ids, p.ID)
	}
	hr, err := s.Pool.Query(ctx, `select vault_snapshot_id, symbol, stable, share::float8, value_usd::float8 from mandate.holding
		where team_id = $1 and vault_snapshot_id = any($2) order by vault_snapshot_id, value_usd desc nulls last, symbol`, teamID, ids)
	if err != nil {
		return nil, err
	}
	defer hr.Close()
	for hr.Next() {
		var sid int64
		var h SnapshotShare
		if err := hr.Scan(&sid, &h.Symbol, &h.Stable, &h.Share, &h.ValueUSD); err != nil {
			return nil, err
		}
		if i, ok := idx[sid]; ok {
			out[i].Holdings = append(out[i].Holdings, h)
		}
	}
	return out, hr.Err()
}

// HourlySeries returns, for each line of a policy, one value per hour for n
// hours ending with the hour of `to`: the last reading in each hour, nil for
// an hour with no reading or a reading that could not be taken.
func (s *Store) HourlySeries(ctx context.Context, teamID, policyID int64, to time.Time, n int) (map[int64][]*float64, error) {
	end := to.UTC().Truncate(time.Hour)
	from := end.Add(-time.Duration(n-1) * time.Hour)
	rows, err := s.Pool.Query(ctx, `select r.policy_line_id, date_trunc('hour', r.at at time zone 'UTC'),
		(array_agg(r.value::float8 order by r.at desc, r.id desc))[1]
		from mandate.reading r join mandate.policy_line l on l.id = r.policy_line_id
		where r.team_id = $1 and l.policy_id = $2 and r.at >= $3 and r.at < $4
		group by 1, 2`, teamID, policyID, from, end.Add(time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]*float64{}
	for rows.Next() {
		var lid int64
		var h time.Time
		var v *float64
		if err := rows.Scan(&lid, &h, &v); err != nil {
			return nil, err
		}
		i := int(h.Sub(from) / time.Hour)
		if i < 0 || i >= n {
			continue
		}
		if out[lid] == nil {
			out[lid] = make([]*float64, n)
		}
		out[lid][i] = v
	}
	return out, rows.Err()
}
