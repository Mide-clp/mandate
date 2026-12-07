package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

// What ties a treasury's coin to its team: a proposal about it that still
// waits comes first, then a broken rule whose prepared fix is about it;
// another coin, or another team, has no tie.
func TestTieOf(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return id
	}
	multisig, vault := "Msig"+strings.Repeat("A", 40), "Vault"+strings.Repeat("B", 39)
	team := one(`insert into mandate.team (name, multisig, created_by) values ('Orbit', $1, 'w') returning id`, multisig)
	other := one(`insert into mandate.team (name, multisig, created_by) values ('Other', 'm2', 'w') returning id`)
	tr := one(`insert into mandate.treasury (team_id, name, multisig, vault) values ($1, 'Orbit', $2, $3) returning id`, team, multisig, vault)
	pol := one(`insert into mandate.policy (team_id, treasury_id, version, status) values ($1, $2, 1, 'active') returning id`, team, tr)
	line := one(`insert into mandate.policy_line (team_id, policy_id, line_id, metric, op, threshold, unit, number, severity, sentence)
		values ($1, $2, 'l1', 'concentration', 'lte', 0.3, 'share', 2, 'act', 'No coin above 30% of the treasury.') returning id`, team, pol)
	breach := one(`insert into mandate.breach (team_id, treasury_id, policy_line_id) values ($1, $2, $3) returning id`, team, tr, line)
	plan := one(`insert into mandate.plan (team_id, breach_id, kind, sell_mint, buy_mint, sell_amount) values ($1, $2, 'swap', 'coinA', 'usdc', 10) returning id`, team, breach)

	st := store.New(pool)
	// the Squads address and the vault both find the team and its vault
	for _, a := range []string{multisig, vault} {
		v, tm, err := vaultOf(ctx, st, a)
		if err != nil || tm == nil || tm.ID != team || v != vault {
			t.Fatalf("vaultOf(%s…): %q %+v %v", a[:5], v, tm, err)
		}
	}
	if rulesChecked(ctx, pool, team) {
		t.Fatal("rules read as checked before any check")
	}
	// a broken rule whose fix sells the coin
	tie := tieOf(ctx, pool, team, "coinA")
	if tie == nil || tie.Kind != "rule" || tie.RuleNumber == nil || *tie.RuleNumber != 2 ||
		tie.Line != "A rule of your team is broken on it: no coin above 30% of the treasury." {
		t.Fatalf("rule tie: %+v", tie)
	}
	if tieOf(ctx, pool, team, "coinB") != nil || tieOf(ctx, pool, other, "coinA") != nil {
		t.Fatal("a coin or a team with nothing got a tie")
	}
	// a proposal about it that waits comes first
	prop := one(`insert into mandate.proposal (team_id, treasury_id, plan_id, breach_id, status, title, reason, evidence, expires_at)
		values ($1, $2, $3, $4, 'filed', 'Sell 10 AAA for USDC', 'r', '{1}', now() + interval '1 day') returning id`, team, tr, plan, breach)
	tie = tieOf(ctx, pool, team, "coinA")
	if tie == nil || tie.Kind != "proposal" || tie.ProposalNumber == nil || *tie.ProposalNumber != prop || !strings.Contains(tie.Line, "Sell 10 AAA for USDC.") {
		t.Fatalf("proposal tie: %+v", tie)
	}
	// once it is carried out and the rule is back inside, nothing ties it
	if _, err := pool.Exec(ctx, `update mandate.proposal set status = 'executed' where id = $1`, prop); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update mandate.breach set closed_at = now() where id = $1`, breach); err != nil {
		t.Fatal(err)
	}
	if tie := tieOf(ctx, pool, team, "coinA"); tie != nil {
		t.Fatalf("a closed rule still ties: %+v", tie)
	}
	if _, err := pool.Exec(ctx, `update mandate.policy_line set last_checked_at = now() where id = $1`, line); err != nil {
		t.Fatal(err)
	}
	if !rulesChecked(ctx, pool, team) {
		t.Fatal("rules read as not checked after a check")
	}
}
