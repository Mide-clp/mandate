package checkup

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/setup"
	"github.com/mide-clp/mandate/internal/sizing"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/synth"
	"github.com/mide-clp/mandate/internal/vault"
)

// Defaults for a check-up's reading.
const (
	DefaultSpendTx   = 60 // transactions read to estimate spending
	DefaultMaxTokens = 30 // tokens priced (CoinGecko takes 30 addresses a call)
	DefaultTimeout   = 3 * time.Minute
)

// Progress steps a working check-up passes through, in order.
const (
	StepWaiting  = "waiting"
	StepAddress  = "reading_address"
	StepBalances = "reading_balances"
	StepPrices   = "reading_prices"
	StepPayments = "reading_payments"
	StepWriting  = "writing"
)

// Sentences a person reads.
const (
	SentenceNoPrices = "Prices could not be read right now."
	SentenceFailed   = "Mandate could not read this address on Solana just now. Nothing was counted against your hourly limit. Try again in a minute."
)

// Service runs check-ups in the background, a few at once.
type Service struct {
	Store *store.Store
	// CG is the live CoinGecko client with the check-ups' own daily
	// allowance (cg.Client.Allow). Without a key it would answer from
	// recordings, so then no price is read (Sample has its own).
	CG *cg.Client
	// RPC returns the Solana client, made at each use (its URL is read
	// from its key file each time).
	RPC    func() vault.Caller
	Sample *Sample
	Queue  *fairuse.Queue
	// Stables are counted as stablecoins (check.DefaultStables).
	Stables   []string
	SpendTx   int
	VaultTx   int
	MaxTokens int
	Timeout   time.Duration
	Now       func() time.Time
	// Base is the server's lifetime: a check-up stops when it ends.
	Base context.Context

	waiting atomic.Int64
}

// Sample is the sample team's check-up: its address (the multisig or its
// vault) is answered from the story and the recorded answers, labelled as
// sample data, with or without a key.
type Sample struct {
	Story    *story.Story
	Dir      string // the recorded answers (story.Fixtures)
	Multisig string
	Vault    string
	Members  int // everyone in the recorded Squads, the agent's key too
	CG       *cg.Client
}

// LoadSample reads the sample team's recorded Squads beside its story.
// sink stores the recorded answers like any other.
func LoadSample(st *story.Story, base string, sink cg.Sink) (*Sample, error) {
	dir := st.Fixtures
	if base != "" {
		dir = filepath.Join(base, st.Fixtures)
	}
	b, err := os.ReadFile(filepath.Join(dir, "chain.json"))
	if err != nil {
		return nil, err
	}
	var c synth.Chain
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	at := st.SampleAt()
	g := cg.New(func() string { return "" }, dir, sink)
	g.SetClock(func() time.Time { return at })
	return &Sample{Story: st, Dir: dir, Multisig: c.Multisig, Vault: c.Vault, Members: len(c.Members), CG: g}, nil
}

