package notes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Retries. A note the AI provider turned away (providerRefusal:
// a key or billing problem) is tried once more, on its own, the same UTC
// day, once the provider answers again. Mandate knows it answers again
// when a note is written after the latest refusal, or when ProviderCheck,
// one tiny request run at most every RetryCheckEvery, gets an answer.
//
// A check alone opens one retry; the rest follow once that note (or any
// other) is written, so a provider that answers the check but still turns
// notes away costs one note's CoinGecko calls, not the day's. Every retry
// goes through Ask, so canQueue (the daily AI limit, the notes a day, Stop
// everything and the two-refusals guard) and the notes' CoinGecko allowance
// apply, and a coin with a note from the last 24 hours is skipped. Each
// failed note is retried at most once (retried_at), and a retry is never
// retried.

// RetryCheckEvery is how often, at most, Mandate asks the AI provider
// whether it answers again.
const RetryCheckEvery = 15 * time.Minute

// ProviderCheck asks the AI provider one tiny question. ok is true when it
// answered; false with no error when it turned the request away.
type ProviderCheck func(ctx context.Context) (ok bool, err error)

// RefusedNote is a note of today that the AI provider turned away and that
// has not been tried again.
type RefusedNote struct {
	ID          int64
	Token       Token
	WalletHash  string
	WalletShort string
}

// Refusals are today's refused notes waiting for their one retry, and the
// time of the latest refusal (retries included; zero when none).
type Refusals struct {
	Due    []RefusedNote
	Latest time.Time
}

// RefusedToday lists the notes created since 00:00 UTC that failed because
// the AI provider turned them away, or because nobody wrote them in
// StuckAfter, or because the provider was too busy at least BusyWait ago,
// and have not been retried.
func (d DB) RefusedToday(ctx context.Context, now time.Time) (Refusals, error) {
	var out Refusals
	rows, err := d.Pool.Query(ctx, `select n.id, n.mint, n.symbol, n.name, n.coin_id, coalesce(n.wallet_hash, ''), coalesce(n.wallet_short, ''),
			coalesce(n.error, ''), coalesce(n.claimed_at, n.created_at), n.retried_at is not null,
			exists (select 1 from mandate.analyst_note r where r.retry_note_id = n.id)
		from mandate.analyst_note n
		where n.status = 'failed' and n.created_at >= $1
		order by n.id`, now.UTC().Truncate(24*time.Hour))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var n RefusedNote
		var errText string
		var at time.Time
		var retried, isRetry bool
		if err := rows.Scan(&n.ID, &n.Token.Mint, &n.Token.Symbol, &n.Token.Name, &n.Token.CoinID, &n.WalletHash, &n.WalletShort,
			&errText, &at, &retried, &isRetry); err != nil {
			return out, err
		}
		if providerBusy.MatchString(errText) && !providerRefusal.MatchString(errText) {
			// the provider was too busy: tried once more after BusyWait
			if !retried && !isRetry && now.Sub(at) >= BusyWait {
				out.Due = append(out.Due, n)
			}
			continue
		}
		if !providerRefusal.MatchString(errText) && errText != stuckErr {
			continue
		}
		if at.After(out.Latest) {
			out.Latest = at.UTC()
		}
		if !retried && !isRetry {
			out.Due = append(out.Due, n)
		}
	}
	return out, rows.Err()
}

// providerBusy matches a writer error where the AI provider was too busy to
// answer (Google's 503 "high demand"). Such a note is not a refusal: it does
// not stop new notes, and it gets its one retry after BusyWait.
var providerBusy = regexp.MustCompile(`(?i)(google|gemini|provider)[^0-9]{0,12}503|UNAVAILABLE|high demand|overloaded`)

// BusyWait is how long a note the provider was too busy for waits before
// its one retry.
const BusyWait = 30 * time.Minute

// AnsweredSince says whether a note was written after t.
func (d DB) AnsweredSince(ctx context.Context, t time.Time) (bool, error) {
	var ok bool
	err := d.Pool.QueryRow(ctx, `select exists (select 1 from mandate.analyst_note where status = 'ready' and written_at > $1)`, t).Scan(&ok)
	return ok, err
}

// markRetried records that a failed note was tried again, before the try,
// so it is never tried twice.
func (d DB) markRetried(ctx context.Context, id int64, at time.Time) error {
	_, err := d.Pool.Exec(ctx, `update mandate.analyst_note set retried_at = $2 where id = $1 and retried_at is null`, id, at)
	return err
}

// retriedAs records the note a retry started.
func (d DB) retriedAs(ctx context.Context, id, newID int64) error {
	_, err := d.Pool.Exec(ctx, `update mandate.analyst_note set retry_note_id = $2 where id = $1`, id, newID)
	return err
}

// RetryResult says what one retry pass did.
type RetryResult struct {
	Due     int    // today's refused notes not yet retried
	Back    bool   // the provider answers again
	How     string // how Mandate knows
	Started int    // retries that started a note
	Skipped int    // retries with a note already there (from the last 24 hours, or being written)
	Why     string // why the pass stopped early, if it did
}

func (r RetryResult) String() string {
	s := fmt.Sprintf("%d of today's refused notes waiting; %d tried again (%d started, %d had a note)", r.Due, r.Started+r.Skipped, r.Started, r.Skipped)
	if r.How != "" {
		s += "; the AI provider answers again: " + r.How
	}
	if r.Why != "" {
		s += "; stopped: " + r.Why
	}
	return s
}

