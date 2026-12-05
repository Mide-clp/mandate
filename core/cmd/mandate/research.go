package main

import (
	"context"
	"log"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/research"
)

var (
	researchOnce sync.Once
	researchSeam *research.Seam
)

// useResearch is the seam to the research engine (internal/research), one
// for the process, or nil when it is off. From the environment:
//
//	MANDATE_RESEARCH_URL                research-core on the compose network (http://research-core:8787); empty: off
//	MANDATE_RESEARCH_TOKEN_FILE         its write token, research_core_token in the keys folder
//	MANDATE_RESEARCH_SUBJECTS_PER_DAY   new coins sent for research a UTC day (10; 0: none)
//
// One visitor brings at most api.VisitorLimits[api.UseResearch] new coins
// a day of those.
//
// Coins go in only when a person looks one up on the coin page or holds it
// in a wallet someone signed in with or entered; Mandate sends nothing else.
func useResearch(pool *pgxpool.Pool) *research.Seam {
	researchOnce.Do(func() {
		perDay := 10
		if n, err := strconv.Atoi(env("RESEARCH_SUBJECTS_PER_DAY", "")); err == nil && n >= 0 {
			perDay = n
		}
		researchSeam = research.New(research.Config{
			BaseURL: env("RESEARCH_URL", ""),
			Token:   func() string { return keys.Value(keys.Research) },
			PerDay:  perDay,
			Pool:    pool,
			// a coin new to the engine also takes the visitor's daily share
			Allow: func(ctx context.Context) error { return takeVisitor(ctx, api.UseResearch) },
		})
		switch {
		case researchSeam == nil:
		case !keys.Has(keys.Research):
			log.Printf("research: no write token (research_core_token); research reports are read, no coin is sent")
		default:
			log.Printf("research: coins people bring are sent for research, at most %d new a day", perDay)
		}
	})
	return researchSeam
}
