package main

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// MySquadsMax is how many Squads a wallet may save.
const MySquadsMax = 20

// memberScanEvery is how often Solana is asked again which Squads a
// signed-in wallet is a member of.
const memberScanEvery = 6 * time.Hour

// MyCheckup is the newest finished check-up of a Squads.
type MyCheckup struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	Sentence string    `json:"sentence"`
	NeedWork int       `json:"need_work"`
}

// MySquad is one Squads in a signed-in wallet's list: saved with a name, a
// member's (found on Solana; never removed), or both.
type MySquad struct {
	Multisig      string     `json:"multisig"`
	Name          string     `json:"name"`
	Saved         bool       `json:"saved"`
	Member        bool       `json:"member"`
	Hidden        bool       `json:"hidden"` // hidden from the switcher and team list by its owner
	TeamID        *int64     `json:"team_id"`
	Vault         string     `json:"vault"`
	VaultTotalUSD *float64   `json:"vault_total_usd"`
	Line          string     `json:"line"`
	Checkup       *MyCheckup `json:"checkup"`
	AddedAt       time.Time  `json:"added_at"`
}

// solanaRPC is the Solana client, made at each use.
func solanaRPC() vault.Caller {
	u := keys.Value(keys.SolanaRPC)
	if u == "" {
		u = chainread.PublicRPC
	}
	return vault.NewClient(u, &http.Client{Timeout: 20 * time.Second})
}

// mySquads turns on, for a signed-in wallet only (401 otherwise):
//
//	GET    /api/me/squads            {squads, looked_at}: saved and member Squads, newest check-up each
//	PUT    /api/me/squads/{address}  {name}: save a Squads (its address or a vault's) with a name, or rename it
//	DELETE /api/me/squads/{multisig} remove a saved Squads; a member's stays (409)
//	POST   /api/me/squads/{multisig}/hidden  hide one from the switcher and team list (only for this wallet)
//	DELETE /api/me/squads/{multisig}/hidden  show it again
//	PUT    /api/me/squads/{multisig}/hidden  {hidden: true|false}, 204
//
// The member Squads are read from Solana at most every memberScanEvery.
func mySquads(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hs *holdings.Service) {
	mySquadsWith(srv, st, pool, hs, func() squads.Caller { return solanaRPC() })
}

