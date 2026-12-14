package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/list"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/resolve"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
	"github.com/mide-clp/mandate/internal/yours"
)

// useCoins turns on the coin door, GET /api/coins/{q} (internal/coinpage),
// public and read-only. It never starts a note. A coin with no note reads
// its measures through its own CoinGecko allowance, from the environment:
//
//	MANDATE_COIN_CG_PER_DAY  CoinGecko calls all coin pages may make a day (50, about 7 coins)
//
// Call after useResolve: a ticker Mandate has no note on is found through
// the paste box's resolver and its allowance.
func useCoins(srv *api.Server, st *store.Store, pool *pgxpool.Pool) *desk.Service {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("COIN_CG_PER_DAY", 50)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "coins", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the coin pages' CoinGecko calls for today are used")
		}
		return nil
	}
	var rs *resolve.Resolver
	if h, ok := srv.Resolve.(*resolve.Handler); ok {
		rs = h.Resolver
	}
	svc := &coinpage.Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Resolver: rs}
	svc.Reader = &tokenmeasures.Reader{CG: cgc} // without a key the page says it could not check
	srv.Coins = svc.Handler()
	// The coin desk reads the same coins; at the notes' daily count or AI
	// allowance it says so in one line.
	ns, _ := notesService(st, pool)
	dk := &desk.Service{Pool: pool, Coins: svc, CheckHour: dailyHour(), Limited: func(ctx context.Context) bool {
		if ns.BudgetLeft(ctx) <= 0 || visitorSpent(ctx, api.UseNote) {
			return true // the day's limit, or this visitor's share of it
		}
		n, err := ns.DB.WrittenToday(ctx, time.Now().UTC())
		return err == nil && ns.PerDay > 0 && n >= ns.PerDay
	}}
	dk.PriceNow, dk.Market = marketCache(cgc)
	// the coins a request's person brought: the signed-in wallet's and the
	// wallet in view's (?wallet=) holdings and list
	dk.Mine = func(r *http.Request) []string { return mineOf(r.Context(), pool, srv, r) }
	dk.Stopped = ns.DB.Stopped
	// a coin someone opens after its call's week has ended gets its next
	// note, inside the notes' limits (notes/renew.go)
	dk.Renew = func(ctx context.Context, mint string) bool {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		id, err := ns.Renew(rctx, mint)
		if err != nil {
			log.Printf("notes: new note on %s after its week: %s", notes.ShortAddress(mint), clients.RedactText(err.Error()))
		}
		return id > 0
	}
	if rs := useResearch(pool); rs != nil {
		// a coin goes to the research engine with its ticker, name and
		// CoinGecko id, so its research page can name it
		rs.UseNames(func(ctx context.Context, mint string) (string, string, string) {
			if mint == cg.SOLMint {
				return "SOL", "Solana", "solana" // the coin, not its wrapped form
			}
			if !cgc.Live() {
				return "", "", ""
			}
			got, err := cgc.TokensMulti(ctx, []string{mint})
			if err != nil {
				return "", "", ""
			}
			return got[mint].Symbol, got[mint].Name, got[mint].CoinID
		})
		dk.Research = rs // a looked-up coin that passes the rules is sent for research; its report shows on the page
	}
	// POST /api/coin/{q}/note: anyone may start a coin's note, inside the
	// notes' daily count and AI allowance and the visitor limits.
	// (the route itself takes the visitor's share, api.VisitorLimits)
	st0 := &desk.Starter{Desk: dk, StartNote: startNote(ns, false)}
	diveStarter = st0 // useCoinResearch gives it the research progress (GET /api/coin/{q}/dive)
	// Stop everything, or new research in depth switched off (pause_dives;
	// notes have their own switch)
	st0.Did = func(ctx context.Context, wallet, mint, symbol string) {
		didYours(ctx, pool, wallet, yours.Dive, mint, symbol)
	}
	st0.Dives = func(ctx context.Context, wallet string) (int, int, bool) {
		if srv.Visitors == nil { // set after this, by useLimits
			return 0, 0, false
		}
		n, lim, err := srv.Visitors.Used(ctx, "user:"+wallet, api.UseResearch)
		return n, lim, err == nil
	}
	// GET /api/dives: the signed-in wallet's research in depth left today
	srv.AddPublic(func(mux *http.ServeMux) { mux.HandleFunc("GET /api/dives", st0.DivesHandler) })
	st0.Paused = func(ctx context.Context) bool {
		return st.ServicePaused(ctx, "kill_switch") || st.ServicePaused(ctx, "pause_dives")
	}
	st0.Signed = func(r *http.Request) string { // "research it anyway" is for a signed-in wallet
		if srv.Guard == nil {
			return ""
		}
		if id, ok := srv.Guard.Identify(r); ok {
			return id.Subject
		}
		return ""
	}
	// POST /api/coin/{q}/asks: a signed-in person's question to the research
	// engine, inside the visitor's share of questions (api.VisitorLimits).
	ask := &desk.Asker{Desk: dk, Signed: func(r *http.Request) string {
		if srv.Guard == nil {
			return ""
		}
		if id, ok := srv.Guard.Identify(r); ok {
			return id.Subject
		}
		return ""
	}}
	if rs := useResearch(pool); rs != nil {
		ask.Ask = rs.Ask
	}
	// GET /api/coin/{q}/mine: what is the signed-in wallet's own on a coin
	mine := &desk.Mine{Desk: dk, Pool: pool, Signed: st0.Signed, Treasuries: treasuriesOf(srv, st, pool),
		Asked: func(ctx context.Context, wallet string) (int, int, bool) {
			if srv.Visitors == nil { // set after this, by useLimits
				return 0, 0, false
			}
			n, lim, err := srv.Visitors.Used(ctx, "user:"+wallet, api.UseAsk)
			return n, lim, err == nil
		}}
	if rs := useResearch(pool); rs != nil {
		mine.Asks = rs.Mine
	}
	srv.Desk = mine.WithMine(ask.WithAsks(st0.WithStart(dk.Handler())))
	// /api/list: a signed-in wallet's own list of coins; prices in one read
	ls := &list.Service{Pool: pool, Signed: st0.Signed, Coin: dk.Coin,
		Did: func(ctx context.Context, wallet, kind, mint, symbol string) {
			didYours(ctx, pool, wallet, kind, mint, symbol)
		},
		Prices: func(ctx context.Context, mints []string) (map[string]list.Quote, error) {
			if !cgc.Live() {
				return nil, errors.New("no prices")
			}
			got, err := cgc.TokensMulti(ctx, mints)
			if err != nil {
				return nil, err
			}
			rules := holdingrules.Current()
			out := map[string]list.Quote{}
			for _, m := range mints {
				t, ok := got[m]
				q := list.Quote{}
				if ok && t.PriceUSD != nil && t.PriceUSD.Value != nil {
					q.Price = *t.PriceUSD.Value
				}
				// SOL has a market whatever its pools' read says
				q.Dead = m != cg.SOLMint && !rules.Market(holdingrules.Coin{Mint: m, Listed: ok, Symbol: t.Symbol,
					Trades24h: t.Trades24h, PoolUSD: t.ReserveUSD}).Researched()
				out[m] = q
			}
			return out, nil
		},
		SameOrigin: func(r *http.Request) bool {
			o := r.Header.Get("Origin")
			if o == "" {
				return true
			}
			u, err := url.Parse(o)
			return (err == nil && u.Host == r.Host) || (srv.Guard != nil && srv.Guard.OriginAllowed(r))
		}}
	srv.List, srv.Forget = ls.Handler(), ls.Forget
	// GET /api/status: the last daily check across the coins with notes
	srv.DailyHour = dailyHour()
	srv.LastCheck = func(ctx context.Context) *time.Time {
		c, err := dk.Changed(ctx)
		if err != nil {
			return nil
		}
		return c.LastCheckAt
	}
	return dk
}

