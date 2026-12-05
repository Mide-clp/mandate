package checkup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/setup"
	"github.com/mide-clp/mandate/internal/sizing"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/synth"
	"github.com/mide-clp/mandate/internal/valuation"
	"github.com/mide-clp/mandate/internal/vault"
)

// Defaults for a check-up's reading.
const (
	DefaultSpendTx   = 60 // transactions read to work out the spending
	DefaultMaxTokens = 30 // tokens priced (CoinGecko takes 30 addresses a call)
	DefaultPoolReads = 10 // tokens whose pools are read (days to sell, the exit)
	DefaultTimeout   = 3 * time.Minute
)

// The five reads a working check-up goes through, in order, after waiting
// for a free place.
const (
	StepWaiting    = "waiting"
	StepAddress    = "reading_address"
	StepBalances   = "reading_balances"
	StepPrices     = "reading_prices"
	StepPayments   = "reading_payments"
	StepMarketDays = "market_days"
)

// Read is one of the five reads as "What Mandate is doing" lists them.
type Read struct {
	Step   string `json:"step"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Reads are the five reads, in order.
var Reads = []Read{
	{StepAddress, "Find the address on Solana", "Is it a Squads, a Squads treasury or a wallet?"},
	{StepBalances, "List what it holds", "SOL and every token"},
	{StepPrices, "Get each token's price from CoinGecko", "Two prices for each token, and where it trades"},
	{StepPayments, "Work out the spending", "What left it in the last 90 days, apart from swaps"},
	{StepMarketDays, "See what 2 bad market days would do to what it holds", "10 Oct 2025 and 11 Mar 2023"},
}

// Sentences a person reads.
const (
	SentenceNoPrices = "Mandate could not get prices just now."
	// SentenceNoCoinGecko is the money's line when this copy has no
	// connection to CoinGecko at all (not one that failed).
	SentenceNoCoinGecko = "This copy of Mandate has no connection to CoinGecko, so it cannot get prices."
	SentenceNotFound    = "There is nothing to check at this address. It is not a Squads, and it holds no tokens Mandate has a price for. If you copied it from the Squads app, copy the address under Settings, then paste it again."
	// HeadlineSampleOnly and SentenceSampleOnly answer a real address on a
	// copy with no Solana connection: it shows the sample only.
	HeadlineSampleOnly = "Mandate is showing sample data only."
	SentenceSampleOnly = "It has no connection to Solana here, so it cannot check other addresses. Nothing was saved."
)

const notCounted = "Nothing was saved, and this try does not use up one of your check-ups for today. Try again in a minute."

// SentenceFailed is why a check-up could not finish when Solana was asked
// and did not answer.
func SentenceFailed(at time.Time) string {
	return fmt.Sprintf("Solana did not answer at %s UTC. %s", at.UTC().Format("15:04"), notCounted)
}

// SentenceTooLong is why a check-up stopped when it ran out of time.
func SentenceTooLong(at time.Time, d time.Duration) string {
	return fmt.Sprintf("The check-up took longer than %d minutes, so Mandate stopped it at %s UTC. %s", int(d.Minutes()), at.UTC().Format("15:04"), notCounted)
}

// SentenceFault is why a check-up stopped on a fault inside Mandate, with
// Solana and CoinGecko answering.
func SentenceFault(at time.Time) string {
	return fmt.Sprintf("Mandate could not finish this check-up at %s UTC because of a problem on its own side. %s", at.UTC().Format("15:04"), notCounted)
}

// errSolana marks an error from a call to Solana.
type errSolana struct{ err error }

func (e errSolana) Error() string { return "solana: " + e.err.Error() }
func (e errSolana) Unwrap() error { return e.err }

// solanaCaller marks every error its Caller returns as Solana's.
type solanaCaller struct{ c vault.Caller }

func (s solanaCaller) Call(ctx context.Context, method string, params any, out any) error {
	if err := s.c.Call(ctx, method, params, out); err != nil {
		return errSolana{err}
	}
	return nil
}

// errNotFound: not a Squads and nothing to price.
var errNotFound = errors.New("nothing to check")

// Service runs check-ups in the background, a few at once.
type Service struct {
	Store *store.Store
	// CG is the live CoinGecko client with the check-ups' own daily
	// allowance (cg.Client.Allow). Without a key it would answer from
	// recordings, so then no price is read (Sample has its own).
	CG *cg.Client
	// RPC returns the Solana client, made at each use (its URL is read
	// from its key file each time).
	RPC func() vault.Caller
	// Connected reports whether this copy has a Solana connection set up
	// (nil: it has). Without one it checks the sample only.
	Connected func() bool
	Sample    *Sample
	Queue     *fairuse.Queue
	// Stables are counted as stablecoins (check.DefaultStables).
	Stables   []string
	SpendTx   int
	VaultTx   int
	MaxTokens int
	PoolReads int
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
	return &Sample{Story: st, Dir: dir, Multisig: c.Multisig, Vault: c.Vault, CG: g}, nil
}

// ReadsAddresses reports whether this copy can check an address that is
// not the sample team's.
func (s *Service) ReadsAddresses() bool { return s.Connected == nil || s.Connected() }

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
			s.fail(cu, err)
		}
	}()
}

func (s *Service) fail(cu store.Checkup, err error) {
	ctx := context.Background()
	if errors.Is(err, errNotFound) {
		_ = s.Store.FailCheckup(ctx, cu.ID, store.CheckupNotFound, SentenceNotFound)
		return
	}
	log.Printf("check-up %s of %s could not finish: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
	_ = s.Store.FailCheckup(ctx, cu.ID, store.CheckupFailed, s.failSentence(err))
}

// failSentence says why a check-up stopped: Solana did not answer, it ran
// out of time, or a fault inside Mandate. Never Solana's when Solana was
// not the cause.
func (s *Service) failSentence(err error) string {
	var sol errSolana
	switch {
	case errors.As(err, &sol):
		return SentenceFailed(s.now())
	case errors.Is(err, context.DeadlineExceeded):
		d := s.Timeout
		if d <= 0 {
			d = DefaultTimeout
		}
		return SentenceTooLong(s.now(), d)
	}
	return SentenceFault(s.now())
}

func (s *Service) step(ctx context.Context, id, step string, detail map[string]any) {
	_ = s.Store.CheckupStep(ctx, id, step, detail)
}

// gathered is everything read, before the report is worked out.
type gathered struct {
	found   *Found
	sample  bool
	now     time.Time
	bals    *chainread.Balances
	balHash string
	cg      *cg.Client
	// Squads only
	setupIn  *setup.Input
	setupIDs map[string]int64 // threshold, signers, timelock, config, limits
	config   *string
	// prices
	noPrices bool
	priceErr bool
	// noCG: this copy has no connection to CoinGecko (not one that failed)
	noCG    bool
	priceAt time.Time
	usedUp  bool // the check-ups' CoinGecko calls for today are used
	// spending
	spendFrom  string
	spend      *Spend
	spendErr   bool
	spendUSD   *float64
	spendFact  int64
	valued     *Valued
	paymentIDs []int64
}

// noPricesWhy is the line and the reason when a check-up has no prices:
// this copy has no CoinGecko connection, today's calls are used, or
// CoinGecko did not answer.
func (g *gathered) noPricesWhy() (line, why string) {
	switch {
	case g.noCG:
		return SentenceNoCoinGecko, ""
	case g.usedUp:
		return SentenceNoPrices, "Mandate has used all of today's CoinGecko prices for check-ups. More are free from 00:00 UTC."
	}
	return SentenceNoPrices, fmt.Sprintf("CoinGecko did not answer at %s UTC.", g.priceAt.UTC().Format("15:04"))
}

// Run does one check-up and stores its report (or returns why it could
// not finish: errNotFound, or a read that failed).
func (s *Service) Run(ctx context.Context, cu store.Checkup) error {
	sc := store.Scope{CheckupID: cu.ID}
	g := &gathered{now: s.now(), cg: s.CG, setupIDs: map[string]int64{}}
	s.step(ctx, cu.ID, StepAddress, nil)
	var reader chainread.Reader
	if s.IsSample(cu.Address) {
		if err := s.readSample(ctx, sc, cu, g); err != nil {
			return err
		}
		reader = &chainread.Replay{Dir: s.Sample.Dir, Now: func() time.Time { return g.now }, Held: held(s.Sample.Story.Treasury.Holdings)}
	} else {
		c := solanaCaller{s.RPC()}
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
			s.spendingLimits(ctx, sc, g, c, f.Multisig)
		}
		reader = &chainread.Live{Caller: c}
		g.noPrices = s.CG == nil || s.CG.Replaying()
		g.noCG = g.noPrices
	}
	if err := s.Store.CheckupKind(ctx, cu.ID, g.found.Kind); err != nil {
		return err
	}

	s.step(ctx, cu.ID, StepBalances, nil)
	bals, err := reader.Balances(ctx, g.found.Vault)
	if err != nil {
		return fmt.Errorf("balances: %w", err)
	}
	g.bals = bals
	g.balHash = s.saveRaw(ctx, bals.Raw, reader.Recorded())
	if !g.sample && !bals.ReadAt.IsZero() {
		g.now = bals.ReadAt.UTC()
	}
	notRead := s.trim(g)
	if g.found.Kind == KindWallet && len(g.bals.Items) == 0 {
		return errNotFound
	}

	stables := s.stables()
	s.step(ctx, cu.ID, StepPrices, map[string]any{"tokens": len(g.bals.Items)})
	gth := check.Gather{Store: s.Store, CG: g.cg, NoPrices: g.noPrices, Names: knownName, StablePools: true}
	pr, err := gth.Price(ctx, sc, bals, g.balHash, stables, g.found.Vault, g.now)
	if err != nil && !g.noPrices {
		// CoinGecko did not answer (or the day's allowance is used): amounts only.
		log.Printf("check-up %s of %s: prices could not be read: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
		g.noPrices, g.priceErr, g.priceAt = true, true, s.now()
		g.usedUp = errors.Is(err, cg.ErrAllowanceUsed)
		gth.NoPrices = true
		pr, err = gth.Price(ctx, sc, bals, g.balHash, stables, g.found.Vault, g.now)
	}
	if err != nil {
		return err
	}
	if g.found.Kind == KindWallet && !g.noPrices && pr.Vault.TotalUSD == nil {
		return errNotFound // a plain wallet holding nothing CoinGecko can price
	}
	in := measures.Inputs{Holdings: pr.Measures, StableMints: stables, Now: g.now, History: map[string][]measures.PricePoint{}}
	if !g.noPrices {
		one := *pr
		one.Mints = topByValue(pr, s.poolReads())
		gth.Markets(ctx, sc, &one, &in)
	}
	b := &builder{s: s, sc: sc, g: g, pr: pr, in: in, notRead: notRead}
	rep, err := b.start()
	if err != nil {
		return err
	}
	_ = s.Store.CheckupReport(ctx, cu.ID, rep)

	s.step(ctx, cu.ID, StepPayments, nil)
	if err := s.spending(ctx, sc, cu, g, pr); err != nil {
		return err
	}
	if g.spendUSD != nil {
		b.in.MonthlyBurnUSD, b.in.BurnFactID = g.spendUSD, g.spendFact
	}
	if err := b.runway(); err != nil {
		return err
	}
	b.r.Done = append(b.r.Done, "runway")
	b.parts()
	_ = s.Store.CheckupReport(ctx, cu.ID, b.r)

	s.step(ctx, cu.ID, StepMarketDays, nil)
	b.finish(ctx, func(date string) { s.step(ctx, cu.ID, StepMarketDays, map[string]any{"day": date}) })
	if err := s.Store.FinishCheckup(ctx, cu.ID, b.r); err != nil {
		return err
	}
	log.Printf("check-up %s of %s is ready: %s", cu.ID[:4], Short(cu.Address), g.found.Kind)
	return nil
}

func (s *Service) stables() []string {
	if len(s.Stables) > 0 {
		return s.Stables
	}
	return check.DefaultStables
}

func (s *Service) poolReads() int {
	if s.PoolReads > 0 {
		return s.PoolReads
	}
	return DefaultPoolReads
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
	// time lock (the agent's key is not counted).
	t.Threshold = sm.Story.SignaturesNeeded
	t.Signers = len(sm.Story.Members)
	t.TimeLock = uint32(math.Round(sm.Story.TimeLockHours * 3600))
	t.ConfigAuthority = nil
	kind := KindSquads
	if cu.Address == sm.Vault {
		kind = KindSquadsVault
	}
	g.found = &Found{Kind: kind, Address: cu.Address, Multisig: sm.Multisig, Vault: sm.Vault, Treasury: t}
	if err := s.setupFacts(ctx, sc, g, t, true); err != nil {
		return err
	}
	// The sample team has no spending limits.
	zero := 0
	none := "None"
	v := 0.0
	id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "spending_limits", Label: "Amounts a member can spend alone", Subject: t.Multisig,
		SubjectLabel: "Your Squads", Unit: "count", Value: &v, Text: &none, Source: "declared", Formula: "the sample team has none", At: g.now})
	if err != nil {
		return err
	}
	g.setupIn.SpendingLimits, g.setupIDs["limits"] = &zero, id
	return nil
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
	ids := g.setupIDs
	if ids["threshold"], err = chain("threshold", "Signers who must approve", float64(t.Threshold), "count", nil); err != nil {
		return err
	}
	if ids["signers"], err = chain("signers", "Members who can approve", float64(t.Signers), "count", nil); err != nil {
		return err
	}
	lock := setup.Hours(t.TimeLock)
	secs := float64(t.TimeLock)
	if sample {
		ids["timelock"], err = s.Store.AddDerived(ctx, sc, store.Derived{Name: "time_lock", Label: "Waiting time before money moves", Subject: t.Multisig, SubjectLabel: "Your Squads",
			Unit: "seconds", Value: &secs, Text: &lock, Source: "declared", Formula: "the sample team's waiting time before money moves", At: at})
	} else {
		ids["timelock"], err = chain("time_lock", "Waiting time before money moves", secs, "seconds", &lock)
	}
	if err != nil {
		return err
	}
	who := "The signers together"
	has := 0.0
	if t.ConfigAuthority != nil {
		who, has = "One settings key", 1
		c := Short(*t.ConfigAuthority)
		g.config = &c
	}
	if ids["config"], err = chain("config_authority", "Who can change the signers", has, "count", &who); err != nil {
		return err
	}
	g.setupIn = &setup.Input{Threshold: t.Threshold, Signers: t.Signers, TimeLockSeconds: t.TimeLock, ConfigAuthority: t.ConfigAuthority != nil}
	return nil
}

// spendingLimits counts the spending limits on the main treasury and
// stores the read; when Solana does not answer it stays not known.
func (s *Service) spendingLimits(ctx context.Context, sc store.Scope, g *gathered, c vault.Caller, multisig string) {
	n, body, err := SpendingLimits(ctx, c, multisig)
	if err != nil {
		log.Printf("check-up of %s: spending limits could not be read: %s", Short(multisig), clients.RedactText(err.Error()))
		return
	}
	raw := chainread.Raw{Method: "getProgramAccounts", Body: body, At: g.now, Hash: hashOf(body)}
	hash := s.saveRaw(ctx, []chainread.Raw{raw}, false)
	v := float64(n)
	text := "None"
	if n > 0 {
		text = strconv.Itoa(n)
	}
	id, err := s.Store.AddChain(ctx, sc, store.ChainFact{Name: "spending_limits", Label: "Amounts a member can spend alone", Subject: multisig,
		SubjectLabel: "Your Squads", Unit: "count", Value: &v, Text: &text, At: g.now, ResponseHash: hash, JSONPath: "result.length"})
	if err != nil {
		return
	}
	g.setupIn.SpendingLimits, g.setupIDs["limits"] = &n, id
}

// trim keeps the tokens a check-up prices when an address holds more than
// MaxTokens: SOL and stablecoins first, then the largest amounts.
func (s *Service) trim(g *gathered) int {
	limit := s.MaxTokens
	if limit <= 0 {
		limit = DefaultMaxTokens
	}
	var items []chainread.Balance
	for _, b := range g.bals.Items {
		if b.Raw > 0 {
			items = append(items, b)
		}
	}
	g.bals.Items = items
	if len(items) <= limit {
		return 0
	}
	stable := map[string]bool{}
	for _, m := range s.stables() {
		stable[m] = true
	}
	rank := func(b chainread.Balance) int {
		switch {
		case b.Native || b.Mint == check.WSOL:
			return 0
		case stable[b.Mint]:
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
	g.bals.Items = items[:limit]
	return len(items) - limit
}

// spending finds the monthly spend: given with the check-up, the sample
// team's own, or what left the treasury in the last 90 days apart from
// swaps, at today's prices.
func (s *Service) spending(ctx context.Context, sc store.Scope, cu store.Checkup, g *gathered, pr *check.Priced) error {
	declared := func(v float64, label, subject, subjectLabel, formula string) (int64, error) {
		return s.Store.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: label, Subject: subject, SubjectLabel: subjectLabel,
			Unit: "usd", Value: &v, Source: "declared", Formula: formula, At: g.now})
	}
	switch {
	case cu.MonthlySpendUSD != nil:
		v := *cu.MonthlySpendUSD
		id, err := declared(v, "Monthly spending (given with the check-up)", "checkup", "This check-up", "given with the check-up")
		if err != nil {
			return err
		}
		g.spendFrom, g.spendUSD, g.spendFact = "given", &v, id
		return nil
	case g.sample:
		v := s.Sample.Story.Treasury.MonthlySpendUSD
		id, err := declared(v, "Monthly spending (set by the example team)", "policy", "Their rules", "set by the example team")
		if err != nil {
			return err
		}
		g.spendFrom, g.spendUSD, g.spendFact = "team", &v, id
		return nil
	}
	g.spendFrom = "none"
	maxTx := s.SpendTx
	if maxTx <= 0 {
		maxTx = DefaultSpendTx
	}
	sp, err := EstimateSpend(ctx, solanaCaller{s.RPC()}, g.found.Vault, g.now, maxTx, func(read, of int) {
		if read%10 == 0 || read == of {
			s.step(ctx, cu.ID, StepPayments, map[string]any{"read": read, "of": of})
		}
	})
	if err != nil {
		// Spending is one part; the rest of the check-up still stands.
		log.Printf("check-up %s of %s: payments could not be read: %s", cu.ID[:4], Short(cu.Address), clients.RedactText(err.Error()))
		g.spendErr = true
		return nil
	}
	g.spend = &sp
	if g.noPrices {
		return nil
	}
	prices := map[string]float64{}
	for _, h := range pr.Measures {
		if h.PriceUSD != nil {
			prices[h.Mint] = *h.PriceUSD
		}
	}
	v := sp.Value(prices)
	g.valued = &v
	if v.MonthlyUSD == nil {
		return nil
	}
	for k, i := range v.Counted {
		p := sp.Payments[i]
		if err := s.Store.SaveRaw(ctx, "solana_rpc", "solana:getTransaction", "getTransaction", p.Hash, p.Body, g.now, false); err != nil {
			return err
		}
		usd := v.USD[k]
		id, err := s.Store.AddChain(ctx, sc, store.ChainFact{Name: "paid_out", Label: "Left the treasury: " + outWords(p.Out, pr.Labels),
			Subject: g.found.Vault, SubjectLabel: "Treasury", Unit: "usd", Value: &usd, Slot: p.Slot, At: p.At, ResponseHash: p.Hash,
			JSONPath: "meta.postTokenBalances"})
		if err != nil {
			return err
		}
		g.paymentIDs = append(g.paymentIDs, id)
	}
	m := *v.MonthlyUSD
	id, err := s.Store.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending", Subject: g.found.Vault,
		SubjectLabel: "Treasury", Unit: "usd", Value: &m,
		Formula: "what left the treasury apart from swaps, at today's prices ÷ days read × 30",
		Worked:  fmt.Sprintf("%s ÷ %s days × 30 = %s", reading.Exact(v.TotalUSD), strconv.FormatFloat(math.Round(sp.Days*10)/10, 'f', -1, 64), reading.Money(m)),
		Parents: g.paymentIDs, At: g.now})
	if err != nil {
		return err
	}
	g.spendFrom, g.spendUSD, g.spendFact = "estimated", &m, id
	return nil
}

// outWords names what one payment sent: "3,000 USDC and 2.5 SOL".
func outWords(out map[string]float64, labels map[string]string) string {
	var parts []string
	for m, amt := range out {
		sym := labels[m]
		if sym == "" {
			sym = knownName(m)
		}
		if sym == "" {
			sym = Short(m)
		}
		parts = append(parts, reading.Display(amt, "tokens")+" "+sym)
	}
	sort.Strings(parts)
	return joinAnd(parts)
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

// topByValue is the n most valuable tokens.
func topByValue(p *check.Priced, n int) []string {
	type kv struct {
		mint string
		v    float64
	}
	var xs []kv
	for _, h := range p.Measures {
		if h.ValueUSD != nil {
			xs = append(xs, kv{h.Mint, *h.ValueUSD})
		}
	}
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].v > xs[j].v })
	var out []string
	for i := 0; i < len(xs) && i < n; i++ {
		out = append(out, xs[i].mint)
	}
	return out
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

// maxProposalUSD caps the fix's sale: the sample team's own cap, else the
// station's default for a team that has set none.
func (s *Service) maxProposalUSD(g *gathered) float64 {
	if g.sample && s.Sample.Story.Team.MaxProposalUSD > 0 {
		return s.Sample.Story.Team.MaxProposalUSD
	}
	return station.DefaultMaxProposalUSD
}

// Parse is ParseAddress returning the canonical form.
func Parse(s string) (string, error) {
	k, err := ParseAddress(s)
	if err != nil {
		return "", err
	}
	return k.String(), nil
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ---- the report, part by part ----

type builder struct {
	s       *Service
	sc      store.Scope
	g       *gathered
	pr      *check.Priced
	in      measures.Inputs
	notRead int
	r       *Report
	limits  struct{ largest, runway float64 }
	largest *measures.Holding
}

func (b *builder) derive(metric string, res measures.Result) (int64, error) {
	if res.Value == nil {
		return 0, nil
	}
	label := reading.MetricLabel(metric)
	return b.s.Store.AddDerived(context.Background(), b.sc, store.Derived{Name: metric, Label: label, Subject: res.Subject, SubjectLabel: res.Subject,
		Unit: res.Unit, Value: res.Value, Formula: res.Formula, Worked: res.Worked, Parents: res.FactIDs, At: b.g.now})
}

// start writes everything but the runway and the fix: the address, the
// money and the signing setup (graded for the treasury's size).
func (b *builder) start() (*Report, error) {
	g, f := b.g, b.g.found
	b.limits.largest, b.limits.runway = starter("largest_position_share"), starter("runway_months")
	r := &Report{Version: 1, Address: f.Address, Short: Short(f.Address), Kind: f.Kind, KindWords: kindWords(f.Kind), Vault: f.Vault,
		VaultShort: Short(f.Vault), AsOf: g.now, AsOfWords: g.now.Format("2 Jan 2006, 15:04") + " UTC", MarketDays: MarketDays(),
		Sources: []string{"Balances and signers from Solana"}}
	if f.Kind != KindWallet {
		ms := f.Multisig
		idx := int(f.VaultIndex)
		r.Multisig, r.VaultIndex = &ms, &idx
	}
	if g.sample {
		r.Sample = true
		bn := b.s.Sample.Story.Team.SampleBanner
		r.Banner = &bn
	}
	b.r = r
	if err := b.money(); err != nil {
		return nil, err
	}
	if err := b.signing(); err != nil {
		return nil, err
	}
	r.Runway = Runway{ScaleMonths: 18, Minimum: limitFig(b.limits.runway, "months"), LeftOut: []string{}}
	r.Fix = Fix{Path: []string{}}
	r.Done = []string{"signing", "money"}
	b.parts()
	return r, nil
}

func (b *builder) money() error {
	g, pr, r := b.g, b.pr, b.r
	where := holder(g.found.Kind)
	mo := Money{PricesKnown: !g.noPrices && pr.Vault.TotalUSD != nil, Holdings: []Holding{}, Unpriced: []string{}, CouldNotCheck: []string{},
		Limit: limitFig(b.limits.largest, "share")}
	if !g.noPrices {
		for _, h := range pr.Holdings {
			if h.ValueUSD == nil {
				mo.Unpriced = append(mo.Unpriced, h.Symbol)
			}
		}
	}
	mo.Partial = mo.PricesKnown && len(mo.Unpriced) > 0

	// The largest token that is not a stablecoin, against the 40% line.
	var lgUnknown string // why the largest token's share could not be worked out
	if mo.PricesKnown {
		lg := measures.Compute("largest_position_share", nil, b.in)
		if lg.Value == nil {
			lgUnknown = b.shareUnknown()
		}
		id, err := b.derive("largest_position_share", lg)
		if err != nil {
			return err
		}
		if lg.Value != nil && lg.Subject != "" {
			for i := range b.in.Holdings {
				h := &b.in.Holdings[i]
				if h.Symbol == lg.Subject && !pr.Stable[h.Mint] {
					b.largest = h
				}
			}
			if b.largest != nil {
				mo.Largest = &Largest{Symbol: lg.Subject, Mint: b.largest.Mint, Share: fig(*lg.Value, "share", append([]int64{id}, lg.FactIDs...)...),
					Limit: limitFig(b.limits.largest, "share"), Above: *lg.Value > b.limits.largest}
				mo.Exit = b.exit()
			}
		}
		sum, ids := 0.0, []int64{}
		for _, h := range pr.Holdings {
			if h.Stable && h.ValueUSD != nil {
				sum += *h.ValueUSD
				ids = append(ids, h.ValueFact)
			}
		}
		mo.Stables = fig(sum, "usd", ids...)
	}

	// The token table.
	for _, h := range pr.Holdings {
		t := pr.By[h.Mint]
		hd := Holding{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, Stable: h.Stable, Amount: fig(h.Amount, "tokens", h.AmountFact), Flag: h.Flag}
		if t != nil && t.A != nil {
			hd.PricePools = fig(*t.A, "usd", h.PriceAFact)
		}
		if t != nil && t.B != nil {
			hd.PriceMarket = fig(*t.B, "usd", h.PriceBFact)
		}
		if h.PriceUSD != nil {
			hd.Price = fig(*h.PriceUSD, "usd", h.PriceAFact, h.PriceBFact)
		}
		if h.ValueUSD != nil {
			hd.Value = fig(*h.ValueUSD, "usd", h.ValueFact)
		}
		if h.Share != nil {
			hd.Share = fig(*h.Share, "share", h.ValueFact, pr.TotalFact)
		}
		switch {
		case g.noPrices:
			hd.Flag = "unpriced"
		case h.ValueUSD == nil:
			hd.Note = "No price from CoinGecko. Left out of the total"
		case mo.Largest != nil && mo.Largest.Above && h.Mint == mo.Largest.Mint:
			hd.Note = fmt.Sprintf("Over the %s Mandate suggests", mo.Limit.Display)
		case h.Flag == valuation.FlagPricesDisagree && hd.PricePools != nil && hd.PriceMarket != nil && h.GapPct != nil:
			// the two prices in plain words, without "tolerance"
			hd.Note = fmt.Sprintf("Its two prices differ by %s: %s from its pools, %s from CoinGecko's market price",
				reading.Display(*h.GapPct/100, "share"), hd.PricePools.Display, hd.PriceMarket.Display)
		case h.FlagSentence != "":
			hd.Note = strings.TrimSuffix(h.FlagSentence, ".")
		}
		if h.ValueUSD != nil {
			res := measures.Compute("days_to_exit", measures.Params{"mint": h.Mint}, b.in)
			if res.Value != nil {
				id, err := b.derive("days_to_exit", res)
				if err != nil {
					return err
				}
				hd.DaysToSell = fig(*res.Value, "days", append([]int64{id}, res.FactIDs...)...)
				hd.DaysToSell.Display = daysWords(*res.Value)
			}
		}
		mo.Holdings = append(mo.Holdings, hd)
	}
	sort.SliceStable(mo.Holdings, func(i, j int) bool {
		a, c := mo.Holdings[i].Value, mo.Holdings[j].Value
		switch {
		case a != nil && c != nil:
			return *a.Value > *c.Value
		case a != nil:
			return true
		}
		return false
	})
	if b.notRead > 0 {
		left := fmt.Sprintf("%d are left out", b.notRead)
		if b.notRead == 1 {
			left = "1 is left out"
		}
		mo.NotRead = &NotRead{Tokens: b.notRead, Sentence: fmt.Sprintf("Mandate read the %d largest of the %d tokens %s holds; %s.",
			len(mo.Holdings), len(mo.Holdings)+b.notRead, where, left)}
	}

	// Grade, line and what it says.
	unpricedWords := joinAnd(mo.Unpriced)
	switch {
	case len(mo.Holdings) == 0:
		mo.Grade, mo.Line = GradeGood, capFirst(where)+" holds no tokens and no SOL"
	case !mo.PricesKnown:
		line, why := g.noPricesWhy()
		mo.Grade, mo.Line, mo.Say = GradeUnknown, line, strings.TrimSpace(why+" You can see how many of each token there are, but not what they are worth.")
		mo.CouldNotCheck = append(mo.CouldNotCheck, strings.TrimSpace("What each token is worth. "+line+" "+why))
	default:
		mo.Total = fig(*pr.Vault.TotalUSD, "usd", pr.TotalFact)
		mo.TotalWords = "in " + where
		if mo.Partial {
			mo.TotalWords = "of the tokens Mandate has prices for; " + unpricedWords + " left out"
			if len(mo.Unpriced) > 3 {
				// a wallet can hold dozens with no price: count them, the table names each
				mo.TotalWords = fmt.Sprintf("of the tokens Mandate has prices for; %d with no price left out", len(mo.Unpriced))
			}
		}
		suggest := fmt.Sprintf("Mandate suggests keeping any one token at %s or less.", mo.Limit.Display)
		your := strings.Replace(where, "the ", "your ", 1)
		if l := mo.Largest; l == nil && lgUnknown != "" {
			// Never "everything is in stablecoins" when the share could not be worked out.
			mo.Grade, mo.Line, mo.Say = GradeUnknown, "Mandate could not work out how much of "+your+" is in one token.", lgUnknown+" "+suggest
			// Two prices that disagree, but the same answer at either: say the
			// range and grade it. No sale is sized from such prices.
			if bd, ok := b.shareBounds(); ok && (bd.lo > b.limits.largest || bd.hi <= b.limits.largest) {
				rng := "Between " + reading.Display(bd.lo, "share") + " and " + reading.Display(bd.hi, "share")
				if reading.Display(bd.lo, "share") == reading.Display(bd.hi, "share") {
					rng = reading.Display(bd.lo, "share")
				}
				mo.Line = fmt.Sprintf("%s of %s is in one token, %s.", rng, your, bd.sym)
				mo.Say = fmt.Sprintf("CoinGecko gives %s two prices that differ by %s, so Mandate works out the share at both. ", bd.sym, reading.Display(bd.gap, "share")) + suggest
				mo.Grade = GradeGood
				if bd.lo > b.limits.largest {
					mo.Grade = GradeWork
					mo.CouldNotCheck = append(mo.CouldNotCheck, fmt.Sprintf("How much %s to sell. Mandate does not work out a sale while its two prices disagree.", bd.sym))
				}
			}
		} else if l == nil && mo.Stables != nil && mo.Stables.Value != nil && *mo.Stables.Value > 0 {
			mo.Grade, mo.Line, mo.Say = GradeGood, "Everything is in stablecoins", suggest
			if mo.Partial {
				mo.Line = "Every token Mandate has a price for is a stablecoin"
			}
		} else if l == nil {
			mo.Grade, mo.Line, mo.Say = GradeUnknown, "Mandate could not work out how much of "+your+" is in one token.", suggest
		} else {
			if mo.Partial {
				mo.Line = fmt.Sprintf("%s of the tokens Mandate has prices for is in one token, %s.", l.Share.Display, l.Symbol)
			} else {
				mo.Line = fmt.Sprintf("%s of %s is in one token, %s.", l.Share.Display, your, l.Symbol)
			}
			mo.Say = suggest
			if mo.Partial {
				pron := "they are"
				if len(mo.Unpriced) == 1 {
					pron = "it is"
				}
				mo.Say = fmt.Sprintf("CoinGecko has no price for %s, so %s left out of the shares. ", unpricedWords, pron) + suggest
			}
			if mo.Exit != nil && mo.Exit.PriceMove != nil {
				mo.Say += fmt.Sprintf(" If you sold a quarter of your %s, its price would drop %s.", l.Symbol, mo.Exit.PriceMove.Display)
			} else if mo.Exit != nil {
				mo.CouldNotCheck = append(mo.CouldNotCheck, fmt.Sprintf("How far a sale would push the %s price down. CoinGecko did not say how much its biggest market holds at %s UTC, and Mandate does not guess it.",
					l.Symbol, g.now.Format("15:04")))
			}
			mo.Grade = GradeGood
			if l.Above {
				mo.Grade = GradeWork
			}
		}
		if mo.Partial && mo.Grade == GradeGood {
			mo.Grade = GradeUnknown
		}
		r.Sources = append([]string{"Data by CoinGecko API"}, r.Sources...)
	}
	r.Money = mo
	return nil
}

// shareUnknown says why the largest token's share could not be worked
// out: two prices that disagree, or no price.
func (b *builder) shareUnknown() string {
	for _, h := range b.pr.Holdings {
		if h.Flag == valuation.FlagPricesDisagree {
			gap := ""
			if h.GapPct != nil {
				gap = " by " + reading.Display(*h.GapPct/100, "share")
			}
			return fmt.Sprintf("The two prices Mandate got for %s differ%s. That is more than the %s%% it accepts, so it does not work out shares from them.", h.Symbol, gap,
				strconv.FormatFloat(valuation.DefaultTolerance*100, 'f', -1, 64))
		}
	}
	return "No token in it has a price Mandate can use."
}

type bounds struct {
	sym         string
	lo, hi, gap float64
}

// shareBounds is the largest non-stablecoin's share worked out at both of
// each token's prices: lo with that token at its lower price and the rest at
// their higher, hi the other way round. ok is false when a token with a
// value has neither price, or nothing is held but stablecoins.
func (b *builder) shareBounds() (bounds, bool) {
	type hv struct {
		sym, mint string
		lo, hi    float64
		stable    bool
	}
	var hs []hv
	gap := 0.0
	for _, h := range b.pr.Holdings {
		if h.ValueUSD == nil {
			continue // unpriced: already left out of every share
		}
		t := b.pr.By[h.Mint]
		lo, hi := *h.ValueUSD, *h.ValueUSD
		if h.Flag == valuation.FlagPricesDisagree {
			if t == nil || t.A == nil || t.B == nil {
				return bounds{}, false
			}
			lo, hi = h.Amount*math.Min(*t.A, *t.B), h.Amount*math.Max(*t.A, *t.B)
			if h.GapPct != nil && *h.GapPct/100 > gap {
				gap = *h.GapPct / 100
			}
		}
		hs = append(hs, hv{sym: h.Symbol, mint: h.Mint, lo: lo, hi: hi, stable: h.Stable})
	}
	var out bounds
	found := false
	for i, x := range hs {
		if x.stable {
			continue
		}
		othersLo, othersHi := 0.0, 0.0
		for j, y := range hs {
			if j != i {
				othersLo += y.lo
				othersHi += y.hi
			}
		}
		if x.lo+othersHi <= 0 || x.hi+othersLo <= 0 {
			continue
		}
		lo, hi := x.lo/(x.lo+othersHi), x.hi/(x.hi+othersLo)
		if !found || hi > out.hi {
			out.sym = x.sym
		}
		out.lo, out.hi = math.Max(out.lo, lo), math.Max(out.hi, hi)
		found = true
	}
	out.gap = gap
	return out, found && gap > 0
}

// exit works out how far selling a quarter of the largest token would move
// its price in its deepest pool.
func (b *builder) exit() *Exit {
	h := b.largest
	if h == nil || h.PriceUSD == nil || h.ValueUSD == nil {
		return nil
	}
	e := &Exit{Symbol: h.Symbol, Mint: h.Mint}
	qty := h.Amount / 4
	e.SellAmount = fig(qty, "tokens", h.FactIDs...)
	sellUSD := *h.ValueUSD / 4
	e.SellValue = fig(sellUSD, "usd", h.FactIDs...)
	e.SellValue.Display = "about " + reading.Money(about(sellUSD))
	var best *measures.Pool
	for i := range b.in.Pools {
		p := &b.in.Pools[i]
		if p.Mint == h.Mint && p.ReserveUSD > 0 && (best == nil || p.ReserveUSD > best.ReserveUSD) {
			best = p
		}
	}
	if best == nil {
		e.Sentence = fmt.Sprintf("Mandate found no market for %s, so it could not check how far a sale would push its price down.", h.Symbol)
		return e
	}
	move, ok := sizing.PriceMove(sizing.Pool{Address: best.Address, DepthUSD: best.ReserveUSD, FeeRate: 0.0025}, *h.PriceUSD, qty)
	if !ok {
		e.Sentence = fmt.Sprintf("Mandate could not check how far a sale of %s would push its price down.", h.Symbol)
		return e
	}
	parents := append(append([]int64{}, best.FactIDs...), h.FactIDs...)
	id, err := b.s.Store.AddDerived(context.Background(), b.sc, store.Derived{Name: "price_move_quarter", Label: "Price move from selling a quarter of the " + h.Symbol,
		Subject: h.Mint, SubjectLabel: h.Symbol, Unit: "percent", Value: &move,
		Formula: "how far the price falls in its deepest pool (half its depth on each side, constant product, after a 0.25% fee)",
		Worked: fmt.Sprintf("Selling %s %s (about %s) against %s of pool depth", reading.Display(qty, "tokens"), h.Symbol, reading.Money(about(sellUSD)),
			reading.Money(best.ReserveUSD)), Parents: parents, At: b.g.now})
	if err != nil {
		return e
	}
	e.Pool = best.Address
	e.PriceMove = fig(move, "percent", append([]int64{id}, parents...)...)
	e.PriceMove.Display = "about " + aboutPercent(move)
	e.PoolDepth = fig(best.ReserveUSD, "usd", best.FactIDs...)
	e.Sentence = fmt.Sprintf("If you sold a quarter of your %s (%s %s, %s), its price would drop %s.", h.Symbol, e.SellAmount.Display, h.Symbol,
		e.SellValue.Display, e.PriceMove.Display)
	return e
}

func (b *builder) signing() error {
	g := b.g
	if g.setupIn == nil {
		return nil
	}
	ctx := context.Background()
	in := *g.setupIn
	if b.r.Money.PricesKnown {
		v := *b.pr.Vault.TotalUSD
		in.TreasuryUSD = &v
	}
	gr := setup.Check(in)
	ids := g.setupIDs
	facts := map[string][]int64{
		"threshold": nonZero([]int64{ids["threshold"], ids["signers"]}),
		"timelock":  nonZero([]int64{ids["timelock"]}),
		"config":    nonZero([]int64{ids["config"]}),
		"limits":    nonZero([]int64{ids["limits"]}),
	}
	rowFormula := func(key string) string {
		for _, r := range gr.Rows {
			if r.Key == key {
				return r.Formula
			}
		}
		return ""
	}
	spare := float64(in.Signers - in.Threshold)
	id, err := b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "spare_signers", Label: "Signers you could lose", Subject: g.found.Multisig, SubjectLabel: "Your Squads",
		Unit: "count", Value: &spare, Formula: rowFormula("spare"), Parents: facts["threshold"], At: g.now})
	if err != nil {
		return err
	}
	facts["spare"] = []int64{id}
	want := fmt.Sprintf("At least %d of %d", gr.Tier.MinThreshold, gr.Tier.MinSigners)
	id, err = b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "standard", Label: "What the standard asks", Subject: setup.SourceURL, SubjectLabel: setup.SourceName,
		Text: &want, Source: "declared",
		Formula: fmt.Sprintf("%s, Squads page (%s): %s for %s; never 1 of N.", setup.SourceName, setup.SourceURL, lowerFirst(want), gr.Tier.Name), At: g.now})
	if err != nil {
		return err
	}
	facts["std"] = []int64{id}
	if gr.Drift != "" {
		drift := "2 of 5, no waiting time"
		id, err = b.s.Store.AddDerived(ctx, b.sc, store.Derived{Name: "drift", Label: "Drift's setup", Subject: setup.DriftURL, SubjectLabel: setup.DriftName,
			Text: &drift, Source: "declared", Formula: fmt.Sprintf("As reported by %s after the loss on 1 April 2026 (%s).", setup.DriftName, setup.DriftURL), At: g.now})
		if err != nil {
			return err
		}
		facts["drift"] = []int64{id}
	}
	b.r.Signing = &Signing{Grade: gr, Facts: facts, ConfigAuthority: g.config, Retry: in.SpendingLimits == nil}
	b.r.Sources = append(b.r.Sources, "Who must sign checked against the "+setup.SourceName)
	return nil
}

func (b *builder) runway() error {
	g, pr := b.g, b.pr
	rw := &b.r.Runway
	rw.SpendFrom = g.spendFrom
	where := holder(g.found.Kind)
	if g.spend != nil {
		rw.Payments, rw.TransactionsRead, rw.Days = len(g.spend.Payments), g.spend.Read, int(math.Round(g.spend.Days))
		if g.valued != nil {
			rw.Payments = len(g.valued.Counted)
			for _, m := range g.valued.LeftOut {
				sym := pr.Labels[m]
				if sym == "" {
					sym = knownName(m)
				}
				if sym == "" {
					sym = Short(m)
				}
				rw.LeftOut = append(rw.LeftOut, sym)
			}
		}
	}
	if g.spendUSD != nil {
		rw.MonthlySpend = fig(*g.spendUSD, "usd", g.spendFact)
	}
	var how string
	switch g.spendFrom {
	case "given":
		how = "the spending you gave"
	case "team":
		how = "the spending the example team set"
	case "estimated":
		how = "the average that left " + where + " over the last 90 days, apart from swaps"
		period := "over the last 90 days"
		if g.spend.Capped {
			how = fmt.Sprintf("the average that left %s over the last %s, apart from swaps", where, plural(rw.Days, "day", "days"))
			period = fmt.Sprintf("over the last %s (its %d most recent transactions)", plural(rw.Days, "day", "days"), rw.TransactionsRead)
		}
		rw.Note = fmt.Sprintf("Mandate valued what left %s %s at today's prices.", where, period)
		if len(rw.LeftOut) > 0 {
			pron := "them"
			if len(rw.LeftOut) == 1 {
				pron = "it"
			}
			rw.Note += fmt.Sprintf(" %s %s no price today, so what was paid in %s is left out.", joinAnd(rw.LeftOut), verb(len(rw.LeftOut), "has", "have"), pron)
		}
	}
	unknown := func(say string, retry bool) error {
		rw.Grade, rw.Line, rw.Say, rw.Retry = GradeUnknown, "Mandate could not work out your runway.", say, retry
		return nil
	}
	switch {
	case g.noPrices:
		line, _ := g.noPricesWhy()
		return unknown(line, g.priceErr)
	case g.spendErr:
		return unknown("Mandate could not get what left "+where+" from Solana just now.", true)
	case g.spendUSD == nil:
		return unknown(fmt.Sprintf("Nothing left %s in the last 90 days apart from swaps, so there is no spending to divide by. Give a monthly spend to work it out.", where), false)
	}
	res := measures.Compute("runway_months", nil, b.in)
	id, err := b.derive("runway_months", res)
	if err != nil {
		return err
	}
	if res.Value == nil {
		return unknown(capFirst(strings.TrimPrefix(res.Reason, "Could not check: ")), false)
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
	rw.Grade = GradeGood
	rw.Line = "Your stablecoins cover " + rw.Months.Display + " of spending."
	rw.Say = fmt.Sprintf("That is %s in stablecoins at %s a month, %s.", rw.Stablecoins.Display, rw.MonthlySpend.Display, how)
	if *res.Value < b.limits.runway {
		rw.Grade = GradeWork
		rw.Say += fmt.Sprintf(" Mandate suggests at least %s.", rw.Minimum.Display)
	}
	return nil
}

// finish writes the fix and the four lines.
func (b *builder) finish(ctx context.Context, onDay func(date string)) {
	b.fix()
	b.marketDays(ctx, onDay)
	b.r.Done = append(b.r.Done, "days", "fix")
	b.parts()
}

// fix sizes the sale that brings the largest token back inside the
// suggested limit, in code from pool depth, as the agent would.
func (b *builder) fix() {
	g, r := b.g, b.r
	fx := Fix{Limit: limitFig(b.limits.largest, "share"), Path: []string{}}
	none := func(sentence string) {
		fx.Status, fx.StatusWords, fx.Sentence = "none", "No fix", sentence
		r.Fix = fx
	}
	l := r.Money.Largest
	switch {
	case !r.Money.PricesKnown:
		none("Mandate needs prices to work out a fix, and could not get them just now.")
		return
	case l == nil || !l.Above:
		fx.Status, fx.StatusWords = "not_needed", "Nothing to fix"
		fx.Sentence = fmt.Sprintf("No token is above the %s Mandate suggests, so there is nothing to sell.", fx.Limit.Display)
		r.Fix = fx
		return
	}
	fx.Fixes = l.Share
	line := store.Line{Metric: "largest_position_share", Op: "lte", Threshold: b.limits.largest}
	res := station.Size(line, store.Policy{StableMints: b.s.stables()}, b.in, sizing.Caps{MaxUSD: b.s.maxProposalUSD(g)})
	var plan *sizing.Plan
	for i := range res.Plans {
		if res.Plans[i].WithinCaps {
			plan = &res.Plans[i]
			break
		}
	}
	if res.NoPlan || plan == nil {
		why := capFirst(res.Reason)
		if why == "" {
			why = "No sale fits inside the limits on pool depth and a day's trading."
		}
		none(why)
		return
	}
	min := story.MinReceived(plan.ExpectedOut, filing.DefaultSlippageBps)
	fx.Title = filing.SwapTitle(plan.SellAmount, plan.SellSymbol, plan.BuySymbol, &min)
	sell := plan.SellAmount
	id, err := b.s.Store.AddDerived(context.Background(), b.sc, store.Derived{Name: "fix_sell", Label: "The fix: " + fx.Title, Subject: plan.SellMint,
		SubjectLabel: plan.SellSymbol, Unit: "tokens", Value: &sell,
		Formula: "the smallest sale that brings the token back inside the limit, within the caps on pool depth and a day's trading",
		Worked:  plan.Sentence, Parents: plan.FactIDs, At: g.now})
	if err != nil {
		none("The fix could not be worked out just now.")
		return
	}
	ids := append([]int64{id}, plan.FactIDs...)
	fx.SellSymbol, fx.BuySymbol = plan.SellSymbol, plan.BuySymbol
	fx.SellAmount = fig(plan.SellAmount, "tokens", ids...)
	fx.SellAmount.Display = filing.FewTokens(plan.SellAmount) // as the title says it, never rounded up
	fx.MinReceived = fig(min, "tokens", ids...)
	fx.Worth = fig(plan.SellUSD, "usd", ids...)
	fx.Worth.Display = "about " + reading.Money(about(plan.SellUSD))
	fx.Step, fx.Steps = plan.Step, plan.Steps
	if plan.ReadingAfter != nil {
		fx.After = fig(*plan.ReadingAfter, "share", ids...)
	}
	where := holder(g.found.Kind)
	b.moneyAfterFix(plan, fx)
	fx.Sentence = fmt.Sprintf("That is %s of %s.", fx.Worth.Display, plan.SellSymbol)
	if fx.After != nil {
		if plan.RestoresLine {
			fx.Sentence += fmt.Sprintf(" Afterwards %s would be %s of %s, within the %s limit.", plan.SellSymbol, fx.After.Display, where, fx.Limit.Display)
		} else {
			fx.Sentence += fmt.Sprintf(" This is step %d of %d. Afterwards %s would be %s of %s, still over the %s limit.", plan.Step, plan.Steps, plan.SellSymbol,
				fx.After.Display, where, fx.Limit.Display)
		}
	}
	if g.found.Kind == KindWallet {
		fx.Status, fx.StatusWords = "yourself", "You make it yourself"
		fx.Sentence += " This is a plain wallet, so Mandate cannot propose the fix. It shows you the sale and you make it yourself."
	} else {
		fx.Status, fx.StatusWords = "ready", "Ready to propose"
		fx.Sentence += " Mandate runs its 4 safety checks again before it proposes this."
		fx.Path = []string{
			"Sign in with a wallet that can sign for this Squads, then choose your rules.",
			"Add the agent's key in Squads. Mandate only ever proposes; a person approves in Squads.",
			"The agent proposes the fix. Your signers approve or reject it in Squads.",
		}
		fx.Never = "The agent never moves money on its own."
	}
	r.Fix = fx
}

// moneyAfterFix says the money's one sale as the fix sizes it, so the
// money part, the fix and the problem name the same sale and the same
// price drop (product review 2, N6): "Mandate suggests keeping any one
// token at 40% or less. Selling 19,315 JUP, the fix below, would bring it
// to 40.0% and drop its price about 0.80%."
func (b *builder) moneyAfterFix(plan *sizing.Plan, fx Fix) {
	mo := &b.r.Money
	if b.largest == nil || b.largest.Amount <= 0 || fx.After == nil || !plan.RestoresLine || mo.Partial {
		return
	}
	mo.Say = fmt.Sprintf("Mandate suggests keeping any one token at %s or less. Selling %s %s, the fix below, would bring it to %s",
		mo.Limit.Display, fx.SellAmount.Display, plan.SellSymbol, fx.After.Display)
	if plan.PriceImpactPct > 0 {
		mo.Say += " and drop its price about " + aboutPercent(plan.PriceImpactPct)
	}
	mo.Say += "."
}

// parts writes the four lines and the verdict from what is done.
func (b *builder) parts() {
	r := b.r
	done := map[string]bool{}
	for _, d := range r.Done {
		done[d] = true
	}
	part := func(id, name, grade, line, say string, retry bool) Part {
		if !done[id] {
			return Part{ID: id, Name: name}
		}
		return Part{ID: id, Name: name, Grade: grade, GradeWords: GradeWords[grade], Line: line, Say: say, Retry: retry && grade == GradeUnknown}
	}
	var sign Part
	if r.Signing == nil {
		sign = part("signing", "Who must sign", GradeNone, "One key controls this wallet.", "Whoever holds that key can move everything. Mandate only checks who must sign for a Squads.", false)
	} else {
		sign = part("signing", "Who must sign", r.Signing.Grade.Grade, r.Signing.Line, r.Signing.Say, false)
	}
	r.Parts = []Part{
		sign,
		part("money", "Money", r.Money.Grade, r.Money.Line, r.Money.Say, b.g.priceErr),
		part("runway", "Runway", r.Runway.Grade, r.Runway.Line, r.Runway.Say, r.Runway.Retry),
		daysLine(part, r.MarketDays),
	}
	r.Verdict = verdict(r.Kind, r.Parts, r.Fix.Status == "ready" || r.Fix.Status == "yourself")
}
