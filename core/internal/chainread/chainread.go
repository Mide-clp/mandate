// Package chainread is how the core reads a team's multisig, vault and mints
// from Solana. Live reads go through internal/vault on the RPC (the URL is
// re-read from its key file at each use).
package chainread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/vault"
)

// PublicRPC is used when no RPC URL file is set.
const PublicRPC = "https://api.mainnet-beta.solana.com"

// WSOL is wrapped SOL's mint; a vault's native SOL is listed under it.
const WSOL = "So11111111111111111111111111111111111111112"

// Member is one multisig member.
type Member struct {
	Address     string   `json:"address"`
	Permissions []string `json:"permissions"`
	Mask        uint8    `json:"mask"`
	IsAgent     bool     `json:"is_agent"`
}

// Treasury is the multisig as read.
type Treasury struct {
	Multisig         string    `json:"multisig"`
	Vault            string    `json:"vault"`
	VaultIndex       uint8     `json:"vault_index"`
	Threshold        int       `json:"threshold"`
	Signers          int       `json:"signers"`
	TimeLock         uint32    `json:"time_lock"`
	ConfigAuthority  *string   `json:"config_authority"` // nil: changes need signatures
	Members          []Member  `json:"members"`
	AgentMember      *string   `json:"agent_member"`
	AgentPermissions []string  `json:"agent_permissions"`
	AgentCanAlso     []string  `json:"agent_can_also"`
	Status           string    `json:"status"` // ok, not_found, agent_not_member
	Note             *string   `json:"note"`   // information only, never blocking
	Slot             uint64    `json:"slot"`
	ReadAt           time.Time `json:"read_at"`
	Raw              []Raw     `json:"-"`
}

// Balance is one balance of the vault, in base units.
type Balance struct {
	Mint     string `json:"mint"`
	Raw      uint64 `json:"raw"`
	Decimals int    `json:"decimals"`
	Native   bool   `json:"native"`
}

// Balances is the vault's balances with the slot they were read at.
type Balances struct {
	Owner  string    `json:"owner"`
	Items  []Balance `json:"items"`
	Slot   uint64    `json:"slot"`
	ReadAt time.Time `json:"read_at"`
	Raw    []Raw     `json:"-"`
}

// Mint is a mint's authorities as read.
type Mint struct {
	Address         string   `json:"address"`
	Exists          bool     `json:"exists"`
	MintAuthority   bool     `json:"mint_authority"`
	FreezeAuthority bool     `json:"freeze_authority"`
	Dangerous       []string `json:"dangerous"`
	Slot            uint64   `json:"slot"`
	Raw             []Raw    `json:"-"`
}

// Raw is one stored RPC exchange: the hash of its body names it in the
// response store.
type Raw struct {
	Method string
	Body   []byte
	Hash   string
	At     time.Time
	Slot   uint64
}

// Reader reads one team's chain state.
type Reader interface {
	Treasury(ctx context.Context, multisig string, vaultIndex uint8, agent string) (*Treasury, error)
	Balances(ctx context.Context, owner string) (*Balances, error)
	Mint(ctx context.Context, mint string) (*Mint, error)
	Recorded() bool
}

// Live reads from the RPC. urlFn is called at every read.
type Live struct {
	URLFn func() string
	HTTP  *http.Client
	// Caller, when set, answers every read instead (tests, and readers
	// that share one client).
	Caller vault.Caller
}

func (l *Live) client() vault.Caller {
	if l.Caller != nil {
		return l.Caller
	}
	u := PublicRPC
	if l.URLFn != nil {
		if v := l.URLFn(); v != "" {
			u = v
		}
	}
	hc := l.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return vault.NewClient(u, hc)
}

func raws(rs []vault.Raw) []Raw {
	var out []Raw
	for _, r := range rs {
		sum := sha256.Sum256(r.Body)
		out = append(out, Raw{Method: r.Method, Body: r.Body, Hash: hex.EncodeToString(sum[:]), At: r.At, Slot: r.Slot})
	}
	return out
}

func redact(err error) error {
	if err == nil {
		return nil
	}
	return redacted{msg: clients.RedactText(err.Error()), err: err}
}

// redacted says an error without the secrets in its text, and keeps it
// for errors.Is and errors.As (a check-up tells Solana's from its own).
type redacted struct {
	msg string
	err error
}

func (r redacted) Error() string { return r.msg }
func (r redacted) Unwrap() error { return r.err }

// Recorded is false for live reads.
func (l *Live) Recorded() bool { return false }

// Treasury reads the multisig.
func (l *Live) Treasury(ctx context.Context, multisig string, vaultIndex uint8, agent string) (*Treasury, error) {
	ms, err := wallet.ParsePublicKey(multisig)
	if err != nil {
		return nil, fmt.Errorf("the multisig address is not a Solana address")
	}
	var ag wallet.PublicKey
	if agent != "" {
		if ag, err = wallet.ParsePublicKey(agent); err != nil {
			return nil, fmt.Errorf("the agent address is not a Solana address")
		}
	}
	t, err := vault.ReadTreasury(ctx, l.client(), ms, vaultIndex, ag)
	if err != nil {
		return nil, redact(err)
	}
	out := &Treasury{Multisig: t.Multisig, Vault: t.Vault, VaultIndex: t.VaultIndex, Threshold: t.Threshold, Signers: t.Signers,
		TimeLock: t.TimeLock, ConfigAuthority: t.ConfigAuthority,
		AgentMember: t.AgentMember, AgentPermissions: t.AgentPermissions, AgentCanAlso: t.AgentCanAlso, Status: t.Status,
		Note: t.Warning, Slot: t.Slot, ReadAt: t.ReadAt, Raw: raws(t.Raw)}
	for _, m := range t.Members {
		out.Members = append(out.Members, Member{Address: m.Address, Permissions: m.Permissions, Mask: m.Mask, IsAgent: m.IsAgent})
	}
	return out, nil
}

// Balances reads SOL and every token account of owner.
func (l *Live) Balances(ctx context.Context, owner string) (*Balances, error) {
	pk, err := wallet.ParsePublicKey(owner)
	if err != nil {
		return nil, fmt.Errorf("the vault address is not a Solana address")
	}
	b, err := vault.ReadBalances(ctx, l.client(), pk)
	if err != nil {
		return nil, redact(err)
	}
	out := &Balances{Owner: b.Owner, Slot: b.Slot, ReadAt: b.ReadAt, Raw: raws(b.Raw)}
	if b.Lamports > 0 {
		out.Items = append(out.Items, Balance{Mint: WSOL, Raw: b.Lamports, Decimals: 9, Native: true})
	}
	for _, t := range b.NonZero() {
		out.Items = append(out.Items, Balance{Mint: t.Mint, Raw: t.Amount, Decimals: t.Decimals})
	}
	return out, nil
}

// Mint reads a mint's authorities.
func (l *Live) Mint(ctx context.Context, mint string) (*Mint, error) {
	pk, err := wallet.ParsePublicKey(mint)
	if err != nil {
		return nil, fmt.Errorf("the mint address is not a Solana address")
	}
	m, err := vault.ReadMint(ctx, l.client(), pk)
	if err != nil {
		return nil, redact(err)
	}
	return &Mint{Address: m.Address, Exists: m.Exists, MintAuthority: m.MintAuthority != nil, FreezeAuthority: m.FreezeAuthority != nil,
		Dangerous: m.Dangerous, Slot: m.Slot, Raw: raws(m.Raw)}, nil
}
