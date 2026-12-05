package api

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/queue"
)

// The queue page against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never the
// Mandate database): the operator's jobs go in at priority 3, the board
// lists them before Mandate's own in claim order, a stale waiting
// reason is read as stale, and Move to front, Cancel and their Undo write
// the row, the action and the tape. Other packages' tests share the
// database, so every assertion is about the jobs seeded here and their order
// relative to each other. Synthetic data; no AI service is called (no worker
// runs, nothing claims the jobs).

type qJobs struct {
	pool *pgxpool.Pool
	tag  string
	ids  []string
}

func newQJobs(t *testing.T, pool *pgxpool.Pool) *qJobs {
	q := &qJobs{pool: pool, tag: fmt.Sprintf("q%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `update jobs set status = 'cancelled', finished_at = now() where id = any($1::uuid[]) and status in ('queued', 'running')`, q.ids)
	})
	return q
}

// add seeds one job: kind, priority, minutes ago, who queued it, minutes
// until it is due (0 for due now) and its error text.
func (q *qJobs) add(t *testing.T, kind string, priority, agoMin int, by string, dueInMin int, errText string) string {
	t.Helper()
	id := one1(t, q.pool, `insert into jobs (kind, subject, priority, queued_by, created_at, not_before, error)
		values ($1, jsonb_build_object('name', $2::text), $3, nullif($4, ''), now() - ($5 || ' minutes')::interval,
		        case when $6::int = 0 then null else now() + ($6 || ' minutes')::interval end, nullif($7, '')) returning id::text`,
		kind, fmt.Sprintf("%s %s p%d", q.tag, kind, priority), priority, by, fmt.Sprint(agoMin), dueInMin, errText)
	q.ids = append(q.ids, id)
	return id
}

func getBoard(t *testing.T, pool *pgxpool.Pool) queue.Board {
	t.Helper()
	b, err := queue.ReadBoard(context.Background(), pool, time.Now().UTC(), queueLanes, plainCause)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func nextPos(b queue.Board, id string) int {
	for _, n := range b.Next {
		if n.ID == id {
			return n.Position
		}
	}
	return 0
}

func waitRow(b queue.Board, id string) *queue.WaitRow {
	for i := range b.Waiting {
		if b.Waiting[i].ID == id {
			return &b.Waiting[i]
		}
	}
	return nil
}

func jobState(t *testing.T, pool *pgxpool.Pool, id string) (status string, priority int, by string, notBefore *time.Time, errText string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `select status, priority, coalesce(queued_by, ''), not_before, coalesce(error, '') from jobs where id = $1`, id).
		Scan(&status, &priority, &by, &notBefore, &errText); err != nil {
		t.Fatal(err)
	}
	return
}

func tapeVerb(t *testing.T, pool *pgxpool.Pool, jobID, topic string) (verb, actor string) {
	t.Helper()
	_ = pool.QueryRow(context.Background(), `select coalesce(verb, ''), actor from events where entity = 'job' and entity_id = $1 and topic = $2
		order by seq desc limit 1`, jobID, topic).Scan(&verb, &actor)
	return
}

