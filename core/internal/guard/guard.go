// Package guard reads what a prepared transaction does before anyone signs
// it: the Jupiter route a prepared sale carries (DecodeJupiterRoute, used by
// the wallet's prepared sale), and amounts written the one way the app says
// them. Mandate holds no key, so nothing here signs.
package guard

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/big"
	"math/bits"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Jupiter v6 exact-in route instructions.
var (
	jupSharedAccountsRoute = anchorDisc("shared_accounts_route")
	jupRoute               = anchorDisc("route")
)

func anchorDisc(name string) [8]byte {
	h := sha256.Sum256([]byte("global:" + name))
	var d [8]byte
	copy(d[:], h[:8])
	return d
}

// JupiterRoute is what the swap instruction says, read from its data and
// accounts.
type JupiterRoute struct {
	Variant         string // "shared_accounts_route" or "route"
	InAmount        uint64
	QuotedOut       uint64
	SlippageBps     uint16
	PlatformFeeBps  uint8
	MinOut          uint64 // QuotedOut less slippage, rounded down: what the program enforces
	Authority       wallet.PublicKey
	Source          wallet.PublicKey
	Destination     wallet.PublicKey
	SourceMint      wallet.PublicKey // zero for "route", which does not name it
	DestinationMint wallet.PublicKey
	PlatformFee     wallet.PublicKey // the program id when there is none
}

// DecodeJupiterRoute reads a Jupiter v6 exact-in route instruction. The
// data ends with in_amount u64, quoted_out_amount u64, slippage_bps u16 and
// platform_fee_bps u8 (programs/jupiter IDL, both route forms).
func DecodeJupiterRoute(ix wallet.Instruction) (*JupiterRoute, error) {
	if len(ix.Data) < 8+1+19 {
		return nil, errors.New("short Jupiter instruction")
	}
	var d [8]byte
	copy(d[:], ix.Data[:8])
	r := &JupiterRoute{}
	a := func(i int) wallet.PublicKey {
		if i < len(ix.Accounts) {
			return ix.Accounts[i].PubKey
		}
		return wallet.PublicKey{}
	}
	switch d {
	case jupSharedAccountsRoute:
		// token_program, program_authority, user_transfer_authority,
		// source_token_account, program_source, program_destination,
		// destination_token_account, source_mint, destination_mint,
		// platform_fee_account, token_2022_program, event_authority, program.
		if len(ix.Accounts) < 13 {
			return nil, errors.New("the shared-accounts swap has too few accounts")
		}
		r.Variant = "shared_accounts_route"
		r.Authority, r.Source, r.Destination, r.SourceMint, r.DestinationMint, r.PlatformFee = a(2), a(3), a(6), a(7), a(8), a(9)
		if !ix.Accounts[2].IsSigner {
			return nil, errors.New("the swap's authority is not a signer")
		}
	case jupRoute:
		// token_program, user_transfer_authority, user_source,
		// user_destination, destination_token_account (optional),
		// destination_mint, platform_fee_account, event_authority, program.
		if len(ix.Accounts) < 9 {
			return nil, errors.New("the swap has too few accounts")
		}
		r.Variant = "route"
		r.Authority, r.Source, r.Destination, r.DestinationMint, r.PlatformFee = a(1), a(2), a(3), a(5), a(6)
		if dst := a(4); dst != ix.ProgramID && dst != r.Destination {
			return nil, errors.New("the swap pays a destination account other than the user's")
		}
		if !ix.Accounts[1].IsSigner {
			return nil, errors.New("the swap's authority is not a signer")
		}
	default:
		return nil, errors.New("not an exact-in Jupiter swap")
	}
	t := ix.Data[len(ix.Data)-19:]
	r.InAmount = binary.LittleEndian.Uint64(t[0:8])
	r.QuotedOut = binary.LittleEndian.Uint64(t[8:16])
	r.SlippageBps = binary.LittleEndian.Uint16(t[16:18])
	r.PlatformFeeBps = t[18]
	if r.SlippageBps > 10000 {
		return nil, errors.New("slippage over 100%")
	}
	hi, lo := bits.Mul64(r.QuotedOut, uint64(10000-r.SlippageBps))
	r.MinOut, _ = bits.Div64(hi, lo, 10000)
	return r, nil
}

// FormatAmount writes raw units as a decimal with thousands separators and
// no trailing zeros: 41000000000000 at 9 decimals is "41,000".
func FormatAmount(raw uint64, decimals uint8) string {
	s := new(big.Int).SetUint64(raw).String()
	d := int(decimals)
	if len(s) <= d {
		s = strings.Repeat("0", d-len(s)+1) + s
	}
	whole, frac := s[:len(s)-d], strings.TrimRight(s[len(s)-d:], "0")
	out := groupThousands(whole)
	if frac != "" {
		out += "." + frac
	}
	return out
}

func groupThousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
