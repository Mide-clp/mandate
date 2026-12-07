package pattern

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/teamread"
	"github.com/mide-clp/mandate/internal/yours"
)

// States of GET /api/sales/pattern.
const (
	StateReading = "reading" // Mandate is reading the wallet's trades
	StateReady   = "ready"   // the pattern is found
	StateFew     = "few"     // too few trades to find one
	StateNone    = "none"    // no exit beat the wallet's own selling
	StateFailed  = "failed"  // the read stopped; it is tried again later
	StateSignIn  = "sign_in" // signed out, or not this wallet
	StateLimit   = "limit"   // today's patterns are all found; tomorrow
)

// Settings.
const (
	// Fresh is how long a found pattern stands before it is found again.
	Fresh = 24 * time.Hour
	// RetryAfter is how long after a stopped read it is tried again.
	RetryAfter = time.Hour
)

// Service finds patterns and serves them.
type Service struct {
	Pool  *pgxpool.Pool
	Chain *teamread.Reader
	CG    *cg.Client
	// Allow is asked before a wallet's pattern is found (the day's runs).
	Allow    func(ctx context.Context) error
	MaxTx    int // transactions read a wallet (300)
	MaxCoins int // coins priced a wallet (10)
	MaxCalls int // CoinGecko calls a wallet (30)
	Now      func() time.Time

	mu      sync.Mutex
	running map[string]bool
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Line is one other exit, for the list under the pattern.
type Line struct {
	Key   string  `json:"key"`
	Words string  `json:"words"`
	More  float64 `json:"more_sol"`
	Say   string  `json:"say"` // "12.4 SOL more", "3.1 SOL less"
	Beat  int     `json:"beat"`
}

// Stored is what is kept of a wallet's pattern (mandate.wallet_pattern).
type Stored struct {
	State    string    `json:"state"`
	Found    Found     `json:"found"`
	Buys     []Buy     `json:"buys"`
	Sells    []Sell    `json:"sells"`
	Read     int       `json:"read"`
	Complete bool      `json:"complete"`
	BackTo   time.Time `json:"back_to"`
	Short    bool      `json:"short"`
	At       time.Time `json:"at"`
	Why      string    `json:"why,omitempty"`
}

// View is GET /api/sales/pattern.
type View struct {
	State    string     `json:"state"`
	Sentence string     `json:"sentence"`
	Sub      string     `json:"sub,omitempty"`
	Exit     *Exit      `json:"exit,omitempty"`
	Words    string     `json:"words,omitempty"` // "selling half at +50% and the rest at -20%"
	More     float64    `json:"more_sol,omitempty"`
	Trades   int        `json:"trades"`
	Beat     int        `json:"beat,omitempty"`
	Sure     string     `json:"sure,omitempty"`
	SureLine string     `json:"sure_line,omitempty"`
	From     *time.Time `json:"from,omitempty"`
	To       *time.Time `json:"to,omitempty"`
	Others   []Line     `json:"others,omitempty"`
	FoundAt  *time.Time `json:"found_at,omitempty"`
	Hits     []Hit      `json:"hits"`
	Wallet   string     `json:"wallet"`
}

func (s *Service) load(ctx context.Context, wh string) (*Stored, error) {
	var body []byte
	err := s.Pool.QueryRow(ctx, `select body from mandate.wallet_pattern where wallet_hash = $1`, wh).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st Stored
	if err := json.Unmarshal(body, &st); err != nil {
		return nil, nil
	}
	return &st, nil
}

func (s *Service) save(ctx context.Context, wh string, st Stored) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `insert into mandate.wallet_pattern (wallet_hash, found_at, body) values ($1, $2, $3)
		on conflict (wallet_hash) do update set found_at = excluded.found_at, body = excluded.body`, wh, st.At, b)
	return err
}

// Forget removes a wallet's pattern (DELETE /api/me).
func Forget(ctx context.Context, pool *pgxpool.Pool, wallet string) error {
	_, err := pool.Exec(ctx, `delete from mandate.wallet_pattern where wallet_hash = $1`, notes.WalletHash(wallet))
	return err
}

// due says whether st should be found again.
func (s *Service) due(st *Stored) bool {
	if st == nil {
		return true
	}
	if st.State == StateFailed {
		return s.now().Sub(st.At) > RetryAfter
	}
	return s.now().Sub(st.At) > Fresh
}

