package notes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/clients"
)

// A new note once the week has ended. A call runs for HorizonDays; when a
// coin's latest call has ended (its 7 days have passed, or it has its
// result) and the coin is still in use, Mandate starts the next note on it,
// so the page never rests on a call that is over. The earlier note and its
// result stay as they are: nothing is rewritten.
//
// A coin is still in use while it is kept (in the latest read, taken in the
// last KeptFor, of a wallet or a team's vault, or on someone's list), and
// when someone opens its page (Renew, from the coin desk).
//
// Fair use: at most one note is started on a coin a UTC day, none while one
// is being written, and each goes through Ask, so through canQueue (the
// notes' daily count, the daily AI limit, the provider-refusal guard, Stop
// everything) and the two-failures-a-day rule.

// KeptFor is how long after a wallet's or a vault's latest read its coins
// still get a new note when their call ends.
const KeptFor = 7 * 24 * time.Hour

// RenewEvery is how often the kept coins are passed for ended calls (the
// "renew_notes" loop in cmd/mandate).
const RenewEvery = 15 * time.Minute

// keptSQL selects the mints still kept (one column, mint): $1 is the
// earliest read that still counts.
const keptSQL = `select h.mint from mandate.analyst_holding h
	join (select wallet_hash, max(read_at) as at from mandate.analyst_holding group by wallet_hash) l
	  on l.wallet_hash = h.wallet_hash and l.at = h.read_at
	where h.judged and h.read_at >= $1
	union select mint from mandate.user_list`

// CallEnded says whether the coin's latest note carries a call that has
// ended: the note is HorizonDays old, or its result is stored. It gives the
// coin as that note names it. A coin with no note has no call to end.
func (d DB) CallEnded(ctx context.Context, mint string, now time.Time) (Token, bool, error) {
	n, err := d.Latest(ctx, mint)
	if errors.Is(err, ErrNotFound) {
		return Token{Mint: mint}, false, nil
	}
	if err != nil || n.WrittenAt == nil {
		return n.Token, false, err
	}
	if !GradedOn(*n.WrittenAt).After(now) {
		return n.Token, true, nil
	}
	var graded bool
	err = d.Pool.QueryRow(ctx, `select exists (select 1 from mandate.analyst_grade where note_id = $1)`, n.ID).Scan(&graded)
	return n.Token, graded, err
}

// StartedToday is how many notes were started on the coin today (UTC),
// whatever became of them.
func (d DB) StartedToday(ctx context.Context, mint string, now time.Time) (int, error) {
	var n int
	err := d.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note where mint = $1 and created_at >= $2`,
		mint, now.UTC().Truncate(24*time.Hour)).Scan(&n)
	return n, err
}

// EndedKept lists the kept coins whose latest call has ended and that may
// get a new note now: none is being written on them and none was started
// on them today. The longest ended comes first.
func (d DB) EndedKept(ctx context.Context, now time.Time) ([]string, error) {
	now = now.UTC()
	rows, err := d.Pool.Query(ctx, `select n.mint from mandate.analyst_note n
		where n.status = 'ready' and n.mint in (`+keptSQL+`)
			and n.id = (select x.id from mandate.analyst_note x where x.mint = n.mint and x.status = 'ready'
				order by x.written_at desc limit 1)
			and (n.written_at <= $2 or exists (select 1 from mandate.analyst_grade g where g.note_id = n.id))
			and not exists (select 1 from mandate.analyst_note w where w.mint = n.mint and (w.status = 'writing' or w.created_at >= $3))
		order by n.written_at, n.id`,
		now.Add(-KeptFor), now.AddDate(0, 0, -HorizonDays), now.Truncate(24*time.Hour))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Renew starts a new note on the coin when its latest call has ended, no
// note is being written on it and none was started on it today, inside the
// notes' limits. It returns the new note's id, or 0 when none was started.
// The caller decides the coin is still in use: RenewKept for the kept
// coins, the coin desk when someone opens the coin.
func (s *Service) Renew(ctx context.Context, mint string) (int64, error) {
	now := s.now()
	t, ended, err := s.DB.CallEnded(ctx, mint, now)
	if err != nil || !ended {
		return 0, err
	}
	if _, err := s.DB.Writing(ctx, mint); err == nil {
		return 0, nil
	} else if !errors.Is(err, ErrNotFound) {
		return 0, err
	}
	if n, err := s.DB.StartedToday(ctx, mint, now); err != nil || n > 0 {
		return 0, err
	}
	if ok, why := s.canQueue(ctx); !ok {
		s.sayOnce(why)
		return 0, nil
	}
	return s.Ask(ctx, t, "", "")
}

// RenewKept passes the kept coins whose latest call has ended and starts a
// new note on each, until the notes' limits say no. It returns how many
// notes it started.
func (s *Service) RenewKept(ctx context.Context) (int, error) {
	if ok, why := s.canQueue(ctx); !ok {
		s.sayOnce(why)
		return 0, nil
	}
	mints, err := s.DB.EndedKept(ctx, s.now())
	if err != nil {
		return 0, err
	}
	var errs []error
	started := 0
	for _, m := range mints {
		if err := ctx.Err(); err != nil {
			return started, errors.Join(append(errs, err)...)
		}
		if ok, why := s.canQueue(ctx); !ok {
			s.sayOnce(why)
			break
		}
		id, err := s.Renew(ctx, m)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %s", ShortAddress(m), clients.RedactText(err.Error())))
			continue
		}
		if id > 0 {
			started++
		}
	}
	return started, errors.Join(errs...)
}
