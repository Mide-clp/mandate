package filing

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// k is a placeholder key of 32 equal bytes; never a real address.
func k(b byte) wallet.PublicKey {
	var p wallet.PublicKey
	for i := range p {
		p[i] = b
	}
	return p
}

const txIndex = 5 // the fake multisig's last transaction index

// fakeRPC answers the few JSON-RPC methods the station uses.
type fakeRPC struct {
	mu       sync.Mutex
	accounts map[string]struct {
		owner wallet.PublicKey
		data  []byte
	}
	sent [][]byte
}

func (f *fakeRPC) put(key, owner wallet.PublicKey, data []byte) {
	f.accounts[key.String()] = struct {
		owner wallet.PublicKey
		data  []byte
	}{owner, data}
}

func (f *fakeRPC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var req struct {
		ID     int64             `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	_ = json.Unmarshal(b, &req)
	var first string
	_ = json.Unmarshal(req.Params[0], &first)
	f.mu.Lock()
	defer f.mu.Unlock()
	var result string
	switch req.Method {
	case "getAccountInfo":
		a, ok := f.accounts[first]
		if !ok {
			result = `{"context":{"slot":7},"value":null}`
		} else {
			result = fmt.Sprintf(`{"context":{"slot":7},"value":{"owner":%q,"lamports":1,"data":[%q,"base64"],"executable":false}}`,
				a.owner.String(), base64.StdEncoding.EncodeToString(a.data))
		}
	case "simulateTransaction":
		result = `{"context":{"slot":7},"value":{"err":null,"logs":["Program log: ok"],"unitsConsumed":4200}}`
	case "sendTransaction":
		raw, _ := base64.StdEncoding.DecodeString(first)
		f.sent = append(f.sent, raw)
		tx, err := wallet.DecodeTransaction(raw)
		if err != nil || len(tx.Signatures) == 0 {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32602,"message":"bad tx"}}`, req.ID)
			return
		}
		result = fmt.Sprintf("%q", tx.Signatures[0].String())
	case "getSignatureStatuses":
		result = `{"context":{"slot":7},"value":[{"slot":7,"confirmations":null,"err":null,"confirmationStatus":"confirmed"}]}`
	default:
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"no"}}`, req.ID)
		return
	}
	fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, req.ID, result)
}

func (f *fakeRPC) sends() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

// fakeProposer builds the filing in Go, as the sidecar would, or a
// tampered one that also approves.
type fakeProposer struct {
	mu       sync.Mutex
	multisig wallet.PublicKey
	tamper   bool
	status   proposal.StatusReply
	builds   int
	splits   int
}

func (p *fakeProposer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch r.URL.Path {
	case "/build":
		p.builds++
		var in proposal.BuildRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "bad", 400)
			return
		}
		msg, _ := base64.StdEncoding.DecodeString(in.MessageBase64)
		// A message is a transaction without signatures: give it one empty slot.
		wrapped, err := wallet.DecodeTransaction(append(append([]byte{1}, make([]byte, 64)...), msg...))
		if err != nil {
			http.Error(w, "bad message", 400)
			return
		}
		creator, _ := wallet.ParsePublicKey(in.Creator)
		spec := proposal.FilingSpec{Multisig: p.multisig, VaultIndex: in.VaultIndex, TransactionIndex: txIndex + 1, Agent: creator,
			Inner: &wrapped.Message, Blockhash: wallet.Hash(k(77))}
		if in.Split {
			p.splits++
			sf, err := proposal.BuildSplitFiling(spec)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			_ = json.NewEncoder(w).Encode(proposal.BuildReply{TransactionBase64: sf.Create.Base64(), ProposeTransactionBase64: sf.Propose.Base64(),
				TransactionIndex: txIndex + 1, SquadsTransaction: sf.SquadsTransaction.String(), SquadsProposal: sf.SquadsProposal.String()})
			return
		}
		f, err := proposal.BuildFiling(spec)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		tx := f.Tx
		if p.tamper {
			ixs, _ := tx.Message.Decompile(nil)
			approve, _ := wallet.SquadsProposalApprove(p.multisig, creator, txIndex+1, "")
			tx, _ = wallet.Compile(creator, append(ixs, approve), wallet.Hash(k(77)), nil)
		}
		_ = json.NewEncoder(w).Encode(proposal.BuildReply{TransactionBase64: tx.Base64(), TransactionIndex: txIndex + 1,
			SquadsTransaction: f.SquadsTransaction.String(), SquadsProposal: f.SquadsProposal.String()})
	case "/status":
		_ = json.NewEncoder(w).Encode(p.status)
	default:
		http.NotFound(w, r)
	}
}

func (p *fakeProposer) set(fn func(p *fakeProposer)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn(p)
}

type rig struct {
	s        *store.Store
	team     store.Team
	breach   int64
	filer    *Filer
	rpc      *fakeRPC
	prop     *fakeProposer
	on       bool
	postRuns int
}

func mintData(decimals uint8) []byte {
	b := make([]byte, 82)
	binary.LittleEndian.PutUint64(b[36:], 1_000_000_000_000)
	b[44], b[45] = decimals, 1
	return b
}

// seedReady migrates a fresh mandate schema in pool, seeds the demo team
// with an open breach on §2 and a finished investigation whose chosen
// within-caps plan sells amount of mint at price, and points the team's
// treasury at the multisig ms (vault 0, threshold 2).
func seedReady(t *testing.T, pool *pgxpool.Pool, ms, mint wallet.PublicKey, price, amount float64) (*store.Store, store.Team, int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 8, 5, 0, 0, time.UTC)
	runner := &check.Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := runner.Run(ctx, team, "scheduled"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
	}
	opened, err := (&station.Station{Store: s}).Tick(ctx)
	if err != nil || len(opened) != 1 {
		t.Fatalf("tick: %v %v", opened, err)
	}
	run, err := s.Run(ctx, team.ID, opened[0])
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plans(ctx, team.ID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan *store.PlanRow
	for i := range plans {
		if plans[i].WithinCaps {
			plan = &plans[i]
			break
		}
	}
	if plan == nil {
		t.Fatal("no plan within caps")
	}

	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`update mandate.run set status = 'done', decision = 'propose', chosen_plan_id = $2, finished_at = now() where id = $1`, []any{run.ID, plan.ID}},
		{`update mandate.breach set station = 'sized' where id = $1`, []any{*run.BreachID}},
		{`update mandate.team set multisig = $2, vault_index = 0 where id = $1`, []any{team.ID, ms.String()}},
		{`update mandate.treasury set multisig = $2, vault_index = 0, threshold = 2 where team_id = $1`, []any{team.ID, ms.String()}},
		{`update mandate.fact set subject = $2 where subject = $1`, []any{plan.SellMint, mint.String()}},
		{`update mandate.fact set value = $2 where subject = $1 and name = 'price_usd_market'`, []any{mint.String(), price}},
		{`update mandate.plan set sell_mint = $2, sell_amount = $3, sell_usd = $4 where id = $1`, []any{plan.ID, mint.String(), amount, amount * price}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if _, err := s.PriceFact(ctx, team.ID, mint.String(), nil); err != nil {
		t.Fatalf("no market price fact for the plan's token: %v", err)
	}

	return s, team, *run.BreachID
}

// sealAgent makes an ephemeral agent key for the team, sealed under a
// random master key, and stores it.
func sealAgent(t *testing.T, s *store.Store, teamID int64) (keystore.Key, wallet.PublicKey) {
	t.Helper()
	ctx := context.Background()
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	sealKey, err := keystore.DeriveKey(master, keystore.Info)
	if err != nil {
		t.Fatal(err)
	}
	pub, sealed, err := keystore.Generate(sealKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgentKey(ctx, store.AgentKeyRow{TeamID: teamID, Pubkey: pub, Sealed: sealed.Bytes, KeyID: sealed.KeyID, Source: "generated"}); err != nil {
		t.Fatal(err)
	}
	agent, _ := wallet.ParsePublicKey(pub)
	return sealKey, agent
}

// ready seeds the demo team with an open breach on §2 and a finished
// investigation that proposes a within-caps plan, then points the team at
// placeholder chain accounts, an ephemeral in-memory agent key, and the
// fakes.
func ready(t *testing.T) *rig {
	return readyWith(t, k(11), k(14), 0.48, 41000)
}

// readyWith is ready for a given multisig, mint (6 decimals), price and
// amount.
func readyWith(t *testing.T, ms, mint wallet.PublicKey, price, amount float64) *rig {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// Placeholder chain accounts, made at run time.
	trading := k(13)
	s, team, breach := seedReady(t, pool, ms, mint, price, amount)
	sealKey, agent := sealAgent(t, s, team.ID)
	if err := s.SetSetting(ctx, team.ID, SettingTradingAccount, trading.String(), "test"); err != nil {
		t.Fatal(err)
	}

	rpc := &fakeRPC{accounts: map[string]struct {
		owner wallet.PublicKey
		data  []byte
	}{}}
	rpc.put(ms, squads.ProgramID, squads.EncodeMultisig(&squads.Multisig{CreateKey: k(90), Threshold: 2, TransactionIndex: txIndex, Bump: 255,
		Members: []squads.Member{{Key: k(2), Permissions: 7}, {Key: k(3), Permissions: 7}, {Key: agent, Permissions: squads.PermInitiate}}}))
	rpc.put(mint, wallet.TokenProgram, mintData(6))
	rpcSrv := httptest.NewServer(rpc)
	t.Cleanup(rpcSrv.Close)
	prop := &fakeProposer{multisig: ms, status: proposal.StatusReply{Status: "active"}}
	propSrv := httptest.NewServer(prop)
	t.Cleanup(propSrv.Close)

	rg := &rig{s: s, team: team, breach: breach, rpc: rpc, prop: prop, on: true}
	rg.filer = &Filer{
		Store:    s,
		Proposer: &proposal.Proposer{BaseURL: propSrv.URL, HTTP: propSrv.Client()},
		On:       func() bool { return rg.on },
		Chain:    func() (Chain, error) { return vault.NewClient(rpcSrv.URL, rpcSrv.Client()), nil },
		SealKey:  func() (keystore.Key, error) { return sealKey, nil },
		PostCheck: func(ctx context.Context, tm store.Team) error {
			if tm.ID != team.ID {
				return fmt.Errorf("post check for team %d", tm.ID)
			}
			rg.postRuns++
			return nil
		},
	}
	return rg
}

func (rg *rig) station(t *testing.T) string {
	t.Helper()
	b, err := rg.s.Breach(context.Background(), rg.team.ID, rg.breach)
	if err != nil {
		t.Fatal(err)
	}
	return b.Station
}

func (rg *rig) only(t *testing.T) store.ProposalRow {
	t.Helper()
	ps, err := rg.s.Proposals(context.Background(), rg.team.ID, "")
	if err != nil || len(ps) != 1 {
		t.Fatalf("proposals: %d %v", len(ps), err)
	}
	return ps[0]
}

func TestFileHappyPathThenExecutedIsCheckedAgain(t *testing.T) {
	rg := ready(t)
	ctx := context.Background()
	out, err := rg.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	if rg.rpc.sends() != 1 {
		t.Fatalf("sends = %d", rg.rpc.sends())
	}
	p := rg.only(t)
	if p.Status != "filed" || p.Signature == nil || p.TransactionIndex == nil || *p.TransactionIndex != txIndex+1 || len(p.OuterTx) == 0 {
		t.Fatalf("proposal %+v", p)
	}
	sent, err := wallet.DecodeTransaction(rg.rpc.sent[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := wallet.Verify(sent); err != nil {
		t.Fatalf("the sent filing is not signed by the agent: %v", err)
	}
	gs, _ := rg.s.GuardResults(ctx, rg.team.ID, p.ID)
	if len(gs) != 4 {
		t.Fatalf("guard results = %d", len(gs))
	}
	for _, g := range gs {
		if !g.OK {
			t.Fatalf("%s refused: %s", g.Step, g.Sentence)
		}
		if g.Step == "price_check" && len(g.FactIDs) != 1 {
			t.Fatalf("price check cites %v", g.FactIDs)
		}
	}
	if st := rg.station(t); st != "proposed" {
		t.Fatalf("station %s, want proposed", st)
	}
	// Filed once: nothing more is ready.
	if again, err := rg.filer.FileReady(ctx, 0); err != nil || len(again) != 0 {
		t.Fatalf("second file: %+v %v", again, err)
	}

	// Still voting: counts only.
	rg.prop.set(func(p *fakeProposer) { p.status = proposal.StatusReply{Status: "active", Approvals: 1} })
	if _, err := rg.filer.Poll(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if p = rg.only(t); p.Status != "filed" || p.Approvals != 1 {
		t.Fatalf("after active: %s %d", p.Status, p.Approvals)
	}
	// Approved → signed.
	rg.prop.set(func(p *fakeProposer) { p.status = proposal.StatusReply{Status: "approved", Approvals: 2} })
	if _, err := rg.filer.Poll(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if p = rg.only(t); p.Status != "approved" || rg.station(t) != "signed" {
		t.Fatalf("after approved: %s %s", p.Status, rg.station(t))
	}
	// Executed → executed, the post-execution check, checked_again.
	sig := "executed-sig-placeholder"
	rg.prop.set(func(p *fakeProposer) {
		p.status = proposal.StatusReply{Status: "executed", Approvals: 2, ExecutedSignature: &sig}
	})
	if _, err := rg.filer.Poll(ctx, 0); err != nil {
		t.Fatal(err)
	}
	p = rg.only(t)
	if p.Status != "executed" || p.ExecutedSignature == nil || *p.ExecutedSignature != sig {
		t.Fatalf("after executed: %+v", p)
	}
	if rg.postRuns != 1 {
		t.Fatalf("post-execution checks = %d", rg.postRuns)
	}
	if st := rg.station(t); st != "checked_again" {
		t.Fatalf("station %s, want checked_again", st)
	}
	if len(p.Outcome) == 0 {
		t.Fatal("no outcome stored")
	}
	// No longer tracked.
	if tr, _ := rg.s.TrackedProposals(ctx, 0); len(tr) != 0 {
		t.Fatalf("still tracked: %d", len(tr))
	}
}

func TestTamperedFilingIsRefusedAndNothingSent(t *testing.T) {
	rg := ready(t)
	ctx := context.Background()
	rg.prop.set(func(p *fakeProposer) { p.tamper = true })
	out, err := rg.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "guard_failed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	if rg.rpc.sends() != 0 {
		t.Fatalf("a refused filing was sent (%d)", rg.rpc.sends())
	}
	p := rg.only(t)
	if p.Status != "guard_failed" || p.NotFiledReason == nil || p.Signature != nil || len(p.OuterTx) != 0 {
		t.Fatalf("proposal %+v", p)
	}
	gs, _ := rg.s.GuardResults(ctx, rg.team.ID, p.ID)
	if len(gs) != 4 || gs[3].Step != "outer_inspection" || gs[3].OK || gs[3].Reason == nil || *gs[3].Reason != "agent_may_only_propose" {
		t.Fatalf("outer result: %+v", gs)
	}
	b, _ := rg.s.Breach(ctx, rg.team.ID, rg.breach)
	if b.Station != "sized" || b.Exit == nil || *b.Exit != "not_filed" {
		t.Fatalf("breach %+v", b)
	}
}

func TestFilingOffStoresNotFiled(t *testing.T) {
	rg := ready(t)
	ctx := context.Background()
	rg.on = false
	out, err := rg.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "not_filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	p := rg.only(t)
	if p.Status != "not_filed" || p.NotFiledReason == nil || *p.NotFiledReason != FilingOff {
		t.Fatalf("proposal %+v", p)
	}
	if rg.rpc.sends() != 0 || rg.prop.builds != 0 {
		t.Fatalf("filing off still built (%d) or sent (%d)", rg.prop.builds, rg.rpc.sends())
	}
}

func TestProposePausedFilesNothing(t *testing.T) {
	rg := ready(t)
	ctx := context.Background()
	if err := rg.s.SetSetting(ctx, rg.team.ID, "pause_propose", true, "test"); err != nil {
		t.Fatal(err)
	}
	out, err := rg.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "skipped" || out[0].ProposalID != 0 {
		t.Fatalf("file: %+v %v", out, err)
	}
	if ps, _ := rg.s.Proposals(ctx, rg.team.ID, ""); len(ps) != 0 {
		t.Fatalf("paused stored %d proposals", len(ps))
	}
	if rg.rpc.sends() != 0 || rg.prop.builds != 0 {
		t.Fatal("paused still built or sent")
	}
	if st := rg.station(t); st != "sized" {
		t.Fatalf("station %s", st)
	}
	// Unpaused, the plan is still ready and files.
	if err := rg.s.SetSetting(ctx, rg.team.ID, "pause_propose", false, "test"); err != nil {
		t.Fatal(err)
	}
	if out, err := rg.filer.FileReady(ctx, 0); err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("after unpause: %+v %v", out, err)
	}
}

func TestCancelStopsTrackingWithoutSquads(t *testing.T) {
	rg := ready(t)
	ctx := context.Background()
	if _, err := rg.filer.FileReady(ctx, 0); err != nil {
		t.Fatal(err)
	}
	p := rg.only(t)
	sends := rg.rpc.sends()
	if _, err := rg.filer.Cancel(ctx, rg.team.ID, p.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if rg.rpc.sends() != sends {
		t.Fatal("cancel sent a transaction")
	}
	if p = rg.only(t); p.Status != "cancelled" {
		t.Fatalf("status %s", p.Status)
	}
	if _, err := rg.filer.Cancel(ctx, rg.team.ID, p.ID, "test"); err != ErrNotOpen {
		t.Fatalf("second cancel: %v", err)
	}
	// Another team's id is not found.
	if _, err := rg.filer.Cancel(ctx, rg.team.ID+999, p.ID, "test"); err != store.ErrNotFound {
		t.Fatalf("other team: %v", err)
	}
}

func TestAgentSignerSignsItsSlot(t *testing.T) {
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	sk, _ := keystore.DeriveKey(master, keystore.Info)
	pub, sealed, err := keystore.Generate(sk)
	if err != nil {
		t.Fatal(err)
	}
	ak, err := keystore.OpenAgent(sk, sealed)
	if err != nil {
		t.Fatal(err)
	}
	s, err := AgentSigner(ak)
	if err != nil || s.PublicKey().String() != pub {
		t.Fatalf("signer: %v", err)
	}
	tx, err := wallet.Compile(s.PublicKey(), []wallet.Instruction{wallet.SystemTransfer(s.PublicKey(), k(5), 1)}, wallet.Hash(k(6)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignTransaction(tx); err != nil {
		t.Fatal(err)
	}
	if err := wallet.Verify(tx); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(s); got != "agent key "+pub {
		t.Fatalf("prints %q", got)
	}
}
