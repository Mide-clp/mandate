package wallet

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
)

const b58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

var b58Index = func() [256]int {
	var t [256]int
	for i := range t {
		t[i] = -1
	}
	for i, c := range b58Alphabet {
		t[c] = i
	}
	return t
}()

// Base58Encode encodes bytes in the Bitcoin alphabet, which Solana uses.
func Base58Encode(b []byte) string {
	zeros := 0
	for zeros < len(b) && b[zeros] == 0 {
		zeros++
	}
	// Each byte needs at most log(256)/log(58) digits, approximately 1.37.
	digits := make([]byte, 0, len(b)*138/100+1)
	for _, c := range b[zeros:] {
		carry := int(c)
		for i := range digits {
			carry += int(digits[i]) << 8
			digits[i] = byte(carry % 58)
			carry /= 58
		}
		for carry > 0 {
			digits = append(digits, byte(carry%58))
			carry /= 58
		}
	}
	out := make([]byte, zeros+len(digits))
	for i := 0; i < zeros; i++ {
		out[i] = '1'
	}
	for i := range digits {
		out[zeros+i] = b58Alphabet[digits[len(digits)-1-i]]
	}
	return string(out)
}

// Base58Decode decodes a base58 string.
func Base58Decode(s string) ([]byte, error) {
	zeros := 0
	for zeros < len(s) && s[zeros] == '1' {
		zeros++
	}
	bytesLE := make([]byte, 0, len(s))
	for i := zeros; i < len(s); i++ {
		v := b58Index[s[i]]
		if v < 0 {
			return nil, fmt.Errorf("base58: invalid character at %d", i)
		}
		carry := v
		for j := range bytesLE {
			carry += int(bytesLE[j]) * 58
			bytesLE[j] = byte(carry)
			carry >>= 8
		}
		for carry > 0 {
			bytesLE = append(bytesLE, byte(carry))
			carry >>= 8
		}
	}
	out := make([]byte, zeros+len(bytesLE))
	for i := range bytesLE {
		out[zeros+i] = bytesLE[len(bytesLE)-1-i]
	}
	return out, nil
}

// String is the base58 address.
func (p PublicKey) String() string { return Base58Encode(p[:]) }

// IsZero reports if all bytes of the key are zero (the System program).
func (p PublicKey) IsZero() bool { return p == PublicKey{} }

// MarshalText writes the base58 address.
func (p PublicKey) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// UnmarshalText reads a base58 address.
func (p *PublicKey) UnmarshalText(b []byte) error {
	k, err := ParsePublicKey(string(b))
	if err != nil {
		return err
	}
	*p = k
	return nil
}

// ParsePublicKey reads a base58 address. The address must be exactly 32 bytes.
func ParsePublicKey(s string) (PublicKey, error) {
	b, err := Base58Decode(s)
	if err != nil {
		return PublicKey{}, err
	}
	if len(b) != 32 {
		return PublicKey{}, fmt.Errorf("public key: %d bytes, want 32", len(b))
	}
	var k PublicKey
	copy(k[:], b)
	return k, nil
}

// MustKey parses a constant address. It panics on a bad address.
// Use it only for constants.
func MustKey(s string) PublicKey {
	k, err := ParsePublicKey(s)
	if err != nil {
		panic(err)
	}
	return k
}

// String is the base58 signature, which is the transaction id.
func (s Signature) String() string { return Base58Encode(s[:]) }

// IsZero reports an empty signature slot.
func (s Signature) IsZero() bool { return s == Signature{} }

// ParseSignature reads a base58 signature.
func ParseSignature(s string) (Signature, error) {
	b, err := Base58Decode(s)
	if err != nil {
		return Signature{}, err
	}
	if len(b) != 64 {
		return Signature{}, fmt.Errorf("signature: %d bytes, want 64", len(b))
	}
	var g Signature
	copy(g[:], b)
	return g, nil
}

// String is the base58 blockhash.
func (h Hash) String() string { return Base58Encode(h[:]) }

// ParseHash reads a base58 blockhash.
func ParseHash(s string) (Hash, error) {
	b, err := Base58Decode(s)
	if err != nil {
		return Hash{}, err
	}
	if len(b) != 32 {
		return Hash{}, fmt.Errorf("hash: %d bytes, want 32", len(b))
	}
	var h Hash
	copy(h[:], b)
	return h, nil
}

