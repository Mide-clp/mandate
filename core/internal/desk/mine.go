package desk

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
)

// Mine is what is the signed-in wallet's own about a coin, and nobody
// else's: what it holds of the coin, whether the coin is on its list, the
// questions it asked with their answers, and its request to have a
// left-out coin researched. GET /api/coin/{q}/mine. Reading it starts
// nothing and asks no provider but the research engine for the wallet's
// own questions.
type Mine struct {
	Desk *Service
	Pool *pgxpool.Pool
	// Signed is the wallet signed in on the request, or "".
	Signed func(r *http.Request) string
	// Asks are the wallet's own questions on the coin (research.Seam.Mine);
	// nil: none.
	Asks func(ctx context.Context, mint, wallet string) ([]research.Ask, bool)
	// Asked is how many questions the wallet asked today and how many it
	// may; ok false when not known.
	Asked func(ctx context.Context, wallet string) (n, limit int, ok bool)
	// Treasuries is the coin's place in each Squads treasury the wallet is
	// a member of; nil: none.
	Treasuries func(ctx context.Context, wallet, mint string) []Treasury
}

// Treasury is the coin's place in one team's Squads treasury.
type Treasury struct {
	TeamID        int64      `json:"team_id"`
	TeamName      string     `json:"team_name"`
	SquadsAddress string     `json:"squads_address"`
	Amount        *float64   `json:"amount"`
	ValueUSD      *float64   `json:"value_usd"`
	Share         *float64   `json:"share"` // of the treasury's priced coins, 0 to 1
	ReadAt        *time.Time `json:"read_at"`
	// Line ties the coin to a team rule or an open proposal; "" when there
	// is nothing to say.
	Line string `json:"line"`
}

// Held is the wallet's holding of the coin at its last read.
type Held struct {
	// Amount is how much of the coin, in whole coins; null for a read
	// stored before amounts were kept (the next daily read fills it).
	Amount   *float64   `json:"amount"`
	ValueUSD *float64   `json:"value_usd"`
	Share    *float64   `json:"share"` // of the wallet's priced coins, 0 to 1
	ReadAt   *time.Time `json:"read_at"`
}

// Anyway is the wallet's request to have a left-out coin researched.
type Anyway struct {
	State   string    `json:"state"` // writing, ready or stopped
	AskedAt time.Time `json:"asked_at"`
}

// MineOut is the answer.
type MineOut struct {
	Mint string `json:"mint"`
	// ReadAt is when the wallet was last read, held or not; null when
	// Mandate has not read it.
	ReadAt      *time.Time     `json:"read_at"`
	Held        *Held          `json:"held"`
	OnList      bool           `json:"on_list"`
	LastVisitAt *time.Time     `json:"last_visit_at"` // kept in the browser, never here: always null
	Changed     []Change       `json:"changed"`
	Asks        []research.Ask `json:"asks"`
	AsksToday   *int           `json:"asks_today"`
	AsksLimit   *int           `json:"asks_limit"`
	Anyway      *Anyway        `json:"anyway"`
	Treasuries  []Treasury     `json:"treasuries"`
}

// For builds the answer for a wallet and a coin's address.
func (m *Mine) For(ctx context.Context, wallet, mint string) (MineOut, error) {
	out := MineOut{Mint: mint, Changed: []Change{}, Asks: []research.Ask{}, Treasuries: []Treasury{}}
	wh := notes.WalletHash(wallet)
	_, at, hs, _, err := notes.DB{Pool: m.Pool}.Holdings(ctx, wh)
	if err != nil {
		return out, err
	}
	out.ReadAt = at
	var total float64
	var mine *notes.Holding
	for i, h := range hs {
		if h.ValueUSD != nil {
			total += *h.ValueUSD
		}
		if h.Mint == mint {
			mine = &hs[i]
		}
	}
	if mine != nil {
		out.Held = &Held{Amount: mine.Amount, ValueUSD: mine.ValueUSD, ReadAt: at}
		if mine.ValueUSD != nil && total > 0 {
			sh := *mine.ValueUSD / total
			out.Held.Share = &sh
		}
		// a coin the rules leave out that this wallet had researched anyway
		if mine.Rule == holdingrules.NoMarket || mine.Rule == holdingrules.OverCap {
			var status string
			var asked time.Time
			err := m.Pool.QueryRow(ctx, `select status, created_at from mandate.analyst_note where mint = $1 order by id desc limit 1`, mint).Scan(&status, &asked)
			if err == nil {
				a := &Anyway{State: "stopped", AskedAt: asked.UTC()}
				switch status {
				case "writing", "ready":
					a.State = status
				}
				out.Anyway = a
			}
		}
	}
	if err := m.Pool.QueryRow(ctx, `select exists (select 1 from mandate.user_list where wallet_hash = $1 and mint = $2)`, wh, mint).Scan(&out.OnList); err != nil {
		return out, err
	}
	if m.Asks != nil {
		if asks, ok := m.Asks(ctx, mint, wallet); ok && asks != nil {
			out.Asks = asks
		}
	}
	if m.Treasuries != nil {
		if ts := m.Treasuries(ctx, wallet, mint); ts != nil {
			out.Treasuries = ts
		}
	}
	if m.Asked != nil {
		if n, lim, ok := m.Asked(ctx, wallet); ok {
			out.AsksToday, out.AsksLimit = &n, &lim
		}
	}
	return out, nil
}

// WithMine adds GET /api/coin/{q}/mine to h.
func (m *Mine) WithMine(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodGet || !strings.HasPrefix(p, "/api/coin/") || !strings.HasSuffix(p, "/mine") {
			h.ServeHTTP(w, r)
			return
		}
		q := strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/mine")
		if q == "" || strings.Contains(q, "/") || len(q) > 64 {
			writeStart(w, http.StatusNotFound, line("not_found", "There is nothing here."))
			return
		}
		wallet := ""
		if m.Signed != nil {
			wallet = m.Signed(r)
		}
		if wallet == "" {
			writeStart(w, http.StatusUnauthorized, line("sign_in", "Sign in with your wallet to see what is yours on this coin."))
			return
		}
		c, err := m.Desk.Coin(r.Context(), q)
		if err == nil && (c.Mint == "" || c.State == StateNotFound || c.State == StateNotSolana) {
			writeStart(w, http.StatusNotFound, line("not_found", "Mandate cannot find that coin."))
			return
		}
		var out MineOut
		if err == nil {
			out, err = m.For(r.Context(), wallet, c.Mint)
		}
		if err != nil {
			log.Printf("desk: mine: %s", clients.RedactText(err.Error()))
			writeStart(w, http.StatusInternalServerError, line("internal", "Mandate could not read this just now. Try again in a minute."))
			return
		}
		writeStart(w, http.StatusOK, out)
	})
}
