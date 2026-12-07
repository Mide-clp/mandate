package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/teamread"
	"github.com/mide-clp/mandate/internal/vault"
)

// ActivityDays is how far back a team's activity and its members' last
// signatures are read.
const ActivityDays = 90

// ActivityPage is how many of a vault's transactions one page reads.
const ActivityPage = 40

// SquadsApp is where a team opens its proposals in the Squads app.
func squadsApp(multisig string) string {
	return "https://app.squads.so/squads/" + multisig + "/transactions"
}

// useSquadsTeam serves one Squads team's pages, read from Solana for
// anyone (read-only; a vault's address answers for its Squads):
//
//	GET /api/squads/{address}/members           settings and members, each with what it may do, when it last signed, and Mandate's key
//	GET /api/squads/{address}/vaults            every vault with its coins and value
//	GET /api/squads/{address}/activity          a vault's transactions of the last 90 days, 40 a page (?vault=, ?before=)
//	GET /api/squads/{address}/proposals/solana  the proposals on Solana: state, signatures, who made them, Mandate's
func useSquadsTeam(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hold *holdings.Service) {
	rd := &teamread.Reader{RPC: func() vault.Caller { return solanaRPC() }}
	useSquadsTeamWith(srv, st, pool, hold, rd, func(ctx context.Context) map[string]bool { return mandateKeys(ctx, pool) })
}

// mandateKeys are the public keys Mandate proposes with: its own key file
// and every team's agent key it keeps.
func mandateKeys(ctx context.Context, pool *pgxpool.Pool) map[string]bool {
	out := map[string]bool{}
	if p := keys.Path(keys.AgentKey); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			var k []byte
			if json.Unmarshal(b, &k) == nil && len(k) == 64 {
				out[wallet.PublicKey(k[32:64]).String()] = true
			}
			for i := range k {
				k[i] = 0
			}
		}
	}
	if pool != nil {
		rows, err := pool.Query(ctx, `select pubkey from mandate.agent_key union select agent_member from mandate.treasury where agent_member is not null`)
		if err == nil {
			for rows.Next() {
				var k string
				if rows.Scan(&k) == nil && k != "" {
					out[k] = true
				}
			}
			rows.Close()
		}
	}
	return out
}

type squadsErr struct {
	code      int
	kind, say string
}

func (e *squadsErr) Error() string { return e.say }

var (
	errBadAddress = &squadsErr{http.StatusBadRequest, "bad_address", "That is not a whole Solana address. Paste all of it."}
	errNotSquads  = &squadsErr{http.StatusNotFound, "not_squads", "This address is not a Squads team, and Mandate could not find the team of a vault at it."}
	errSolanaRead = &squadsErr{http.StatusBadGateway, "solana", "Mandate could not read this Squads from Solana just now. Nothing was saved. Try again in a minute."}
)

