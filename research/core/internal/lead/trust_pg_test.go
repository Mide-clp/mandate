package lead

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPGTrustGateAndAutoAccept(t *testing.T) {
	f := setup(t)
	now := time.Now().UTC()
	on := true
	var c Conflict
	if _, err := SetTrust(f.ctx, f.pool, "research", &on, nil, "you", now); !errors.As(err, &c) || !strings.Contains(err.Error(), "Not eligible") {
		t.Fatalf("research without a record: %v", err)
	}
	for _, name := range []string{"paper_close_prompt", "thesis_accept", "theme_adopt", "paper_open_prompt"} {
		if _, err := SetTrust(f.ctx, f.pool, name, &on, nil, "you", now); !errors.As(err, &c) || !strings.Contains(err.Error(), "always waits") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"budget_set", "model_policy_set", "live_mode", "real_money"} {
		if _, err := SetTrust(f.ctx, f.pool, name, &on, nil, "you", now); !errors.As(err, &c) || !strings.Contains(err.Error(), "tier 3") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// a record: 22 research proposals over 30 days, 20 accepted
	run := f.one(`insert into lead_runs (day, trigger, status, digest_hash, digest) values (current_date - 31, 'replay', 'done', 'h', '{}') returning id::text`)
	for i := 0; i < 22; i++ {
		st := "done"
		if i >= 20 {
			st = "denied"
		}
		ch := f.one(`insert into lead_chains (run_id, kind, title, reason, status, expires_at, created_at) values ($1, 'single', '[t]', '[r]', 'done', now(), now() - interval '30 days') returning id::text`, run)
		f.exec(`insert into lead_proposals (chain_id, seq, action_type, subject_id, reason, if_denied, evidence, status, expires_at, created_at, decided_at)
			values ($1, 1, 'research', $2, '[a reason]', '[if denied]', '[{"ref":"E1"}]', $3, now(), now() - interval '30 days' + ($4 || ' hours')::interval, now() - interval '29 days')`,
			ch, f.watch, st, fmt.Sprint(i))
	}
	views, err := ReadTypes(f.ctx, f.pool, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		if v.Type == "research" && (!v.Eligible || v.AutoAccept) {
			t.Fatalf("research %+v", v)
		}
		if v.AutoAccept {
			t.Fatalf("%s starts trusted", v.Type)
		}
	}
	if _, err := SetTrust(f.ctx, f.pool, "research", &on, nil, "you", now); err != nil {
		t.Fatal(err)
	}
	if f.one(`select count(*)::text from lead_events where kind = 'opt_in'`) != "1" {
		t.Fatal("the opt in was not logged")
	}
	// a new single research chain accepts itself; a mixed one does not
	// the research batch accepts itself; the chains holding other types wait
	ids := startAndIngest(f)
	if n := AutoAccept(f.ctx, f.pool, f.engine(), ids, time.Now().UTC()); n != 1 {
		t.Fatalf("auto accepted %d chains", n)
	}
	if f.one(`select count(*)::text from lead_chains where status = 'pending'`) != "2" {
		t.Fatal("a chain with an untrusted type accepted itself")
	}
	if f.one(`select auto_accepted::text || ':' || status from lead_chains where id = $1`, f.chainByKind("batch")) != "true:running" {
		t.Fatal("not marked auto accepted")
	}
	if f.one(`select severity from notifications where dedupe_key = 'lead_chain:' || $1`, f.chainByKind("batch")) != "worth_knowing" {
		t.Fatal("an auto accepted chain should be worth knowing, with its undo")
	}
	off := false
	if _, err := SetTrust(f.ctx, f.pool, "research", &off, nil, "you", now); err != nil {
		t.Fatal(err)
	}
}
func TestPGTrackRecordAndUndo(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	batch := f.chainByKind("batch")
	if err := DecideChain(f.ctx, f.pool, f.engine(), batch, Decision{Accept: true, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	f.tick(2)
	p1 := f.one(`select id::text from lead_proposals where chain_id = $1 and subject_id = $2`, batch, f.held)
	p2 := f.one(`select id::text from lead_proposals where chain_id = $1 and subject_id = $2`, batch, f.watch)
	// undo while queued cancels the job; once it ran, the spend is final
	if line, err := Undo(f.ctx, f.pool, p1); err != nil || !strings.Contains(line, "cancelled") {
		t.Fatalf("undo queued: %q %v", line, err)
	}
	job2 := f.one(`select job_id::text from lead_proposals where id = $1`, p2)
	f.exec(`update jobs set status = 'running' where id = $1`, job2)
	var c Conflict
	if _, err := Undo(f.ctx, f.pool, p2); !errors.As(err, &c) || !strings.Contains(err.Error(), "spend is final") {
		t.Fatalf("undo running: %v", err)
	}
	// a finished deep dive that changed the verdict grades well at 7 days
	f.exec(`update jobs set status = 'done' where id = $1`, job2)
	f.tick(2)
	rjob := f.one(`insert into jobs (kind, subject, status) values ('research', '{}', 'done') returning id::text`)
	runID := f.one(`insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'fake', 'x') returning id::text`, rjob)
	f.exec(`insert into reports (subject_id, run_id, direction, value_word, created_at) values ($1, $2, 'neutral', 'neutral', now() - interval '20 days')`, f.watch, runID)
	f.exec(`insert into reports (subject_id, run_id, direction, value_word, created_at) values ($1, $2, 'undervalued', 'undervalued', now() - interval '9 days')`, f.watch, runID)
	f.exec(`update lead_proposals set decided_at = now() - interval '10 days', status = 'done' where id = $1`, p2)
	n, err := Score(f.ctx, f.pool, time.Now().UTC())
	if err != nil || n == 0 {
		t.Fatalf("scored %d %v", n, err)
	}
	if got := f.one(`select (outcome->'d7'->>'grade') || ':' || (outcome->'d7'->>'verdict_changed') from lead_proposals where id = $1`, p2); got != "good:true" {
		t.Fatalf("outcome %s", got)
	}
	r := ReadRecord(f.ctx, f.pool, "research", time.Now().UTC())
	if r.Outcomes.Good != 1 || r.Accepted < 2 {
		t.Fatalf("record %+v", r)
	}
	f.exec(`delete from reports where run_id = $1`, runID)
	f.exec(`delete from runs where id = $1`, runID)
}
