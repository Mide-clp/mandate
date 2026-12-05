package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Options are what the routes need from packages notify must not import.
type Options struct {
	// SyncExternal writes the alert_events setting when a kind it governs
	// changes its external switch, so the setting and the Notify me grid
	// never disagree. nil skips it (tests).
	SyncExternal func(ctx context.Context, event string, on bool) error
}

// RegisterRoutes mounts the notification feed, its count, the read and
// done writes (one, many, or all under the filters), and the prefs. Every write is behind the core's write rule.
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard, o Options) {
	a := &api{pool: pool, o: o}
	mux.HandleFunc("GET /api/notifications", a.list)
	mux.HandleFunc("GET /api/notifications/count", a.count)
	mux.HandleFunc("POST /api/notifications/read-all", guard.Wrap(a.readAll))
	mux.HandleFunc("POST /api/notifications/bulk", guard.Wrap(a.bulk))
	mux.HandleFunc("POST /api/notifications/{id}/read", guard.Wrap(a.read))
	mux.HandleFunc("POST /api/notifications/{id}/done", guard.Wrap(a.done))
	mux.HandleFunc("GET /api/notification-prefs", a.getPrefs)
	mux.HandleFunc("PUT /api/notification-prefs", guard.Wrap(a.putPrefs))
}

type api struct {
	pool *pgxpool.Pool
	o    Options
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// Row is one notification as the console reads it.
type Row struct {
	ID            string         `json:"id"`
	Seq           int64          `json:"seq"`
	Kind          string         `json:"kind"`
	KindLabel     string         `json:"kind_label"`
	Severity      string         `json:"severity"`
	Title         string         `json:"title"`
	Body          string         `json:"body"`
	Href          *string        `json:"href"`
	SubjectID     *string        `json:"subject_id"`
	SubjectLabel  *string        `json:"subject_label"`
	Entity        *string        `json:"entity"`
	EntityID      *string        `json:"entity_id"`
	GroupKey      *string        `json:"group_key"`
	Count         int            `json:"count"`
	FirstAt       time.Time      `json:"first_at"`
	LastAt        time.Time      `json:"last_at"`
	ReadAt        *time.Time     `json:"read_at"`
	ActedAt       *time.Time     `json:"acted_at"`
	ResolvedAt    *time.Time     `json:"resolved_at"`
	SourceAlertID *string        `json:"source_alert_id"`
	Payload       map[string]any `json:"payload"`
	// App is the app that wrote the row (research or meme); Scope is where
	// the platform's Notification Center files it: meme, platform (a
	// research row of a platform kind, PlatformKinds) or research.
	App   string `json:"app"`
	Scope string `json:"scope"`
}

// Filter is the shared query of the list and read-all.
type Filter struct {
	Severities []string
	Kinds      []string
	State      string // all (default), unread, open (not done or resolved)
	Subject    string
	List       string // a watchlist id: its coins only
	Before     int64  // seq, for the next page
	From, To   *time.Time
	Bell       bool // the bell's drawer: needs you first, unread, no fyi
	Limit      int
	App        string // research (the default, also when empty), meme or all
	// Scopes narrows to the Notification Center's groups (research, meme,
	// platform; any of them). Set, it reads every app's rows (App is all).
	Scopes []string
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ParseFilter reads the filter from a query string.
func ParseFilter(q map[string][]string) (Filter, error) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	f := Filter{Severities: splitList(get("severity")), Kinds: splitList(get("kind")), State: get("state"), Subject: get("subject"),
		List: get("list"), Bell: get("bell") == "1" || get("bell") == "true", Limit: 50}
	app, err := events.ParseApp(get("app"))
	if err != nil {
		return f, err
	}
	f.App = app
	for _, sc := range splitList(get("scope")) {
		if !ValidScope(sc) {
			return f, fmt.Errorf("scope must be research, meme or platform")
		}
		f.Scopes = append(f.Scopes, sc)
	}
	if len(f.Scopes) > 0 {
		f.App = events.AppAll
	}
	for _, s := range f.Severities {
		if !ValidSeverity(s) {
			return f, fmt.Errorf("severity must be needs_you, worth_knowing or fyi")
		}
	}
	for _, k := range f.Kinds {
		if !Valid(Kind(k)) {
			return f, fmt.Errorf("there is no notification kind %q", k)
		}
	}
	switch f.State {
	case "", "all", "unread", "open":
	default:
		return f, fmt.Errorf("state must be unread, open or all")
	}
	if v := get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return f, fmt.Errorf("before must be a sequence number")
		}
		f.Before = n
	}
	for _, d := range []struct {
		k string
		p **time.Time
		e bool
	}{{"from", &f.From, false}, {"to", &f.To, true}} {
		v := get(d.k)
		if v == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			if t, err = time.Parse(time.RFC3339, v); err != nil {
				return f, fmt.Errorf("%s must be a date (2006-01-02)", d.k)
			}
		} else if d.e {
			t = t.Add(24 * time.Hour) // to is the whole day
		}
		*d.p = &t
	}
	if v := get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = min(n, 200)
		}
	}
	if f.Bell {
		f.State = "unread"
		if len(f.Severities) == 0 {
			f.Severities = []string{string(NeedsYou), string(WorthKnowing)}
		}
		if get("limit") == "" {
			f.Limit = 20
		}
	}
	return f, nil
}

