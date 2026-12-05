package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/core/internal/scheduler"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// replayServices answers DexScreener, the Solana RPC and RugCheck for a
// healthy token, so the gate passes it without the network.
func replayServices(t *testing.T) *clients.Clients {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/", func(w http.ResponseWriter, r *http.Request) {
		mint := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] // the pair is for the token asked about
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"chainId": "solana", "dexId": "raydium", "url": "https://dexscreener.example/solana/pair", "pairAddress": "PAIR",
			"baseToken": map[string]any{"address": mint, "name": "Replay Token", "symbol": "RPLY"},
			"liquidity": map[string]any{"usd": 250000}, "volume": map[string]any{"h24": 125000},
			"pairCreatedAt": time.Now().Add(-30 * 24 * time.Hour).UnixMilli(),
			"info": map[string]any{"websites": []map[string]any{{"url": "https://docs.replaytoken.org"}},
				"socials": []map[string]any{{"type": "twitter", "url": "https://x.com/replaytoken"}}},
		}})
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "getAccountInfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": map[string]any{
				"owner": "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
				"data": map[string]any{"parsed": map[string]any{"type": "mint", "info": map[string]any{
					"mintAuthority": nil, "freezeAuthority": nil, "supply": "1000000", "decimals": 6}}}}}})
		case "getTokenLargestAccounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": []map[string]any{
				{"address": "A", "amount": "200000"}, {"address": "B", "amount": "50000"}}}})
		}
	})
	mux.HandleFunc("/v1/tokens/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"score": 100, "markets": []map[string]any{{"marketType": "raydium", "lp": map[string]any{"lpLockedPct": 100}}}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return clients.NewTestClients(srv.URL)
}

