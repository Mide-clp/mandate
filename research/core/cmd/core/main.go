// The core service: migrations, the HTTP API, the static console and the
// scheduler, in one static binary.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
	"github.com/mide-clp/mandate/research/core/internal/api"
	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/lead"
	"github.com/mide-clp/mandate/research/core/internal/notify/watch"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scheduler"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/core/internal/themes"
	"github.com/mide-clp/mandate/research/core/internal/tokens"
	"github.com/mide-clp/mandate/research/core/internal/trading/promoter"
	"github.com/mide-clp/mandate/research/core/internal/workflow"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// secret reads NAME first (.env), else the file NAME_FILE names.
func secret(envName string) string {
	if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
		return v
	}
	if path := os.Getenv(envName + "_FILE"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe the running server and exit 0 if healthy")
	scrubApply := flag.Bool("apply", false, "with -value-backfill or -watch-picks: write the changes (without it the run is a dry run)")
	watchPicks := flag.Bool("watch-picks", false, "one-off: put coins watched before Watch added them to Mandate picks on that list (with -apply to write), then exit")
	liveQuotes := flag.Bool("live-quotes", true, "with -watch-picks: quote a coin with no stored mark live from the price sources (false uses stored marks only)")
	valueBackfill := flag.Bool("value-backfill", false, "one-off: give every scored report without a value axis one, from stored report data, no AI (with -apply to write), then exit")
	flag.Parse()
	addr := env("CORE_ADDR", ":8787")

	if *healthcheck {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1" + addr + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *valueBackfill {
		os.Exit(runBackfill(ctx, *scrubApply))
	}
	if *watchPicks {
		os.Exit(runWatchPicks(ctx, *scrubApply, *liveQuotes))
	}

	var pool = mustConnect(ctx)
	defer pool.Close()

	applied, err := migrate(ctx, pool)
	if err != nil {
		log.Fatalf("migrate: %v", err)
	}
	log.Printf("migrations applied: %d %v", len(applied), applied)

	// Settings: environment values seed rows only on the first start; after
	// that the database wins and every reader reads it live.
	knobs.SeedFromEnv(ctx, func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	})
	seedSwitches(ctx, pool)
	installCoinGeckoCeiling(ctx, pool)
	if err := settings.BootstrapBudgets(ctx, pool); err != nil {
		log.Printf("settings: budgets: %v", err)
	}
	// Every step runs on Gemini here (worker/config/models.yaml and the policy
	// version migration 0016 seeds), so the one-model-from-each-service fill
	// (settings.FillThreePolicy) is not run.
	// In-app notifications hear a loop that crashed and restarted, and a
	// daily pass that ran late because its slot went by while the core was
	// down; set before any loop starts.
	loops.OnRestart = watch.LoopRestarted(pool)
	loops.OnOverdue = watch.LoopOverdue(pool)
	catalog := settings.NewCatalog(pool)
	loops.Go(ctx, "settings.catalog", catalog.Loop)
	loops.Go(ctx, "settings.housekeeping", func(ctx context.Context) { settings.Housekeeping(ctx, pool) })

	wall, _ := strconv.Atoi(env("WORKER_WALL_SECONDS", "1200"))
	loops.Go(ctx, "scheduler.reap", func(ctx context.Context) { scheduler.Reap(ctx, pool, wall, time.Minute) })
	loops.Go(ctx, "scheduler.score", func(ctx context.Context) { scheduler.ScoreReports(ctx, pool, 15*time.Second) })

	svc := clients.NewClients(env("MANDATE_RESEARCH_WORKSPACE", "") + "/snapshots")
	loops.Go(ctx, "retro", func(ctx context.Context) { retro.Loop(ctx, pool, svc) })
	loops.Go(ctx, "promoter", func(ctx context.Context) { promoter.Loop(ctx, pool, svc) })
	// The Solana mint and CoinGecko id of researched subjects (data
	// services only), and the dead token rule (off while dead_token_days is 0).
	loops.Go(ctx, "tokens.resolve", func(ctx context.Context) { tokens.Loop(ctx, pool, svc) })
	loops.Go(ctx, "scheduler.dead_tokens", func(ctx context.Context) { scheduler.DeadTokens(ctx, pool, svc) })
	// The re-research trigger: off until rerearch_enabled, and it queues
	// nothing while every AI service is off.
	loops.Go(ctx, "scheduler.rerearch", func(ctx context.Context) { scheduler.Rerearch(ctx, pool) })

	// Standing subjects: prices, portfolio snapshots, the nightly fact pack and
	// monitor schedule, alert rules, and the workflow stage driver.
	loops.Go(ctx, "prices", func(ctx context.Context) { prices.Loop(ctx, pool) })
	loops.Go(ctx, "portfolio.snapshots", func(ctx context.Context) { portfolio.SnapshotLoop(ctx, pool) })
	loops.Go(ctx, "portfolio.schedule", func(ctx context.Context) { portfolio.ScheduleLoop(ctx, pool) })
	// Stocks on any list or in the book get their identity (CIK, exchange as
	// the MIC in chain, SIC, sector, industry) from SEC EDGAR and one FMP
	// profile call each, once per start for those that have none.
	loops.Go(ctx, "equity.backfill", func(ctx context.Context) { equity.BackfillAtStart(ctx, pool) })
	loops.Go(ctx, "alerts", func(ctx context.Context) { alerts.Loop(ctx, pool) })
	// In-app notifications from the events and conditions no alert covers
	// (core/internal/notify/watch): failed jobs, finished deep dives, a
	// failing feed, finds waiting for sign-off and the rest. No AI, no spend.
	loops.Go(ctx, "notify.watch", func(ctx context.Context) {
		watch.Loop(ctx, &watch.Watcher{Pool: pool, Cause: api.PlainCause})
	})
	// The workflow driver. The PR stage gets a GitHub client only from the
	// fine-grained token in GITHUB_PR_TOKEN_FILE (never the classic token in
	// GITHUB_API_TOKEN_FILE); without one it parks with the reason. Prompt
	// and code proposals are judged on the eval set replayed from recorded
	// replies (ReplayEvalFrom: the worker's eval_replay job, no AI). The
	// driver also runs the weekly watch schedule, off until the knob
	// weekly_watch_enabled is turned on.
	prOpener, prOff := workflow.PROpenerFromEnv()
	wfDeps := workflow.Deps{GitHub: prOpener, GitHubOff: prOff, ReplayEval: workflow.ReplayEvalFrom(pool),
		LeadApply: &lead.Applier{Pool: pool}}
	loops.Go(ctx, "workflow.driver", func(ctx context.Context) { workflow.Driver(ctx, pool, wfDeps) })
	// The lead agent (migration 0060): off until the operator switches it on
	// from its page. It reads the day at schedule_lead, proposes, and runs
	// nothing before the operator accepts; accepted chains run through the
	// workflow driver above.
	loops.Go(ctx, "lead", func(ctx context.Context) { lead.Loop(ctx, pool) })

	// The cost ledger: price the runs that predate it once, then poll the
	// provider balances and reports and audit the caches nightly.
	money := ledger.NewService(pool)
	if table := ledger.InForce(ctx, pool); table == nil {
		log.Printf("ledger: no price table")
	} else if n, err := ledger.Backfill(ctx, pool, table); err != nil {
		log.Printf("ledger: backfill: %v", err)
	} else if n > 0 {
		log.Printf("ledger: backfilled %d rows with price table %s", n, table.Version)
	}
	loops.Go(ctx, "ledger", money.Loop)
	// Discovery always starts; Settings decides live whether it looks
	// (feeds_enabled, seeded once from FEEDS_ENABLED) and how often.
	scheduler.Feeds(ctx, pool, svc)
	loops.Go(ctx, "scheduler.gate", func(ctx context.Context) { scheduler.Gate(ctx, pool, svc, 20*time.Second) })
	loops.Go(ctx, "scheduler.scout", func(ctx context.Context) { scheduler.Scout(ctx, pool, 30*time.Second) })
	// Sign-off (0032): narrates each find that began waiting for the
	// user, with what its deep dive would cost.
	loops.Go(ctx, "signoff.announce", func(ctx context.Context) { signoff.Loop(ctx, pool, 15*time.Second) })
	log.Printf("discovery: feeds, gate and scout loops started (Settings switches them)")
	// Themes: the daily scan at schedule_themes and the
	// 15 minute status pass. The stage is off until themes_enabled is on; the
	// status of adopted themes is derived whatever the switch.
	loops.Go(ctx, "themes", func(ctx context.Context) { themes.Loop(ctx, pool, svc) })

	srv := api.New(pool, secret("CORE_TOKEN"), env("CONSOLE_DIR", "/console/build")).WithLedger(money).WithClients(svc).
		WithSettings(&settings.API{Pool: pool, Catalog: catalog})
	loops.Go(ctx, "api.undo", srv.UndoLoop)
	loops.Go(ctx, "api.sessions", srv.SessionLoop)
	httpServer := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	loops.Safe("http.shutdown", func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	})
	log.Printf("core listening on %s", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// migrate applies pending migrations under the advisory lock, after a data
// snapshot into MANDATE_RESEARCH_MIGRATE_SNAPSHOT_DIR (default
// $MANDATE_RESEARCH_WORKSPACE/backups/premigrate). MANDATE_RESEARCH_MIGRATE_SNAPSHOT=off skips
// the snapshot. With MIGRATE_DATABASE_URL set (the separate roles switch)
// it migrates on its own short lived pool as the schema owner.
func migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	opt := db.Options{}
	if env("MANDATE_RESEARCH_MIGRATE_SNAPSHOT", "on") != "off" {
		opt.SnapshotDir = env("MANDATE_RESEARCH_MIGRATE_SNAPSHOT_DIR", "")
		if opt.SnapshotDir == "" && env("MANDATE_RESEARCH_WORKSPACE", "") != "" {
			opt.SnapshotDir = env("MANDATE_RESEARCH_WORKSPACE", "") + "/backups/premigrate"
		}
		if opt.SnapshotDir == "" {
			log.Printf("migrate: no MANDATE_RESEARCH_WORKSPACE or MANDATE_RESEARCH_MIGRATE_SNAPSHOT_DIR; no pre-migration snapshot")
		}
		opt.SnapshotKeep, _ = strconv.Atoi(env("MANDATE_RESEARCH_MIGRATE_SNAPSHOT_KEEP", "5"))
	}
	if os.Getenv("MIGRATE_DATABASE_URL") == "" {
		return db.MigrateWith(ctx, pool, opt)
	}
	owner, err := db.ConnectTo(ctx, db.MigrateDSN())
	if err != nil {
		return nil, fmt.Errorf("connect as the migration role: %w", err)
	}
	defer owner.Close()
	return db.MigrateWith(ctx, owner, opt)
}

// mustConnect retries for a minute so the core can start beside Postgres.
func mustConnect(ctx context.Context) *pgxpool.Pool {
	var last error
	for i := 0; i < 30; i++ {
		pool, err := db.Connect(ctx)
		if err == nil {
			return pool
		}
		last = err
		time.Sleep(2 * time.Second)
	}
	log.Fatal(fmt.Errorf("connect: %w", last))
	return nil
}
