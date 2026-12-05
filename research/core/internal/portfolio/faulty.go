package portfolio

// Faulty locked conditions (migration 0046; operator, 18 Oct 2026: "for
// when thesis breaks, we don't see the data compared, for instance pump
// thesis just broke, but I don't know by what figures it does").
//
// A locked hard condition that could never have been a fair test (its
// reading when it was written already broke its rule, or its claim and its
// metric disagree; figures.Faults) is marked faulty with the reason. A
// faulty condition is still read every night, so its figures stay current,
// but it never counts toward breaking the trade and never raises an exit
// prompt. The operator may drop it from the lock: a re-lock on the same
// thesis without it, the reason kept in the thesis history, the same path
// Relock takes.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/figures"
)

// FaultWhen is how a locked condition's kept reading is named in a fault.
const FaultWhen = "when locked"

type faultRow struct {
	id                         int64
	lockID, predID, kind       string
	claim, state, thesisID     string
	spec                       []byte
	brokenAt                   *time.Time
	reason                     string
	alreadyFaulty, hasOldFault bool
}

// checkFaults runs the fault check on the open-lock conditions not checked
// yet (fault_checked_at null) that match where (SQL over
// trade_thesis_predicates p), and marks the faulty ones. It returns how
// many it marked. Every mark is kept in trade_condition_faults with the
// state before, for the rollback.
func checkFaults(ctx context.Context, tx pgx.Tx, where string, args ...any) (int, error) {
	rows, err := tx.Query(ctx, `select p.id, p.lock_id::text, p.predicate_id, p.kind, p.claim, p.state, l.thesis_id::text, p.spec, p.broken_at,
			coalesce(p.faulty_reason, '')
		from trade_thesis_predicates p join trade_theses l on l.id = p.lock_id
		where l.released_at is null and p.fault_checked_at is null and `+where+`
		order by p.id for update of p`, args...)
	if err != nil {
		return 0, err
	}
	var todo []faultRow
	for rows.Next() {
		var r faultRow
		var old string
		if err := rows.Scan(&r.id, &r.lockID, &r.predID, &r.kind, &r.claim, &r.state, &r.thesisID, &r.spec, &r.brokenAt, &old); err != nil {
			rows.Close()
			return 0, err
		}
		r.alreadyFaulty = r.state == "faulty"
		r.hasOldFault = old != ""
		r.reason = figures.FaultReason(figures.Faults(r.kind, r.claim, r.spec, FaultWhen))
		todo = append(todo, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	marked := 0
	for _, r := range todo {
		if r.reason == "" {
			if _, err := tx.Exec(ctx, `update trade_thesis_predicates set fault_checked_at = now() where id = $1`, r.id); err != nil {
				return marked, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `insert into trade_condition_faults (condition_id, lock_id, predicate_id, old_state, old_broken_at, reason, marked_by)
			values ($1, $2, $3, $4, $5, $6, 'core') on conflict (condition_id) do nothing`, r.id, r.lockID, r.predID, r.state, r.brokenAt, r.reason); err != nil {
			return marked, err
		}
		if _, err := tx.Exec(ctx, `update trade_thesis_predicates set state = 'faulty', faulty_reason = $2, faulty_at = coalesce(faulty_at, now()),
			broken_at = null, fault_checked_at = now() where id = $1`, r.id, r.reason); err != nil {
			return marked, err
		}
		if !r.alreadyFaulty {
			marked++
			d, _ := json.Marshal(map[string]any{"lock_id": r.lockID, "predicate_id": r.predID, "claim": r.claim, "reason": r.reason, "was": r.state,
				"note": "a faulty condition is shown with its figures and never counts toward breaking the trade"})
			if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, $2, 'condition_faulty', $3)`, r.thesisID, r.predID, d); err != nil {
				return marked, err
			}
		}
	}
	return marked, nil
}

// CheckFaults runs the fault check over every open lock's conditions not
// checked yet: the rows migration 0046 left for it, and any condition a
// lock took in since. The minute sweep calls it before the exit prompts.
func CheckFaults(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		n, err = checkFaults(ctx, tx, `true`)
		return err
	})
	return n, err
}

// OpenLocks is every open lock with its conditions.
func OpenLocks(ctx context.Context, q pgxQuerier) ([]*TradeLock, error) {
	return loadLocks(ctx, q, `l.released_at is null`)
}

// ErrNotFaulty is a drop asked for a condition that is not faulty.
var ErrNotFaulty = errors.New("only a faulty condition can be dropped from a lock")

// DropCondition drops a faulty condition from a lock: the trade re-locks on
// the same thesis without it, every other condition keeping its state and
// checks so far, and the reason (the fault, and the operator's note when
// given) is recorded as a re-lock in the thesis history. It returns the new
// lock's id.
func DropCondition(ctx context.Context, pool *pgxpool.Pool, lockID, predicateID, note string) (string, error) {
	predicateID, note = strings.TrimSpace(predicateID), strings.TrimSpace(note)
	var newID string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		l, err := lockByID(ctx, tx, lockID)
		if err != nil {
			return err
		}
		var drop *LockPredicate
		for i := range l.Conditions {
			if l.Conditions[i].ID == predicateID {
				drop = &l.Conditions[i]
			}
		}
		if drop == nil {
			return fmt.Errorf("%w: no such condition in this lock", ErrNotFound)
		}
		if drop.State != "faulty" {
			return conflictf("%s", ErrNotFaulty.Error()+"; this one counts, so re-lock with a reason instead")
		}
		reason := fmt.Sprintf("Dropped the faulty condition %q: %s", strings.TrimSuffix(drop.Claim, "."), drop.FaultyReason)
		if note != "" {
			reason += ". " + note
		}
		trips := tripAts(ctx, tx, l.ID)
		preds := make([]lockPred, 0, len(l.Conditions)-1)
		for _, lp := range l.Conditions {
			if lp.ID == predicateID {
				continue
			}
			preds = append(preds, lockPred{ID: lp.ID, Kind: lp.Kind, Claim: lp.Claim, Severity: lp.Severity, Spec: lp.spec, Source: lp.SourceID,
				Carry: carryOf(lp, trips[lp.ID])})
		}
		if _, err := releaseLock(ctx, tx, l.PortfolioID, l.SubjectID, "relocked by you", nil); err != nil {
			return err
		}
		if newID, err = writeLock(ctx, tx, l.PortfolioID, l.SubjectID, l.ThesisID, "relocked", reason, preds); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update trade_theses set replaced_by = $2 where id = $1`, l.ID, newID); err != nil {
			return err
		}
		// a dismissal of the old lock's exit prompt carries over: nothing new broke
		if l.ExitDismissedAt != nil {
			if _, err := tx.Exec(ctx, `update trade_theses set exit_dismissed_at = $2, exit_dismiss_reason = $3 where id = $1`, newID, l.ExitDismissedAt, l.ExitDismissReason); err != nil {
				return err
			}
		}
		d, _ := json.Marshal(map[string]any{"lock_id": newID, "from_lock": l.ID, "from_thesis": l.ThesisID, "from_version": l.Version, "reason": reason,
			"dropped": map[string]any{"predicate_id": drop.ID, "claim": drop.Claim, "fault": drop.FaultyReason, "reading": drop.Reading.Words.Line}})
		_, err = tx.Exec(ctx, `insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, $2, 'relocked', $3)`, l.ThesisID, drop.ID, d)
		return err
	})
	return newID, err
}