func dsOn(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into provider_settings (provider, enabled) values ('deepseek', true)
		on conflict (provider) do update set enabled = true, updated_at = now()`); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `update provider_status set available = true, cooldown_until = null where provider = 'deepseek'`)
}

func TestQueueBoardOrdersOperatorWorkFirst(t *testing.T) {
	pool, srv := retrySrv(t)
	setKill(t, pool, false)
	dsOn(t, pool)
	q := newQJobs(t, pool)
	mandateOld := q.add(t, "research", 2, 180, "", 0, "")
	scoutOlder := q.add(t, "scout", 1, 900, "", 0, "")
	mine := q.add(t, "synthesis", queue.PriorityYou, 1, "you", 0, "")
	stale := q.add(t, "research", 2, 60, "", 0, "waiting: agent_research: every AI in its list is turned off by you")
	later := q.add(t, "scout", 1, 600, "", 30, "waiting: classify: deepseek/deepseek-flash: turned off by you")
	code, body := call(t, srv, http.MethodGet, "/api/queue", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/queue: %d %v", code, body)
	}
	for _, k := range []string{"running", "next", "waiting", "recent", "counts", "order", "head", "typical"} {
		if _, ok := body[k]; !ok {
			t.Fatalf("the board has no %q", k)
		}
	}
	b := getBoard(t, pool)
	pm, ph, ps, pstale := nextPos(b, mine), nextPos(b, mandateOld), nextPos(b, scoutOlder), nextPos(b, stale)
	if pm == 0 || ph == 0 || ps == 0 || pstale == 0 {
		t.Fatalf("positions mine %d Mandate %d scout %d stale %d", pm, ph, ps, pstale)
	}
	if !(pm < ph && ph < pstale && pstale < ps) {
		t.Fatalf("claim order: mine %d, Mandate deep dive %d, stale %d, older quick screen %d", pm, ph, pstale, ps)
	}
	if nextPos(b, later) != 0 {
		t.Fatal("a job due in 30 minutes is not in line yet")
	}
	w := waitRow(b, later)
	if w == nil || !w.Resolved || !strings.Contains(w.Reason, "DeepSeek (on now) was turned off") || !strings.Contains(w.Sentence, "Move to front tries it sooner") {
		t.Fatalf("stale waiting row %+v", w)
	}
	for _, n := range b.Next {
		switch n.ID {
		case mine:
			if !n.YouQueued || n.Priority != queue.PriorityYou || n.CanFront || n.Place == "" {
				t.Fatalf("the operator's row %+v", n)
			}
		case stale:
			if !strings.HasPrefix(n.WasWaiting, "Was waiting: every AI it can use was turned off") {
				t.Fatalf("stale reason %q", n.WasWaiting)
			}
		}
	}
	if code, sp := call(t, srv, http.MethodGet, "/api/queue/jobs/"+mine, nil); code != http.StatusOK || sp["state"] != "next" || sp["words"] == "" {
		t.Fatalf("spot %d %v", code, sp)
	}
	if code, _ := call(t, srv, http.MethodGet, "/api/queue/jobs/00000000-0000-0000-0000-000000000000", nil); code != http.StatusNotFound {
		t.Fatalf("spot of nothing: %d", code)
	}
}

func TestOperatorJobsGoInAtPriorityThree(t *testing.T) {
	pool, srv := retrySrv(t)
	setKill(t, pool, false)
	q := newQJobs(t, pool)
	ctx := context.Background()

	// POST /api/jobs from the console
	code, job := call(t, srv, http.MethodPost, "/api/jobs", map[string]any{"kind": "research", "subject": map[string]any{"name": q.tag + " console"}})
	if code != http.StatusCreated || job["priority"] != float64(queue.PriorityYou) || job["queued_by"] != "you" {
		t.Fatalf("POST /api/jobs: %d %v", code, job)
	}
	q.ids = append(q.ids, job["id"].(string))
	code, low := call(t, srv, http.MethodPost, "/api/jobs", map[string]any{"kind": "scout", "priority": 9, "subject": map[string]any{"name": q.tag + " high"}})
	if code != http.StatusCreated || low["priority"] != float64(queue.PriorityYou) {
		t.Fatalf("a priority above the operator's lane is clamped: %d %v", code, low)
	}
	q.ids = append(q.ids, low["id"].(string))

	// Try this step again
	s := seedDeepDive(t, pool, q.tag+" Retry Dex", false)
	code, res := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "synthesis"})
	if code != http.StatusOK && code != http.StatusAccepted {
		t.Fatalf("retry: %d %v", code, res)
	}
	retryJob := res["retry"].(map[string]any)["job_id"].(string)
	q.ids = append(q.ids, retryJob)
	if _, p, by, _, _ := jobState(t, pool, retryJob); p != queue.PriorityYou || by != "you" {
		t.Fatalf("the retried step: priority %d by %q", p, by)
	}
	pend := res["preview"].(map[string]any)["pending"].(map[string]any)
	if pl, _ := pend["place"].(string); !strings.Contains(pl, "in line") || !strings.Contains(pend["progress"].(string), "in line") {
		t.Fatalf("the retry says its place in line: %v", pend)
	}

	// the failed roles path queues the deep dive's own job again, in the operator's lane, and Undo puts its priority back
	s2 := seedDeepDive(t, pool, q.tag+" Roles Dex", true)
	code, res = call(t, srv, http.MethodPost, "/api/bundles/"+s2.bundle+"/retry", map[string]any{"step": "failed_roles"})
	if code != http.StatusOK && code != http.StatusAccepted {
		t.Fatalf("failed roles retry: %d %v", code, res)
	}
	q.ids = append(q.ids, s2.job)
	if st, p, by, _, _ := jobState(t, pool, s2.job); st != "queued" || p != queue.PriorityYou || by != "you" {
		t.Fatalf("requeued deep dive: %s priority %d by %q", st, p, by)
	}
	retryID := res["retry"].(map[string]any)["id"].(string)
	if code, u := call(t, srv, http.MethodPost, "/api/retries/"+retryID+"/undo", nil); code != http.StatusOK {
		t.Fatalf("undo: %d %v", code, u)
	}
	if st, p, by, _, _ := jobState(t, pool, s2.job); st != "failed" || p != 2 || by != "" {
		t.Fatalf("undo restores the job: %s priority %d by %q", st, p, by)
	}

	// Research this coin on Watchlists
	sid := one1(t, pool, `insert into subjects (kind, chain, identifier, name, status) values ('project', 'near', $1, $2, 'watchlist') returning id::text`,
		q.tag+"-watch", q.tag+" Watch Coin")
	qr, err := portfolio.QueueDeepDive(ctx, pool, sid, "watchlist", "user")
	if err != nil {
		t.Fatal(err)
	}
	q.ids = append(q.ids, qr.Job.ID)
	if _, p, by, _, _ := jobState(t, pool, qr.Job.ID); p != queue.PriorityYou || by != "you" {
		t.Fatalf("Research this coin: priority %d by %q", p, by)
	}
	b := getBoard(t, pool)
	if nextPos(b, qr.Job.ID) == 0 || nextPos(b, retryJob) == 0 || nextPos(b, retryJob) > nextPos(b, qr.Job.ID) {
		t.Fatalf("operator jobs in age order: retry %d, research %d", nextPos(b, retryJob), nextPos(b, qr.Job.ID))
	}
}

func TestMoveToFrontAndUndo(t *testing.T) {
	pool, srv := retrySrv(t)
	setKill(t, pool, false)
	dsOn(t, pool)
	q := newQJobs(t, pool)
	mine := q.add(t, "synthesis", queue.PriorityYou, 30, "you", 0, "")
	// A Mandate job between them, so moving to the front has something to jump over on a clean database too.
	q.add(t, "research", 2, 25, "", 0, "")
	Mandate := q.add(t, "scout", 1, 20, "", 0, "")
	before := nextPos(getBoard(t, pool), Mandate)

	code, res := call(t, srv, http.MethodPost, "/api/queue/"+Mandate+"/front", nil)
	if code != http.StatusOK {
		t.Fatalf("front: %d %v", code, res)
	}
	if !strings.HasPrefix(res["message"].(string), "Moved the quick screen on "+q.tag) || res["action_id"] == "" || res["undo_ms"] != float64(7000) {
		t.Fatalf("front answer %v", res)
	}
	if _, p, by, _, _ := jobState(t, pool, Mandate); p != queue.PriorityYou || by != "you" {
		t.Fatalf("after front: priority %d by %q", p, by)
	}
	b := getBoard(t, pool)
	after := nextPos(b, Mandate)
	if after >= before || nextPos(b, mine) >= after {
		t.Fatalf("front moves it up behind older operator jobs: before %d after %d mine %d", before, after, nextPos(b, mine))
	}
	if v, a := tapeVerb(t, pool, Mandate, "queue.front"); v != "reordered" || a != "You" {
		t.Fatalf("tape row: verb %q actor %q", v, a)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/queue/"+Mandate+"/front", nil); code != http.StatusConflict {
		t.Fatalf("front twice: %d", code)
	}
	actionID := res["action_id"].(string)
	code, u := call(t, srv, http.MethodPost, "/api/queue/actions/"+actionID+"/undo", nil)
	if code != http.StatusOK || !strings.HasPrefix(u["message"].(string), "Moved the quick screen on") {
		t.Fatalf("undo: %d %v", code, u)
	}
	if _, p, by, _, _ := jobState(t, pool, Mandate); p != 1 || by != "" {
		t.Fatalf("undo restores: priority %d by %q", p, by)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/queue/actions/"+actionID+"/undo", nil); code != http.StatusConflict {
		t.Fatalf("undo twice: %d", code)
	}

	// a job waiting on a stale reason is due at once, and its reason goes
	waiting := q.add(t, "scout", 1, 600, "", 30, "waiting: classify: deepseek/deepseek-flash: turned off by you")
	code, res = call(t, srv, http.MethodPost, "/api/queue/"+waiting+"/front", nil)
	if code != http.StatusOK {
		t.Fatalf("front a waiting job: %d %v", code, res)
	}
	if _, p, _, nb, e := jobState(t, pool, waiting); p != queue.PriorityYou || nb != nil || e != "" {
		t.Fatalf("waiting job after front: priority %d not_before %v error %q", p, nb, e)
	}
	if nextPos(getBoard(t, pool), waiting) == 0 {
		t.Fatal("moved to the front, it is in line now")
	}
	call(t, srv, http.MethodPost, "/api/queue/actions/"+res["action_id"].(string)+"/undo", nil)
	if _, p, _, nb, e := jobState(t, pool, waiting); p != 1 || nb == nil || !strings.HasPrefix(e, "waiting:") {
		t.Fatalf("undo puts the wait back: priority %d not_before %v error %q", p, nb, e)
	}

	// an operator job that is due has nowhere to move
	if code, out := call(t, srv, http.MethodPost, "/api/queue/"+mine+"/front", nil); code != http.StatusConflict || !strings.Contains(out["error"].(string), "front already") {
		t.Fatalf("front on the operator's own: %d %v", code, out)
	}
	// started, it cannot be undone or moved
	code, res = call(t, srv, http.MethodPost, "/api/queue/"+Mandate+"/front", nil)
	if code != http.StatusOK {
		t.Fatalf("front again: %d", code)
	}
	_, _ = pool.Exec(context.Background(), `update jobs set status = 'running', started_at = now() where id = $1`, Mandate)
	if code, _ := call(t, srv, http.MethodPost, "/api/queue/actions/"+res["action_id"].(string)+"/undo", nil); code != http.StatusConflict {
		t.Fatalf("undo after it started: %d", code)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/queue/"+Mandate+"/front", nil); code != http.StatusConflict {
		t.Fatalf("front on a running job: %d", code)
	}
}

func TestCancelQueuedJobAndUndo(t *testing.T) {
	pool, srv := retrySrv(t)
	setKill(t, pool, false)
	q := newQJobs(t, pool)
	job := q.add(t, "scout", 1, 10, "", 0, "")

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/queue/"+job+"/cancel", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a write without the token: %d", resp.StatusCode)
	}

	code, res := call(t, srv, http.MethodPost, "/api/queue/"+job+"/cancel", nil)
	if code != http.StatusOK || res["message"] != "Cancelled the queued quick screen on "+q.tag+" scout p1." {
		t.Fatalf("cancel: %d %v", code, res)
	}
	if st, _, _, _, e := jobState(t, pool, job); st != "cancelled" || e != cancelledByYou {
		t.Fatalf("after cancel: %s %q", st, e)
	}
	if v, a := tapeVerb(t, pool, job, "queue.cancelled"); v != "cancelled" || a != "You" {
		t.Fatalf("tape row: %q %q", v, a)
	}
	b := getBoard(t, pool)
	found := false
	for _, r := range b.Recent {
		if r.ID == job && r.Status == "cancelled" {
			found = true
		}
	}
	if !found || nextPos(b, job) != 0 {
		t.Fatal("a cancelled job leaves the line and shows under recently done")
	}
	code, u := call(t, srv, http.MethodPost, "/api/queue/actions/"+res["action_id"].(string)+"/undo", nil)
	if code != http.StatusOK || !strings.HasPrefix(u["message"].(string), "Cancel undone.") {
		t.Fatalf("undo cancel: %d %v", code, u)
	}
	if st, _, _, _, e := jobState(t, pool, job); st != "queued" || e != "" {
		t.Fatalf("after undo: %s %q", st, e)
	}
	if v, _ := tapeVerb(t, pool, job, "queue.undone"); v != "reordered" {
		t.Fatalf("undo tape row %q", v)
	}

	// running jobs are not cancelled here
	_, _ = pool.Exec(context.Background(), `update jobs set status = 'running', started_at = now() where id = $1`, job)
	if code, out := call(t, srv, http.MethodPost, "/api/queue/"+job+"/cancel", nil); code != http.StatusConflict || !strings.Contains(out["error"].(string), "running") {
		t.Fatalf("cancel a running job: %d %v", code, out)
	}

	// a step queued by Try this step again is taken back through its own Undo
	s := seedDeepDive(t, pool, q.tag+" Cancel Dex", false)
	code, rr := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "synthesis"})
	if code != http.StatusOK && code != http.StatusAccepted {
		t.Fatalf("retry: %d %v", code, rr)
	}
	rj := rr["retry"].(map[string]any)["job_id"].(string)
	q.ids = append(q.ids, rj)
	code, c := call(t, srv, http.MethodPost, "/api/queue/"+rj+"/cancel", nil)
	if code != http.StatusOK || !strings.HasPrefix(c["message"].(string), "Taken back.") {
		t.Fatalf("cancel a retry: %d %v", code, c)
	}
	var undone bool
	_ = pool.QueryRow(context.Background(), `select undone_at is not null from step_retries where job_id = $1`, rj).Scan(&undone)
	if st, _, _, _, _ := jobState(t, pool, rj); st != "cancelled" || !undone {
		t.Fatalf("the retry is taken back: %s undone %v", st, undone)
	}
	var bundle string
	_ = pool.QueryRow(context.Background(), `select status from run_bundles where id = $1`, s.bundle).Scan(&bundle)
	if bundle != "failed" {
		t.Fatalf("the deep dive goes back to failed, got %q", bundle)
	}
}

func TestWatchlistCardSaysItsPlace(t *testing.T) {
	pool, _ := retrySrv(t)
	setKill(t, pool, false)
	q := newQJobs(t, pool)
	ctx := context.Background()
	sid := one1(t, pool, `insert into subjects (kind, chain, identifier, name, status) values ('project', 'near', $1, $2, 'watchlist') returning id::text`,
		q.tag+"-card", q.tag+" Card Coin")
	qr, err := portfolio.QueueDeepDive(ctx, pool, sid, "watchlist", "user")
	if err != nil {
		t.Fatal(err)
	}
	q.ids = append(q.ids, qr.Job.ID)
	items := portfolio.WithPlaces(ctx, pool, []portfolio.WatchItem{{ID: "i1", Research: &portfolio.ItemResearch{JobID: qr.Job.ID, Stage: "queued"}}})
	if p := items[0].Research.Place; !strings.Contains(p, "in line") {
		t.Fatalf("the card's place: %q", p)
	}
}
