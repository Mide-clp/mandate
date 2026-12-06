package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Treasury is a team's multisig as last read.
type Treasury struct {
	ID               int64           `json:"id"`
	TeamID           int64           `json:"-"`
	Name             string          `json:"name"`
	Multisig         string          `json:"multisig"`
	VaultIndex       int             `json:"vault_index"`
	Vault            string          `json:"vault"`
	Threshold        int             `json:"threshold"`
	Members          json.RawMessage `json:"members"`
	AgentMember      *string         `json:"agent_member"`
	AgentPermissions []string        `json:"agent_permissions"`
	Status           string          `json:"status"`
	ReadAt           *time.Time      `json:"read_at"`
}

// Signers counts the members who can approve (the Squads vote permission),
// as the policy route counts them for "3 of your 5 signers".
func (t Treasury) Signers() int {
	var ms []struct {
		Permissions []string `json:"permissions"`
	}
	if json.Unmarshal(t.Members, &ms) != nil {
		return 0
	}
	n := 0
	for _, m := range ms {
		for _, p := range m.Permissions {
			if p == "vote" {
				n++
				break
			}
		}
	}
	return n
}

const treasuryCols = `id, team_id, name, multisig, vault_index, vault, threshold, members, agent_member, agent_permissions, status, read_at`

