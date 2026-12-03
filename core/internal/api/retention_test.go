package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/store"
)

// TestPruneKeepsWhatBacksAProposal: after 180 days, readings and saved
// answers go, except those behind a run that reached a proposal; a pruned
// answer still opens, saying it was removed.
func TestPruneKeepsWhatBacksAProposal(t *testing.T) {
	f := runsSetup(t)
	ctx := context.Background()
	team, runID, sess := f.claimed()
	holdings, _ := f.step(team, runID, sess["token"], 1, "vault_holdings", map[string]any{})
	var keptHash, goneHash string
	// a fact the run's tool returned that names a saved answer
	if err := f.pool.QueryRow(ctx, `select response_hash from mandate.fact where id = any($1) and response_hash is not null limit 1`, holdings).Scan(&keptHash); err != nil {
		t.Fatal(err)
	}
	var treasury int64
	_ = f.pool.QueryRow(ctx, `select treasury_id from mandate.run where id = $1`, runID).Scan(&treasury)
	if _, err := f.pool.Exec(ctx, `insert into mandate.proposal (team_id, treasury_id, run_id, status, reason, evidence, expires_at)
		values ($1, $2, $3, 'not_filed', 'test', $4, now() + interval '1 day')`, team, treasury, runID, []int64{holdings[0]}); err != nil {
		t.Fatal(err)
	}
	var before int
	_ = f.pool.QueryRow(ctx, `select count(*) from mandate.reading`).Scan(&before)

	got, err := f.s.Prune(ctx, time.Now().Add(24*time.Hour)) // everything is "old"
	if err != nil {
		t.Fatal(err)
	}
	if got.Answers == 0 {
		t.Fatalf("nothing pruned: %+v", got)
	}
	var keptBody bool
	_ = f.pool.QueryRow(ctx, `select body is not null from mandate.response where hash = $1`, keptHash).Scan(&keptBody)
	if err := f.pool.QueryRow(ctx, `select hash from mandate.response where body is null limit 1`).Scan(&goneHash); err != nil || !keptBody {
		t.Fatalf("an answer behind the proposal kept: %v; one pruned: %v", keptBody, err)
	}
	var after int
	_ = f.pool.QueryRow(ctx, `select count(*) from mandate.reading`).Scan(&after)
	if after == 0 || after >= before {
		// the readings of the check the run was sized from stay; others go
		t.Fatalf("readings %d -> %d", before, after)
	}
	code, out := f.get(fmt.Sprintf("/api/responses/%s?team=%d", goneHash, team))
	if code != 200 || out["pruned"] != true || out["note"] == nil {
		t.Fatalf("pruned answer: %d %v", code, out)
	}
	_ = store.RetentionDays
}
