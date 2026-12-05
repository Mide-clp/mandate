package filing

// The route ladder against recorded Jupiter answers (jupitertest), the
// fake RPC and the fake proposer: which rung is used and why, what is
// stored on the fix, and that the four checks run on the swap.

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/jupiter/jupitertest"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
)

const (
	swapAmount = 50_000 // JUP, as recorded
	swapPrice  = 0.2256 // CoinGecko's JUP price in the fake facts: the route is about 0.5% short
)

// unionTables merges the made-up tables of the stems: one key may serve
// several recorded routes, and the chain holds one content per key.
func unionTables(t *testing.T, stems ...string) map[wallet.PublicKey][]wallet.PublicKey {
	out := map[wallet.PublicKey][]wallet.PublicKey{}
	seen := map[wallet.PublicKey]map[wallet.PublicKey]bool{}
	for _, s := range stems {
		if s == jupitertest.NoRoute {
			continue
		}
		_, sw := jupitertest.Parsed(t, s)
		list, _ := jupitertest.Tables(sw)
		for _, l := range list {
			if seen[l.Key] == nil {
				seen[l.Key] = map[wallet.PublicKey]bool{}
			}
			for _, a := range l.Addresses {
				if !seen[l.Key][a] {
					seen[l.Key][a] = true
					out[l.Key] = append(out[l.Key], a)
				}
			}
		}
	}
	return out
}

type swapRig struct {
	*rig
	jup    *jupitertest.Server
	tables map[wallet.PublicKey][]wallet.PublicKey
	agent  wallet.PublicKey
}

func readySwap(t *testing.T, route map[string]string) *swapRig {
	rg := readyWith(t, jupitertest.Multisig, jupitertest.JUP, swapPrice, swapAmount)
	if _, err := rg.s.Pool.Exec(context.Background(), `update mandate.plan set sell_symbol = 'JUP'`); err != nil {
		t.Fatal(err)
	}
	var stems []string
	for _, s := range route {
		stems = append(stems, s)
	}
	tabs := unionTables(t, stems...)
	for key, addrs := range tabs {
		rg.rpc.put(key, k(9), jupitertest.TableAccount(addrs))
	}
	rg.rpc.put(jupitertest.USDC, wallet.TokenProgram, mintData(6))
	srv := &jupitertest.Server{T: t, Route: route}
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	rg.filer.Jupiter = &jupiter.Client{BaseURL: hs.URL, HTTP: hs.Client()}
	ak, err := rg.s.AgentKey(context.Background(), rg.team.ID)
	if err != nil {
		t.Fatal(err)
	}
	agent, _ := wallet.ParsePublicKey(ak.Pubkey)
	return &swapRig{rig: rg, jup: srv, tables: tabs, agent: agent}
}

// filingSize is the one-transaction filing size of a recorded route with
// the rig's tables.
func (sr *swapRig) filingSize(t *testing.T, stem string) (one, create int) {
	_, sw := jupitertest.Parsed(t, stem)
	var list []wallet.LookupTable
	for _, k := range sw.Tables {
		list = append(list, wallet.LookupTable{Key: k, Addresses: sr.tables[k]})
	}
	inner, err := proposal.BuildSwapMessage(jupitertest.Vault(), sw.Instructions(), list, wallet.Hash{})
	if err != nil {
		t.Fatal(err)
	}
	spec := proposal.FilingSpec{Multisig: jupitertest.Multisig, TransactionIndex: txIndex + 1, Agent: sr.agent, Inner: inner}
	if one, err = proposal.FilingSize(spec); err != nil {
		t.Fatal(err)
	}
	sf, err := proposal.BuildSplitFiling(spec)
	if err != nil {
		t.Fatal(err)
	}
	return one, sf.CreateSize
}

