package main

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/admin"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// useAdmin turns on /api/admin/ (internal/admin): the switches for each
// part of the service and today's AI spending, for the admin wallets
// (MANDATE_ADMIN_WALLETS) only.
func useAdmin(srv *api.Server, st *store.Store, pool *pgxpool.Pool) {
	ns, _ := notesService(st, pool)
	a := &admin.Service{Pool: pool,
		Who: func(r *http.Request) (string, bool, bool) {
			if srv.Guard == nil {
				return "", false, false
			}
			id, ok := srv.Guard.Identify(r)
			if !ok || id.Subject == "" {
				return "", false, false
			}
			return notes.ShortAddress(id.Subject), true, id.Subject != "" && srv.Guard.IsAdminWallet(id.Subject)
		},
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
			return srv.Guard.OriginAllowed(r)
		},
		NotesToday: func(ctx context.Context) (float64, float64, error) {
			spent, err := ns.DB.SpentToday(ctx, time.Now().UTC())
			return spent, ns.DailyUSD, err
		}}
	if rs := useResearch(pool); rs != nil {
		a.Engine = rs
	}
	srv.Admin = a.Handler()
}
