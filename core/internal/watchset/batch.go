package watchset

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/notes"
)

// Notes is what a batch needs of internal/notes.
type Notes interface {
	CanStart(ctx context.Context) (bool, string)
	Ask(ctx context.Context, t notes.Token, walletHash, walletShort string) (int64, error)
	Pass(ctx context.Context, fresh bool) (int, error)
}

// Defaults: the first batch day and the UTC hour each batch starts.
var DefaultStart = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

const DefaultHour = 9

// ErrRan says a day's batch has already run; a batch never runs twice.
var ErrRan = errors.New("this day's batch has already run; a batch never runs twice")

// Runner starts the day's batch.
type Runner struct {
	Pool    *pgxpool.Pool
	Freezer *Freezer
	Notes   Notes
	Start   time.Time // day 1, a UTC midnight
	Hour    int       // the UTC hour each batch starts
	Now     func() time.Time
	Logf    func(format string, args ...any)

	mu   sync.Mutex
	said string
}

func (b *Runner) now() time.Time {
	if b.Now != nil {
		return b.Now().UTC()
	}
	return time.Now().UTC()
}

func (b *Runner) logf(format string, args ...any) {
	if b.Logf != nil {
		b.Logf(format, args...)
		return
	}
	log.Printf("batches: "+format, args...)
}

// say logs a sentence when it differs from the last one.
func (b *Runner) say(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	b.mu.Lock()
	same := msg == b.said
	b.said = msg
	b.mu.Unlock()
	if !same {
		b.logf("%s", msg)
	}
}

// DayOf is the batch day of t: 1 on Start, 3 two days later; below 1
// before, above 3 after.
func (b *Runner) DayOf(t time.Time) int {
	d := t.UTC().Truncate(24*time.Hour).Sub(b.Start.UTC().Truncate(24*time.Hour)) / (24 * time.Hour)
	return int(d) + 1
}

// StartsAt is when a day's batch starts.
func (b *Runner) StartsAt(day int) time.Time {
	return b.Start.UTC().Truncate(24*time.Hour).AddDate(0, 0, day-1).Add(time.Duration(b.Hour) * time.Hour)
}

// What says what a day's batch covers, in words.
func What(day int) string {
	from, to := RanksOf(day)
	s := fmt.Sprintf("ranks %d to %d", from, to)
	if day == 1 {
		s += " and the demo wallet's holdings"
	}
	return s
}

// Result is what one batch did.
type Result struct {
	Day      int
	Ranks    string
	Started  int
	Skipped  int
	Failed   int
	Wallet   int
	Problems []string
}

// Sentence is a result as the log says it.
func (r Result) Sentence() string {
	s := fmt.Sprintf("batch %d (%s): %d notes started, %d coins already had a note from the last 24 hours, %d could not be started",
		r.Day, r.Ranks, r.Started, r.Skipped, r.Failed)
	if r.Day == 1 {
		s += fmt.Sprintf("; %d notes started on the demo wallet's holdings", r.Wallet)
	}
	if len(r.Problems) > 0 {
		s += " (" + strings.Join(r.Problems, "; ") + ")"
	}
	return s
}

// Ran reports whether a day's batch has been started.
func (b *Runner) Ran(ctx context.Context, day int) (bool, error) {
	var n int
	err := b.Pool.QueryRow(ctx, `select count(*) from mandate.watchset_batch where day = $1`, day).Scan(&n)
	return n > 0, err
}

// Finished says whether a day's batch ran to its end.
func (b *Runner) Finished(ctx context.Context, day int) (bool, error) {
	var done bool
	err := b.Pool.QueryRow(ctx, `select finished_at is not null from mandate.watchset_batch where day = $1`, day).Scan(&done)
	return done, err
}

