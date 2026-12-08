// Package teamread reads one Squads team from Solana for its pages: the
// multisig's members and settings, the proposals still on Solana with who
// made and who signed them, the team's own Squads transactions (who signed
// what, and when) and a vault's transactions (what came in and went out).
// It only reads: nothing here builds or sends a transaction.
//
// Layouts are the Squads v4 program's (programs/squads_multisig_program,
// state/*.rs), as internal/squads decodes them. Reads go a few at a time
// (the RPC refuses bursts), a refused read is tried again, and what does not
// change is kept: a transaction once read is never read again.
package teamread

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

// ErrNotSquads: the address holds no Squads multisig.
var ErrNotSquads = errors.New("not a Squads multisig")

// WSOL is the mint a vault's own SOL is listed under.
const WSOL = "So11111111111111111111111111111111111111112"

// Instruction names this package recognises (Anchor's global namespace).
var ixNames = func() map[[8]byte]string {
	out := map[[8]byte]string{}
	for _, n := range []string{"multisig_create", "multisig_create_v2", "multisig_add_member", "multisig_remove_member",
		"multisig_change_threshold", "multisig_set_time_lock", "multisig_set_config_authority", "multisig_set_rent_collector",
		"multisig_add_spending_limit", "multisig_remove_spending_limit",
		"config_transaction_create", "config_transaction_execute", "vault_transaction_create", "vault_transaction_execute",
		"transaction_buffer_create", "transaction_buffer_extend", "vault_transaction_create_from_buffer",
		"batch_create", "batch_add_transaction", "batch_execute_transaction",
		"proposal_create", "proposal_activate", "proposal_approve", "proposal_reject", "proposal_cancel", "proposal_cancel_v2",
		"spending_limit_use", "config_transaction_accounts_close", "vault_transaction_accounts_close",
		"vault_batch_transaction_account_close", "batch_accounts_close"} {
		h := anchor("global", n)
		out[h] = n
	}
	return out
}()

func anchor(ns, name string) [8]byte {
	return squadsDisc(ns + ":" + name)
}

// squadsDisc is the first 8 bytes of sha256(preimage), Anchor's
// discriminator.
func squadsDisc(preimage string) [8]byte {
	h := sha256.Sum256([]byte(preimage))
	var d [8]byte
	copy(d[:], h[:8])
	return d
}

// Account discriminators read here besides internal/squads'.
var (
	configTxDisc = squadsDisc("account:ConfigTransaction")
	batchDisc    = squadsDisc("account:Batch")
)

// Reader reads teams from Solana. The zero value is not usable: set RPC.
type Reader struct {
	// RPC returns the Solana client, made at each use.
	RPC func() vault.Caller
	Now func() time.Time
	// AtOnce bounds the reads in flight (default 2).
	AtOnce int
	// Tries is how many times a refused read is asked (default 3).
	Tries int

	once  sync.Once
	gate  chan struct{}
	mu    sync.Mutex
	txs   map[string]*Tx // by signature: a transaction never changes
	order []string
	memo  map[string]memoEntry
	// reading are the history reads under way in the background
	reading map[string]bool
}

type memoEntry struct {
	at  time.Time
	val any
}

// MaxKeptTransactions bounds the transactions kept in memory.
const MaxKeptTransactions = 20000

func (r *Reader) init() {
	r.once.Do(func() {
		n := r.AtOnce
		if n <= 0 {
			n = 2
		}
		r.gate = make(chan struct{}, n)
		r.txs = map[string]*Tx{}
		r.memo = map[string]memoEntry{}
	})
}

func (r *Reader) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

// remember returns what was kept under key within ttl, else runs read and
// keeps its answer (errors are not kept).
func remember[T any](r *Reader, key string, ttl time.Duration, read func() (T, error)) (T, error) {
	r.init()
	r.mu.Lock()
	if e, ok := r.memo[key]; ok && r.now().Sub(e.at) < ttl {
		r.mu.Unlock()
		return e.val.(T), nil
	}
	r.mu.Unlock()
	v, err := read()
	if err != nil {
		return v, err
	}
	r.mu.Lock()
	if len(r.memo) > 2000 {
		for k, e := range r.memo {
			if r.now().Sub(e.at) > time.Hour {
				delete(r.memo, k)
			}
		}
	}
	r.memo[key] = memoEntry{at: r.now(), val: v}
	r.mu.Unlock()
	return v, nil
}

