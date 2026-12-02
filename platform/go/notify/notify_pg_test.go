package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	authz "github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/dbtest"
)

const testToken = "test-token-not-a-secret"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	dbtest.RequireTables(t, pool, "notifications", "alerts", "events")
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// clean empties the kinds a test writes, before and after it.
func clean(t *testing.T, pool *pgxpool.Pool, kinds ...Kind) {
	t.Helper()
	ks := make([]string, len(kinds))
	for i, k := range kinds {
		ks[i] = string(k)
	}
	del := func() {
		_, _ = pool.Exec(context.Background(), `delete from notifications where kind = any($1)`, ks)
		_, _ = pool.Exec(context.Background(), `update notification_prefs set in_app = true where kind = any($1)`, ks)
	}
	del()
	t.Cleanup(del)
}

func row(t *testing.T, pool *pgxpool.Pool, id string) (count int, body string, read bool, sev string) {
	t.Helper()
	var r *time.Time
	if err := pool.QueryRow(context.Background(), `select count, body, read_at, severity from notifications where id = $1`, id).Scan(&count, &body, &r, &sev); err != nil {
		t.Fatal(err)
	}
	return count, body, r != nil, sev
}

// A repeat of an open key counts and shows again; a done row lets the
// same key open a new one.
func TestDedupeWhileOpen(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, ScoreChange)
	a, err := Notify(ctx, pool, N{Kind: ScoreChange, Title: "[Coin A] score moved", Body: "from 40 to 61", DedupeKey: "t:score:a"})
	if err != nil || !a.Created {
		t.Fatalf("first: %+v %v", a, err)
	}
	if ok, _ := MarkRead(ctx, pool, a.ID); !ok {
		t.Fatal("mark read")
	}
	b, err := Notify(ctx, pool, N{Kind: ScoreChange, Title: "[Coin A] score moved", Body: "from 61 to 80", DedupeKey: "t:score:a"})
	if err != nil || b.Created || b.ID != a.ID || b.Count != 2 {
		t.Fatalf("repeat: %+v %v", b, err)
	}
	if n, body, read, sev := row(t, pool, a.ID); n != 2 || body != "from 61 to 80" || read || sev != "worth_knowing" {
		t.Fatalf("after repeat: %d %q read=%v %s", n, body, read, sev)
	}
	if ok, _ := Done(ctx, pool, a.ID); !ok {
		t.Fatal("done")
	}
	c, err := Notify(ctx, pool, N{Kind: ScoreChange, Title: "[Coin A] score moved", DedupeKey: "t:score:a"})
	if err != nil || !c.Created || c.ID == a.ID {
		t.Fatalf("after done: %+v %v", c, err)
	}
}

