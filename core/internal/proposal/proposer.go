package proposal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Proposer is the client for the proposer sidecar (port 7070 on the
// compose network). Its /build reply is untrusted: the outer check
// (guard.CheckOuter) runs on it like on any filing.
type Proposer struct {
	BaseURL string
	HTTP    *http.Client
}

// BuildRequest is POST /build's body.
type BuildRequest struct {
	Multisig      string `json:"multisig"`
	VaultIndex    uint8  `json:"vault_index"`
	Creator       string `json:"creator"`
	MessageBase64 string `json:"message_base64"`
	// Split asks for two transactions: transaction_base64 then only
	// creates the vault transaction, propose_transaction_base64 only
	// creates the proposal.
	Split bool `json:"split,omitempty"`
}

// BuildReply is POST /build's reply.
type BuildReply struct {
	TransactionBase64        string `json:"transaction_base64"`
	ProposeTransactionBase64 string `json:"propose_transaction_base64,omitempty"`
	TransactionIndex         uint64 `json:"transaction_index"`
	SquadsTransaction        string `json:"squads_transaction"`
	SquadsProposal           string `json:"squads_proposal"`
}

// Transaction decodes the unsigned filing.
func (r *BuildReply) Transaction() (*wallet.Transaction, error) {
	return wallet.DecodeTransactionBase64(r.TransactionBase64)
}

// ProposeTransaction decodes a split filing's second transaction; nil
// when the filing is one transaction.
func (r *BuildReply) ProposeTransaction() (*wallet.Transaction, error) {
	if r.ProposeTransactionBase64 == "" {
		return nil, nil
	}
	return wallet.DecodeTransactionBase64(r.ProposeTransactionBase64)
}

// StatusReply is GET /status's reply.
type StatusReply struct {
	Status            string  `json:"status"`
	Approvals         int     `json:"approvals"`
	Rejections        int     `json:"rejections"`
	ExecutedSignature *string `json:"executed_signature"`
	// Approved lists the members who approved, in Squads' order, when the
	// sidecar reads them; each new one is recorded as a signature.
	Approved []string `json:"approved,omitempty"`
	// ExecutedBy is the member who carried it out, when the sidecar reads it.
	ExecutedBy *string `json:"executed_by,omitempty"`
}

func (p *Proposer) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (p *Proposer) do(req *http.Request, out any) error {
	resp, err := p.client().Do(req)
	if err != nil {
		return fmt.Errorf("proposer: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("proposer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error    string `json:"error"`
			Sentence string `json:"sentence"`
		}
		_ = json.Unmarshal(b, &e)
		return fmt.Errorf("proposer: http %d: %s %s", resp.StatusCode, e.Error, e.Sentence)
	}
	return json.Unmarshal(b, out)
}

// Build asks the sidecar for an unsigned filing of the inner message.
func (p *Proposer) Build(ctx context.Context, multisig wallet.PublicKey, vaultIndex uint8, creator wallet.PublicKey, inner *wallet.Message) (*BuildReply, error) {
	return p.build(ctx, multisig, vaultIndex, creator, inner, false)
}

// BuildSplit asks the sidecar for a filing in two transactions (create,
// then propose).
func (p *Proposer) BuildSplit(ctx context.Context, multisig wallet.PublicKey, vaultIndex uint8, creator wallet.PublicKey, inner *wallet.Message) (*BuildReply, error) {
	return p.build(ctx, multisig, vaultIndex, creator, inner, true)
}

func (p *Proposer) build(ctx context.Context, multisig wallet.PublicKey, vaultIndex uint8, creator wallet.PublicKey, inner *wallet.Message, split bool) (*BuildReply, error) {
	body, _ := json.Marshal(BuildRequest{Multisig: multisig.String(), VaultIndex: vaultIndex, Creator: creator.String(),
		MessageBase64: base64.StdEncoding.EncodeToString(inner.Serialize()), Split: split})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/build", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var out BuildReply
	return &out, p.do(req, &out)
}

// Status reads a proposal's state through the sidecar.
func (p *Proposer) Status(ctx context.Context, multisig wallet.PublicKey, index uint64) (*StatusReply, error) {
	q := url.Values{"multisig": {multisig.String()}, "index": {strconv.FormatUint(index, 10)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BaseURL+"/status?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var out StatusReply
	return &out, p.do(req, &out)
}
