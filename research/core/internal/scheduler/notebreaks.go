package scheduler

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NoteBreak is one condition of a coin's daily note that Mandate read as
// broken after reading it as holding: the edge, not each day it stays
// broken. BrokeAt is the time of the first broken check.
type NoteBreak struct {
	SubjectID   string    `json:"subject_id"`
	ConditionID int64     `json:"condition_id"`
	Sentence    string    `json:"sentence"`
	Limit       string    `json:"limit"`
	Reading     string    `json:"reading"`
	BrokeAt     time.Time `json:"broke_at"`
}

// ErrNoteBreak is a note break that cannot be kept as sent.
var ErrNoteBreak = errors.New("a broken condition needs subject_id, condition_id, sentence and broke_at")

// SetNoteBreaks makes note_breaks say what Mandate reads now: every
// condition in broken is kept (once per time it broke), and every open row
// not in it is cleared. It queues nothing; the re-research trigger reads
// the open rows on its own tick, inside its limits. A coin this database
// does not hold is skipped. It returns how many rows were new.
func SetNoteBreaks(ctx context.Context, pool *pgxpool.Pool, broken []NoteBreak) (int, error) {
	for _, b := range broken {
		if b.SubjectID == "" || b.ConditionID == 0 || strings.TrimSpace(b.Sentence) == "" || b.BrokeAt.IsZero() {
			return 0, ErrNoteBreak
		}
	}
	added := 0
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		keep := []int64{}
		for _, b := range broken {
			var id int64
			var fresh bool
			err := tx.QueryRow(ctx, `insert into note_breaks (subject_id, condition_id, sentence, limit_text, reading, broke_at)
				select s.id, $2, $3, $4, $5, $6 from subjects s where s.id = $1::uuid
				on conflict (subject_id, condition_id, broke_at) do update set cleared_at = null
				returning id, (xmax = 0)`, b.SubjectID, b.ConditionID, strings.TrimSpace(b.Sentence), b.Limit, b.Reading, b.BrokeAt).Scan(&id, &fresh)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			keep = append(keep, id)
			if fresh {
				added++
			}
		}
		_, err := tx.Exec(ctx, `update note_breaks set cleared_at = now() where cleared_at is null and not (id = any($1))`, keep)
		return err
	})
	return added, err
}
