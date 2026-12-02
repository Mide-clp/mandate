//go:build spike

// Spike S5 (PLAN section 4), Go side. Driven by scripts/spikes/*.ts, never
// by `go test` alone: the build tag keeps it out of normal runs. It reads
// and writes JSON files of public data only (addresses, unsigned
// transactions); no key ever passes through here.
//
//	MANDATE_SPIKE_PHASE = build | check
//	MANDATE_SPIKE_IN    = path of the input JSON
//	MANDATE_SPIKE_OUT   = path to write the result JSON
//	MANDATE_SPIKE_RPC_URL (optional) = a devnet RPC; refused unless its
//	                      genesis hash is devnet's
package proposal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

const devnetGenesis = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"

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
	Blockhash        string `json:"blockhash"`
	SDKOuterBase64   string `json:"sdk_outer_base64"`
	OnChain          bool   `json:"on_chain"`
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

func devnetClient(t *testing.T) *wallet.Client {
	url := os.Getenv("MANDATE_SPIKE_RPC_URL")
	if url == "" {
		return nil
	}
	c := vault.NewClient(url, nil)
	var g string
	must(t, c.Call(context.Background(), "getGenesisHash", []any{}, &g))
	if g != devnetGenesis {
		t.Fatalf("refusing: RPC genesis %s is not devnet", g)
	}
	return c
}

func (in spikeIn) transfer(t *testing.T) (guard.Transfer, wallet.PublicKey) {
	ms := key(t, in.Multisig)
	v, _, err := squads.VaultAddress(ms, in.VaultIndex)
	must(t, err)
	return guard.Transfer{Vault: v, Mint: key(t, in.Mint), TokenProgram: key(t, in.TokenProgram), Decimals: in.Decimals,
		Amount: in.Amount, Destination: key(t, in.Destination), CreateDestinationAccount: true, Symbol: "SPIKE",
		DestinationLabel: "the spike destination"}, ms
}

func (in spikeIn) build(t *testing.T) (*wallet.Message, *Filing, FilingSpec) {
	tr, ms := in.transfer(t)
	inner, err := BuildTransferMessage(tr, MessageOptions{})
	must(t, err)
	bh, err := wallet.ParseHash(in.Blockhash)
	must(t, err)
	spec := FilingSpec{Multisig: ms, VaultIndex: in.VaultIndex, TransactionIndex: in.TransactionIndex, Agent: key(t, in.Agent), Inner: inner, Blockhash: bh}
	f, err := BuildFiling(spec)
	must(t, err)
	return inner, f, spec
}

func TestSpikeS5(t *testing.T) {
	phase := os.Getenv("MANDATE_SPIKE_PHASE")
	if phase == "" {
		t.Skip("driven by scripts/spikes")
	}
	raw, err := os.ReadFile(os.Getenv("MANDATE_SPIKE_IN"))
	must(t, err)
	var in spikeIn
	must(t, json.Unmarshal(raw, &in))
	out := map[string]any{"phase": phase}
	inner, f, spec := in.build(t)
	tr, ms := in.transfer(t)
	rpc := devnetClient(t)

	switch phase {
	case "build":
		out["inner_base64"] = base64.StdEncoding.EncodeToString(inner.Serialize())
		out["go_outer_base64"] = f.Tx.Base64()
		out["go_outer_size"] = f.Size
		out["squads_transaction"] = f.SquadsTransaction.String()
		out["squads_proposal"] = f.SquadsProposal.String()
		out["vault"] = f.Vault.String()
		out["inner_check"] = guard.CheckInner(inner, tr)
		if rpc != nil {
			out["simulation"] = guard.CheckSimulation(context.Background(), rpc, inner, tr, key(t, in.Agent))
		}
	case "check":
		gf := spec.GuardFiling(0)
		out["go_outer_check"] = guard.CheckOuter(f.Tx, inner, gf)
		sdkTx, err := wallet.DecodeTransactionBase64(in.SDKOuterBase64)
		must(t, err)
		out["sdk_outer_check"] = guard.CheckOuter(sdkTx, inner, gf)
		// Instruction data byte equality between the SDK-built and Go-built filings.
		gi, _ := f.Tx.Message.Decompile(nil)
		si, _ := sdkTx.Message.Decompile(nil)
		eq := map[string]bool{}
		for _, a := range gi {
			for _, b := range si {
				if name := squads.InstructionName(a.Data); name != "" && name == squads.InstructionName(b.Data) {
					same := string(a.Data) == string(b.Data) && len(a.Accounts) == len(b.Accounts)
					for i := range a.Accounts {
						same = same && i < len(b.Accounts) && a.Accounts[i] == b.Accounts[i]
					}
					eq[name] = same
				}
			}
		}
		out["sdk_vs_go_instruction_equal"] = eq
		// One changed account in the SDK filing's embedded message.
		tampered, _ := wallet.DecodeTransactionBase64(in.SDKOuterBase64)
		for i, ix := range tampered.Message.Instructions {
			if squads.InstructionName(ix.Data) == "vault_transaction_create" {
				a, _ := squads.DecodeVaultTransactionCreate(ix.Data)
				m, _ := squads.DecodeMessage(a.TransactionMessage)
				m.AccountKeys[len(m.AccountKeys)-2][0] ^= 0xff
				a.TransactionMessage, _ = m.Encode()
				tampered.Message.Instructions[i].Data = squads.EncodeVaultTransactionCreate(*a)
			}
		}
		out["sdk_tampered_check"] = guard.CheckOuter(tampered, inner, gf)
		if rpc != nil && in.OnChain {
			ctx := context.Background()
			tre, err := vault.ReadTreasury(ctx, rpc, ms, in.VaultIndex, key(t, in.Agent))
			must(t, err)
			out["treasury"] = tre
			st, err := vault.ReadProposal(ctx, rpc, ms, in.TransactionIndex)
			must(t, err)
			out["proposal"] = st
			var acc struct {
				Value *struct {
					Data []string `json:"data"`
				} `json:"value"`
			}
			must(t, rpc.Call(ctx, "getAccountInfo", []any{f.SquadsTransaction.String(), map[string]any{"encoding": "base64", "commitment": "confirmed"}}, &acc))
			if acc.Value == nil {
				out["stored_message"] = "vault transaction account not found"
			} else {
				b, _ := base64.StdEncoding.DecodeString(acc.Value.Data[0])
				vt, err := squads.DecodeVaultTransaction(b)
				must(t, err)
				want, _ := squads.FromWallet(inner)
				d := squads.Diff(want, &vt.Message)
				out["stored_message_equal"] = d == nil
				out["stored_creator"] = vt.Creator.String()
				if d != nil {
					out["stored_message_diff"] = d
				}
			}
		}
	default:
		t.Fatalf("phase %q", phase)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	must(t, os.WriteFile(os.Getenv("MANDATE_SPIKE_OUT"), b, 0o600))
	fmt.Println(string(b))
}
