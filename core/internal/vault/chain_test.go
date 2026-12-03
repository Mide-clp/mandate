package vault

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/squads"
)

// k is a placeholder key of 32 equal bytes; never a real address.
func k(b byte) wallet.PublicKey {
	var p wallet.PublicKey
	for i := range p {
		p[i] = b
	}
	return p
}

// fakeChain answers JSON-RPC from a table of accounts and balances.
type fakeChain struct {
	accounts map[string]struct {
		owner wallet.PublicKey
		data  []byte
	}
	lamports map[string]uint64
	tokens   map[string][]string // program -> raw JSON items
	slot     uint64
	calls    []string
}

func newFake() *fakeChain {
	return &fakeChain{accounts: map[string]struct {
		owner wallet.PublicKey
		data  []byte
	}{}, lamports: map[string]uint64{}, tokens: map[string][]string{}, slot: 4242}
}

func (f *fakeChain) put(key, owner wallet.PublicKey, data []byte) {
	f.accounts[key.String()] = struct {
		owner wallet.PublicKey
		data  []byte
	}{owner, data}
}

func (f *fakeChain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var req struct {
		ID     int64             `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	_ = json.Unmarshal(b, &req)
	f.calls = append(f.calls, req.Method)
	var first string
	_ = json.Unmarshal(req.Params[0], &first)
	ctx := fmt.Sprintf(`{"slot":%d}`, f.slot)
	var result string
	switch req.Method {
	case "getAccountInfo":
		a, ok := f.accounts[first]
		if !ok {
			result = fmt.Sprintf(`{"context":%s,"value":null}`, ctx)
		} else {
			result = fmt.Sprintf(`{"context":%s,"value":{"owner":%q,"lamports":1,"data":[%q,"base64"],"executable":false}}`,
				ctx, a.owner.String(), base64.StdEncoding.EncodeToString(a.data))
		}
	case "getBalance":
		result = fmt.Sprintf(`{"context":%s,"value":%d}`, ctx, f.lamports[first])
	case "getTokenAccountsByOwner":
		var filt struct {
			ProgramID string `json:"programId"`
		}
		_ = json.Unmarshal(req.Params[1], &filt)
		result = fmt.Sprintf(`{"context":%s,"value":[%s]}`, ctx, strings.Join(f.tokens[filt.ProgramID], ","))
	default:
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"no"}}`, req.ID)
		return
	}
	fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, req.ID, result)
}

func tokenItem(acct, mint, owner wallet.PublicKey, amount string, dec int) string {
	return fmt.Sprintf(`{"pubkey":%q,"account":{"data":{"parsed":{"info":{"mint":%q,"owner":%q,"tokenAmount":{"amount":%q,"decimals":%d}}}}}}`,
		acct.String(), mint.String(), owner.String(), amount, dec)
}

func serve(t *testing.T, f *fakeChain) Caller {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, srv.Client())
}

func multisigWith(members ...squads.Member) []byte {
	return squads.EncodeMultisig(&squads.Multisig{CreateKey: k(90), Threshold: 2, TransactionIndex: 3, Bump: 255, Members: members})
}

