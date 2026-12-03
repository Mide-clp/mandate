//go:build spike

// Spikes S2/S5 and the proposal path test, Go side. Driven by
// scripts/spikes/squads-local.ts against the local test validator
// (scripts/spikes/validator), never by `go test` alone: the build tag keeps
// it out of normal runs. Inputs and outputs are JSON files of public data;
// the agent's ephemeral secret arrives only in the environment of this
// process (MANDATE_SPIKE_AGENT_SECRET) and is never written anywhere.
//
//	MANDATE_SPIKE_PHASE   = inner | file | status
//	MANDATE_SPIKE_IN      = input JSON path
//	MANDATE_SPIKE_OUT     = result JSON path
//	MANDATE_SPIKE_RPC_URL = the local validator (loopback only; refused if
//	                        its genesis is mainnet, devnet or testnet)
//
// TestSpikeMainnetRead is separate and read-only: see its comment.
package proposal

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

var publicGenesis = map[string]string{
	"5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": "mainnet",
	"EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG": "devnet",
	"4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": "testnet",
}

type spikeIn struct {
	Multisig         string `json:"multisig"`
	VaultIndex       uint8  `json:"vault_index"`
	Agent            string `json:"agent"`
	Mint             string `json:"mint"`
	TokenProgram     string `json:"token_program"`
	Decimals         uint8  `json:"decimals"`
	Amount           uint64 `json:"amount"`
	Destination      string `json:"destination"`
	TransactionIndex uint64 `json:"transaction_index"`
	SDKOuterBase64   string `json:"sdk_outer_base64"`
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func key(t *testing.T, s string) wallet.PublicKey {
	k, err := wallet.ParsePublicKey(s)
	must(t, err)
	return k
}

// localClient refuses anything but a loopback validator with a private
// genesis.
func localClient(t *testing.T) *wallet.Client {
	raw := os.Getenv("MANDATE_SPIKE_RPC_URL")
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatal("refusing: MANDATE_SPIKE_RPC_URL must be a loopback validator")
	}
	c := vault.NewClient(raw, nil)
	var g string
	must(t, c.Call(context.Background(), "getGenesisHash", []any{}, &g))
	if n, ok := publicGenesis[g]; ok {
		t.Fatalf("refusing: this RPC is %s", n)
	}
	return c
}

// memSigner is an in-memory wallet.TxSigner for the spike's ephemeral
// agent key: the same interface the core gives a team's unsealed key.
type memSigner struct {
	priv ed25519.PrivateKey
	pub  wallet.PublicKey
}

func (s *memSigner) PublicKey() wallet.PublicKey { return s.pub }
func (s *memSigner) SignTransaction(tx *wallet.Transaction) (wallet.Signature, error) {
	i := tx.Message.SignerIndex(s.pub)
	if i < 0 {
		return wallet.Signature{}, errors.New("not a signer")
	}
	var sig wallet.Signature
	copy(sig[:], ed25519.Sign(s.priv, tx.Message.Serialize()))
	tx.Signatures[i] = sig
	return sig, nil
}

func agentFromEnv(t *testing.T) *memSigner {
	b, err := base64.StdEncoding.DecodeString(os.Getenv("MANDATE_SPIKE_AGENT_SECRET"))
	if err != nil || len(b) != ed25519.PrivateKeySize {
		t.Fatal("MANDATE_SPIKE_AGENT_SECRET is not a 64 byte key")
	}
	s := &memSigner{priv: ed25519.PrivateKey(b)}
	copy(s.pub[:], b[32:])
	return s
}

func (in spikeIn) transfer(t *testing.T) (guard.Transfer, wallet.PublicKey) {
	ms := key(t, in.Multisig)
	v, _, err := squads.VaultAddress(ms, in.VaultIndex)
	must(t, err)
	return guard.Transfer{Vault: v, Mint: key(t, in.Mint), TokenProgram: key(t, in.TokenProgram), Decimals: in.Decimals,
		Amount: in.Amount, Destination: key(t, in.Destination), CreateDestinationAccount: true, Symbol: "SPIKE",
		DestinationLabel: "the trading account"}, ms
}

