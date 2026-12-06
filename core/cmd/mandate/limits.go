package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/vault"
	"github.com/mide-clp/mandate/internal/visitor"
)

// Ceilings on the providers every part shares, from the environment:
//
//	MANDATE_RPC_PER_DAY        Solana RPC calls a day, every part together (20000; 0: none)
//	MANDATE_RPC_PER_MINUTE     Solana RPC calls a minute, per process (120)
//	MANDATE_AI_DAILY_USD       AI work a day in dollars, notes and teams together (15)
//	MANDATE_AI_JOBS_PER_DAY    AI work items the worker may take a day (400)
//
// CoinGecko has its ceilings by part (MANDATE_*_CG_PER_DAY, beside each
// part); a team's own daily AI limit and the notes' still apply inside these.
func limitProviders(pool *pgxpool.Pool) {
	perDay := envZero("RPC_PER_DAY", 20000)
	perMin := envZero("RPC_PER_MINUTE", 120)
	vault.LimitRPC(fairuse.PGCounter{Pool: pool}, fairuse.Limit{PerMinute: float64(perMin), Burst: max(1, perMin/3),
		PerDay: perDay, MaxWait: 15 * time.Second})
}

// envZero is envInt that keeps an explicit 0.
func envZero(name string, def int) int {
	if n, err := strconv.Atoi(env(name, "")); err == nil && n >= 0 {
		return n
	}
	return def
}

const (
	aiSubject  = "ai"
	aiResource = "jobs"
)

// aiGate is the worker's AI ceiling: no item is handed out once the day's
// AI work (every note's and every team's cost rows) reaches
// MANDATE_AI_DAILY_USD or the day's items MANDATE_AI_JOBS_PER_DAY.
func aiGate(pool *pgxpool.Pool) (allow func(context.Context) bool, done func(context.Context)) {
	usd := 15.0
	if v, err := strconv.ParseFloat(env("AI_DAILY_USD", ""), 64); err == nil && v >= 0 {
		usd = v
	}
	jobs := envZero("AI_JOBS_PER_DAY", 400)
	counter := fairuse.PGCounter{Pool: pool}
	day := func() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }
	allow = func(ctx context.Context) bool {
		n, err := counter.Count(ctx, day(), aiSubject, aiResource)
		if err != nil || n >= jobs {
			return false
		}
		var spent float64
		if err := pool.QueryRow(ctx, `select coalesce((select sum(usd) from mandate.ai_cost where at >= $1), 0)::float8
			+ coalesce((select sum(usd) from mandate.analyst_cost where at >= $1), 0)::float8`, day()).Scan(&spent); err != nil {
			return false
		}
		return spent < usd
	}
	done = func(ctx context.Context) {
		if _, _, err := counter.Incr(ctx, day(), aiSubject, aiResource, 1<<30); err != nil {
			log.Printf("ai ceiling: count: %v", err)
		}
	}
	return allow, done
}

// useLimits bounds the public routes per visitor and per signed-in wallet
// (api.VisitorLimits) and the worker's AI work (aiGate).
func useLimits(srv *api.Server, pool *pgxpool.Pool) {
	// MANDATE_VISITOR_LOOKUPS_PER_DAY: coin, wallet and search pages one
	// visitor may open a day (400)
	limits := map[string]fairuse.Limit{}
	for k, v := range api.VisitorLimits {
		limits[k] = v
	}
	look := limits[api.UseLookup]
	look.PerDay = envZero("VISITOR_LOOKUPS_PER_DAY", look.PerDay)
	limits[api.UseLookup] = look
	srv.Visitors = fairuse.New(fairuse.PGCounter{Pool: pool}, limits)
	visitorLimits = srv.Visitors
	srv.AIAllow, srv.AIDone = aiGate(pool)
}

// gateAI is aiGate around the analyst's own internal routes.
func gateAI(pool *pgxpool.Pool, next http.Handler) http.Handler {
	allow, done := aiGate(pool)
	return api.AIGate(allow, done, next)
}

// visitorLimits is the server's visitor limiter, for work started on a
// visitor's behalf away from its own route (takeVisitor).
var visitorLimits *fairuse.Limiter

// takeVisitor takes one of use from the asking visitor's share, and from
// the signed-in wallet's when there is one. A request from no visitor (a
// loop, the worker) takes nothing.
func takeVisitor(ctx context.Context, use string) error {
	if visitorLimits == nil {
		return nil
	}
	for _, sub := range visitor.From(ctx) {
		if err := visitorLimits.Take(ctx, sub, use); err != nil {
			return err
		}
	}
	return nil
}

// visitorSpent says whether the asking visitor has used the day's share of
// use, without taking from it.
func visitorSpent(ctx context.Context, use string) bool {
	if visitorLimits == nil {
		return false
	}
	for _, sub := range visitor.From(ctx) {
		if used, allowance, err := visitorLimits.Used(ctx, sub, use); err == nil && allowance > 0 && used >= allowance {
			return true
		}
	}
	return false
}
