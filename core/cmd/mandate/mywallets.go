package main

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/mide-clp/mandate/internal/pattern"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/yours"
)

// MyWalletsMax is how many checked wallets the switcher lists; the oldest
// unnamed ones past it are dropped.
const MyWalletsMax = 12

// MyNameMax is the longest name a wallet may be given, in letters.
const MyNameMax = 24

// MyOwn is the signed-in wallet itself, as the switcher shows it.
type MyOwn struct {
	Address  string     `json:"address"`
	ValueUSD *float64   `json:"value_usd"`
	Needs    int        `json:"needs"`
	ReadAt   *time.Time `json:"read_at"`
}

// MyWallet is one wallet the signed-in wallet checked.
type MyWallet struct {
	Address   string    `json:"address"`
	Name      string    `json:"name"`
	ValueUSD  *float64  `json:"value_usd"`
	Needs     int       `json:"needs"`
	CheckedAt time.Time `json:"checked_at"`
}

// MyTeam is a Squads team the signed-in wallet is a member of, with one
// line on its state.
type MyTeam struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Multisig      string   `json:"multisig"`
	Vault         string   `json:"vault"`
	VaultTotalUSD *float64 `json:"vault_total_usd"`
	Line          string   `json:"line"`
}

// teamLine is a team's state in one line: proposals waiting for a signer,
// then broken rules, then "Rules hold" once its rules were checked.
func teamLine(ctx context.Context, pool *pgxpool.Pool, teamID int64) string {
	var waiting, broken int
	_ = pool.QueryRow(ctx, `select (select count(*) from mandate.proposal where team_id = $1 and status = 'filed'),
		(select count(*) from mandate.breach where team_id = $1 and closed_at is null)`, teamID).Scan(&waiting, &broken)
	switch {
	case waiting == 1:
		return "1 proposal waiting for a signer"
	case waiting > 1:
		return fmt.Sprintf("%d proposals waiting for a signer", waiting)
	case broken == 1:
		return "1 rule broken"
	case broken > 1:
		return fmt.Sprintf("%d rules broken", broken)
	case rulesChecked(ctx, pool, teamID):
		return "Rules hold"
	}
	return ""
}

// myWallets turns on, for a signed-in wallet only (401 otherwise):
//
//	GET    /api/me/wallets            {own, checked (newest first, at most MyWalletsMax), teams}
//	PUT    /api/me/wallets/{address}  {name}: keep a wallet with a name ("" takes the name off)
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
			// values are the last ones stored: nothing here reads a wallet
			out := struct {
				Own     MyOwn      `json:"own"`
				Checked []MyWallet `json:"checked"`
				Teams   []MyTeam   `json:"teams"`
			}{Own: MyOwn{Address: me}, Checked: []MyWallet{}, Teams: []MyTeam{}}
			if sum, err := hs.Summarize(ctx, me); err == nil {
				out.Own.ValueUSD, out.Own.Needs, out.Own.ReadAt = sum.TotalUSD, sum.NeedYou, sum.ReadAt
			}
			rows, err := pool.Query(ctx, `select address, label, checked_at from mandate.user_wallet where owner_hash = $1 and address <> $3
				order by checked_at desc limit $2`, notes.WalletHash(me), MyWalletsMax, me)
			if err != nil {
				log.Printf("my wallets: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "Mandate could not read your wallets just now. Try again in a minute.")
				return
			}
			for rows.Next() {
				var x MyWallet
				if err := rows.Scan(&x.Address, &x.Name, &x.CheckedAt); err == nil {
					out.Checked = append(out.Checked, x)
				}
			}
			rows.Close()
			for i := range out.Checked {
				if sum, err := hs.Summarize(ctx, out.Checked[i].Address); err == nil {
					out.Checked[i].ValueUSD, out.Checked[i].Needs = sum.TotalUSD, sum.NeedYou
				}
			}
			if teams, err := st.TeamsForWallet(ctx, me); err == nil {
				for _, t := range teams {
					tm := MyTeam{ID: t.ID, Name: t.Name, Multisig: t.Multisig, Line: teamLine(ctx, pool, t.ID)}
					if tr, err := st.TreasuryOf(ctx, t.ID); err == nil && tr.Vault != "" {
						tm.Vault = tr.Vault
						if sum, err := hs.Summarize(ctx, tr.Vault); err == nil {
							tm.VaultTotalUSD = sum.TotalUSD
						}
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
				Name *string `json:"name"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Name == nil {
				say(w, http.StatusBadRequest, "bad_name", "Send a name, such as {\"name\": \"Trading\"}.")
				return
			}
			label := strings.Join(strings.Fields(*in.Name), " ")
			if utf8.RuneCountInString(label) > MyNameMax {
				say(w, http.StatusBadRequest, "bad_name", fmt.Sprintf("A name is at most %d letters.", MyNameMax))
				return
			}
			if err := keepChecked(r.Context(), pool, me, a, &label); err != nil {
				log.Printf("my wallets: label: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "The name was not saved. Try again in a minute.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]string{"address": a, "name": label})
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
	// deleting your data forgets your checked wallets and names, what you
	// did (Activity), whose your questions were and your sale pattern too
	if forget := srv.Forget; forget != nil {
		srv.Forget = func(ctx context.Context, me string) error {
			if _, err := pool.Exec(ctx, `delete from mandate.user_wallet where owner_hash = $1`, notes.WalletHash(me)); err != nil {
				return err
			}
			if err := yours.Forget(ctx, pool, me); err != nil {
				return err
			}
			if err := pattern.Forget(ctx, pool, me); err != nil {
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
		if me := signed(r); me != "" && r.Method == http.MethodGet && rec.code == http.StatusOK && !strings.Contains(a, "/") && !srv.ViewOnly(r) {
			// a team's vault, opened from its Squads, is not a wallet the person checked
			var vault bool
			_ = pool.QueryRow(r.Context(), `select exists (select 1 from mandate.treasury where vault = $1)`, a).Scan(&vault)
			if _, err := wallet.ParsePublicKey(a); err == nil && !vault {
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
