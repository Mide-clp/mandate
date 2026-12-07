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

// Check-up statuses and errors.
const (
	CheckupWorking        = "working"
	CheckupReady          = "ready"
	CheckupCouldNotFinish = "could_not_finish"
	// CheckupFailed: Solana did not answer (never counted against the
	// daily limit). CheckupNotFound: not a Squads and nothing to price.
	CheckupFailed   = "failed"
	CheckupNotFound = "notfound"
)

// Checkup is one public check-up row. ID is the maker's own link; a share
// link is a separate token (CheckupShare).
type Checkup struct {
	ID              string          `json:"id"`
	Address         string          `json:"address"`
	Kind            string          `json:"kind"`
	Status          string          `json:"status"`
	Error           string          `json:"error"`
	Step            string          `json:"step"`
	StepDetail      json.RawMessage `json:"step_detail"`
	MonthlySpendUSD *float64        `json:"monthly_spend_usd"`
	Report          json.RawMessage `json:"report"`
	Reason          string          `json:"reason"`
	Maker           string          `json:"-"` // hash of the maker's browser key
	ReusedFrom      *string         `json:"-"`
	Retries         int             `json:"retries"`
	CreatedAt       time.Time       `json:"created_at"`
	FinishedAt      *time.Time      `json:"finished_at"`
}

// NewToken is 144 random bits, URL-safe (24 characters): check-up ids and
// share tokens.
func NewToken() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateCheckup stores a new check-up, working, at its first step.
func (s *Store) CreateCheckup(ctx context.Context, address string, monthlySpend *float64, requester, maker string) (Checkup, error) {
	id, err := NewToken()
	if err != nil {
		return Checkup{}, err
	}
	if _, err := s.Pool.Exec(ctx, `insert into mandate.checkup (id, address, monthly_spend_usd, requester, maker) values ($1, $2, $3, $4, $5)`,
		id, address, monthlySpend, requester, maker); err != nil {
		return Checkup{}, err
	}
	return s.Checkup(ctx, id)
}

// ReuseCheckup stores a new check-up that carries a finished one's report
// (the same address checked moments ago): a new link, the same answer.
func (s *Store) ReuseCheckup(ctx context.Context, from Checkup, requester, maker string) (Checkup, error) {
	id, err := NewToken()
	if err != nil {
		return Checkup{}, err
	}
	if _, err := s.Pool.Exec(ctx, `insert into mandate.checkup (id, address, kind, status, step, monthly_spend_usd, report, requester, maker, reused_from, finished_at)
		select $1, address, kind, status, step, monthly_spend_usd, report, $2, $3, coalesce(reused_from, id), now() from mandate.checkup where id = $4`,
		id, requester, maker, from.ID); err != nil {
		return Checkup{}, err
	}
	return s.Checkup(ctx, id)
}

const checkupCols = `id, address, kind, status, error, step, step_detail, monthly_spend_usd::float8, report, reason, maker, reused_from, retries, created_at, finished_at`

func scanCheckup(row pgx.Row) (Checkup, error) {
	var c Checkup
	err := row.Scan(&c.ID, &c.Address, &c.Kind, &c.Status, &c.Error, &c.Step, &c.StepDetail, &c.MonthlySpendUSD, &c.Report, &c.Reason,
		&c.Maker, &c.ReusedFrom, &c.Retries, &c.CreatedAt, &c.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// Checkup reads one check-up by its id.
func (s *Store) Checkup(ctx context.Context, id string) (Checkup, error) {
	return scanCheckup(s.Pool.QueryRow(ctx, `select `+checkupCols+` from mandate.checkup where id = $1`, id))
}

// RecentCheckup is the latest ready check-up of address since, with the
// same monthly spend given (nil: none given), if any.
// Only an original check-up is handed out again, never a copy: a copy
// would carry an old report past the reuse window, again and again.
func (s *Store) RecentCheckup(ctx context.Context, address string, monthlySpend *float64, since time.Time) (Checkup, error) {
	return scanCheckup(s.Pool.QueryRow(ctx, `select `+checkupCols+` from mandate.checkup
		where address = $1 and status = 'ready' and reused_from is null and created_at >= $2 and monthly_spend_usd is not distinct from $3::numeric
		order by created_at desc limit 1`, address, since, monthlySpend))
}

// LatestCheckup is the newest finished check-up of an address, whether it
// was pasted as the Squads, its vault or a wallet: the first of its kind
// (reused copies carry the same report). ErrNotFound when there is none.
func (s *Store) LatestCheckup(ctx context.Context, address string) (Checkup, error) {
	return scanCheckup(s.Pool.QueryRow(ctx, `select `+checkupCols+` from mandate.checkup
		where status = 'ready' and reused_from is null
			and (address = $1 or report->>'multisig' = $1 or report->>'vault' = $1)
		order by coalesce(finished_at, created_at) desc limit 1`, address))
}

// CheckupsSince counts the check-ups a requester started since t; those
// Solana did not answer are not counted.
func (s *Store) CheckupsSince(ctx context.Context, requester string, t time.Time) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from mandate.checkup
		where requester = $1 and created_at >= $2 and error <> 'failed'`, requester, t).Scan(&n)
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

// CheckupReport stores the parts written so far while it works.
func (s *Store) CheckupReport(ctx context.Context, id string, report any) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.checkup set report = $2 where id = $1 and status = 'working'`, id, b)
	return err
}