func useSquadsTeamWith(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hold *holdings.Service, rd *teamread.Reader, agentsOf func(context.Context) map[string]bool) {
	now := func() time.Time { return time.Now().UTC() }
	fail := func(w http.ResponseWriter, a string, err error) {
		var e *squadsErr
		if !errors.As(err, &e) {
			log.Printf("squads team %s: %s", notes.ShortAddress(a), clients.RedactText(err.Error()))
			e = errSolanaRead
		}
		writeAnswer(w, e.code, map[string]string{"error": e.kind, "sentence": e.say})
	}
	signedIn := func(r *http.Request) string {
		if srv.Guard == nil {
			return ""
		}
		if id, ok := srv.Guard.Identify(r); ok {
			return id.Subject
		}
		return ""
	}
	// the multisig behind an address: itself, a kept team's vault, or a vault
	// Solana's lookup finds the team of
	open := func(ctx context.Context, a string) (*teamread.Team, error) {
		pk, err := wallet.ParsePublicKey(strings.TrimSpace(a))
		if err != nil {
			return nil, errBadAddress
		}
		t, err := rd.Team(ctx, pk)
		if err == nil {
			return t, nil
		}
		if !errors.Is(err, teamread.ErrNotSquads) {
			return nil, err
		}
		var ms string
		if st != nil {
			_ = st.Pool.QueryRow(ctx, `select t.multisig from mandate.team t join mandate.treasury y on y.team_id = t.id
				where t.status <> 'deleted' and y.vault = $1 order by t.id limit 1`, pk.String()).Scan(&ms)
		}
		if ms == "" && srv.CheckupKind != nil {
			if kind, id, err := srv.CheckupKind(ctx, pk.String()); err == nil && kind == "squads" && id != pk.String() {
				ms = id
			}
		}
		if ms == "" {
			return nil, errNotSquads
		}
		mk, err := wallet.ParsePublicKey(ms)
		if err != nil {
			return nil, errNotSquads
		}
		t, err = rd.Team(ctx, mk)
		if errors.Is(err, teamread.ErrNotSquads) {
			return nil, errNotSquads
		}
		return t, err
	}
	keptTeam := func(ctx context.Context, ms string) *store.Team {
		if st == nil {
			return nil
		}
		t, err := st.TeamByMultisig(ctx, ms)
		if err != nil {
			return nil
		}
		return &t
	}

	srv.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/squads/{address}/members", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			a := r.PathValue("address")
			t, err := open(ctx, a)
			if err != nil {
				fail(w, a, err)
				return
			}
			ms := t.Multisig
			me := signedIn(r)
			agents := agentsOf(ctx)
			since := now().AddDate(0, 0, -ActivityDays)
			hist, herr := rd.History(ctx, t.Address, since)
			last := map[string]time.Time{}
			if herr == nil {
				last = hist.LastSigned()
			}
			v0, _, _ := squads.VaultAddress(t.Address, 0)
			members := []map[string]any{}
			var agent *string
			you := false
			for _, m := range ms.Members {
				k := m.Key.String()
				isAgent := agents[k]
				row := map[string]any{"address": k, "permissions": squads.PermissionNames(m.Permissions),
					"permission_words": permissionWords(m.Permissions), "agent": isAgent, "agent_words": "", "agent_extra": false,
					"last_signed_at": nil, "you": me != "" && me == k}
				if isAgent {
					kk := k
					agent = &kk
					extra := m.Permissions&^squads.PermInitiate != 0
					row["agent_extra"] = extra || m.Permissions&squads.PermInitiate == 0
					row["agent_words"] = agentWords(m.Permissions)
				}
				switch at, ok := last[k]; {
				case ok:
					row["last_signed_at"] = at
					row["last_signed_words"] = "Last signed " + dayWords(at)
				case herr != nil:
					row["last_signed_words"] = "Mandate could not read when it last signed"
				case hist.Complete:
					row["last_signed_words"] = fmt.Sprintf("Not signed in %d days", ActivityDays)
				default:
					row["last_signed_words"] = "Not signed in the transactions Mandate read"
				}
				if me != "" && me == k {
					you = true
				}
				members = append(members, row)
			}
			histWords := fmt.Sprintf("Last signed is read from this team's transactions of the last %d days.", ActivityDays)
			if herr != nil {
				histWords = "Mandate could not read this team's transactions from Solana just now, so it cannot say when each member last signed."
			} else if !hist.Complete {
				histWords = fmt.Sprintf("Last signed is read from this team's newest %d transactions of the last %d days.", len(hist.Txs), ActivityDays)
			}
			out := map[string]any{"multisig": t.Address.String(), "vault": v0.String(), "name": "", "kept": false, "team_id": nil,
				"threshold": ms.Threshold, "voters": ms.Voters(), "members_count": len(ms.Members),
				"time_lock_seconds": ms.TimeLock, "time_lock_words": timeLockWords(ms.TimeLock),
				"settings_words": settingsWords(ms.ConfigAuthority), "sentence": membersSentence(len(ms.Members), ms.Voters(), int(ms.Threshold)),
				"members": members, "agent": agent, "you_member": you, "signed_in": me != "",
				"read_at": t.ReadAt, "read_words": "Read from Solana " + timeWords(t.ReadAt), "history_words": histWords}
			if k := keptTeam(ctx, t.Address.String()); k != nil {
				out["kept"], out["team_id"] = true, k.ID
				if !strings.HasPrefix(k.Name, "Squads ") {
					out["name"] = k.Name
				}
			}
			writeAnswer(w, http.StatusOK, out)
		})

		mux.HandleFunc("GET /api/squads/{address}/vaults", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			a := r.PathValue("address")
			t, err := open(ctx, a)
			if err != nil {
				fail(w, a, err)
				return
			}
			idxs, err := vaultsOf(ctx, rd, t)
			if err != nil {
				fail(w, a, err)
				return
			}
			type coin struct {
				Mint     string   `json:"mint"`
				Symbol   string   `json:"symbol"`
				Name     string   `json:"name"`
				Amount   *float64 `json:"amount"`
				ValueUSD *float64 `json:"value_usd"`
			}
			type vaultRow struct {
				Index    int        `json:"index"`
				Name     string     `json:"name"`
				Address  string     `json:"address"`
				TotalUSD *float64   `json:"total_usd"`
				Share    *float64   `json:"share"`
				Coins    []coin     `json:"coins"`
				More     int        `json:"more"`
				State    string     `json:"state"`
				Sentence string     `json:"sentence"`
				ReadAt   *time.Time `json:"read_at"`
			}
			var rows []vaultRow
			var total float64
			priced, allRead := false, true
			var readAt *time.Time
			for _, i := range idxs {
				v, _, _ := squads.VaultAddress(t.Address, i)
				row := vaultRow{Index: int(i), Name: fmt.Sprintf("Vault %d", int(i)+1), Address: v.String(), Coins: []coin{}, State: "ok"}
				if hold == nil {
					row.State, row.Sentence = "unavailable", "Mandate cannot read vaults right now."
					rows = append(rows, row)
					allRead = false
					continue
				}
				p, err := hold.Build(ctx, v.String(), false, nil)
				switch {
				case err != nil:
					log.Printf("squads team %s: vault %d: %s", notes.ShortAddress(a), i, clients.RedactText(strings.ReplaceAll(err.Error(), v.String(), notes.ShortAddress(v.String()))))
					row.State, row.Sentence = "failed", "Mandate could not read this vault just now. Try again in a minute."
				case p.State == holdings.StateUnavailable || p.State == holdings.StateLimit:
					row.State, row.Sentence = p.State, strings.TrimSpace(p.Sentence+" "+p.Sub)
				}
				if row.State != "ok" {
					allRead = false
					rows = append(rows, row)
					continue
				}
				row.ReadAt = p.ReadAt
				if p.ReadAt != nil && (readAt == nil || p.ReadAt.Before(*readAt)) {
					readAt = p.ReadAt
				}
				row.TotalUSD = p.TotalUSD
				if p.TotalUSD != nil {
					total += *p.TotalUSD
					priced = true
				}
				if hold.Notes != nil {
					if _, _, hs, more, err := hold.Notes.DB.Holdings(ctx, notes.WalletHash(v.String())); err == nil {
						sort.SliceStable(hs, func(x, y int) bool { return val(hs[x].ValueUSD) > val(hs[y].ValueUSD) })
						for n, h := range hs {
							if n >= 6 {
								row.More++
								continue
							}
							row.Coins = append(row.Coins, coin{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, Amount: h.Amount, ValueUSD: h.ValueUSD})
						}
						row.More += more
					}
				}
				rows = append(rows, row)
			}
			for i := range rows {
				if rows[i].TotalUSD != nil && total > 0 {
					s := *rows[i].TotalUSD / total
					rows[i].Share = &s
				}
			}
			out := map[string]any{"multisig": t.Address.String(), "vaults": rows, "total_usd": nil, "read_at": readAt}
			n := plural(len(rows), "vault", "vaults")
			switch {
			case priced:
				out["total_usd"] = total
				out["sentence"] = fmt.Sprintf("%s in %s.", usdWords(total), n)
				if !allRead {
					out["sentence"] = fmt.Sprintf("%s in the vaults Mandate could read.", usdWords(total))
				}
			case allRead:
				out["sentence"] = fmt.Sprintf("Mandate found no coins it has a price for in %s.", n)
			default:
				out["sentence"] = "Mandate could not read this treasury's value just now."
			}
			writeAnswer(w, http.StatusOK, out)
		})

		mux.HandleFunc("GET /api/squads/{address}/activity", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			a := r.PathValue("address")
			t, err := open(ctx, a)
			if err != nil {
				fail(w, a, err)
				return
			}
			idxs, err := vaultsOf(ctx, rd, t)
			if err != nil {
				fail(w, a, err)
				return
			}
			want := 0
			if v := r.URL.Query().Get("vault"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 255 {
					writeAnswer(w, http.StatusBadRequest, map[string]string{"error": "bad_vault", "sentence": "There is no such vault in this Squads."})
					return
				}
				want = n
			}
			vaults := []map[string]any{}
			for _, i := range idxs {
				v, _, _ := squads.VaultAddress(t.Address, i)
				vaults = append(vaults, map[string]any{"index": int(i), "name": fmt.Sprintf("Vault %d", int(i)+1), "address": v.String()})
			}
			va, _, err := squads.VaultAddress(t.Address, uint8(want))
			if err != nil {
				fail(w, a, err)
				return
			}
			before := strings.TrimSpace(r.URL.Query().Get("before"))
			if before != "" {
				if b, err := wallet.Base58Decode(before); err != nil || len(b) != 64 {
					writeAnswer(w, http.StatusBadRequest, map[string]string{"error": "bad_before", "sentence": "Mandate could not tell where to read on from. Open the page again."})
					return
				}
			}
			since := now().AddDate(0, 0, -ActivityDays)
			page, err := rd.Vault(ctx, va.String(), before, since, ActivityPage)
			if err != nil {
				fail(w, a, err)
				return
			}
			agents := agentsOf(ctx)
			props, _ := rd.Proposals(ctx, t.Address)
			byTx := map[string]teamread.Proposal{}
			for _, p := range props {
				byTx[p.Transaction] = p
			}
			indexOf := teamread.Indexer(t.Address, t.Multisig.TransactionIndex)
			// who proposed and approved one whose accounts are closed: from the team's own transactions
			var whos map[uint64]*teamread.Who
			for _, it := range page.Items {
				if p, ok := byTx[it.Executed]; it.Executed != "" && (!ok || p.Creator == "") {
					if h, err := rd.History(ctx, t.Address, since); err == nil {
						whos = h.Whos(t.Address, indexOf)
					}
					break
				}
			}
			syms := symbolsOf(ctx, pool, hold, va.String(), page.Items)
			counts := map[string]int{"in": 0, "out": 0, "swap": 0, "other": 0}
			items := []map[string]any{}
			for _, it := range page.Items {
				kind := teamread.Kind(it.Moves)
				if it.Failed {
					kind = "other"
				}
				counts[kind]++
				moves := []map[string]any{}
				for _, m := range it.Moves {
					moves = append(moves, map[string]any{"mint": m.Mint, "symbol": syms(m.Mint), "amount": m.Amount})
				}
				row := map[string]any{"signature": it.Signature, "at": it.At, "kind": kind, "words": movesWords(it.Moves, it.Failed, syms),
					"moves": moves, "proposal": nil, "failed": it.Failed, "explorer": "https://solscan.io/tx/" + it.Signature}
				if it.Executed != "" {
					idx, ok := indexOf(it.Executed)
					var by string
					var signed []string
					if p, found := byTx[it.Executed]; found {
						idx, ok = p.Index, true
						by, signed = p.Creator, p.Approved
					}
					if ok && whos != nil && whos[idx] != nil {
						if by == "" {
							by = whos[idx].ProposedBy
						}
						if len(signed) == 0 {
							signed = whos[idx].Approved
						}
					}
					if ok {
						var byPtr *string
						if by != "" {
							byPtr = &by
						}
						if signed == nil {
							signed = []string{}
						}
						row["proposal"] = map[string]any{"index": idx, "proposed_by": byPtr, "proposed_by_mandate": agents[by],
							"signed_by": signed, "carried_out_by": it.Executor, "words": proposalWords(idx, by, signed, it.Executor, agents)}
					}
				}
				items = append(items, row)
			}
			out := map[string]any{"multisig": t.Address.String(), "vault": va.String(), "vault_index": want, "vaults": vaults,
				"since": since, "items": items, "counts": counts, "next": nil, "read_back_to": page.ReadBackTo,
				"complete": page.Complete, "read_at": page.ReadAt,
				"sentence": activitySentence(counts, page, before == "", since)}
			if page.Next != "" {
				out["next"] = page.Next
			}
			if page.Missed > 0 {
				out["missed_words"] = fmt.Sprintf("Mandate could not read %s just now; they are left out.", plural(page.Missed, "transaction", "transactions"))
			}
			writeAnswer(w, http.StatusOK, out)
		})

		mux.HandleFunc("GET /api/squads/{address}/proposals/solana", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			a := r.PathValue("address")
			t, err := open(ctx, a)
			if err != nil {
				fail(w, a, err)
				return
			}
			props, err := rd.Proposals(ctx, t.Address)
			if err != nil {
				fail(w, a, err)
				return
			}
			agents := agentsOf(ctx)
			// Mandate's own record of what each of its proposals does
			type rec struct {
				number int64
				what   string
			}
			recs := map[uint64]rec{}
			if k := keptTeam(ctx, t.Address.String()); k != nil && st != nil {
				if ps, err := st.Proposals(ctx, k.ID, ""); err == nil {
					for _, p := range ps {
						if p.TransactionIndex != nil && *p.TransactionIndex > 0 {
							recs[uint64(*p.TransactionIndex)] = rec{p.ID, strings.TrimSuffix(strings.TrimSpace(p.Title), ".")}
						}
					}
				}
			}
			// the creator of one whose transaction is closed: from the team's own transactions
			var whos map[uint64]*teamread.Who
			for _, p := range props {
				if p.Creator == "" {
					if h, err := rd.History(ctx, t.Address, time.Now().UTC().AddDate(0, 0, -ActivityDays)); err == nil {
						whos = h.Whos(t.Address, teamread.Indexer(t.Address, t.Multisig.TransactionIndex))
					}
					break
				}
			}
			needed := int(t.Multisig.Threshold)
			var agent *string
			for _, m := range t.Multisig.Members {
				if agents[m.Key.String()] {
					k := m.Key.String()
					agent = &k
				}
			}
			counts := map[string]int{"waiting": 0, "approved": 0, "executed": 0, "rejected": 0, "cancelled": 0}
			mine := 0
			rows := []map[string]any{}
			for _, p := range props {
				creator := p.Creator
				if creator == "" && whos != nil && whos[p.Index] != nil {
					creator = whos[p.Index].ProposedBy
				}
				rc, recorded := recs[p.Index]
				by := agents[creator] || recorded
				status, words := proposalState(p, t.Multisig.StaleTransactionIndex)
				if by {
					mine++
					c := status
					if c == "stale" || c == "draft" {
						c = "cancelled"
						if status == "draft" {
							c = "waiting"
						}
					}
					counts[c]++
				}
				var at, cr, number any
				if !p.StatusAt.IsZero() {
					at = p.StatusAt
				}
				if creator != "" {
					cr = creator
				}
				if recorded {
					number = rc.number
				}
				kind := p.Kind
				if kind == "" {
					kind = "other"
				}
				rows = append(rows, map[string]any{"index": p.Index, "kind": kind, "status": status, "status_words": words, "status_at": at,
					"creator": cr, "by_mandate": by, "approved": p.Approved, "rejected": p.Rejected, "cancelled": p.Cancelled,
					"have": len(p.Approved), "needed": needed,
					"signatures_words": fmt.Sprintf("%d of %s", len(p.Approved), plural(needed, "signature", "signatures")),
					"vault_index": p.VaultIndex, "squads_url": squadsApp(t.Address.String()), "number": number, "what": rc.what})
			}
			// what waits first, then newest
			sort.SliceStable(rows, func(x, y int) bool {
				wx, wy := rows[x]["status"] == "waiting", rows[y]["status"] == "waiting"
				if wx != wy {
					return wx
				}
				return rows[x]["index"].(uint64) > rows[y]["index"].(uint64)
			})
			sentence := "Nothing is waiting for your signers."
			switch n := counts["waiting"]; {
			case mine == 0:
				sentence = "Mandate has made no proposals in this Squads."
			case n == 1:
				sentence = "1 proposal is waiting for your signers."
			case n > 1:
				sentence = fmt.Sprintf("%d proposals are waiting for your signers.", n)
			}
			writeAnswer(w, http.StatusOK, map[string]any{"multisig": t.Address.String(), "threshold": needed, "agent": agent,
				"read_at": time.Now().UTC(), "sentence": sentence, "note": "Mandate only ever proposes; a person approves in Squads.",
				"closed_note": "A proposal the team closed in Squads is no longer on Solana and is not listed.",
				"mandate": mine, "all": len(props), "counts": counts, "proposals": rows, "squads_url": squadsApp(t.Address.String())})
		})
	})
}

