package testkit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/testkit/synth"
)

// Chain answers from chain.json in a data set directory.
type Chain struct {
	Dir string
	Now func() time.Time
	// Held, when set, replaces the file's balances; the answer is then
	// read at Now.
	Held []synth.ChainBalance
}

func (r *Chain) load() (*synth.Chain, []byte, error) {
	b, err := os.ReadFile(filepath.Join(r.Dir, "chain.json"))
	if err != nil {
		return nil, nil, errors.New("there is no recorded chain state")
	}
	var c synth.Chain
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, nil, errors.New("the recorded chain state is unreadable")
	}
	return &c, b, nil
}

func (r *Chain) raw(method string, body []byte, slot uint64) []chainread.Raw {
	sum := sha256.Sum256(body)
	at := time.Now().UTC()
	if r.Now != nil {
		at = r.Now()
	}
	return []chainread.Raw{{Method: method, Body: body, Hash: hex.EncodeToString(sum[:]), At: at, Slot: slot}}
}

// Recorded is true.
func (r *Chain) Recorded() bool { return true }

var permNames = []struct {
	bit  uint8
	name string
}{{1, "initiate"}, {2, "vote"}, {4, "execute"}}

func perms(mask uint8) []string {
	out := []string{}
	for _, p := range permNames {
		if mask&p.bit != 0 {
			out = append(out, p.name)
		}
	}
	return out
}

// Treasury returns the recorded multisig, judged for the given agent.
func (r *Chain) Treasury(_ context.Context, multisig string, vaultIndex uint8, agent string) (*chainread.Treasury, error) {
	c, body, err := r.load()
	if err != nil {
		return nil, err
	}
	if c.Multisig != multisig {
		return &chainread.Treasury{Multisig: multisig, Status: "not_found", Members: []chainread.Member{}, AgentPermissions: []string{}, AgentCanAlso: []string{}}, nil
	}
	t := &chainread.Treasury{Multisig: c.Multisig, Vault: c.Vault, VaultIndex: vaultIndex, Threshold: c.Threshold, Slot: c.Slot, ReadAt: c.ReadAt,
		Status: "ok", AgentPermissions: []string{}, AgentCanAlso: []string{}, Raw: r.raw("getAccountInfo", body, c.Slot)}
	for _, m := range c.Members {
		mm := chainread.Member{Address: m.Address, Mask: m.Permissions, Permissions: perms(m.Permissions), IsAgent: m.Address == agent}
		if m.Permissions&2 != 0 {
			t.Signers++
		}
		if mm.IsAgent {
			a := m.Address
			t.AgentMember = &a
			t.AgentPermissions = mm.Permissions
			for _, p := range mm.Permissions {
				if p != "initiate" {
					t.AgentCanAlso = append(t.AgentCanAlso, p)
				}
			}
		}
		t.Members = append(t.Members, mm)
	}
	if agent != "" && (t.AgentMember == nil || !contains(t.AgentPermissions, "initiate")) {
		t.Status = "agent_not_member"
		n := "The agent's key is not a member with the Propose permission yet. Add it in Squads with Propose only."
		t.Note = &n
	} else if len(t.AgentCanAlso) > 0 {
		n := "The agent's key can also " + joinAnd(t.AgentCanAlso) + " in Squads. Mandate will still only propose."
		t.Note = &n
	}
	return t, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	out := ""
	for i, x := range xs {
		switch {
		case i == 0:
			out = x
		case i == len(xs)-1:
			out += " and " + x
		default:
			out += ", " + x
		}
	}
	return out
}

// Balances returns the recorded balances.
func (r *Chain) Balances(_ context.Context, owner string) (*chainread.Balances, error) {
	c, body, err := r.load()
	if err != nil {
		return nil, err
	}
	if owner != c.Vault {
		return &chainread.Balances{Owner: owner, Items: []chainread.Balance{}}, nil
	}
	if r.Held != nil {
		c.Balances = r.Held
		if r.Now != nil {
			c.ReadAt = r.Now().UTC()
		}
		if body, err = json.Marshal(c); err != nil {
			return nil, err
		}
	}
	b := &chainread.Balances{Owner: owner, Slot: c.Slot, ReadAt: c.ReadAt, Raw: r.raw("getTokenAccountsByOwner", body, c.Slot)}
	for _, x := range c.Balances {
		v, err := strconv.ParseUint(x.Raw, 10, 64)
		if err != nil {
			continue
		}
		b.Items = append(b.Items, chainread.Balance{Mint: x.Mint, Raw: v, Decimals: x.Decimals, Native: x.Native})
	}
	return b, nil
}

// Mint returns a recorded mint.
func (r *Chain) Mint(_ context.Context, mint string) (*chainread.Mint, error) {
	c, body, err := r.load()
	if err != nil {
		return nil, err
	}
	for _, m := range c.Mints {
		if m.Mint == mint {
			return &chainread.Mint{Address: mint, Exists: true, MintAuthority: m.MintAuthority, FreezeAuthority: m.FreezeAuthority, Slot: c.Slot,
				Raw: r.raw("getAccountInfo", body, c.Slot)}, nil
		}
	}
	return &chainread.Mint{Address: mint, Exists: false}, nil
}
