package wallet

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
)

// MessageHeader holds the signer and readonly counts of a message.
type MessageHeader struct {
	NumRequiredSignatures       uint8
	NumReadonlySignedAccounts   uint8
	NumReadonlyUnsignedAccounts uint8
}

// CompiledInstruction points to the accounts of the message by index.
type CompiledInstruction struct {
	ProgramIDIndex uint8
	Accounts       []uint8
	Data           []byte
}

// MessageLookup is the use of one lookup table in a v0 message.
type MessageLookup struct {
	Table           PublicKey
	WritableIndexes []uint8
	ReadonlyIndexes []uint8
}

// Message is a legacy (Version -1) or v0 message.
type Message struct {
	Version         int // -1 legacy, 0 v0
	Header          MessageHeader
	AccountKeys     []PublicKey // static keys
	RecentBlockhash Hash
	Instructions    []CompiledInstruction
	Lookups         []MessageLookup
}

// Transaction is a signed or unsigned transaction.
type Transaction struct {
	Signatures []Signature
	Message    Message
}

// LegacyVersion marks a legacy message.
const LegacyVersion = -1

func readCompact(b []byte, at int) (int, int, error) {
	v, shift := 0, 0
	for i := 0; i < 3; i++ {
		if at+i >= len(b) {
			return 0, 0, errors.New("compact-u16: truncated")
		}
		c := int(b[at+i])
		v |= (c & 0x7f) << shift
		if c&0x80 == 0 {
			return v, at + i + 1, nil
		}
		shift += 7
	}
	return 0, 0, errors.New("compact-u16: too long")
}

func appendCompact(out []byte, v int) []byte {
	for {
		c := v & 0x7f
		v >>= 7
		if v == 0 {
			return append(out, byte(c))
		}
		out = append(out, byte(c|0x80))
	}
}

type reader struct {
	b  []byte
	at int
}

func (r *reader) take(n int) ([]byte, error) {
	if n < 0 || r.at+n > len(r.b) {
		return nil, errors.New("transaction: truncated")
	}
	s := r.b[r.at : r.at+n]
	r.at += n
	return s, nil
}

func (r *reader) byte1() (byte, error) {
	s, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return s[0], nil
}

func (r *reader) compact() (int, error) {
	v, at, err := readCompact(r.b, r.at)
	if err != nil {
		return 0, err
	}
	r.at = at
	return v, nil
}

func (r *reader) key() (PublicKey, error) {
	s, err := r.take(32)
	var k PublicKey
	if err == nil {
		copy(k[:], s)
	}
	return k, err
}

// DecodeTransaction reads a wire transaction (legacy or v0).
func DecodeTransaction(b []byte) (*Transaction, error) {
	r := &reader{b: b}
	n, err := r.compact()
	if err != nil {
		return nil, err
	}
	tx := &Transaction{Signatures: make([]Signature, n)}
	for i := 0; i < n; i++ {
		s, err := r.take(64)
		if err != nil {
			return nil, err
		}
		copy(tx.Signatures[i][:], s)
	}
	m, err := decodeMessage(r)
	if err != nil {
		return nil, err
	}
	if r.at != len(b) {
		return nil, fmt.Errorf("transaction: %d trailing bytes", len(b)-r.at)
	}
	tx.Message = *m
	if int(m.Header.NumRequiredSignatures) != n {
		return nil, fmt.Errorf("transaction: %d signature slots for %d required signers", n, m.Header.NumRequiredSignatures)
	}
	return tx, nil
}

// DecodeTransactionBase64 reads a base64 wire transaction.
func DecodeTransactionBase64(s string) (*Transaction, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return DecodeTransaction(b)
}