// startNote starts a coin's note on ns inside the notes' daily count and
// AI allowance; with share, it first takes one from the asking visitor's
// daily share of note starts. A limit reached is notes.ErrDayLimit.
func startNote(ns *notes.Service, share bool) func(ctx context.Context, t notes.Token) error {
	return func(ctx context.Context, t notes.Token) error {
		if share {
			if err := takeVisitor(ctx, api.UseNote); err != nil {
				return fmt.Errorf("%w: %v", notes.ErrDayLimit, err)
			}
		}
		if ns.BudgetLeft(ctx) <= 0 {
			return notes.ErrDayLimit
		}
		if n, err := ns.DB.WrittenToday(ctx, time.Now().UTC()); err == nil && ns.PerDay > 0 && n >= ns.PerDay {
			return notes.ErrDayLimit
		}
		_, err := ns.Ask(ctx, t, "", "")
		return err
	}
}

// marketReader is what marketCache asks CoinGecko (cg.Client).
type marketReader interface {
	Live() bool
	TokensMulti(ctx context.Context, mints []string) (map[string]cg.TokenMeta, error)
	SimplePrice(ctx context.Context, ids []string, subject map[string]string, labels map[string]string) (map[string]cg.Draft, error)
}

// marketCache reads a coin with no note on CoinGecko onchain: its price,
// and its listing, trades and pool money for the holdings rules. One call
// serves both, kept 30 minutes so a busy page spends one call, on the coin
// pages' calls.
func marketCache(c marketReader) (func(ctx context.Context, mint string) (float64, time.Time, bool), func(ctx context.Context, mint string) (holdingrules.Coin, bool)) {
	type hit struct {
		read bool // CoinGecko answered
		c    holdingrules.Coin
		v    float64
		at   time.Time
	}
	var mu sync.Mutex
	seen := map[string]hit{}
	get := func(ctx context.Context, mint string) hit {
		mu.Lock()
		h, ok := seen[mint]
		mu.Unlock()
		if ok && time.Since(h.at) < 30*time.Minute {
			return h
		}
		h = hit{c: holdingrules.Coin{Mint: mint}, at: time.Now()}
		if !c.Live() {
			return h
		}
		got, err := c.TokensMulti(ctx, []string{mint})
		if err != nil {
			return h // not kept: tried again next time
		}
		h.read = true
		if t, ok := got[mint]; ok {
			h.c.Listed, h.c.Symbol, h.c.Trades24h, h.c.PoolUSD = true, t.Symbol, t.Trades24h, t.ReserveUSD
			if t.PriceUSD != nil && t.PriceUSD.Value != nil {
				h.v = *t.PriceUSD.Value
			}
		}
		if mint == cg.SOLMint {
			// SOL's price is the market's, not one pool's: the pools' figure
			// for the wrapped coin can sit still for hours
			if got, err := c.SimplePrice(ctx, []string{"solana"}, map[string]string{"solana": mint}, map[string]string{"solana": "SOL"}); err == nil {
				if p := got["solana"].Value; p != nil && *p > 0 {
					h.v = *p
				}
			}
		}
		mu.Lock()
		seen[mint] = h
		mu.Unlock()
		return h
	}
	price := func(ctx context.Context, mint string) (float64, time.Time, bool) {
		h := get(ctx, mint)
		return h.v, h.at, h.v > 0
	}
	market := func(ctx context.Context, mint string) (holdingrules.Coin, bool) {
		h := get(ctx, mint)
		return h.c, h.read
	}
	return price, market
}

