package main

import (
	"context"
	"log"
	"os"

	"github.com/mide-clp/mandate/research/core/internal/scheduler"
)

// runBackfill is the -value-backfill mode: no migrations, no loops, one
// report. It gives every scored report without a value axis one, from the
// report's stored valuation and evidence components; no model is called
// and the evidence figure and its label are kept. Take a database dump
// first; run once without -apply, read the report, then run with -apply.
// Needs migration 0025 (start the new core once).
func runBackfill(ctx context.Context, apply bool) int {
	pool := mustConnect(ctx)
	defer pool.Close()
	exec := func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	rs, err := scheduler.BackfillValues(ctx, pool, exec, apply)
	if err != nil {
		log.Printf("value backfill: %v", err)
		return 1
	}
	scheduler.PrintBackfill(os.Stdout, rs, apply)
	return 0
}
