package retro

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// RunAtHour and RunAtMinute are the daily UTC time of the retro: 00:50,
// after CoinGecko's completed day has landed.
const (
	RunAtHour   = 0
	RunAtMinute = 50
)

// SampleSnapshots writes today's market snapshot for every active subject.
func SampleSnapshots(ctx context.Context, pool *pgxpool.Pool, svc *clients.Clients) (int, error) {
	svc.HTTP.ResetMemo()
	return SampleSnapshotsWith(ctx, NewPGStore(pool), NewLiveMarket(svc), time.Now().UTC())
}

// CheckSources re-fetches every cited URL not yet checked today.
func CheckSources(ctx context.Context, pool *pgxpool.Pool, httpClient *clients.Client) (int, error) {
	return CheckSourcesWith(ctx, NewPGStore(pool), httpClient, time.Now().UTC())
}

// Grade writes outcome rows for every report whose horizon has passed.
func Grade(ctx context.Context, pool *pgxpool.Pool, svc *clients.Clients, now time.Time) (int, error) {
	return GradeWith(ctx, NewPGStore(pool), NewLiveMarket(svc), now)
}

// RunOnce does one full retro pass: snapshots, source checks, grading.
// Each step logs and the next still runs, so a failing price service does
// not block source checks. Safe to call from an API handler.
func RunOnce(ctx context.Context, store Store, market Market, fetch Fetcher, now time.Time) {
	if c, ok := fetch.(*clients.Client); ok {
		c.ResetMemo()
	}
	if n, err := SampleSnapshotsWith(ctx, store, market, now); err != nil {
		log.Printf("retro: snapshots: %v", err)
	} else {
		log.Printf("retro: %d market snapshot(s) written", n)
	}
	if n, err := CheckSourcesWith(ctx, store, fetch, now); err != nil {
		log.Printf("retro: source checks: %v", err)
	} else {
		log.Printf("retro: %d source check(s) recorded", n)
	}
	if n, err := GradeWith(ctx, store, market, now); err != nil {
		log.Printf("retro: grade: %v", err)
	} else {
		log.Printf("retro: %d outcome(s) graded", n)
	}
}

// LoopName is the loop_runs row of the daily retro pass.
const LoopName = "retro"

// Loop runs until ctx ends, doing one retro pass at 00:50 UTC every day,
// and one at start when the last recorded pass finished before the most
// recent 00:50 (the core is redeployed often, so a slot is easily missed).
// Start it from main with: loops.Go(ctx, "retro", func(ctx context.Context) { retro.Loop(ctx, pool, svc) })
func Loop(ctx context.Context, pool *pgxpool.Pool, svc *clients.Clients) {
	store := NewPGStore(pool)
	market := NewLiveMarket(svc)
	// the time is Settings (schedule_grading) in the operator's zone
	loops.DailyAt(ctx, pool, LoopName, knobs.SlotOf(pool, "schedule_grading", RunAtHour, RunAtMinute), nil, func(ctx context.Context, now time.Time) error {
		RunOnce(ctx, store, market, svc.HTTP, now.UTC())
		return nil
	})
}

// NextRun is the next 00:50 UTC strictly after now.
func NextRun(now time.Time) time.Time {
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), RunAtHour, RunAtMinute, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}