func decodeMessage(r *reader) (*Message, error) {
	m := &Message{Version: LegacyVersion}
	first, err := r.byte1()
	if err != nil {
		return nil, err
	}
	if first&0x80 != 0 {
		m.Version = int(first & 0x7f)
		if m.Version != 0 {
			return nil, fmt.Errorf("message: version %d is not supported", m.Version)
		}
		if first, err = r.byte1(); err != nil {
			return nil, err
		}
	}
	m.Header.NumRequiredSignatures = first
	if m.Header.NumReadonlySignedAccounts, err = r.byte1(); err != nil {
		return nil, err
	}
	if m.Header.NumReadonlyUnsignedAccounts, err = r.byte1(); err != nil {
		return nil, err
	}
	nk, err := r.compact()
	if err != nil {
		return nil, err
	}
	m.AccountKeys = make([]PublicKey, nk)
	for i := range m.AccountKeys {
		if m.AccountKeys[i], err = r.key(); err != nil {
			return nil, err
		}
	}
	h, err := r.take(32)
	if err != nil {
		return nil, err
	}
	copy(m.RecentBlockhash[:], h)
	ni, err := r.compact()
	if err != nil {
		return nil, err
	}
	m.Instructions = make([]CompiledInstruction, ni)
	for i := range m.Instructions {
		ix := &m.Instructions[i]
		if ix.ProgramIDIndex, err = r.byte1(); err != nil {
			return nil, err
		}
		na, err := r.compact()
		if err != nil {
			return nil, err
		}
		acc, err := r.take(na)
		if err != nil {
			return nil, err
		}
		ix.Accounts = append([]uint8(nil), acc...)
		nd, err := r.compact()
		if err != nil {
			return nil, err
		}
		d, err := r.take(nd)
		if err != nil {
			return nil, err
		}
		ix.Data = append([]byte(nil), d...)
	}
	if m.Version == 0 {
		nl, err := r.compact()
		if err != nil {
			return nil, err
		}
		m.Lookups = make([]MessageLookup, nl)
		for i := range m.Lookups {
			l := &m.Lookups[i]
			if l.Table, err = r.key(); err != nil {
				return nil, err
			}
			nw, err := r.compact()
			if err != nil {
				return nil, err
			}
			w, err := r.take(nw)
			if err != nil {
				return nil, err
			}
			l.WritableIndexes = append([]uint8(nil), w...)
			nr, err := r.compact()
			if err != nil {
				return nil, err
			}
			ro, err := r.take(nr)
			if err != nil {
				return nil, err
			}
			l.ReadonlyIndexes = append([]uint8(nil), ro...)
		}
	}
	return m, nil
}

// Serialize writes the message bytes. These are the bytes that the signer signs.
func (m *Message) Serialize() []byte {
	var out []byte
	if m.Version == 0 {
		out = append(out, 0x80)
	}
	out = append(out, m.Header.NumRequiredSignatures, m.Header.NumReadonlySignedAccounts, m.Header.NumReadonlyUnsignedAccounts)
	out = appendCompact(out, len(m.AccountKeys))
	for _, k := range m.AccountKeys {
		out = append(out, k[:]...)
	}
	out = append(out, m.RecentBlockhash[:]...)
	out = appendCompact(out, len(m.Instructions))
	for _, ix := range m.Instructions {
		out = append(out, ix.ProgramIDIndex)
		out = appendCompact(out, len(ix.Accounts))
		out = append(out, ix.Accounts...)
		out = appendCompact(out, len(ix.Data))
		out = append(out, ix.Data...)
	}
	if m.Version == 0 {
		out = appendCompact(out, len(m.Lookups))
		for _, l := range m.Lookups {
			out = append(out, l.Table[:]...)
			out = appendCompact(out, len(l.WritableIndexes))
			out = append(out, l.WritableIndexes...)
			out = appendCompact(out, len(l.ReadonlyIndexes))
			out = append(out, l.ReadonlyIndexes...)
		}
	}
	return out
}

// Serialize writes the wire transaction.
func (t *Transaction) Serialize() []byte {
	out := appendCompact(nil, len(t.Signatures))
	for _, s := range t.Signatures {
		out = append(out, s[:]...)
	}
	return append(out, t.Message.Serialize()...)
}

// Base64 is the wire transaction in base64, the form that the RPC accepts.
func (t *Transaction) Base64() string { return base64.StdEncoding.EncodeToString(t.Serialize()) }

// ID is the first signature, which is the id of the transaction.
func (t *Transaction) ID() Signature {
	if len(t.Signatures) == 0 {
		return Signature{}
	}
	return t.Signatures[0]
}

