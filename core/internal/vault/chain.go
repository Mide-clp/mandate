package vault

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/squads"
)

// Treasury statuses (ARCHITECTURE section 3, table treasury).
const (
	StatusOK       = "ok"
	StatusNotFound = "not_found"
)

var now = time.Now

// Member is one multisig member as the API shows it.
type Member struct {
	Address     string   `json:"address"`
	Permissions []string `json:"permissions"` // "initiate", "vote", "execute"
	Mask        uint8    `json:"mask"`
}

// Treasury is the multisig as read from the chain.
type Treasury struct {
	Multisig              string    `json:"multisig"`
	VaultIndex            uint8     `json:"vault_index"`
	Vault                 string    `json:"vault"`
	Threshold             int       `json:"threshold"`
	Signers               int       `json:"signers"` // members with vote
	TimeLock              uint32    `json:"time_lock"`
	TransactionIndex      uint64    `json:"transaction_index"`
	StaleTransactionIndex uint64    `json:"stale_transaction_index"`
	ConfigAuthority       *string   `json:"config_authority"` // nil for an autonomous multisig
	Members               []Member  `json:"members"`
	Status                string    `json:"status"`
	Warning               *string   `json:"warning"` // a note, never a blocking state
	Slot                  uint64    `json:"slot"`
	ReadAt                time.Time `json:"read_at"`
	Raw                   []Raw     `json:"-"`
}

// accountInfo is getAccountInfo's value in base64; nil when the account
// does not exist.
type accountInfo struct {
	Owner    wallet.PublicKey
	Lamports uint64
	Data     []byte
}

func getAccount(ctx context.Context, c Caller, key wallet.PublicKey) (*accountInfo, Raw, error) {
	res, raw, err := call(ctx, c, now, "getAccountInfo", []any{key.String(),
		map[string]any{"encoding": "base64", "commitment": wallet.Confirmed}})
	if err != nil {
		return nil, raw, err
	}
	var v struct {
		Value *struct {
			Owner    string   `json:"owner"`
			Lamports uint64   `json:"lamports"`
			Data     []string `json:"data"`
		} `json:"value"`
	}
	if err := json.Unmarshal(res, &v); err != nil {
		return nil, raw, fmt.Errorf("getAccountInfo %s: %w", key, err)
	}
	if v.Value == nil {
		return nil, raw, nil
	}
	owner, err := wallet.ParsePublicKey(v.Value.Owner)
	if err != nil {
		return nil, raw, err
	}
	if len(v.Value.Data) < 1 {
		return nil, raw, fmt.Errorf("getAccountInfo %s: no data", key)
	}
	data, err := base64.StdEncoding.DecodeString(v.Value.Data[0])
	if err != nil {
		return nil, raw, err
	}
	return &accountInfo{Owner: owner, Lamports: v.Value.Lamports, Data: data}, raw, nil
}

// ReadTreasury reads the multisig and derives the vault. A missing
// account, or one not owned by Squads v4, is not_found with no error.
func ReadTreasury(ctx context.Context, c Caller, multisig wallet.PublicKey, vaultIndex uint8) (*Treasury, error) {
	vault, _, err := squads.VaultAddress(multisig, vaultIndex)
	if err != nil {
		return nil, err
	}
	t := &Treasury{Multisig: multisig.String(), VaultIndex: vaultIndex, Vault: vault.String(), Members: []Member{},
		ReadAt: now().UTC()}
	acc, raw, err := getAccount(ctx, c, multisig)
	t.Raw = append(t.Raw, raw)
	t.Slot = raw.Slot
	if err != nil {
		return nil, err
	}
	if acc == nil || acc.Owner != squads.ProgramID {
		t.Status = StatusNotFound
		w := "No Squads multisig was found at this address."
		if acc != nil {
			w = "The account at this address is not a Squads multisig."
		}
		t.Warning = &w
		return t, nil
	}
	ms, err := squads.DecodeMultisig(acc.Data)
	if err != nil {
		if errors.Is(err, squads.ErrDiscriminator) {
			t.Status = StatusNotFound
			w := "The account at this address belongs to Squads but is not a multisig."
			t.Warning = &w
			return t, nil
		}
		return nil, err
	}
	t.Threshold = int(ms.Threshold)
	t.Signers = ms.Voters()
	t.TimeLock = ms.TimeLock
	t.TransactionIndex = ms.TransactionIndex
	t.StaleTransactionIndex = ms.StaleTransactionIndex
	if !ms.ConfigAuthority.IsZero() {
		s := ms.ConfigAuthority.String()
		t.ConfigAuthority = &s
	}
	for _, m := range ms.Members {
		t.Members = append(t.Members, Member{Address: m.Key.String(), Permissions: squads.PermissionNames(m.Permissions),
			Mask: m.Permissions})
	}
	t.Status = StatusOK
	return t, nil
}

