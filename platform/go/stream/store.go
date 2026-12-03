package stream

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MemStore keeps the newest rows in memory (a ring of Cap rows). Rows older
// than the ring are gone: a browser that reconnects after them gets what is
// left. For one process; use PGStore to share rows or keep them.
type MemStore struct {
	mu   sync.Mutex
	cap  int
	rows []Row
	next int64
	now  func() time.Time
}

// NewMemStore keeps up to capacity rows (1000 when capacity <= 0).
func NewMemStore(capacity int) *MemStore {
	if capacity <= 0 {
		capacity = 1000
	}
	return &MemStore{cap: capacity, now: time.Now}
}

func (m *MemStore) Append(_ context.Context, topic string, data json.RawMessage) (Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	row := Row{ID: m.next, Topic: topic, Data: append(json.RawMessage(nil), data...), At: m.now().UTC()}
	m.rows = append(m.rows, row)
	if len(m.rows) > m.cap {
		m.rows = append([]Row(nil), m.rows[len(m.rows)-m.cap:]...)
	}
	return row, nil
}

func (m *MemStore) After(_ context.Context, id int64, limit int) ([]Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := sort.Search(len(m.rows), func(i int) bool { return m.rows[i].ID > id })
	j := min(i+limit, len(m.rows))
	return append([]Row(nil), m.rows[i:j]...), nil
}

func (m *MemStore) Last(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.next, nil
}

// PGStore keeps rows in a Postgres table, stream_rows by default, created
// by the platform's base migrations (0002_stream.sql). An app that wants a
// separate stream per purpose creates another table of the same shape and
// names it in Table.
type PGStore struct {
	Pool  *pgxpool.Pool
	Table string
}

func (p PGStore) table() string {
	if p.Table == "" {
		return "stream_rows"
	}
	return pgx.Identifier{p.Table}.Sanitize()
}

// Append writes one row. Writers to the same table take turns under a
// transaction-scoped advisory lock, so ids commit in the order they are
// handed out: a reader whose cursor is at id N never later finds a committed
// row below N (with a bare bigserial, a slow writer holding id N-1 could
// commit after N and be skipped). The two-int lock form keeps clear of the
// migration runner's bigint lock.
func (p PGStore) Append(ctx context.Context, topic string, data json.RawMessage) (Row, error) {
	return p.append(ctx, topic, data, nil)
}

// append is Append with a hook run after the insert and before the commit
// (tests hold a writer open there).
func (p PGStore) append(ctx context.Context, topic string, data json.RawMessage, beforeCommit func()) (Row, error) {
	row := Row{Topic: topic, Data: data}
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('longtail.stream'), hashtext($1))`, p.table()); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into `+p.table()+` (topic, data) values ($1, $2) returning id, at`, topic, []byte(data)).Scan(&row.ID, &row.At); err != nil {
			return err
		}
		if beforeCommit != nil {
			beforeCommit()
		}
		return nil
	})
	return row, err
}

func (p PGStore) After(ctx context.Context, id int64, limit int) ([]Row, error) {
	rows, err := p.Pool.Query(ctx, `select id, topic, data, at from `+p.table()+` where id > $1 order by id limit $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		var b []byte
		if err := rows.Scan(&r.ID, &r.Topic, &b, &r.At); err != nil {
			return nil, err
		}
		r.Data = b
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p PGStore) Last(ctx context.Context) (int64, error) {
	var n int64
	err := p.Pool.QueryRow(ctx, `select coalesce(max(id), 0) from `+p.table()).Scan(&n)
	return n, err
}
