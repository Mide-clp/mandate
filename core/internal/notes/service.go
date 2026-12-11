package notes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/reading"
)

// Reader reads the M2 measures of one token (internal/tokenmeasures).
type Reader interface {
	Read(ctx context.Context, t Token) ([]Reading, error)
}

// Chain reads a wallet's balances (internal/chainread).
type Chain interface {
	Balances(ctx context.Context, owner string) (*chainread.Balances, error)
}

// Market is the CoinGecko reads the notes make themselves: names and
// prices of a wallet's tokens, and SOL's price for the call.
type Market interface {
	TokensMulti(ctx context.Context, mints []string) (map[string]cg.TokenMeta, error)
	SimplePrice(ctx context.Context, ids []string, subject map[string]string, labels map[string]string) (map[string]cg.Draft, error)
}

// WSOL is SOL's address: native and wrapped SOL are one holding under it.
const WSOL = "So11111111111111111111111111111111111111112"

// ErrDayLimit marks a note not started because a day's limit is reached
// (the notes' daily count or AI allowance, or the visitor's own share).
var ErrDayLimit = errors.New("the day's note limits are reached")

// FailsPerCoinDay is how many failed notes a coin may have in a day before
// no more is started on it until 00:00 UTC: a failed note still costs.
const FailsPerCoinDay = 2

// ErrPaused marks a note not started because notes are switched off.
var ErrPaused = errors.New("notes are switched off")

// MaxHoldings is the most of a wallet's holdings researched by default
// (holdingrules.Default.MaxCoins).
const MaxHoldings = 25

// CacheFor is how long a coin's note serves every visitor.
const CacheFor = 24 * time.Hour

