package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetroRunNeedsTheTokenAndRunsOnce(t *testing.T) {
	s := New(nil, "test-token", "")
	release := make(chan struct{})
	done := make(chan struct{}, 2)
	s.retro.run = func(ctx context.Context, now time.Time) error {
		<-release
		done <- struct{}{}
		return nil
	}
	h := s.Handler()
	post := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/retro/run", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := post(""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	if rec := post("test-token"); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"started":true`) {
		t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("test-token"); rec.Code != http.StatusConflict {
		t.Fatalf("second while running: %d", rec.Code)
	}
	close(release)
	<-done
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.retro.mu.Lock()
		running := s.retro.running
		s.retro.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the pass never finished")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rec := post("test-token"); rec.Code != http.StatusAccepted {
		t.Fatalf("after it finished: %d", rec.Code)
	}
}

func TestRetroRunWithoutServices(t *testing.T) {
	s := New(nil, "test-token", "")
	req := httptest.NewRequest(http.MethodPost, "/api/retro/run", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d", rec.Code)
	}
}

func TestSubjectServesTokenAndAxes(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var sid, jid, rid, run string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('protocol', 'axes-api', 'Axes API '||gen_random_uuid(), 'researched') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('research', '{}', 'done') returning id::text`).Scan(&jid)
	_ = pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, jid).Scan(&run)
	if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, score_total, score_version, value_version, value_score, value_word, value_band, value_gap_pct, value_low_pct, value_high_pct)
		values ($1, $2, 31.5, 'evidence-v1', 'value-v1', 64.2, 'undervalued', 'likely', 40, 5, 85) returning id::text`, sid, run).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into subject_tokens (subject_id, solana_mint, coingecko_id, source, confidence) values ($1, 'FixtureMintAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA1', 'axes-api', 'coingecko', 0.9)`, sid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from reports where id = $1`, rid)
		_, _ = pool.Exec(ctx, `delete from runs where id = $1`, run)
		_, _ = pool.Exec(ctx, `delete from jobs where id = $1`, jid)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
	})
	h := (&Server{pool: pool}).Handler()
	get := func(path string) map[string]any {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	body := get("/api/subjects/" + sid)
	tok, _ := body["token"].(map[string]any)
	if tok == nil || tok["tradeable"] != true || tok["source"] != "coingecko" {
		t.Fatalf("token %+v", body["token"])
	}
	reps, _ := body["reports"].([]any)
	if len(reps) != 1 || reps[0].(map[string]any)["value_word"] != "undervalued" {
		t.Fatalf("reports %+v", reps)
	}
	rep := get("/api/reports/" + rid)["report"].(map[string]any)
	if rep["value_band"] != "likely" || rep["value_gap_pct"] != 40.0 {
		t.Fatalf("report %+v", rep)
	}
	daily := get("/api/feeds/daily?days=2")
	if daily["days"] != 2.0 {
		t.Fatalf("daily %+v", daily)
	}
	s := &Server{pool: pool}
	ds, err := s.decisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.EntityID == sid {
			if d.Value == nil || d.Value.Word != "undervalued" || d.Value.Score != 64.2 {
				t.Fatalf("decision value %+v", d.Value)
			}
			return
		}
	}
	t.Fatal("the researched subject is not in Needs you")
}
