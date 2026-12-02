package squads

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Message is the vault transaction message (TransactionMessage in
// instructions/vault_transaction_create.rs). It is not the Solana wire
// format: it has no blockhash, and its header is three counts.
type Message struct {
	NumSigners            uint8
	NumWritableSigners    uint8
	NumWritableNonSigners uint8
	AccountKeys           []wallet.PublicKey
	Instructions          []CompiledInstruction
	AddressTableLookups   []AddressTableLookup
}

// CompiledInstruction indexes the message's accounts.
type CompiledInstruction struct {
	ProgramIDIndex uint8
	AccountIndexes []uint8
	Data           []byte
}

// AddressTableLookup is one lookup table the message loads accounts from.
type AddressTableLookup struct {
	AccountKey      wallet.PublicKey
	WritableIndexes []uint8
	ReadonlyIndexes []uint8
}

// lens chooses how each collection's length is written: the instruction
// argument uses SmallVec (u8, and u16 for instruction data), the stored
// account uses Borsh Vec (u32 everywhere).
type lens struct {
	small bool
}

var (
	compactLens = lens{small: true}
	borshLens   = lens{small: false}
)

func (l lens) readLen(r *rd, wide bool) (int, error) {
	if !l.small {
		n, err := r.u32()
		return int(n), err
	}
	if wide {
		n, err := r.u16()
		return int(n), err
	}
	n, err := r.u8()
	return int(n), err
}

func (l lens) appendLen(out []byte, n int, wide bool) ([]byte, error) {
	switch {
	case !l.small:
		return binary.LittleEndian.AppendUint32(out, uint32(n)), nil
	case wide:
		if n > 0xffff {
			return nil, fmt.Errorf("squads: %d items do not fit a u16 length", n)
		}
		return binary.LittleEndian.AppendUint16(out, uint16(n)), nil
	default:
		if n > 0xff {
			return nil, fmt.Errorf("squads: %d items do not fit a u8 length", n)
		}
		return append(out, byte(n)), nil
	}
}

func (r *rd) bytesN(n int) ([]byte, error) {
	b, err := r.take(n)
	if err != nil {
		return nil, err
	}
	return append([]byte{}, b...), nil
}

func decodeMessage(r *rd, l lens) (*Message, error) {
	m := &Message{}
	var err error
	if m.NumSigners, err = r.u8(); err != nil {
		return nil, err
	}
	if m.NumWritableSigners, err = r.u8(); err != nil {
		return nil, err
	}
	if m.NumWritableNonSigners, err = r.u8(); err != nil {
		return nil, err
	}
	nk, err := l.readLen(r, false)
	if err != nil {
		return nil, err
	}
	if nk*32 > len(r.b)-r.at {
		return nil, errors.New("squads: message account keys truncated")
	}
	m.AccountKeys = make([]wallet.PublicKey, nk)
	for i := range m.AccountKeys {
		if m.AccountKeys[i], err = r.key(); err != nil {
			return nil, err
		}
	}
	ni, err := l.readLen(r, false)
	if err != nil {
		return nil, err
	}
	if ni > len(r.b)-r.at {
		return nil, errors.New("squads: message instructions truncated")
	}
	m.Instructions = make([]CompiledInstruction, ni)
	for i := range m.Instructions {
		ix := &m.Instructions[i]
		if ix.ProgramIDIndex, err = r.u8(); err != nil {
			return nil, err
		}
		na, err := l.readLen(r, false)
		if err != nil {
			return nil, err
		}
		if ix.AccountIndexes, err = r.bytesN(na); err != nil {
			return nil, err
		}
		nd, err := l.readLen(r, true)
		if err != nil {
			return nil, err
		}
		if ix.Data, err = r.bytesN(nd); err != nil {
			return nil, err
		}
	}
	nl, err := l.readLen(r, false)
	if err != nil {
		return nil, err
	}
	if nl*32 > len(r.b)-r.at {
		return nil, errors.New("squads: message lookups truncated")
	}
	m.AddressTableLookups = make([]AddressTableLookup, nl)
	for i := range m.AddressTableLookups {
		lk := &m.AddressTableLookups[i]
		if lk.AccountKey, err = r.key(); err != nil {
			return nil, err
		}
		nw, err := l.readLen(r, false)
		if err != nil {
			return nil, err
		}
		if lk.WritableIndexes, err = r.bytesN(nw); err != nil {
			return nil, err
		}
		nr, err := l.readLen(r, false)
		if err != nil {
			return nil, err
		}
		if lk.ReadonlyIndexes, err = r.bytesN(nr); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *Message) encode(l lens) ([]byte, error) {
	out := []byte{m.NumSigners, m.NumWritableSigners, m.NumWritableNonSigners}
	var err error
	if out, err = l.appendLen(out, len(m.AccountKeys), false); err != nil {
		return nil, err
	}
	for _, k := range m.AccountKeys {
		out = append(out, k[:]...)
	}
	if out, err = l.appendLen(out, len(m.Instructions), false); err != nil {
		return nil, err
	}
	for _, ix := range m.Instructions {
		out = append(out, ix.ProgramIDIndex)
		if out, err = l.appendLen(out, len(ix.AccountIndexes), false); err != nil {
			return nil, err
		}
		out = append(out, ix.AccountIndexes...)
		if out, err = l.appendLen(out, len(ix.Data), true); err != nil {
			return nil, err
		}
		out = append(out, ix.Data...)
	}
	if out, err = l.appendLen(out, len(m.AddressTableLookups), false); err != nil {
		return nil, err
	}
	for _, lk := range m.AddressTableLookups {
		out = append(out, lk.AccountKey[:]...)
		if out, err = l.appendLen(out, len(lk.WritableIndexes), false); err != nil {
			return nil, err
		}
		out = append(out, lk.WritableIndexes...)
		if out, err = l.appendLen(out, len(lk.ReadonlyIndexes), false); err != nil {
			return nil, err
		}
		out = append(out, lk.ReadonlyIndexes...)
	}
	return out, nil
}

// Encode writes the compact form the vault_transaction_create argument
// carries (SmallVec<u8,..> lengths; SmallVec<u16,u8> for instruction data).
func (m *Message) Encode() ([]byte, error) { return m.encode(compactLens) }

// DecodeMessage reads the compact form and refuses trailing bytes (the
// program's deserialize reads from a slice and would ignore them; a
// difference there is still a difference we refuse).
func DecodeMessage(b []byte) (*Message, error) {
	r := &rd{b: b}
	m, err := decodeMessage(r, compactLens)
	if err != nil {
		return nil, err
	}
	if r.at != len(b) {
		return nil, fmt.Errorf("squads: %d trailing bytes after the message", len(b)-r.at)
	}
	return m, nil
}

// Validate applies the program's own checks (TryFrom<TransactionMessage>
// in state/vault_transaction.rs): the counts fit the keys and every index
// points at a key, static or looked up.
func (m *Message) Validate() error {
	nk := len(m.AccountKeys)
	if int(m.NumSigners) > nk {
		return errors.New("squads: more signers than account keys")
	}
	if m.NumWritableSigners > m.NumSigners {
		return errors.New("squads: more writable signers than signers")
	}
	if int(m.NumWritableNonSigners) > nk-int(m.NumSigners) {
		return errors.New("squads: more writable non-signers than non-signer keys")
	}
	all := nk
	for _, l := range m.AddressTableLookups {
		all += len(l.WritableIndexes) + len(l.ReadonlyIndexes)
	}
	for i, ix := range m.Instructions {
		if int(ix.ProgramIDIndex) >= all {
			return fmt.Errorf("squads: instruction %d program index %d out of range", i, ix.ProgramIDIndex)
		}
		for _, a := range ix.AccountIndexes {
			if int(a) >= all {
				return fmt.Errorf("squads: instruction %d account index %d out of range", i, a)
			}
		}
	}
	return nil
}

// FromWallet converts a compiled Solana message (legacy or v0) to the vault
// message, keeping its key order and compiled instructions exactly (the
// same mapping as the SDK's transactionMessageToMultisigTransactionMessageBytes,
// without its recompile). The blockhash is dropped: the vault message has
// none.
func FromWallet(w *wallet.Message) (*Message, error) {
	h := w.Header
	nk := len(w.AccountKeys)
	if int(h.NumRequiredSignatures) > nk || h.NumReadonlySignedAccounts > h.NumRequiredSignatures ||
		int(h.NumRequiredSignatures)+int(h.NumReadonlyUnsignedAccounts) > nk {
		return nil, errors.New("squads: message header does not fit its keys")
	}
	m := &Message{
		NumSigners:            h.NumRequiredSignatures,
		NumWritableSigners:    h.NumRequiredSignatures - h.NumReadonlySignedAccounts,
		NumWritableNonSigners: uint8(nk - int(h.NumRequiredSignatures) - int(h.NumReadonlyUnsignedAccounts)),
		AccountKeys:           append([]wallet.PublicKey{}, w.AccountKeys...),
	}
	for _, ix := range w.Instructions {
		m.Instructions = append(m.Instructions, CompiledInstruction{ProgramIDIndex: ix.ProgramIDIndex,
			AccountIndexes: append([]uint8{}, ix.Accounts...), Data: append([]byte{}, ix.Data...)})
	}
	for _, l := range w.Lookups {
		m.AddressTableLookups = append(m.AddressTableLookups, AddressTableLookup{AccountKey: l.Table,
			WritableIndexes: append([]uint8{}, l.WritableIndexes...), ReadonlyIndexes: append([]uint8{}, l.ReadonlyIndexes...)})
	}
	return m, m.Validate()
}

// Diff compares two messages field by field and returns nil when equal, or
// the first difference.
func Diff(want, got *Message) *Difference {
	d := func(field string, w, g any) *Difference {
		return &Difference{Field: field, Want: fmt.Sprint(w), Got: fmt.Sprint(g)}
	}
	switch {
	case want.NumSigners != got.NumSigners:
		return d("num_signers", want.NumSigners, got.NumSigners)
	case want.NumWritableSigners != got.NumWritableSigners:
		return d("num_writable_signers", want.NumWritableSigners, got.NumWritableSigners)
	case want.NumWritableNonSigners != got.NumWritableNonSigners:
		return d("num_writable_non_signers", want.NumWritableNonSigners, got.NumWritableNonSigners)
	case len(want.AccountKeys) != len(got.AccountKeys):
		return d("account_keys.len", len(want.AccountKeys), len(got.AccountKeys))
	}
	for i := range want.AccountKeys {
		if want.AccountKeys[i] != got.AccountKeys[i] {
			return d(fmt.Sprintf("account_keys[%d]", i), want.AccountKeys[i], got.AccountKeys[i])
		}
	}
	if len(want.Instructions) != len(got.Instructions) {
		return d("instructions.len", len(want.Instructions), len(got.Instructions))
	}
	for i := range want.Instructions {
		a, b := want.Instructions[i], got.Instructions[i]
		if a.ProgramIDIndex != b.ProgramIDIndex {
			return d(fmt.Sprintf("instructions[%d].program_id_index", i), a.ProgramIDIndex, b.ProgramIDIndex)
		}
		if string(a.AccountIndexes) != string(b.AccountIndexes) {
			return d(fmt.Sprintf("instructions[%d].account_indexes", i), a.AccountIndexes, b.AccountIndexes)
		}
		if string(a.Data) != string(b.Data) {
			return d(fmt.Sprintf("instructions[%d].data", i), fmt.Sprintf("%x", a.Data), fmt.Sprintf("%x", b.Data))
		}
	}
	if len(want.AddressTableLookups) != len(got.AddressTableLookups) {
		return d("address_table_lookups.len", len(want.AddressTableLookups), len(got.AddressTableLookups))
	}
	for i := range want.AddressTableLookups {
		a, b := want.AddressTableLookups[i], got.AddressTableLookups[i]
		if a.AccountKey != b.AccountKey {
			return d(fmt.Sprintf("address_table_lookups[%d].account_key", i), a.AccountKey, b.AccountKey)
		}
		if string(a.WritableIndexes) != string(b.WritableIndexes) {
			return d(fmt.Sprintf("address_table_lookups[%d].writable_indexes", i), a.WritableIndexes, b.WritableIndexes)
		}
		if string(a.ReadonlyIndexes) != string(b.ReadonlyIndexes) {
			return d(fmt.Sprintf("address_table_lookups[%d].readonly_indexes", i), a.ReadonlyIndexes, b.ReadonlyIndexes)
		}
	}
	return nil
}

// Difference is the first field where two messages differ.
type Difference struct {
	Field string `json:"field"`
	Want  string `json:"want"`
	Got   string `json:"got"`
}

func (d *Difference) Error() string {
	return fmt.Sprintf("%s: want %s, got %s", d.Field, d.Want, d.Got)
}