// IsSample reports whether address is the sample team's.
func (s *Service) IsSample(address string) bool {
	return s.Sample != nil && (address == s.Sample.Multisig || address == s.Sample.Vault)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Waiting is how many check-ups wait for a free place.
func (s *Service) Waiting() int { return int(s.waiting.Load()) }

// Start runs cu in the background, queued behind the check-ups already
// running (at most the queue's workers at once, requesters in turn).
func (s *Service) Start(cu store.Checkup, requester string) {
	base := s.Base
	if base == nil {
		base = context.Background()
	}
	s.waiting.Add(1)
	go func() {
		started := false
		err := s.Queue.Do(base, requester, func(ctx context.Context) error {
			started = true
			s.waiting.Add(-1)
			timeout := s.Timeout
			if timeout <= 0 {
				timeout = DefaultTimeout
			}
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return s.Run(ctx, cu)
		})
		if !started {
			s.waiting.Add(-1)
		}
		if err != nil {
			log.Printf("check-up %s of %s could not finish: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
			_ = s.Store.FailCheckup(context.Background(), cu.ID, SentenceFailed)
		}
	}()
}

func (s *Service) step(ctx context.Context, id, step, sentence string, extra map[string]any) {
	d := map[string]any{"sentence": sentence}
	for k, v := range extra {
		d[k] = v
	}
	_ = s.Store.CheckupStep(ctx, id, step, d)
}

// Steps are the sentences for each step, as the page shows them.
var Steps = map[string]string{
	StepWaiting:  "Waiting for other check-ups to finish. This takes about a minute. You can leave this page and come back to this link.",
	StepAddress:  "Reading the address on Solana.",
	StepBalances: "Reading what it holds.",
	StepPrices:   "Reading prices and pools from CoinGecko.",
	StepPayments: "Reading payments from the last 90 days.",
	StepWriting:  "Writing the check-up.",
}

// gathered is everything read, before the report is worked out.
type gathered struct {
	found   *Found
	sample  bool
	now     time.Time
	bals    *chainread.Balances
	balHash string
	// setup, Squads only
	setupIn  *setup.Input
	setupIDs struct{ threshold, signers, members, timeLock int64 }
	config   *string
	cg       *cg.Client
	noPrices bool
	// spending
	spendFrom string
	spend     *Spend
	spendUSD  *float64
	spendFact int64
}

// Run does one check-up and stores its report (or why it could not finish).
func (s *Service) Run(ctx context.Context, cu store.Checkup) error {
	sc := store.Scope{CheckupID: cu.ID}
	g := &gathered{now: s.now(), cg: s.CG}
	s.step(ctx, cu.ID, StepAddress, Steps[StepAddress], nil)
	var reader chainread.Reader
	if s.IsSample(cu.Address) {
		if err := s.readSample(ctx, sc, cu, g); err != nil {
			return err
		}
		reader = &chainread.Replay{Dir: s.Sample.Dir, Now: func() time.Time { return g.now }, Held: held(s.Sample.Story.Treasury.Holdings)}
	} else {
		c := s.RPC()
		addr, err := ParseAddress(cu.Address)
		if err != nil {
			return err
		}
		f, err := Classify(ctx, c, addr, s.VaultTx)
		if err != nil {
			return err
		}
		g.found = f
		if f.Treasury != nil {
			if err := s.setupFacts(ctx, sc, g, f.Treasury, false); err != nil {
				return err
			}
		}
		reader = &chainread.Live{Caller: c}
		g.noPrices = s.CG == nil || s.CG.Replaying()
	}
	if err := s.Store.CheckupKind(ctx, cu.ID, g.found.Kind); err != nil {
		return err
	}

	s.step(ctx, cu.ID, StepBalances, Steps[StepBalances], nil)
	bals, err := reader.Balances(ctx, g.found.Vault)
	if err != nil {
		return fmt.Errorf("balances: %w", err)
	}
	g.bals = bals
	g.balHash = s.saveRaw(ctx, bals.Raw, reader.Recorded())
	if !g.sample {
		g.now = bals.ReadAt.UTC()
		if g.now.IsZero() {
			g.now = s.now()
		}
	}
	notRead := s.trim(g)

	stables := s.Stables
	if len(stables) == 0 {
		stables = check.DefaultStables
	}
	if !g.noPrices {
		s.step(ctx, cu.ID, StepPrices, Steps[StepPrices], nil)
	}
	gth := check.Gather{Store: s.Store, CG: g.cg, NoPrices: g.noPrices, Names: knownName}
	pr, err := gth.Price(ctx, sc, bals, g.balHash, stables, g.found.Vault, g.now)
	if err != nil && !g.noPrices {
		// CoinGecko did not answer (or the day's allowance is used): amounts only.
		log.Printf("check-up %s of %s: prices could not be read: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
		g.noPrices = true
		gth.NoPrices = true
		pr, err = gth.Price(ctx, sc, bals, g.balHash, stables, g.found.Vault, g.now)
	}
	if err != nil {
		return err
	}
	in := measures.Inputs{Holdings: pr.Measures, StableMints: stables, Now: g.now, History: map[string][]measures.PricePoint{}}
	if !g.noPrices {
		// Pools for the largest token that is not a stablecoin only: the
		// exit figure reads its deepest pool.
		if top := largestMint(pr); top != "" {
			one := *pr
			one.Mints = []string{top}
			gth.Markets(ctx, sc, &one, &in)
		}
	}

	// Spending.
	if err := s.spending(ctx, sc, cu, g); err != nil {
		return err
	}
	if g.spendUSD != nil {
		in.MonthlyBurnUSD, in.BurnFactID = g.spendUSD, g.spendFact
	}

	s.step(ctx, cu.ID, StepWriting, Steps[StepWriting], nil)
	rep, err := s.report(ctx, sc, g, pr, in, notRead)
	if err != nil {
		return err
	}
	if err := s.Store.FinishCheckup(ctx, cu.ID, rep); err != nil {
		return err
	}
	log.Printf("check-up %s of %s is ready: %s", cu.ID[:4], Short(cu.Address), g.found.Kind)
	return nil
}

// readSample reads the sample team's Squads from the story and its
// recorded multisig.
func (s *Service) readSample(ctx context.Context, sc store.Scope, cu store.Checkup, g *gathered) error {
	sm := s.Sample
	g.sample, g.now, g.cg = true, sm.Story.SampleAt(), sm.CG
	rp := &chainread.Replay{Dir: sm.Dir, Now: func() time.Time { return g.now }}
	t, err := rp.Treasury(ctx, sm.Multisig, 0, "")
	if err != nil {
		return err
	}
	// The setup is the story's: its signatures needed, its people and its
	// time lock; the members (the agent's key too) are the recorded Squads'.
	t.Threshold = sm.Story.SignaturesNeeded
	t.Signers = len(sm.Story.Members)
	t.TimeLock = uint32(math.Round(sm.Story.TimeLockHours * 3600))
	t.ConfigAuthority = nil
	kind := KindSquads
	if cu.Address == sm.Vault {
		kind = KindSquadsVault
	}
	g.found = &Found{Kind: kind, Address: cu.Address, Multisig: sm.Multisig, Vault: sm.Vault, Treasury: t}
	return s.setupFacts(ctx, sc, g, t, true)
}

func (s *Service) saveRaw(ctx context.Context, rs []chainread.Raw, recorded bool) string {
	var last string
	for _, x := range rs {
		if err := s.Store.SaveRaw(ctx, "solana_rpc", "solana:"+x.Method, x.Method, x.Hash, x.Body, x.At, recorded); err == nil {
			last = x.Hash
		}
	}
	return last
}

// setupFacts stores the signing setup as facts read from Solana (the
// sample team's time lock is the story's, so it is declared).
func (s *Service) setupFacts(ctx context.Context, sc store.Scope, g *gathered, t *chainread.Treasury, sample bool) error {
	hash := s.saveRaw(ctx, t.Raw, sample)
	at := t.ReadAt
	if at.IsZero() || sample {
		at = g.now
	}
	chain := func(name, label string, v float64, unit string, text *string) (int64, error) {
		return s.Store.AddChain(ctx, sc, store.ChainFact{Name: name, Label: label, Subject: t.Multisig, SubjectLabel: "Your Squads",
			Unit: unit, Value: &v, Text: text, Slot: t.Slot, At: at, ResponseHash: hash, JSONPath: name})
	}
	var err error
	ids := &g.setupIDs
	if ids.threshold, err = chain("threshold", "Signatures needed", float64(t.Threshold), "count", nil); err != nil {
		return err
	}
	if ids.signers, err = chain("signers", "Signers", float64(t.Signers), "count", nil); err != nil {
		return err
	}
	members := len(t.Members)
	if sample {
		members = s.Sample.Members
	}
	if ids.members, err = chain("members", "Members", float64(members), "count", nil); err != nil {
		return err
	}
	lock := setup.Hours(t.TimeLock)
	secs := float64(t.TimeLock)
	if sample {
		ids.timeLock, err = s.Store.AddDerived(ctx, sc, store.Derived{Name: "time_lock", Label: "Time lock", Subject: t.Multisig, SubjectLabel: "Your Squads",
			Unit: "seconds", Value: &secs, Text: &lock, Source: "declared", Formula: "the sample team's time lock", At: at})
	} else {
		ids.timeLock, err = chain("time_lock", "Time lock", secs, "seconds", &lock)
	}
	if err != nil {
		return err
	}
	if t.ConfigAuthority != nil {
		c := Short(*t.ConfigAuthority)
		g.config = &c
	}
	g.setupIn = &setup.Input{Threshold: t.Threshold, Signers: t.Signers, Members: members, TimeLockSeconds: t.TimeLock, ConfigAuthority: t.ConfigAuthority != nil}
	return nil
}

// trim keeps the tokens a check-up prices when an address holds more than
// MaxTokens: SOL and stablecoins first, then the largest amounts.
func (s *Service) trim(g *gathered) int {
	max := s.MaxTokens
	if max <= 0 {
		max = DefaultMaxTokens
	}
	var items []chainread.Balance
	for _, b := range g.bals.Items {
		if b.Raw > 0 {
			items = append(items, b)
		}
	}
	if len(items) <= max {
		return 0
	}
	stable := map[string]bool{}
	for _, m := range check.DefaultStables {
		stable[m] = true
	}
	rank := func(b chainread.Balance) int {
		if b.Native || b.Mint == check.WSOL {
			return 0
		}
		if stable[b.Mint] {
			return 1
		}
		return 2
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := rank(items[i]), rank(items[j])
		if ri != rj {
			return ri < rj
		}
		return float64(items[i].Raw)/math.Pow10(items[i].Decimals) > float64(items[j].Raw)/math.Pow10(items[j].Decimals)
	})
	cut := len(items) - max
	g.bals.Items = items[:max]
	return cut
}

// spending finds the monthly spend: given with the check-up, the sample
// team's own, or estimated from payments read on Solana.
func (s *Service) spending(ctx context.Context, sc store.Scope, cu store.Checkup, g *gathered) error {
	switch {
	case cu.MonthlySpendUSD != nil:
		v := *cu.MonthlySpendUSD
		id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending (given with the check-up)", Subject: "checkup",
			SubjectLabel: "This check-up", Unit: "usd", Value: &v, Source: "declared", Formula: "given with the check-up", At: g.now})
		if err != nil {
			return err
		}
		g.spendFrom, g.spendUSD, g.spendFact = "given", &v, id
	case g.sample:
		v := s.Sample.Story.Treasury.MonthlySpendUSD
		id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending (set by " + s.Sample.Story.Team.Name + ")", Subject: "policy",
			SubjectLabel: "Their rules", Unit: "usd", Value: &v, Source: "declared", Formula: "set by the team", At: g.now})
		if err != nil {
			return err
		}
		g.spendFrom, g.spendUSD, g.spendFact = "team", &v, id
	default:
		stables := map[string]bool{}
		for _, m := range s.Stables {
			stables[m] = true
		}
		if len(stables) == 0 {
			for _, m := range check.DefaultStables {
				stables[m] = true
			}
		}
		maxTx := s.SpendTx
		if maxTx <= 0 {
			maxTx = DefaultSpendTx
		}
		s.step(ctx, cu.ID, StepPayments, Steps[StepPayments], nil)
		sp, err := EstimateSpend(ctx, s.RPC(), g.found.Vault, stables, g.now, maxTx, func(read, of int) {
			if read%10 == 0 || read == of {
				s.step(ctx, cu.ID, StepPayments, fmt.Sprintf("Reading payments from the last 90 days: %d of %d transactions.", read, of),
					map[string]any{"read": read, "of": of})
			}
		})
		if err != nil {
			// Spending is one part; the rest of the check-up still stands.
			log.Printf("check-up %s of %s: payments could not be read: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
			g.spendFrom = "none"
			return nil
		}
		g.spend = &sp
		g.spendFrom = "none"
		if sp.MonthlyUSD == nil {
			return nil
		}
		var parents []int64
		for _, p := range sp.Payments {
			if err := s.Store.SaveRaw(ctx, "solana_rpc", "solana:getTransaction", "getTransaction", p.Hash, p.Body, g.now, false); err != nil {
				return err
			}
			amt := p.Amount
			sym := knownName(p.Mint)
			id, err := s.Store.AddChain(ctx, sc, store.ChainFact{Name: "payment", Label: "Stablecoin payment out", Subject: p.Mint, SubjectLabel: sym,
				Unit: "usd", Value: &amt, Slot: p.Slot, At: p.At, ResponseHash: p.Hash, JSONPath: "meta.postTokenBalances"})
			if err != nil {
				return err
			}
			parents = append(parents, id)
		}
		m := *sp.MonthlyUSD
		id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending (estimated)", Subject: g.found.Vault,
			SubjectLabel: "Treasury", Unit: "usd", Value: &m, Formula: "stablecoin payments out ÷ days read × 30",
			Worked:  fmt.Sprintf("%s ÷ %s days × 30 = %s", reading.Exact(sp.TotalUSD), strconv.FormatFloat(math.Round(sp.Days*10)/10, 'f', -1, 64), reading.Money(m)),
			Parents: parents, At: g.now})
		if err != nil {
			return err
		}
		g.spendFrom, g.spendUSD, g.spendFact = "estimated", &m, id
	}
	return nil
}

