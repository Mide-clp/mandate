package vault

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Mint is a token mint's authorities as the chain holds them (F35).
type Mint struct {
	Address         string    `json:"address"`
	Exists          bool      `json:"exists"`
	Program         string    `json:"program"`          // "token" or "token-2022"
	MintAuthority   *string   `json:"mint_authority"`   // nil: nobody can mint more
	FreezeAuthority *string   `json:"freeze_authority"` // nil: nobody can freeze
	Supply          uint64    `json:"supply"`
	Decimals        uint8     `json:"decimals"`
	Initialized     bool      `json:"initialized"`
	Extensions      []string  `json:"extensions"` // Token-2022 only
	Dangerous       []string  `json:"dangerous"`  // extensions that can move, block or tax holders' tokens
	Slot            uint64    `json:"slot"`
	ReadAt          time.Time `json:"read_at"`
	Raw             []Raw     `json:"-"`
}

// MintAuthorityLive and FreezeAuthorityLive say whether the authority is
// still set.
func (m *Mint) MintAuthorityLive() bool   { return m.MintAuthority != nil }
func (m *Mint) FreezeAuthorityLive() bool { return m.FreezeAuthority != nil }

// SPL mint layout (spl-token state.rs, Mint::LEN = 82); Token-2022 keeps
// it as the base and, with extensions, pads to 165 bytes, writes the
// account type at 165 (1 = mint) and a TLV list from 166.
const (
	mintLen         = 82
	accountTypeAt   = 165
	accountTypeMint = 1
)

var extensionNames = map[uint16]string{
	1: "transferFeeConfig", 3: "mintCloseAuthority", 4: "confidentialTransferMint", 6: "defaultAccountState",
	9: "nonTransferable", 10: "interestBearingConfig", 12: "permanentDelegate", 14: "transferHook",
	16: "confidentialTransferFeeConfig", 18: "metadataPointer", 19: "tokenMetadata", 20: "groupPointer",
	21: "tokenGroup", 22: "groupMemberPointer", 23: "tokenGroupMember", 24: "confidentialMintBurn",
	25: "scaledUiAmount", 26: "pausable",
}

// The harness's safety check (core/internal/safety/safety.go) flags the
// first five; pausable is added here.
var dangerousExtensions = map[string]bool{
	"transferFeeConfig": true, "transferHook": true, "permanentDelegate": true, "nonTransferable": true,
	"defaultAccountState": true, "pausable": true,
}

func coptionKey(b []byte) (*string, error) {
	switch binary.LittleEndian.Uint32(b[:4]) {
	case 0:
		return nil, nil
	case 1:
		var k wallet.PublicKey
		copy(k[:], b[4:36])
		s := k.String()
		return &s, nil
	}
	return nil, errors.New("mint: bad COption tag")
}

// ParseMint reads mint account data owned by program.
func ParseMint(data []byte, program wallet.PublicKey) (*Mint, error) {
	if len(data) < mintLen {
		return nil, fmt.Errorf("mint: %d bytes, want at least %d", len(data), mintLen)
	}
	m := &Mint{Exists: true, Program: programName(program), Extensions: []string{}, Dangerous: []string{}}
	var err error
	if m.MintAuthority, err = coptionKey(data[0:36]); err != nil {
		return nil, err
	}
	m.Supply = binary.LittleEndian.Uint64(data[36:44])
	m.Decimals = data[44]
	m.Initialized = data[45] == 1
	if m.FreezeAuthority, err = coptionKey(data[46:82]); err != nil {
		return nil, err
	}
	if program == wallet.TokenProgram {
		if len(data) != mintLen {
			return nil, fmt.Errorf("mint: SPL Token mint of %d bytes", len(data))
		}
		return m, nil
	}
	if len(data) == mintLen {
		return m, nil
	}
	if len(data) <= accountTypeAt || data[accountTypeAt] != accountTypeMint {
		return nil, errors.New("mint: Token-2022 account is not a mint")
	}
	for at := accountTypeAt + 1; at+4 <= len(data); {
		typ := binary.LittleEndian.Uint16(data[at:])
		n := int(binary.LittleEndian.Uint16(data[at+2:]))
		if typ == 0 { // uninitialized: the rest is padding
			break
		}
		at += 4
		if at+n > len(data) {
			return nil, errors.New("mint: extension runs past the account")
		}
		name, ok := extensionNames[typ]
		if !ok {
			name = fmt.Sprintf("extension_%d", typ)
		}
		m.Extensions = append(m.Extensions, name)
		if dangerousExtensions[name] {
			m.Dangerous = append(m.Dangerous, name)
		}
		at += n
	}
	return m, nil
}

// ReadMint reads a mint with getAccountInfo. A missing account returns
// Exists false and no error; an account owned by neither token program is
// an error.
func ReadMint(ctx context.Context, c Caller, mint wallet.PublicKey) (*Mint, error) {
	acc, raw, err := getAccount(ctx, c, mint)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return &Mint{Address: mint.String(), Extensions: []string{}, Dangerous: []string{}, Slot: raw.Slot, ReadAt: now().UTC(), Raw: []Raw{raw}}, nil
	}
	if acc.Owner != wallet.TokenProgram && acc.Owner != wallet.Token2022Program {
		return nil, fmt.Errorf("mint %s is owned by %s, not a token program", mint, acc.Owner)
	}
	m, err := ParseMint(acc.Data, acc.Owner)
	if err != nil {
		return nil, fmt.Errorf("mint %s: %w", mint, err)
	}
	m.Address, m.Slot, m.ReadAt, m.Raw = mint.String(), raw.Slot, now().UTC(), []Raw{raw}
	return m, nil
}