// FeePayer is the first static key.
func (m *Message) FeePayer() PublicKey {
	if len(m.AccountKeys) == 0 {
		return PublicKey{}
	}
	return m.AccountKeys[0]
}

// Signers are the keys of the required signers.
func (m *Message) Signers() []PublicKey {
	n := int(m.Header.NumRequiredSignatures)
	if n > len(m.AccountKeys) {
		n = len(m.AccountKeys)
	}
	return m.AccountKeys[:n]
}

// IsWritable reports if the account at the full index is writable.
// The full index order is static keys, then loaded writable, then loaded readonly.
func (m *Message) IsWritable(i int, loadedWritable int) bool {
	n := len(m.AccountKeys)
	if i >= n {
		return i < n+loadedWritable
	}
	h := m.Header
	sig := int(h.NumRequiredSignatures)
	if i < sig {
		return i < sig-int(h.NumReadonlySignedAccounts)
	}
	return i < n-int(h.NumReadonlyUnsignedAccounts)
}

// ResolveKeys returns all account keys of the message, in the runtime order.
// The order is the static keys, then the writable addresses of each lookup, then the readonly addresses.
// tables gives the addresses of each table.
// A missing table or index is an error.
func (m *Message) ResolveKeys(tables map[PublicKey][]PublicKey) (keys []PublicKey, loadedWritable int, err error) {
	keys = append(keys, m.AccountKeys...)
	var w, ro []PublicKey
	for _, l := range m.Lookups {
		addrs, ok := tables[l.Table]
		if !ok {
			return nil, 0, fmt.Errorf("lookup table %s not given", l.Table)
		}
		for _, i := range l.WritableIndexes {
			if int(i) >= len(addrs) {
				return nil, 0, fmt.Errorf("lookup table %s: index %d out of range", l.Table, i)
			}
			w = append(w, addrs[i])
		}
		for _, i := range l.ReadonlyIndexes {
			if int(i) >= len(addrs) {
				return nil, 0, fmt.Errorf("lookup table %s: index %d out of range", l.Table, i)
			}
			ro = append(ro, addrs[i])
		}
	}
	keys = append(keys, w...)
	keys = append(keys, ro...)
	return keys, len(w), nil
}

type compileAcct struct {
	key              PublicKey
	signer, writable bool
	invoked          bool
}

