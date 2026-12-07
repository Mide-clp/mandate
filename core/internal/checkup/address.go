// Package checkup is Mandate's public check-up: anyone pastes a Squads or
// plain wallet address, with no sign-in, and gets a report in about a
// minute. For a Squads it grades the signing setup against the Solana
// Operational Security Standard (internal/setup); for any address it reads
// the money (total, both prices, the largest token, the stablecoin share,
// how far selling a quarter of the largest token would move its price) and
// the runway. Every figure names the facts it came from, stored in the
// check-up's own scope (store.Scope.CheckupID), never a team's.
//
// Reads only: nothing is signed or sent. Addresses are personal, so logs
// print the short form (first 4 and last 4).
package checkup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

// Kinds of address.
const (
	KindSquads      = "squads"       // the multisig itself
	KindSquadsVault = "squads_vault" // a vault of a multisig (what the Squads app shows)
	KindWallet      = "wallet"       // anything else: the money part only
)

// ErrAddress is the sentence for a pasted text that is not an address.
var ErrAddress = errors.New("A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.")

// ErrNotChecked is the sentence for a whole address that belongs to Solana
// itself (the all-ones address): nobody's wallet and no Squads.
var ErrNotChecked = errors.New("This address is part of Solana itself, not a wallet or a Squads. There is nothing to check.")

// ParseAddress checks a pasted address: base58, 32 bytes.
func ParseAddress(s string) (wallet.PublicKey, error) {
	s = strings.TrimSpace(s)
	if len(s) < 32 || len(s) > 44 {
		return wallet.PublicKey{}, ErrAddress
	}
	k, err := wallet.ParsePublicKey(s)
	if err != nil {
		return wallet.PublicKey{}, ErrAddress
	}
	if k.IsZero() {
		return wallet.PublicKey{}, ErrNotChecked
	}
	return k, nil
}

