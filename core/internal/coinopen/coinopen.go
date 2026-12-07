// Package coinopen bounds the coins one visitor opens in a day. A coin that
// is the visitor's always opens in full: in their wallet or a Squads team
// they are in, on their list, researched or asked about by them, or opened
// by them before. Once the day's opens are used, a coin new to them answers
// 429 with only its name, ticker and logo, so the page shows the limit card.
package coinopen

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/visitor"
)

// The day's coin opens, signed out and signed in.
const (
	DefaultPerDay       = 10
	DefaultSignedPerDay = 30
	What                = "coin opens"
)

// Coin is all a refused coin's answer carries: no fact, no price.
type Coin struct {
	Mint   string  `json:"mint"`
	Symbol string  `json:"symbol"`
	Name   string  `json:"name"`
	Image  *string `json:"image"`
}

// Limit is the limit a refusal names.
type Limit struct {
	What     string    `json:"what"`
	Used     int       `json:"used"`
	Of       int       `json:"of"`
	ResetsAt time.Time `json:"resets_at"`
}

// Refusal is the 429 body.
type Refusal struct {
	Error    string `json:"error"`
	Daily    bool   `json:"daily"`
	Sentence string `json:"sentence"`
	Limit    Limit  `json:"limit"`
	Coin     Coin   `json:"coin"`
}

// Gate wraps the coin routes.
type Gate struct {
	Pool *pgxpool.Pool
	// MintOf is the mint for a coin route's q (a ticker or a mint), "" when
	// it cannot be told without asking a provider: the route then answers
	// as it would (not found, or a lookup inside its own limits).
	MintOf func(ctx context.Context, q string) string
	// Mine are the coins a request's person brought (held, Squads, list).
	Mine func(r *http.Request) []string
	// Card names a refused coin from what Mandate already has.
	Card         func(ctx context.Context, mint string) Coin
	PerDay       int
	SignedPerDay int
	Now          func() time.Time
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now().UTC()
	}
	return time.Now().UTC()
}

// gated is q for GET /api/coin/{q}, /research, /mine and /dive; "" else.
func gated(r *http.Request) string {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return ""
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/coin/")
	if !ok || rest == "" {
		return ""
	}
	q, tail, _ := strings.Cut(rest, "/")
	switch tail {
	case "", "research", "mine", "dive":
		return q
	}
	return ""
}

// who is the visitor as kept, its wallet ("" signed out) and its day's opens.
func (g *Gate) who(r *http.Request) (string, string, int) {
	wallet, ip := "", ""
	for _, s := range visitor.From(r.Context()) {
		if w, ok := strings.CutPrefix(s, "user:"); ok {
			wallet = w
		} else if strings.HasPrefix(s, "ip:") {
			ip = s
		}
	}
	if wallet != "" {
		return "w:" + notes.WalletHash(wallet), wallet, g.SignedPerDay
	}
	return ip, "", g.PerDay
}

// Wrap refuses a coin new to the visitor once the day's opens are used.
func (g *Gate) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := gated(r)
		if q == "" || g.Pool == nil || visitor.Operator(r.Context()) {
			next.ServeHTTP(w, r)
			return
		}
		key, wallet, of := g.who(r)
		if key == "" || of <= 0 {
			next.ServeHTTP(w, r) // no visitor (a test, the worker), or no limit set
			return
		}
		mint := ""
		if g.MintOf != nil {
			mint = g.MintOf(r.Context(), q)
		}
		if mint == "" {
			next.ServeHTTP(w, r)
			return
		}
		ok, used, err := g.open(r, key, wallet, mint, of)
		if err != nil {
			log.Printf("coin opens: %s", clients.RedactText(err.Error()))
			next.ServeHTTP(w, r) // the count could not be read: the route's own limits still hold
			return
		}
		if ok {
			next.ServeHTTP(w, r)
			return
		}
		c := Coin{Mint: mint}
		if g.Card != nil {
			c = g.Card(r.Context(), mint)
			c.Mint = mint
		}
		reset := g.now().Truncate(24 * time.Hour).Add(24 * time.Hour)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Retry-After", fmt.Sprint(int(reset.Sub(g.now()).Seconds())+1))
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(Refusal{Error: "limit", Daily: true, Coin: c,
			Sentence: Line(wallet != ""),
			Limit:    Limit{What: What, Used: used, Of: of, ResetsAt: reset}})
	})
}

// Line is the sentence at the day's limit for looking up new coins: signed
// in, which limit and what still opens; signed out, sign in for more. Never
// what the visitor opened. The reset time is limit.resets_at.
func Line(signed bool) string {
	if signed {
		return "You've reached today's limit for looking up new coins. Coins you hold or keep on your list still open."
	}
	return "Sign in to look up more coins today."
}

// open reports whether the visitor may open mint, keeping the open: a coin
// of theirs, or opened by them before, always; a new one while the day's
// opens last. used is the day's opens.
func (g *Gate) open(r *http.Request, key, wallet, mint string, of int) (bool, int, error) {
	ctx := r.Context()
	day := g.now().Truncate(24 * time.Hour)
	var before bool
	wh := ""
	if wallet != "" {
		wh = notes.WalletHash(wallet)
	}
	if err := g.Pool.QueryRow(ctx, `select exists (select 1 from mandate.coin_open where visitor = $1 and mint = $2)
		or ($3 <> '' and (exists (select 1 from mandate.user_event where wallet_hash = $3 and mint = $2)
			or exists (select 1 from mandate.research_ask a join mandate.research_subject s on s.subject_id = a.subject_id
				where a.wallet_hash = $3 and s.mint = $2)))`, key, mint, wh).Scan(&before); err != nil {
		return false, 0, err
	}
	if !before && g.Mine != nil {
		for _, m := range g.Mine(r) {
			if m == mint {
				before = true
				break
			}
		}
	}
	var used int
	if err := g.Pool.QueryRow(ctx, `select count(*) from mandate.coin_open where visitor = $1 and day = $2 and not own`, key, day).Scan(&used); err != nil {
		return false, 0, err
	}
	if before {
		// theirs: kept as theirs, never counted
		_, err := g.Pool.Exec(ctx, `insert into mandate.coin_open (visitor, mint, day, own) select $1, $2, $3, true
			where not exists (select 1 from mandate.coin_open where visitor = $1 and mint = $2)`, key, mint, day)
		return true, used, err
	}
	if used >= of {
		return false, used, nil
	}
	_, err := g.Pool.Exec(ctx, `insert into mandate.coin_open (visitor, mint, day) values ($1, $2, $3) on conflict do nothing`, key, mint, day)
	return true, used + 1, err
}