// Compile builds an unsigned v0 transaction from instructions.
// If tables is empty and legacy is set, it builds a legacy transaction.
// The payer is first and is the only fee payer.
// All signers and writable accounts are static keys.
// The other accounts come from a given lookup table when the table holds them.
// The runtime requires this: it never looks up program ids or signers.
func Compile(payer PublicKey, ixs []Instruction, blockhash Hash, tables []LookupTable) (*Transaction, error) {
	order := []PublicKey{payer}
	acc := map[PublicKey]*compileAcct{payer: {key: payer, signer: true, writable: true}}
	add := func(k PublicKey, signer, writable, invoked bool) {
		a, ok := acc[k]
		if !ok {
			a = &compileAcct{key: k}
			acc[k] = a
			order = append(order, k)
		}
		a.signer = a.signer || signer
		a.writable = a.writable || writable
		a.invoked = a.invoked || invoked
	}
	for _, ix := range ixs {
		for _, m := range ix.Accounts {
			add(m.PubKey, m.IsSigner, m.IsWritable, false)
		}
		add(ix.ProgramID, false, false, true)
	}
	// A table can hold an account only if it is not a signer and not a called program.
	type loc struct {
		table int
		index uint8
	}
	where := map[PublicKey]loc{}
	for ti, t := range tables {
		for i, a := range t.Addresses {
			if i > 255 {
				break
			}
			if _, seen := where[a]; !seen {
				where[a] = loc{ti, uint8(i)}
			}
		}
	}
	var static, looked []*compileAcct
	for _, k := range order {
		a := acc[k]
		if _, ok := where[k]; ok && !a.signer && !a.invoked && k != payer {
			looked = append(looked, a)
			continue
		}
		static = append(static, a)
	}
	rank := func(a *compileAcct) int {
		switch {
		case a.key == payer:
			return 0
		case a.signer && a.writable:
			return 1
		case a.signer:
			return 2
		case a.writable:
			return 3
		}
		return 4
	}
	sort.SliceStable(static, func(i, j int) bool { return rank(static[i]) < rank(static[j]) })
	m := Message{Version: 0, RecentBlockhash: blockhash}
	if len(tables) == 0 {
		m.Version = LegacyVersion
	}
	for _, a := range static {
		m.AccountKeys = append(m.AccountKeys, a.key)
		switch {
		case a.signer:
			m.Header.NumRequiredSignatures++
			if !a.writable {
				m.Header.NumReadonlySignedAccounts++
			}
		case !a.writable:
			m.Header.NumReadonlyUnsignedAccounts++
		}
	}
	index := map[PublicKey]int{}
	for i, k := range m.AccountKeys {
		index[k] = i
	}
	// Lookups: for each table, writable then readonly.
	// The full index order is the writable accounts of all tables, then the readonly accounts.
	lk := make([]MessageLookup, len(tables))
	for i, t := range tables {
		lk[i].Table = t.Key
	}
	var wKeys, rKeys []PublicKey
	for ti := range tables {
		for _, a := range looked {
			if l := where[a.key]; l.table == ti {
				if a.writable {
					lk[ti].WritableIndexes = append(lk[ti].WritableIndexes, l.index)
					wKeys = append(wKeys, a.key)
				}
			}
		}
	}
	for ti := range tables {
		for _, a := range looked {
			if l := where[a.key]; l.table == ti && !a.writable {
				lk[ti].ReadonlyIndexes = append(lk[ti].ReadonlyIndexes, l.index)
				rKeys = append(rKeys, a.key)
			}
		}
	}
	n := len(m.AccountKeys)
	for i, k := range wKeys {
		index[k] = n + i
	}
	for i, k := range rKeys {
		index[k] = n + len(wKeys) + i
	}
	for _, l := range lk {
		if len(l.WritableIndexes)+len(l.ReadonlyIndexes) > 0 {
			m.Lookups = append(m.Lookups, l)
		}
	}
	if n+len(wKeys)+len(rKeys) > 256 {
		return nil, errors.New("compile: more than 256 accounts")
	}
	for _, ix := range ixs {
		c := CompiledInstruction{ProgramIDIndex: uint8(index[ix.ProgramID]), Data: append([]byte(nil), ix.Data...)}
		for _, a := range ix.Accounts {
			c.Accounts = append(c.Accounts, uint8(index[a.PubKey]))
		}
		m.Instructions = append(m.Instructions, c)
	}
	tx := &Transaction{Signatures: make([]Signature, m.Header.NumRequiredSignatures), Message: m}
	return tx, nil
}

// Decompile returns the instructions of the message, with accounts resolved through the tables.
// The inspector uses this view.
func (m *Message) Decompile(tables map[PublicKey][]PublicKey) ([]Instruction, error) {
	keys, lw, err := m.ResolveKeys(tables)
	if err != nil {
		return nil, err
	}
	sig := int(m.Header.NumRequiredSignatures)
	out := make([]Instruction, 0, len(m.Instructions))
	for i, c := range m.Instructions {
		if int(c.ProgramIDIndex) >= len(m.AccountKeys) {
			return nil, fmt.Errorf("instruction %d: program id is not a static key", i)
		}
		ix := Instruction{ProgramID: m.AccountKeys[c.ProgramIDIndex], Data: c.Data}
		for _, a := range c.Accounts {
			if int(a) >= len(keys) {
				return nil, fmt.Errorf("instruction %d: account index %d out of range", i, a)
			}
			ix.Accounts = append(ix.Accounts, AccountMeta{PubKey: keys[a], IsSigner: int(a) < sig, IsWritable: m.IsWritable(int(a), lw)})
		}
		out = append(out, ix)
	}
	return out, nil
}

// SignerIndex finds key in the required signers.
func (m *Message) SignerIndex(k PublicKey) int {
	for i, s := range m.Signers() {
		if bytes.Equal(s[:], k[:]) {
			return i
		}
	}
	return -1
}