// didYours keeps one thing a wallet did for its own Activity; a failure is
// logged, as what it did has already happened.
func didYours(ctx context.Context, pool *pgxpool.Pool, wallet, kind, mint, symbol string) {
	if err := yours.Record(ctx, pool, wallet, kind, mint, symbol); err != nil {
		log.Printf("yours: %s", clients.RedactText(err.Error()))
	}
}

// mineOf are the coins a request's person brought: held in the signed-in
// wallet or the wallet in view (?wallet=), in the treasury of a Squads team
// the signed-in wallet is in, or on the signed-in wallet's list.
func mineOf(ctx context.Context, pool *pgxpool.Pool, srv *api.Server, r *http.Request) []string {
	var hashes []string
	me := ""
	if srv.Guard != nil {
		if id, ok := srv.Guard.Identify(r); ok && id.Subject != "" {
			me = id.Subject
			hashes = append(hashes, notes.WalletHash(me))
		}
	}
	if a := strings.TrimSpace(r.URL.Query().Get("wallet")); a != "" {
		if _, err := checkup.ParseAddress(a); err == nil {
			hashes = append(hashes, notes.WalletHash(a))
		}
	}
	if len(hashes) == 0 {
		return []string{}
	}
	meHash := ""
	if me != "" {
		meHash = notes.WalletHash(me)
	}
	rows, err := pool.Query(ctx, `select h.mint from mandate.analyst_holding h
			join (select wallet_hash, max(read_at) at from mandate.analyst_holding where wallet_hash = any($1)
				or wallet_hash in (select encode(sha256(convert_to('mandate-wallet-v1:' || tr.vault, 'UTF8')), 'hex') from mandate.treasury tr
					join mandate.team_member m on m.team_id = tr.team_id where m.wallet = $3)
				group by wallet_hash) l on l.wallet_hash = h.wallet_hash and l.at = h.read_at
			where h.judged
		union select mint from mandate.user_list where wallet_hash = $2`, hashes, meHash, me)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var m string
		if rows.Scan(&m) == nil {
			out = append(out, m)
		}
	}
	return out
}