// Short is an address as logs and sentences print it: first 4 and last 4.
func Short(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// Found is what an address turned out to be.
type Found struct {
	Kind     string
	Address  string
	Multisig string // Squads only
	// Vault is the address whose balances the check-up reads: vault index
	// 0 of a multisig, the pasted vault, or the wallet itself.
	Vault      string
	VaultIndex uint8
	Treasury   *chainread.Treasury // Squads only
	// TransactionsRead counts the transactions read to find a vault's
	// multisig.
	TransactionsRead int
}

// MaxVaultLookups is how many of an address's transactions are read to find
// the multisig it is a vault of. A vault that receives many small deposits
// has bursts of them in one second; only one of each burst is read.
const MaxVaultLookups = 30

// vaultSigPages is how many pages of 1,000 signatures are looked through.
const vaultSigPages = 3

// vaultReadsAtOnce is how many transactions are read at the same time.
const vaultReadsAtOnce = 5

// ErrVaultRead is said when an address's recent transactions could not be
// read, so its Squads team could not be looked for.
var ErrVaultRead = errors.New("Mandate could not read this address's recent transactions from Solana just now, so it could not look for its Squads team. Try again in a minute.")

// Classify finds what addr is: a Squads v4 multisig (whose vault index 0
// is read), a vault of one, or a plain wallet. A vault is found from an
// open Squads vault transaction that names it, else from its recent
// transactions (one that called the Squads program names a multisig), and
// is confirmed by deriving the multisig's vault 0 to 3 from it.
func Classify(ctx context.Context, c vault.Caller, addr wallet.PublicKey, maxTx int) (*Found, error) {
	live := &chainread.Live{Caller: c}
	f := &Found{Address: addr.String()}
	t, err := live.Treasury(ctx, addr.String(), 0, "")
	if err != nil {
		return nil, err
	}
	if t.Status == vault.StatusOK {
		f.Kind, f.Multisig, f.Vault, f.Treasury = KindSquads, t.Multisig, t.Vault, t
		return f, nil
	}
	ms, idx, ok := openVaultTransaction(ctx, c, addr)
	if !ok {
		var read int
		ms, idx, read, err = findMultisig(ctx, c, addr, maxTx)
		f.TransactionsRead = read
		if err != nil {
			return nil, err
		}
	}
	if !ms.IsZero() {
		t, err := live.Treasury(ctx, ms.String(), idx, "")
		if err != nil {
			return nil, err
		}
		if t.Status == vault.StatusOK && t.Vault == addr.String() {
			f.Kind, f.Multisig, f.Vault, f.VaultIndex, f.Treasury = KindSquadsVault, t.Multisig, t.Vault, idx, t
			return f, nil
		}
	}
	f.Kind, f.Vault = KindWallet, addr.String()
	return f, nil
}

// vaultOf is the multisig whose vault 0 to 3 is addr, if cand is one.
func vaultOf(cand, addr wallet.PublicKey) (uint8, bool) {
	for idx := uint8(0); idx < 4; idx++ {
		if v, _, err := squads.VaultAddress(cand, idx); err == nil && v == addr {
			return idx, true
		}
	}
	return 0, false
}

// vaultTxDisc is the Squads v4 VaultTransaction account discriminator.
var vaultTxDisc = func() []byte {
	h := sha256.Sum256([]byte("account:VaultTransaction"))
	return h[:8]
}()

// openVaultTransaction looks for a Squads vault transaction account still
// open on Solana whose first account is addr (a vault signs first). The
// account (state/vault_transaction.rs) is the discriminator, multisig (8),
// creator (40), index (72), bump, vault_index, vault_bump (80 to 82), the
// ephemeral signer bumps (a vec at 83), then the message: three counts and
// the account keys (a vec). With 0 to 3 ephemeral signers the first key sits
// at 94 to 97. Solana refusing the read is not an error: the transactions
// are read next.
func openVaultTransaction(ctx context.Context, c vault.Caller, addr wallet.PublicKey) (wallet.PublicKey, uint8, bool) {
	type hit struct {
		ms  wallet.PublicKey
		idx uint8
		ok  bool
	}
	out := make(chan hit, 4)
	for off := 94; off <= 97; off++ {
		go func(off int) {
			var accs []struct {
				Account struct {
					Data []string `json:"data"`
				} `json:"account"`
			}
			err := c.Call(ctx, "getProgramAccounts", []any{squads.ProgramID.String(), map[string]any{
				"encoding": "base64", "commitment": wallet.Confirmed, "dataSlice": map[string]any{"offset": 8, "length": 32},
				"filters": []any{
					map[string]any{"memcmp": map[string]any{"offset": 0, "bytes": wallet.Base58Encode(vaultTxDisc)}},
					map[string]any{"memcmp": map[string]any{"offset": off, "bytes": addr.String()}},
				}}}, &accs)
			if err == nil {
				for _, a := range accs {
					if len(a.Account.Data) == 0 {
						continue
					}
					b, err := base64.StdEncoding.DecodeString(a.Account.Data[0])
					if err != nil || len(b) != 32 {
						continue
					}
					cand := wallet.PublicKey(b)
					if idx, ok := vaultOf(cand, addr); ok {
						out <- hit{cand, idx, true}
						return
					}
				}
			}
			out <- hit{}
		}(off)
	}
	var found hit
	for range 4 {
		if h := <-out; h.ok && !found.ok {
			found = h
		}
	}
	return found.ms, found.idx, found.ok
}

// sigInfo is one getSignaturesForAddress entry.
type sigInfo struct {
	Signature string          `json:"signature"`
	Slot      uint64          `json:"slot"`
	Err       json.RawMessage `json:"err"`
	BlockTime *int64          `json:"blockTime"`
}

func (s sigInfo) failed() bool { return len(s.Err) > 0 && string(s.Err) != "null" }

func (s sigInfo) at() time.Time {
	if s.BlockTime == nil {
		return time.Time{}
	}
	return time.Unix(*s.BlockTime, 0).UTC()
}

func signatures(ctx context.Context, c vault.Caller, addr string, limit int, before string) ([]sigInfo, error) {
	opts := map[string]any{"limit": limit, "commitment": wallet.Confirmed}
	if before != "" {
		opts["before"] = before
	}
	var out []sigInfo
	if err := c.Call(ctx, "getSignaturesForAddress", []any{addr, opts}, &out); err != nil {
		return nil, fmt.Errorf("getSignaturesForAddress: %w", err)
	}
	return out, nil
}

// txInstruction is one compiled instruction in a "json" transaction.
type txInstruction struct {
	ProgramIDIndex int   `json:"programIdIndex"`
	Accounts       []int `json:"accounts"`
}

type tokenBalance struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	UITokenAmount struct {
		Amount   string `json:"amount"`
		Decimals int    `json:"decimals"`
	} `json:"uiTokenAmount"`
}

