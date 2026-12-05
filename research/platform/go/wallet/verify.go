package wallet

import (
	"crypto/ed25519"
	"fmt"
)

// Verify checks every required signature of a transaction.
func Verify(tx *Transaction) error {
	msg := tx.Message.Serialize()
	for i, k := range tx.Message.Signers() {
		if i >= len(tx.Signatures) || !ed25519.Verify(ed25519.PublicKey(k[:]), msg, tx.Signatures[i][:]) {
			return fmt.Errorf("signature %d (%s) does not verify", i, k)
		}
	}
	return nil
}