// vaultsOf is the team's vaults worth showing: vault 1 always, any a
// proposal uses, any holding SOL.
func vaultsOf(ctx context.Context, rd *teamread.Reader, t *teamread.Team) ([]uint8, error) {
	var used []uint8
	if props, err := rd.Proposals(ctx, t.Address); err == nil {
		for _, p := range props {
			if p.VaultIndex != nil {
				used = append(used, *p.VaultIndex)
			}
		}
	}
	return rd.Vaults(ctx, t.Address, used)
}

// symbolsOf names the coins of a vault's moves: the vault's own last read,
// then what Mandate has stored of each coin, else the coin's short address.
func symbolsOf(ctx context.Context, pool *pgxpool.Pool, hold *holdings.Service, vaultAddr string, items []teamread.VaultTx) func(string) string {
	known := map[string]string{teamread.WSOL: "SOL", "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v": "USDC", "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB": "USDT"}
	if hold != nil && hold.Notes != nil {
		if _, _, hs, _, err := hold.Notes.DB.Holdings(ctx, notes.WalletHash(vaultAddr)); err == nil {
			for _, h := range hs {
				if h.Symbol != "" {
					known[h.Mint] = strings.ToUpper(h.Symbol)
				}
			}
		}
	}
	var want []string
	for _, it := range items {
		for _, m := range it.Moves {
			if _, ok := known[m.Mint]; !ok {
				want = append(want, m.Mint)
			}
		}
	}
	if len(want) > 0 && pool != nil {
		rows, err := pool.Query(ctx, `select mint, symbol from mandate.analyst_holding where mint = any($1) and symbol <> ''
			union all select mint, symbol from mandate.resolved where mint = any($1) and symbol <> ''
			union all select address, symbol from mandate.collect_token where address = any($1) and symbol <> ''`, want)
		if err == nil {
			for rows.Next() {
				var m, s string
				if rows.Scan(&m, &s) == nil {
					if _, ok := known[m]; !ok {
						known[m] = strings.ToUpper(s)
					}
				}
			}
			rows.Close()
		}
	}
	return func(mint string) string {
		if s, ok := known[mint]; ok {
			return s
		}
		return notes.ShortAddress(mint)
	}
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func dayWords(t time.Time) string { return t.UTC().Format("2 Jan") }

func timeWords(t time.Time) string { return t.UTC().Format("2 Jan, 15:04") + " UTC" }

// usdWords is a dollar amount as the pages print it: "$1,234", "$12.50".
func usdWords(v float64) string {
	if v < 100 {
		return "$" + strconv.FormatFloat(math.Round(v*100)/100, 'f', 2, 64)
	}
	return "$" + thousands(int64(math.Round(v)))
}

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// amountWords is an amount of a coin in few figures: "2", "0.5", "1,250",
// "0.0031".
func amountWords(v float64) string {
	v = math.Abs(v)
	switch {
	case v >= 1000:
		return thousands(int64(math.Round(v)))
	case v >= 1:
		return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 2, 64), "0"), ".")
	case v == 0:
		return "0"
	}
	s := strconv.FormatFloat(v, 'g', 2, 64)
	if strings.Contains(s, "e") {
		s = strconv.FormatFloat(v, 'f', -1, 64)
	}
	return s
}