func TestReadTreasuryStatuses(t *testing.T) {
	ms, agent := k(1), k(9)
	signers := []squads.Member{{Key: k(2), Permissions: 7}, {Key: k(3), Permissions: 7}, {Key: k(4), Permissions: 7}}
	cases := []struct {
		name     string
		agentMsk *uint8
		agent    wallet.PublicKey
		status   string
		warn     string
	}{
		{"propose only", ptr(squads.PermInitiate), agent, StatusOK, ""},
		{"no key mounted", ptr(squads.PermInitiate), wallet.PublicKey{}, StatusOK, ""},
		{"not a member", nil, agent, StatusAgentNotMember, "not a member"},
		{"can vote", ptr(squads.PermInitiate | squads.PermVote), agent, StatusOK, "can also vote. Mandate will still only propose."},
		{"can vote and execute", ptr(7), agent, StatusOK, "can also vote and execute. Mandate will still only propose."},
		{"vote without initiate", ptr(squads.PermVote), agent, StatusAgentNotMember, "cannot propose"},
		{"no initiate", ptr(0), agent, StatusAgentNotMember, "cannot propose"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			mem := append([]squads.Member{}, signers...)
			if c.agentMsk != nil {
				mem = append(mem, squads.Member{Key: agent, Permissions: *c.agentMsk})
			}
			f.put(ms, squads.ProgramID, multisigWith(mem...))
			tr, err := ReadTreasury(context.Background(), serve(t, f), ms, 0, c.agent)
			if err != nil {
				t.Fatal(err)
			}
			if tr.Status != c.status {
				t.Fatalf("status %s want %s", tr.Status, c.status)
			}
			if c.warn == "" && tr.Warning != nil {
				t.Fatalf("unexpected warning %q", *tr.Warning)
			}
			if c.warn != "" && (tr.Warning == nil || !strings.Contains(*tr.Warning, c.warn)) {
				t.Fatalf("warning %v want %q", tr.Warning, c.warn)
			}
			v, _, _ := squads.VaultAddress(ms, 0)
			voters := 3
			if c.agentMsk != nil && *c.agentMsk&squads.PermVote != 0 {
				voters = 4
			}
			if tr.Vault != v.String() || tr.Threshold != 2 || tr.Signers != voters || tr.Slot != 4242 || tr.TransactionIndex != 3 {
				t.Fatalf("vault %s threshold %d signers %d slot %d index %d", tr.Vault, tr.Threshold, tr.Signers, tr.Slot, tr.TransactionIndex)
			}
			if len(tr.Raw) != 1 || tr.Raw[0].Reconstructed || !strings.Contains(string(tr.Raw[0].Body), `"jsonrpc":"2.0"`) {
				t.Fatalf("raw %+v", tr.Raw)
			}
		})
	}
}

func ptr(v uint8) *uint8 { return &v }

func TestReadTreasuryNotFound(t *testing.T) {
	f := newFake()
	tr, err := ReadTreasury(context.Background(), serve(t, f), k(1), 0, k(9))
	if err != nil || tr.Status != StatusNotFound {
		t.Fatal(tr, err)
	}
	f.put(k(1), wallet.SystemProgram, []byte{1, 2, 3})
	tr, err = ReadTreasury(context.Background(), serve(t, f), k(1), 0, k(9))
	if err != nil || tr.Status != StatusNotFound || !strings.Contains(*tr.Warning, "not a Squads multisig") {
		t.Fatal(tr, err)
	}
}

func TestReadBalancesBothPrograms(t *testing.T) {
	f := newFake()
	owner := k(5)
	f.lamports[owner.String()] = 2_500_000_000
	f.tokens[wallet.TokenProgram.String()] = []string{tokenItem(k(6), k(7), owner, "41000000000", 9), tokenItem(k(8), k(10), owner, "0", 6)}
	f.tokens[wallet.Token2022Program.String()] = []string{tokenItem(k(11), k(12), owner, "18446744073709551615", 2)}
	b, err := ReadBalances(context.Background(), serve(t, f), owner)
	if err != nil {
		t.Fatal(err)
	}
	if b.Lamports != 2_500_000_000 || b.Slot != 4242 || len(b.Tokens) != 3 || len(b.NonZero()) != 2 {
		t.Fatalf("%+v", b)
	}
	if b.Tokens[2].Program != "token-2022" || b.Tokens[2].Amount != 18446744073709551615 {
		t.Fatalf("%+v", b.Tokens[2])
	}
	if len(b.Raw) != 3 || !strings.Contains(string(b.Raw[2].Params), wallet.Token2022Program.String()) ||
		!strings.Contains(string(b.Raw[1].Params), "minContextSlot") {
		t.Fatalf("raw %+v", b.Raw)
	}
}