// knownName names the tokens everyone holds when CoinGecko is not asked.
func knownName(mint string) string {
	switch mint {
	case check.WSOL:
		return "SOL"
	case check.DefaultStables[0]:
		return "USDC"
	case check.DefaultStables[1]:
		return "USDT"
	}
	return ""
}

// largestMint is the most valuable token that is not a stablecoin.
func largestMint(p *check.Priced) string {
	best, top := "", -1.0
	for _, h := range p.Measures {
		if p.Stable[h.Mint] || h.ValueUSD == nil {
			continue
		}
		if *h.ValueUSD > top {
			best, top = h.Mint, *h.ValueUSD
		}
	}
	return best
}

// held turns the story's whole-token holdings into the chain's balances.
func held(hs []story.Holding) []synth.ChainBalance {
	out := make([]synth.ChainBalance, 0, len(hs))
	for _, h := range hs {
		raw := int64(math.Round(h.Amount * math.Pow10(h.Decimals)))
		out = append(out, synth.ChainBalance{Mint: h.Mint, Raw: strconv.FormatInt(raw, 10), Decimals: h.Decimals, Native: h.Native})
	}
	return out
}

// starter is the limit Mandate's starter rules set for a measure.
func starter(metric string) float64 {
	for _, l := range seed.StarterPolicy() {
		if l.Metric == metric {
			return l.Threshold
		}
	}
	return 0
}

