package main

import (
	"context"
	"log"
	"os"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// runWatchPicks is the -watch-picks mode: no migrations, no loops, one
// report. It puts the coins watched before Watch added them to Mandate
// picks on that list (see portfolio.BackfillPicks for the rule). Take a
// database dump first; run once without -apply, read the report, then run
// with -apply. Needs migration 0026 (start the new core once). Prices are
// read from stored marks first, then quoted live from the data sources (no
// AI service is called).
func runWatchPicks(ctx context.Context, apply, live bool) int {
	pool := mustConnect(ctx)
	defer pool.Close()
	var quote portfolio.Quoter
	if live {
		quote = portfolio.LiveQuoter(prices.NewSources())
	}
	rows, err := portfolio.BackfillPicks(ctx, pool, quote, apply)
	if err != nil {
		log.Printf("watch picks: %v", err)
		return 1
	}
	portfolio.PrintBackfill(os.Stdout, rows, apply)
	return 0
}
