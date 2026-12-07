// Package list is a signed-in wallet's own list: coins it added to follow
// and does not have to hold. Mandate never adds a coin itself.
//
//	GET    /api/list          {rows, limit}
//	POST   /api/list {coin}   add a coin by ticker or address; answers the list
//	DELETE /api/list/{mint}   take one off; answers the list
//
// Every route is for the signed-in wallet's own list (401 signed out).
package list

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/notes"
)

// Limit is the most coins one wallet's list holds.
const Limit = 25

// PricesFor is how long a list's prices are kept before they are read again.
const PricesFor = 15 * time.Minute

// Row is one coin on a list.
type Row struct {
	Mint       string    `json:"mint"`
	Symbol     string    `json:"symbol"`
	Name       string    `json:"name"`
	AddedAt    time.Time `json:"added_at"`
	AddedPrice *float64  `json:"added_price"`
	Price      *float64  `json:"price"`
	// MovePct is the price's change since it was added, in percent; nil
	// when either price is not known.
	MovePct *float64 `json:"move_pct"`
	// State is the coin's note: ready, writing or none; dead when it has
	// none and Mandate does not research the coin.
	State string `json:"state"`
}

// Page is GET /api/list.
type Page struct {
	Rows  []Row `json:"rows"`
	Limit int   `json:"limit"`
}

// Service serves the list.
type Service struct {
	Pool *pgxpool.Pool
	// Signed is the wallet signed in on the request, or "".
	Signed func(r *http.Request) string
	// Coin finds a coin by ticker or address (the coin desk).
	Coin func(ctx context.Context, q string) (desk.Coin, error)
	// Prices reads coins' prices now, by address, in one read; nil: none.
	Prices func(ctx context.Context, mints []string) (map[string]Quote, error)
	// SameOrigin says whether a change came from Mandate's own pages.
	SameOrigin func(r *http.Request) bool
	Now        func() time.Time
	// Did is told of each coin a wallet added (yours.ListAdd) or took off
	// (yours.ListRemove), for its own Activity.
	Did func(ctx context.Context, wallet, kind, mint, symbol string)

	mu    sync.Mutex
	cache map[string]priced
}

// Quote is a coin now: its price (0: none) and whether Mandate does not
// research it (no live market, or no longer listed).
type Quote struct {
	Price float64
	Dead  bool
}

type priced struct {
	at time.Time
	by map[string]Quote
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// The refusals, each with its sentence.
var (
	ErrFull     = errors.New("Your list is full. Take a coin off to add another.")
	ErrNotFound = errors.New("Mandate could not find that coin on Solana.")
)

// prices reads the list's prices, at most once in PricesFor for the same coins.
func (s *Service) prices(ctx context.Context, mints []string) map[string]Quote {
	if s.Prices == nil || len(mints) == 0 {
		return nil
	}
	key := strings.Join(mints, ",")
	s.mu.Lock()
	c, ok := s.cache[key]
	s.mu.Unlock()
	if ok && s.now().Sub(c.at) < PricesFor {
		return c.by
	}
	by, err := s.Prices(ctx, mints)
	if err != nil {
		if ok {
			return c.by // older prices are better than none
		}
		return nil
	}
	s.mu.Lock()
	if s.cache == nil || len(s.cache) > 500 {
		s.cache = map[string]priced{}
	}
	s.cache[key] = priced{at: s.now(), by: by}
	s.mu.Unlock()
	return by
}

// List is a wallet's list, newest first.
func (s *Service) List(ctx context.Context, wallet string) (Page, error) {
	out := Page{Rows: []Row{}, Limit: Limit}
	rows, err := s.Pool.Query(ctx, `select mint, symbol, name, added_at, added_price::float8 from mandate.user_list
		where wallet_hash = $1 order by added_at desc, mint`, notes.WalletHash(wallet))
	if err != nil {
		return out, err
	}
	var mints []string
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Mint, &r.Symbol, &r.Name, &r.AddedAt, &r.AddedPrice); err != nil {
			rows.Close()
			return out, err
		}
		out.Rows = append(out.Rows, r)
		mints = append(mints, r.Mint)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	now := s.prices(ctx, mints)
	db := notes.DB{Pool: s.Pool}
	for i := range out.Rows {
		r := &out.Rows[i]
		r.State = "none"
		if _, err := db.Writing(ctx, r.Mint); err == nil {
			r.State = "writing"
		}
		if _, err := db.Latest(ctx, r.Mint); err == nil {
			r.State = "ready"
		}
		q := now[r.Mint]
		if r.State == "none" && q.Dead {
			r.State = "dead" // no note will come
		}
		if p := q.Price; p > 0 {
			r.Price = &p
			if r.AddedPrice != nil && *r.AddedPrice > 0 {
				m := (p/(*r.AddedPrice) - 1) * 100
				r.MovePct = &m
			}
		}
	}
	return out, nil
}

