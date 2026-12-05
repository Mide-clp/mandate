package snapshot

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// data is the committed snapshot (mandate snapshot export
// internal/snapshot/data).
//
//go:embed data
var data embed.FS

// Embedded is the snapshot built into this binary.
func Embedded() (*Snapshot, error) {
	sub, err := fs.Sub(data, "data")
	if err != nil {
		return nil, err
	}
	return Read(sub)
}

// Read reads a snapshot directory: snapshot.json and its answers.
func Read(fsys fs.FS) (*Snapshot, error) {
	b, err := fs.ReadFile(fsys, "snapshot.json")
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("snapshot.json: %w", err)
	}
	if s.Format != Format {
		return nil, fmt.Errorf("snapshot format %d; this copy reads format %d", s.Format, Format)
	}
	if _, err := time.Parse("2006-01-02", s.TakenOn); err != nil {
		return nil, fmt.Errorf("snapshot.json: taken_on: %w", err)
	}
	for i := range s.Answers {
		a := &s.Answers[i]
		if !hashName.MatchString(a.Hash) {
			return nil, fmt.Errorf("snapshot.json: an answer has no hash")
		}
		if a.Pruned {
			continue
		}
		body, err := fs.ReadFile(fsys, path.Clean(answerPath(a.Hash)))
		if err != nil {
			return nil, err
		}
		if n := len(body); n > 0 && body[n-1] == '\n' {
			body = body[:n-1]
		}
		a.Body = body
	}
	return &s, nil
}

// Info is the snapshot loaded in this database, if any.
type Info struct {
	Loaded  bool
	TakenOn time.Time
	About   string
}

// Line is what a page showing the snapshot says, once.
func (i Info) Line() string { return i.About + " " + NoKeys }

// State reads whether a snapshot is loaded and the day it was taken.
func State(ctx context.Context, pool *pgxpool.Pool) (Info, error) {
	var i Info
	err := pool.QueryRow(ctx, `select taken_on, about from mandate.snapshot`).Scan(&i.TakenOn, &i.About)
	if errors.Is(err, pgx.ErrNoRows) {
		return Info{}, nil
	}
	if err != nil {
		return Info{}, err
	}
	i.Loaded, i.TakenOn = true, i.TakenOn.UTC()
	return i, nil
}

// emptySQL is true when this database has no notes, watch set or snapshot
// of its own: the only state a snapshot is loaded into.
const emptySQL = `select not (exists (select 1 from mandate.snapshot)
	or exists (select 1 from mandate.analyst_note) or exists (select 1 from mandate.analyst_fact)
	or exists (select 1 from mandate.analyst_condition) or exists (select 1 from mandate.analyst_reading)
	or exists (select 1 from mandate.analyst_grade) or exists (select 1 from mandate.watchset)
	or exists (select 1 from mandate.watchset_coin) or exists (select 1 from mandate.watchset_batch)
	or exists (select 1 from mandate.watchset_dropped))`