func confirm(ctx context.Context, c *wallet.Client, sig wallet.Signature) (string, error) {
	for i := 0; i < 60; i++ {
		st, err := c.GetSignatureStatuses(ctx, []wallet.Signature{sig})
		if err == nil && len(st) == 1 && st[0] != nil {
			if st[0].Failed() {
				return "failed", fmt.Errorf("landed with error %s", st[0].Err)
			}
			if st[0].Landed() {
				return st[0].ConfirmationStatus, nil
			}
		}
		time.Sleep(time.Second)
	}
	return "", errors.New("not confirmed in 60 s")
}

func TestSpike(t *testing.T) {
	phase := os.Getenv("MANDATE_SPIKE_PHASE")
	if phase == "" {
		t.Skip("driven by scripts/spikes/squads-local.ts")
	}
	raw, err := os.ReadFile(os.Getenv("MANDATE_SPIKE_IN"))
	must(t, err)
	var in spikeIn
	must(t, json.Unmarshal(raw, &in))
	ctx := context.Background()
	rpc := localClient(t)
	tr, ms := in.transfer(t)
	agent := key(t, in.Agent)
	out := map[string]any{"phase": phase}

	switch phase {
	case "inner":
		inner, err := BuildTransferMessage(tr, MessageOptions{})
		must(t, err)
		out["inner_base64"] = base64.StdEncoding.EncodeToString(inner.Serialize())
		out["inner_check"] = guard.CheckInner(inner, tr)
	case "file":
		// Read the multisig as the core would, and take the next index.
		tre, err := vault.ReadTreasury(ctx, rpc, ms, in.VaultIndex, agent)
		must(t, err)
		out["treasury_status"], out["agent_permissions"], out["threshold"], out["members"] = tre.Status, tre.AgentPermissions, tre.Threshold, len(tre.Members)
		idx := tre.TransactionIndex + 1
		out["transaction_index"] = idx
		inner, err := BuildTransferMessage(tr, MessageOptions{})
		must(t, err)
		bh, _, err := rpc.GetLatestBlockhash(ctx)
		must(t, err)
		spec := FilingSpec{Multisig: ms, VaultIndex: in.VaultIndex, TransactionIndex: idx, Agent: agent, Inner: inner, Blockhash: bh}
		f, err := BuildFiling(spec)
		must(t, err)
		out["filing_size"] = f.Size
		out["squads_transaction"], out["squads_proposal"] = f.SquadsTransaction.String(), f.SquadsProposal.String()
		// The four checks; the price is a stand-in here (the core supplies
		// CoinGecko's). The simulation runs on the validator.
		amount := guard.TokenAmount(in.Amount, in.Decimals)
		results := guard.Run(ctx, guard.Input{Transfer: tr, Inner: inner, Outer: f.Tx, Filing: spec.GuardFiling(0), Sim: rpc,
			Price: guard.PriceInput{Amount: in.Amount, Decimals: in.Decimals, Symbol: "SPIKE", PriceUSD: 0.48, SellUSD: amount * 0.48}})
		out["checks"] = results
		if !guard.AllOK(results) {
			break
		}
		// S5: the SDK-built filing (from the proposer, same index) carries
		// exactly the inner message, as decoded in Go.
		if in.SDKOuterBase64 != "" {
			sdkTx, err := wallet.DecodeTransactionBase64(in.SDKOuterBase64)
			must(t, err)
			out["s5_sdk_outer_check"] = guard.CheckOuter(sdkTx, inner, spec.GuardFiling(0))
			gi, _ := f.Tx.Message.Decompile(nil)
			si, _ := sdkTx.Message.Decompile(nil)
			eq := map[string]bool{}
			for _, a := range gi {
				for _, b := range si {
					if n := squads.InstructionName(a.Data); n != "" && n == squads.InstructionName(b.Data) {
						same := string(a.Data) == string(b.Data) && len(a.Accounts) == len(b.Accounts)
						for i := range a.Accounts {
							same = same && a.Accounts[i] == b.Accounts[i]
						}
						eq[n] = same
					}
				}
			}
			out["s5_sdk_vs_go_instruction_equal"] = eq
		}
		// Sign through the production path (outer check again, then sign).
		signed, r, err := SignFiling(f, inner, spec, 0, agentFromEnv(t))
		out["sign_check"] = r
		must(t, err)
		sig, err := rpc.SendTransaction(ctx, signed.Serialize())
		must(t, err)
		out["filing_signature"] = sig.String()
		cs, err := confirm(ctx, rpc, sig)
		out["filing_confirmation"] = cs
		must(t, err)
		// The stored vault transaction holds exactly the inner message.
		var acc struct {
			Value *struct {
				Data []string `json:"data"`
			} `json:"value"`
		}
		must(t, rpc.Call(ctx, "getAccountInfo", []any{f.SquadsTransaction.String(), map[string]any{"encoding": "base64", "commitment": "confirmed"}}, &acc))
		if acc.Value == nil {
			t.Fatal("vault transaction account not found after filing")
		}
		b, _ := base64.StdEncoding.DecodeString(acc.Value.Data[0])
		vt, err := squads.DecodeVaultTransaction(b)
		must(t, err)
		want, _ := squads.FromWallet(inner)
		d := squads.Diff(want, &vt.Message)
		out["stored_message_equal"] = d == nil
		out["stored_creator_is_agent"] = vt.Creator == agent
		st, err := vault.ReadProposal(ctx, rpc, ms, idx)
		must(t, err)
		out["proposal_status_after_filing"] = st.Status
	case "status":
		st, err := vault.ReadProposal(ctx, rpc, ms, in.TransactionIndex)
		must(t, err)
		out["proposal_status"], out["approvals"], out["rejections"] = st.Status, st.Approvals, st.Rejections
		bal, err := vault.ReadBalances(ctx, rpc, tr.Destination)
		must(t, err)
		for _, tb := range bal.Tokens {
			if tb.Mint == in.Mint {
				out["destination_amount"] = tb.Amount
			}
		}
		out["planned_amount"] = in.Amount
	default:
		t.Fatalf("phase %q", phase)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	must(t, os.WriteFile(os.Getenv("MANDATE_SPIKE_OUT"), b, 0o600))
	fmt.Println(string(b))
}

// TestSpikeMainnetRead decodes the demo team's multisig from mainnet with
// one getAccountInfo, read-only. The address is read from
// MANDATE_SPIKE_MULTISIG_FILE and the RPC URL from
// MANDATE_SPIKE_MAINNET_RPC_FILE (or the public RPC); neither is printed.
// Only the threshold, member count and permission bits are printed.
func TestSpikeMainnetRead(t *testing.T) {
	path := os.Getenv("MANDATE_SPIKE_MULTISIG_FILE")
	if path == "" {
		t.Skip("set MANDATE_SPIKE_MULTISIG_FILE")
	}
	b, err := os.ReadFile(path)
	must(t, err)
	ms, err := wallet.ParsePublicKey(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal("the multisig file does not hold an address")
	}
	rpcURL := "https://api.mainnet-beta.solana.com"
	if p := os.Getenv("MANDATE_SPIKE_MAINNET_RPC_FILE"); p != "" {
		if u, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(u)) != "" {
			rpcURL = strings.TrimSpace(string(u))
		}
	}
	tre, err := vault.ReadTreasury(context.Background(), vault.NewClient(rpcURL, nil), ms, 0, wallet.PublicKey{})
	if err != nil {
		t.Fatal("read failed") // the error could carry the URL
	}
	masks := []uint8{}
	for _, m := range tre.Members {
		masks = append(masks, m.Mask)
	}
	fmt.Printf("mainnet multisig: status=%s threshold=%d members=%d voters=%d permission_masks=%v slot=%d\n",
		tre.Status, tre.Threshold, len(tre.Members), tre.Signers, masks, tre.Slot)
}
