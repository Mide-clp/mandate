package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/callrecord"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// The Record: every note Mandate itself has written and, once
// a note is 7 days old, its call's result.
//
//	MANDATE_RECORD_CG_PER_DAY  CoinGecko calls "since then, against SOL" may make a day (72; 3 calls an hour at most)
//
// The grading pass runs beside the notes' daily check (notesLoops) through
// the notes' own CoinGecko allowance: one call per note, plus one per hour
// of notes for SOL's or BTC's prices. By hand: mandate notes grade.

// useRecord serves GET /api/record, public and read-only.
func useRecord(srv *api.Server, st *store.Store, pool *pgxpool.Pool) {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("RECORD_CG_PER_DAY", 72)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "record", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the Record's CoinGecko calls for today are used")
		}
		return nil
	}
	rec := &callrecord.Record{Pool: pool, Tracker: &callrecord.Tracker{CG: cgc}, Own: ownCoins(pool, srv)}
	srv.OwnCoins = ownCoins(pool, srv)
	srv.PublicRecord = rec.Handler()
}

// noteGrader grades due notes through the notes' CoinGecko client.
func noteGrader(pool *pgxpool.Pool, cgc *cg.Client) *callrecord.Grader {
	return &callrecord.Grader{Pool: pool, CG: cgc, Live: cgc.Live}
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

// ownCoins are the coins the signed-in wallet brought, when the wallet in
// view is that wallet: held, its team's treasury, its list, and the coins it
// asked about or had researched. Anyone else's wallet: nil.
func ownCoins(pool *pgxpool.Pool, srv *api.Server) func(r *http.Request, address string) []string {
	return func(r *http.Request, address string) []string {
		if srv.Guard == nil {
			return nil
		}
		id, ok := srv.Guard.Identify(r)
		if !ok || id.Subject == "" || id.Subject != address {
			return nil
		}
		out := mineOf(r.Context(), pool, srv, r)
		wh := notes.WalletHash(address)
		rows, err := pool.Query(r.Context(), `select mint from mandate.user_event where wallet_hash = $1
			union select s.mint from mandate.research_ask a join mandate.research_subject s on s.subject_id = a.subject_id where a.wallet_hash = $1`, wh)
		if err != nil {
			return out
		}
		defer rows.Close()
		for rows.Next() {
			var m string
			if rows.Scan(&m) == nil {
				out = append(out, m)
			}
		}
		return out
	}
}