// txResult is the part of getTransaction (encoding "json") the check-up
// reads.
type txResult struct {
	Slot      uint64 `json:"slot"`
	BlockTime *int64 `json:"blockTime"`
	Meta      *struct {
		Err               json.RawMessage `json:"err"`
		Fee               uint64          `json:"fee"`
		PreBalances       []uint64        `json:"preBalances"`
		PostBalances      []uint64        `json:"postBalances"`
		PreTokenBalances  []tokenBalance  `json:"preTokenBalances"`
		PostTokenBalances []tokenBalance  `json:"postTokenBalances"`
		LoadedAddresses   struct {
			Writable []string `json:"writable"`
			Readonly []string `json:"readonly"`
		} `json:"loadedAddresses"`
		InnerInstructions []struct {
			Instructions []txInstruction `json:"instructions"`
		} `json:"innerInstructions"`
	} `json:"meta"`
	Transaction struct {
		Message struct {
			AccountKeys  []string        `json:"accountKeys"`
			Instructions []txInstruction `json:"instructions"`
		} `json:"message"`
	} `json:"transaction"`
}

// keys is every account the transaction names, in index order (static
// keys, then loaded writable, then loaded read-only).
func (t *txResult) keys() []string {
	k := append([]string{}, t.Transaction.Message.AccountKeys...)
	if t.Meta != nil {
		k = append(k, t.Meta.LoadedAddresses.Writable...)
		k = append(k, t.Meta.LoadedAddresses.Readonly...)
	}
	return k
}

// maxTxVersion is the newest transaction version the check-up reads. Solana
// refuses a version 1 transaction to a client that asks for 0 at most, and a
// wallet using one could not be checked at all; versions 0 and 1 give the
// same accountKeys, instructions and meta.
const maxTxVersion = 1

func getTransaction(ctx context.Context, c vault.Caller, sig string) (*txResult, json.RawMessage, error) {
	var raw json.RawMessage
	if err := c.Call(ctx, "getTransaction", []any{sig, map[string]any{"encoding": "json", "maxSupportedTransactionVersion": maxTxVersion,
		"commitment": wallet.Confirmed}}, &raw); err != nil {
		return nil, nil, fmt.Errorf("getTransaction: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, raw, nil
	}
	var t txResult
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, raw, fmt.Errorf("getTransaction: %w", err)
	}
	return &t, raw, nil
}