// ---- the report ----

func (s *Service) report(ctx context.Context, sc store.Scope, g *gathered, pr *check.Priced, in measures.Inputs, notRead int) (*Report, error) {
	f := g.found
	r := &Report{Version: 1, Address: f.Address, Short: Short(f.Address), Kind: f.Kind, KindWords: kindWords(f.Kind), Vault: f.Vault,
		AsOf: g.now, AsOfWords: g.now.Format("2 January 2006, 15:04") + " UTC", Replays: []any{}}
	if f.Kind != KindWallet {
		ms := f.Multisig
		idx := int(f.VaultIndex)
		r.Multisig, r.VaultIndex = &ms, &idx
	}
	if g.sample {
		r.Sample, r.Name = true, s.Sample.Story.Team.Name
		b := s.Sample.Story.Team.SampleBanner
		r.Banner = &b
	}
	limits := MoneyLimit{LargestShare: starter("largest_position_share"), StableShare: starter("stable_share"), RunwayMonths: starter("runway_months")}
	derive := func(metric string, res measures.Result) (int64, error) {
		if res.Value == nil {
			return 0, nil
		}
		m, _ := measures.Find(metric)
		return s.Store.AddDerived(ctx, sc, store.Derived{Name: metric, Label: m.Label, Subject: res.Subject, SubjectLabel: res.Subject,
			Unit: res.Unit, Value: res.Value, Formula: res.Formula, Worked: res.Worked, Parents: res.FactIDs, At: g.now})
	}
	var problems []Problem
	where := holder(f.Kind)

	// Money.
	mo := Money{PricesKnown: !g.noPrices && pr.Vault.TotalUSD != nil, Holdings: []Holding{}, Unpriced: []string{}, Notes: []string{}, Limits: limits}
	byMint := map[string]int{}
	for _, h := range pr.Holdings {
		hd := Holding{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, Stable: h.Stable, Amount: *fig(h.Amount, "tokens", h.AmountFact), Flag: h.Flag, FlagSentence: h.FlagSentence}
		t := pr.By[h.Mint]
		if t.A != nil {
			hd.PricePools = fig(*t.A, "usd", h.PriceAFact)
		}
		if t.B != nil {
			hd.PriceMarket = fig(*t.B, "usd", h.PriceBFact)
		}
		if h.PriceUSD != nil {
			hd.Price = fig(*h.PriceUSD, "usd", h.PriceAFact, h.PriceBFact)
		}
		if h.ValueUSD != nil {
			hd.Value = fig(*h.ValueUSD, "usd", h.ValueFact)
		} else if !g.noPrices {
			mo.Unpriced = append(mo.Unpriced, h.Symbol)
		}
		if h.Share != nil {
			hd.Share = fig(*h.Share, "share", h.ValueFact, pr.TotalFact)
		}
		if g.noPrices {
			hd.Flag, hd.FlagSentence = "unpriced", ""
		}
		byMint[h.Mint] = len(mo.Holdings)
		mo.Holdings = append(mo.Holdings, hd)
	}
	// Largest first, by value when known, else as read.
	sort.SliceStable(mo.Holdings, func(i, j int) bool {
		a, b := mo.Holdings[i].Value, mo.Holdings[j].Value
		switch {
		case a != nil && b != nil:
			return *a.Value > *b.Value
		case a != nil:
			return true
		}
		return false
	})
	if notRead > 0 {
		left := fmt.Sprintf("%d are left out", notRead)
		if notRead == 1 {
			left = "1 is left out"
		}
		mo.NotRead = &NotRead{Tokens: notRead, Sentence: fmt.Sprintf("Mandate read the %d largest of the %d tokens %s holds; %s.",
			len(mo.Holdings), len(mo.Holdings)+notRead, where, left)}
	}
	switch {
	case len(mo.Holdings) == 0:
		mo.Sentence = capFirst(where) + " holds no tokens and no SOL."
	case !mo.PricesKnown:
		mo.Sentence = SentenceNoPrices
	default:
		mo.Total = fig(*pr.Vault.TotalUSD, "usd", pr.TotalFact)
		mo.Sentence = fmt.Sprintf("%s holds %s.", capFirst(where), mo.Total.Display)
		if len(mo.Unpriced) > 0 {
			mo.Notes = append(mo.Notes, fmt.Sprintf("%s %s no price, so %s left out of the total.", joinAnd(mo.Unpriced),
				map[bool]string{true: "has", false: "have"}[len(mo.Unpriced) == 1], map[bool]string{true: "it is", false: "they are"}[len(mo.Unpriced) == 1]))
		}
	}
	if mo.PricesKnown {
		lg := measures.Compute("largest_position_share", nil, in)
		if id, err := derive("largest_position_share", lg); err != nil {
			return nil, err
		} else if lg.Value != nil && lg.Subject != "" {
			mint := ""
			for _, h := range pr.Measures {
				if h.Symbol == lg.Subject && !pr.Stable[h.Mint] {
					mint = h.Mint
				}
			}
			l := &Largest{Symbol: lg.Subject, Mint: mint, Share: fig(*lg.Value, "share", append([]int64{id}, lg.FactIDs...)...),
				Limit: limitFig(limits.LargestShare, "share"), Above: *lg.Value > limits.LargestShare}
			l.Sentence = fmt.Sprintf("%s is %s of %s. Mandate suggests no more than %s in one token.", l.Symbol, l.Share.Display, where, limitPercent(limits.LargestShare))
			mo.Largest = l
			if l.Above {
				problems = append(problems, Problem{Key: "largest", Part: "money", FactIDs: l.Share.FactIDs,
					Words: fmt.Sprintf("%s in one token (%s), above the suggested %s limit", l.Share.Display, l.Symbol, limitPercent(limits.LargestShare))})
			}
			mo.Exit = s.exit(ctx, sc, g, pr, in, mint)
		} else if lg.Reason != "" {
			mo.Notes = append(mo.Notes, lg.Reason)
		}
		ss := measures.Compute("stable_share", nil, in)
		if id, err := derive("stable_share", ss); err != nil {
			return nil, err
		} else if ss.Value != nil {
			st := &Stables{Share: fig(*ss.Value, "share", append([]int64{id}, ss.FactIDs...)...), Limit: limitFig(limits.StableShare, "share"),
				Below: *ss.Value < limits.StableShare}
			sum, ids := 0.0, []int64{}
			for _, h := range pr.Holdings {
				if h.Stable && h.ValueUSD != nil {
					sum += *h.ValueUSD
					ids = append(ids, h.ValueFact)
				}
			}
			st.Value = fig(sum, "usd", ids...)
			if sum == 0 {
				st.Sentence = fmt.Sprintf("%s holds no stablecoins. Mandate suggests at least %s in stablecoins.", capFirst(where), limitPercent(limits.StableShare))
			} else {
				st.Sentence = fmt.Sprintf("Stablecoins are %s of %s (%s). Mandate suggests at least %s.", st.Share.Display, where, st.Value.Display, limitPercent(limits.StableShare))
			}
			mo.Stablecoins = st
			if st.Below {
				problems = append(problems, Problem{Key: "stablecoins", Part: "money", FactIDs: st.Share.FactIDs,
					Words: fmt.Sprintf("stablecoins %s of %s, below the suggested %s", st.Share.Display, where, limitPercent(limits.StableShare))})
			}
		}
	}

	// Setup (Squads only): graded for the treasury's size when known.
	if g.setupIn != nil {
		in := *g.setupIn
		if mo.PricesKnown {
			v := *pr.Vault.TotalUSD
			in.TreasuryUSD = &v
		}
		gr := setup.Check(in)
		ids := g.setupIDs
		lock := float64(in.TimeLockSeconds)
		tl := Figure{Value: &lock, Unit: "seconds", Display: setup.Hours(in.TimeLockSeconds), FactIDs: nonZero([]int64{ids.timeLock})}
		r.Setup = &Setup{Grade: gr, Summary: gr.Summary(), Threshold: *fig(float64(in.Threshold), "count", ids.threshold),
			Signers: *fig(float64(in.Signers), "count", ids.signers), Members: *fig(float64(in.Members), "count", ids.members),
			TimeLock: tl, ConfigAuthority: g.config}
		if gr.Below > 0 {
			setupProblem := Problem{Key: "setup", Part: "setup", Words: "signing below the security standard",
				FactIDs: nonZero([]int64{ids.threshold, ids.signers, ids.timeLock, pr.TotalFact})}
			problems = append([]Problem{setupProblem}, problems...)
		}
	}

	// Runway.
	r.Runway = s.runway(ctx, g, pr, in, limits, derive, &problems)
	r.Money = mo
	r.Headline = headline(problems)
	r.Sources = []string{"Balances, members and payments read from Solana."}
	if mo.PricesKnown {
		r.Sources = append([]string{"Data by CoinGecko API"}, r.Sources...)
	}
	return r, nil
}