func (sr *swapRig) fix(t *testing.T, id int64) (store.ProposalFix, []LadderStep) {
	t.Helper()
	f, err := sr.s.ProposalFixOf(context.Background(), sr.team.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	var steps []LadderStep
	if err := json.Unmarshal(f.Ladder, &steps); err != nil {
		t.Fatal(err)
	}
	return f, steps
}

func (sr *swapRig) checksPassed(t *testing.T, id int64) {
	t.Helper()
	gs, _ := sr.s.GuardResults(context.Background(), sr.team.ID, id)
	if len(gs) != 4 {
		t.Fatalf("guard results %d", len(gs))
	}
	for _, g := range gs {
		if !g.OK {
			t.Fatalf("%s refused: %s", g.Step, g.Sentence)
		}
		t.Logf("%s: %s", g.Step, g.Sentence)
	}
}

func TestLadderFirstRungFiles(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.JupMA40})
	ctx := context.Background()
	out, err := sr.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	if sr.rpc.sends() != 1 || sr.prop.splits != 0 {
		t.Fatalf("sends %d, splits %d", sr.rpc.sends(), sr.prop.splits)
	}
	p := sr.only(t)
	sr.checksPassed(t, p.ID)
	q, _ := jupitertest.Parsed(t, jupitertest.JupMA40)
	min := guard.TokenAmount(q.OtherAmountThreshold, 6)
	if p.Title != "Sell 50,000 JUP for at least 11,223 USDC" {
		t.Fatalf("title %q", p.Title)
	}
	f, steps := sr.fix(t, p.ID)
	if f.Kind != "swap" || f.Rung != RungMaxAccounts40 || f.MinReceived == nil || *f.MinReceived != min || f.BuySymbol != "USDC" ||
		f.SellSymbol == "" || f.SellAmount == nil || *f.SellAmount != swapAmount {
		t.Fatalf("fix %+v", f)
	}
	if len(steps) != 1 || !steps[0].Used || steps[0].Bytes == 0 || steps[0].Hops != 3 {
		t.Fatalf("ladder %+v", steps)
	}
	var price struct {
		OK      bool           `json:"ok"`
		Figures map[string]any `json:"figures"`
	}
	if err := json.Unmarshal(f.Price, &price); err != nil || !price.OK || price.Figures["min_received"] == nil || price.Figures["shortfall_pct"] == nil {
		t.Fatalf("price %s %v", f.Price, err)
	}
	// The inner message stored is the v0 swap with its tables.
	inner, err := wallet.DecodeTransaction(append(append([]byte{1}, make([]byte, 64)...), p.InnerMessage...))
	if err != nil || inner.Message.Version != 0 || len(inner.Message.Lookups) != 3 {
		t.Fatalf("stored inner: %v", err)
	}
	// The sent filing is the agent's, signed, and only proposes.
	sent, _ := wallet.DecodeTransaction(sr.rpc.sent[0])
	if err := wallet.Verify(sent); err != nil || sent.Message.FeePayer() != sr.agent {
		t.Fatalf("sent filing: %v", err)
	}
	t.Logf("rung %s: %s", f.Rung, f.RungReason)
}

func TestLadderSecondRungWhenFirstIsTooBig(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.JupMA64, "30": jupitertest.JupMA30})
	big, _ := sr.filingSize(t, jupitertest.JupMA64)
	small, _ := sr.filingSize(t, jupitertest.JupMA30)
	if small >= big {
		t.Fatalf("the 1-hop route (%d) is not smaller than the 4-hop one (%d)", small, big)
	}
	sr.filer.MaxTxSize = small // the 4-hop route does not fit; the 1-hop one does
	out, err := sr.filer.FileReady(context.Background(), 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	f, steps := sr.fix(t, sr.only(t).ID)
	if f.Rung != RungMaxAccounts30 || len(steps) != 2 || steps[0].Used || !steps[1].Used || steps[0].Bytes != big {
		t.Fatalf("fix %+v ladder %+v", f, steps)
	}
	if !strings.Contains(steps[0].Why, "over the") || steps[0].Hops != 4 {
		t.Fatalf("why %q", steps[0].Why)
	}
	if got := strings.Join(sr.jup.Asked, ","); got != "40,30" {
		t.Fatalf("asked %s", got)
	}
	t.Logf("%s / %s", steps[0].Why, steps[1].Why)
}

func TestLadderDirectRoutes(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.NoRoute, "30": jupitertest.NoRoute, "direct": jupitertest.JupDirect})
	out, err := sr.filer.FileReady(context.Background(), 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	f, steps := sr.fix(t, sr.only(t).ID)
	if f.Rung != RungDirect || len(steps) != 3 || steps[0].Why != "Jupiter found no pools to sell through: Could not find any route." {
		t.Fatalf("fix %+v ladder %+v", f, steps)
	}
}

func TestLadderSplitsCreateAndPropose(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.JupMA40, "30": jupitertest.JupMA40, "direct": jupitertest.JupMA40})
	one, create := sr.filingSize(t, jupitertest.JupMA40)
	sr.filer.MaxTxSize = one - 1 // together it does not fit; apart it does
	if create > sr.filer.MaxTxSize {
		t.Fatalf("create alone %d does not fit %d", create, sr.filer.MaxTxSize)
	}
	ctx := context.Background()
	out, err := sr.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	if sr.rpc.sends() != 2 || sr.prop.splits != 1 {
		t.Fatalf("sends %d, splits %d", sr.rpc.sends(), sr.prop.splits)
	}
	p := sr.only(t)
	sr.checksPassed(t, p.ID)
	f, steps := sr.fix(t, p.ID)
	if f.Kind != "swap" || f.Rung != RungSplit || len(steps) != 4 || !steps[3].Used || steps[3].Bytes != create {
		t.Fatalf("fix %+v ladder %+v", f, steps)
	}
	// The first sent creates, the second proposes; each signed by the agent.
	names := []string{}
	for _, raw := range sr.rpc.sent {
		tx, _ := wallet.DecodeTransaction(raw)
		if err := wallet.Verify(tx); err != nil {
			t.Fatal(err)
		}
		ixs, _ := tx.Message.Decompile(nil)
		for _, ix := range ixs {
			if ix.ProgramID == wallet.SquadsV4Program {
				names = append(names, squads.InstructionName(ix.Data))
			}
		}
		names = append(names, "|")
	}
	if got := strings.Join(names, ","); got != "vault_transaction_create,|,proposal_create,|" {
		t.Fatalf("sent %s", got)
	}
	evs, _ := sr.s.ProposalEvents(ctx, sr.team.ID, p.ID)
	var filed map[string]any
	for _, e := range evs {
		if e.Kind == "filed" {
			_ = json.Unmarshal(e.Detail, &filed)
		}
	}
	if filed["split"] != true || filed["propose_signature"] == nil {
		t.Fatalf("filed event %v", filed)
	}
	t.Logf("%s", steps[3].Why)
}

