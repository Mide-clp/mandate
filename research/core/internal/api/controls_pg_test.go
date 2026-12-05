package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type caller struct {
	t   *testing.T
	url string
}

// do sends a request; bearer true adds the core token, false sends none.
func (c caller) do(method, path string, body any, bearer bool) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+retryToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func controlsServer(t *testing.T) (caller, func(string, ...any)) {
	pool := testPool(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	reset := func() {
		exec(`delete from settings where key like 'pause\_%' or key in ('deep_dive_signoff', 'kill_switch', 'feeds_enabled')`)
	}
	reset()
	t.Cleanup(reset)
	srv := httptest.NewServer(New(pool, retryToken, t.TempDir()).Handler())
	t.Cleanup(srv.Close)
	return caller{t: t, url: srv.URL}, exec
}

// Pausing and resuming a stage: refused without sign-in, then stored,
// narrated, shown on GET /api/controls with its confirm copy, and the queue
// explains a held job as "Deep research is paused".
func TestControlsAPI(t *testing.T) {
	c, exec := controlsServer(t)
	exec(`update jobs set status = 'cancelled' where status in ('queued', 'running')`)
	exec(`insert into jobs (kind, subject, priority, queued_by) values ('research', '{"name": "Held Coin"}', 3, 'you')`)

	if code, _ := c.do("POST", "/api/controls/research/pause", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("pause without sign-in: %d", code)
	}
	if code, _ := c.do("POST", "/api/controls/nothing/pause", nil, true); code != http.StatusNotFound {
		t.Fatalf("unknown stage: %d", code)
	}
	code, body := c.do("POST", "/api/controls/research/pause", map[string]string{"note": "cost check"}, true)
	if code != http.StatusOK || body["changed"] != true {
		t.Fatalf("pause: %d %v", code, body)
	}
	st := body["stage"].(map[string]any)
	if st["paused"] != true || st["by"] != "you" || st["behind"] != "1 deep research job queued" || !strings.HasPrefix(st["state"].(string), "Paused by you at ") {
		t.Fatalf("stage view %v", st)
	}
	if conf := st["confirm"].(map[string]any); conf["title"] != "Resume Deep research?" || conf["confirm"] != "Resume Deep research" {
		t.Fatalf("resume copy %v", conf)
	}
	if _, body := c.do("POST", "/api/controls/research/pause", nil, true); body["changed"] != false {
		t.Fatal("a second pause changed it")
	}

	_, all := c.do("GET", "/api/controls", nil, false)
	if all["sentence"] != "Deep research is paused." || all["any_paused"] != true {
		t.Fatalf("controls %v", all["sentence"])
	}
	if stages := all["stages"].([]any); len(stages) != 9 { // the lead's stage joined in migration 0060, Asks in 0062
		t.Fatalf("stages %d", len(stages))
	}

	_, board := c.do("GET", "/api/queue", nil, false)
	waiting := board["waiting"].([]any)
	if len(waiting) != 1 {
		t.Fatalf("queue waiting %v", waiting)
	}
	w := waiting[0].(map[string]any)
	if w["held"] != true || w["reason"] != "Deep research is paused" || !strings.Contains(w["sentence"].(string), "resume Deep research in Controls") {
		t.Fatalf("held row %v", w)
	}
	if n := board["next_total"].(float64); n != 0 {
		t.Fatalf("a paused job is in line: %v", n)
	}

	_, act := c.do("GET", "/api/activity", nil, false)
	groups := act["queue"].(map[string]any)["groups"].([]any)
	if g := groups[0].(map[string]any); g["state"] != "held" || !strings.HasSuffix(g["sentence"].(string), "Deep research is paused") {
		t.Fatalf("activity group %v", g)
	}

	// the tape row
	_, tape := c.do("GET", "/api/tape?limit=50", nil, false)
	raw, _ := json.Marshal(tape)
	if !bytes.Contains(raw, []byte("You paused Deep research")) {
		t.Fatalf("tape has no pause row: %s", raw)
	}

	// Pause everything holds every stage and the queue
	if code, _ := c.do("POST", "/api/controls/all/pause", nil, true); code != http.StatusOK {
		t.Fatalf("pause all: %d", code)
	}
	_, all = c.do("GET", "/api/controls", nil, false)
	if !strings.HasPrefix(all["sentence"].(string), "Everything is paused") {
		t.Fatalf("all sentence %v", all["sentence"])
	}
	for _, s := range all["stages"].([]any) {
		m := s.(map[string]any)
		if m["key"] != "research" && m["held"] == "" {
			t.Fatalf("stage %v not held under pause everything", m["key"])
		}
	}
	_, board = c.do("GET", "/api/queue", nil, false)
	if !strings.HasPrefix(board["blocked"].(string), "Everything is paused") {
		t.Fatalf("blocked %v", board["blocked"])
	}
	for _, k := range []string{"all", "research"} {
		if code, body := c.do("POST", "/api/controls/"+k+"/resume", nil, true); code != http.StatusOK || body["changed"] != true {
			t.Fatalf("resume %s: %d %v", k, code, body)
		}
	}
	_, all = c.do("GET", "/api/controls", nil, false)
	if all["sentence"] != "Nothing is paused." {
		t.Fatalf("after resume %v", all["sentence"])
	}
	exec(`update jobs set status = 'cancelled' where status = 'queued'`)
}

// Sign-off over HTTP: refused without sign-in; a waiting find shows in Needs
// you and on the list; Research this queues it in your lane; research you
// queue yourself never waits for sign-off.
func TestSignoffAPI(t *testing.T) {
	c, exec := controlsServer(t)
	pool := testPool(t)
	ctx := context.Background()
	exec(`update candidates set status = 'dropped' where status in ('awaiting_signoff', 'signoff_rejected', 'picked')`)
	tag := time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, priority, scout, signoff_at)
		values ('solana', $1, 'Waiting Coin', 'test', 'token', 'awaiting_signoff', 2, '{"one_line": "worth a look", "confidence": 0.5}', now() - interval '1 hour')
		returning id::text`, "WAIT"+tag).Scan(&cid); err != nil {
		t.Fatal(err)
	}

	s := &Server{pool: pool}
	ds, err := s.decisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var row *decision
	for i := range ds {
		if ds[i].Kind == "signoff" {
			row = &ds[i]
		}
	}
	if row == nil || row.Title != "1 idea waits for research approval" || row.Verbs[0] != "Review" || row.At == nil {
		t.Fatalf("needs you row %+v", row)
	}

	_, list := c.do("GET", "/api/signoff", nil, false)
	if list["head"] != "1 idea waits for research approval." || len(list["waiting"].([]any)) != 1 {
		t.Fatalf("list %v", list["head"])
	}

	if code, _ := c.do("POST", "/api/signoff/approve", map[string]any{"ids": []string{cid}}, false); code != http.StatusUnauthorized {
		t.Fatalf("approve without sign-in: %d", code)
	}
	if code, _ := c.do("POST", "/api/signoff/approve", map[string]any{}, true); code != http.StatusBadRequest {
		t.Fatalf("approve with no ids: %d", code)
	}
	code, body := c.do("POST", "/api/signoff/approve", map[string]any{"ids": []string{cid}}, true)
	if code != http.StatusOK || body["changed"].(float64) != 1 || body["sentence"] != "Deep research queued for Waiting Coin." {
		t.Fatalf("approve: %d %v", code, body)
	}
	var by string
	var pr int
	if err := pool.QueryRow(ctx, `select queued_by, priority from jobs where kind = 'research' and subject->>'candidate_id' = $1`, cid).Scan(&by, &pr); err != nil || by != "you" || pr != 3 {
		t.Fatalf("approved job by %q priority %d %v", by, pr, err)
	}

	// the operator's own research never waits: POST /api/jobs queues at once
	code, job := c.do("POST", "/api/jobs", map[string]any{"subject": map[string]any{"kind": "token", "chain": "solana", "identifier": "OWN" + tag, "name": "Own"}}, true)
	if code != http.StatusCreated || job["status"] != "queued" || job["queued_by"] != "you" {
		t.Fatalf("operator job: %d %v", code, job)
	}
	exec(`update jobs set status = 'cancelled' where status = 'queued'`)
}
