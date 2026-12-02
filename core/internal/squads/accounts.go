package squads

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// ErrDiscriminator is returned when an account's first 8 bytes are not the
// expected Anchor discriminator.
var ErrDiscriminator = errors.New("squads: account discriminator does not match")

// Member is one multisig member and its permission mask.
type Member struct {
	Key         wallet.PublicKey
	Permissions uint8
}

// Has reports whether the member holds every bit of perm.
func (m Member) Has(perm uint8) bool { return m.Permissions&perm == perm }

// Multisig is the Multisig account (state/multisig.rs).
type Multisig struct {
	CreateKey             wallet.PublicKey
	ConfigAuthority       wallet.PublicKey // zero for an autonomous multisig
	Threshold             uint16
	TimeLock              uint32 // seconds
	TransactionIndex      uint64 // the last vault or config transaction created
	StaleTransactionIndex uint64
	RentCollector         *wallet.PublicKey
	Bump                  uint8
	Members               []Member
}

// Member finds key among the members.
func (m *Multisig) Member(key wallet.PublicKey) (Member, bool) {
	for _, x := range m.Members {
		if x.Key == key {
			return x, true
		}
	}
	return Member{}, false
}

// Voters counts members with the Vote permission.
func (m *Multisig) Voters() int {
	n := 0
	for _, x := range m.Members {
		if x.Has(PermVote) {
			n++
		}
	}
	return n
}

// NextTransactionIndex is the index the next vault_transaction_create uses.
func (m *Multisig) NextTransactionIndex() uint64 { return m.TransactionIndex + 1 }

type rd struct {
	b  []byte
	at int
}

func (r *rd) take(n int) ([]byte, error) {
	if n < 0 || r.at+n > len(r.b) {
		return nil, fmt.Errorf("squads: truncated at byte %d (want %d more of %d)", r.at, n, len(r.b))
	}
	s := r.b[r.at : r.at+n]
	r.at += n
	return s, nil
}

func (r *rd) u8() (uint8, error) {
	s, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return s[0], nil
}