// call makes one read, a few at a time, asking again when it is refused.
func (r *Reader) call(ctx context.Context, method string, params any, out any) error {
	r.init()
	tries := r.Tries
	if tries <= 0 {
		tries = 3
	}
	var err error
	for i := range tries {
		select {
		case r.gate <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		err = r.RPC().Call(ctx, method, params, out)
		<-r.gate
		if err == nil || !refused(err) || i == tries-1 {
			return err
		}
		select {
		case <-time.After(time.Duration(400*(i+1)*(i+1)) * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

// refused is an RPC's "too many requests" or a passing failure.
func refused(err error) bool {
	s := strings.ToLower(err.Error())
	for _, w := range []string{"429", "too many", "rate limit", "timeout", "502", "503", "504", "connection reset", "eof"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// ---- the multisig ----

// Team is a multisig as read.
type Team struct {
	Address  wallet.PublicKey
	Multisig *squads.Multisig
	ReadAt   time.Time
}

// Team reads the multisig at addr; ErrNotSquads when there is none.
func (r *Reader) Team(ctx context.Context, addr wallet.PublicKey) (*Team, error) {
	return remember(r, "team:"+addr.String(), 30*time.Second, func() (*Team, error) {
		var got struct {
			Value *struct {
				Data  []string `json:"data"`
				Owner string   `json:"owner"`
			} `json:"value"`
		}
		if err := r.call(ctx, "getAccountInfo", []any{addr.String(), map[string]any{"encoding": "base64", "commitment": wallet.Confirmed}}, &got); err != nil {
			return nil, fmt.Errorf("getAccountInfo: %w", err)
		}
		if got.Value == nil || got.Value.Owner != squads.ProgramID.String() || len(got.Value.Data) == 0 {
			return nil, ErrNotSquads
		}
		b, err := base64.StdEncoding.DecodeString(got.Value.Data[0])
		if err != nil {
			return nil, ErrNotSquads
		}
		m, err := squads.DecodeMultisig(b)
		if err != nil {
			return nil, ErrNotSquads
		}
		return &Team{Address: addr, Multisig: m, ReadAt: r.now()}, nil
	})
}

// Vaults are the vaults of a multisig worth looking at: vault 0, any vault
// a proposal still on Solana uses, and vaults 1 to 7 that hold SOL.
func (r *Reader) Vaults(ctx context.Context, ms wallet.PublicKey, used []uint8) ([]uint8, error) {
	return remember(r, "vaults:"+ms.String(), 5*time.Minute, func() ([]uint8, error) {
		seen := map[uint8]bool{0: true}
		for _, u := range used {
			seen[u] = true
		}
		var keys []string
		for i := uint8(1); i < 8; i++ {
			v, _, err := squads.VaultAddress(ms, i)
			if err != nil {
				return nil, err
			}
			keys = append(keys, v.String())
		}
		var got struct {
			Value []*struct {
				Lamports uint64 `json:"lamports"`
			} `json:"value"`
		}
		if err := r.call(ctx, "getMultipleAccounts", []any{keys, map[string]any{"encoding": "base64", "commitment": wallet.Confirmed,
			"dataSlice": map[string]any{"offset": 0, "length": 0}}}, &got); err == nil {
			for i, v := range got.Value {
				if v != nil && v.Lamports > 0 {
					seen[uint8(i+1)] = true
				}
			}
		}
		out := make([]uint8, 0, len(seen))
		for i := range seen {
			out = append(out, i)
		}
		sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
		return out, nil
	})
}

// ---- proposals ----

// Proposal is one proposal still on Solana, with its transaction's creator
// when that account is still open.
type Proposal struct {
	Index       uint64
	Address     string
	Transaction string
	Kind        string // vault, config, batch or "" (its transaction is closed)
	Status      squads.ProposalStatus
	StatusAt    time.Time // zero when Solana does not say
	Creator     string    // "" when its transaction is closed
	VaultIndex  *uint8
	Approved    []string
	Rejected    []string
	Cancelled   []string
}

type programAccount struct {
	Pubkey  string `json:"pubkey"`
	Account struct {
		Data []string `json:"data"`
	} `json:"account"`
}

func (r *Reader) accountsOf(ctx context.Context, disc [8]byte, ms wallet.PublicKey, slice *[2]int) ([]programAccount, error) {
	cfg := map[string]any{"encoding": "base64", "commitment": wallet.Confirmed, "filters": []any{
		map[string]any{"memcmp": map[string]any{"offset": 0, "bytes": wallet.Base58Encode(disc[:])}},
		map[string]any{"memcmp": map[string]any{"offset": 8, "bytes": ms.String()}},
	}}
	if slice != nil {
		cfg["dataSlice"] = map[string]any{"offset": slice[0], "length": slice[1]}
	}
	var out []programAccount
	if err := r.call(ctx, "getProgramAccounts", []any{squads.ProgramID.String(), cfg}, &out); err != nil {
		return nil, fmt.Errorf("getProgramAccounts: %w", err)
	}
	return out, nil
}

func dataOf(a programAccount) []byte {
	if len(a.Account.Data) == 0 {
		return nil
	}
	b, _ := base64.StdEncoding.DecodeString(a.Account.Data[0])
	return b
}

// Proposals lists the multisig's proposals still on Solana, newest first.
func (r *Reader) Proposals(ctx context.Context, ms wallet.PublicKey) ([]Proposal, error) {
	return remember(r, "proposals:"+ms.String(), time.Minute, func() ([]Proposal, error) {
		var (
			props, vtx, ctx2, btx  []programAccount
			errP, errV, errC, errB error
			wg                     sync.WaitGroup
		)
		head := [2]int{0, 82}
		wg.Add(4)
		go func() { defer wg.Done(); props, errP = r.accountsOf(ctx, squads.ProposalDiscriminator, ms, nil) }()
		go func() {
			defer wg.Done()
			vtx, errV = r.accountsOf(ctx, squads.VaultTransactionDiscriminator, ms, &head)
		}()
		go func() { defer wg.Done(); ctx2, errC = r.accountsOf(ctx, configTxDisc, ms, &head) }()
		go func() { defer wg.Done(); btx, errB = r.accountsOf(ctx, batchDisc, ms, &head) }()
		wg.Wait()
		if errP != nil {
			return nil, errP
		}
		type txHead struct {
			addr, kind, creator string
			vault               *uint8
		}
		heads := map[uint64]txHead{}
		add := func(list []programAccount, kind string, hasVault bool) {
			for _, a := range list {
				b := dataOf(a)
				if len(b) < 80 {
					continue
				}
				idx := binary.LittleEndian.Uint64(b[72:80])
				h := txHead{addr: a.Pubkey, kind: kind, creator: wallet.PublicKey(b[40:72]).String()}
				if hasVault && len(b) >= 82 {
					v := b[81]
					h.vault = &v
				}
				heads[idx] = h
			}
		}
		if errV == nil {
			add(vtx, "vault", true)
		}
		if errC == nil {
			add(ctx2, "config", false)
		}
		if errB == nil {
			add(btx, "batch", true)
		}
		out := make([]Proposal, 0, len(props))
		for _, a := range props {
			p, err := squads.DecodeProposal(dataOf(a))
			if err != nil || p.Multisig != ms {
				continue
			}
			x := Proposal{Index: p.TransactionIndex, Address: a.Pubkey, Status: p.Status,
				Approved: keysOf(p.Approved), Rejected: keysOf(p.Rejected), Cancelled: keysOf(p.Cancelled)}
			if p.StatusTimestamp > 0 {
				x.StatusAt = time.Unix(p.StatusTimestamp, 0).UTC()
			}
			if h, ok := heads[p.TransactionIndex]; ok {
				x.Transaction, x.Kind, x.Creator, x.VaultIndex = h.addr, h.kind, h.creator, h.vault
			} else if t, _, err := squads.TransactionAddress(ms, p.TransactionIndex); err == nil {
				x.Transaction = t.String()
			}
			out = append(out, x)
		}
		sort.Slice(out, func(a, b int) bool { return out[a].Index > out[b].Index })
		return out, nil
	})
}

func keysOf(ks []wallet.PublicKey) []string {
	out := make([]string, 0, len(ks))
	for _, k := range ks {
		out = append(out, k.String())
	}
	return out
}

// ---- transactions ----

// Tx is the part of a transaction this package reads.
type Tx struct {
	Signature string
	At        time.Time
	Failed    bool
	Keys      []string // every account, in index order
	Signers   int      // the first Signers keys signed it
	Steps     []Step   // its Squads instructions, outer and inner
	raw       *txJSON
}

// Step is one Squads instruction in a transaction.
type Step struct {
	Name     string   // the instruction, e.g. proposal_approve ("" when not known)
	Accounts []string // its accounts, in order
	Signed   []string // its accounts that signed the transaction
}

type txIx struct {
	ProgramIDIndex int    `json:"programIdIndex"`
	Accounts       []int  `json:"accounts"`
	Data           string `json:"data"`
}

type tokenBal struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	UITokenAmount struct {
		Amount   string `json:"amount"`
		Decimals int    `json:"decimals"`
	} `json:"uiTokenAmount"`
}

type txJSON struct {
	Slot      uint64 `json:"slot"`
	BlockTime *int64 `json:"blockTime"`
	Meta      *struct {
		Err               json.RawMessage `json:"err"`
		PreBalances       []uint64        `json:"preBalances"`
		PostBalances      []uint64        `json:"postBalances"`
		PreTokenBalances  []tokenBal      `json:"preTokenBalances"`
		PostTokenBalances []tokenBal      `json:"postTokenBalances"`
		LoadedAddresses   struct {
			Writable []string `json:"writable"`
			Readonly []string `json:"readonly"`
		} `json:"loadedAddresses"`
		InnerInstructions []struct {
			Instructions []txIx `json:"instructions"`
		} `json:"innerInstructions"`
	} `json:"meta"`
	Transaction struct {
		Message struct {
			Header struct {
				NumRequiredSignatures int `json:"numRequiredSignatures"`
			} `json:"header"`
			AccountKeys  []string `json:"accountKeys"`
			Instructions []txIx   `json:"instructions"`
		} `json:"message"`
	} `json:"transaction"`
}

func decodeTx(sig string, t *txJSON) *Tx {
	x := &Tx{Signature: sig, Signers: t.Transaction.Message.Header.NumRequiredSignatures, raw: t}
	if t.BlockTime != nil {
		x.At = time.Unix(*t.BlockTime, 0).UTC()
	}
	x.Keys = append([]string{}, t.Transaction.Message.AccountKeys...)
	ixs := append([]txIx{}, t.Transaction.Message.Instructions...)
	if t.Meta != nil {
		x.Failed = len(t.Meta.Err) > 0 && string(t.Meta.Err) != "null"
		x.Keys = append(x.Keys, t.Meta.LoadedAddresses.Writable...)
		x.Keys = append(x.Keys, t.Meta.LoadedAddresses.Readonly...)
		for _, in := range t.Meta.InnerInstructions {
			ixs = append(ixs, in.Instructions...)
		}
	}
	sq := squads.ProgramID.String()
	for _, ix := range ixs {
		if ix.ProgramIDIndex < 0 || ix.ProgramIDIndex >= len(x.Keys) || x.Keys[ix.ProgramIDIndex] != sq {
			continue
		}
		st := Step{}
		if b, err := wallet.Base58Decode(ix.Data); err == nil && len(b) >= 8 {
			var d [8]byte
			copy(d[:], b[:8])
			st.Name = ixNames[d]
		}
		for _, a := range ix.Accounts {
			if a < 0 || a >= len(x.Keys) {
				continue
			}
			st.Accounts = append(st.Accounts, x.Keys[a])
			if a < x.Signers {
				st.Signed = append(st.Signed, x.Keys[a])
			}
		}
		x.Steps = append(x.Steps, st)
	}
	return x
}

// Transaction reads one transaction (kept once read); nil when Solana no
// longer has it.
func (r *Reader) Transaction(ctx context.Context, sig string) (*Tx, error) {
	r.init()
	r.mu.Lock()
	if t, ok := r.txs[sig]; ok {
		r.mu.Unlock()
		return t, nil
	}
	r.mu.Unlock()
	var raw json.RawMessage
	if err := r.call(ctx, "getTransaction", []any{sig, map[string]any{"encoding": "json", "maxSupportedTransactionVersion": 0,
		"commitment": wallet.Confirmed}}, &raw); err != nil {
		return nil, fmt.Errorf("getTransaction: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var t txJSON
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("getTransaction: %w", err)
	}
	x := decodeTx(sig, &t)
	r.mu.Lock()
	if _, ok := r.txs[sig]; !ok {
		r.txs[sig] = x
		r.order = append(r.order, sig)
		if len(r.order) > MaxKeptTransactions {
			drop := r.order[:len(r.order)-MaxKeptTransactions]
			for _, s := range drop {
				delete(r.txs, s)
			}
			r.order = append([]string{}, r.order[len(drop):]...)
		}
	}
	r.mu.Unlock()
	return x, nil
}

// Sig is one getSignaturesForAddress entry.
type Sig struct {
	Signature string          `json:"signature"`
	Err       json.RawMessage `json:"err"`
	BlockTime *int64          `json:"blockTime"`
}

func (s Sig) at() time.Time {
	if s.BlockTime == nil {
		return time.Time{}
	}
	return time.Unix(*s.BlockTime, 0).UTC()
}

func (s Sig) failed() bool { return len(s.Err) > 0 && string(s.Err) != "null" }

func (r *Reader) signatures(ctx context.Context, addr string, limit int, before string) ([]Sig, error) {
	opts := map[string]any{"limit": limit, "commitment": wallet.Confirmed}
	if before != "" {
		opts["before"] = before
	}
	var out []Sig
	if err := r.call(ctx, "getSignaturesForAddress", []any{addr, opts}, &out); err != nil {
		return nil, fmt.Errorf("getSignaturesForAddress: %w", err)
	}
	return out, nil
}

// readAll reads the transactions of sigs (kept ones are not asked again),
// in the order given; one Solana no longer has, or could not read, is left
// out and counted in missed.
func (r *Reader) readAll(ctx context.Context, sigs []Sig) (out []*Tx, missed int) {
	txs := make([]*Tx, len(sigs))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, s := range sigs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t, err := r.Transaction(ctx, s.Signature)
			if err != nil || t == nil {
				mu.Lock()
				missed++
				mu.Unlock()
				return
			}
			txs[i] = t
		}()
	}
	wg.Wait()
	for _, t := range txs {
		if t != nil {
			out = append(out, t)
		}
	}
	return out, missed
}

// History is the team's own Squads transactions since a time, newest first.
type History struct {
	Txs      []*Tx
	Since    time.Time
	Complete bool // every transaction back to Since was read
	ReadAt   time.Time
}

// MaxHistory bounds the team's transactions read for one History.
const MaxHistory = 150

// History reads the multisig's own transactions (every Squads instruction
// names the multisig) back to since, at most MaxHistory.
// HistoryFor is how long a team's history read is kept: when each member
// last signed changes slowly, and the read is the slowest a team page makes.
const HistoryFor = 30 * time.Minute

func historyKey(ms wallet.PublicKey, since time.Time) string {
	return fmt.Sprintf("history:%s:%d", ms, since.Unix()/86400)
}

// HistoryKnown is the team's history if it was read in the last
// HistoryFor, without asking Solana.
func (r *Reader) HistoryKnown(ms wallet.PublicKey, since time.Time) (*History, bool) {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.memo[historyKey(ms, since)]; ok && r.now().Sub(e.at) < HistoryFor {
		h, ok := e.val.(*History)
		return h, ok
	}
	return nil, false
}

// HistoryLater reads the team's history in the background, once at a time
// per team, so a page can answer at once and show it on its next read.
func (r *Reader) HistoryLater(ms wallet.PublicKey, since time.Time) {
	key := historyKey(ms, since)
	r.init()
	r.mu.Lock()
	if r.reading == nil {
		r.reading = map[string]bool{}
	}
	if r.reading[key] {
		r.mu.Unlock()
		return
	}
	r.reading[key] = true
	r.mu.Unlock()
	go func() {
		defer func() {
			r.mu.Lock()
			delete(r.reading, key)
			r.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		// on a lane of its own, one read at a time, so the pages' own reads
		// never wait behind it; the answer is kept for every page
		slow := &Reader{RPC: r.RPC, Now: r.Now, AtOnce: 1, Tries: r.Tries}
		h, err := slow.History(ctx, ms, since)
		if err != nil {
			return
		}
		r.mu.Lock()
		r.memo[key] = memoEntry{at: r.now(), val: h}
		r.mu.Unlock()
	}()
}

func (r *Reader) History(ctx context.Context, ms wallet.PublicKey, since time.Time) (*History, error) {
	key := historyKey(ms, since)
	return remember(r, key, HistoryFor, func() (*History, error) {
		h := &History{Since: since, Complete: true, ReadAt: r.now()}
		var keep []Sig
		before := ""
		for len(keep) < MaxHistory {
			sigs, err := r.signatures(ctx, ms.String(), 1000, before)
			if err != nil {
				if before == "" {
					return nil, err
				}
				h.Complete = false
				break
			}
			done := len(sigs) < 1000
			for _, s := range sigs {
				before = s.Signature
				if at := s.at(); !at.IsZero() && at.Before(since) {
					done = true
					break
				}
				if s.failed() {
					continue
				}
				if len(keep) == MaxHistory {
					h.Complete = false
					done = true
					break
				}
				keep = append(keep, s)
			}
			if done {
				break
			}
		}
		txs, missed := r.readAll(ctx, keep)
		if missed > 0 {
			h.Complete = false
		}
		h.Txs = txs
		return h, nil
	})
}

// LastSigned is when each key last signed a Squads instruction of the team,
// from its history.
func (h *History) LastSigned() map[string]time.Time {
	out := map[string]time.Time{}
	for _, t := range h.Txs {
		for _, s := range t.Steps {
			for _, k := range s.Signed {
				if t.At.After(out[k]) {
					out[k] = t.At
				}
			}
		}
	}
	return out
}

// Who is who proposed and who approved one proposal, from the team's
// history (used when the proposal's own accounts are closed).
type Who struct {
	ProposedBy string
	Approved   []string
}

// Whos is, by transaction index, who proposed and approved, read from the
// history's instructions: a transaction's create names its creator, a
// proposal's approve its member.
func (h *History) Whos(ms wallet.PublicKey, indexOf func(account string) (uint64, bool)) map[uint64]*Who {
	out := map[uint64]*Who{}
	get := func(i uint64) *Who {
		if out[i] == nil {
			out[i] = &Who{}
		}
		return out[i]
	}
	// oldest first, so the first approve is listed first
	for i := len(h.Txs) - 1; i >= 0; i-- {
		t := h.Txs[i]
		if t.Failed {
			continue
		}
		for _, s := range t.Steps {
			switch s.Name {
			case "vault_transaction_create", "config_transaction_create", "batch_create", "vault_transaction_create_from_buffer":
				// accounts: multisig, transaction, creator, ...
				if len(s.Accounts) > 2 {
					if idx, ok := indexOf(s.Accounts[1]); ok && get(idx).ProposedBy == "" {
						get(idx).ProposedBy = s.Accounts[2]
					}
				}
			case "proposal_approve":
				// accounts: multisig, member, proposal
				if len(s.Accounts) > 2 {
					if idx, ok := indexOf(s.Accounts[2]); ok {
						w := get(idx)
						if !contains(w.Approved, s.Accounts[1]) {
							w.Approved = append(w.Approved, s.Accounts[1])
						}
					}
				}
			}
		}
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Indexer maps a team's transaction and proposal addresses to their index,
// for indexes 1 to the multisig's newest.
func Indexer(ms wallet.PublicKey, newest uint64) func(string) (uint64, bool) {
	if newest > 5000 {
		newest = 5000
	}
	m := map[string]uint64{}
	for i := uint64(1); i <= newest; i++ {
		if t, _, err := squads.TransactionAddress(ms, i); err == nil {
			m[t.String()] = i
		}
		if p, _, err := squads.ProposalAddress(ms, i); err == nil {
			m[p.String()] = i
		}
	}
	var mu sync.Mutex
	return func(a string) (uint64, bool) {
		mu.Lock()
		defer mu.Unlock()
		i, ok := m[a]
		return i, ok
	}
}

// ---- a vault's transactions ----

// Move is one coin's change in a vault, in whole coins (out is negative).
type Move struct {
	Mint   string
	Amount float64
}

// VaultTx is one transaction of a vault.
type VaultTx struct {
	Signature string
	At        time.Time
	Failed    bool
	Moves     []Move
	// Executed is the transaction's address of the Squads proposal it
	// carried out ("" when it was not carried out through Squads), and
	// Executor the member who carried it out.
	Executed string
	Executor string
}

// VaultPage is up to n of a vault's transactions before a signature, back
// to since.
type VaultPage struct {
	Items      []VaultTx
	Next       string     // the next page's "before"; "" when since is reached
	ReadBackTo *time.Time // the oldest transaction on this page
	Complete   bool
	Missed     int
	ReadAt     time.Time
}

// Vault reads a page of a vault's transactions.
func (r *Reader) Vault(ctx context.Context, vaultAddr, before string, since time.Time, n int) (*VaultPage, error) {
	key := fmt.Sprintf("vault:%s:%s:%d:%d", vaultAddr, before, since.Unix()/86400, n)
	return remember(r, key, 2*time.Minute, func() (*VaultPage, error) {
		p := &VaultPage{ReadAt: r.now()}
		sigs, err := r.signatures(ctx, vaultAddr, n, before)
		if err != nil {
			return nil, err
		}
		var keep []Sig
		reached := len(sigs) < n
		for _, s := range sigs {
			if at := s.at(); !at.IsZero() && at.Before(since) {
				reached = true
				break
			}
			keep = append(keep, s)
		}
		if !reached && len(keep) > 0 {
			p.Next = keep[len(keep)-1].Signature
		}
		p.Complete = reached
		txs, missed := r.readAll(ctx, keep)
		p.Missed = missed
		for _, t := range txs {
			v := VaultTx{Signature: t.Signature, At: t.At, Failed: t.Failed, Moves: movesOf(t, vaultAddr)}
			for _, s := range t.Steps {
				// accounts: multisig, proposal, transaction, member, ...
				if s.Name == "vault_transaction_execute" && len(s.Accounts) > 3 {
					v.Executed, v.Executor = s.Accounts[2], s.Accounts[3]
				}
				// accounts: multisig, member, proposal, batch, ...
				if s.Name == "batch_execute_transaction" && len(s.Accounts) > 3 {
					v.Executed, v.Executor = s.Accounts[3], s.Accounts[1]
				}
			}
			p.Items = append(p.Items, v)
		}
		if len(p.Items) > 0 {
			at := p.Items[len(p.Items)-1].At
			p.ReadBackTo = &at
		}
		return p, nil
	})
}

// movesOf is how the transaction changed what owner holds: its SOL and each
// token it owns an account of.
func movesOf(t *Tx, owner string) []Move {
	j := t.raw
	if j == nil || j.Meta == nil || t.Failed {
		return nil
	}
	var out []Move
	for i, k := range t.Keys {
		if k != owner || i >= len(j.Meta.PreBalances) || i >= len(j.Meta.PostBalances) {
			continue
		}
		d := float64(int64(j.Meta.PostBalances[i])-int64(j.Meta.PreBalances[i])) / 1e9
		if d != 0 {
			out = append(out, Move{Mint: WSOL, Amount: d})
		}
	}
	sum := map[string]float64{}
	add := func(bs []tokenBal, sign float64) {
		for _, b := range bs {
			if b.Owner != owner {
				continue
			}
			var raw float64
			if _, err := fmt.Sscan(b.UITokenAmount.Amount, &raw); err != nil {
				continue
			}
			sum[b.Mint] += sign * raw / math.Pow10(b.UITokenAmount.Decimals)
		}
	}
	add(j.Meta.PreTokenBalances, -1)
	add(j.Meta.PostTokenBalances, 1)
	mints := make([]string, 0, len(sum))
	for m := range sum {
		mints = append(mints, m)
	}
	sort.Strings(mints)
	for _, m := range mints {
		if sum[m] == 0 {
			continue
		}
		if m == WSOL {
			// wrapped SOL counts with the vault's own SOL
			found := false
			for i := range out {
				if out[i].Mint == WSOL {
					out[i].Amount += sum[m]
					found = true
				}
			}
			if !found {
				out = append(out, Move{Mint: WSOL, Amount: sum[m]})
			}
			continue
		}
		out = append(out, Move{Mint: m, Amount: sum[m]})
	}
	// a little SOL spent on opening a token account, beside a coin that
	// moved, is not a move of its own
	if len(out) > 1 {
		kept := out[:0]
		for _, m := range out {
			if m.Mint == WSOL && math.Abs(m.Amount) < 0.003 {
				continue
			}
			kept = append(kept, m)
		}
		out = kept
	}
	return out
}

// Kind is in, out, swap or other for a vault transaction's moves.
func Kind(ms []Move) string {
	in, out := 0, 0
	for _, m := range ms {
		if m.Amount > 0 {
			in++
		} else if m.Amount < 0 {
			out++
		}
	}
	switch {
	case in > 0 && out > 0:
		return "swap"
	case in > 0:
		return "in"
	case out > 0:
		return "out"
	}
	return "other"
}

// VaultAddressFor is a multisig's vault address by its index.
func VaultAddressFor(ms wallet.PublicKey, i uint8) (string, uint8, error) {
	v, b, err := squads.VaultAddress(ms, i)
	return v.String(), b, err
}