// A burst inside an hour is one row: "N jobs failed in the last hour,
// latest: ...". Past the hour a new row opens.
func TestGroupWithinWindow(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, JobFailed)
	t0 := time.Now().Add(-30 * time.Minute)
	var first Result
	for i, name := range []string{"[Coin A]", "[Coin B]", "[Coin C]"} {
		r, err := Notify(ctx, pool, N{Kind: JobFailed, Title: "Jobs failed: Timed out", Body: name + " deep dive", DedupeKey: "t:job:" + name,
			GroupKey: "t:job_failed:timeout", GroupNoun: "jobs failed", At: t0.Add(time.Duration(i) * time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = r
		} else if r.ID != first.ID || r.Created {
			t.Fatalf("%d: a new row %+v", i, r)
		}
	}
	n, body, _, _ := row(t, pool, first.ID)
	if n != 3 || body != "3 jobs failed in the last hour, latest: [Coin C] deep dive" {
		t.Fatalf("group: %d %q", n, body)
	}
	var recent int
	_ = pool.QueryRow(ctx, `select jsonb_array_length(payload->'recent') from notifications where id = $1`, first.ID).Scan(&recent)
	if recent != 3 {
		t.Fatalf("recent entries: %d", recent)
	}
	late, err := Notify(ctx, pool, N{Kind: JobFailed, Title: "Jobs failed: Timed out", Body: "[Coin D] deep dive", DedupeKey: "t:job:d",
		GroupKey: "t:job_failed:timeout", GroupNoun: "jobs failed", At: t0.Add(2 * time.Hour)})
	if err != nil || !late.Created {
		t.Fatalf("after the window: %+v %v", late, err)
	}
}

// Past CapPerHour new rows in an hour, a kind folds into one "more" row.
func TestRollingCap(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, ReportCreated)
	for i := 0; i < CapPerHour+3; i++ {
		if _, err := Notify(ctx, pool, N{Kind: ReportCreated, Title: "Report " + string(rune('A'+i)), DedupeKey: "t:rep:" + string(rune('A'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	var rows, capCount int
	var capBody string
	_ = pool.QueryRow(ctx, `select count(*) from notifications where kind = 'report_created'`).Scan(&rows)
	_ = pool.QueryRow(ctx, `select count, body from notifications where group_key = 'cap:report_created'`).Scan(&capCount, &capBody)
	if rows != CapPerHour+1 || capCount != 3 || !strings.HasPrefix(capBody, "3 more in the last hour, latest: Report M") {
		t.Fatalf("rows %d, cap row %d %q", rows, capCount, capBody)
	}
}

// A condition stays one row while it holds (no count, no unread again),
// and Resolve or ResolveOthers closes it.
func TestConditionAndResolve(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, FeedFailing)
	a, _ := Notify(ctx, pool, N{Kind: FeedFailing, Title: "A feed is failing", Body: "first", DedupeKey: "t:feed:a", Condition: true})
	_, _ = MarkRead(ctx, pool, a.ID)
	b, err := Notify(ctx, pool, N{Kind: FeedFailing, Title: "A feed is failing", Body: "second", DedupeKey: "t:feed:a", Condition: true})
	if err != nil || b.Created || b.ID != a.ID {
		t.Fatalf("repeat: %+v %v", b, err)
	}
	if n, body, read, _ := row(t, pool, a.ID); n != 1 || body != "second" || !read {
		t.Fatalf("condition repeat: %d %q read=%v", n, body, read)
	}
	_, _ = Notify(ctx, pool, N{Kind: FeedFailing, Title: "Another feed is failing", DedupeKey: "t:feed:b", Condition: true})
	if n, err := ResolveOthers(ctx, pool, FeedFailing, []string{"t:feed:b"}); err != nil || n != 1 {
		t.Fatalf("resolve others: %d %v", n, err)
	}
	if IsOpen(ctx, pool, "t:feed:a") || !IsOpen(ctx, pool, "t:feed:b") {
		t.Fatal("a should be closed and b open")
	}
	if ok, _ := Resolve(ctx, pool, "t:feed:b"); !ok || IsOpen(ctx, pool, "t:feed:b") {
		t.Fatal("resolve b")
	}
}

// The bell counts unread needs you and worth knowing only; in_app off hides
// a kind from the count and the list; fyi stays off the bell.
func TestCountsAndPrefs(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, KillSwitch, ThemeNew, ReportCreated)
	exec(t, pool, `update notifications set read_at = now() where read_at is null`) // a shared test database
	_, _ = Notify(ctx, pool, N{Kind: KillSwitch, Title: "Everything is stopped", DedupeKey: "t:kill"})
	_, _ = Notify(ctx, pool, N{Kind: ThemeNew, Title: "A theme was proposed", DedupeKey: "t:theme"})
	_, _ = Notify(ctx, pool, N{Kind: ReportCreated, Title: "A report", DedupeKey: "t:report"})
	c, err := Count(ctx, pool)
	if err != nil || c.Unread != 2 || c.NeedsYou != 1 || c.FYI != 1 || c.Top == nil || *c.Top != "needs_you" {
		t.Fatalf("count: %+v %v", c, err)
	}
	bell, _ := List(ctx, pool, Filter{Bell: true, State: "unread", Severities: []string{"needs_you", "worth_knowing"}, Limit: 20})
	if len(bell) != 2 || bell[0].Kind != "kill_switch" {
		t.Fatalf("bell: %+v", bell)
	}
	off := false
	if _, err := SetPrefs(ctx, pool, []PrefChange{{Kind: "kill_switch", InApp: &off}}); err != nil {
		t.Fatal(err)
	}
	c, _ = Count(ctx, pool)
	if c.Unread != 1 || *c.Top != "worth_knowing" {
		t.Fatalf("with kill_switch off: %+v", c)
	}
	if n, _ := MarkAllRead(ctx, pool, Filter{Severities: []string{"worth_knowing"}}); n != 1 {
		t.Fatalf("read all: %d", n)
	}
	if c, _ = Count(ctx, pool); c.Unread != 0 || c.Top != nil {
		t.Fatalf("after read all: %+v", c)
	}
}

// The routes: reads are open, every write needs the token; done
// acknowledges the alert behind the row; prefs sync the alert events.
func TestRoutes(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, PriceMove)
	var alertID string
	if err := pool.QueryRow(ctx, `insert into alerts (dedupe_key, severity, title, body) values ('t:route', 'watch', '[Coin A] +55%', 'body') returning id::text`).Scan(&alertID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where source_alert_id = $1`, alertID)
		_, _ = pool.Exec(ctx, `delete from alerts where id = $1`, alertID)
	})
	r, err := Notify(ctx, pool, N{Kind: PriceMove, Title: "[Coin A] +55%", DedupeKey: "alert:t:route", SourceAlertID: alertID})
	if err != nil {
		t.Fatal(err)
	}
	synced := map[string]bool{}
	guard := authz.New(testToken, authz.PGStore{Pool: pool})
	mux := http.NewServeMux()
	RegisterRoutes(mux, pool, guard, Options{SyncExternal: func(_ context.Context, ev string, on bool) error { synced[ev] = on; return nil }})
	srv := httptest.NewServer(guard.Middleware(mux))
	t.Cleanup(srv.Close)
	do := func(method, path string, body any, auth bool) (int, map[string]any) {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+testToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, out := do("GET", "/api/notifications?kind=price_move&state=open", nil, false); code != 200 || len(out["rows"].([]any)) != 1 {
		t.Fatalf("list: %d %v", code, out)
	}
	if code, _ := do("GET", "/api/notifications?severity=loud", nil, false); code != 400 {
		t.Fatalf("bad filter: %d", code)
	}
	if code, out := do("GET", "/api/notifications/count", nil, false); code != 200 || out["unread"] == nil {
		t.Fatalf("count: %d %v", code, out)
	}
	for _, p := range []string{"/api/notifications/" + r.ID + "/read", "/api/notifications/" + r.ID + "/done", "/api/notifications/read-all"} {
		if code, _ := do("POST", p, nil, false); code != http.StatusUnauthorized {
			t.Fatalf("%s without the token: %d", p, code)
		}
	}
	if code, _ := do("PUT", "/api/notification-prefs", map[string]any{"kind": "price_move", "external": false}, false); code != http.StatusUnauthorized {
		t.Fatalf("prefs without the token: %d", code)
	}
	if code, _ := do("POST", "/api/notifications/"+r.ID+"/read", nil, true); code != 200 {
		t.Fatalf("read: %d", code)
	}
	if code, _ := do("POST", "/api/notifications/00000000-0000-0000-0000-000000000000/done", nil, true); code != 404 {
		t.Fatalf("done on nothing: %d", code)
	}
	if code, _ := do("POST", "/api/notifications/"+r.ID+"/done", nil, true); code != 200 {
		t.Fatalf("done: %d", code)
	}
	var acked *time.Time
	_ = pool.QueryRow(ctx, `select acknowledged_at from alerts where id = $1`, alertID).Scan(&acked)
	if acked == nil {
		t.Fatal("done did not acknowledge the alert")
	}
	if code, _ := do("POST", "/api/notifications/read-all", map[string]any{"severity": "fyi"}, true); code != 200 {
		t.Fatalf("read all: %d", code)
	}
	exec(t, pool, `update notification_prefs set external = true where kind = 'price_move'`)
	code, out := do("PUT", "/api/notification-prefs", map[string]any{"prefs": []map[string]any{{"kind": "price_move", "external": false}}}, true)
	if code != 200 || len(out["kinds"].([]any)) != len(Kinds) || out["channel"] == nil {
		t.Fatalf("prefs: %d %v", code, out)
	}
	if on, ok := synced["price_move"]; !ok || on {
		t.Fatalf("alert_events not synced: %v", synced)
	}
	if code, _ := do("PUT", "/api/notification-prefs", map[string]any{"kind": "nope", "in_app": true}, true); code != 400 {
		t.Fatalf("unknown kind: %d", code)
	}
	exec(t, pool, `update notification_prefs set external = true where kind = 'price_move'`)
}

// Notify writes a verbless event the tape skips and the bridge hears.
func TestEmitsAVerblessEvent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, StagePaused)
	r, err := Notify(ctx, pool, N{Kind: StagePaused, Title: "Scouting was paused", DedupeKey: "t:stage"})
	if err != nil {
		t.Fatal(err)
	}
	var verb *string
	var topic string
	if err := pool.QueryRow(ctx, `select topic, verb from events where entity = 'notification' and entity_id = $1 order by seq desc limit 1`, r.ID).Scan(&topic, &verb); err != nil {
		t.Fatal(err)
	}
	if topic != "notification.created" || verb != nil {
		t.Fatalf("event %s verb %v", topic, verb)
	}
}

// The backfill copies unacknowledged alerts once, mapping their severity; one
// older than 3 days lands already read.
func TestBackfillIsIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var fatal, watch, acked string
	for _, a := range []struct {
		id  *string
		key string
		sev string
		ack bool
	}{{&fatal, "t:bf:fatal", "fatal", false}, {&watch, "t:bf:watch", "watch", false}, {&acked, "t:bf:acked", "act", true}} {
		if err := pool.QueryRow(ctx, `insert into alerts (dedupe_key, severity, title, body, acknowledged_at, payload)
			values ($1, $2, 'Backfill ' || $2, 'b', case when $3 then now() end, '{"event": "budget_threshold"}') returning id::text`, a.key, a.sev, a.ack).Scan(a.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `insert into alerts (dedupe_key, severity, title, body, payload, created_at)
		values ('t:bf:old', 'watch', 'Backfill old', 'b', '{"event": "budget_threshold"}', now() - interval '5 days')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where dedupe_key like 'alert:t:bf:%'`)
		_, _ = pool.Exec(ctx, `delete from alerts where dedupe_key like 't:bf:%'`)
	})
	b, err := migrationSQL()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := pool.Exec(ctx, b); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	// 0042 put its own kind list back; the later migrations (re-runnable)
	// restore the current one
	later, _ := filepath.Glob("../../../core/internal/db/migrations/*.sql")
	sort.Strings(later)
	for _, f := range later {
		if filepath.Base(f) <= "0042_notifications.sql" {
			continue
		}
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("re-run %s: %v", filepath.Base(f), err)
		}
	}
	got := map[string]string{}
	rows, _ := pool.Query(ctx, `select dedupe_key, severity || '/' || kind || case when read_at is null then '' else '/read' end
		from notifications where dedupe_key like 'alert:t:bf:%'`)
	for rows.Next() {
		var k, v string
		_ = rows.Scan(&k, &v)
		got[k] = v
	}
	rows.Close()
	if len(got) != 3 || got["alert:t:bf:fatal"] != "needs_you/budget_threshold" || got["alert:t:bf:watch"] != "worth_knowing/budget_threshold" ||
		got["alert:t:bf:old"] != "worth_knowing/budget_threshold/read" {
		t.Fatalf("backfill: %v", got)
	}
}

func migrationSQL() (string, error) {
	b, err := os.ReadFile("../../../core/internal/db/migrations/0042_notifications.sql")
	return string(b), err
}

// bulkServer mounts the routes behind the guard, as the core does.
func bulkServer(t *testing.T, pool *pgxpool.Pool) func(method, path string, body any, auth bool) (int, map[string]any) {
	t.Helper()
	guard := authz.New(testToken, authz.PGStore{Pool: pool})
	mux := http.NewServeMux()
	RegisterRoutes(mux, pool, guard, Options{})
	srv := httptest.NewServer(guard.Middleware(mux))
	t.Cleanup(srv.Close)
	return func(method, path string, body any, auth bool) (int, map[string]any) {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+testToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
}

func bulkEvents(t *testing.T, pool *pgxpool.Pool) (bulk int, single int) {
	t.Helper()
	_ = pool.QueryRow(context.Background(), `select count(*) filter (where entity_id = 'bulk'), count(*) filter (where entity_id <> 'bulk' and entity_id <> 'all')
		from events where topic = 'notification.read'`).Scan(&bulk, &single)
	return bulk, single
}

// Bulk read and done: behind the token, capped at 500 ids, one event for the
// lot, done acknowledges the alerts behind the rows, and a repeat changes
// nothing.
func TestBulkReadAndDone(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, PriceMove, ScoreChange)
	var alertID string
	if err := pool.QueryRow(ctx, `insert into alerts (dedupe_key, severity, title, body) values ('t:bulk', 'watch', '[Coin A] +55%', 'body') returning id::text`).Scan(&alertID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where source_alert_id = $1`, alertID)
		_, _ = pool.Exec(ctx, `delete from alerts where id = $1`, alertID)
	})
	linked, err := Notify(ctx, pool, N{Kind: PriceMove, Title: "[Coin A] +55%", DedupeKey: "alert:t:bulk", SourceAlertID: alertID})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, name := range []string{"A", "B", "C", "D"} {
		r, err := Notify(ctx, pool, N{Kind: ScoreChange, Title: "[Coin " + name + "] score moved", DedupeKey: "t:bulk:" + name})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	do := bulkServer(t, pool)

	if code, _ := do("POST", "/api/notifications/bulk", map[string]any{"ids": ids[:2], "action": "read"}, false); code != http.StatusUnauthorized {
		t.Fatalf("bulk without the token: %d", code)
	}
	for _, bad := range []map[string]any{
		{"ids": ids[:1], "action": "archive"},
		{"action": "read"},
		{"ids": ids[:1], "filter": map[string]any{"kind": "score_change"}, "action": "read"},
		{"ids": []string{"not-an-id"}, "action": "read"},
		{"filter": map[string]any{"severity": "loud"}, "action": "read"},
	} {
		if code, _ := do("POST", "/api/notifications/bulk", bad, true); code != http.StatusBadRequest {
			t.Fatalf("%v: %d", bad, code)
		}
	}
	over := make([]string, BulkCap+1)
	for i := range over {
		over[i] = ids[i%len(ids)]
	}
	if code, out := do("POST", "/api/notifications/bulk", map[string]any{"ids": over, "action": "read"}, true); code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "at most 500") {
		t.Fatalf("over the cap: %d %v", code, out)
	}
	if _, _, read, _ := row(t, pool, ids[0]); read {
		t.Fatal("a refused call wrote")
	}

	bulk0, single0 := bulkEvents(t, pool)
	// the cap is 500: exactly 500 ids (repeats folded) is allowed
	atCap := make([]string, BulkCap)
	for i := range atCap {
		atCap[i] = ids[i%2]
	}
	code, out := do("POST", "/api/notifications/bulk", map[string]any{"ids": atCap, "action": "read"}, true)
	if code != 200 || out["count"].(float64) != 2 || out["requested"].(float64) != 2 || out["action"] != "read" {
		t.Fatalf("bulk read: %d %v", code, out)
	}
	for _, id := range ids[:2] {
		if _, _, read, _ := row(t, pool, id); !read {
			t.Fatalf("%s not read", id)
		}
	}
	if _, _, read, _ := row(t, pool, ids[2]); read {
		t.Fatal("a row outside the ids was read")
	}
	if b, s := bulkEvents(t, pool); b != bulk0+1 || s != single0 {
		t.Fatalf("events: bulk %d to %d, single %d to %d; want one bulk event and no single ones", bulk0, b, single0, s)
	}
	// a repeat changes nothing and says so, with no event
	if code, out := do("POST", "/api/notifications/bulk", map[string]any{"ids": ids[:2], "action": "read"}, true); code != 200 || out["count"].(float64) != 0 {
		t.Fatalf("repeat: %d %v", code, out)
	}
	if b, _ := bulkEvents(t, pool); b != bulk0+1 {
		t.Fatalf("a repeat emitted: %d", b)
	}

	// done: the linked alert is acknowledged, read rows are done too, one event
	doneIDs := []string{linked.ID, ids[0], ids[2], "00000000-0000-0000-0000-000000000000"}
	code, out = do("POST", "/api/notifications/bulk", map[string]any{"ids": doneIDs, "action": "done"}, true)
	if code != 200 || out["count"].(float64) != 3 || out["requested"].(float64) != 4 {
		t.Fatalf("bulk done: %d %v", code, out)
	}
	var acked *time.Time
	_ = pool.QueryRow(ctx, `select acknowledged_at from alerts where id = $1`, alertID).Scan(&acked)
	if acked == nil {
		t.Fatal("bulk done did not acknowledge the alert")
	}
	var open int
	_ = pool.QueryRow(ctx, `select count(*) from notifications where id::text = any($1) and (acted_at is null or read_at is null)`, doneIDs[:3]).Scan(&open)
	if open != 0 {
		t.Fatalf("%d rows not done and read", open)
	}
	if b, s := bulkEvents(t, pool); b != bulk0+2 || s != single0 {
		t.Fatalf("done events: bulk %d, single %d", b, s)
	}
	var payload map[string]any
	_ = pool.QueryRow(ctx, `select payload from events where topic = 'notification.read' and entity_id = 'bulk' order by seq desc limit 1`).Scan(&payload)
	if payload["count"].(float64) != 3 || payload["action"] != "done" {
		t.Fatalf("event payload: %v", payload)
	}
}