// FinishCheckup stores the report and marks the check-up ready.
func (s *Store) FinishCheckup(ctx context.Context, id string, report any) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.checkup set status = 'ready', error = '', reason = '', step = 'done', step_detail = '{}', report = $2, finished_at = now() where id = $1`, id, b)
	return err
}

// FailCheckup marks the check-up as one that could not finish: why (failed
// or notfound) and the sentence a person reads.
func (s *Store) FailCheckup(ctx context.Context, id, why, reason string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.checkup set status = 'could_not_finish', error = $2, reason = $3, finished_at = now() where id = $1`, id, why, reason)
	return err
}

// RetryCheckup sets a check-up working again (one part could not be
// checked, or Solana did not answer). Its old facts stay; the new report
// names the new ones.
func (s *Store) RetryCheckup(ctx context.Context, id string) (Checkup, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.checkup set status = 'working', error = '', reason = '', step = 'waiting', step_detail = '{}',
		retries = retries + 1, finished_at = null where id = $1 and status <> 'working' and reused_from is null`, id)
	if err != nil {
		return Checkup{}, err
	}
	if tag.RowsAffected() == 0 {
		return Checkup{}, ErrNotFound
	}
	return s.Checkup(ctx, id)
}

// AbandonCheckups marks every check-up still working as failed: the core
// stopped while it ran (called at start).
func (s *Store) AbandonCheckups(ctx context.Context, reason string) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.checkup set status = 'could_not_finish', error = 'failed', reason = $1, finished_at = now() where status = 'working'`, reason)
	return tag.RowsAffected(), err
}

// ---- share links ----

// CheckupShare is a check-up's share link.
type CheckupShare struct {
	Token     string     `json:"token"`
	CheckupID string     `json:"-"`
	Views     int        `json:"views"`
	CreatedAt time.Time  `json:"created_at"`
	StoppedAt *time.Time `json:"-"`
}

// ShareCheckup returns the check-up's live share link, making one if
// there is none.
func (s *Store) ShareCheckup(ctx context.Context, checkupID string) (CheckupShare, error) {
	if sh, err := s.LiveShare(ctx, checkupID); err == nil {
		return sh, nil
	} else if !errors.Is(err, ErrNotFound) {
		return sh, err
	}
	token, err := NewToken()
	if err != nil {
		return CheckupShare{}, err
	}
	var sh CheckupShare
	err = s.Pool.QueryRow(ctx, `insert into mandate.checkup_share (token, checkup_id) values ($1, $2) returning token, checkup_id, views, created_at, stopped_at`,
		token, checkupID).Scan(&sh.Token, &sh.CheckupID, &sh.Views, &sh.CreatedAt, &sh.StoppedAt)
	return sh, err
}

// LiveShare is the check-up's share link that still works, if any.
func (s *Store) LiveShare(ctx context.Context, checkupID string) (CheckupShare, error) {
	var sh CheckupShare
	err := s.Pool.QueryRow(ctx, `select token, checkup_id, views, created_at, stopped_at from mandate.checkup_share
		where checkup_id = $1 and stopped_at is null order by created_at desc limit 1`, checkupID).Scan(&sh.Token, &sh.CheckupID, &sh.Views, &sh.CreatedAt, &sh.StoppedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return sh, ErrNotFound
	}
	return sh, err
}

// StopSharing stops every share link of the check-up at once.
func (s *Store) StopSharing(ctx context.Context, checkupID string) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.checkup_share set stopped_at = now() where checkup_id = $1 and stopped_at is null`, checkupID)
	return tag.RowsAffected(), err
}

// SharedCheckup opens a share link: the check-up behind it, counting one
// view when view is true. A stopped link is not found.
func (s *Store) SharedCheckup(ctx context.Context, token string, view bool) (Checkup, CheckupShare, error) {
	var sh CheckupShare
	q := `select token, checkup_id, views, created_at, stopped_at from mandate.checkup_share where token = $1 and stopped_at is null`
	if view {
		q = `update mandate.checkup_share set views = views + 1 where token = $1 and stopped_at is null
			returning token, checkup_id, views, created_at, stopped_at`
	}
	err := s.Pool.QueryRow(ctx, q, token).Scan(&sh.Token, &sh.CheckupID, &sh.Views, &sh.CreatedAt, &sh.StoppedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Checkup{}, sh, ErrNotFound
	}
	if err != nil {
		return Checkup{}, sh, err
	}
	cu, err := s.Checkup(ctx, sh.CheckupID)
	return cu, sh, err
}

// ---- facts ----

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