// RetryRefused ends the notes nobody wrote in StuckAfter, then tries
// today's refused and ended notes again once the AI provider answers again. check is the tiny request (nil: only a written note tells);
// callsLeft, when set, is how many of the notes' CoinGecko calls remain
// today, and a retry starts only while a full read fits.
func (s *Service) RetryRefused(ctx context.Context, check ProviderCheck, callsLeft func(context.Context) int) (RetryResult, error) {
	var res RetryResult
	if n, err := s.DB.FailStuck(ctx, s.now()); err != nil {
		return res, err
	} else if n > 0 {
		log.Printf("notes: %d waited more than %d minutes for their words and were ended", n, int(StuckAfter.Minutes()))
	}
	ref, err := s.DB.RefusedToday(ctx, s.now())
	if err != nil {
		return res, err
	}
	res.Due = len(ref.Due)
	if res.Due == 0 {
		return res, nil
	}
	if ok, why := s.canQueue(ctx); !ok {
		res.Why = why
		return res, nil
	}
	room := func() bool { return callsLeft == nil || callsLeft(ctx) >= CallsPerToken+2 }
	if !room() {
		res.Why = "the notes' CoinGecko calls for today are used"
		return res, nil
	}
	written, err := s.DB.AnsweredSince(ctx, ref.Latest)
	if err != nil {
		return res, err
	}
	max := len(ref.Due)
	switch {
	case written:
		res.Back, res.How = true, "a note was written after the last refusal"
	case check == nil:
		res.Why = "no note written since the last refusal"
		return res, nil
	default:
		s.retryMu.Lock()
		if !s.lastCheck.IsZero() && s.now().Sub(s.lastCheck) < RetryCheckEvery {
			s.retryMu.Unlock()
			res.Why = "the AI provider was asked less than 15 minutes ago"
			return res, nil
		}
		s.lastCheck = s.now()
		s.retryMu.Unlock()
		ok, err := check(ctx)
		if err != nil {
			res.Why = "the check got no answer: " + clients.RedactText(err.Error())
			return res, nil
		}
		if !ok {
			res.Why = "the AI provider still turns requests away"
			return res, nil
		}
		// a check alone opens one retry; the rest wait for a written note
		res.Back, res.How, max = true, "it answered a one-word check", 1
	}
	var errs []error
	for _, n := range ref.Due[:max] {
		if ok, why := s.canQueue(ctx); !ok {
			res.Why = why
			break
		}
		if !room() {
			res.Why = "the notes' CoinGecko calls for today are used"
			break
		}
		if err := s.DB.markRetried(ctx, n.ID, s.now()); err != nil {
			return res, err
		}
		id, err := s.Ask(ctx, n.Token, n.WalletHash, n.WalletShort)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %s", orStr(n.Token.Symbol, ShortAddress(n.Token.Mint)), clients.RedactText(err.Error())))
			continue
		}
		if id == 0 {
			res.Skipped++
			continue
		}
		if err := s.DB.retriedAs(ctx, n.ID, id); err != nil {
			return res, err
		}
		res.Started++
	}
	return res, errors.Join(errs...)
}

// RetryPending says whether some of today's refused notes still wait for
// their one retry (the Record and Home say the first notes are on their way
// only while this is true).
func (d DB) RetryPending(ctx context.Context, now time.Time) (bool, error) {
	ref, err := d.RefusedToday(ctx, now)
	return len(ref.Due) > 0, err
}

// BatchOutcome is what became of one watch-set batch's notes.
type BatchOutcome struct {
	Day                    int
	Notes, Writing, Failed int
	Refused                int // of Failed, turned away by the AI provider
	Finished               bool
}

// BatchOutcomes counts each batch's notes, by the batch's time window.
func (d DB) BatchOutcomes(ctx context.Context) ([]BatchOutcome, error) {
	rows, err := d.Pool.Query(ctx, `select b.day, b.finished_at is not null, n.status, coalesce(n.error, '')
		from mandate.watchset_batch b
		join mandate.analyst_note n on n.created_at >= b.started_at and n.created_at <= coalesce(b.finished_at, now())
		order by b.day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BatchOutcome
	for rows.Next() {
		var day int
		var finished bool
		var status, errText string
		if err := rows.Scan(&day, &finished, &status, &errText); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Day != day {
			out = append(out, BatchOutcome{Day: day, Finished: finished})
		}
		o := &out[len(out)-1]
		o.Notes++
		switch status {
		case "writing":
			o.Writing++
		case "failed", "refused":
			o.Failed++
			if providerRefusal.MatchString(errText) {
				o.Refused++
			}
		}
	}
	return out, rows.Err()
}

// SayBatchFailures logs one line for each batch whose notes are all done
// and some of them failed, once per change of its count. The
// line names the batch's day and counts only: no address, no error text.
func (s *Service) SayBatchFailures(ctx context.Context) error {
	bs, err := s.DB.BatchOutcomes(ctx)
	if err != nil {
		return err
	}
	s.retryMu.Lock()
	defer s.retryMu.Unlock()
	if s.batchSaid == nil {
		s.batchSaid = map[int]int{}
	}
	for _, b := range bs {
		if !b.Finished || b.Writing > 0 || b.Failed == 0 || s.batchSaid[b.Day] == b.Failed {
			continue
		}
		s.batchSaid[b.Day] = b.Failed
		log.Printf("notes: batch of day %d: %d of its %d notes could not be written (%d turned away by the AI provider)", b.Day, b.Failed, b.Notes, b.Refused)
	}
	return nil
}
