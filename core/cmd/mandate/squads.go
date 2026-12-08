package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/teamread"
	"github.com/mide-clp/mandate/internal/vault"
)

// Tie is what joins a treasury's coin to its team: a rule that is broken
// on it, or a proposal about it that waits for signatures.
type Tie struct {
	Kind           string `json:"kind"` // rule, proposal or condition (a condition on the coin broke)
	Line           string `json:"line"`
	RuleNumber     *int   `json:"rule_number"`
	ProposalNumber *int64 `json:"proposal_number"`
}

// tieOf finds a team's tie to a coin: an open proposal that sells or buys
// it first, then a broken rule whose prepared fix is about it. Nil: none.
func tieOf(ctx context.Context, pool *pgxpool.Pool, teamID int64, mint string) *Tie {
	var id int64
	var title string
	err := pool.QueryRow(ctx, `select p.id, p.title from mandate.proposal p join mandate.plan pl on pl.id = p.plan_id
		where p.team_id = $1 and p.status = 'open' and (pl.sell_mint = $2 or pl.buy_mint = $2)
		order by p.id desc limit 1`, teamID, mint).Scan(&id, &title)
	if err == nil {
		return &Tie{Kind: "suggestion", ProposalNumber: &id,
			Line: fmt.Sprintf("Mandate suggests a change about it: %s", strings.TrimSuffix(strings.TrimSpace(title), ".")+".")}
	}
	var number int
	var sentence string
	err = pool.QueryRow(ctx, `select l.number, l.sentence from mandate.breach b join mandate.policy_line l on l.id = b.policy_line_id
		where b.team_id = $1 and b.closed_at is null and exists (select 1 from mandate.plan pl
			where pl.breach_id = b.id and (pl.sell_mint = $2 or pl.buy_mint = $2))
		order by b.opened_at desc limit 1`, teamID, mint).Scan(&number, &sentence)
	if err == nil {
		return &Tie{Kind: "rule", RuleNumber: &number,
			Line: "A rule of your team is broken on it: " + lowerFirstWord(strings.TrimSuffix(strings.TrimSpace(sentence), ".")) + "."}
	}
	return nil
}

// tooBigOn is the team's "no token too big" rule when its last check read
// it outside the limit and this coin, at share of the treasury, is over it.
func tooBigOn(ctx context.Context, pool *pgxpool.Pool, teamID int64, share *float64) *Tie {
	if share == nil {
		return nil
	}
	var number int
	var sentence string
	err := pool.QueryRow(ctx, `select number, sentence from mandate.policy_line where team_id = $1 and metric = 'largest_position_share'
		and last_value is not null and last_value > threshold and $2 > threshold order by number limit 1`, teamID, *share).Scan(&number, &sentence)
	if err != nil {
		return nil
	}
	return &Tie{Kind: "rule", RuleNumber: &number,
		Line: "A rule of your team is broken on it: " + lowerFirstWord(strings.TrimSuffix(strings.TrimSpace(sentence), ".")) + "."}
}

func lowerFirstWord(s string) string {
	if len(s) > 1 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'a' && s[1] <= 'z' {
		return strings.ToLower(s[:1]) + s[1:]
	}
	return s
}

// rulesChecked says whether a team's rules have been read at least once.
func rulesChecked(ctx context.Context, pool *pgxpool.Pool, teamID int64) bool {
	var ok bool
	_ = pool.QueryRow(ctx, `select exists (select 1 from mandate.policy_line where team_id = $1 and last_checked_at is not null)`, teamID).Scan(&ok)
	return ok
}

// vaultOf is where a Squads address keeps its coins, and the team that
// keeps rules on it (nil: no team does). The address is the multisig's or
// one of a kept team's vaults; for a multisig no team keeps, its first vault.
func vaultOf(ctx context.Context, st *store.Store, address string) (string, *store.Team, error) {
	var t store.Team
	var vault string
	err := st.Pool.QueryRow(ctx, `select t.id, t.name, t.multisig, y.vault from mandate.team t join mandate.treasury y on y.team_id = t.id
		where t.status <> 'deleted' and (t.multisig = $1 or y.vault = $1) order by t.id limit 1`, address).Scan(&t.ID, &t.Name, &t.Multisig, &vault)
	if err == nil && vault != "" {
		return vault, &t, nil
	}
	pk, perr := wallet.ParsePublicKey(address)
	if perr != nil {
		return "", nil, perr
	}
	v, _, verr := squads.VaultAddress(pk, 0)
	if verr != nil {
		return "", nil, verr
	}
	return v.String(), nil, nil
}

