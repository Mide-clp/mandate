package proposal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/steward/internal/guard"
	"github.com/mide-clp/steward/internal/squads"
)

// newKey is a fresh key made at test time; never a real address.
func newKey(t *testing.T) wallet.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var k wallet.PublicKey
	copy(k[:], pub)
	return k
}

func TestBuildPassesInnerAndOuter(t *testing.T) {
	ms, agent, dest := newKey(t), newKey(t), newKey(t)
	vault, _, _ := squads.VaultAddress(ms, 0)
	for _, tr := range []guard.Transfer{
		{Vault: vault, Mint: newKey(t), TokenProgram: wallet.TokenProgram, Decimals: 6, Amount: 2_500_000, Destination: dest, Symbol: "USDC"},
		{Vault: vault, Mint: newKey(t), TokenProgram: wallet.Token2022Program, Decimals: 9, Amount: 7, Destination: dest, CreateDestinationAccount: true},
		{Vault: vault, Native: true, Amount: 1_000_000_000, Destination: dest},
	} {
		inner, err := BuildTransferMessage(tr, MessageOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if r := guard.CheckInner(inner, tr); !r.OK {
			t.Fatal(r)
		}
		spec := FilingSpec{Multisig: ms, TransactionIndex: 12, Agent: agent, Inner: inner, ComputeUnitPrice: 5000, ComputeUnitLimit: 60_000}
		f, err := BuildFiling(spec)
		if err != nil {
			t.Fatal(err)
		}
		if r := guard.CheckOuter(f.Tx, inner, spec.GuardFiling(0)); !r.OK {
			t.Fatal(r)
		}
		if f.Size > MaxTransactionSize || f.Tx.Message.FeePayer() != agent || len(f.Tx.Signatures) != 1 {
			t.Fatalf("%+v", f)
		}
		// The wire form survives a round trip and the decoder sees the same.
		back, err := wallet.DecodeTransaction(f.Tx.Serialize())
		if err != nil {
			t.Fatal(err)
		}
		if r := guard.CheckOuter(back, inner, spec.GuardFiling(0)); !r.OK {
			t.Fatal(r)
		}
		if len(InnerHash(inner)) != 64 {
			t.Fatal("hash")
		}
	}
}

func TestBuildRefusesWrongVault(t *testing.T) {
	ms, agent := newKey(t), newKey(t)
	vault1, _, _ := squads.VaultAddress(ms, 1)
	inner, _ := BuildTransferMessage(guard.Transfer{Vault: vault1, Native: true, Amount: 1, Destination: newKey(t)}, MessageOptions{})
	if _, err := BuildFiling(FilingSpec{Multisig: ms, VaultIndex: 0, TransactionIndex: 1, Agent: agent, Inner: inner}); err == nil {
		t.Fatal("inner paid by vault 1 filed under vault 0")
	}
	if _, err := BuildFiling(FilingSpec{Multisig: ms, VaultIndex: 1, TransactionIndex: 1, Agent: agent, Inner: inner}); err != nil {
		t.Fatal(err)
	}
}

func TestProposerClient(t *testing.T) {
	ms, agent := newKey(t), newKey(t)
	vault, _, _ := squads.VaultAddress(ms, 0)
	inner, _ := BuildTransferMessage(guard.Transfer{Vault: vault, Native: true, Amount: 1, Destination: newKey(t)}, MessageOptions{})
	f, _ := BuildFiling(FilingSpec{Multisig: ms, TransactionIndex: 3, Agent: agent, Inner: inner})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/build":
			var req BuildRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Multisig != ms.String() || req.Creator != agent.String() {
				http.Error(w, `{"error":"bad"}`, 400)
				return
			}
			if b, _ := base64.StdEncoding.DecodeString(req.MessageBase64); string(b) != string(inner.Serialize()) {
				http.Error(w, `{"error":"message"}`, 400)
				return
			}
			_ = json.NewEncoder(w).Encode(BuildReply{TransactionBase64: f.Tx.Base64(), TransactionIndex: 3,
				SquadsTransaction: f.SquadsTransaction.String(), SquadsProposal: f.SquadsProposal.String()})
		case "/status":
			if r.URL.Query().Get("index") != "3" {
				http.Error(w, `{"error":"index"}`, 400)
				return
			}
			_, _ = w.Write([]byte(`{"status":"active","approvals":1,"rejections":0,"executed_signature":null}`))
		}
	}))
	defer srv.Close()
	p := &Proposer{BaseURL: srv.URL, HTTP: srv.Client()}
	rep, err := p.Build(context.Background(), ms, 0, agent, inner)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := rep.Transaction()
	if err != nil {
		t.Fatal(err)
	}
	if r := guard.CheckOuter(tx, inner, guard.Filing{Multisig: ms, TransactionIndex: 3, Agent: agent}); !r.OK {
		t.Fatal(r)
	}
	st, err := p.Status(context.Background(), ms, 3)
	if err != nil || st.Status != "active" || st.Approvals != 1 || st.ExecutedSignature != nil {
		t.Fatal(st, err)
	}
	if _, err := p.Status(context.Background(), ms, 4); err == nil {
		t.Fatal("error reply accepted")
	}
}