func scanTreasury(row pgx.Row) (Treasury, error) {
	var t Treasury
	err := row.Scan(&t.ID, &t.TeamID, &t.Name, &t.Multisig, &t.VaultIndex, &t.Vault, &t.Threshold, &t.Members, &t.AgentMember, &t.AgentPermissions, &t.Status, &t.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// EnsureTreasury returns the team's treasury, creating it from the team row.
func (s *Store) EnsureTreasury(ctx context.Context, team Team) (Treasury, error) {
	t, err := scanTreasury(s.Pool.QueryRow(ctx, `select `+treasuryCols+` from mandate.treasury where team_id = $1`, team.ID))
	if !errors.Is(err, ErrNotFound) {
		return t, err
	}
	return scanTreasury(s.Pool.QueryRow(ctx, `insert into mandate.treasury (team_id, name, multisig, vault_index, status)
		values ($1, $2, $3, $4, 'not_read') on conflict (team_id) do update set name = excluded.name returning `+treasuryCols,
		team.ID, team.Name, team.Multisig, team.VaultIndex))
}

// TreasuryOf returns the team's treasury.
func (s *Store) TreasuryOf(ctx context.Context, teamID int64) (Treasury, error) {
	return scanTreasury(s.Pool.QueryRow(ctx, `select `+treasuryCols+` from mandate.treasury where team_id = $1`, teamID))
}

// TreasuryRead is what the chain said about the multisig.
type TreasuryRead struct {
	Vault            string
	Threshold        int
	Members          any
	AgentMember      *string
	AgentPermissions []string
	Status           string
	ReadAt           time.Time
}

// UpdateTreasury stores a chain read of the multisig.
func (s *Store) UpdateTreasury(ctx context.Context, teamID int64, r TreasuryRead) error {
	m, err := json.Marshal(r.Members)
	if err != nil {
		return err
	}
	if r.AgentPermissions == nil {
		r.AgentPermissions = []string{}
	}
	_, err = s.Pool.Exec(ctx, `update mandate.treasury set vault = $2, threshold = $3, members = $4, agent_member = $5,
		agent_permissions = $6, status = $7, read_at = $8 where team_id = $1`,
		teamID, r.Vault, r.Threshold, m, r.AgentMember, r.AgentPermissions, r.Status, r.ReadAt)
	return err
}

// Policy is one version of a team's policy.
type Policy struct {
	ID             int64     `json:"id"`
	TeamID         int64     `json:"-"`
	TreasuryID     int64     `json:"treasury_id"`
	Version        int       `json:"version"`
	Status         string    `json:"status"`
	MonthlyBurnUSD float64   `json:"monthly_burn_usd"`
	StableMints    []string  `json:"stable_mints"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	Lines          []Line    `json:"lines"`
}

// Line is one clause and its live state.
type Line struct {
	ID                int64          `json:"id"`
	PolicyID          int64          `json:"policy_id"`
	LineID            string         `json:"line_id"`
	Metric            string         `json:"metric"`
	Params            map[string]any `json:"params"`
	Op                string         `json:"op"`
	Threshold         float64        `json:"threshold"`
	Unit              string         `json:"unit"`
	Number            int            `json:"number"`
	Sentence          string         `json:"sentence"`
	Severity          string         `json:"severity"`
	ConsecutiveChecks int            `json:"consecutive_checks"`
	MinHours          float64        `json:"min_hours"`
	State             string         `json:"state"`
	TripCount         int            `json:"trip_count"`
	FirstTripAt       *time.Time     `json:"first_trip_at"`
	LastCheckedAt     *time.Time     `json:"last_checked_at"`
	LastCountedAt     *time.Time     `json:"last_counted_at"`
	LastValue         *float64       `json:"last_value"`
	LastReason        *string        `json:"last_reason"`
}

// NewLine is a clause to save.
type NewLine struct {
	LineID            string
	Metric            string
	Params            map[string]any
	Op                string
	Threshold         float64
	Unit              string
	Sentence          string
	Severity          string
	ConsecutiveChecks int
	MinHours          float64
}

// ActivePolicy returns the team's active policy with its lines in order.
func (s *Store) ActivePolicy(ctx context.Context, teamID int64) (Policy, error) {
	var p Policy
	err := s.Pool.QueryRow(ctx, `select id, team_id, treasury_id, version, status, monthly_burn_usd::float8, stable_mints, created_by, created_at
		from mandate.policy where team_id = $1 and status = 'active'`, teamID).
		Scan(&p.ID, &p.TeamID, &p.TreasuryID, &p.Version, &p.Status, &p.MonthlyBurnUSD, &p.StableMints, &p.CreatedBy, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Lines, err = s.lines(ctx, p.ID)
	return p, err
}

func (s *Store) lines(ctx context.Context, policyID int64) ([]Line, error) {
	rows, err := s.Pool.Query(ctx, `select id, policy_id, line_id, metric, params, op, threshold::float8, unit, number, sentence, severity,
		consecutive_checks, min_hours::float8, state, trip_count, first_trip_at, last_checked_at, last_counted_at, last_value::float8, last_reason
		from mandate.policy_line where policy_id = $1 order by number`, policyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Line{}
	for rows.Next() {
		var l Line
		var params []byte
		if err := rows.Scan(&l.ID, &l.PolicyID, &l.LineID, &l.Metric, &params, &l.Op, &l.Threshold, &l.Unit, &l.Number, &l.Sentence, &l.Severity,
			&l.ConsecutiveChecks, &l.MinHours, &l.State, &l.TripCount, &l.FirstTripAt, &l.LastCheckedAt, &l.LastCountedAt, &l.LastValue, &l.LastReason); err != nil {
			return nil, err
		}
		l.Params = map[string]any{}
		_ = json.Unmarshal(params, &l.Params)
		out = append(out, l)
	}
	return out, rows.Err()
}

// SavePolicy writes a new active version (F22 check 4: saving makes a new
// version; the old one is retired and its readings keep pointing at it).
// Live state carries over for clauses whose line_id, metric, op, threshold
// and unit did not change.
func (s *Store) SavePolicy(ctx context.Context, teamID, treasuryID int64, burnUSD float64, stables []string, lines []NewLine, by string) (Policy, error) {
	if stables == nil {
		stables = []string{}
	}
	var pid int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var prev *int64
		var v int
		if err := tx.QueryRow(ctx, `select coalesce(max(version), 0) from mandate.policy where treasury_id = $1`, treasuryID).Scan(&v); err != nil {
			return err
		}
		var old int64
		if err := tx.QueryRow(ctx, `update mandate.policy set status = 'retired' where treasury_id = $1 and status = 'active' returning id`, treasuryID).Scan(&old); err == nil {
			prev = &old
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into mandate.policy (team_id, treasury_id, version, status, monthly_burn_usd, stable_mints, created_by)
			values ($1, $2, $3, 'active', $4, $5, $6) returning id`, teamID, treasuryID, v+1, burnUSD, stables, by).Scan(&pid); err != nil {
			return err
		}
		for i, l := range lines {
			if l.Params == nil {
				l.Params = map[string]any{}
			}
			params, _ := json.Marshal(l.Params)
			if l.ConsecutiveChecks < 1 {
				l.ConsecutiveChecks = 1
			}
			if _, err := tx.Exec(ctx, `insert into mandate.policy_line (team_id, policy_id, line_id, metric, params, op, threshold, unit, number,
				sentence, severity, consecutive_checks, min_hours) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
				teamID, pid, l.LineID, l.Metric, params, l.Op, l.Threshold, l.Unit, i+1, l.Sentence, l.Severity, l.ConsecutiveChecks, l.MinHours); err != nil {
				return err
			}
		}
		if prev != nil {
			_, err := tx.Exec(ctx, `update mandate.policy_line n set state = o.state, trip_count = o.trip_count, first_trip_at = o.first_trip_at,
				last_checked_at = o.last_checked_at, last_counted_at = o.last_counted_at, last_value = o.last_value, last_reason = o.last_reason
				from mandate.policy_line o where n.policy_id = $1 and o.policy_id = $2 and n.line_id = o.line_id and n.metric = o.metric
				and n.op = o.op and n.threshold = o.threshold and n.unit = o.unit`, pid, *prev)
			return err
		}
		return nil
	})
	if err != nil {
		return Policy{}, err
	}
	return s.ActivePolicy(ctx, teamID)
}

// StartCheck records a check that has begun (or was skipped).
func (s *Store) StartCheck(ctx context.Context, teamID, treasuryID int64, policyID *int64, trigger, status string, at time.Time) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate."check" (team_id, treasury_id, policy_id, trigger, status, started_at, finished_at)
		values ($1, $2, $3, $4, $5, $6::timestamptz, case when $5 = 'running' then null else $6::timestamptz end) returning id`,
		teamID, treasuryID, policyID, trigger, status, at).Scan(&id)
	return id, err
}

// FinishCheck closes a check.
func (s *Store) FinishCheck(ctx context.Context, checkID int64, status string, snapshotID *int64, errText string, at time.Time) error {
	_, err := s.Pool.Exec(ctx, `update mandate."check" set status = $2, vault_snapshot_id = $3, error = $4, finished_at = $5 where id = $1`,
		checkID, status, snapshotID, nzs(errText), at)
	return err
}

// SnapshotHolding is one valued holding to store.
type SnapshotHolding struct {
	Mint, Symbol, Name string
	Amount             float64
	Decimals           int
	Stable             bool
	PriceAFact         int64
	PriceBFact         int64
	AmountFact         int64
	ValueFact          int64
	PriceUSD, ValueUSD *float64
	Share              *float64
	Flag               string
	GapPct             *float64
	FlagSentence       string
	Safety             any
}

// SaveSnapshot stores a vault snapshot and its holdings.
func (s *Store) SaveSnapshot(ctx context.Context, teamID, treasuryID int64, slot uint64, at time.Time, total *float64, totalFact int64, totalNote, status string, hs []SnapshotHolding) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into mandate.vault_snapshot (team_id, treasury_id, slot, taken_at, total_usd, status, total_fact_id, total_note)
			values ($1, $2, $3, $4, $5, $6, $7, $8) returning id`, teamID, treasuryID, int64(slot), at, total, status, nz(totalFact), nzs(totalNote)).Scan(&id); err != nil {
			return err
		}
		for _, h := range hs {
			var safety []byte
			if h.Safety != nil {
				safety, _ = json.Marshal(h.Safety)
			}
			if _, err := tx.Exec(ctx, `insert into mandate.holding (team_id, vault_snapshot_id, mint, symbol, name, amount, decimals, stable,
				price_a_fact_id, price_b_fact_id, amount_fact_id, value_fact_id, price_usd, value_usd, share, flag, gap_pct, flag_sentence, safety)
				values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
				teamID, id, h.Mint, h.Symbol, h.Name, h.Amount, h.Decimals, h.Stable, nz(h.PriceAFact), nz(h.PriceBFact), nz(h.AmountFact),
				nz(h.ValueFact), h.PriceUSD, h.ValueUSD, h.Share, h.Flag, h.GapPct, nzs(h.FlagSentence), safety); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// LineUpdate is one clause's evaluation to persist.
type LineUpdate struct {
	LineID        int64
	State         string
	TripCount     int
	FirstTripAt   *time.Time
	LastCountedAt *time.Time
	Value         *float64
	Unit          string
	Reason        string
	Compared      bool
	Counted       bool
	FactIDs       []int64
	Sentence      string
	Events        []LineEvent
	At            time.Time
}

// LineEvent is one line_event row.
type LineEvent struct {
	Kind   string
	Detail map[string]any
}

// SaveReading persists a clause's new state, its reading and its events.
func (s *Store) SaveReading(ctx context.Context, teamID, checkID int64, u LineUpdate) (int64, error) {
	if u.FactIDs == nil {
		u.FactIDs = []int64{}
	}
	var rid int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update mandate.policy_line set state = $2, trip_count = $3, first_trip_at = $4, last_counted_at = $5,
			last_checked_at = $6, last_value = $7, last_reason = $8 where id = $1 and team_id = $9`,
			u.LineID, u.State, u.TripCount, u.FirstTripAt, u.LastCountedAt, u.At, u.Value, nzs(u.Reason), teamID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into mandate.reading (team_id, check_id, policy_line_id, value, unit, state, compared, counted,
			trip_count, reason, fact_ids, sentence, at) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) returning id`,
			teamID, checkID, u.LineID, u.Value, u.Unit, u.State, u.Compared, u.Counted, u.TripCount, nzs(u.Reason), u.FactIDs, u.Sentence, u.At).Scan(&rid); err != nil {
			return err
		}
		for _, e := range u.Events {
			d, _ := json.Marshal(e.Detail)
			if _, err := tx.Exec(ctx, `insert into mandate.line_event (team_id, policy_line_id, kind, detail, at) values ($1,$2,$3,$4,$5)`,
				teamID, u.LineID, e.Kind, d, u.At); err != nil {
				return err
			}
		}
		return nil
	})
	return rid, err
}