// findMultisig reads up to maxTx of addr's transactions, newest first and
// one a second (a burst of deposits in one second is read once), for one
// that called the Squads program with an account whose vault (index 0 to 3)
// is addr. It returns the zero key when none is found, and ErrVaultRead
// when Solana handed back none of what was asked.
func findMultisig(ctx context.Context, c vault.Caller, addr wallet.PublicKey, maxTx int) (wallet.PublicKey, uint8, int, error) {
	if maxTx <= 0 {
		maxTx = MaxVaultLookups
	}
	tried := map[string]bool{addr.String(): true}
	read, failed := 0, 0
	before := ""
	var lastAt int64 = -1
	for page := 0; page < vaultSigPages && read < maxTx; page++ {
		sigs, err := signatures(ctx, c, addr.String(), 1000, before)
		if err != nil {
			if read == 0 {
				return wallet.PublicKey{}, 0, 0, fmt.Errorf("%w (%v)", ErrVaultRead, err)
			}
			break
		}
		var pick []string
		for _, s := range sigs {
			before = s.Signature
			if s.failed() {
				continue
			}
			if s.BlockTime != nil {
				if *s.BlockTime == lastAt {
					continue
				}
				lastAt = *s.BlockTime
			}
			if read+len(pick) >= maxTx {
				break
			}
			pick = append(pick, s.Signature)
		}
		for i := 0; i < len(pick); i += vaultReadsAtOnce {
			batch := pick[i:min(i+vaultReadsAtOnce, len(pick))]
			txs := make([]*txResult, len(batch))
			errs := make([]error, len(batch))
			var wg sync.WaitGroup
			for j, sig := range batch {
				wg.Add(1)
				go func() {
					defer wg.Done()
					txs[j], _, errs[j] = getTransaction(ctx, c, sig)
				}()
			}
			wg.Wait()
			for j, t := range txs {
				read++
				if errs[j] != nil {
					failed++
					continue
				}
				if t == nil {
					continue
				}
				if ms, idx, ok := squadsCall(t, addr, tried); ok {
					return ms, idx, read, nil
				}
			}
			if ctx.Err() != nil {
				break
			}
		}
		if len(sigs) < 1000 {
			break
		}
	}
	if read > 0 && failed == read {
		return wallet.PublicKey{}, 0, read, ErrVaultRead
	}
	return wallet.PublicKey{}, 0, read, nil
}

// squadsCall finds, in one transaction, a Squads instruction naming an
// account whose vault is addr.
func squadsCall(t *txResult, addr wallet.PublicKey, tried map[string]bool) (wallet.PublicKey, uint8, bool) {
	keys := t.keys()
	ixs := append([]txInstruction{}, t.Transaction.Message.Instructions...)
	if t.Meta != nil {
		for _, in := range t.Meta.InnerInstructions {
			ixs = append(ixs, in.Instructions...)
		}
	}
	for _, ix := range ixs {
		if ix.ProgramIDIndex < 0 || ix.ProgramIDIndex >= len(keys) || keys[ix.ProgramIDIndex] != squads.ProgramID.String() {
			continue
		}
		for _, a := range ix.Accounts {
			if a < 0 || a >= len(keys) || tried[keys[a]] {
				continue
			}
			tried[keys[a]] = true
			cand, err := wallet.ParsePublicKey(keys[a])
			if err != nil {
				continue
			}
			if idx, ok := vaultOf(cand, addr); ok {
				return cand, idx, true
			}
		}
	}
	return wallet.PublicKey{}, 0, false
}

// spendingLimitDisc is the Squads v4 SpendingLimit account discriminator
// (the first 8 bytes of sha256("account:SpendingLimit")).
var spendingLimitDisc = func() []byte {
	h := sha256.Sum256([]byte("account:SpendingLimit"))
	return h[:8]
}()

// SpendingLimits counts the Squads spending-limit accounts on vault index
// 0 of multisig. The account (state/spending_limit.rs) is the
// discriminator, then multisig (offset 8), create_key (40) and vault_index
// (72). It returns the count and the RPC's answer, kept as the fact's
// source.
func SpendingLimits(ctx context.Context, c vault.Caller, multisig string) (int, []byte, error) {
	var res json.RawMessage
	err := c.Call(ctx, "getProgramAccounts", []any{squads.ProgramID.String(), map[string]any{
		"encoding": "base64", "commitment": wallet.Confirmed, "dataSlice": map[string]any{"offset": 0, "length": 0},
		"filters": []any{
			map[string]any{"memcmp": map[string]any{"offset": 0, "bytes": wallet.Base58Encode(spendingLimitDisc)}},
			map[string]any{"memcmp": map[string]any{"offset": 8, "bytes": multisig}},
			map[string]any{"memcmp": map[string]any{"offset": 72, "bytes": wallet.Base58Encode([]byte{0})}},
		}}}, &res)
	if err != nil {
		return 0, nil, fmt.Errorf("getProgramAccounts: %w", err)
	}
	var accs []struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(res, &accs); err != nil {
		return 0, nil, fmt.Errorf("getProgramAccounts: %w", err)
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "result": res})
	return len(accs), body, nil
}
