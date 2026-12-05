package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/callrecord"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/watchset"
)

// The Record (PLAN-v3 M1): every note Mandate itself has written and, once
// a note is 7 days old, its call's result.
//
//	MANDATE_RECORD_CG_PER_DAY  CoinGecko calls "since then, against SOL" may make a day (72; 3 calls an hour at most)
//
// The grading pass runs beside the notes' daily check (notesLoops) through
// the notes' own CoinGecko allowance: one call per note, plus one per hour
// of notes for SOL's or BTC's prices. By hand: mandate notes grade.

// useRecord serves GET /api/record, public and read-only.
func useRecord(srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("RECORD_CG_PER_DAY", 72)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "record", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the Record's CoinGecko calls for today are used")
		}
		return nil
	}
	b := &watchset.Runner{Start: batchStart(), Hour: batchHour()}
	rec := &callrecord.Record{Pool: pool, Tracker: &callrecord.Tracker{CG: cgc}, FirstBatch: func() time.Time { return b.StartsAt(1) },
		Batches: func() []time.Time {
			var out []time.Time
			for d := 1; d <= watchset.Batches; d++ {
				out = append(out, b.StartsAt(d))
			}
			return out
		}}
	srv.PublicRecord = rec.Handler()
}

// noteGrader grades due notes through the notes' CoinGecko client.
func noteGrader(pool *pgxpool.Pool, cgc *cg.Client) *callrecord.Grader {
	return &callrecord.Grader{Pool: pool, CG: cgc, Live: func() bool { return !cgc.Replaying() }}
}

// gradeLoop runs the grading pass every 15 minutes. A pass with nothing
// due makes no call.
func gradeLoop(ctx context.Context, pool *pgxpool.Pool, g *callrecord.Grader) {
	loops.Go(ctx, "grades", func(ctx context.Context) {
		said := ""
		for {
			_ = loops.Run(ctx, pool, "grades", time.Now, func() error {
				gctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
				defer cancel()
				res, err := g.Pass(gctx)
				switch {
				case err != nil:
					log.Printf("notes: grades: %s", clients.RedactText(err.Error()))
				case res.Off != "":
					if res.Off != said {
						log.Printf("notes: grades: %s", res.Off)
					}
					said = res.Off
				case res.Graded > 0 || res.Waiting > 0:
					log.Printf("notes: grades: %s", res)
				}
				return nil
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Minute):
			}
		}
	})
}