// exit works out how far selling a quarter of the largest token would move
// its price in its deepest pool.
func (s *Service) exit(ctx context.Context, sc store.Scope, g *gathered, pr *check.Priced, in measures.Inputs, mint string) *Exit {
	var h *measures.Holding
	for i := range in.Holdings {
		if in.Holdings[i].Mint == mint {
			h = &in.Holdings[i]
		}
	}
	if h == nil || h.PriceUSD == nil || h.ValueUSD == nil {
		return nil
	}
	e := &Exit{Symbol: h.Symbol, Mint: mint}
	qty := h.Amount / 4
	e.SellAmount = fig(qty, "tokens", h.FactIDs...)
	sellUSD := *h.ValueUSD / 4
	e.SellValue = fig(sellUSD, "usd", h.FactIDs...)
	e.SellValue.Display = "about " + reading.Money(about(sellUSD))
	var best *measures.Pool
	for i := range in.Pools {
		p := &in.Pools[i]
		if p.Mint == mint && p.ReserveUSD > 0 && (best == nil || p.ReserveUSD > best.ReserveUSD) {
			best = p
		}
	}
	if best == nil {
		e.Sentence = fmt.Sprintf("No pool for %s was found, so how far a sale would move its price is not known.", h.Symbol)
		return e
	}
	move, ok := sizing.PriceMove(sizing.Pool{Address: best.Address, DepthUSD: best.ReserveUSD, FeeRate: 0.0025}, *h.PriceUSD, qty)
	if !ok {
		e.Sentence = fmt.Sprintf("How far a sale of %s would move its price is not known.", h.Symbol)
		return e
	}
	parents := append(append([]int64{}, best.FactIDs...), h.FactIDs...)
	id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "price_move_quarter", Label: "Price move from selling a quarter of " + h.Symbol, Subject: mint,
		SubjectLabel: h.Symbol, Unit: "percent", Value: &move, Formula: "1 − (half the pool's depth ÷ (half its depth + a quarter of the holding))², deepest pool, 0.25% fee",
		Worked: fmt.Sprintf("selling %s %s (%s) into a pool %s deep moves the price %s", reading.Display(qty, "tokens"), h.Symbol, reading.Money(sellUSD),
			reading.Money(best.ReserveUSD), reading.Percent(move)), Parents: parents, At: g.now})
	if err != nil {
		return e
	}
	e.Known, e.Pool = true, best.Address
	e.PriceMove = fig(move, "percent", append([]int64{id}, parents...)...)
	e.PriceMove.Display = "about " + aboutPercent(move)
	e.PoolDepth = fig(best.ReserveUSD, "usd", best.FactIDs...)
	e.Sentence = fmt.Sprintf("Selling a quarter of the %s (%s %s, %s) would move its price %s.", h.Symbol, e.SellAmount.Display, h.Symbol,
		e.SellValue.Display, e.PriceMove.Display)
	return e
}