// Program ids that the inspector and the builders use.
var (
	SystemProgram        = PublicKey{}
	ComputeBudgetProgram = MustKey("ComputeBudget111111111111111111111111111111")
	TokenProgram         = MustKey("TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA")
	Token2022Program     = MustKey("TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb")
	AssociatedTokenProg  = MustKey("ATokenGPvbdGVxr1b2hvZbsiqW5xWH25efTNsLJA8knL")
	// JupiterV6 is the aggregator program that the Swap v2 build and order transactions call.
	// The value comes from a recorded live build.
	JupiterV6 = MustKey("JUP6LkbZbjS1jKKwapdHNy74zcZ3tLUZoi5QNyVTaV4")
	// WrappedSOL is the native mint.
	WrappedSOL = MustKey("So11111111111111111111111111111111111111112")
	// MemoProgram is the current SPL Memo program.
	// The SPL docs call it Memo v2. The interface crate of solana-program/memo calls it v3.
	// Memo1UhkJ... is the old v1.
	// It checks that the data is UTF-8 and that each given account signed the transaction.
	MemoProgram = MustKey("MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr")
	// SquadsV4Program is the Squads v4 multisig program.
	// Source: declare_id! in Squads-Protocol/v4 programs/squads_multisig_program/src/lib.rs.
	SquadsV4Program = MustKey("SQDS4ep65T869zMMBKyuUq6aD6EgTu8psMjkvj52pCf")
)

// Ed25519 field arithmetic for the off-curve test of a program derived address.
// The test uses curve25519 point decompression.
var (
	fieldP = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	fieldD = func() *big.Int {
		d := new(big.Int).Mul(big.NewInt(-121665), new(big.Int).ModInverse(big.NewInt(121666), fieldP))
		return d.Mod(d, fieldP)
	}()
	fieldI = new(big.Int).Exp(big.NewInt(2), new(big.Int).Rsh(new(big.Int).Sub(fieldP, big.NewInt(1)), 2), fieldP)
)

// OnCurve reports if 32 bytes decompress to an Ed25519 point.
func OnCurve(k [32]byte) bool {
	var be [32]byte
	for i := range k {
		be[31-i] = k[i]
	}
	sign := be[0] >> 7
	be[0] &= 0x7f
	y := new(big.Int).SetBytes(be[:])
	if y.Cmp(fieldP) >= 0 {
		return false
	}
	yy := new(big.Int).Mod(new(big.Int).Mul(y, y), fieldP)
	u := new(big.Int).Mod(new(big.Int).Sub(yy, big.NewInt(1)), fieldP)
	v := new(big.Int).Mod(new(big.Int).Add(new(big.Int).Mul(fieldD, yy), big.NewInt(1)), fieldP)
	xx := new(big.Int).Mod(new(big.Int).Mul(u, new(big.Int).ModInverse(v, fieldP)), fieldP)
	x := new(big.Int).Exp(xx, new(big.Int).Rsh(new(big.Int).Add(fieldP, big.NewInt(3)), 3), fieldP)
	x2 := new(big.Int).Mod(new(big.Int).Mul(x, x), fieldP)
	if x2.Cmp(xx) != 0 {
		neg := new(big.Int).Mod(new(big.Int).Neg(xx), fieldP)
		if x2.Cmp(neg) != 0 {
			return false
		}
		x.Mod(x.Mul(x, fieldI), fieldP)
	}
	return !(x.Sign() == 0 && sign == 1)
}

// FindProgramAddress derives a program address and its bump.
func FindProgramAddress(seeds [][]byte, program PublicKey) (PublicKey, uint8, error) {
	for _, s := range seeds {
		if len(s) > 32 {
			return PublicKey{}, 0, errors.New("pda: seed longer than 32 bytes")
		}
	}
	for bump := 255; bump >= 0; bump-- {
		h := sha256.New()
		for _, s := range seeds {
			h.Write(s)
		}
		h.Write([]byte{byte(bump)})
		h.Write(program[:])
		h.Write([]byte("ProgramDerivedAddress"))
		var k PublicKey
		copy(k[:], h.Sum(nil))
		if !OnCurve(k) {
			return k, uint8(bump), nil
		}
	}
	return PublicKey{}, 0, errors.New("pda: no viable bump")
}

// AssociatedTokenAddress is the associated token account of the owner for the mint.
// The token program is SPL Token or Token-2022.
func AssociatedTokenAddress(owner, mint, tokenProgram PublicKey) (PublicKey, error) {
	k, _, err := FindProgramAddress([][]byte{owner[:], tokenProgram[:], mint[:]}, AssociatedTokenProg)
	return k, err
}
