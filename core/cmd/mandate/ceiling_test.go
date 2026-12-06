package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

// One ceiling for the day counts the notes, the teams and the research
// engine together; when the engine's copy is stale no AI call is made.
func TestOneCeiling(t *testing.T) {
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
	t.Setenv("MANDATE_AI_DAILY_USD", "5")
	near := func(got, want float64) bool { return got > want-0.001 && got < want+0.001 }
	if left, ok := aiLeft(ctx, pool); !ok || !near(left, 5) {
		t.Fatalf("nothing spent: %v %v", left, ok)
	}
	var note int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ('m', 'AAA', 'ready') returning id`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_cost (note_id, role, model, tokens_in, tokens_out, usd, at) values ($1, 'analyst', 'm', 1, 1, 1.5, now())`, note); err != nil {
		t.Fatal(err)
	}
	// the engine's spend, as the core copies it
	spent := func(context.Context, time.Time) (float64, error) { return 2.66, nil }
	cctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { keepEngineSpend(cctx, pool, spent); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if left, ok := aiLeft(ctx, pool); ok && near(left, 5-1.5-2.66) {
			break
		}
		if time.Now().After(deadline) {
			left, ok := aiLeft(ctx, pool)
			t.Fatalf("with the engine's spend: %v %v", left, ok)
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	<-done
	// a stale copy: closed
	if _, err := pool.Exec(ctx, `update mandate.ai_spend_other set read_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if _, ok := aiLeft(ctx, pool); ok {
		t.Fatal("a stale copy of the engine's spend was counted on")
	}
}