// Add puts a coin, by ticker or address, on a wallet's list. A coin
// already there stays as it was.
func (s *Service) Add(ctx context.Context, wallet, q string) error {
	c, err := s.Coin(ctx, q)
	if err != nil {
		return err
	}
	if c.Mint == "" || c.State == desk.StateNotFound || c.State == desk.StateNotSolana {
		return ErrNotFound
	}
	wh := notes.WalletHash(wallet)
	var n int
	var has bool
	if err := s.Pool.QueryRow(ctx, `select count(*), coalesce(bool_or(mint = $2), false) from mandate.user_list where wallet_hash = $1`, wh, c.Mint).Scan(&n, &has); err != nil {
		return err
	}
	if has {
		return nil
	}
	if n >= Limit {
		return ErrFull
	}
	var price *float64
	if c.Price != nil && c.Price.Value > 0 {
		price = &c.Price.Value
	}
	tag, err := s.Pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint, symbol, name, added_at, added_price)
		values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`, wh, notes.ShortAddress(wallet), c.Mint, c.Symbol, c.Name, s.now(), price)
	if err == nil && tag.RowsAffected() == 1 && s.Did != nil {
		s.Did(ctx, wallet, "list_add", c.Mint, c.Symbol)
	}
	return err
}

// Remove takes a coin off a wallet's list.
func (s *Service) Remove(ctx context.Context, wallet, mint string) error {
	var sym string
	err := s.Pool.QueryRow(ctx, `delete from mandate.user_list where wallet_hash = $1 and mint = $2 returning symbol`, notes.WalletHash(wallet), mint).Scan(&sym)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err == nil && s.Did != nil {
		s.Did(ctx, wallet, "list_remove", mint, sym)
	}
	return err
}

// Handler serves /api/list.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, r *http.Request, wallet string) {
		p, err := s.List(r.Context(), wallet)
		if err != nil {
			log.Printf("list: %s", clients.RedactText(err.Error()))
			say(w, http.StatusInternalServerError, "internal", "Mandate could not read your list just now. Try again in a minute.")
			return
		}
		write(w, http.StatusOK, p)
	}
	mux.HandleFunc("GET /api/list", func(w http.ResponseWriter, r *http.Request) { answer(w, r, s.Signed(r)) })
	mux.HandleFunc("POST /api/list", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Coin string `json:"coin"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || strings.TrimSpace(in.Coin) == "" || len(in.Coin) > 64 {
			say(w, http.StatusBadRequest, "bad_coin", "Send a coin's ticker or address.")
			return
		}
		wallet := s.Signed(r)
		switch err := s.Add(r.Context(), wallet, strings.TrimSpace(in.Coin)); {
		case errors.Is(err, ErrNotFound):
			say(w, http.StatusNotFound, "not_found", ErrNotFound.Error())
		case errors.Is(err, ErrFull):
			say(w, http.StatusConflict, "full", ErrFull.Error())
		case err != nil:
			log.Printf("list: add: %s", clients.RedactText(err.Error()))
			say(w, http.StatusInternalServerError, "internal", "The coin was not added to your list. Try again in a minute.")
		default:
			answer(w, r, wallet)
		}
	})
	mux.HandleFunc("DELETE /api/list/{mint}", func(w http.ResponseWriter, r *http.Request) {
		wallet := s.Signed(r)
		if err := s.Remove(r.Context(), wallet, r.PathValue("mint")); err != nil {
			log.Printf("list: remove: %s", clients.RedactText(err.Error()))
			say(w, http.StatusInternalServerError, "internal", "The coin was not taken off your list. Try again in a minute.")
			return
		}
		answer(w, r, wallet)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Signed == nil || s.Signed(r) == "" {
			say(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet to keep a list.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && s.SameOrigin != nil && !s.SameOrigin(r) {
			say(w, http.StatusForbidden, "foreign", "That did not work. Reload the page and try again.")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func say(w http.ResponseWriter, code int, key, sentence string) {
	write(w, code, map[string]string{"error": key, "sentence": sentence})
}

// Forget removes a wallet's whole list (the wallet asked for its data to
// be deleted).
func (s *Service) Forget(ctx context.Context, wallet string) error {
	_, err := s.Pool.Exec(ctx, `delete from mandate.user_list where wallet_hash = $1`, notes.WalletHash(wallet))
	return err
}