// start finds addr's pattern in the background, once at a time.
func (s *Service) start(addr string) bool {
	s.mu.Lock()
	if s.running == nil {
		s.running = map[string]bool{}
	}
	if s.running[addr] {
		s.mu.Unlock()
		return true
	}
	s.running[addr] = true
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.running, addr)
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		st := s.Find(ctx, addr)
		if err := s.save(ctx, notes.WalletHash(addr), st); err != nil {
			log.Printf("pattern: save: %v", err)
			return
		}
		if st.State == StateReady && st.Found.Best != nil {
			// what Mandate found is the wallet's own: Activity lists it to it alone
			if err := yours.Record(ctx, s.Pool, addr, yours.Pattern, "-", st.Found.Best.Exit.Key); err != nil {
				log.Printf("pattern: activity: %v", err)
			}
		}
	}()
	return true
}

func (s *Service) isRunning(addr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[addr]
}

// Find reads addr's swaps and their prices, and replays them.
func (s *Service) Find(ctx context.Context, addr string) Stored {
	now := s.now()
	st := Stored{At: now}
	maxTx, maxCoins, maxCalls := s.MaxTx, s.MaxCoins, s.MaxCalls
	if maxTx <= 0 {
		maxTx = 300
	}
	if maxCoins <= 0 {
		maxCoins = 10
	}
	if maxCalls <= 0 {
		maxCalls = 30
	}
	sw, err := ReadSwaps(ctx, s.Chain, addr, now.Add(-Lookback), maxTx)
	if err != nil {
		log.Printf("pattern: swaps: %v", err)
		st.State, st.Why = StateFailed, "solana"
		return st
	}
	st.Read, st.Complete, st.BackTo = sw.Read, sw.Complete, sw.BackTo
	nb := 0
	for _, x := range sw.List {
		if x.buy {
			nb++
		}
	}
	if nb < MinTrades {
		st.State = StateFew
		st.Found = Found{Buys: nb}
		return st
	}
	p, err := ReadPrices(ctx, s.CG, sw.List, now, maxCoins, maxCalls)
	st.Short = p.Short
	if err != nil {
		log.Printf("pattern: prices: %v", err)
		st.State, st.Why = StateFailed, "prices"
		return st
	}
	buys, sells := Build(sw.List, p)
	paths := map[string]Path{}
	for _, b := range buys {
		if pa := p.PathFor(b.Mint, b.At); len(pa) > 0 {
			paths[b.Signature] = pa
		}
	}
	st.Found = Replay(Input{Buys: buys, Sells: sells, Paths: paths, SOLUSD: p.SOLAt, PriceNow: p.Now, Now: now})
	st.Found.Buys = nb
	st.Buys, st.Sells = buys, sells
	switch {
	case st.Found.Trades < MinTrades:
		st.State = StateFew
	case st.Found.Best == nil:
		st.State = StateNone
	default:
		st.State = StateReady
	}
	return st
}

func day(t time.Time) string { return t.Format("2 Jan") }

// view is what the wallet's own page shows of st.
func (s *Service) view(st *Stored) View {
	v := View{State: st.State, Hits: []Hit{}}
	at := st.At
	v.FoundAt = &at
	f := st.Found
	v.Trades = f.Trades
	if f.Trades > 0 {
		v.From, v.To = &f.From, &f.To
	}
	read := fmt.Sprintf("Mandate read your last %d transactions, back to %s.", st.Read, day(st.BackTo))
	if st.Complete {
		read = "Mandate read your trades of the last 6 months."
	}
	switch st.State {
	case StateFew:
		n := max(f.Trades, 0)
		if f.Buys < MinTrades {
			n = f.Buys
		}
		v.Sentence = fmt.Sprintf("You have too few trades for a pattern yet: Mandate found %d, and it needs at least %d.", n, MinTrades)
		v.Sub = read
		if f.Buys >= MinTrades {
			v.Sub = fmt.Sprintf("Mandate found %d buys, but had prices from CoinGecko for only %d of them. %s", f.Buys, f.Trades, read)
		}
	case StateNone:
		v.Sentence = fmt.Sprintf("Your own selling beat every exit Mandate tried, over %d trades.", f.Trades)
		v.Sub = "So Mandate prepares no sale from a pattern. " + read
	case StateFailed:
		v.Sentence = "Mandate could not read your trades just now."
		v.Sub = "It tries again within the hour. Nothing was saved."
	case StateReady:
		b := f.Best
		e := b.Exit
		v.Exit, v.Words, v.More, v.Beat, v.Sure = &e, e.Words(), b.More, b.Beat, f.Sure
		v.Sentence = f.Sentence()
		v.SureLine = fmt.Sprintf("It beat what you did in %d of %d trades.", b.Beat, f.Trades)
		v.Sub = fmt.Sprintf("From your buys between %s and %s, against what you actually sold them for. Coins you still hold are counted at today's price.", day(f.From), day(f.To))
		if f.Buys > f.Trades {
			v.Sub += fmt.Sprintf(" %d of your %d buys had prices on CoinGecko.", f.Trades, f.Buys)
		}
		for _, r := range f.All[1:] {
			if len(v.Others) == 3 {
				break
			}
			l := Line{Key: r.Exit.Key, Words: r.Exit.Words(), More: r.More, Beat: r.Beat}
			if r.More >= 0 {
				l.Say = SOLWords(r.More) + " more"
			} else {
				l.Say = SOLWords(-r.More) + " less"
			}
			v.Others = append(v.Others, l)
		}
	}
	return v
}