// TokenBalance is one token account the vault owns.
type TokenBalance struct {
	Account  string `json:"account"`
	Mint     string `json:"mint"`
	Program  string `json:"program"` // "token" or "token-2022"
	Amount   uint64 `json:"amount"`  // raw units
	Decimals int    `json:"decimals"`
}

// Balances is the vault's SOL and every token account, with the slot of
// the first read (later reads ask for at least that slot).
type Balances struct {
	Owner    string         `json:"owner"`
	Lamports uint64         `json:"lamports"`
	Tokens   []TokenBalance `json:"tokens"`
	Slot     uint64         `json:"slot"`
	ReadAt   time.Time      `json:"read_at"`
	Raw      []Raw          `json:"-"`
	// Unread counts token accounts the node returned unparsed: they hold
	// something Mandate cannot read as a token balance
	Unread int `json:"unread,omitempty"`
}

// NonZero is the token accounts holding more than zero.
func (b *Balances) NonZero() []TokenBalance {
	var out []TokenBalance
	for _, t := range b.Tokens {
		if t.Amount > 0 {
			out = append(out, t)
		}
	}
	return out
}

func programName(p wallet.PublicKey) string {
	if p == wallet.Token2022Program {
		return "token-2022"
	}
	return "token"
}

// ReadBalances reads the owner's lamports (getBalance) and its SPL Token
// and Token-2022 accounts (getTokenAccountsByOwner, jsonParsed).
func ReadBalances(ctx context.Context, c Caller, owner wallet.PublicKey) (*Balances, error) {
	b := &Balances{Owner: owner.String(), Tokens: []TokenBalance{}, ReadAt: now().UTC()}
	res, raw, err := call(ctx, c, now, "getBalance", []any{owner.String(), map[string]any{"commitment": wallet.Confirmed}})
	b.Raw = append(b.Raw, raw)
	if err != nil {
		return nil, err
	}
	var bal struct {
		Value uint64 `json:"value"`
	}
	if err := json.Unmarshal(res, &bal); err != nil {
		return nil, fmt.Errorf("getBalance: %w", err)
	}
	b.Lamports, b.Slot = bal.Value, raw.Slot
	for _, prog := range []wallet.PublicKey{wallet.TokenProgram, wallet.Token2022Program} {
		opts := map[string]any{"encoding": "jsonParsed", "commitment": wallet.Confirmed}
		if b.Slot > 0 {
			opts["minContextSlot"] = b.Slot
		}
		res, raw, err := call(ctx, c, now, "getTokenAccountsByOwner", []any{owner.String(),
			map[string]any{"programId": prog.String()}, opts})
		b.Raw = append(b.Raw, raw)
		if err != nil {
			return nil, err
		}
		var v struct {
			Value []struct {
				Pubkey  string `json:"pubkey"`
				Account struct {
					Data json.RawMessage `json:"data"`
				} `json:"account"`
			} `json:"value"`
		}
		if err := json.Unmarshal(res, &v); err != nil {
			return nil, fmt.Errorf("getTokenAccountsByOwner: %w", err)
		}
		for _, a := range v.Value {
			// an account the node could not parse comes back as
			// [base64, "base64"]: no token balance Mandate can read
			var data struct {
				Parsed struct {
					Info struct {
						Mint        string `json:"mint"`
						Owner       string `json:"owner"`
						TokenAmount struct {
							Amount   string `json:"amount"`
							Decimals int    `json:"decimals"`
						} `json:"tokenAmount"`
					} `json:"info"`
				} `json:"parsed"`
			}
			if len(a.Account.Data) == 0 || a.Account.Data[0] != '{' || json.Unmarshal(a.Account.Data, &data) != nil || data.Parsed.Info.Mint == "" {
				b.Unread++
				continue
			}
			info := data.Parsed.Info
			if _, err := wallet.ParsePublicKey(a.Pubkey); err != nil {
				return nil, fmt.Errorf("token account %q: %w", a.Pubkey, err)
			}
			if _, err := wallet.ParsePublicKey(info.Mint); err != nil {
				return nil, fmt.Errorf("token mint %q: %w", info.Mint, err)
			}
			amt, err := strconv.ParseUint(info.TokenAmount.Amount, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("token amount %q: %w", info.TokenAmount.Amount, err)
			}
			b.Tokens = append(b.Tokens, TokenBalance{Account: a.Pubkey, Mint: info.Mint, Program: programName(prog),
				Amount: amt, Decimals: info.TokenAmount.Decimals})
		}
	}
	return b, nil
}