func (r *rd) u16() (uint16, error) {
	s, err := r.take(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(s), nil
}

func (r *rd) u32() (uint32, error) {
	s, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(s), nil
}

func (r *rd) u64() (uint64, error) {
	s, err := r.take(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(s), nil
}

func (r *rd) key() (wallet.PublicKey, error) {
	var k wallet.PublicKey
	s, err := r.take(32)
	if err == nil {
		copy(k[:], s)
	}
	return k, err
}

func (r *rd) optKey() (*wallet.PublicKey, error) {
	tag, err := r.u8()
	if err != nil {
		return nil, err
	}
	switch tag {
	case 0:
		return nil, nil
	case 1:
		k, err := r.key()
		return &k, err
	}
	return nil, fmt.Errorf("squads: option tag %d", tag)
}

func (r *rd) disc(want [8]byte) error {
	s, err := r.take(8)
	if err != nil {
		return err
	}
	if [8]byte(s) != want {
		return ErrDiscriminator
	}
	return nil
}

// vecLen reads a Borsh Vec length and refuses one that cannot fit in what
// is left (each element at least min bytes).
func (r *rd) vecLen(min int) (int, error) {
	n, err := r.u32()
	if err != nil {
		return 0, err
	}
	if min > 0 && int64(n)*int64(min) > int64(len(r.b)-r.at) {
		return 0, fmt.Errorf("squads: vec of %d does not fit in %d bytes", n, len(r.b)-r.at)
	}
	return int(n), nil
}

// DecodeMultisig reads a Multisig account's data. Trailing bytes (the
// account is allocated with room for more members) are ignored, as Anchor
// does.
func DecodeMultisig(data []byte) (*Multisig, error) {
	r := &rd{b: data}
	if err := r.disc(MultisigDiscriminator); err != nil {
		return nil, err
	}
	m := &Multisig{}
	var err error
	if m.CreateKey, err = r.key(); err != nil {
		return nil, err
	}
	if m.ConfigAuthority, err = r.key(); err != nil {
		return nil, err
	}
	if m.Threshold, err = r.u16(); err != nil {
		return nil, err
	}
	if m.TimeLock, err = r.u32(); err != nil {
		return nil, err
	}
	if m.TransactionIndex, err = r.u64(); err != nil {
		return nil, err
	}
	if m.StaleTransactionIndex, err = r.u64(); err != nil {
		return nil, err
	}
	if m.RentCollector, err = r.optKey(); err != nil {
		return nil, err
	}
	if m.Bump, err = r.u8(); err != nil {
		return nil, err
	}
	n, err := r.vecLen(33)
	if err != nil {
		return nil, err
	}
	m.Members = make([]Member, n)
	for i := range m.Members {
		if m.Members[i].Key, err = r.key(); err != nil {
			return nil, err
		}
		if m.Members[i].Permissions, err = r.u8(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// EncodeMultisig writes a Multisig account's data (tests and fakes).
func EncodeMultisig(m *Multisig) []byte {
	out := append([]byte(nil), MultisigDiscriminator[:]...)
	out = append(out, m.CreateKey[:]...)
	out = append(out, m.ConfigAuthority[:]...)
	out = binary.LittleEndian.AppendUint16(out, m.Threshold)
	out = binary.LittleEndian.AppendUint32(out, m.TimeLock)
	out = binary.LittleEndian.AppendUint64(out, m.TransactionIndex)
	out = binary.LittleEndian.AppendUint64(out, m.StaleTransactionIndex)
	if m.RentCollector == nil {
		out = append(out, 0)
	} else {
		out = append(out, 1)
		out = append(out, m.RentCollector[:]...)
	}
	out = append(out, m.Bump)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(m.Members)))
	for _, x := range m.Members {
		out = append(out, x.Key[:]...)
		out = append(out, x.Permissions)
	}
	return out
}

// ProposalStatus is the Proposal account's status variant (state/proposal.rs).
type ProposalStatus uint8

// Proposal status variants in the program's enum order.
const (
	StatusDraft ProposalStatus = iota
	StatusActive
	StatusRejected
	StatusApproved
	StatusExecuting // deprecated in the program, kept for the enum order
	StatusExecuted
	StatusCancelled
)

// String is the status in the proposer API's words.
func (s ProposalStatus) String() string {
	switch s {
	case StatusDraft:
		return "draft"
	case StatusActive:
		return "active"
	case StatusRejected:
		return "rejected"
	case StatusApproved:
		return "approved"
	case StatusExecuting:
		return "executing"
	case StatusExecuted:
		return "executed"
	case StatusCancelled:
		return "cancelled"
	}
	return fmt.Sprintf("unknown(%d)", uint8(s))
}

// Proposal is the Proposal account.
type Proposal struct {
	Multisig         wallet.PublicKey
	TransactionIndex uint64
	Status           ProposalStatus
	StatusTimestamp  int64 // unix seconds; 0 for Executing
	Bump             uint8
	Approved         []wallet.PublicKey
	Rejected         []wallet.PublicKey
	Cancelled        []wallet.PublicKey
}

func (r *rd) keys() ([]wallet.PublicKey, error) {
	n, err := r.vecLen(32)
	if err != nil {
		return nil, err
	}
	out := make([]wallet.PublicKey, n)
	for i := range out {
		if out[i], err = r.key(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DecodeProposal reads a Proposal account's data.
func DecodeProposal(data []byte) (*Proposal, error) {
	r := &rd{b: data}
	if err := r.disc(ProposalDiscriminator); err != nil {
		return nil, err
	}
	p := &Proposal{}
	var err error
	if p.Multisig, err = r.key(); err != nil {
		return nil, err
	}
	if p.TransactionIndex, err = r.u64(); err != nil {
		return nil, err
	}
	tag, err := r.u8()
	if err != nil {
		return nil, err
	}
	p.Status = ProposalStatus(tag)
	switch p.Status {
	case StatusExecuting:
	case StatusDraft, StatusActive, StatusRejected, StatusApproved, StatusExecuted, StatusCancelled:
		ts, err := r.u64()
		if err != nil {
			return nil, err
		}
		p.StatusTimestamp = int64(ts)
	default:
		return nil, fmt.Errorf("squads: proposal status %d", tag)
	}
	if p.Bump, err = r.u8(); err != nil {
		return nil, err
	}
	if p.Approved, err = r.keys(); err != nil {
		return nil, err
	}
	if p.Rejected, err = r.keys(); err != nil {
		return nil, err
	}
	if p.Cancelled, err = r.keys(); err != nil {
		return nil, err
	}
	return p, nil
}

// EncodeProposal writes a Proposal account's data (tests and fakes).
func EncodeProposal(p *Proposal) []byte {
	out := append([]byte(nil), ProposalDiscriminator[:]...)
	out = append(out, p.Multisig[:]...)
	out = binary.LittleEndian.AppendUint64(out, p.TransactionIndex)
	out = append(out, byte(p.Status))
	if p.Status != StatusExecuting {
		out = binary.LittleEndian.AppendUint64(out, uint64(p.StatusTimestamp))
	}
	out = append(out, p.Bump)
	for _, list := range [][]wallet.PublicKey{p.Approved, p.Rejected, p.Cancelled} {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(list)))
		for _, k := range list {
			out = append(out, k[:]...)
		}
	}
	return out
}

// VaultTransaction is the stored VaultTransaction account
// (state/vault_transaction.rs). Its message is stored with Borsh Vec
// lengths (u32), unlike the compact instruction argument.
type VaultTransaction struct {
	Multisig             wallet.PublicKey
	Creator              wallet.PublicKey
	Index                uint64
	Bump                 uint8
	VaultIndex           uint8
	VaultBump            uint8
	EphemeralSignerBumps []uint8
	Message              Message
}

// DecodeVaultTransaction reads a VaultTransaction account's data.
func DecodeVaultTransaction(data []byte) (*VaultTransaction, error) {
	r := &rd{b: data}
	if err := r.disc(VaultTransactionDiscriminator); err != nil {
		return nil, err
	}
	v := &VaultTransaction{}
	var err error
	if v.Multisig, err = r.key(); err != nil {
		return nil, err
	}
	if v.Creator, err = r.key(); err != nil {
		return nil, err
	}
	if v.Index, err = r.u64(); err != nil {
		return nil, err
	}
	if v.Bump, err = r.u8(); err != nil {
		return nil, err
	}
	if v.VaultIndex, err = r.u8(); err != nil {
		return nil, err
	}
	if v.VaultBump, err = r.u8(); err != nil {
		return nil, err
	}
	nb, err := r.vecLen(1)
	if err != nil {
		return nil, err
	}
	b, err := r.take(nb)
	if err != nil {
		return nil, err
	}
	v.EphemeralSignerBumps = append([]uint8{}, b...)
	m, err := decodeMessage(r, borshLens)
	if err != nil {
		return nil, err
	}
	v.Message = *m
	return v, nil
}
