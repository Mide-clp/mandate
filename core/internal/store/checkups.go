package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Check-up statuses.
const (
	CheckupWorking        = "working"
	CheckupReady          = "ready"
	CheckupCouldNotFinish = "could_not_finish"
)

// Checkup is one public check-up row. Its ID is the share link: nothing
// lists check-ups, so only whoever has the link can open one.
type Checkup struct {
	ID              string          `json:"id"`
	Address         string          `json:"address"`
	Kind            string          `json:"kind"`
	Status          string          `json:"status"`
	Step            string          `json:"step"`
	StepDetail      json.RawMessage `json:"step_detail"`
	MonthlySpendUSD *float64        `json:"monthly_spend_usd"`
	Report          json.RawMessage `json:"report"`
	Reason          string          `json:"reason"`
	ReusedFrom      *string         `json:"-"`
	CreatedAt       time.Time       `json:"created_at"`
	FinishedAt      *time.Time      `json:"finished_at"`
}

// NewCheckupID is 144 random bits, URL-safe (24 characters).
func NewCheckupID() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateCheckup stores a new check-up, working, at its first step.
func (s *Store) CreateCheckup(ctx context.Context, address string, monthlySpend *float64, requester string) (Checkup, error) {
	id, err := NewCheckupID()
	if err != nil {
		return Checkup{}, err
	}
	if _, err := s.Pool.Exec(ctx, `insert into mandate.checkup (id, address, monthly_spend_usd, requester) values ($1, $2, $3, $4)`,
		id, address, monthlySpend, requester); err != nil {
		return Checkup{}, err
	}
	return s.Checkup(ctx, id)
}

// ReuseCheckup stores a new check-up that carries a finished one's report
// (the same address checked moments ago): a new link, the same answer.
func (s *Store) ReuseCheckup(ctx context.Context, from Checkup, requester string) (Checkup, error) {
	id, err := NewCheckupID()
	if err != nil {
		return Checkup{}, err
	}
	if _, err := s.Pool.Exec(ctx, `insert into mandate.checkup (id, address, kind, status, step, monthly_spend_usd, report, requester, reused_from, finished_at)
		select $1, address, kind, status, step, monthly_spend_usd, report, $2, coalesce(reused_from, id), now() from mandate.checkup where id = $3`,
		id, requester, from.ID); err != nil {
		return Checkup{}, err
	}
	return s.Checkup(ctx, id)
}

const checkupCols = `id, address, kind, status, step, step_detail, monthly_spend_usd::float8, report, reason, reused_from, created_at, finished_at`

func scanCheckup(row pgx.Row) (Checkup, error) {
	var c Checkup
	err := row.Scan(&c.ID, &c.Address, &c.Kind, &c.Status, &c.Step, &c.StepDetail, &c.MonthlySpendUSD, &c.Report, &c.Reason, &c.ReusedFrom, &c.CreatedAt, &c.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// Checkup reads one check-up by its id (the share link).
func (s *Store) Checkup(ctx context.Context, id string) (Checkup, error) {
	return scanCheckup(s.Pool.QueryRow(ctx, `select `+checkupCols+` from mandate.checkup where id = $1`, id))
}

// RecentCheckup is the latest ready check-up of address since, with the
// same monthly spend given (nil: none given), if any.
func (s *Store) RecentCheckup(ctx context.Context, address string, monthlySpend *float64, since time.Time) (Checkup, error) {
	return scanCheckup(s.Pool.QueryRow(ctx, `select `+checkupCols+` from mandate.checkup
		where address = $1 and status = 'ready' and created_at >= $2 and monthly_spend_usd is not distinct from $3::numeric
		order by created_at desc limit 1`, address, since, monthlySpend))
}

// CheckupsSince counts the check-ups a requester started since t.
func (s *Store) CheckupsSince(ctx context.Context, requester string, t time.Time) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from mandate.checkup where requester = $1 and created_at >= $2`, requester, t).Scan(&n)
	return n, err
}

// CheckupStep records how far a working check-up has got.
func (s *Store) CheckupStep(ctx context.Context, id, step string, detail any) error {
	d, err := json.Marshal(detail)
	if err != nil || detail == nil {
		d = []byte("{}")
	}
	_, err = s.Pool.Exec(ctx, `update mandate.checkup set step = $2, step_detail = $3 where id = $1 and status = 'working'`, id, step, d)
	return err
}

// CheckupKind records what the address turned out to be.
func (s *Store) CheckupKind(ctx context.Context, id, kind string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.checkup set kind = $2 where id = $1`, id, kind)
	return err
}

// FinishCheckup stores the report and marks the check-up ready.
func (s *Store) FinishCheckup(ctx context.Context, id string, report any) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.checkup set status = 'ready', step = 'done', step_detail = '{}', report = $2, finished_at = now() where id = $1`, id, b)
	return err
}

// FailCheckup marks the check-up as one that could not finish, with the
// sentence a person reads.
func (s *Store) FailCheckup(ctx context.Context, id, reason string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.checkup set status = 'could_not_finish', reason = $2, finished_at = now() where id = $1`, id, reason)
	return err
}

// AbandonCheckups marks every check-up still working as one that could not
// finish: the core stopped while it ran (called at start).
func (s *Store) AbandonCheckups(ctx context.Context, reason string) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.checkup set status = 'could_not_finish', reason = $1, finished_at = now() where status = 'working'`, reason)
	return tag.RowsAffected(), err
}

// factsOf is the check-up whose facts a reused check-up shows.
func (s *Store) factsOf(ctx context.Context, id string) (string, error) {
	var owner string
	err := s.Pool.QueryRow(ctx, `select coalesce(reused_from, id) from mandate.checkup where id = $1`, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return owner, err
}

// CheckupFact returns one of a check-up's facts with its parents, one
// level deep. A team's facts are never returned here.
func (s *Store) CheckupFact(ctx context.Context, checkupID string, id int64) (Fact, error) {
	owner, err := s.factsOf(ctx, checkupID)
	if err != nil {
		return Fact{}, err
	}
	q := `select ` + factCols + ` from mandate.fact f left join mandate.response r on r.hash = f.response_hash
		where f.id = $1 and f.checkup_id = $2`
	f, err := scanFact(s.Pool.QueryRow(ctx, q, id, owner))
	if err != nil {
		return f, err
	}
	for _, pid := range f.parentIDs {
		if p, err := scanFact(s.Pool.QueryRow(ctx, q, pid, owner)); err == nil {
			f.Parents = append(f.Parents, p)
		}
	}
	return f, nil
}

// CheckupResponse returns a saved answer that backs one of the check-up's
// facts, and no other.
func (s *Store) CheckupResponse(ctx context.Context, checkupID, hash string) (StoredResponse, error) {
	owner, err := s.factsOf(ctx, checkupID)
	if err != nil {
		return StoredResponse{}, err
	}
	var r StoredResponse
	var body []byte
	err = s.Pool.QueryRow(ctx, `select hash, source, url, endpoint, status, fetched_at, bytes, recorded, body
		from mandate.response r where hash = $1
		and exists (select 1 from mandate.fact f where f.response_hash = r.hash and f.checkup_id = $2)`, hash, owner).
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
	return r, nil
}
