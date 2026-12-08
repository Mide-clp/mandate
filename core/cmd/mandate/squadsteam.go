package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/teamread"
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
//	GET /api/squads/{address}/members           settings and members, each with what it may do and when it last signed
//	GET /api/squads/{address}/vaults            every vault with its coins and value
//	GET /api/squads/{address}/activity          a vault's transactions of the last 90 days, 40 a page (?vault=, ?before=)
//	GET /api/squads/{address}/proposals/solana  the team's own proposals on Solana, read-only: state, signatures, who made them
//
// Mandate holds no key: it never proposes, signs or sends.
func useSquadsTeam(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hold *holdings.Service) {
	// the process's one Squads reader, so the vaults and proposals are read and kept once
	useSquadsTeamWith(srv, st, pool, hold, teamReader())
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

func useSquadsTeamWith(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hold *holdings.Service, rd *teamread.Reader) {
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
			// ?signed=0: no last-signed history (90 days of transactions), for a
			// page that shows none of it (the Overview)
			skip := r.URL.Query().Get("signed") == "0"
			// the history (90 days of transactions) is the slow read: the
			// members answer at once with it when it is known, else it is
			// read in the background and comes with the next read
			// (signed_pending); ?signed=wait waits for it
			var hist *teamread.History
			var herr error
			pending := false
			last := map[string]time.Time{}
			since := now().AddDate(0, 0, -ActivityDays)
			switch {
			case skip:
			case r.URL.Query().Get("signed") == "wait":
				hist, herr = rd.History(ctx, t.Address, since)
			default:
				if h, ok := rd.HistoryKnown(t.Address, since); ok {
					hist = h
				} else {
					rd.HistoryLater(t.Address, since)
					pending, skip = true, true
				}
			}
			if hist != nil && herr == nil {
				last = hist.LastSigned()
			}
			v0, _, _ := squads.VaultAddress(t.Address, 0)
			members := []map[string]any{}
			you := false
			for _, m := range ms.Members {
				k := m.Key.String()
				row := map[string]any{"address": k, "permissions": squads.PermissionNames(m.Permissions),
					"permission_words": permissionWords(m.Permissions), "last_signed_at": nil, "you": me != "" && me == k}
				switch at, ok := last[k]; {
				case skip:
					// last_signed_at stays null and no words are given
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
			if pending {
				histWords = "Mandate is reading from Solana when each member last signed. It shows here in a minute."
			} else if skip {
				histWords = ""
			} else if herr != nil {
				histWords = "Mandate could not read this team's transactions from Solana just now, so it cannot say when each member last signed."
			} else if !hist.Complete {
				histWords = fmt.Sprintf("Last signed is read from this team's newest %d transactions of the last %d days.", len(hist.Txs), ActivityDays)
			}
			out := map[string]any{"multisig": t.Address.String(), "vault": v0.String(), "name": "", "kept": false, "team_id": nil,
				"threshold": ms.Threshold, "voters": ms.Voters(), "members_count": len(ms.Members),
				"time_lock_seconds": ms.TimeLock, "time_lock_words": timeLockWords(ms.TimeLock),
				"settings_words": settingsWords(ms.ConfigAuthority), "sentence": membersSentence(len(ms.Members), ms.Voters(), int(ms.Threshold)),
				"members": members, "you_member": you, "signed_in": me != "",
				"read_at": t.ReadAt, "read_words": "Read from Solana " + timeWords(t.ReadAt), "history_words": histWords, "signed_pending": pending}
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
			// each vault is read on its own, up to three at a time; the rows keep the vaults' order
			rows := make([]vaultRow, len(idxs))
			gate := make(chan struct{}, VaultsAtOnce)
			var wg sync.WaitGroup
			for k, i := range idxs {
				wg.Add(1)
				go func(k int, i uint8) {
					defer wg.Done()
					gate <- struct{}{}
					defer func() { <-gate }()
					rows[k] = readVaultRow(ctx, a, hold, t, i)
				}(k, i)
			}
			wg.Wait()
			var total float64
			priced, allRead := false, true
			var readAt *time.Time
			for _, row := range rows {
				if row.State != "ok" {
					allRead = false
					continue
				}
				if row.ReadAt != nil && (readAt == nil || row.ReadAt.Before(*readAt)) {
					readAt = row.ReadAt
				}
				if row.TotalUSD != nil {
					total += *row.TotalUSD
					priced = true
				}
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
			counts := map[string]int{"in": 0, "out": 0, "swap": 0, "failed": 0, "other": 0}
			items := []map[string]any{}
			for _, it := range page.Items {
				kind := teamread.Kind(it.Moves)
				if it.Failed {
					kind = "failed"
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
						row["proposal"] = map[string]any{"index": idx, "proposed_by": byPtr,
							"signed_by": signed, "carried_out_by": it.Executor, "words": proposalWords(idx, by, signed, it.Executor)}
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
			needed, voters := int(t.Multisig.Threshold), t.Multisig.Voters()
			counts := map[string]int{"waiting": 0, "approved": 0, "executed": 0, "rejected": 0, "cancelled": 0}
			rows := []map[string]any{}
			for _, p := range props {
				creator := p.Creator
				if creator == "" && whos != nil && whos[p.Index] != nil {
					creator = whos[p.Index].ProposedBy
				}
				status, words := proposalState(p, t.Multisig.StaleTransactionIndex)
				c := status
				if c == "stale" || c == "draft" {
					c = "cancelled"
					if status == "draft" {
						c = "waiting"
					}
				}
				counts[c]++
				var at, cr any
				if !p.StatusAt.IsZero() {
					at = p.StatusAt
				}
				if creator != "" {
					cr = creator
				}
				kind := p.Kind
				if kind == "" {
					kind = "other"
				}
				rows = append(rows, map[string]any{"index": p.Index, "kind": kind, "status": status, "status_words": words, "status_at": at,
					"creator": cr, "approved": p.Approved, "rejected": p.Rejected, "cancelled": p.Cancelled,
					"have": len(p.Approved), "needed": needed,
					"signatures_words": sigWords(len(p.Approved), needed, status), "threshold_note": thresholdNote(len(p.Approved), needed, voters, status),
					"vault_index":      p.VaultIndex, "squads_url": squadsApp(t.Address.String())})
			}
			// what waits first, then newest
			sort.SliceStable(rows, func(x, y int) bool {
				wx, wy := rows[x]["status"] == "waiting", rows[y]["status"] == "waiting"
				if wx != wy {
					return wx
				}
				return rows[x]["index"].(uint64) > rows[y]["index"].(uint64)
			})
			sentence := "Nothing is waiting for this team's signers."
			switch n := counts["waiting"]; {
			case len(props) == 0:
				sentence = "This team has no open proposals in Squads."
			case n == 1:
				sentence = "1 proposal is waiting for this team's signers."
			case n > 1:
				sentence = fmt.Sprintf("%d proposals are waiting for this team's signers.", n)
			}
			writeAnswer(w, http.StatusOK, map[string]any{"multisig": t.Address.String(), "threshold": needed,
				"read_at": time.Now().UTC(), "sentence": sentence, "note": "The team's own proposals, read from Solana. Mandate does not propose, sign or carry out.",
				"closed_note": "A proposal the team closed in Squads is no longer on Solana and is not listed.",
				"all":         len(props), "counts": counts, "proposals": rows, "squads_url": squadsApp(t.Address.String())})
		})
	})
}

// VaultsAtOnce is how many vaults of one team are read at once.
const VaultsAtOnce = 3

type vaultCoin struct {
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	Amount   *float64 `json:"amount"`
	ValueUSD *float64 `json:"value_usd"`
}
type vaultRow struct {
	Index    int         `json:"index"`
	Name     string      `json:"name"`
	Address  string      `json:"address"`
	TotalUSD *float64    `json:"total_usd"`
	Share    *float64    `json:"share"`
	Coins    []vaultCoin `json:"coins"`
	More     int         `json:"more"`
	State    string      `json:"state"`
	Sentence string      `json:"sentence"`
	ReadAt   *time.Time  `json:"read_at"`
}

// readVaultRow reads one vault of a team: its value and its six largest coins.
func readVaultRow(ctx context.Context, a string, hold *holdings.Service, t *teamread.Team, i uint8) vaultRow {
	v, _, _ := squads.VaultAddress(t.Address, i)
	row := vaultRow{Index: int(i), Name: fmt.Sprintf("Vault %d", int(i)+1), Address: v.String(), Coins: []vaultCoin{}, State: "ok"}
	if hold == nil {
		row.State, row.Sentence = "unavailable", "Mandate cannot read vaults right now."
		return row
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
		return row
	}
	row.ReadAt = p.ReadAt
	row.TotalUSD = p.TotalUSD
	if hold.Notes != nil {
		if _, _, hs, more, err := hold.Notes.DB.Holdings(ctx, notes.WalletHash(v.String())); err == nil {
			sort.SliceStable(hs, func(x, y int) bool { return val(hs[x].ValueUSD) > val(hs[y].ValueUSD) })
			for n, h := range hs {
				if n >= 6 {
					row.More++
					continue
				}
				row.Coins = append(row.Coins, vaultCoin{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, Amount: h.Amount, ValueUSD: h.ValueUSD})
			}
			row.More += more
		}
	}
	return row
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

// sigWords is a proposal's approvals against the signatures needed, as the
// team's threshold reads today ("3 of the 5 signatures needed"); one
// approved with fewer, when fewer were needed, reads as its own count.
func sigWords(have, needed int, status string) string {
	if have < needed && (status == "approved" || status == "executed") {
		return plural(have, "signature", "signatures") + ", enough when it was approved"
	}
	if needed == 1 {
		return fmt.Sprintf("%d of the 1 signature needed", have)
	}
	return fmt.Sprintf("%d of the %d signatures needed", have, needed)
}

// thresholdNote says why an approved proposal has fewer signatures than the
// team needs now: it was approved when fewer had to; nil otherwise.
func thresholdNote(have, needed, voters int, status string) any {
	if have >= needed || (status != "approved" && status != "executed") {
		return nil
	}
	return fmt.Sprintf("It was approved when fewer signatures were needed; %d of %d must approve now.", needed, voters)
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
	if v > 0 && v < 0.1 {
		// as the pages print it: two figures under 10 cents ($0.062)
		return "$" + strconv.FormatFloat(v, 'g', 2, 64)
	}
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

func proposalWords(idx uint64, by string, signed []string, executor string) string {
	parts := []string{fmt.Sprintf("Proposal %d", idx)}
	if by != "" {
		parts = append(parts, "proposed by "+notes.ShortAddress(by))
	}
	if len(signed) > 0 {
		var ws []string
		for _, s := range signed {
			ws = append(ws, notes.ShortAddress(s))
		}
		parts = append(parts, "signed by "+joinAnd(ws))
	} else if executor != "" {
		parts = append(parts, "carried out by "+notes.ShortAddress(executor))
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
		parts = append(parts, fmt.Sprintf("%d coming in", c["in"]))
	}
	if c["out"] > 0 {
		parts = append(parts, fmt.Sprintf("%d going out", c["out"]))
	}
	if c["swap"] > 0 {
		parts = append(parts, plural(c["swap"], "swap", "swaps"))
	}
	if c["failed"] > 0 {
		parts = append(parts, fmt.Sprintf("%d that failed", c["failed"]))
	}
	if c["other"] > 0 {
		parts = append(parts, fmt.Sprintf("%d with no coins moved", c["other"]))
	}
	n := c["in"] + c["out"] + c["swap"] + c["failed"] + c["other"]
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
