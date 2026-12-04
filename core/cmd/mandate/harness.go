package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/harness"
)

// loadHarness loads, at start, the rows exported from the research system
// Mandate is built on, when MANDATE_IMPORT_DIR (default /import, a read-only
// mount of DATA_DIR/import) holds a harness-* folder. A file already loaded
// with the same SHA-256 is skipped, so a restart loads nothing new. Nothing
// is served from these rows yet.
func loadHarness(ctx context.Context, pool *pgxpool.Pool) {
	rs, err := harness.LoadAll(ctx, pool, env("IMPORT_DIR", "/import"))
	for _, r := range rs {
		if r.Loaded {
			log.Printf("%s: imported %s (%d rows, sha256 %s)", app.Name, r.File, r.Rows, r.SHA256[:12])
		}
	}
	if err != nil {
		log.Printf("%s: harness import: %v", app.Name, err)
	}
}