func permissionWords(mask uint8) string {
	var can []string
	if mask&squads.PermInitiate != 0 {
		can = append(can, "proposes")
	}
	if mask&squads.PermVote != 0 {
		can = append(can, "approves")
	}
	if mask&squads.PermExecute != 0 {
		can = append(can, "carries out")
	}
	switch len(can) {
	case 0:
		return "Can do nothing in this Squads"
	case 1:
		return capFirst(can[0]) + " only"
	case 2:
		return capFirst(can[0]) + " and " + can[1]
	}
	return capFirst(can[0]) + ", " + can[1] + " and " + can[2]
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func agentWords(mask uint8) string {
	if mask&squads.PermInitiate == 0 {
		return "Mandate's key. It cannot propose here: give it the Initiate permission in Squads."
	}
	var also []string
	if mask&squads.PermVote != 0 {
		also = append(also, "approve")
	}
	if mask&squads.PermExecute != 0 {
		also = append(also, "carry out")
	}
	if len(also) == 0 {
		return "Mandate's key. It can only propose: it cannot approve, carry out or change members."
	}
	return "Mandate's key. In Squads it can also " + strings.Join(also, " and ") + "; Mandate itself only ever proposes."
}

func durationWords(sec uint32) string {
	switch {
	case sec%86400 == 0:
		return plural(int(sec/86400), "day", "days")
	case sec%3600 == 0:
		return plural(int(sec/3600), "hour", "hours")
	case sec%60 == 0:
		return plural(int(sec/60), "minute", "minutes")
	}
	return plural(int(sec), "second", "seconds")
}

func timeLockWords(sec uint32) string {
	if sec == 0 {
		return "No time lock: an approved proposal can be carried out at once."
	}
	d := durationWords(sec)
	return "Time lock of " + d + ": an approved proposal waits " + d + " before it can be carried out."
}

func settingsWords(auth wallet.PublicKey) string {
	if auth.IsZero() {
		return "Changing members or the threshold needs the members' approval in Squads."
	}
	return "One key, " + notes.ShortAddress(auth.String()) + ", can change members and the threshold on its own."
}

func membersSentence(members, voters, threshold int) string {
	if voters == members {
		them := "of them"
		if members == 1 {
			return "1 member. It must approve each proposal."
		}
		return fmt.Sprintf("%s. %d %s must approve a proposal.", plural(members, "member", "members"), threshold, them)
	}
	return fmt.Sprintf("%s, %d of whom can approve. %d must approve a proposal.", plural(members, "member", "members"), voters, threshold)
}

func movesWords(ms []teamread.Move, failed bool, sym func(string) string) string {
	if failed {
		return "Failed on Solana: nothing moved."
	}
	say := func(m teamread.Move) string { return amountWords(m.Amount) + " " + sym(m.Mint) }
	var in, out []string
	for _, m := range ms {
		if m.Amount > 0 {
			in = append(in, say(m))
		} else if m.Amount < 0 {
			out = append(out, say(m))
		}
	}
	switch {
	case len(in) > 0 && len(out) > 0:
		return "Swapped " + joinAnd(out) + " for " + joinAnd(in)
	case len(in) > 0:
		return "Received " + joinAnd(in)
	case len(out) > 0:
		return "Sent " + joinAnd(out)
	}
	return "No coins moved in or out of this vault"
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func whoWords(k string, agents map[string]bool) string {
	if agents[k] {
		return notes.ShortAddress(k) + " (Mandate's key)"
	}
	return notes.ShortAddress(k)
}

func proposalWords(idx uint64, by string, signed []string, executor string, agents map[string]bool) string {
	parts := []string{fmt.Sprintf("Proposal %d", idx)}
	if by != "" {
		parts = append(parts, "proposed by "+whoWords(by, agents))
	}
	if len(signed) > 0 {
		var ws []string
		for _, s := range signed {
			ws = append(ws, whoWords(s, agents))
		}
		parts = append(parts, "signed by "+joinAnd(ws))
	} else if executor != "" {
		parts = append(parts, "carried out by "+whoWords(executor, agents))
	}
	return strings.Join(parts, " · ")
}

func proposalState(p teamread.Proposal, stale uint64) (string, string) {
	open := p.Status == squads.StatusDraft || p.Status == squads.StatusActive || p.Status == squads.StatusApproved
	if open && p.Index <= stale && p.Kind != "vault" && p.Kind != "batch" {
		return "stale", "Out of date: the team's settings changed after it was made"
	}
	if (p.Status == squads.StatusDraft || p.Status == squads.StatusActive) && p.Index <= stale {
		return "stale", "Out of date: the team's settings changed after it was made"
	}
	switch p.Status {
	case squads.StatusDraft:
		return "draft", "Not yet open for signatures"
	case squads.StatusActive:
		return "waiting", "Waiting for signers"
	case squads.StatusApproved, squads.StatusExecuting:
		return "approved", "Approved, not yet carried out"
	case squads.StatusExecuted:
		return "executed", "Carried out"
	case squads.StatusRejected:
		return "rejected", "Rejected by the signers"
	case squads.StatusCancelled:
		return "cancelled", "Cancelled by the signers"
	}
	return "draft", "Not yet open for signatures"
}

func activitySentence(c map[string]int, p *teamread.VaultPage, first bool, since time.Time) string {
	var parts []string
	if c["in"] > 0 {
		parts = append(parts, fmt.Sprintf("%d in", c["in"]))
	}
	if c["out"] > 0 {
		parts = append(parts, fmt.Sprintf("%d out", c["out"]))
	}
	if c["swap"] > 0 {
		parts = append(parts, plural(c["swap"], "swap", "swaps"))
	}
	if c["other"] > 0 {
		parts = append(parts, fmt.Sprintf("%d with no coins moved", c["other"]))
	}
	n := c["in"] + c["out"] + c["swap"] + c["other"]
	switch {
	case n == 0 && first:
		return fmt.Sprintf("No transactions in %d days.", ActivityDays)
	case n == 0:
		return "No older transactions."
	case first && p.Complete:
		return fmt.Sprintf("In %d days: %s.", ActivityDays, joinAnd(parts))
	case p.ReadBackTo != nil:
		return fmt.Sprintf("Since %s: %s.", dayWords(*p.ReadBackTo), joinAnd(parts))
	}
	return joinAnd(parts) + "."
}