// Load puts s into the database, read-only and marked as a snapshot, when
// the notes' and watch set's tables are empty. It returns false, and
// changes nothing, when they are not (a second load does nothing).
func Load(ctx context.Context, pool *pgxpool.Pool, s *Snapshot) (bool, error) {
	if s == nil || s.Format != Format {
		return false, errors.New("no snapshot of a format this copy reads")
	}
	takenOn, err := time.Parse("2006-01-02", s.TakenOn)
	if err != nil {
		return false, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	// one loader at a time; the snapshot row's key stops a second
	if _, err := tx.Exec(ctx, `lock table mandate.snapshot in exclusive mode`); err != nil {
		return false, err
	}
	var empty bool
	if err := tx.QueryRow(ctx, emptySQL).Scan(&empty); err != nil {
		return false, err
	}
	if !empty {
		return false, nil
	}
	for _, a := range s.Answers {
		var body []byte
		if !a.Pruned {
			body = a.Body
		}
		if _, err := tx.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded, snapshot)
			values ($1, $2, $3, $4, $5, $6, $7, '', $8, $9, true) on conflict (hash) do nothing`,
			a.Hash, a.Source, a.URL, a.Endpoint, a.Status, a.FetchedAt, len(body), body, a.Recorded); err != nil {
			return false, fmt.Errorf("answer %s: %w", a.Hash, err)
		}
	}
	// facts before the notes that list them, conditions, readings, results
	for _, name := range []string{"watchset", "watchset_coin", "watchset_dropped", "watchset_batch",
		"analyst_fact", "analyst_note", "analyst_condition", "analyst_reading", "analyst_grade"} {
		t := tableNamed(name)
		rows := *s.Tables.rows(name)
		if len(rows) == 0 {
			continue
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return false, err
		}
		cols, vals, over := t.cols, t.cols, ""
		if t.marked {
			cols += ", snapshot"
			vals += ", true"
		}
		if t.identity {
			over = " overriding system value"
		}
		q := fmt.Sprintf(`insert into mandate.%s (%s)%s select %s from jsonb_populate_recordset(null::mandate.%s, $1::jsonb)`, name, cols, over, vals, name)
		if _, err := tx.Exec(ctx, q, string(raw)); err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		if t.identity {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`select setval(pg_get_serial_sequence('mandate.%s', 'id'), (select max(id) from mandate.%s))`, name, name)); err != nil {
				return false, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	var wallet []byte
	if s.Wallet != nil {
		if err := s.Wallet.check(); err != nil {
			return false, err
		}
		if wallet, err = json.Marshal(s.Wallet); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `insert into mandate.snapshot (taken_on, about, format, notes, sample_wallet) values ($1, $2, $3, $4, $5::jsonb)`,
		takenOn, s.About, s.Format, len(s.Tables.Notes), nullJSON(wallet)); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func nullJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// Sample is the loaded snapshot's sample wallet and the snapshot, or nil
// when no snapshot is loaded or it has none.
func Sample(ctx context.Context, pool *pgxpool.Pool) (*SampleWallet, Info, error) {
	var i Info
	var raw []byte
	err := pool.QueryRow(ctx, `select taken_on, about, sample_wallet::text from mandate.snapshot`).Scan(&i.TakenOn, &i.About, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, Info{}, nil
	}
	if err != nil {
		return nil, Info{}, err
	}
	i.Loaded, i.TakenOn = true, i.TakenOn.UTC()
	if raw == nil {
		return nil, i, nil
	}
	var w SampleWallet
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, i, err
	}
	return &w, i, nil
}

// Unload removes a loaded snapshot: its notes (with their conditions,
// readings and results), facts, watch set and the answers nothing else
// uses. It returns false when none was loaded.
func Unload(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	tag, err := tx.Exec(ctx, `delete from mandate.snapshot`)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	for _, q := range []string{
		`delete from mandate.analyst_note where snapshot`,
		`delete from mandate.analyst_fact where snapshot`,
		`delete from mandate.watchset where snapshot`,
		`delete from mandate.watchset_coin where snapshot`,
		`delete from mandate.watchset_dropped where snapshot`,
		`delete from mandate.watchset_batch where snapshot`,
		`delete from mandate.response r where r.snapshot
			and not exists (select 1 from mandate.fact f where f.response_hash = r.hash)
			and not exists (select 1 from mandate.analyst_fact f where f.response_hash = r.hash)
			and not exists (select 1 from mandate.collect_reading c where c.response_hash = r.hash)
			and not exists (select 1 from mandate.analyst_grade g where g.token_response_hash = r.hash or g.bench_response_hash = r.hash)`,
		`update mandate.response set snapshot = false where snapshot`,
	} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return false, err
		}
	}
	return true, tx.Commit(ctx)
}

func tableNamed(name string) table {
	for _, t := range tables {
		if t.name == name {
			return t
		}
	}
	panic("snapshot: no table " + name)
}
