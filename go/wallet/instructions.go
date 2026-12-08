package wallet

import "encoding/binary"

// Instruction builders for the executor.
// They cover the compute budget, the sweep, the rent reclaim and the test swap of the devnet drill.
// Jupiter builds the real swap.

// SetComputeUnitLimit is ComputeBudget instruction 2.
func SetComputeUnitLimit(units uint32) Instruction {
	d := make([]byte, 5)
	d[0] = 2
	binary.LittleEndian.PutUint32(d[1:], units)
	return Instruction{ProgramID: ComputeBudgetProgram, Data: d}
}

// SetComputeUnitPrice is ComputeBudget instruction 3. The unit is microlamports per CU.
func SetComputeUnitPrice(microLamports uint64) Instruction {
	d := make([]byte, 9)
	d[0] = 3
	binary.LittleEndian.PutUint64(d[1:], microLamports)
	return Instruction{ProgramID: ComputeBudgetProgram, Data: d}
}

// SystemTransfer moves lamports from a signer.
func SystemTransfer(from, to PublicKey, lamports uint64) Instruction {
	d := make([]byte, 12)
	binary.LittleEndian.PutUint32(d, 2)
	binary.LittleEndian.PutUint64(d[4:], lamports)
	return Instruction{ProgramID: SystemProgram, Data: d, Accounts: []AccountMeta{
		{PubKey: from, IsSigner: true, IsWritable: true}, {PubKey: to, IsWritable: true}}}
}

// CreateATAIdempotent makes the associated token account of owner for mint, if it does not exist.
// payer pays for it.
func CreateATAIdempotent(payer, owner, mint, tokenProgram PublicKey) (Instruction, PublicKey, error) {
	ata, err := AssociatedTokenAddress(owner, mint, tokenProgram)
	if err != nil {
		return Instruction{}, PublicKey{}, err
	}
	return Instruction{ProgramID: AssociatedTokenProg, Data: []byte{1}, Accounts: []AccountMeta{
		{PubKey: payer, IsSigner: true, IsWritable: true}, {PubKey: ata, IsWritable: true}, {PubKey: owner},
		{PubKey: mint}, {PubKey: SystemProgram}, {PubKey: tokenProgram}}}, ata, nil
}

// TransferChecked moves raw token units from an account of the signer.
func TransferChecked(tokenProgram, source, mint, dest, owner PublicKey, raw uint64, decimals uint8) Instruction {
	d := make([]byte, 10)
	d[0] = tokTransferChecked
	binary.LittleEndian.PutUint64(d[1:], raw)
	d[9] = decimals
	return Instruction{ProgramID: tokenProgram, Data: d, Accounts: []AccountMeta{
		{PubKey: source, IsWritable: true}, {PubKey: mint}, {PubKey: dest, IsWritable: true}, {PubKey: owner, IsSigner: true}}}
}

// CloseAccount closes an empty token account and sends its rent to dest.
func CloseAccount(tokenProgram, account, dest, owner PublicKey) Instruction {
	return Instruction{ProgramID: tokenProgram, Data: []byte{tokCloseAccount}, Accounts: []AccountMeta{
		{PubKey: account, IsWritable: true}, {PubKey: dest, IsWritable: true}, {PubKey: owner, IsSigner: true}}}
}

// Memo is an SPL Memo instruction.
// data is the raw bytes of the memo. The program accepts only UTF-8.
// signer is the one read-only signer that the program verifies.
func Memo(signer PublicKey, data []byte) Instruction {
	return Instruction{ProgramID: MemoProgram, Data: append([]byte(nil), data...), Accounts: []AccountMeta{
		{PubKey: signer, IsSigner: true}}}
}

// SyncNative updates the amount of a wSOL account after a lamport transfer.
func SyncNative(tokenProgram, account PublicKey) Instruction {
	return Instruction{ProgramID: tokenProgram, Data: []byte{tokSyncNative}, Accounts: []AccountMeta{{PubKey: account, IsWritable: true}}}
}