// TestReplayedFindReachesNeedsYou is the end to end run, with no live AI:
// a new find goes through the gate (fake chain services), the scout loop's
// enqueue, the worker (a real worker process, every model reply recorded,
// every fetch replayed from a snapshot: worker/tests/e2e_scripted_worker.py),
// the scorer, and lands in Needs you; the ledger total equals the runs
// total; promote_floor above its score takes it out of Needs you.
//
// Needs MANDATE_RESEARCH_TEST_DSN and MANDATE_RESEARCH_E2E_PYTHON (a Python with the worker's
// requirements); skipped otherwise.
func TestReplayedFindReachesNeedsYou(t *testing.T) {
	python := os.Getenv("MANDATE_RESEARCH_E2E_PYTHON")
	if python == "" {
		t.Skip("MANDATE_RESEARCH_E2E_PYTHON not set")
	}
	pool := testPool(t)
	ctx := context.Background()
	exec1 := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// only this run's jobs in the queue; no kill switch, no floor
	exec1(`update jobs set status = 'cancelled' where status in ('queued', 'running')`)
	// the gate's default thresholds: another test may have left its own
	var thresholds []byte
	_ = pool.QueryRow(ctx, `select value from settings where key = 'gate_thresholds'`).Scan(&thresholds)
	if thresholds != nil {
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `insert into settings (key, value) values ('gate_thresholds', $1) on conflict (key) do update set value = excluded.value`, thresholds)
		})
	}
	exec1(`delete from settings where key in ('kill_switch', 'promote_floor', 'gate_thresholds', 'deep_dive_signoff') or key like 'pause\_%'`)
	tag := time.Now().UTC().Format("20060102150405.000000")
	name := "Replay Token " + tag

	var candID string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, symbol, feeds, status)
		values ('solana', $3, $1, $2, 'token', 'RPLY', '{dexscreener}', 'new') returning id::text`, name, "replay-"+tag,
		"RPLY"+strings.NewReplacer(".", "", "0", "x").Replace(tag)).Scan(&candID); err != nil {
		t.Fatal(err)
	}

	// gate
	cand, err := gate.LoadCandidate(ctx, pool, candID)
	if err != nil {
		t.Fatal(err)
	}
	v, err := gate.Run(ctx, pool, replayServices(t), cand)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Passed {
		t.Fatalf("gate did not pass the replayed find: %v %+v", v.Reasons, v.Soft)
	}
	var status, subjectID string
	if err := pool.QueryRow(ctx, `select status, subject_id::text from candidates where id = $1`, candID).Scan(&status, &subjectID); err != nil {
		t.Fatal(err)
	}
	if status != "gated" || subjectID == "" {
		t.Fatalf("after the gate: status %q subject %q", status, subjectID)
	}

	// scout enqueue, as the scheduler's tick does
	if n, err := scheduler.EnqueueScouts(ctx, pool); err != nil || n < 1 {
		t.Fatalf("enqueue scouts: %d %v", n, err)
	}

	// the worker, on recorded replies: the scout runs and, with sign-off on
	// (the default), the find waits for the operator instead of queueing
	// its deep dive
	if got := runReplayWorker(t, python); got != "scout:done" {
		t.Fatalf("first pass ran %s, want only the scout", got)
	}
	if err := pool.QueryRow(ctx, `select status from candidates where id = $1`, candID).Scan(&status); err != nil || status != "awaiting_signoff" {
		t.Fatalf("after the scout: status %q %v", status, err)
	}
	// the operator signs off; the deep dive runs on the next pass
	if out, err := signoff.Decide(ctx, pool, signoff.Approve, []string{candID}, "you"); err != nil || len(out) != 1 || !out[0].OK {
		t.Fatalf("sign off: %+v %v", out, err)
	}
	if got := runReplayWorker(t, python); got != "research:done" {
		t.Fatalf("second pass ran %s, want the deep dive", got)
	}

	// rating
	if _, err := scheduler.ScoreOnce(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var score float64
	if err := pool.QueryRow(ctx, `select score_total::float8 from reports where subject_id = $1 order by created_at desc limit 1`, subjectID).Scan(&score); err != nil {
		t.Fatalf("no scored report: %v", err)
	}
	// Both axes, and the claim ids the synthesis cited survive into the report
	var evVersion, valVersion, word, band string
	var claimIDs int
	if err := pool.QueryRow(ctx, `select score_version, coalesce(value_version, ''), coalesce(value_word, ''), coalesce(value_band, ''),
		coalesce(cardinality(claim_ids), 0) from reports where subject_id = $1 order by created_at desc limit 1`, subjectID).
		Scan(&evVersion, &valVersion, &word, &band, &claimIDs); err != nil {
		t.Fatal(err)
	}
	if evVersion != "evidence-v1" || valVersion != "value-v1" || word == "" || band == "" {
		t.Fatalf("axes: evidence %q value %q word %q band %q", evVersion, valVersion, word, band)
	}
	if claimIDs == 0 {
		t.Fatal("the report kept no claim ids: the synthesis claim check cannot see them")
	}

	// Needs you
	s := &Server{pool: pool}
	inQueue := func() bool {
		ds, err := s.decisions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			if d.Kind == "promote" && d.EntityID == subjectID {
				return true
			}
		}
		return false
	}
	if !inQueue() {
		t.Fatalf("the researched find (score %.1f) is not in Needs you", score)
	}

	// every cent: the ledger total equals the runs total for this find
	var ledgerSum, runsSum, unpriced string
	if err := pool.QueryRow(ctx, `select
		coalesce((select sum(cost_usd) from cost_ledger where job_id in (select id from jobs where subject_id = $1)), 0)::text,
		coalesce((select sum(cost_usd) from runs where job_id in (select id from jobs where subject_id = $1)), 0)::text,
		(select count(*) from cost_ledger where cost_usd is null and job_id in (select id from jobs where subject_id = $1))::text`,
		subjectID).Scan(&ledgerSum, &runsSum, &unpriced); err != nil {
		t.Fatal(err)
	}
	if ledgerSum != runsSum || ledgerSum == "0" || ledgerSum == "0.00000000" {
		t.Fatalf("ledger %s, runs %s", ledgerSum, runsSum)
	}
	if unpriced != "0" {
		t.Fatalf("%s unpriced rows on a fully recorded run", unpriced)
	}

	// promote_floor above the score: it stops asking
	exec1(`insert into settings (key, value) values ('promote_floor', to_jsonb($1::int))
		on conflict (key) do update set value = excluded.value`, int(score)+1)
	defer exec1(`delete from settings where key = 'promote_floor'`)
	if inQueue() {
		t.Fatalf("promote_floor %d did not hold back a find scoring %.1f", int(score)+1, score)
	}
	t.Logf("replayed find scored %.1f (%s, %s band), ledger %s USD = runs %s USD", score, word, band, ledgerSum, runsSum)
}

// runReplayWorker runs every due job in a worker process on recorded
// replies and returns what ran as "kind:status,...".
func runReplayWorker(t *testing.T, python string) string {
	t.Helper()
	worker, _ := filepath.Abs("../../../worker")
	cmd := exec.Command(python, "-m", "tests.e2e_scripted_worker", t.TempDir())
	cmd.Dir = worker
	cmd.Env = append(os.Environ(), "MANDATE_RESEARCH_TEST_DSN="+os.Getenv("MANDATE_RESEARCH_TEST_DSN"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("worker replay: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var res struct {
		Jobs    []struct{ Kind, Status, Error string }
		Calls   []string
		Refused []string
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &res); err != nil {
		t.Fatalf("worker replay output: %v\n%s", err, out)
	}
	if len(res.Refused) > 0 {
		t.Fatalf("requests left the replay: %v", res.Refused)
	}
	var kinds []string
	for _, j := range res.Jobs {
		kinds = append(kinds, j.Kind+":"+j.Status)
	}
	return strings.Join(kinds, ",")
}
