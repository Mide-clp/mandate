package filing

// The proposal station end to end on a LOCAL Solana test validator
// (scripts/spikes/validator/compose.yaml, Squads v4 cloned into it), with
// the real proposer sidecar (node proposer/dist/src/server.js, started here
// on loopback and pointed at the validator) and a test Postgres. Skipped
// unless MANDATE_VALIDATOR_URL is set; `make test-validator` brings the
// validator up, runs this and tears it down.
//
// Every key is generated in memory here: the agent key (sealed under a
// random master key, as registration would), the human member's key, the
// trading account. The human side (multisig creation, the test mint,
// approve, execute) runs through scripts/validator/chain.js on the Squads
// SDK, independent of the core's own Squads encoders. The RPC must be on
// loopback and its genesis must not be mainnet's, devnet's or testnet's.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// ValidatorURLEnv gates the test.
const ValidatorURLEnv = "MANDATE_VALIDATOR_URL"

// validatorDB is the test's own database beside mandate_test.
const validatorDB = "mandate_validator"

const vtAmount = 41000 // tokens the plan moves (of 100,000 minted)

var publicGenesis = map[string]string{
	"5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": "mainnet",
	"EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG": "devnet",
	"4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": "testnet",
}

func repoRoot(t *testing.T) string {
	r, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// localChain refuses anything but a loopback validator with a private
// genesis.
func localChain(t *testing.T, raw string) *wallet.Client {
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatalf("refusing: %s must be a loopback validator", ValidatorURLEnv)
	}
	c := vault.NewClient(raw, nil)
	var g string
	if err := c.Call(context.Background(), "getGenesisHash", []any{}, &g); err != nil {
		t.Fatalf("the validator does not answer: %v", err)
	}
	if n, ok := publicGenesis[g]; ok {
		t.Fatalf("refusing: this RPC is %s", n)
	}
	return c
}

// ownDB creates the test's database next to the one in dsn and drops it
// when the test ends.
func ownDB(t *testing.T, dsn string) *pgxpool.Pool {
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	_, _ = admin.Exec(ctx, `drop database if exists `+validatorDB+` with (force)`)
	if _, err := admin.Exec(ctx, `create database `+validatorDB); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + validatorDB
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(context.Background(), `drop database if exists `+validatorDB+` with (force)`); err != nil {
			t.Errorf("drop %s: %v", validatorDB, err)
		}
	})
	return pool
}

// humanSide runs scripts/validator/chain.js; the human's key travels only
// in the child's environment.
type humanSide struct {
	root, rpc string
	secret    ed25519.PrivateKey
}

func (h humanSide) run(t *testing.T, out any, args ...string) {
	t.Helper()
	cmd := exec.Command("node", append([]string{filepath.Join(h.root, "scripts", "validator", "chain.js")}, args...)...)
	cmd.Env = append(os.Environ(), ValidatorURLEnv+"="+h.rpc, "MANDATE_VT_HUMAN_SECRET="+base64.StdEncoding.EncodeToString(h.secret))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("chain.js %s: %v\n%s", args[0], err, stderr.String())
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("chain.js %s: %v (%s)", args[0], err, b)
	}
}

type setupReply struct {
	Multisig, Vault, Mint, Human string
	Decimals                     uint8
	Minted                       uint64
	Threshold                    int
	TransactionIndex             uint64 `json:"transaction_index"`
	Permissions                  []int
}