// useSquads serves a Squads treasury's coins beside its check-up:
//
//	GET /api/squads/{address}        {kind, address, kept}: whether a team keeps rules on it; nothing about the team
//	GET /api/squads/{address}/coins  the wallet answer for the treasury's coins, with kept, and for a kept team each row's tie
//
// and gives the personal read of a coin its place in the member's treasuries.
func useSquads(srv *api.Server, st *store.Store, pool *pgxpool.Pool, hold *holdings.Service) {
	bad := func(w http.ResponseWriter) {
		writeAnswer(w, http.StatusBadRequest, map[string]any{"error": "bad_address", "sentence": "That is not a whole Solana address. Paste all of it."})
	}
	srv.AddPublic(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/squads/{address}", func(w http.ResponseWriter, r *http.Request) {
			a := r.PathValue("address")
			_, team, err := vaultOf(r.Context(), st, a)
			if err != nil {
				bad(w)
				return
			}
			writeAnswer(w, http.StatusOK, map[string]any{"kind": "squads", "address": a, "kept": team != nil})
		})
		mux.HandleFunc("GET /api/squads/{address}/coins", func(w http.ResponseWriter, r *http.Request) {
			a := r.PathValue("address")
			vault, team, err := vaultOf(r.Context(), st, a)
			if err != nil {
				bad(w)
				return
			}
			p, err := hold.BuildAll(r.Context(), vaultsToRead(r.Context(), a, vault, team), holdings.ParseSince(r.URL.Query().Get("since"), time.Now().UTC()))
			if err != nil {
				log.Printf("squads: coins of %s: %s", notes.ShortAddress(a), clients.RedactText(strings.ReplaceAll(err.Error(), vault, notes.ShortAddress(vault))))
				code, sentence := http.StatusInternalServerError, "Mandate could not build this page just now. Try again in a minute."
				if errors.Is(err, holdings.ErrSource) {
					code, sentence = http.StatusBadGateway, "Mandate could not read this treasury just now. Nothing was saved. Try again in a minute."
				}
				writeAnswer(w, code, map[string]any{"error": "source", "sentence": sentence})
				return
			}
			// the page as it is, plus kept and each row's tie
			raw, _ := json.Marshal(p)
			var out map[string]any
			_ = json.Unmarshal(raw, &out)
			out["kept"] = team != nil
			// the same sentences, about a treasury
			for _, k := range []string{"sentence", "sub", "skipped"} {
				if t, ok := out[k].(string); ok {
					out[k] = strings.NewReplacer("this wallet", "this treasury", "This wallet", "This treasury", "the wallet", "the treasury").Replace(t)
				}
			}
			// conditions broken on the treasury's coins, for a kept team
			broke := map[string]string{}
			if team != nil {
				var mints []string
				for _, row := range p.Judged {
					mints = append(mints, row.Mint)
				}
				broke = brokenOn(r.Context(), srv, mints)
			}
			for _, k := range []string{"judged", "listed"} {
				rows, _ := out[k].([]any)
				for _, x := range rows {
					row, _ := x.(map[string]any)
					if row == nil {
						continue
					}
					row["tie"] = nil
					if mint, _ := row["mint"].(string); team != nil && mint != "" {
						if t := tieOf(r.Context(), pool, team.ID, mint); t != nil {
							row["tie"] = t
						} else if line := broke[mint]; line != "" {
							// no trade is named: a broken condition leads to no proposal yet
							row["tie"] = &Tie{Kind: "condition", Line: line}
						}
					}
				}
			}
			writeAnswer(w, http.StatusOK, out)
		})
	})
}