// where builds the shared conditions; in_app off hides a kind everywhere.
func (f Filter) where(alias string) (string, []any) {
	c := []string{`coalesce((select p.in_app from notification_prefs p where p.kind = ` + alias + `.kind), true)`, events.AppWhere(alias, f.App)}
	var args []any
	add := func(sql string, v any) {
		args = append(args, v)
		c = append(c, strings.ReplaceAll(sql, "?", "$"+strconv.Itoa(len(args))))
	}
	if len(f.Scopes) > 0 {
		var or []string
		for _, sc := range f.Scopes {
			or = append(or, scopeWhere(alias, sc))
		}
		c = append(c, "("+strings.Join(or, " or ")+")")
	}
	if len(f.Severities) > 0 {
		add(alias+`.severity = any(?)`, f.Severities)
	}
	if len(f.Kinds) > 0 {
		add(alias+`.kind = any(?)`, f.Kinds)
	}
	switch f.State {
	case "unread":
		c = append(c, alias+`.read_at is null and `+alias+`.acted_at is null and `+alias+`.resolved_at is null`)
	case "open":
		c = append(c, alias+`.acted_at is null and `+alias+`.resolved_at is null`)
	}
	if f.Subject != "" {
		add(alias+`.subject_id::text = ?`, f.Subject)
	}
	if f.List != "" {
		add(alias+`.subject_id in (select wi.subject_id from watchlist_items wi where wi.watchlist_id::text = ?)`, f.List)
	}
	if f.Before > 0 {
		add(alias+`.seq < ?`, f.Before)
	}
	if f.From != nil {
		add(alias+`.last_at >= ?`, *f.From)
	}
	if f.To != nil {
		add(alias+`.last_at < ?`, *f.To)
	}
	return strings.Join(c, " and "), args
}

