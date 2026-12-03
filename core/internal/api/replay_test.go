package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestPlayInvestigation records a worker's run (claim, two tool calls, a
// claim, a memo citing a fact), then plays the recording into a fresh
// database whose ids start elsewhere: the run must end proposed with the
// memo's fact token pointing at the new fact.
func TestPlayInvestigation(t *testing.T) {
	recording := filepath.Join(t.TempDir(), "investigation.jsonl")
	f := runsSetup(t, func(s *Server) { s.RecordInternal = recording })
	team, runID, sess := f.claimed()
	f.post("/internal/controls?team_id=1", nil) // a poll the player skips
	if code, _ := f.post(fmt.Sprintf("/internal/sessions/%d/start", sess["token"]), map[string]any{"team_id": team}); code != 200 {
		t.Fatal("start")
	}
	holdings, _ := f.step(team, runID, sess["token"], 1, "vault_holdings", map[string]any{})
	_, plansAns := f.step(team, runID, sess["token"], 2, "candidate_plans", map[string]any{})
	var planID int64
	for _, x := range plansAns["plans"].([]any) {
		if p := x.(map[string]any); p["within_caps"] == true && planID == 0 {
			planID = num(p["id"])
		}
	}
	code, out := f.post(fmt.Sprintf("/internal/runs/%d/claims", runID), map[string]any{"team_id": team, "session_id": sess["token"],
		"claims": []map[string]any{{"text": fmt.Sprintf("The total is {fact:%d}.", holdings[0]), "kind": "price", "supports": true, "fact_ids": []int64{holdings[0]}}}})
	if code != 200 || len(out["kept"].([]any)) != 1 {
		t.Fatalf("claims: %v", out)
	}
	memo := map[string]any{"decision": "propose", "headline": "Sell part of the largest position.", "plan_id": planID,
		"paragraphs": []map[string]any{{"n": 1, "heading": "Finding", "text": fmt.Sprintf("The vault total is {fact:%d}.", holdings[0]), "fact_ids": []int64{holdings[0]}}}}
	if code, out := f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": memo}); code != 200 || out["status"] != "done" {
		t.Fatalf("memo: %d %v", code, out)
	}

	// A fresh database, every id sequence moved on so no recorded id is valid.
	g := runsSetup(t)
	ctx := context.Background()
	if _, err := g.pool.Exec(ctx, `select setval(c.oid, 700) from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where c.relkind = 'S' and n.nspname = 'mandate' and c.relname !~ '^(team|treasury|policy)'`); err != nil {
		t.Fatal(err)
	}
	if _, err := g.st.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	rf, err := os.Open(recording)
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	n, err := g.srv.PlayInvestigation(ctx, rf)
	if err != nil || n == 0 {
		t.Fatalf("play: %d %v", n, err)
	}
	var newRun int64
	var stamp string
	if err := g.pool.QueryRow(ctx, `select id, status from mandate.run order by id desc limit 1`).Scan(&newRun, &stamp); err != nil {
		t.Fatal(err)
	}
	code, run := g.get(fmt.Sprintf("/api/runs/%d", newRun))
	if code != 200 || run["stamp"] != "proposed" || newRun == runID {
		t.Fatalf("replayed run %d (%s): %d %v", newRun, stamp, code, run["stamp"])
	}
	var text string
	if err := g.pool.QueryRow(ctx, `select text from mandate.claim where run_id = $1`, newRun).Scan(&text); err != nil {
		t.Fatal(err)
	}
	// The token names a fact the new run fetched (a fact a check already
	// stored keeps its id; one the tools made is renumbered).
	allowed, err := g.s.RunFactIDs(ctx, g.demo.ID, newRun)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if _, err := fmt.Sscanf(text, "The total is {fact:%d}.", &id); err != nil || !allowed[id] {
		t.Fatalf("claim %q cites a fact outside the run %v", text, allowed)
	}
	// Played once: a second play finds no queued run and sends nothing.
	rf2, _ := os.Open(recording)
	defer rf2.Close()
	if n, err := g.srv.PlayInvestigation(ctx, rf2); n != 0 || err != nil {
		t.Fatalf("second play: %d %v", n, err)
	}
}