// vaultsToRead is every vault of a Squads opened by its multisig (vault 0,
// any vault a proposal used and any other vault holding money), so its coins
// add up to the Overview's total; a vault opened by its own address is that
// vault alone. When Solana cannot list the vaults, the first vault.
func vaultsToRead(ctx context.Context, a, vault string, team *store.Team) []string {
	if a == vault || (team != nil && team.Multisig != a) {
		return []string{vault}
	}
	pk, err := wallet.ParsePublicKey(a)
	if err != nil {
		return []string{vault}
	}
	idxs, err := vaultsOf(ctx, teamReader(), &teamread.Team{Address: pk})
	if err != nil || len(idxs) == 0 {
		if err != nil {
			log.Printf("squads: vaults of %s: %s", notes.ShortAddress(a), clients.RedactText(err.Error()))
		}
		return []string{vault}
	}
	out := make([]string, 0, len(idxs))
	for _, i := range idxs {
		if v, _, err := squads.VaultAddress(pk, i); err == nil {
			out = append(out, v.String())
		}
	}
	if len(out) == 0 {
		return []string{vault}
	}
	return out
}

var (
	teamReaderOnce sync.Once
	teamReaderOne  *teamread.Reader
)

// teamReader is the one Squads reader of this process, so its short-lived
// answers (a team's vaults and proposals) are shared by every page.
func teamReader() *teamread.Reader {
	teamReaderOnce.Do(func() {
		teamReaderOne = &teamread.Reader{RPC: func() vault.Caller { return solanaRPC() }}
	})
	return teamReaderOne
}

func writeAnswer(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// treasuriesOf is the coin's place in each Squads treasury a wallet is a
// member of, from the treasury's last stored read (no provider is asked).
func treasuriesOf(srv *api.Server, st *store.Store, pool *pgxpool.Pool) func(ctx context.Context, wallet, mint string) []desk.Treasury {
	return func(ctx context.Context, w, mint string) []desk.Treasury {
		teams, err := st.TeamsForWallet(ctx, w)
		if err != nil {
			return nil
		}
		out := []desk.Treasury{}
		for _, t := range teams {
			tr, err := st.TreasuryOf(ctx, t.ID)
			if err != nil || tr.Vault == "" {
				continue
			}
			_, at, hs, _, err := notes.DB{Pool: pool}.Holdings(ctx, notes.WalletHash(tr.Vault))
			if err != nil {
				continue
			}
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
			if mine == nil {
				continue
			}
			x := desk.Treasury{TeamID: t.ID, TeamName: t.Name, SquadsAddress: t.Multisig, Amount: mine.Amount, ValueUSD: mine.ValueUSD, ReadAt: at}
			if mine.ValueUSD != nil && total > 0 {
				sh := *mine.ValueUSD / total
				x.Share = &sh
			}
			// the same line the treasury's own page gives the coin
			if tie := tieOf(ctx, pool, t.ID, mint); tie != nil {
				x.Line = tie.Line
			} else if tie := tooBigOn(ctx, pool, t.ID, x.Share); tie != nil {
				x.Line = tie.Line
			} else if line := brokenOn(ctx, srv, []string{mint})[mint]; line != "" {
				x.Line = line
			} else if rulesChecked(ctx, pool, t.ID) {
				x.Line = "No rule of your team is broken on it."
			}
			out = append(out, x)
		}
		return out
	}
}

// brokenOn asks the coin research which of the mints have a broken
// condition (GET /api/coin/broken, served in this process) and returns
// each one's sentence, the most serious first kept. Empty when the read is
// not served or fails: the rows then carry no such tie.
func brokenOn(ctx context.Context, srv *api.Server, mints []string) map[string]string {
	out := map[string]string{}
	if srv.Desk == nil || len(mints) == 0 {
		return out
	}
	if len(mints) > 40 {
		mints = mints[:40]
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/api/coin/broken?mints="+url.QueryEscape(strings.Join(mints, ",")), nil)
	if err != nil {
		return out
	}
	rec := httptest.NewRecorder()
	srv.Desk.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		return out
	}
	var got struct {
		Broken []struct {
			Mint string `json:"mint"`
			Line string `json:"line"`
		} `json:"broken"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		return out
	}
	for _, b := range got.Broken {
		if _, seen := out[b.Mint]; !seen && b.Line != "" {
			out[b.Mint] = b.Line
		}
	}
	return out
}