func mySquadsWith(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hs *holdings.Service, rpc func() squads.Caller) {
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
		writeAnswer(w, code, map[string]string{"error": kind, "sentence": sentence})
	}
	signIn := func(w http.ResponseWriter) {
		say(w, http.StatusUnauthorized, "sign_in", "Sign in with a wallet to keep the Squads you check.")
	}
	srv.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/me/squads", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			ctx := r.Context()
			looked := scanMembers(ctx, pool, me, rpc)
			list, err := listSquads(ctx, st, pool, hs, me)
			if err != nil {
				log.Printf("my squads: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "Mandate could not read your Squads just now. Try again in a minute.")
				return
			}
			writeAnswer(w, http.StatusOK, map[string]any{"squads": list, "looked_at": looked})
		})
		mux.HandleFunc("PUT /api/me/squads/{address}", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			ctx := r.Context()
			var in struct {
				Name *string `json:"name"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Name == nil {
				say(w, http.StatusBadRequest, "bad_name", "Send a name, such as {\"name\": \"Treasury\"}.")
				return
			}
			label := strings.Join(strings.Fields(*in.Name), " ")
			if utf8.RuneCountInString(label) > MyNameMax {
				say(w, http.StatusBadRequest, "bad_name", fmt.Sprintf("A name is at most %d letters.", MyNameMax))
				return
			}
			a := r.PathValue("address")
			if _, err := checkup.ParseAddress(a); err != nil {
				say(w, http.StatusBadRequest, "bad_address", "That is not a whole Solana address. Paste all of it.")
				return
			}
			// a Squads already in the list is renamed with no read; else Solana says what the address is
			ms := ""
			_ = pool.QueryRow(ctx, `select multisig from mandate.user_squads where owner_hash = $1 and multisig = $2`, notes.WalletHash(me), a).Scan(&ms)
			if ms == "" {
				if srv.CheckupKind == nil {
					say(w, http.StatusServiceUnavailable, "solana", api.SolanaDownLine)
					return
				}
				kctx, cancel := context.WithTimeout(ctx, 25*time.Second)
				kind, multisig, err := srv.CheckupKind(kctx, a)
				cancel()
				switch {
				case errors.Is(err, checkup.ErrVaultRead):
					say(w, http.StatusBadGateway, "solana", checkup.ErrVaultRead.Error())
					return
				case err != nil:
					say(w, http.StatusBadGateway, "solana", api.SolanaDownLine)
					return
				case kind == "vault":
					say(w, http.StatusBadRequest, "no_team", api.NoTeamLine)
					return
				case kind == "wallet":
					say(w, http.StatusBadRequest, "wallet", "This is a wallet, not a Squads team.")
					return
				case kind != "squads" || multisig == "":
					say(w, http.StatusBadRequest, "not_squads", "This address is not a Squads team.")
					return
				}
				ms = multisig
				var n int
				_ = pool.QueryRow(ctx, `select count(*) from mandate.user_squads where owner_hash = $1 and saved`, notes.WalletHash(me)).Scan(&n)
				if n >= MySquadsMax {
					say(w, http.StatusConflict, "full", fmt.Sprintf("You can keep %d Squads. Remove one to add another.", MySquadsMax))
					return
				}
			}
			if _, err := pool.Exec(ctx, `insert into mandate.user_squads (owner_hash, multisig, label, saved) values ($1, $2, $3, true)
				on conflict (owner_hash, multisig) do update set label = excluded.label, saved = true`, notes.WalletHash(me), ms, label); err != nil {
				log.Printf("my squads: save: %s", clients.RedactText(err.Error()))
				say(w, http.StatusInternalServerError, "internal", "The Squads was not saved. Try again in a minute.")
				return
			}
			writeAnswer(w, http.StatusOK, map[string]string{"multisig": ms, "name": label})
		})
		mux.HandleFunc("DELETE /api/me/squads/{multisig}", func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			ctx := r.Context()
			owner, ms := notes.WalletHash(me), r.PathValue("multisig")
			var member bool
			if err := pool.QueryRow(ctx, `select member from mandate.user_squads where owner_hash = $1 and multisig = $2`, owner, ms).Scan(&member); err != nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if member {
				say(w, http.StatusConflict, "member", "You are a member of this Squads, so it stays in your list.")
				return
			}
			if _, err := pool.Exec(ctx, `delete from mandate.user_squads where owner_hash = $1 and multisig = $2 and not member`, owner, ms); err != nil {
				say(w, http.StatusInternalServerError, "internal", "The Squads was not removed. Try again in a minute.")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})
	hide := func(on bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			me := signed(r)
			if me == "" {
				signIn(w)
				return
			}
			put := r.Method == http.MethodPut
			if put {
				var in struct {
					Hidden *bool `json:"hidden"`
				}
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Hidden == nil {
					say(w, http.StatusBadRequest, "bad_body", "Send {\"hidden\": true} or {\"hidden\": false}.")
					return
				}
				on = *in.Hidden
			}
			ms := r.PathValue("multisig")
			tag, err := pool.Exec(r.Context(), `update mandate.user_squads set hidden = $3 where owner_hash = $1 and multisig = $2`, notes.WalletHash(me), ms, on)
			switch {
			case err != nil:
				say(w, http.StatusInternalServerError, "internal", "Mandate could not change this just now. Try again in a minute.")
			case tag.RowsAffected() == 0:
				say(w, http.StatusNotFound, "not_yours", "This Squads is not in your list.")
			case put:
				w.WriteHeader(http.StatusNoContent)
			default:
				writeAnswer(w, http.StatusOK, map[string]any{"multisig": ms, "hidden": on})
			}
		}
	}
	srv.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("POST /api/me/squads/{multisig}/hidden", hide(true))
		mux.HandleFunc("DELETE /api/me/squads/{multisig}/hidden", hide(false))
		mux.HandleFunc("PUT /api/me/squads/{multisig}/hidden", hide(false)) // {hidden: true|false} → 204
	})
	// deleting your data forgets your Squads too
	if forget := srv.Forget; forget != nil {
		srv.Forget = func(ctx context.Context, me string) error {
			h := notes.WalletHash(me)
			if _, err := pool.Exec(ctx, `delete from mandate.user_squads where owner_hash = $1`, h); err != nil {
				return err
			}
			if _, err := pool.Exec(ctx, `delete from mandate.user_squads_scan where owner_hash = $1`, h); err != nil {
				return err
			}
			return forget(ctx, me)
		}
	}
}

// scanMembers asks Solana which Squads me is a member of when the last ask
// is older than memberScanEvery, and keeps the answer: new ones are added,
// and ones it is no longer a member of lose the mark (kept if saved). It
// answers when Solana was last asked (nil: never answered).
func scanMembers(ctx context.Context, pool *pgxpool.Pool, me string, rpc func() squads.Caller) *time.Time {
	owner := notes.WalletHash(me)
	var at time.Time
	if err := pool.QueryRow(ctx, `select at from mandate.user_squads_scan where owner_hash = $1`, owner).Scan(&at); err == nil && time.Since(at) < memberScanEvery {
		return &at
	}
	pk, err := wallet.ParsePublicKey(me)
	if err != nil {
		return nil
	}
	sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	found, complete, err := squads.MultisigsOf(sctx, rpc(), pk)
	if err != nil {
		log.Printf("my squads: members of %s: %s", notes.ShortAddress(me), clients.RedactText(err.Error()))
		if at.IsZero() {
			return nil
		}
		return &at
	}
	keep := make([]string, 0, len(found))
	for _, k := range found {
		keep = append(keep, k.String())
		_, _ = pool.Exec(ctx, `insert into mandate.user_squads (owner_hash, multisig, member) values ($1, $2, true)
			on conflict (owner_hash, multisig) do update set member = true`, owner, k.String())
	}
	if complete {
		_, _ = pool.Exec(ctx, `update mandate.user_squads set member = false where owner_hash = $1 and member and not (multisig = any($2))`, owner, keep)
		_, _ = pool.Exec(ctx, `delete from mandate.user_squads where owner_hash = $1 and not member and not saved`, owner)
		_, _ = pool.Exec(ctx, `insert into mandate.user_squads_scan (owner_hash, at) values ($1, now())
			on conflict (owner_hash) do update set at = now()`, owner)
		now := time.Now().UTC()
		return &now
	}
	if at.IsZero() {
		return nil
	}
	return &at
}

// listSquads is me's Squads, members' first, then newest saved; each with
// its team on Mandate when one keeps rules on it, its vault's last stored
// total, and its newest check-up.
func listSquads(ctx context.Context, st *store.Store, pool *pgxpool.Pool, hs *holdings.Service, me string) ([]MySquad, error) {
	rows, err := pool.Query(ctx, `select multisig, label, saved, member, hidden, added_at from mandate.user_squads where owner_hash = $1
		order by member desc, added_at desc`, notes.WalletHash(me))
	if err != nil {
		return nil, err
	}
	out := []MySquad{}
	for rows.Next() {
		var x MySquad
		if err := rows.Scan(&x.Multisig, &x.Name, &x.Saved, &x.Member, &x.Hidden, &x.AddedAt); err == nil {
			out = append(out, x)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		x := &out[i]
		vault, team, err := vaultOf(ctx, st, x.Multisig)
		if err != nil {
			continue
		}
		x.Vault = vault
		if team != nil {
			id := team.ID
			x.TeamID = &id
			x.Line = teamLine(ctx, pool, team.ID)
			if x.Name == "" {
				x.Name = team.Name
			}
		}
		if sum, err := hs.Summarize(ctx, vault); err == nil {
			x.VaultTotalUSD = sum.TotalUSD
		}
		var c MyCheckup
		var need *int
		if err := pool.QueryRow(ctx, `select id, coalesce(finished_at, created_at), coalesce(report->'verdict'->>'sentence', ''),
			(report->'verdict'->>'need_work')::int from mandate.checkup where status = 'ready' and address in ($1, $2)
			order by created_at desc limit 1`, x.Multisig, vault).Scan(&c.ID, &c.At, &c.Sentence, &need); err == nil {
			if need != nil {
				c.NeedWork = *need
			}
			c.At = c.At.UTC()
			x.Checkup = &c
		}
	}
	return out, nil
}
