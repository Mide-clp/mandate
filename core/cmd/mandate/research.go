package main

import (
	"errors"
	"strings"

	"context"
	"github.com/mide-clp/mandate/internal/visitor"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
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
//	MANDATE_RESEARCH_ASKS               true: signed-in wallets may ask about a coin (default); false: leave the engine's switch as it is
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
			// A coin's research is shared by everyone who opens it, so a
			// visitor who is not signed in never has a coin sent; a
			// signed-in wallet does, inside its daily share. Mandate's own
			// passes (no visitor) are not bound by this.
			Allow: researchAllow,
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

// useResearchDoor turns on /api/research/ (research.Door): the research
// pages read the engine through it. A coin's research is open to anyone
// inside the visitor limits; a signed-in wallet may ask about a coin
// Mandate sent, inside its share of questions; everything else is for the
// admin wallets (MANDATE_ADMIN_WALLETS). The engine itself is never
// reachable from outside.
func useResearchDoor(srv *api.Server, pool *pgxpool.Pool) {
	rs := useResearch(pool)
	if rs == nil {
		return
	}
	d := &research.Door{Seam: rs,
		Who: func(r *http.Request) research.Who {
			if srv.Guard == nil {
				return research.Who{}
			}
			id, ok := srv.Guard.Identify(r)
			if !ok {
				return research.Who{}
			}
			return research.Who{Signed: id.Subject, Admin: id.Subject != "" && srv.Guard.IsAdminWallet(id.Subject)}
		},
		// a write names Mandate's own page as its origin, or none
		SameOrigin: func(r *http.Request) bool {
			o := r.Header.Get("Origin")
			if o == "" {
				o = r.Header.Get("Referer")
			}
			if o == "" {
				return true
			}
			if u, err := url.Parse(o); err == nil && u.Host == r.Host {
				return true
			}
			return srv.Guard != nil && srv.Guard.OriginAllowed(r)
		}}
	// the lists by wallet: the wallet's researched coins as Mandate last
	// read them, that the engine has
	ndb := notes.DB{Pool: pool}
	d.Subjects = func(ctx context.Context, wallet string) []string {
		_, _, hs, _, err := ndb.Holdings(ctx, notes.WalletHash(wallet))
		if err != nil {
			return nil
		}
		var ids []string
		for _, h := range hs {
			if !h.Judged {
				continue
			}
			if id, _, ok, _ := rs.Added(ctx, h.Mint); ok {
				ids = append(ids, id)
			}
		}
		return ids
	}
	d.Asked = func(ctx context.Context, wallet string) (int, int, bool) {
		if srv.Visitors == nil { // set after this, by useLimits
			return 0, 0, false
		}
		n, lim, err := srv.Visitors.Used(ctx, "user:"+wallet, api.UseAsk)
		return n, lim, err == nil
	}
	// questions: the engine ships with them off; Mandate opens them when it
	// starts, and tries again while the engine is still coming up
	if on, err := strconv.ParseBool(env("RESEARCH_ASKS", "true")); err == nil && on && keys.Has(keys.Research) {
		go func() {
			for i := 0; i < 20; i++ {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				err := rs.OpenAsks(ctx)
				cancel()
				if err == nil {
					log.Printf("research: questions about a coin are open to signed-in wallets")
					return
				}
				time.Sleep(30 * time.Second)
			}
			log.Printf("research: questions could not be opened; the engine did not answer")
		}()
	}
	srv.Research = d.Handler()
}

// researchAllow says whether the asker may have a coin sent to research.
// A coin's research is shared by everyone who opens it, so a visitor who
// is not signed in never has one sent; a signed-in wallet does, inside its
// daily share. Mandate's own passes (no visitor) are not bound by this.
func researchAllow(ctx context.Context) error {
	if subs := visitor.From(ctx); len(subs) > 0 {
		signed := false
		for _, s := range subs {
			signed = signed || strings.HasPrefix(s, "user:")
		}
		if !signed {
			return errors.New("not signed in: no coin is sent to research")
		}
	}
	return takeVisitor(ctx, api.UseResearch)
}
