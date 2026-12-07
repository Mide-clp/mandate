package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// MyWalletsMax is how many checked wallets a signed-in wallet keeps; the
// oldest unlabelled one goes first.
const MyWalletsMax = 30

// MyWallet is one wallet a signed-in wallet checked, as the switcher lists it.
type MyWallet struct {
	Address   string     `json:"address"`
	Label     string     `json:"label"`
	CheckedAt time.Time  `json:"checked_at"`
	TotalUSD  *float64   `json:"total_usd"`
	NeedYou   int        `json:"need_you"`
	ReadAt    *time.Time `json:"read_at"`
	// Own is the signed-in wallet itself.
	Own bool `json:"own"`
}

// MyTeam is a Squads team the signed-in wallet is a member of.
type MyTeam struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Multisig string `json:"multisig"`
	Vault    string `json:"vault"`
}

// myWallets turns on, for a signed-in wallet only (401 otherwise):
//
//	GET    /api/me/wallets            {wallets: [your wallet first, then the ones you checked, newest first], teams}
//	PUT    /api/me/wallets/{address}  {label}: keep a wallet with a label ("" takes the label off)
//	DELETE /api/me/wallets/{address}  forget it
//
// and wraps GET /api/wallets/{address} so a signed-in wallet's checks are
// kept for its switcher.
func myWallets(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hs *holdings.Service) {
	signed := func(r *http.Request) string {
		if srv.Guard == nil {
			return ""
		}
		if id, ok := srv.Guard.Identify(r); ok {
			return id.Subject
		}
		return ""
	}
	say := func(w http.ResponseWriter, code int, kind, sentence string) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": kind, "sentence": sentence})
	}
	signIn := func(w http.ResponseWriter) {
		say(w, http.StatusUnauthorized, "sign_in", "Sign in with a wallet to keep the wallets you check.")
	}
	srv.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/me/wallets", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			ctx := r.Context()
			out := struct {
				Wallets []MyWallet `json:"wallets"`
				Teams   []MyTeam   `json:"teams"`
			}{Wallets: []MyWallet{}, Teams: []MyTeam{}}
			own := MyWallet{Address: me, Own: true}
			list := []MyWallet{}
			rows, err := pool.Query(ctx, `select address, label, checked_at from mandate.user_wallet where owner_hash = $1 order by checked_at desc limit $2`,
				notes.WalletHash(me), MyWalletsMax)
			if err != nil {
				log.Printf("my wallets: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "Mandate could not read your wallets just now. Try again in a minute.")
				return
			}
			for rows.Next() {
				var x MyWallet
				if err := rows.Scan(&x.Address, &x.Label, &x.CheckedAt); err != nil {
					continue
				}
				if x.Address == me {
					own.Label, own.CheckedAt = x.Label, x.CheckedAt
					continue
				}
				list = append(list, x)
			}
			rows.Close()
			for _, x := range append([]MyWallet{own}, list...) {
				if s, err := hs.Summarize(ctx, x.Address); err == nil {
					x.TotalUSD, x.NeedYou, x.ReadAt = s.TotalUSD, s.NeedYou, s.ReadAt
				}
				out.Wallets = append(out.Wallets, x)
			}
			if teams, err := st.TeamsForWallet(ctx, me); err == nil {
				for _, t := range teams {
					tm := MyTeam{ID: t.ID, Name: t.Name, Multisig: t.Multisig}
					if tr, err := st.TreasuryOf(ctx, t.ID); err == nil {
						tm.Vault = tr.Vault
					}
					out.Teams = append(out.Teams, tm)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(out)
		})
		mux.HandleFunc("PUT /api/me/wallets/{address}", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			a := r.PathValue("address")
			if _, err := wallet.ParsePublicKey(a); err != nil {
				say(w, http.StatusBadRequest, "bad_address", "That is not a whole Solana address. Paste all of it.")
				return
			}
			var in struct {
				Label *string `json:"label"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Label == nil {
				say(w, http.StatusBadRequest, "bad_label", "Send a label, such as {\"label\": \"Trading\"}.")
				return
			}
			label := strings.Join(strings.Fields(*in.Label), " ")
			if utf8.RuneCountInString(label) > 40 {
				say(w, http.StatusBadRequest, "bad_label", "A label is at most 40 letters.")
				return
			}
			if err := keepChecked(r.Context(), pool, me, a, &label); err != nil {
				log.Printf("my wallets: label: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "The label was not saved. Try again in a minute.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]string{"address": a, "label": label})
		})
		mux.HandleFunc("DELETE /api/me/wallets/{address}", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			if _, err := pool.Exec(r.Context(), `delete from mandate.user_wallet where owner_hash = $1 and address = $2`, notes.WalletHash(me), r.PathValue("address")); err != nil {
				say(w, http.StatusInternalServerError, "internal", "The wallet was not forgotten. Try again in a minute.")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})
	// deleting your data forgets your checked wallets and labels too
	if forget := srv.Forget; forget != nil {
		srv.Forget = func(ctx context.Context, me string) error {
			if _, err := pool.Exec(ctx, `delete from mandate.user_wallet where owner_hash = $1`, notes.WalletHash(me)); err != nil {
				return err
			}
			return forget(ctx, me)
		}
	}
	// keep a signed-in wallet's checks (only answers that read a wallet)
	inner := srv.Wallets
	srv.Wallets = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusOnly{ResponseWriter: w, code: http.StatusOK}
		inner.ServeHTTP(rec, r)
		a := strings.TrimPrefix(r.URL.Path, "/api/wallets/")
		if me := signed(r); me != "" && r.Method == http.MethodGet && rec.code == http.StatusOK && !strings.Contains(a, "/") {
			if _, err := wallet.ParsePublicKey(a); err == nil {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
				defer cancel()
				if err := keepChecked(ctx, pool, me, a, nil); err != nil {
					log.Printf("my wallets: keep: %s", clients.RedactText(err.Error()))
				}
			}
		}
	})
}

// keepChecked records that me checked address now; with label, it sets the
// label too. The oldest unlabelled wallets past MyWalletsMax are dropped.
func keepChecked(ctx context.Context, pool *pgxpool.Pool, me, address string, label *string) error {
	owner := notes.WalletHash(me)
	var err error
	if label == nil {
		_, err = pool.Exec(ctx, `insert into mandate.user_wallet (owner_hash, address) values ($1, $2)
			on conflict (owner_hash, address) do update set checked_at = now()`, owner, address)
	} else {
		_, err = pool.Exec(ctx, `insert into mandate.user_wallet (owner_hash, address, label, labelled_at) values ($1, $2, $3, now())
			on conflict (owner_hash, address) do update set label = excluded.label, labelled_at = now()`, owner, address, *label)
	}
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `delete from mandate.user_wallet where owner_hash = $1 and label = '' and address not in (
		select address from mandate.user_wallet where owner_hash = $1 order by checked_at desc limit $2)`, owner, MyWalletsMax)
	return err
}

// statusOnly remembers the status a handler wrote.
type statusOnly struct {
	http.ResponseWriter
	code int
}

func (s *statusOnly) WriteHeader(code int) { s.code = code; s.ResponseWriter.WriteHeader(code) }
