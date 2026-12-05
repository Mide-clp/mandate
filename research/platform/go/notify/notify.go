package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Window is how long a group stays open for more of the same: a burst of
// failed jobs inside an hour is one row with a count.
const Window = time.Hour

// CapPerHour is the most new rows one kind may open in a rolling hour;
// past it the rest fold into one "more" row for the kind, so a storm never
// buries the bell.
const CapPerHour = 10

// RecentPerGroup is how many of a group's newest entries its payload keeps.
const RecentPerGroup = 8

// N is one notification to write.
type N struct {
	Kind     Kind
	Severity Severity // empty: the kind's usual severity
	Title    string
	Body     string
	Href     string // a deep link into the console
	// What it is about: an asset (SubjectID) and the entity the console
	// opens (Entity, EntityID: "bundle" and its id).
	SubjectID string
	Entity    string
	EntityID  string
	// DedupeKey is unique while the row is open: a repeat updates the open
	// row instead of adding one. Empty: Key(kind, entity, entity id).
	DedupeKey string
	// GroupKey folds rows inside Window into one, counting; GroupNoun is
	// what the grouped body counts ("jobs failed").
	GroupKey  string
	GroupNoun string
	// Condition marks a row that stays open while a condition holds (the
	// minute sweep): a repeat refreshes its words without counting or
	// marking it unread again; Resolve closes it when the condition clears.
	Condition     bool
	SourceAlertID string
	Payload       map[string]any
	ExpiresAt     *time.Time
	At            time.Time
}

// Result says what Notify did.
type Result struct {
	ID      string
	Created bool // a new row, not an update of an open one
	Count   int
	Skipped bool // nothing written (an unknown kind, or no words)
}

// Key is the dedupe key for a kind and the parts that make it unique.
func Key(k Kind, parts ...string) string {
	return string(k) + ":" + strings.Join(parts, ":")
}

