package filing

import (
	"errors"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/proposal"
)

// agentSigner adapts an opened keystore.AgentKey to proposal.Signer
// (wallet.TxSigner). It lives only for one filing and prints as its public
// key (the embedded AgentKey does).
type agentSigner struct {
	key keystore.AgentKey
	pub wallet.PublicKey
}

// AgentSigner wraps a team's opened agent key as the signer the proposal
// path takes.
func AgentSigner(k keystore.AgentKey) (proposal.Signer, error) {
	pub, err := wallet.ParsePublicKey(k.Public())
	if err != nil {
		return nil, errors.New("filing: the agent key is not usable")
	}
	return agentSigner{key: k, pub: pub}, nil
}

func (a agentSigner) PublicKey() wallet.PublicKey { return a.pub }

func (a agentSigner) String() string { return a.key.String() }

// SignTransaction puts the agent's signature in its slot.
func (a agentSigner) SignTransaction(tx *wallet.Transaction) (wallet.Signature, error) {
	i := tx.Message.SignerIndex(a.pub)
	if i < 0 {
		return wallet.Signature{}, errors.New("filing: the agent key is not a required signer of this transaction")
	}
	need := int(tx.Message.Header.NumRequiredSignatures)
	for len(tx.Signatures) < need {
		tx.Signatures = append(tx.Signatures, wallet.Signature{})
	}
	b := a.key.Sign(tx.Message.Serialize())
	if len(b) != len(wallet.Signature{}) {
		return wallet.Signature{}, errors.New("filing: the agent key could not sign")
	}
	var sig wallet.Signature
	copy(sig[:], b)
	tx.Signatures[i] = sig
	return sig, nil
}