// Run runs a day's batch now: the notes must be able to start, the list is
// frozen first if it is not yet, and the batch is claimed so it never runs
// twice. again re-asks a day that ran, for the coins without a note from
// the last 24 hours (by hand only).
func (b *Runner) Run(ctx context.Context, day int, again bool) (Result, error) {
	res := Result{Day: day}
	if day < 1 || day > Batches {
		return res, fmt.Errorf("the batches are days 1 to %d", Batches)
	}
	res.Ranks = What(day)
	if ok, why := b.Notes.CanStart(ctx); !ok {
		return res, errors.New(why)
	}
	frozen, err := Frozen(ctx, b.Pool)
	if err != nil {
		return res, err
	}
	if !frozen {
		l, err := b.Freezer.Freeze(ctx)
		if err != nil && !errors.Is(err, ErrFrozen) {
			return res, fmt.Errorf("the watch set could not be frozen: %w", err)
		}
		if l != nil {
			b.logf("the watch set is frozen: %d coins, %d left out above the 60th (CoinGecko answer %s…)", len(l.Coins), len(l.Dropped), l.MarketsHash[:12])
		}
	}
	from, to := RanksOf(day)
	tag, err := b.Pool.Exec(ctx, `insert into mandate.watchset_batch (day, started_at, ranks) values ($1, $2, $3) on conflict (day) do nothing`,
		day, b.now(), res.Ranks)
	if err != nil {
		return res, err
	}
	if tag.RowsAffected() != 1 && !again {
		return res, ErrRan
	}
	rows, err := b.Pool.Query(ctx, `select rank, coin_id, symbol, name, mint from mandate.watchset_coin where rank between $1 and $2 order by rank`, from, to)
	if err != nil {
		return res, err
	}
	type coin struct {
		rank int
		t    notes.Token
	}
	var coins []coin
	for rows.Next() {
		var c coin
		if err := rows.Scan(&c.rank, &c.t.CoinID, &c.t.Symbol, &c.t.Name, &c.t.Mint); err != nil {
			rows.Close()
			return res, err
		}
		coins = append(coins, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	for _, c := range coins {
		id, err := b.Notes.Ask(ctx, c.t, "", "")
		switch {
		case err != nil:
			res.Failed++
			res.Problems = append(res.Problems, fmt.Sprintf("rank %d %s: %s", c.rank, c.t.Symbol, clients.RedactText(err.Error())))
		case id == 0:
			res.Skipped++
		default:
			res.Started++
		}
	}
	if day == 1 {
		n, err := b.Notes.Pass(ctx, true)
		res.Wallet = n
		if err != nil {
			res.Problems = append(res.Problems, "the demo wallet: "+clients.RedactText(err.Error()))
		}
	}
	_, err = b.Pool.Exec(ctx, `update mandate.watchset_batch set finished_at = $2, started = started + $3, skipped = $4, failed = $5,
		wallet_notes = wallet_notes + $6, note = $7 where day = $1`, day, b.now(), res.Started, res.Skipped, res.Failed, res.Wallet,
		strings.Join(res.Problems, "; "))
	return res, err
}

// Tick runs the day's batch when it is due and has not run, and says what
// it is waiting for. It returns how long to wait before the next tick.
func (b *Runner) Tick(ctx context.Context) time.Duration {
	now := b.now()
	day := b.DayOf(now)
	frozenWords := "the watch set is not frozen yet"
	if fr, err := Frozen(ctx, b.Pool); err == nil && fr {
		frozenWords = "the watch set is frozen"
	} else if err != nil {
		b.say("could not read the watch set: %s", err)
		return time.Minute
	}
	switch {
	case day < 1:
		b.say("waiting for %s to freeze the watch set and start batch 1 of %d (%s); no batch has run and %s",
			b.StartsAt(1).Format("15:04 UTC on Mon 2 Jan 2006"), Batches, What(1), frozenWords)
		return time.Minute
	case day > Batches:
		b.say("the %d batch days are over (%s to %s)", Batches, b.StartsAt(1).Format("2 Jan"), b.StartsAt(Batches).Format("2 Jan 2006"))
		return time.Hour
	}
	ran, err := b.Ran(ctx, day)
	if err != nil {
		b.say("could not read the batches: %s", err)
		return time.Minute
	}
	// A batch that started but never finished (the service restarted part
	// way): ask its coins again. A coin with a note from the last 24 hours
	// is skipped, so nothing is written twice.
	if ran {
		if done, err := b.Finished(ctx, day); err == nil && !done {
			b.say("batch %d started but did not finish; asking its remaining coins", day)
			res, err := b.Run(ctx, day, true)
			if err != nil {
				b.say("batch %d could not resume: %s; trying again in 10 minutes", day, clients.RedactText(err.Error()))
				return 10 * time.Minute
			}
			b.say("%s", res.Sentence())
			return time.Minute
		}
	}
	switch {
	case ran && day < Batches:
		b.say("batch %d has run; waiting for %s to start batch %d (%s)", day, b.StartsAt(day+1).Format("15:04 UTC on Mon 2 Jan 2006"), day+1, What(day+1))
		return time.Minute
	case ran:
		b.say("batch %d of %d has run; it was the last", day, Batches)
		return time.Minute
	case now.Before(b.StartsAt(day)):
		b.say("waiting for %s to start batch %d of %d (%s); %s", b.StartsAt(day).Format("15:04 UTC on Mon 2 Jan 2006"), day, Batches, What(day), frozenWords)
		return time.Minute
	}
	b.say("starting batch %d of %d (%s)", day, Batches, What(day))
	res, err := b.Run(ctx, day, false)
	if errors.Is(err, ErrRan) {
		return time.Minute
	}
	if err != nil {
		b.say("batch %d could not start: %s; trying again in 10 minutes", day, clients.RedactText(err.Error()))
		return 10 * time.Minute
	}
	b.say("%s", res.Sentence())
	return time.Minute
}

// BatchRow is one batch as the list's page reads it.
type BatchRow struct {
	Day        int        `json:"day"`
	Ranks      string     `json:"ranks"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Started    int        `json:"notes_started"`
	Wallet     int        `json:"wallet_notes_started"`
}

// LoadBatches reads the batches that have run.
func LoadBatches(ctx context.Context, pool *pgxpool.Pool) ([]BatchRow, error) {
	rows, err := pool.Query(ctx, `select day, ranks, started_at, finished_at, started, wallet_notes from mandate.watchset_batch order by day`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (BatchRow, error) {
		var x BatchRow
		err := r.Scan(&x.Day, &x.Ranks, &x.StartedAt, &x.FinishedAt, &x.Started, &x.Wallet)
		return x, err
	})
}