// Notify writes n: a new row, or an update of the open row with the same
// dedupe key or group. Credentials are redacted from the words first.
func Notify(ctx context.Context, pool *pgxpool.Pool, n N) (Result, error) {
	info, ok := InfoOf(n.Kind)
	if !ok {
		return Result{Skipped: true}, fmt.Errorf("notify: unknown kind %q", n.Kind)
	}
	n.Title = strings.TrimSpace(clients.RedactText(n.Title))
	n.Body = strings.TrimSpace(clients.RedactText(n.Body))
	if n.Title == "" {
		return Result{Skipped: true}, nil
	}
	if n.Severity == "" || !ValidSeverity(string(n.Severity)) {
		n.Severity = info.Severity
	}
	if n.DedupeKey == "" {
		n.DedupeKey = Key(n.Kind, n.Entity, n.EntityID)
	}
	if n.At.IsZero() {
		n.At = time.Now()
	}
	n.At = n.At.UTC()
	if n.Payload == nil {
		n.Payload = map[string]any{}
	} else if p, ok := clients.RedactValue(n.Payload).(map[string]any); ok {
		n.Payload = p
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a committed tx ignores it
	// one writer per kind at a time, so the group and the cap count agree
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('notify:' || $1))`, string(n.Kind)); err != nil {
		return Result{}, err
	}
	res, err := write(ctx, tx, n, info)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	if res.ID != "" && (res.Created || !n.Condition) {
		events.EmitAs(ctx, pool, events.ActorMandate, "", "notification.created", "notification", res.ID,
			map[string]any{"kind": string(n.Kind), "severity": string(n.Severity), "count": res.Count})
	}
	return res, nil
}

func write(ctx context.Context, tx pgx.Tx, n N, info Info) (Result, error) {
	var sub, ent, eid, src, href any
	if n.SubjectID != "" {
		sub = n.SubjectID
	}
	if n.Entity != "" {
		ent = n.Entity
	}
	if n.EntityID != "" {
		eid = n.EntityID
	}
	if n.SourceAlertID != "" {
		src = n.SourceAlertID
	}
	if n.Href != "" {
		href = n.Href
	}
	const open = `acted_at is null and resolved_at is null`

	if n.Condition {
		// the sweep resolves only what it opened (ResolveOthers reads this)
		n.Payload["condition"] = string(n.Kind)
		var r Result
		err := tx.QueryRow(ctx, `insert into notifications (kind, severity, title, body, href, subject_id, entity, entity_id, dedupe_key,
				first_at, last_at, payload, expires_at, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10, $11, $12, $10)
			on conflict (dedupe_key) where `+open+` do update set title = excluded.title, body = excluded.body,
				href = coalesce(excluded.href, notifications.href), severity = excluded.severity, payload = excluded.payload
			returning id::text, (xmax = 0), count`,
			string(n.Kind), string(n.Severity), n.Title, n.Body, href, sub, ent, eid, n.DedupeKey, n.At, n.Payload, n.ExpiresAt).Scan(&r.ID, &r.Created, &r.Count)
		return r, err
	}

	// a repeat of the open row with this key: count it and show it again
	if r, ok, err := bump(ctx, tx, `dedupe_key = $1 and `+open+` and $2::timestamptz is not null`, n.DedupeKey, n, n.Title, ""); err != nil || ok {
		return r, err
	}
	// more of an open group inside the window
	if n.GroupKey != "" {
		if r, ok, err := bump(ctx, tx, `group_key = $1 and `+open+` and first_at > $2::timestamptz - interval '1 hour'`, n.GroupKey, n, "", n.GroupNoun); err != nil || ok {
			return r, err
		}
	}
	// the rolling cap: past it, fold into the kind's one "more" row
	var recent int
	if err := tx.QueryRow(ctx, `select count(*) from notifications where kind = $1 and created_at > $2::timestamptz - interval '1 hour'
		and coalesce(group_key, '') not like 'cap:%'`, string(n.Kind), n.At).Scan(&recent); err != nil {
		return Result{}, err
	}
	if recent >= CapPerHour {
		capKey := "cap:" + string(n.Kind)
		latest := n.Title
		more := n
		more.Body = latest
		if r, ok, err := bump(ctx, tx, `group_key = $1 and `+open+` and first_at > $2::timestamptz - interval '1 hour'`, capKey, more, "", "more"); err != nil || ok {
			return r, err
		}
		n.GroupKey = capKey
		n.DedupeKey = fmt.Sprintf("%s:%d", capKey, n.At.UnixNano())
		n.Body = "1 more in the last hour, latest: " + latest
		n.Title = info.Label
		n.SubjectID, sub, ent, eid = "", nil, nil, nil
	}
	var group any
	if n.GroupKey != "" {
		group = n.GroupKey
		latest := n.Body
		if latest == "" {
			latest = n.Title
		}
		n.Payload["recent"] = []any{map[string]any{"at": n.At, "text": latest}}
	}
	var r Result
	err := tx.QueryRow(ctx, `insert into notifications (kind, severity, title, body, href, subject_id, entity, entity_id, dedupe_key, group_key,
			first_at, last_at, source_alert_id, payload, expires_at, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11, $12, $13, $14, $11)
		on conflict (dedupe_key) where `+open+` do nothing returning id::text, count`,
		string(n.Kind), string(n.Severity), n.Title, n.Body, href, sub, ent, eid, n.DedupeKey, group, n.At, src, n.Payload, n.ExpiresAt).Scan(&r.ID, &r.Count)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{Skipped: true}, nil
	}
	r.Created = err == nil
	return r, err
}

// bump adds one to the open row matching where ($1 the key, $2 the time)
// and marks it unread. A group's body becomes "N <noun> in the last hour,
// latest: <words>"; a plain repeat takes the new words.
func bump(ctx context.Context, tx pgx.Tx, where, arg string, n N, title, noun string) (Result, bool, error) {
	var id string
	var count int
	var old map[string]any
	err := tx.QueryRow(ctx, `select id::text, count, payload from notifications where `+where+` order by first_at desc limit 1 for update`, arg, n.At).Scan(&id, &count, &old)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	count++
	body := n.Body
	if noun != "" {
		latest := n.Body
		if latest == "" {
			latest = n.Title
		}
		body = fmt.Sprintf("%d %s in the last hour, latest: %s", count, noun, latest)
	}
	var t any
	if title != "" {
		t = title
	}
	// a group keeps its newest few entries, so the page can open it
	payload := map[string]any{}
	for k, v := range n.Payload {
		payload[k] = v
	}
	if noun != "" {
		latest := n.Body
		if latest == "" {
			latest = n.Title
		}
		recent := []any{map[string]any{"at": n.At, "text": latest}}
		if prev, ok := old["recent"].([]any); ok {
			recent = append(recent, prev...)
		}
		if len(recent) > RecentPerGroup {
			recent = recent[:RecentPerGroup]
		}
		payload["recent"] = recent
	}
	_, err = tx.Exec(ctx, `update notifications set count = $2, last_at = greatest(last_at, $3), body = $4, title = coalesce($5, title),
		severity = case when $6 = 'needs_you' then 'needs_you' else severity end, payload = $7, read_at = null where id = $1`,
		id, count, n.At, body, t, string(n.Severity), payload)
	return Result{ID: id, Count: count}, err == nil, err
}

// Resolve closes the open row with this dedupe key: its condition cleared.
// It returns whether a row was closed.
func Resolve(ctx context.Context, pool *pgxpool.Pool, dedupeKey string) (bool, error) {
	var id string
	err := pool.QueryRow(ctx, `update notifications set resolved_at = now() where dedupe_key = $1 and acted_at is null and resolved_at is null
		returning id::text`, dedupeKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	events.EmitAs(ctx, pool, events.ActorMandate, "", "notification.resolved", "notification", id, map[string]any{"dedupe_key": dedupeKey})
	return true, nil
}

// ResolveOthers closes every open condition row a kind's sweep opened
// whose dedupe key is not in keep: those conditions cleared. Rows written
// as events (not conditions) are never touched.
func ResolveOthers(ctx context.Context, pool *pgxpool.Pool, k Kind, keep []string) (int, error) {
	if keep == nil {
		keep = []string{}
	}
	return resolve(ctx, pool, k, `payload->>'condition' = $1 and not (dedupe_key = any($2))`, string(k), keep)
}

// ResolveMatching closes the open rows of a kind that match cond (SQL over
// the notifications row; $1 is the kind, the args follow from $2).
func ResolveMatching(ctx context.Context, pool *pgxpool.Pool, k Kind, cond string, args ...any) (int, error) {
	return resolve(ctx, pool, k, `kind = $1 and (`+cond+`)`, append([]any{string(k)}, args...)...)
}

func resolve(ctx context.Context, pool *pgxpool.Pool, k Kind, where string, args ...any) (int, error) {
	rows, err := pool.Query(ctx, `update notifications set resolved_at = now() where acted_at is null and resolved_at is null and `+where+`
		returning id::text`, args...)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	if len(ids) > 0 {
		events.EmitAs(ctx, pool, events.ActorMandate, "", "notification.resolved", "notification", ids[0], map[string]any{"kind": string(k), "count": len(ids)})
	}
	return len(ids), nil
}

// IsOpen reports whether a row with this dedupe key is open.
func IsOpen(ctx context.Context, pool *pgxpool.Pool, dedupeKey string) bool {
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from notifications where dedupe_key = $1 and acted_at is null and resolved_at is null`, dedupeKey).Scan(&n)
	return n > 0
}

// FYIDays is how long a read FYI row is kept.
const FYIDays = 30

// Prune removes what keep_notifications_days allows: read FYI rows after
// FYIDays (or days, when shorter), everything else after days, and expired
// rows; an unread row that needs you is never removed. It returns the rows
// removed.
func Prune(ctx context.Context, pool *pgxpool.Pool, days int) (int64, error) {
	if days <= 0 {
		return 0, nil
	}
	const keep = `not (severity = 'needs_you' and read_at is null)`
	var total int64
	for _, q := range []struct {
		sql  string
		days int
	}{
		{`delete from notifications where severity = 'fyi' and (read_at is not null or acted_at is not null or resolved_at is not null)
			and last_at < now() - make_interval(days => $1)`, min(FYIDays, days)},
		{`delete from notifications where last_at < now() - make_interval(days => $1) and ` + keep, days},
		{`delete from notifications where expires_at is not null and expires_at < now() and $1::int > 0 and ` + keep, days},
	} {
		tag, err := pool.Exec(ctx, q.sql, q.days)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}
