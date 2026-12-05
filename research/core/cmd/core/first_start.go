package main

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// seedSwitches writes, on the first start only, the switches this install
// keeps off and the sections it keeps paused; after that Settings and
// Controls win, as with knobs.SeedFromEnv.
//
//	MANDATE_RESEARCH_OFF     comma list of on/off settings to start off
//	                         (feeds_enabled, themes_enabled, ...)
//	MANDATE_RESEARCH_PAUSED  comma list of Controls sections to start paused
//	                         (screen, scout, ...)
func seedSwitches(ctx context.Context, pool *pgxpool.Pool) {
	for _, key := range list(os.Getenv("MANDATE_RESEARCH_OFF")) {
		k, ok := knobs.Find(key)
		if !ok || k.Kind != knobs.Boolean {
			log.Printf("settings: MANDATE_RESEARCH_OFF names %q, not an on/off setting; skipped", key)
			continue
		}
		if _, err := pool.Exec(ctx, `insert into settings (key, value) values ($1, 'false'::jsonb) on conflict (key) do nothing`, key); err != nil {
			log.Printf("settings: %s: %v", key, err)
		}
	}
	for _, stage := range list(os.Getenv("MANDATE_RESEARCH_PAUSED")) {
		if _, ok := controls.Find(stage); !ok || controls.KnobOf(stage) != "" {
			log.Printf("controls: MANDATE_RESEARCH_PAUSED names %q, not a section with its own pause; skipped", stage)
			continue
		}
		if _, err := pool.Exec(ctx, `insert into settings (key, value)
			values ($1, jsonb_build_object('paused', true, 'by', 'mandate', 'at', now(), 'note', 'Off from the first start.'))
			on conflict (key) do nothing`, controls.Setting(stage)); err != nil {
			log.Printf("controls: %s: %v", stage, err)
		}
	}
}

func list(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