func (s *Service) runway(ctx context.Context, g *gathered, pr *check.Priced, in measures.Inputs, limits MoneyLimit,
	derive func(string, measures.Result) (int64, error), problems *[]Problem) Runway {
	rw := Runway{SpendFrom: g.spendFrom, Minimum: limitFig(limits.RunwayMonths, "months")}
	if g.spend != nil {
		rw.Payments, rw.TransactionsRead, rw.Days = len(g.spend.Payments), g.spend.Read, int(math.Round(g.spend.Days))
	}
	switch g.spendFrom {
	case "given":
		rw.SpendSentence = "At the monthly spending you gave."
	case "team":
		rw.SpendSentence = fmt.Sprintf("At the monthly spending %s set.", s.Sample.Story.Team.Name)
	case "estimated":
		period := "the last 90 days"
		if g.spend.Capped {
			period = fmt.Sprintf("the last %s (the %d most recent transactions)", plural(rw.Days, "day", "days"), rw.TransactionsRead)
		}
		rw.SpendSentence = fmt.Sprintf("Monthly spending is estimated from %s of stablecoins out of %s in %s.",
			plural(rw.Payments, "payment", "payments"), holder(g.found.Kind), period)
	}
	if g.spendUSD != nil {
		rw.MonthlySpend = fig(*g.spendUSD, "usd", g.spendFact)
	}
	if g.spendUSD == nil {
		if g.spend != nil {
			rw.Sentence = fmt.Sprintf("Runway is not known: no stablecoin payments left %s in the last 90 days. Give a monthly spend to work it out.", holder(g.found.Kind))
		} else {
			rw.Sentence = "Runway is not known: payments could not be read on Solana just now. Give a monthly spend to work it out."
		}
		return rw
	}
	if g.noPrices || pr.Vault.TotalUSD == nil {
		rw.Sentence = "Runway is not known: " + lowerFirst(SentenceNoPrices)
		return rw
	}
	res := measures.Compute("runway_months", nil, in)
	id, err := derive("runway_months", res)
	if err != nil || res.Value == nil {
		rw.Sentence = "Runway is not known: " + lowerFirst(res.Reason)
		if res.Reason == "" {
			rw.Sentence = "Runway is not known."
		}
		return rw
	}
	sum, ids := 0.0, []int64{}
	for _, h := range pr.Holdings {
		if h.Stable && h.ValueUSD != nil {
			sum += *h.ValueUSD
			ids = append(ids, h.ValueFact)
		}
	}
	rw.Known = true
	rw.Months = fig(*res.Value, "months", append([]int64{id}, res.FactIDs...)...)
	rw.Stablecoins = fig(sum, "usd", ids...)
	rw.Below = *res.Value < limits.RunwayMonths
	rw.Sentence = fmt.Sprintf("Stablecoins cover %s at %s a month.", rw.Months.Display, rw.MonthlySpend.Display)
	if sum == 0 {
		rw.Sentence = fmt.Sprintf("%s holds no stablecoins, so they cover 0 months at %s a month.", capFirst(holder(g.found.Kind)), rw.MonthlySpend.Display)
	}
	if rw.Below {
		rw.Sentence += fmt.Sprintf(" Mandate suggests at least %s.", reading.Value(limits.RunwayMonths, "months"))
		*problems = append(*problems, Problem{Key: "runway", Part: "runway", FactIDs: rw.Months.FactIDs,
			Words: fmt.Sprintf("stablecoins cover %s, below the suggested %s", rw.Months.Display, reading.Value(limits.RunwayMonths, "months"))})
	}
	return rw
}

// limitFig is a limit as the report prints it: "40%", "9 months".
func limitFig(v float64, unit string) *Figure {
	f := fig(v, unit)
	f.Display = reading.Value(v, unit)
	return f
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// Parse is ParseAddress returning the canonical form.
func Parse(s string) (string, error) {
	k, err := ParseAddress(s)
	if err != nil {
		return "", err
	}
	return k.String(), nil
}