// List reads one page of rows.
func List(ctx context.Context, pool *pgxpool.Pool, f Filter) ([]Row, error) {
	where, args := f.where("n")
	order := `n.seq desc`
	if f.Bell {
		order = `case n.severity when 'needs_you' then 0 when 'worth_knowing' then 1 else 2 end, n.last_at desc, n.seq desc`
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, err := pool.Query(ctx, `select n.id::text, n.seq, n.kind, n.severity, n.title, n.body, n.href, n.subject_id::text,
			coalesce(s.symbol, s.name, s.identifier), n.entity, n.entity_id, n.group_key, n.count, n.first_at, n.last_at,
			n.read_at, n.acted_at, n.resolved_at, n.source_alert_id::text, n.payload, n.app
		from notifications n left join subjects s on s.id = n.subject_id
		where `+where+` order by `+order+` limit `+strconv.Itoa(limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.Seq, &r.Kind, &r.Severity, &r.Title, &r.Body, &r.Href, &r.SubjectID, &r.SubjectLabel, &r.Entity, &r.EntityID,
			&r.GroupKey, &r.Count, &r.FirstAt, &r.LastAt, &r.ReadAt, &r.ActedAt, &r.ResolvedAt, &r.SourceAlertID, &r.Payload, &r.App); err != nil {
			return nil, err
		}
		r.Scope = ScopeOf(r.App, Kind(r.Kind))
		if i, ok := InfoOf(Kind(r.Kind)); ok {
			r.KindLabel = i.Label
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *api) list(w http.ResponseWriter, r *http.Request) {
	f, err := ParseFilter(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := List(r.Context(), a.pool, f)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var next *int64
	if !f.Bell && len(rows) == f.Limit && len(rows) > 0 {
		s := rows[len(rows)-1].Seq
		next = &s
	}
	out := map[string]any{"rows": rows, "next_before": next}
	if !f.Bell {
		m, err := Match(r.Context(), a.pool, f)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out["matching"] = m
	}
	writeJSON(w, http.StatusOK, out)
}

// Matching is what the filters match on every page, not the loaded rows: the
// page's Select all matching and its Mark all read confirm read it. MaxSeq is
// the newest row, so a selection of everything matching can be pinned to the
// rows that existed when it was made.
type Matching struct {
	Total  int   `json:"total"`
	Unread int   `json:"unread"`
	Open   int   `json:"open"`
	MaxSeq int64 `json:"max_seq"`
}

// Match counts every row the filter matches, ignoring the page cursor.
func Match(ctx context.Context, pool *pgxpool.Pool, f Filter) (Matching, error) {
	f.Before, f.Bell = 0, false
	where, args := f.where("n")
	var m Matching
	err := pool.QueryRow(ctx, `select count(*),
			count(*) filter (where n.read_at is null and n.acted_at is null and n.resolved_at is null),
			count(*) filter (where n.acted_at is null and n.resolved_at is null),
			coalesce(max(n.seq), 0)
		from notifications n where `+where, args...).Scan(&m.Total, &m.Unread, &m.Open, &m.MaxSeq)
	return m, err
}

// Counts is the bell: unread needs you plus worth knowing, and the most
// severe unread. fyi is counted for the page only.
type Counts struct {
	Unread       int     `json:"unread"`
	NeedsYou     int     `json:"needs_you"`
	WorthKnowing int     `json:"worth_knowing"`
	FYI          int     `json:"fyi"`
	Top          *string `json:"top"`
	// ByApp is Unread per Notification Center group (research, meme,
	// platform), counted only when the count covers every app.
	ByApp map[string]int `json:"by_app,omitempty"`
}

// Count reads the bell's numbers for the research app's rows.
func Count(ctx context.Context, pool *pgxpool.Pool) (Counts, error) {
	return CountApp(ctx, pool, events.AppResearch)
}

// CountApp reads the bell's numbers for one app's rows (research, meme or
// all, as events.ParseApp returns them).
func CountApp(ctx context.Context, pool *pgxpool.Pool, app string) (Counts, error) {
	var c Counts
	err := pool.QueryRow(ctx, `select count(*) filter (where severity = 'needs_you'), count(*) filter (where severity = 'worth_knowing'),
			count(*) filter (where severity = 'fyi')
		from notifications n where read_at is null and acted_at is null and resolved_at is null and `+events.AppWhere("n", app)+`
		and coalesce((select p.in_app from notification_prefs p where p.kind = n.kind), true)`).Scan(&c.NeedsYou, &c.WorthKnowing, &c.FYI)
	if err != nil {
		return c, err
	}
	c.Unread = c.NeedsYou + c.WorthKnowing
	if app == events.AppAll {
		c.ByApp = map[string]int{}
		var r, m, p int
		err = pool.QueryRow(ctx, `select count(*) filter (where `+scopeWhere("n", ScopeResearch)+`),
				count(*) filter (where `+scopeWhere("n", ScopeMeme)+`), count(*) filter (where `+scopeWhere("n", ScopePlatform)+`)
			from notifications n where read_at is null and acted_at is null and resolved_at is null and severity in ('needs_you', 'worth_knowing')
			and coalesce((select p.in_app from notification_prefs p where p.kind = n.kind), true)`).Scan(&r, &m, &p)
		c.ByApp[ScopeResearch], c.ByApp[ScopeMeme], c.ByApp[ScopePlatform] = r, m, p
	}
	switch {
	case c.NeedsYou > 0:
		s := string(NeedsYou)
		c.Top = &s
	case c.WorthKnowing > 0:
		s := string(WorthKnowing)
		c.Top = &s
	}
	return c, err
}

func (a *api) count(w http.ResponseWriter, r *http.Request) {
	app, err := events.ParseApp(r.URL.Query().Get("app"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := CountApp(r.Context(), a.pool, app)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// MarkRead marks one row read; false when there is no such row.
func MarkRead(ctx context.Context, pool *pgxpool.Pool, id string) (bool, error) {
	tag, err := pool.Exec(ctx, `update notifications set read_at = coalesce(read_at, now()) where id::text = $1`, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	events.EmitAs(ctx, pool, events.ActorYou, "", "notification.read", "notification", id, map[string]any{"actor": "console"})
	return true, nil
}

// MarkAllRead marks every unread row the filter matches read, on every page:
// the cursor is dropped, so it reaches past the rows the console has loaded.
func MarkAllRead(ctx context.Context, pool *pgxpool.Pool, f Filter) (int64, error) {
	f.Before, f.Bell, f.State = 0, false, "unread"
	where, args := f.where("n")
	tag, err := pool.Exec(ctx, `update notifications n set read_at = now() where `+where, args...)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() > 0 {
		events.EmitAs(ctx, pool, events.ActorYou, "", "notification.read", "notification", "all", map[string]any{"actor": "console", "count": tag.RowsAffected()})
	}
	return tag.RowsAffected(), nil
}

// Done marks one row acted on (and read), and acknowledges the alert it
// came from, so the alert list and the notifications agree.
func Done(ctx context.Context, pool *pgxpool.Pool, id string) (bool, error) {
	var src *string
	err := pool.QueryRow(ctx, `update notifications set acted_at = coalesce(acted_at, now()), read_at = coalesce(read_at, now())
		where id::text = $1 returning source_alert_id::text`, id).Scan(&src)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if src != nil {
		if _, err := pool.Exec(ctx, `update alerts set acknowledged_at = coalesce(acknowledged_at, now()) where id::text = $1`, *src); err != nil {
			return true, err
		}
	}
	events.EmitAs(ctx, pool, events.ActorYou, "", "notification.read", "notification", id, map[string]any{"actor": "console", "done": true})
	return true, nil
}

// BulkCap is the most ids one bulk write takes.
const BulkCap = 500

// Bulk marks many rows read or done in one statement and emits one
// notification.read event for all of them. It takes either ids or a filter
// (Select all matching: every page under the filters, pinned by its Before to
// the rows that existed when the selection was made). Done acknowledges the
// alerts behind the rows, as Done does. It returns how many rows changed;
// rows already read (or done) are left as they were and not counted.
func Bulk(ctx context.Context, pool *pgxpool.Pool, action string, ids []string, f *Filter) (int64, error) {
	if action != "read" && action != "done" {
		return 0, fmt.Errorf("action must be read or done")
	}
	var where string
	var args []any
	if f != nil {
		g := *f
		g.Bell = false
		g.State = "unread"
		if action == "done" {
			g.State = "open"
		}
		where, args = g.where("n")
	} else {
		if len(ids) == 0 {
			return 0, nil
		}
		args = []any{ids}
		where = `n.id::text = any($1) and n.read_at is null`
		if action == "done" {
			where = `n.id::text = any($1) and n.acted_at is null`
		}
	}
	set := `read_at = now()`
	if action == "done" {
		set = `acted_at = now(), read_at = coalesce(n.read_at, now())`
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `update notifications n set `+set+` where `+where+` returning n.source_alert_id::text`, args...)
	if err != nil {
		return 0, err
	}
	var n int64
	var alerts []string
	for rows.Next() {
		var src *string
		if err := rows.Scan(&src); err != nil {
			rows.Close()
			return 0, err
		}
		n++
		if src != nil {
			alerts = append(alerts, *src)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if action == "done" && len(alerts) > 0 {
		if _, err := tx.Exec(ctx, `update alerts set acknowledged_at = coalesce(acknowledged_at, now()) where id::text = any($1)`, alerts); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if n > 0 {
		events.EmitAs(ctx, pool, events.ActorYou, "", "notification.read", "notification", "bulk",
			map[string]any{"actor": "console", "count": n, "action": action, "done": action == "done"})
	}
	return n, nil
}

// DoneForAlert marks the notification copied from an alert done (the
// alert was acknowledged on its own route).
func DoneForAlert(ctx context.Context, pool *pgxpool.Pool, alertID string) {
	var id string
	if pool.QueryRow(ctx, `update notifications set acted_at = coalesce(acted_at, now()), read_at = coalesce(read_at, now())
		where source_alert_id::text = $1 and acted_at is null returning id::text`, alertID).Scan(&id) == nil {
		events.EmitAs(ctx, pool, events.ActorYou, "", "notification.read", "notification", id, map[string]any{"actor": "console", "done": true})
	}
}

func validID(id string) bool { return len(id) == 36 && strings.Count(id, "-") == 4 }

func (a *api) read(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "notification not found")
		return
	}
	ok, err := MarkRead(r.Context(), a.pool, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "notification not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "read": true})
}

func (a *api) done(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "notification not found")
		return
	}
	ok, err := Done(r.Context(), a.pool, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "notification not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "done": true})
}

func (a *api) readAll(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// the same filters may come as a JSON body
	if r.Body != nil && r.ContentLength != 0 {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			mergeQuery(q, body)
		}
	}
	f, err := ParseFilter(q)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	n, err := MarkAllRead(r.Context(), a.pool, f)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"read": n})
}

// mergeQuery sets the filter keys of a JSON body on q, as the query string
// would carry them (a list joined with commas).
func mergeQuery(q url.Values, body map[string]any) {
	for k, v := range body {
		switch x := v.(type) {
		case string:
			q.Set(k, x)
		case []any:
			var parts []string
			for _, p := range x {
				parts = append(parts, fmt.Sprint(p))
			}
			q.Set(k, strings.Join(parts, ","))
		case bool:
			q.Set(k, strconv.FormatBool(x))
		case float64:
			q.Set(k, strconv.FormatInt(int64(x), 10))
		}
	}
}

// BulkBody is POST /api/notifications/bulk: ids (at most BulkCap) or a
// filter (the list's query keys; before pins it to the rows that existed),
// never both, and the action.
type BulkBody struct {
	IDs    []string       `json:"ids"`
	Filter map[string]any `json:"filter"`
	Action string         `json:"action"`
}

func (a *api) bulk(w http.ResponseWriter, r *http.Request) {
	var b BulkBody
	if r.Body == nil || json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, http.StatusBadRequest, `body must be {ids: [...], action: "read" or "done"}`)
		return
	}
	if b.Action != "read" && b.Action != "done" {
		writeErr(w, http.StatusBadRequest, "action must be read or done")
		return
	}
	if (len(b.IDs) > 0) == (b.Filter != nil) {
		writeErr(w, http.StatusBadRequest, "send ids or a filter, not both and not neither")
		return
	}
	var f *Filter
	var ids []string
	if b.Filter != nil {
		q := url.Values{}
		mergeQuery(q, b.Filter)
		pf, err := ParseFilter(q)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		f = &pf
	} else {
		if len(b.IDs) > BulkCap {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("at most %d notifications at a time; this sent %d", BulkCap, len(b.IDs)))
			return
		}
		seen := map[string]bool{}
		for _, id := range b.IDs {
			if !validID(id) {
				writeErr(w, http.StatusBadRequest, fmt.Sprintf("%q is not a notification id", id))
				return
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	n, err := Bulk(r.Context(), a.pool, b.Action, ids, f)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{"action": b.Action, "count": n}
	if f == nil {
		out["requested"] = len(ids)
	}
	writeJSON(w, http.StatusOK, out)
}

// Pref is one kind in the Notify me grid.
type Pref struct {
	Info
	InApp    bool `json:"in_app"`
	External bool `json:"external"`
}

// Channel says whether anything outside the console can send yet.
type Channel struct {
	Value     string `json:"value"`
	Connected bool   `json:"connected"`
	Note      string `json:"note"`
}

// Prefs reads every kind with its switches (a kind with no row is in app,
// not external).
func Prefs(ctx context.Context, pool *pgxpool.Pool) ([]Pref, error) {
	rows, err := pool.Query(ctx, `select kind, in_app, external from notification_prefs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string][2]bool{}
	for rows.Next() {
		var k string
		var in, ex bool
		if err := rows.Scan(&k, &in, &ex); err != nil {
			return nil, err
		}
		have[k] = [2]bool{in, ex}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Pref, 0, len(Kinds))
	for _, i := range Kinds {
		p := Pref{Info: i, InApp: true}
		if v, ok := have[string(i.Kind)]; ok {
			p.InApp, p.External = v[0], v[1]
		}
		out = append(out, p)
	}
	return out, nil
}

// ChannelNow reads alerts_channel: nothing outside the console is
// connected while it is the console only.
func ChannelNow(ctx context.Context, q knobs.Querier) Channel {
	v := knobs.String(ctx, q, "alerts_channel")
	c := Channel{Value: v, Connected: v != "" && v != "console"}
	if c.Connected {
		c.Note = "Kinds switched on under Later channels may also leave the console, through the channel set in Alerts."
	} else {
		c.Note = "No outside channel is connected yet. Everything stays here in the console; Later channels is what a channel will read once one is connected."
	}
	return c
}

func (a *api) getPrefs(w http.ResponseWriter, r *http.Request) {
	p, err := Prefs(r.Context(), a.pool)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kinds": p, "channel": ChannelNow(r.Context(), a.pool)})
}

// PrefChange is one kind's new switches; a nil switch keeps its value.
type PrefChange struct {
	Kind     string `json:"kind"`
	InApp    *bool  `json:"in_app"`
	External *bool  `json:"external"`
}

// SetPrefs writes the changes and returns the alert events whose external
// switch moved.
func SetPrefs(ctx context.Context, pool *pgxpool.Pool, changes []PrefChange) (map[string]bool, error) {
	moved := map[string]bool{}
	for _, c := range changes {
		info, ok := InfoOf(Kind(c.Kind))
		if !ok {
			return nil, fmt.Errorf("there is no notification kind %q", c.Kind)
		}
		var oldEx *bool
		_ = pool.QueryRow(ctx, `select external from notification_prefs where kind = $1`, c.Kind).Scan(&oldEx)
		if _, err := pool.Exec(ctx, `insert into notification_prefs (kind, in_app, external, updated_at)
			values ($1, coalesce($2, true), coalesce($3, false), now())
			on conflict (kind) do update set in_app = coalesce($2, notification_prefs.in_app), external = coalesce($3, notification_prefs.external),
				updated_at = now()`, c.Kind, c.InApp, c.External); err != nil {
			return nil, err
		}
		if c.External != nil && info.Event != "" && (oldEx == nil || *oldEx != *c.External) {
			moved[info.Event] = *c.External
		}
	}
	return moved, nil
}

func (a *api) putPrefs(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {kind, in_app?, external?} or {prefs: [...]}")
		return
	}
	var changes []PrefChange
	var wrapped struct {
		Prefs []PrefChange `json:"prefs"`
	}
	var one PrefChange
	switch {
	case json.Unmarshal(raw, &wrapped) == nil && len(wrapped.Prefs) > 0:
		changes = wrapped.Prefs
	case json.Unmarshal(raw, &changes) == nil && len(changes) > 0:
	case json.Unmarshal(raw, &one) == nil && one.Kind != "":
		changes = []PrefChange{one}
	default:
		writeErr(w, http.StatusBadRequest, "body must be {kind, in_app?, external?} or {prefs: [...]}")
		return
	}
	moved, err := SetPrefs(r.Context(), a.pool, changes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.o.SyncExternal != nil {
		for ev, on := range moved {
			if err := a.o.SyncExternal(r.Context(), ev, on); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	events.EmitAs(r.Context(), a.pool, events.ActorYou, "", "notification.prefs", "notification", "prefs", map[string]any{"actor": "console"})
	a.getPrefs(w, r)
}

func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, errors.New("no body")
	}
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return nil, err
	}
	return raw, nil
}