// Service writes and serves notes.
type Service struct {
	DB     DB
	Chain  Chain
	Market Market
	Reader Reader // nil until the M2 readers are wired: no note is queued
	// Thesis, when set, writes the notes: Ask queues the coin's fact pack
	// and the thesis pipeline gives the note its words (thesis.go).
	Thesis   ThesisQueue
	Measures func() []Measure // the closed M2 list
	Stables  []string
	// Rules decide which holdings get research; zero: those in force (holdingrules.Current).
	Rules holdingrules.Rules
	// OwnersPerDay is how many wallets whose owner signed in (owners.go)
	// are passed a UTC day at most; 0 passes none.
	OwnersPerDay int
	// Ready says whether notes can be written now (live CoinGecko and a
	// Gemini key); why says what is missing.
	Ready    func() (ok bool, why string)
	Killed   func(ctx context.Context) bool
	DailyUSD float64 // the notes' daily AI limit
	// AllLeft is what is left today of the one ceiling over all of
	// Mandate's AI work (notes, teams, the research engine); ok false when
	// it cannot be read, and then no AI call is made. Nil: the notes' own
	// limit only.
	AllLeft func(ctx context.Context) (usd float64, ok bool)
	// PerNoteUSD is the most one note may cost (DefaultPerNoteUSD when 0).
	PerNoteUSD float64
	PerDay     int // notes queued a day at most
	Now        func() time.Time
	saidMu     sync.Mutex
	said       string
	retryMu    sync.Mutex
	lastCheck  time.Time // the latest ProviderCheck (retry.go)
	ModelInfo  func(ctx context.Context) any
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// sayOnce logs a sentence when it differs from the last one.
func (s *Service) sayOnce(msg string) {
	s.saidMu.Lock()
	defer s.saidMu.Unlock()
	if msg != s.said {
		log.Printf("notes: %s", msg)
		s.said = msg
	}
}

// BudgetLeft is what is left of the notes' daily AI limit.
// DefaultPerNoteUSD is the most one note may cost in AI calls, and
// CallReserveUSD what one more call may cost: a call is made only while
// the note's spend plus the reserve is inside the cap, so no note ends
// above it.
const (
	DefaultPerNoteUSD = 0.06
	CallReserveUSD    = 0.03
)

func (s *Service) perNote() float64 {
	if s.PerNoteUSD > 0 {
		return s.PerNoteUSD
	}
	return DefaultPerNoteUSD
}

// NoteLeft is what a note's next AI call may spend: the smaller of the
// day's remaining limit and the note's own cap less what it has spent,
// each less the reserve for one call. Zero or less: no call is made.
func (s *Service) NoteLeft(ctx context.Context, noteID int64) float64 {
	var spent float64
	if err := s.DB.Pool.QueryRow(ctx, `select coalesce(sum(usd), 0)::float8 from mandate.analyst_cost where note_id = $1`, noteID).Scan(&spent); err != nil {
		return 0
	}
	reserve := math.Min(CallReserveUSD, s.perNote()/2)
	return math.Min(s.BudgetLeft(ctx), s.perNote()-spent) - reserve
}

func (s *Service) BudgetLeft(ctx context.Context) float64 {
	spent, err := s.DB.SpentToday(ctx, s.now())
	if err != nil {
		return 0
	}
	left := s.DailyUSD - spent
	// the one ceiling for all of Mandate's AI work in a day
	if s.AllLeft != nil {
		all, ok := s.AllLeft(ctx)
		if !ok {
			return 0
		}
		left = math.Min(left, all)
	}
	return math.Max(0, left)
}

// canQueue says whether another note may be queued now, and why not.
func (s *Service) canQueue(ctx context.Context) (bool, string) {
	if s.Reader == nil && s.Thesis == nil {
		return false, "the measure readers are not wired yet; no note is written"
	}
	if s.Ready != nil {
		if ok, why := s.Ready(); !ok {
			return false, why
		}
	}
	if s.Killed != nil && s.Killed(ctx) {
		return false, "Stop everything is on"
	}
	// Room for this note and every note still being written, each at its
	// cap: the day's limit is never passed by notes already started.
	var writing int
	_ = s.DB.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note where status = 'writing'`).Scan(&writing)
	if s.BudgetLeft(ctx) < s.perNote()*float64(writing+1) {
		return false, "the notes' daily AI limit is spent"
	}
	// The AI provider turned the last two notes away (a key or billing
	// problem): start no more, so no CoinGecko calls are spent on notes that
	// cannot be written.
	if _, refused, err := s.DB.ProviderRefused(ctx, s.now().Add(-RefusalWindow)); err == nil && refused {
		return false, "the last two notes were refused, so no note starts until one can be written"
	}
	if s.PerDay > 0 {
		if n, err := s.DB.WrittenToday(ctx, s.now()); err != nil || n >= s.PerDay {
			return false, fmt.Sprintf("%d notes were started today, the daily limit", s.PerDay)
		}
	}
	return true, ""
}

// RefusalWindow is how far back two refused notes stop new ones.
const RefusalWindow = 30 * time.Minute

// CanStart says whether a note may be started now, and why not.
func (s *Service) CanStart(ctx context.Context) (bool, string) { return s.canQueue(ctx) }

// Pass passes the wallets whose owner signed in within the last 7 days
// (PassOwners, within its caps): each judged holding without a note from
// the last 24 hours gets one. It returns how many notes it started.
func (s *Service) Pass(ctx context.Context) (int, error) {
	if ok, why := s.canQueue(ctx); !ok {
		s.sayOnce(why)
		return 0, nil
	}
	return s.PassOwners(ctx)
}

// ReadWallet reads a wallet's largest holdings and stores them, once a day:
// a read from the last 24 hours is reused.
func (s *Service) ReadWallet(ctx context.Context, address string) ([]Holding, error) {
	return s.readWallet(ctx, address, false)
}

// ReadWalletNow reads a wallet from Solana now, whatever the age of its
// last read: the caller (a wallet being opened) has decided it is too old.
func (s *Service) ReadWalletNow(ctx context.Context, address string) ([]Holding, error) {
	return s.readWallet(ctx, address, true)
}

func (s *Service) readWallet(ctx context.Context, address string, fresh bool) ([]Holding, error) {
	wh := WalletHash(address)
	if _, at, hs, _, err := s.DB.Holdings(ctx, wh); !fresh && err == nil && at != nil && s.now().Sub(*at) < CacheFor && !Outdated(hs) {
		return hs, nil
	}
	bals, err := s.Chain.Balances(ctx, address)
	if err != nil {
		return nil, err
	}
	at := s.now()
	stable := map[string]bool{}
	for _, m := range s.Stables {
		stable[m] = true
	}
	var mints []string
	amount := map[string]float64{}
	for _, b := range bals.Items {
		if b.Raw == 0 {
			continue
		}
		if _, seen := amount[b.Mint]; !seen && !b.Native && b.Mint != WSOL {
			mints = append(mints, b.Mint) // once a coin, however many token accounts hold it
		}
		amount[b.Mint] += float64(b.Raw) / math.Pow10(b.Decimals)
	}
	sort.Strings(mints)
	meta := map[string]cg.TokenMeta{}
	for i := 0; i < len(mints) && i < 90; i += 30 {
		j := min(i+30, len(mints))
		got, err := s.Market.TokensMulti(ctx, mints[i:j])
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			meta[k] = v
		}
	}
	type row struct {
		h     Holding
		price *cg.Draft
	}
	// Only the coins CoinGecko was asked about (the first 90) are counted.
	var rows []row
	if a := amount[WSOL]; a > 0 {
		p, err := s.Market.SimplePrice(ctx, []string{"solana"}, map[string]string{"solana": WSOL}, map[string]string{"solana": "SOL"})
		if err != nil {
			return nil, err
		}
		r := row{h: Holding{Mint: WSOL, Symbol: "SOL", Name: "Solana"}}
		if d, ok := p["solana"]; ok {
			r.price = &d
		}
		rows = append(rows, r)
	}
	listed := map[string]bool{WSOL: true}
	for i, m := range mints {
		if i >= 90 {
			break
		}
		r := row{h: Holding{Mint: m}}
		if t, ok := meta[m]; ok {
			listed[m] = true
			r.h.Symbol, r.h.Name, r.h.Trades24h, r.h.PoolUSD = t.Symbol, t.Name, t.Trades24h, t.ReserveUSD
			if t.PriceUSD != nil && t.PriceUSD.Value != nil && *t.PriceUSD.Value > 0 {
				r.price = t.PriceUSD
			}
		}
		rows = append(rows, r)
	}
	for i := range rows {
		if a, ok := amount[rows[i].h.Mint]; ok {
			rows[i].h.Amount = &a
		}
		if rows[i].price != nil && rows[i].price.Value != nil {
			v := amount[rows[i].h.Mint] * *rows[i].price.Value
			rows[i].h.ValueUSD = &v
		}
	}
	// a coin in CoinGecko's USD stablecoin category priced within 2% of $1
	// counts as a stablecoin too (so it is not researched as a coin)
	if sc, ok := s.Market.(interface {
		USDStablecoins(context.Context) (map[string]bool, error)
	}); ok {
		if cat, err := sc.USDStablecoins(ctx); err == nil {
			for _, r := range rows {
				if t, ok := meta[r.h.Mint]; ok && cat[t.CoinID] && r.price != nil && r.price.Value != nil && math.Abs(*r.price.Value-1) <= 0.02 {
					stable[r.h.Mint] = true
				}
			}
		}
	}
	coins := make([]holdingrules.Coin, len(rows))
	for i, r := range rows {
		coins[i] = holdingrules.Coin{Mint: r.h.Mint, Symbol: r.h.Symbol, Listed: listed[r.h.Mint], ValueUSD: r.h.ValueUSD,
			Trades24h: r.h.Trades24h, PoolUSD: r.h.PoolUSD}
	}
	verdicts := s.rules().Classify(coins, stable, WSOL)
	for i, v := range verdicts {
		rows[i].h.Judged, rows[i].h.Rule, rows[i].h.WhyNot = v.Researched(), v.Code, v.Reason
		if !v.Shown() {
			rows[i].price = nil // no facts are kept for a coin left out
		}
	}
	// shown rows first, largest first; then the left out, largest first
	sort.SliceStable(rows, func(i, j int) bool {
		si, sj := holdingrules.Verdict{Code: rows[i].h.Rule}.Shown(), holdingrules.Verdict{Code: rows[j].h.Rule}.Shown()
		if si != sj {
			return si
		}
		return val(rows[i].h.ValueUSD) > val(rows[j].h.ValueUSD)
	})
	more := 0
	var out []Holding
	for i, r := range rows {
		r.h.Rank = i + 1
		if r.h.ValueUSD != nil && r.price != nil {
			pf, err := s.DB.AddFact(ctx, r.h.Mint, factFromDraft(*r.price, ""))
			if err != nil {
				return nil, err
			}
			vf, err := s.DB.AddFact(ctx, r.h.Mint, Fact{Name: "holding_value_usd", Label: r.h.Symbol + " value held", Value: r.h.ValueUSD,
				Unit: "usd", Display: reading.Display(*r.h.ValueUSD, "usd"), AsOf: at, Source: "derived",
				Formula: fmt.Sprintf("amount held x %s (fact %d)", strings.ToLower(pf.Label), pf.ID)})
			if err != nil {
				return nil, err
			}
			id := vf.ID
			r.h.ValueFactID = &id
		}
		out = append(out, r.h)
	}
	if err := s.DB.SaveHoldings(ctx, wh, ShortAddress(address), at, out, more); err != nil {
		return nil, err
	}
	return out, nil
}

// Outdated says whether a stored read was judged by rules since changed,
// so the wallet is read again: SOL shown and not researched, or (a read
// from before each coin carried its rule) a coin that is not researched
// with no rule to say why.
func Outdated(hs []Holding) bool {
	for _, h := range hs {
		if h.Rule == holdingrules.WSOL || (!h.Judged && h.Rule == "") {
			return true
		}
	}
	return false
}

// rules are the holdings rules in force.
func (s *Service) rules() holdingrules.Rules {
	if s.Rules == (holdingrules.Rules{}) {
		return holdingrules.Current()
	}
	return s.Rules
}

// HoldingRules are the holdings rules in force.
func (s *Service) HoldingRules() holdingrules.Rules { return s.rules() }

func val(p *float64) float64 {
	if p == nil {
		return -1
	}
	return *p
}

func factFromDraft(d cg.Draft, measure string) Fact {
	f := Fact{Measure: measure, Name: d.Name, Label: d.Label, Value: d.Value, Text: d.Text, Unit: d.Unit, AsOf: d.AsOf,
		ResponseHash: d.ResponseHash, JSONPath: d.JSONPath, Source: "coingecko"}
	if f.AsOf.IsZero() {
		f.AsOf = time.Now().UTC()
	}
	if d.Value != nil {
		f.Display = reading.Display(*d.Value, d.Unit)
	} else if d.Text != nil {
		f.Display = *d.Text
	}
	return f
}

// Ask queues a note for a token unless one from the last 24 hours exists
// or one is being written. It reads the token's measures and prices first,
// so the writer is handed facts only. It returns the new note's id, or 0.
func (s *Service) Ask(ctx context.Context, t Token, walletHash, walletShort string) (int64, error) {
	if _, err := s.DB.Current(ctx, t.Mint, s.now().Add(-CacheFor)); err == nil {
		return 0, nil
	} else if !errors.Is(err, ErrNotFound) {
		return 0, err
	}
	if n, err := s.DB.FailedToday(ctx, t.Mint, s.now()); err != nil || n >= FailsPerCoinDay {
		return 0, fmt.Errorf("%w: this coin's notes failed %d times today", ErrDayLimit, n)
	}
	if ok, why := s.canQueue(ctx); !ok {
		if s.Killed != nil && s.Killed(ctx) {
			return 0, fmt.Errorf("%w: %s", ErrPaused, why)
		}
		return 0, errors.New(why)
	}
	var price *cg.Draft
	if got, err := s.Market.TokensMulti(ctx, []string{t.Mint}); err == nil {
		if m, ok := got[t.Mint]; ok {
			t.Symbol, t.Name, t.CoinID = orStr(t.Symbol, m.Symbol), orStr(t.Name, m.Name), orStr(t.CoinID, m.CoinID)
			price = m.PriceUSD
		}
	}
	if t.Mint == WSOL {
		// SOL's price is the market's: the pools' figure for the wrapped
		// coin can sit still for hours
		if p, err := s.Market.SimplePrice(ctx, []string{"solana"}, map[string]string{"solana": WSOL}, map[string]string{"solana": "SOL"}); err == nil {
			if d, ok := p["solana"]; ok && d.Value != nil && *d.Value > 0 {
				price = &d
			}
		}
	}
	var ids []int64
	var err error
	if s.Thesis != nil {
		ids, err = s.prices(ctx, t, price)
	} else {
		ids, err = s.gather(ctx, t, price)
	}
	if err != nil {
		return 0, err
	}
	id, ok, err := s.DB.Queue(ctx, t, walletHash, walletShort, ids)
	if err != nil || !ok {
		return 0, err
	}
	if s.Thesis != nil {
		if err := s.Thesis.QueueFactPack(ctx, id, t); err != nil {
			_ = s.DB.Fail(ctx, id, "failed", "The coin's facts could not be queued.", nil, "")
			return 0, err
		}
	}
	log.Printf("notes: note %d for %s started", id, orStr(t.Symbol, ShortAddress(t.Mint)))
	return id, nil
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// gather reads the token's M2 measures and the call's starting prices and
// stores each as a fact of the note.
func (s *Service) gather(ctx context.Context, t Token, price *cg.Draft) ([]int64, error) {
	rs, err := s.Reader.Read(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("measures: %w", err)
	}
	labels := map[string]string{}
	for _, m := range s.Measures() {
		labels[m.ID] = m.Label
	}
	var ids []int64
	for _, r := range rs {
		if _, ok := labels[r.Measure]; !ok {
			continue // not on the list: never shown to the writer
		}
		f := Fact{Measure: r.Measure, Name: r.Measure, Label: strings.TrimSpace(orStr(t.Symbol, "Token") + " " + orStr(r.Label, labels[r.Measure])),
			Value: r.Value, Text: r.Text, Unit: r.Unit, AsOf: r.AsOf, ResponseHash: r.ResponseHash, JSONPath: r.JSONPath,
			Formula: strings.TrimSpace(strings.TrimSpace(r.Formula + " " + r.Worked)), Source: "coingecko"}
		if r.ResponseHash == "" {
			f.Source = "derived"
		}
		if f.AsOf.IsZero() {
			f.AsOf = s.now()
		}
		switch {
		case r.Value != nil:
			f.Display = reading.Display(*r.Value, r.Unit)
		case r.Text != nil:
			f.Display = *r.Text
		default:
			f.Display = "not known"
			f.Formula = strings.TrimSpace("Could not be read: " + r.Why)
			f.Source = "derived"
		}
		got, err := s.DB.AddFact(ctx, t.Mint, f)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got.ID)
	}
	more, err := s.prices(ctx, t, price)
	if err != nil {
		return nil, err
	}
	return append(ids, more...), nil
}

// prices stores the call's starting prices as facts: the token's and its
// benchmark's (SOL's, or BTC's for SOL itself).
func (s *Service) prices(ctx context.Context, t Token, price *cg.Draft) ([]int64, error) {
	var ids []int64
	if price != nil {
		got, err := s.DB.AddFact(ctx, t.Mint, factFromDraft(*price, "price_usd"))
		if err != nil {
			return nil, err
		}
		ids = append(ids, got.ID)
	}
	bench := BenchmarkFor(t)
	coin := benchCoins[bench]
	if ps, err := s.Market.SimplePrice(ctx, []string{coin}, nil, map[string]string{coin: bench}); err == nil {
		if d, ok := ps[coin]; ok {
			got, err := s.DB.AddFact(ctx, t.Mint, factFromDraft(d, "benchmark_"+bench))
			if err != nil {
				return nil, err
			}
			ids = append(ids, got.ID)
		}
	}
	return ids, nil
}

// Errors the answer route tells apart.
var (
	ErrNotWriting = errors.New("the note is not waiting for words")
)

// Verdict of an answer.
type AnswerResult struct {
	OK       bool     `json:"ok"`
	Retry    bool     `json:"retry"`
	Status   string   `json:"status"`
	Problems []string `json:"problems"`
	SHA256   string   `json:"sha256,omitempty"`
	Verdict  string   `json:"verdict,omitempty"`
}

// Answer reviews the writer's draft. A refused first draft is sent back
// once (retry); a refused second one ends the note as refused. A draft that
// passes is stored with its conditions, readings, canonical JSON and SHA-256.
func (s *Service) Answer(ctx context.Context, id int64, d Draft, model string, attempt int, errText string) (AnswerResult, error) {
	n, err := s.DB.Note(ctx, id)
	if err != nil {
		return AnswerResult{}, err
	}
	if n.Status != "writing" {
		return AnswerResult{}, ErrNotWriting
	}
	if errText != "" {
		return AnswerResult{Status: "failed"}, s.DB.Fail(ctx, id, "failed", errText, nil, model)
	}
	facts, err := s.DB.Facts(ctx, n.FactIDs)
	if err != nil {
		return AnswerResult{}, err
	}
	measures := s.Measures()
	problems, check := Review(d, measures, facts)
	if len(problems) > 0 {
		if attempt < 2 {
			return AnswerResult{Retry: true, Status: "writing", Problems: problems}, nil
		}
		return AnswerResult{Status: "refused", Problems: problems}, s.DB.Fail(ctx, id, "refused", strings.Join(problems, " "), problems, model)
	}
	at := s.now()
	byMeasure := LatestByMeasure(facts)
	bench := BenchmarkOf(facts)
	d.Call.Benchmark = bench
	var tokenPrice, benchPrice *Fact
	for _, f := range facts {
		f := f
		switch f.Measure {
		case "price_usd":
			tokenPrice = &f
		case "benchmark_" + bench:
			benchPrice = &f
		}
	}
	mByID := map[string]Measure{}
	for _, m := range measures {
		mByID[m.ID] = m
	}
	var conds []StoredCondition
	var states, sentences []string
	var canon []CanonicalCondition
	for i, c := range d.Conditions {
		m := mByID[c.Measure]
		sc := StoredCondition{Condition: c, N: i + 1, Unit: m.Unit, Sentence: Sentence(m, c)}
		var r *Reading
		if f, ok := byMeasure[c.Measure]; ok {
			fid := f.ID
			sc.FactID, sc.Value, sc.Text = &fid, f.Value, f.Text
			r = readingOf(f)
		}
		sc.State, sc.StateWhy = State(c, m.Unit, r)
		conds = append(conds, sc)
		states, sentences = append(states, sc.State), append(sentences, sc.Sentence)
		canon = append(canon, CanonicalCondition{N: sc.N, Measure: c.Measure, Op: c.Op, Limit: c.Limit, LimitText: c.LimitText,
			Unit: m.Unit, Sentence: sc.Sentence, Why: c.Why, FactID: sc.FactID, State: sc.State})
	}
	verdict := Verdict(states, sentences)
	call := CallWith(d.Call, bench, tokenPrice, benchPrice, at)
	var fl []Fact
	for _, id := range n.FactIDs {
		if f, ok := facts[id]; ok {
			fl = append(fl, f)
		}
	}
	c := Canonical{Version: "mandate note v1", App: "Mandate", Token: n.Token, WrittenAt: at.Format(time.RFC3339), Model: model,
		CaseFor: d.CaseFor, CaseAgainst: d.CaseAgainst, Call: call, Conditions: canon, Verdict: verdict, Facts: fl}
	raw, sha, err := c.Encode()
	if err != nil {
		return AnswerResult{}, err
	}
	text := renderText(n.Token, d, conds, facts, verdict, at)
	if err := s.DB.Finish(ctx, id, d.CaseFor, d.CaseAgainst, text, verdict, call, check, conds, model, raw, sha, at); err != nil {
		return AnswerResult{}, err
	}
	log.Printf("notes: note %d for %s is written (sha256 %s…)", id, orStr(n.Token.Symbol, ShortAddress(n.Token.Mint)), sha[:12])
	return AnswerResult{OK: true, Status: "ready", SHA256: sha, Verdict: verdict}, nil
}

// renderText is the note in plain words, as one text.
func renderText(t Token, d Draft, conds []StoredCondition, facts map[int64]Fact, verdict string, at time.Time) string {
	var b strings.Builder
	name := orStr(t.Symbol, ShortAddress(t.Mint))
	fmt.Fprintf(&b, "%s. %s\n\n", name, verdict)
	fmt.Fprintf(&b, "The call: %s, %d out of 100 sure. Checked on %s.\n\n", lowerSaid(SaidWords(d.Call.Said, d.Call.Benchmark)), d.Call.Confidence,
		GradedOn(at).Format("2 January"))
	fmt.Fprintf(&b, "The case: %s\n\nThe case against: %s\n\nWhat would prove it wrong:\n", Render(d.CaseFor, facts), Render(d.CaseAgainst, facts))
	for _, c := range conds {
		read := "not known"
		if c.FactID != nil {
			if f, ok := facts[*c.FactID]; ok && f.Display != "" {
				read = f.Display
			}
		}
		fmt.Fprintf(&b, "%d. %s. Last check: %s. %s.\n", c.N, c.Sentence, read, StateWords(c.State))
	}
	fmt.Fprintf(&b, "\n%s.\n", WrittenWords(at))
	return b.String()
}

// StateWords is a state as the page says it.
func StateWords(s string) string {
	switch s {
	case Holds:
		return "Within limit"
	case Close:
		return "Close to its limit"
	case Broken:
		return "Broken"
	}
	return "Could not check"
}

// lowerSaid starts a call's words in lower case, for the middle of a sentence.
func lowerSaid(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