func TestLadderFallsBackToTransfer(t *testing.T) {
	sr := readySwap(t, map[string]string{})
	out, err := sr.filer.FileReady(context.Background(), 0)
	if err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	p := sr.only(t)
	sr.checksPassed(t, p.ID)
	if !strings.HasPrefix(p.Title, "Move 50,000 JUP from the vault to the trading account") {
		t.Fatalf("title %q", p.Title)
	}
	f, steps := sr.fix(t, p.ID)
	if f.Kind != "transfer" || f.Rung != RungTransfer || f.MinReceived != nil || len(steps) != 5 || !steps[4].Used || steps[3].Used {
		t.Fatalf("fix %+v ladder %+v", f, steps)
	}
	if got := strings.Join(sr.jup.Asked, ","); got != "40,30,direct" {
		t.Fatalf("asked %s", got)
	}
}

func TestLadderRouteRefusedOnPrice(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.JupMA40})
	ctx := context.Background()
	// CoinGecko now prices JUP at $0.24: the route's minimum is 6.5% short.
	if _, err := sr.s.Pool.Exec(ctx, `update mandate.fact set value = 0.24 where subject = $1 and name = 'price_usd_market'`, jupitertest.JUP.String()); err != nil {
		t.Fatal(err)
	}
	out, err := sr.filer.FileReady(ctx, 0)
	if err != nil || len(out) != 1 || out[0].Status != "guard_failed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	if sr.rpc.sends() != 0 {
		t.Fatal("something was sent")
	}
	p := sr.only(t)
	gs, _ := sr.s.GuardResults(ctx, sr.team.ID, p.ID)
	last := gs[len(gs)-1]
	if last.Step != guard.StepPrice || last.OK || *last.Reason != guard.RefusePriceGap || len(last.FactIDs) == 0 {
		t.Fatalf("results %+v", gs)
	}
	f, _ := sr.fix(t, p.ID)
	var price struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal(f.Price, &price)
	if f.Kind != "swap" || f.Rung != RungMaxAccounts40 || price.OK {
		t.Fatalf("fix %+v", f)
	}
	t.Logf("refused: %s", last.Sentence)

	// The policy's tolerance, raised to 10%, lets the same route through.
	sr2 := readySwap(t, map[string]string{"40": jupitertest.JupMA40})
	if _, err := sr2.s.Pool.Exec(ctx, `update mandate.fact set value = 0.24 where subject = $1 and name = 'price_usd_market'`, jupitertest.JUP.String()); err != nil {
		t.Fatal(err)
	}
	if err := sr2.s.SetSetting(ctx, sr2.team.ID, SettingMaxPriceGap, 10.0, "test"); err != nil {
		t.Fatal(err)
	}
	if out, err := sr2.filer.FileReady(ctx, 0); err != nil || len(out) != 1 || out[0].Status != "filed" {
		t.Fatalf("with 10%%: %+v %v", out, err)
	}
}

func TestSwapNotFiledWhenFilingIsOff(t *testing.T) {
	sr := readySwap(t, map[string]string{"40": jupitertest.JupMA40})
	sr.on = false
	out, err := sr.filer.FileReady(context.Background(), 0)
	if err != nil || len(out) != 1 || out[0].Status != "not_filed" {
		t.Fatalf("file: %+v %v", out, err)
	}
	p := sr.only(t)
	if p.Title != "Sell 50,000 JUP for USDC" {
		t.Fatalf("title %q", p.Title)
	}
	f, steps := sr.fix(t, p.ID)
	if f.Kind != "swap" || f.Rung != "" || f.RungReason != "Mandate did not look for a swap. "+FilingOff || len(steps) != 0 || f.MinReceived != nil {
		t.Fatalf("fix %+v", f)
	}
	if len(sr.jup.Asked) != 0 {
		t.Fatal("Jupiter was asked with filing off")
	}
}