// Pattern is GET /api/sales/pattern for addr, the signed-in wallet.
func (s *Service) Pattern(ctx context.Context, addr string) (View, error) {
	wh := notes.WalletHash(addr)
	st, err := s.load(ctx, wh)
	if err != nil {
		return View{}, err
	}
	if s.due(st) && !s.isRunning(addr) {
		if s.Allow != nil {
			if err := s.Allow(ctx); err != nil {
				if st != nil {
					v := s.view(st)
					v.Wallet = notes.ShortAddress(addr)
					return s.withHits(ctx, v, st, addr), nil
				}
				return View{State: StateLimit, Hits: []Hit{}, Wallet: notes.ShortAddress(addr),
					Sentence: "Mandate finds your pattern tomorrow.", Sub: "It has found all the patterns it finds in a day. It starts again after midnight UTC."}, nil
			}
		}
		s.start(addr)
	}
	if st == nil || s.isRunning(addr) && st.State != StateReady {
		return View{State: StateReading, Hits: []Hit{}, Wallet: notes.ShortAddress(addr),
			Sentence: "Mandate is reading your trades of the last 6 months.",
			Sub:      "It replays each buy against a few ways of selling, to find the one that would have made you the most. This takes a few minutes."}, nil
	}
	v := s.view(st)
	v.Wallet = notes.ShortAddress(addr)
	return s.withHits(ctx, v, st, addr), nil
}

// withHits adds the held coins that meet the pattern now.
func (s *Service) withHits(ctx context.Context, v View, st *Stored, addr string) View {
	if st.State != StateReady || st.Found.Best == nil {
		return v
	}
	hits, err := s.Hits(ctx, st, addr)
	if err != nil {
		log.Printf("pattern: hits: %v", err)
		return v
	}
	v.Hits = hits
	return v
}

// held is one coin of the wallet's latest holdings read.
type held struct {
	mint, symbol string
	price        float64
}

func (s *Service) holdings(ctx context.Context, addr string) ([]held, error) {
	_, _, hs, _, err := notes.DB{Pool: s.Pool}.Holdings(ctx, notes.WalletHash(addr))
	if err != nil {
		return nil, err
	}
	var out []held
	for _, h := range hs {
		if h.Amount == nil || h.ValueUSD == nil || *h.Amount <= 0 {
			continue
		}
		out = append(out, held{mint: h.Mint, symbol: h.Symbol, price: *h.ValueUSD / *h.Amount})
	}
	return out, nil
}

// broken says whether a condition in the coin's newest note is broken.
func (s *Service) broken(ctx context.Context, mint string) bool {
	db := notes.DB{Pool: s.Pool}
	n, err := db.Latest(ctx, mint)
	if err != nil {
		return false
	}
	cs, err := db.Conditions(ctx, n.ID)
	if err != nil {
		return false
	}
	for _, c := range cs {
		if c.State == notes.Broken {
			return true
		}
	}
	return false
}

// Hits are the coins addr holds that meet its pattern now, by the price of
// its latest holdings read.
func (s *Service) Hits(ctx context.Context, st *Stored, addr string) ([]Hit, error) {
	hs, err := s.holdings(ctx, addr)
	if err != nil {
		return nil, err
	}
	out := []Hit{}
	for _, h := range hs {
		lots := OpenLots(st.Buys, st.Sells, h.mint)
		if len(lots) == 0 {
			continue
		}
		sym := h.symbol
		if sym == "" {
			sym = notes.ShortAddress(h.mint)
		}
		if hit, ok := Check(st.Found.Best.Exit, sym, lots, h.price, s.now(), s.broken(ctx, h.mint)); ok {
			hit.Mint = h.mint
			out = append(out, hit)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out, nil
}

// HitFor is the hit on mint for addr now, if there is one.
func (s *Service) HitFor(ctx context.Context, addr, mint string) (*Hit, *Stored, error) {
	st, err := s.load(ctx, notes.WalletHash(addr))
	if err != nil || st == nil || st.State != StateReady || st.Found.Best == nil {
		return nil, st, err
	}
	hits, err := s.Hits(ctx, st, addr)
	if err != nil {
		return nil, st, err
	}
	for _, h := range hits {
		if h.Mint == mint {
			return &h, st, nil
		}
	}
	return nil, st, nil
}