func mintData(mintAuth, freeze *wallet.PublicKey, supply uint64, dec uint8) []byte {
	d := make([]byte, mintLen)
	if mintAuth != nil {
		binary.LittleEndian.PutUint32(d[0:], 1)
		copy(d[4:36], mintAuth[:])
	}
	binary.LittleEndian.PutUint64(d[36:], supply)
	d[44], d[45] = dec, 1
	if freeze != nil {
		binary.LittleEndian.PutUint32(d[46:], 1)
		copy(d[50:82], freeze[:])
	}
	return d
}

func TestReadMint(t *testing.T) {
	f := newFake()
	a := k(20)
	f.put(k(21), wallet.TokenProgram, mintData(nil, nil, 1_000_000, 6))
	f.put(k(22), wallet.TokenProgram, mintData(&a, &a, 5, 9))
	// Token-2022 with a transfer hook and metadata pointer.
	d := mintData(nil, &a, 7, 0)
	d = append(d, make([]byte, accountTypeAt-mintLen)...)
	d = append(d, accountTypeMint)
	d = binary.LittleEndian.AppendUint16(d, 14)
	d = binary.LittleEndian.AppendUint16(d, 64)
	d = append(d, make([]byte, 64)...)
	d = binary.LittleEndian.AppendUint16(d, 18)
	d = binary.LittleEndian.AppendUint16(d, 64)
	d = append(d, make([]byte, 64)...)
	f.put(k(23), wallet.Token2022Program, d)
	f.put(k(24), wallet.SystemProgram, []byte{})
	c := serve(t, f)

	m, err := ReadMint(context.Background(), c, k(21))
	if err != nil || m.MintAuthorityLive() || m.FreezeAuthorityLive() || m.Supply != 1_000_000 || m.Decimals != 6 || m.Program != "token" {
		t.Fatal(m, err)
	}
	m, err = ReadMint(context.Background(), c, k(22))
	if err != nil || !m.MintAuthorityLive() || *m.FreezeAuthority != a.String() {
		t.Fatal(m, err)
	}
	m, err = ReadMint(context.Background(), c, k(23))
	if err != nil || m.Program != "token-2022" || m.MintAuthorityLive() || !m.FreezeAuthorityLive() ||
		len(m.Extensions) != 2 || m.Dangerous[0] != "transferHook" {
		t.Fatal(m, err)
	}
	m, err = ReadMint(context.Background(), c, k(25))
	if err != nil || m.Exists {
		t.Fatal(m, err)
	}
	if _, err := ReadMint(context.Background(), c, k(24)); err == nil {
		t.Fatal("system-owned account read as a mint")
	}
}

func TestReadProposal(t *testing.T) {
	f := newFake()
	ms := k(1)
	pa, _, _ := squads.ProposalAddress(ms, 4)
	f.put(pa, squads.ProgramID, squads.EncodeProposal(&squads.Proposal{Multisig: ms, TransactionIndex: 4, Status: squads.StatusApproved,
		StatusTimestamp: 1_765_000_000, Approved: []wallet.PublicKey{k(2), k(3)}}))
	c := serve(t, f)
	st, err := ReadProposal(context.Background(), c, ms, 4)
	if err != nil || st.Status != "approved" || st.Approvals != 2 || !st.Exists {
		t.Fatal(st, err)
	}
	st, err = ReadProposal(context.Background(), c, ms, 5)
	if err != nil || st.Status != "none" || st.Exists {
		t.Fatal(st, err)
	}
}

// A Caller that is not the capturing client still yields a raw body.
type plainCaller struct{ inner *wallet.Client }

func (p plainCaller) Call(ctx context.Context, m string, params, out any) error {
	return p.inner.Call(ctx, m, params, out)
}

func TestRawReconstructedForOtherCallers(t *testing.T) {
	f := newFake()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := plainCaller{wallet.NewClient(srv.URL, srv.Client())}
	b, err := ReadBalances(context.Background(), c, k(5))
	if err != nil {
		t.Fatal(err)
	}
	if !b.Raw[0].Reconstructed || !strings.Contains(string(b.Raw[0].Body), `"result"`) {
		t.Fatalf("%+v", b.Raw[0])
	}
}