// Select all matching: a filter instead of ids reaches every page, and its
// before keeps a row that arrived after the selection out of it.
func TestBulkByFilter(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, ThemeNew)
	for i := 0; i < 5; i++ {
		if _, err := Notify(ctx, pool, N{Kind: ThemeNew, Title: "A theme was proposed", DedupeKey: "t:bf:" + string(rune('a'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	do := bulkServer(t, pool)
	code, out := do("GET", "/api/notifications?kind=theme_new&state=unread&limit=2", nil, false)
	if code != 200 || len(out["rows"].([]any)) != 2 {
		t.Fatalf("list: %d %v", code, out)
	}
	m := out["matching"].(map[string]any)
	if m["total"].(float64) != 5 || m["unread"].(float64) != 5 || m["open"].(float64) != 5 {
		t.Fatalf("matching: %v", m)
	}
	pin := int64(m["max_seq"].(float64)) + 1
	late, _ := Notify(ctx, pool, N{Kind: ThemeNew, Title: "A theme was proposed", DedupeKey: "t:bf:late"})
	bulk0, _ := bulkEvents(t, pool)
	code, out = do("POST", "/api/notifications/bulk", map[string]any{"filter": map[string]any{"kind": []string{"theme_new"}, "state": "unread", "before": pin}, "action": "done"}, true)
	if code != 200 || out["count"].(float64) != 5 || out["requested"] != nil {
		t.Fatalf("by filter: %d %v", code, out)
	}
	if _, _, read, _ := row(t, pool, late.ID); read {
		t.Fatal("a row that arrived after the selection was marked")
	}
	if b, _ := bulkEvents(t, pool); b != bulk0+1 {
		t.Fatalf("events: %d", b-bulk0)
	}
	// the bell's list carries no tally
	if _, out := do("GET", "/api/notifications?bell=1", nil, false); out["matching"] != nil {
		t.Fatalf("bell tally: %v", out["matching"])
	}
}

// Mark all read covers every row the filters match on every page, not the
// rows the console has loaded, and leaves other kinds alone.
func TestReadAllCoversEveryPage(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, ReportCreated, ThemeNew)
	for i := 0; i < 7; i++ {
		if _, err := Notify(ctx, pool, N{Kind: ReportCreated, Title: "A report", DedupeKey: "t:ra:" + string(rune('a'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	other, _ := Notify(ctx, pool, N{Kind: ThemeNew, Title: "A theme was proposed", DedupeKey: "t:ra:other"})
	do := bulkServer(t, pool)
	code, out := do("GET", "/api/notifications?kind=report_created&state=unread&limit=2", nil, false)
	if code != 200 || len(out["rows"].([]any)) != 2 || out["next_before"] == nil {
		t.Fatalf("first page: %d %v", code, out)
	}
	// the console sends the page's cursor too; read-all drops it
	code, out = do("POST", "/api/notifications/read-all?kind=report_created&before="+strconv.FormatInt(int64(out["next_before"].(float64)), 10), nil, true)
	if code != 200 || out["read"].(float64) != 7 {
		t.Fatalf("read all: %d %v", code, out)
	}
	if _, _, read, _ := row(t, pool, other.ID); read {
		t.Fatal("read all reached a kind outside the filter")
	}
}

// The Notification Center (D37): every row carries its app and scope, the
// scope filter reads every app's rows, and the platform-wide count splits
// the unread by group.
func TestScopesAndCountByApp(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	clean(t, pool, KillSwitch, ThemeNew, LedgerDrift)
	exec(t, pool, `update notifications set read_at = now() where read_at is null`) // a shared test database
	_, _ = Notify(ctx, pool, N{Kind: KillSwitch, Title: "Everything is stopped", DedupeKey: "t:scope:kill"})
	_, _ = Notify(ctx, pool, N{Kind: ThemeNew, Title: "A theme was proposed", DedupeKey: "t:scope:theme"})
	exec(t, pool, `insert into notifications (app, kind, severity, title, body, dedupe_key) values ('meme', 'ledger_drift', 'worth_knowing', 'Meme Desk spend drifted', '', 't:scope:meme')`)

	all, err := List(ctx, pool, Filter{App: "all", Limit: 50, State: "unread"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range all {
		got[r.Kind+"/"+r.App] = r.Scope
	}
	want := map[string]string{"kill_switch/research": "platform", "theme_new/research": "research", "ledger_drift/meme": "meme"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("scope of %s: got %q want %q (%v)", k, got[k], v, got)
		}
	}

	f, err := ParseFilter(map[string][]string{"scope": {"platform,meme"}, "state": {"unread"}})
	if err != nil || f.App != "all" {
		t.Fatalf("parse: %+v %v", f, err)
	}
	rows, err := List(ctx, pool, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("platform and meme: %+v", rows)
	}
	for _, r := range rows {
		if r.Scope == "research" {
			t.Fatalf("a research row under platform,meme: %+v", r)
		}
	}
	if _, err := ParseFilter(map[string][]string{"scope": {"trading"}}); err == nil {
		t.Fatal("an unknown scope must be refused")
	}

	c, err := CountApp(ctx, pool, "all")
	if err != nil {
		t.Fatal(err)
	}
	if c.Unread != 3 || c.ByApp["platform"] != 1 || c.ByApp["research"] != 1 || c.ByApp["meme"] != 1 {
		t.Fatalf("count by app: %+v", c)
	}
	if r, _ := CountApp(ctx, pool, "research"); r.ByApp != nil || r.Unread != 2 {
		t.Fatalf("research count: %+v", r)
	}
	if n, err := MarkAllRead(ctx, pool, Filter{App: "all", Scopes: []string{"meme"}}); err != nil || n != 1 {
		t.Fatalf("read all meme: %d %v", n, err)
	}
	if c, _ = CountApp(ctx, pool, "all"); c.ByApp["meme"] != 0 || c.Unread != 2 {
		t.Fatalf("after reading meme: %+v", c)
	}
}