// startProposer runs the real sidecar on a free loopback port, reading the
// validator and nothing else.
func startProposer(t *testing.T, root, rpc string) string {
	server := filepath.Join(root, "proposer", "dist", "src", "server.js")
	if _, err := os.Stat(server); err != nil {
		t.Fatalf("the proposer is not built (cd proposer && npx tsc -p tsconfig.json): %v", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	cmd := exec.Command("node", server)
	cmd.Dir = filepath.Join(root, "proposer")
	env := []string{}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "MANDATE_SOLANA_RPC_URL") {
			env = append(env, e)
		}
	}
	cmd.Env = append(env, "MANDATE_SOLANA_RPC_URL="+rpc, "MANDATE_PROPOSER_HOST=127.0.0.1", fmt.Sprintf("MANDATE_PROPOSER_PORT=%d", port))
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	for i := 0; i < 100; i++ {
		if r, err := http.Get(base + "/healthz"); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				return base
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the proposer did not start")
	return ""
}

// tamperProxy sits in front of the real proposer and changes /build:
// "message" asks the sidecar to file a different inner message (an honest
// build of the wrong transfer); "approve" appends a proposal_approve by the
// agent to the sidecar's reply.
type tamperProxy struct {
	mu       sync.Mutex
	target   string
	mode     string
	other    *wallet.Message
	multisig wallet.PublicKey
	builds   int
}

func (p *tamperProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	mode, other := p.mode, p.other
	if r.URL.Path == "/build" {
		p.builds++
	}
	p.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if r.URL.Path == "/build" && mode == "message" {
		var in proposal.BuildRequest
		_ = json.Unmarshal(body, &in)
		in.MessageBase64 = base64.StdEncoding.EncodeToString(other.Serialize())
		body, _ = json.Marshal(in)
	}
	req, _ := http.NewRequestWithContext(r.Context(), r.Method, p.target+r.URL.RequestURI(), bytes.NewReader(body))
	req.Header = r.Header.Clone()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if r.URL.Path == "/build" && mode == "approve" && resp.StatusCode == 200 {
		var rep proposal.BuildReply
		_ = json.Unmarshal(out, &rep)
		tx, err := rep.Transaction()
		if err == nil {
			ixs, _ := tx.Message.Decompile(nil)
			payer := tx.Message.AccountKeys[0]
			approve, _ := wallet.SquadsProposalApprove(p.multisig, payer, rep.TransactionIndex, "")
			if t2, err := wallet.Compile(payer, append(ixs, approve), tx.Message.RecentBlockhash, nil); err == nil {
				rep.TransactionBase64 = t2.Base64()
			}
		}
		out, _ = json.Marshal(rep)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(out)
}

func (p *tamperProxy) set(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = mode
}

func confirmSig(t *testing.T, c *wallet.Client, sig string) {
	t.Helper()
	s, err := wallet.ParseSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 90; i++ {
		st, err := c.GetSignatureStatuses(context.Background(), []wallet.Signature{s})
		if err == nil && len(st) == 1 && st[0] != nil {
			if st[0].Failed() {
				t.Fatalf("transaction %s landed with error %s", sig, st[0].Err)
			}
			if st[0].Landed() {
				return
			}
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("transaction %s not confirmed in 90 s", sig)
}

func randomKey(t *testing.T) wallet.PublicKey {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var k wallet.PublicKey
	copy(k[:], pub)
	return k
}

func TestValidatorStation(t *testing.T) {
	rpcURL := os.Getenv(ValidatorURLEnv)
	if rpcURL == "" {
		t.Skip(ValidatorURLEnv + " not set (make test-validator)")
	}
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Fatal("MANDATE_TEST_DSN is needed beside " + ValidatorURLEnv)
	}
	ctx := context.Background()
	root := repoRoot(t)
	chain := localChain(t, rpcURL)
	pool := ownDB(t, dsn)

	// The agent key, sealed under a random master key, and the human key.
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	sealKey, err := keystore.DeriveKey(master, keystore.Info)
	if err != nil {
		t.Fatal(err)
	}
	agentPub, sealed, err := keystore.Generate(sealKey)
	if err != nil {
		t.Fatal(err)
	}
	agent, _ := wallet.ParsePublicKey(agentPub)
	_, humanSecret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	human := humanSide{root: root, rpc: rpcURL, secret: humanSecret}
	trading := randomKey(t)

	// 1. The multisig (human: all permissions; agent: Initiate only), the
	// vault funded with SOL and a made-up USDC-shaped mint.
	var su setupReply
	human.run(t, &su, "setup", agent.String())
	t.Logf("validator: multisig threshold %d, member masks %v, vault holds %d raw units of a %d-decimal test mint",
		su.Threshold, su.Permissions, su.Minted, su.Decimals)
	ms, _ := wallet.ParsePublicKey(su.Multisig)
	mint, _ := wallet.ParsePublicKey(su.Mint)
	vaultKey, _, _ := squads.VaultAddress(ms, 0)
	if vaultKey.String() != su.Vault || len(su.Permissions) != 2 {
		t.Fatalf("setup: %+v", su)
	}
	tr0, err := vault.ReadTreasury(ctx, chain, ms, 0, agent)
	if err != nil || tr0.Status != "ok" {
		t.Fatalf("the core cannot read the multisig: %+v %v", tr0, err)
	}

	// 2. The real sidecar, behind a proxy that can tamper.
	proxy := &tamperProxy{target: startProposer(t, root, rpcURL), multisig: ms}
	propSrv := httptest.NewServer(proxy)
	t.Cleanup(propSrv.Close)
	raw := uint64(vtAmount) * 1_000_000
	other, err := proposal.BuildTransferMessage(guard.Transfer{Vault: vaultKey, Mint: mint, TokenProgram: wallet.TokenProgram, Decimals: su.Decimals,
		Amount: raw * 2, Destination: randomKey(t), CreateDestinationAccount: true}, proposal.MessageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	proxy.other = other

	postRuns := 0
	var postErr error
	filer := &Filer{
		Store:    store.New(pool),
		Proposer: &proposal.Proposer{BaseURL: propSrv.URL},
		On:       func() bool { return true },
		Chain:    func() (Chain, error) { return vault.NewClient(rpcURL, nil), nil },
		SealKey:  func() (keystore.Key, error) { return sealKey, nil },
		// The post-execution check here reads the chain the way the real
		// check's live reader does: the trading account must hold the
		// planned amount of the token.
		PostCheck: func(ctx context.Context, _ store.Team) error {
			postRuns++
			b, err := vault.ReadBalances(ctx, chain, trading)
			if err != nil {
				postErr = err
				return err
			}
			for _, tb := range b.Tokens {
				if tb.Mint == mint.String() && tb.Amount == raw {
					return nil
				}
			}
			postErr = fmt.Errorf("the trading account holds %+v, want %d of the test mint", b.Tokens, raw)
			return postErr
		},
	}

	// A fresh team, treasury and ready plan (MANDATE_PROPOSE on: On above).
	seedTeam := func(t *testing.T) (store.Team, int64) {
		s, team, breach := seedReady(t, pool, ms, mint, 1.0, vtAmount)
		if err := s.PutAgentKey(ctx, store.AgentKeyRow{TeamID: team.ID, Pubkey: agentPub, Sealed: sealed.Bytes, KeyID: sealed.KeyID, Source: "generated"}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSetting(ctx, team.ID, SettingTradingAccount, trading.String(), "test"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `update mandate.treasury set threshold = 1 where team_id = $1`, team.ID); err != nil {
			t.Fatal(err)
		}
		filer.Store = s
		return team, breach
	}
	onlyProposal := func(t *testing.T, teamID int64) store.ProposalRow {
		t.Helper()
		ps, err := filer.Store.Proposals(ctx, teamID, "")
		if err != nil || len(ps) != 1 {
			t.Fatalf("proposals: %d %v", len(ps), err)
		}
		return ps[0]
	}
	breachOf := func(t *testing.T, teamID, id int64) store.BreachRow {
		t.Helper()
		b, err := filer.Store.Breach(ctx, teamID, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	chainIndex := func(t *testing.T) uint64 {
		t.Helper()
		tr, err := vault.ReadTreasury(ctx, chain, ms, 0, agent)
		if err != nil {
			t.Fatal(err)
		}
		return tr.TransactionIndex
	}
	agentSigs := func(t *testing.T) int {
		t.Helper()
		s, err := chain.GetSignaturesForAddress(ctx, agent, "", "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		return len(s)
	}

	// 4. Negative cases: a check fails and nothing is sent.
	for _, mode := range []struct{ name, step, reason string }{
		{"message", guard.StepOuter, guard.RefuseMessageMismatch},
		{"approve", guard.StepOuter, guard.RefuseAgentMayOnlyPropose},
	} {
		t.Run("tampered_"+mode.name, func(t *testing.T) {
			team, breach := seedTeam(t)
			proxy.set(mode.name)
			defer proxy.set("")
			idx, sigs := chainIndex(t), agentSigs(t)
			out, err := filer.Tick(ctx)
			if err != nil || len(out) != 1 || out[0].Status != "guard_failed" {
				t.Fatalf("tick: %+v %v", out, err)
			}
			time.Sleep(2 * time.Second) // anything sent would have landed by now
			if got := chainIndex(t); got != idx {
				t.Fatalf("the multisig moved from transaction %d to %d", idx, got)
			}
			if got := agentSigs(t); got != sigs {
				t.Fatalf("the agent's address has %d signatures, had %d", got, sigs)
			}
			p := onlyProposal(t, team.ID)
			if p.Status != "guard_failed" || p.Signature != nil || len(p.OuterTx) != 0 || p.FiledAt != nil {
				t.Fatalf("proposal %+v", p)
			}
			gs, _ := filer.Store.GuardResults(ctx, team.ID, p.ID)
			last := gs[len(gs)-1]
			if last.OK || last.Step != mode.step || last.Reason == nil || *last.Reason != mode.reason {
				t.Fatalf("guard results: %+v", gs)
			}
			for _, g := range gs[:len(gs)-1] {
				if !g.OK {
					t.Fatalf("%s failed before the tampered step: %s", g.Step, g.Sentence)
				}
			}
			b := breachOf(t, team.ID, breach)
			if b.Exit == nil || *b.Exit != "not_filed" {
				t.Fatalf("breach %+v", b)
			}
			t.Logf("%s: %d checks ran, %s refused (%s): %s", mode.name, len(gs), last.Step, *last.Reason, last.Sentence)
		})
	}

	// 3. Files, is approved and executed by the human, is checked again.
	var filedIndex uint64
	t.Run("filed_approved_executed", func(t *testing.T) {
		team, breach := seedTeam(t)
		idx := chainIndex(t)
		// Tick files, then polls what it just filed (not yet landed or
		// still voting: it stays filed).
		out, err := filer.Tick(ctx)
		if err != nil || len(out) < 1 || out[0].Status != "filed" {
			t.Fatalf("tick: %+v %v", out, err)
		}
		p := onlyProposal(t, team.ID)
		if p.Status != "filed" || p.Signature == nil || p.TransactionIndex == nil || uint64(*p.TransactionIndex) != idx+1 {
			t.Fatalf("proposal %+v", p)
		}
		filedIndex = idx + 1
		gs, _ := filer.Store.GuardResults(ctx, team.ID, p.ID)
		if len(gs) != 4 {
			t.Fatalf("guard results: %+v", gs)
		}
		for _, g := range gs {
			if !g.OK {
				t.Fatalf("%s refused: %s", g.Step, g.Sentence)
			}
			t.Logf("check %s passed: %s", g.Step, g.Sentence)
		}
		if b := breachOf(t, team.ID, breach); b.Station != "proposed" {
			t.Fatalf("breach %+v, want proposed", b)
		}
		confirmSig(t, chain, *p.Signature)
		if got := chainIndex(t); got != idx+1 {
			t.Fatalf("multisig transaction index %d, want %d", got, idx+1)
		}
		// The filing on chain: signed by the agent alone, a
		// vault_transaction_create and a proposal_create.
		sig, _ := wallet.ParseSignature(*p.Signature)
		meta, err := chain.GetTransaction(ctx, sig)
		if err != nil || meta == nil || meta.Message == nil {
			t.Fatalf("filing transaction: %v", err)
		}
		if signers := meta.Message.Signers(); len(signers) != 1 || signers[0] != agent {
			t.Fatalf("filing signers %v", signers)
		}
		var names []string
		ixs, _ := meta.Message.Decompile(nil)
		for _, ix := range ixs {
			if ix.ProgramID == squads.ProgramID {
				names = append(names, squads.InstructionName(ix.Data))
			}
		}
		if strings.Join(names, ",") != "vault_transaction_create,proposal_create" {
			t.Fatalf("filing instructions %v", names)
		}
		// The stored vault transaction holds exactly the checked inner message.
		vt := readVaultTx(t, chain, ms, idx+1)
		inner, err := wallet.DecodeTransaction(append(append([]byte{1}, make([]byte, 64)...), p.InnerMessage...))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := squads.FromWallet(&inner.Message)
		if d := squads.Diff(want, &vt.Message); d != nil || vt.Creator != agent {
			t.Fatalf("stored vault transaction: creator %v, diff %v", vt.Creator == agent, d)
		}
		t.Logf("filed: Squads transaction %d by the agent (%s), instructions %v", idx+1, *p.Signature, names)

		// Still voting: nothing moves.
		if _, err := filer.Poll(ctx, 0); err != nil {
			t.Fatal(err)
		}
		if p = onlyProposal(t, team.ID); p.Status != "filed" {
			t.Fatalf("before any vote: %s", p.Status)
		}

		// The human approves: approved, breach signed.
		var r struct{ Signature string }
		human.run(t, &r, "approve", ms.String(), fmt.Sprint(idx+1))
		if _, err := filer.Poll(ctx, 0); err != nil {
			t.Fatal(err)
		}
		if p = onlyProposal(t, team.ID); p.Status != "approved" || p.Approvals != 1 {
			t.Fatalf("after approve: %s %d", p.Status, p.Approvals)
		}
		if b := breachOf(t, team.ID, breach); b.Station != "signed" {
			t.Fatalf("breach %+v, want signed", b)
		}

		// The human executes: executed, the post-execution check, checked_again.
		human.run(t, &r, "execute", ms.String(), fmt.Sprint(idx+1))
		if _, err := filer.Poll(ctx, 0); err != nil {
			t.Fatalf("poll after execute: %v (post check: %v)", err, postErr)
		}
		p = onlyProposal(t, team.ID)
		if p.Status != "executed" || p.ExecutedSignature == nil || *p.ExecutedSignature != r.Signature {
			t.Fatalf("after execute: %+v (execute signature %s)", p, r.Signature)
		}
		if postRuns != 1 || postErr != nil {
			t.Fatalf("post-execution checks %d, err %v", postRuns, postErr)
		}
		if b := breachOf(t, team.ID, breach); b.Station != "checked_again" {
			t.Fatalf("breach %+v, want checked_again", b)
		}
		if len(p.Outcome) == 0 {
			t.Fatal("no outcome stored")
		}
		if tr, _ := filer.Store.TrackedProposals(ctx, 0); len(tr) != 0 {
			t.Fatalf("still tracked: %d", len(tr))
		}
		t.Logf("executed by the human (%s); the trading account holds %d raw units; breach checked_again", r.Signature, raw)
	})

	// 5. Over everything the agent's address appears in: the agent signed
	// only Squads vault_transaction_create and proposal_create, never a vote,
	// approve, reject, cancel or execute; and it is not among the voters.
	t.Run("agent_only_proposes", func(t *testing.T) {
		if filedIndex == 0 {
			t.Skip("nothing was filed")
		}
		sigs, err := chain.GetSignaturesForAddress(ctx, agent, "", "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		signed := 0
		for _, si := range sigs {
			sig, _ := wallet.ParseSignature(si.Signature)
			meta, err := chain.GetTransaction(ctx, sig)
			if err != nil || meta == nil || meta.Message == nil {
				t.Fatalf("transaction %s: %v", si.Signature, err)
			}
			if meta.Message.SignerIndex(agent) < 0 {
				continue
			}
			signed++
			ixs, err := meta.Message.Decompile(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, ix := range ixs {
				if ix.ProgramID != squads.ProgramID {
					continue
				}
				if n := squads.InstructionName(ix.Data); n != "vault_transaction_create" && n != "proposal_create" {
					t.Fatalf("the agent signed %s in %s", n, si.Signature)
				}
			}
		}
		if signed != 1 {
			t.Fatalf("the agent signed %d transactions, want 1 (the filing)", signed)
		}
		ps, err := vault.ReadProposal(ctx, chain, ms, filedIndex)
		if err != nil {
			t.Fatal(err)
		}
		pa, _, _ := squads.ProposalAddress(ms, filedIndex)
		acct := readAccount(t, chain, pa)
		prop, err := squads.DecodeProposal(acct)
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range [][]wallet.PublicKey{prop.Approved, prop.Rejected, prop.Cancelled} {
			for _, k := range list {
				if k == agent {
					t.Fatal("the agent is among the proposal's voters")
				}
			}
		}
		t.Logf("agent signed %d of %d transactions on its address, all propose-only; proposal %s, approvals %d", signed, len(sigs), ps.Status, len(prop.Approved))
	})

	// 6. The swap filing's shape with an address lookup table, executed. The
	// Jupiter program and its pools are not on the local validator, so a
	// token transfer from the vault stands in for the route: the inner
	// message is v0, compiled by the same BuildSwapMessage the swap path
	// uses, and takes the mint, the destination and both token accounts from
	// a real lookup table on the chain. The real proposer wraps it, the
	// outer check (S5) compares the embedded lookups, the agent signs and
	// sends create + propose; the human approves and executes (the Squads
	// SDK resolves the table), and the balances move.
	t.Run("lookup_table_inner_executed", func(t *testing.T) {
		const altRaw = 2_500 * 1_000_000
		dest := randomKey(t)
		destATA, _ := wallet.AssociatedTokenAddress(dest, mint, wallet.TokenProgram)
		vaultATA, _ := wallet.AssociatedTokenAddress(vaultKey, mint, wallet.TokenProgram)
		ixs, err := proposal.TransferInstructions(guard.Transfer{Vault: vaultKey, Mint: mint, TokenProgram: wallet.TokenProgram, Decimals: su.Decimals,
			Amount: altRaw, Destination: dest, CreateDestinationAccount: true})
		if err != nil {
			t.Fatal(err)
		}
		var lt struct{ Table string }
		human.run(t, &lt, "alt", mint.String(), dest.String(), destATA.String(), vaultATA.String())
		tableKey, _ := wallet.ParsePublicKey(lt.Table)
		addrs, err := chain.GetAddressLookupTable(ctx, tableKey)
		if err != nil || len(addrs) != 4 {
			t.Fatalf("lookup table: %d addresses, %v", len(addrs), err)
		}
		inner, err := proposal.BuildSwapMessage(vaultKey, ixs, []wallet.LookupTable{{Key: tableKey, Addresses: addrs}}, wallet.Hash{})
		if err != nil {
			t.Fatal(err)
		}
		if inner.Version != 0 || len(inner.Lookups) != 1 {
			t.Fatalf("inner message version %d with %d lookups, want v0 with 1", inner.Version, len(inner.Lookups))
		}
		lk := inner.Lookups[0]
		if n := len(lk.WritableIndexes) + len(lk.ReadonlyIndexes); n != 4 {
			t.Fatalf("the inner message takes %d accounts from the table, want 4", n)
		}

		idx := chainIndex(t) + 1
		spec := proposal.FilingSpec{Multisig: ms, VaultIndex: 0, TransactionIndex: idx, Agent: agent, Inner: inner}
		reply, err := (&proposal.Proposer{BaseURL: propSrv.URL}).Build(ctx, ms, 0, agent, inner)
		if err != nil {
			t.Fatal(err)
		}
		outer, err := reply.Transaction()
		if err != nil {
			t.Fatal(err)
		}
		r := guard.CheckOuter(outer, inner, spec.GuardFiling(0))
		if !r.OK {
			t.Fatalf("outer check refused the lookup-table filing: %s %s", r.Reason, r.Sentence)
		}
		// The same filing against a message whose lookups differ is refused.
		moved := *inner
		moved.Lookups = []wallet.MessageLookup{{Table: lk.Table, WritableIndexes: lk.ReadonlyIndexes, ReadonlyIndexes: lk.WritableIndexes}}
		if r2 := guard.CheckOuter(outer, &moved, spec.GuardFiling(0)); r2.OK || r2.Reason != guard.RefuseMessageMismatch {
			t.Fatalf("outer check with swapped lookup indexes: %+v", r2)
		}
		ak, err := keystore.OpenAgent(sealKey, sealed)
		if err != nil {
			t.Fatal(err)
		}
		signer, err := AgentSigner(ak)
		if err != nil {
			t.Fatal(err)
		}
		signed, _, err := proposal.SignFiling(&proposal.Filing{Tx: outer}, inner, spec, 0, signer)
		if err != nil {
			t.Fatal(err)
		}
		sig, err := chain.SendTransaction(ctx, signed.Serialize())
		if err != nil {
			t.Fatal(err)
		}
		confirmSig(t, chain, sig.String())
		vt := readVaultTx(t, chain, ms, idx)
		want, _ := squads.FromWallet(inner)
		if d := squads.Diff(want, &vt.Message); d != nil || len(vt.Message.AddressTableLookups) != 1 || vt.Message.AddressTableLookups[0].AccountKey != tableKey {
			t.Fatalf("stored vault transaction: diff %v, lookups %+v", d, vt.Message.AddressTableLookups)
		}

		tokenOf := func(owner wallet.PublicKey) uint64 {
			b, err := vault.ReadBalances(ctx, chain, owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, tb := range b.Tokens {
				if tb.Mint == mint.String() {
					return tb.Amount
				}
			}
			return 0
		}
		before := tokenOf(vaultKey)
		var hr struct{ Signature string }
		human.run(t, &hr, "approve", ms.String(), fmt.Sprint(idx))
		human.run(t, &hr, "execute", ms.String(), fmt.Sprint(idx))
		after, got := tokenOf(vaultKey), tokenOf(dest)
		if before-after != altRaw || got != altRaw {
			t.Fatalf("vault %d -> %d, destination %d; want %d moved", before, after, got, altRaw)
		}
		t.Logf("lookup table %d addresses (%d writable, %d read-only taken by the inner v0 message); filed %d by the agent; executed by the human; vault %d -> %d raw units, destination holds %d",
			len(addrs), len(lk.WritableIndexes), len(lk.ReadonlyIndexes), idx, before, after, got)
	})
}

func readAccount(t *testing.T, c *wallet.Client, k wallet.PublicKey) []byte {
	t.Helper()
	var acc struct {
		Value *struct {
			Data []string `json:"data"`
		} `json:"value"`
	}
	if err := c.Call(context.Background(), "getAccountInfo", []any{k.String(), map[string]any{"encoding": "base64", "commitment": "confirmed"}}, &acc); err != nil {
		t.Fatal(err)
	}
	if acc.Value == nil {
		t.Fatalf("account %s not found", k)
	}
	b, err := base64.StdEncoding.DecodeString(acc.Value.Data[0])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readVaultTx(t *testing.T, c *wallet.Client, ms wallet.PublicKey, index uint64) *squads.VaultTransaction {
	t.Helper()
	ta, _, _ := squads.TransactionAddress(ms, index)
	vt, err := squads.DecodeVaultTransaction(readAccount(t, c, ta))
	if err != nil {
		t.Fatal(err)
	}
	return vt
}