// OpenBreach opens a breach for a clause unless one is already open, and
// reports the breach id and whether it is new.
func (s *Store) OpenBreach(ctx context.Context, teamID, treasuryID, lineID, checkID int64, budgetUSD float64) (int64, bool, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.breach (team_id, treasury_id, policy_line_id, check_id, budget_usd)
		values ($1, $2, $3, $4, $5) on conflict (policy_line_id) where closed_at is null do nothing returning id`,
		teamID, treasuryID, lineID, checkID, budgetUSD).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.Pool.QueryRow(ctx, `select id from mandate.breach where policy_line_id = $1 and closed_at is null`, lineID).Scan(&id)
		return id, false, err
	}
	return id, err == nil, err
}

// SaveCheckInputs keeps what the measures read at a check.
func (s *Store) SaveCheckInputs(ctx context.Context, checkID int64, inputs any) error {
	b, err := json.Marshal(inputs)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate."check" set inputs = $2 where id = $1`, checkID, b)
	return err
}

// LatestInputs returns the measure inputs of the team's newest check that
// kept them, decoded into out, and that check's id.
func (s *Store) LatestInputs(ctx context.Context, teamID int64, out any) (int64, error) {
	var id int64
	var b []byte
	err := s.Pool.QueryRow(ctx, `select id, inputs from mandate."check" where team_id = $1 and inputs is not null
		order by started_at desc, id desc limit 1`, teamID).Scan(&id, &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return id, json.Unmarshal(b, out)
}

// EnsureModelPolicy stores body as model policy version 1 when there is no
// active version yet, and returns the active version.
func (s *Store) EnsureModelPolicy(ctx context.Context, body any) (int, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	if _, err := s.Pool.Exec(ctx, `insert into mandate.model_policy (version, body, active, created_by)
		select 1, $1, true, 'seed' where not exists (select 1 from mandate.model_policy where active)
		on conflict (version) do nothing`, b); err != nil {
		return 0, err
	}
	// The seeded policy follows the default when the default changes; a
	// policy an admin wallet made is left as it is.
	if _, err := s.Pool.Exec(ctx, `with old as (
			select version from mandate.model_policy where active and created_by = 'seed' and body <> $1::jsonb),
		off as (update mandate.model_policy set active = false where version in (select version from old) returning version)
		insert into mandate.model_policy (version, body, active, created_by)
		select (select max(version) + 1 from mandate.model_policy), $1, true, 'seed' from off`, b); err != nil {
		return 0, err
	}
	var v int
	err = s.Pool.QueryRow(ctx, `select version from mandate.model_policy where active`).Scan(&v)
	return v, err
}

// CloseRecovered closes a clause's open breach after the clause read back
// inside its limit, unless a proposal for it is waiting on the signers
// (station proposed or signed): they still decide. It reports the breach
// closed, or 0.
func (s *Store) CloseRecovered(ctx context.Context, teamID, lineID int64, at time.Time) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `update mandate.breach set closed_at = $3,
		status = case when status in ('running', 'waiting_gate', 'budget_exhausted') then 'done' else status end,
		exit = case when station in ('executed', 'checked_again') then exit else coalesce(exit, 'skipped') end
		where team_id = $1 and policy_line_id = $2 and closed_at is null and station not in ('proposed', 'signed')
		returning id`, teamID, lineID, at).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
