package sale

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/notes"
)

// USDC is what a prepared sale sells for (SPL Token, 6 decimals).
var USDC = wallet.MustKey("EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v")

const usdcDecimals = 6

// Settings.
const (
	DefaultSlippageBps      = 50
	DefaultComputeUnitPrice = 100_000   // microlamports a unit: a modest priority fee
	MaxComputeUnitPrice     = 1_000_000 // the inspector's cap
	// LastsFor is how long a prepared sale is offered: about the life of
	// its recent blockhash (150 blocks), so the wallet can still send it.
	LastsFor = 60 * time.Second
	// PoolsWithin is how old the pool check may be.
	PoolsWithin = 72 * time.Hour
	// simLimit is the unit limit the test run uses before the real limit
	// is set from what it used.
	simLimit = 1_400_000
)

// States of a prepared sale.
const (
	StateReady     = "ready"       // the transaction is here, for the wallet to sign
	StateNumbers   = "numbers"     // the numbers, read-only: not the visitor's wallet
	StateSignIn    = "sign_in"     // no wallet to prepare a sale for
	StateNotBroken = "not_broken"  // the condition is within its limit
	StateNotHeld   = "not_held"    // the wallet does not hold the coin
	StateNoPool    = "no_pool"     // no pool deep enough, or no recent check of one
	StateNoRoute   = "no_route"    // Jupiter found no pools to sell through
	StateJupiter   = "jupiter"     // Jupiter did not answer
	StateSolana    = "solana"      // Solana did not answer
	StateRefused   = "refused"     // the inspector refused the transaction
	StateNoSolana  = "unavailable" // this copy cannot reach Solana now
	StateLimit     = "limit"       // too many sales prepared from here today
)

// ErrNoCondition means the condition is not one of the coin's.
var ErrNoCondition = errors.New("no such condition on this coin")

// Chain is the Solana surface the sale needs. It has no method that
// sends: Mandate never sends a sale.
type Chain interface {
	GetTokenAccountsByOwner(ctx context.Context, owner wallet.PublicKey) ([]wallet.TokenAccount, error)
	GetLatestBlockhash(ctx context.Context) (wallet.Hash, uint64, error)
	GetAddressLookupTable(ctx context.Context, key wallet.PublicKey) ([]wallet.PublicKey, error)
	GetMinimumBalanceForRentExemption(ctx context.Context, size int) (uint64, error)
	SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error)
	GetTransaction(ctx context.Context, sig wallet.Signature) (*wallet.TxMeta, error)
}

// Quoter is Jupiter (*jupiter.Client).
type Quoter interface {
	Quote(ctx context.Context, r jupiter.QuoteRequest) (*jupiter.Quote, error)
	SwapInstructions(ctx context.Context, q *jupiter.Quote, user wallet.PublicKey) (*jupiter.Swap, error)
}

// Source is where one number of the sheet comes from; the sheet opens it.
type Source struct {
	From   string    `json:"from"`   // "Solana", "Jupiter", "CoinGecko API", "Solana's fee rules"
	At     time.Time `json:"at"`     // when it was read
	Detail string    `json:"detail"` // what was read, in words
	// Answer is the stored CoinGecko answer behind it, when there is one.
	Answer string `json:"answer,omitempty"`
}

// Amount is a token amount with its display and source.
type Amount struct {
	Raw     string  `json:"raw"`
	Value   float64 `json:"value"`
	Display string  `json:"display"` // "496,700,000 BONK"
	Source  Source  `json:"source"`
}

// Sale is POST /api/sales: what the sheet shows, and, for the wallet's
// owner, the unsigned transaction.
type Sale struct {
	State    string `json:"state"`
	Sentence string `json:"sentence"`
	Sub      string `json:"sub,omitempty"`
	ReadOnly bool   `json:"read_only"` // read-only: sign in with the wallet that holds the coin
	Mint     string `json:"mint"`
	Symbol   string `json:"symbol"`
	Wallet   string `json:"wallet"` // the short form only
	// The numbers (set from StateNumbers on).
	Sells *Amount `json:"sells,omitempty"`
	All   bool    `json:"all"`
	// HeldDisplay is the whole holding ("496,700,000 BONK").
	HeldDisplay string     `json:"held_display,omitempty"`
	USD         *Amount    `json:"usd,omitempty"`      // about what it is worth, in dollars
	Expected    *Amount    `json:"expected,omitempty"` // what Jupiter expects it to get
	Least       *Amount    `json:"least,omitempty"`    // the least it accepts
	Drop        *Drop      `json:"drop,omitempty"`
	Pools       *Pools     `json:"pools,omitempty"`
	Fee         *Fee       `json:"fee,omitempty"`
	Why         string     `json:"why,omitempty"`
	PreparedAt  *time.Time `json:"prepared_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	// Transaction is the unsigned transaction, base64, for the owner only.
	Transaction string `json:"transaction,omitempty"`
	// Refusal is the inspector's, with StateRefused.
	Refusal *Refusal `json:"refusal,omitempty"`
}

// Drop is what the sale does to the price in the pool.
type Drop struct {
	Pct      float64 `json:"pct"`
	Display  string  `json:"display"` // "Drops the price about 0.3%"
	MaxPct   float64 `json:"max_pct"`
	Pool     string  `json:"pool"`      // the pool's address
	PoolName string  `json:"pool_name"` // "BONK / USDC"
	PoolUSD  float64 `json:"pool_usd"`
	PoolLine string  `json:"pool_line"` // "BONK / USDC, $14.2 million in the pool"
	Source   Source  `json:"source"`
	// Jupiter is the drop Jupiter's quote states, in percent.
	Jupiter float64 `json:"jupiter_pct"`
}

// Pools is Jupiter's choice of pools.
type Pools struct {
	Count   int      `json:"count"`
	Display string   `json:"display"` // "2 pools, found by Jupiter"
	Labels  []string `json:"labels"`
	Source  Source   `json:"source"`
}

// Fee is the network fee.
type Fee struct {
	Lamports uint64 `json:"lamports"`
	Display  string `json:"display"` // "About 0.000045 SOL"
	// AccountLamports is SOL set aside for a new USDC account in the
	// wallet (the wallet keeps it; it is not a fee).
	AccountLamports uint64 `json:"account_lamports"`
	AccountDisplay  string `json:"account_display,omitempty"`
	Source          Source `json:"source"`
}

// Service prepares sales.
type Service struct {
	Pool    *pgxpool.Pool
	Notes   notes.DB
	Jupiter Quoter
	// Chain is the Solana connection, or nil when this copy has none.
	Chain            func() Chain
	MaxDropPct       float64
	SlippageBps      int
	ComputeUnitPrice uint64
	Now              func() time.Time
	// PoolLookup, when set, finds the coin's largest pool when the daily
	// collection has no recent check of it (one CoinGecko call). It returns
	// the pool's address, name, money in it, and the stored answer's hash.
	PoolLookup func(ctx context.Context, mint string) (address, name string, usd float64, hash string, err error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Request is POST /api/sales's body. Wallet is an address, or empty.
type Request struct {
	Wallet    string `json:"wallet"`
	Mint      string `json:"mint"`
	Condition int64  `json:"condition"`
}

// condition is the broken condition's coin and state.
type condition struct {
	symbol string
	state  string
	others int
}

func (s *Service) condition(ctx context.Context, mint string, id int64) (condition, error) {
	var c condition
	var noteID int64
	err := s.Pool.QueryRow(ctx, `select n.id, coalesce(nullif(n.symbol, ''), '') from mandate.analyst_condition c
		join mandate.analyst_note n on n.id = c.note_id where c.id = $1 and n.mint = $2 and n.status = 'ready'`, id, mint).Scan(&noteID, &c.symbol)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNoCondition
	}
	if err != nil {
		return c, err
	}
	views, err := s.Notes.Conditions(ctx, noteID)
	if err != nil {
		return c, err
	}
	for _, v := range views {
		if v.ID == id {
			c.state = v.State
		}
	}
	if c.state == "" {
		return c, ErrNoCondition
	}
	c.others = len(views) - 1
	c.symbol = strings.ToUpper(c.symbol)
	return c, nil
}

// pool is the coin's largest pool as the daily collection last stored it.
type pool struct {
	address, name, hash string
	usd                 float64
	at                  time.Time
}

var dataIndex = regexp.MustCompile(`^data\[(\d+)\]`)

func (s *Service) largestPool(ctx context.Context, mint string) (*pool, error) {
	if s.Pool == nil {
		return nil, nil
	}
	var p pool
	var path string
	err := s.Pool.QueryRow(ctx, `select pool, value, response_hash, json_path, fetched_at from mandate.collect_reading
		where network = 'solana' and address = $1 and measure = 'pool_money' and pool <> '' and value > 0 and fetched_at > $2
		order by day desc, value desc limit 1`, mint, s.now().Add(-PoolsWithin)).Scan(&p.address, &p.usd, &p.hash, &path, &p.at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.at = p.at.UTC()
	// The pool's name is in the same stored answer: data[i].attributes.name.
	if m := dataIndex.FindStringSubmatch(path); m != nil {
		var body []byte
		if err := s.Pool.QueryRow(ctx, `select body from mandate.response where hash = $1`, p.hash).Scan(&body); err == nil {
			var doc struct {
				Data []struct {
					Attributes struct {
						Name string `json:"name"`
					} `json:"attributes"`
				} `json:"data"`
			}
			if i, _ := strconv.Atoi(m[1]); json.Unmarshal(body, &doc) == nil && i < len(doc.Data) {
				p.name = doc.Data[i].Attributes.Name
			}
		}
	}
	return &p, nil
}

func (s *Service) maxDrop() float64 {
	if s.MaxDropPct > 0 {
		return s.MaxDropPct
	}
	return DefaultMaxDropPct
}

func (s *Service) slippage() int {
	if s.SlippageBps > 0 {
		return s.SlippageBps
	}
	return DefaultSlippageBps
}

func (s *Service) cuPrice() uint64 {
	if s.ComputeUnitPrice > 0 {
		return min(s.ComputeUnitPrice, MaxComputeUnitPrice)
	}
	return DefaultComputeUnitPrice
}

// Prepare works out the sale for the wallet; owner says the request is
// signed in with that wallet, so the transaction is built for it.
func (s *Service) Prepare(ctx context.Context, req Request, owner bool) (Sale, error) {
	out := Sale{Mint: req.Mint}
	cond, err := s.condition(ctx, req.Mint, req.Condition)
	if err != nil {
		return out, err
	}
	sym := cond.symbol
	if sym == "" {
		sym = notes.ShortAddress(req.Mint)
	}
	out.Symbol = sym
	address := req.Wallet
	if address == "" {
		out.State, out.ReadOnly = StateSignIn, true
		out.Sentence = "Sign in with your wallet to prepare a real sale."
		out.Sub = "Mandate prepares a sale only for a wallet that holds " + sym + ". You sign it in your own wallet; Mandate never can."
		return out, nil
	}
	who, err := wallet.ParsePublicKey(address)
	if err != nil {
		return out, fmt.Errorf("%w: not a wallet address", ErrNoCondition)
	}
	out.Wallet = notes.ShortAddress(address)
	out.ReadOnly = !owner
	if cond.state != notes.Broken {
		out.State = StateNotBroken
		out.Sentence = "This condition on " + sym + " is not broken, so Mandate has no sale to prepare."
		out.Sub = "Mandate prepares a sale only after a condition breaks. It checks this one once a day."
		return out, nil
	}
	return s.sell(ctx, out, who, Spec{Wallet: address, Mint: req.Mint, Symbol: sym}, owner)
}

// StateNotHit: the price moved back, so the pattern no longer says sell.
const StateNotHit = "not_hit"

// Spec is a sale of part of a holding, for a reason the caller gives (the
// wallet's own pattern).
type Spec struct {
	Wallet, Mint, Symbol string
	// Share is the part of the holding to sell, 0 to 1 (0: all of it). The
	// pool may allow less.
	Share float64
	// Heading is the sale's sentence once it is ready ("Sell 50% of JUP
	// now: your +50% pattern"); empty: "Sell your JUP for USDC".
	Heading string
	// Still, when set, is asked with the price Jupiter quotes before the
	// sale; false stops the sale with its sentence.
	Still func(priceUSD float64) (bool, string)
}

// PrepareShare prepares the sale sp describes; owner says the request is
// signed in with sp.Wallet, so the transaction is built for it.
func (s *Service) PrepareShare(ctx context.Context, sp Spec, owner bool) (Sale, error) {
	out := Sale{Mint: sp.Mint, Symbol: sp.Symbol, Wallet: notes.ShortAddress(sp.Wallet), ReadOnly: !owner}
	if out.Symbol == "" {
		out.Symbol = notes.ShortAddress(sp.Mint)
		sp.Symbol = out.Symbol
	}
	who, err := wallet.ParsePublicKey(sp.Wallet)
	if err != nil {
		return out, errors.New("not a wallet address")
	}
	return s.sell(ctx, out, who, sp, owner)
}

// sell works out the sale of sp for who, from its holding on Solana.
func (s *Service) sell(ctx context.Context, out Sale, who wallet.PublicKey, sp Spec, owner bool) (Sale, error) {
	sym := sp.Symbol
	req := Request{Mint: sp.Mint}
	if s.Chain == nil || s.Chain() == nil {
		out.State = StateNoSolana
		out.Sentence = "Mandate cannot prepare a sale right now."
		out.Sub = "Try again later. Nothing was saved."
		return out, nil
	}
	chain := s.Chain()
	mint, err := wallet.ParsePublicKey(req.Mint)
	if err != nil {
		return out, ErrNoCondition
	}

	// What the wallet holds, from Solana.
	accts, err := chain.GetTokenAccountsByOwner(ctx, who)
	readAt := s.now()
	if err != nil {
		out.State = StateSolana
		out.Sentence = "Mandate could not see what this wallet holds just now."
		out.Sub = "Nothing was prepared. Try again in a minute."
		return out, nil
	}
	var held uint64
	var decimals uint8
	var program wallet.PublicKey
	var elsewhere uint64
	var owned []wallet.PublicKey
	hasUSDC := false
	for _, a := range accts {
		owned = append(owned, a.Account)
		if a.Mint == USDC {
			if ata, err := wallet.AssociatedTokenAddress(who, USDC, a.Program); err == nil && ata == a.Account {
				hasUSDC = true
			}
		}
		if a.Mint != mint {
			continue
		}
		ata, err := wallet.AssociatedTokenAddress(who, mint, a.Program)
		if err == nil && ata == a.Account {
			held, decimals, program = a.Raw, uint8(a.Decimals), a.Program
		} else {
			elsewhere += a.Raw
		}
	}
	if held == 0 {
		out.State = StateNotHeld
		out.Sentence = "This wallet does not hold any " + sym + ", so there is nothing to sell."
		out.Sub = "Mandate checked the wallet on Solana at " + readAt.Format("15:04") + " UTC."
		if elsewhere > 0 {
			out.Sentence = "This wallet keeps its " + sym + " in an account Jupiter cannot sell from."
			out.Sub = "Move it to the wallet's main " + sym + " account in your wallet app, then prepare the sale again."
		}
		return out, nil
	}
	heldWords := tokenWords(held, decimals, sym)
	balSource := Source{From: "Solana", At: readAt, Detail: fmt.Sprintf("This wallet's %s account held %s when Mandate checked.", sym, heldWords)}

	// The coin's largest pool, from the daily collection (no new call).
	pl, err := s.largestPool(ctx, req.Mint)
	if err != nil {
		return out, err
	}
	if pl == nil && s.PoolLookup != nil {
		if a, n, usd, h, err := s.PoolLookup(ctx, req.Mint); err == nil && usd > 0 {
			pl = &pool{address: a, name: n, usd: usd, hash: h, at: s.now()}
		}
	}
	if pl == nil {
		out.State = StateNoPool
		out.Sentence = "Mandate has no recent check of " + sym + "'s pools, so it cannot size a sale."
		out.Sub = "It checks the money in each coin's pools once a day. Nothing was prepared; try again after the next daily check."
		return out, nil
	}

	// Jupiter's quote for all of it gives the price before the sale.
	quote := func(raw uint64) (*jupiter.Quote, error) {
		return s.Jupiter.Quote(ctx, jupiter.QuoteRequest{InputMint: mint, OutputMint: USDC, Amount: raw, SlippageBps: s.slippage(), MaxAccounts: 40})
	}
	jupFail := func(err error) Sale {
		var re *jupiter.RouteError
		if errors.As(err, &re) {
			out.State = StateNoRoute
			out.Sentence = "Jupiter found no pools to sell " + sym + " for USDC through."
			out.Sub = "Nothing was prepared. Mandate tries again when you ask."
			return out
		}
		out.State = StateJupiter
		out.Sentence = "Mandate could not get the pools for this sale just now."
		out.Sub = "Jupiter finds the pools a sale goes through. Nothing was prepared. Try again in a minute."
		return out
	}
	q, err := quote(held)
	if err != nil {
		return jupFail(err), nil
	}
	price := spotPrice(q, decimals)
	if sp.Still != nil {
		if ok, why := sp.Still(price); !ok {
			out.State = StateNotHit
			out.Sentence = why
			out.Sub = "Nothing was prepared."
			return out, nil
		}
	}
	size := SizeSale(SizeInput{HeldRaw: held, Decimals: decimals, PriceUSD: price, PoolUSD: pl.usd, MaxDropPct: s.maxDrop()})
	if !size.OK {
		out.State = StateNoPool
		out.Sentence = "No pool can take a sale of " + sym + " without dropping the price more than " + Pct(s.maxDrop()) + "."
		out.Sub = size.Reason + " Nothing was prepared."
		return out, nil
	}
	// a part of the holding: the pattern's share, when the pool takes that much
	if sp.Share > 0 && sp.Share < 1 {
		if want := uint64(float64(held) * sp.Share); want > 0 && want < size.Raw {
			part := SizeSale(SizeInput{HeldRaw: want, Decimals: decimals, PriceUSD: price, PoolUSD: pl.usd, MaxDropPct: s.maxDrop()})
			if !part.OK {
				out.State = StateNoPool
				out.Sentence = "No pool can take a sale of " + sym + " without dropping the price more than " + Pct(s.maxDrop()) + "."
				out.Sub = part.Reason + " Nothing was prepared."
				return out, nil
			}
			part.All, part.Share = false, float64(part.Raw)/float64(held)
			part.Why = fmt.Sprintf("Your pattern sells %s of what you hold. Selling it drops the price %s. Mandate never prepares a sale that drops the price more than %s.",
				Share(sp.Share), About(part.DropPct), Pct(s.maxDrop()))
			size = part
		}
	}
	// Jupiter's own estimate of the drop must agree; when it is higher, the
	// sale shrinks in step, at most three times.
	raw := size.Raw
	for i := 0; ; i++ {
		if raw != q.InAmount {
			if q, err = quote(raw); err != nil {
				return jupFail(err), nil
			}
		}
		jp := q.PriceImpactPct * 100
		if jp <= s.maxDrop() {
			break
		}
		if i == 3 {
			out.State = StateNoPool
			out.Sentence = "No pool can take a sale of " + sym + " without dropping the price more than " + Pct(s.maxDrop()) + "."
			out.Sub = fmt.Sprintf("Jupiter says even the smallest sale Mandate tried would drop it %s. Nothing was prepared.", About(jp))
			return out, nil
		}
		raw = uint64(float64(raw) * s.maxDrop() / jp * 0.95)
		if float64(raw)/math.Pow10(int(decimals))*price < MinSaleUSD {
			out.State = StateNoPool
			out.Sentence = "No pool can take a sale of " + sym + " without dropping the price more than " + Pct(s.maxDrop()) + "."
			out.Sub = "Nothing was prepared."
			return out, nil
		}
	}
	if raw != size.Raw {
		size = SizeSale(SizeInput{HeldRaw: raw, Decimals: decimals, PriceUSD: price, PoolUSD: pl.usd, MaxDropPct: s.maxDrop()})
		size.All, size.Share = false, float64(raw)/float64(held)
		size.Why = fmt.Sprintf("Mandate sized the sale from the money in the pool. Jupiter's pools can take %s of it for a drop of %s, so the sale is that part of the holding. Mandate never prepares a sale that drops the price more than %s.",
			Share(size.Share), About(math.Max(size.DropPct, q.PriceImpactPct*100)), Pct(s.maxDrop()))
	}
	quotedAt := s.now()
	jupDetail := fmt.Sprintf("Jupiter's quote: %s for %s, at least %s, leaving %s for prices moving.",
		tokenWords(q.InAmount, decimals, sym), tokenWords(q.OutAmount, usdcDecimals, "USDC"), tokenWords(q.OtherAmountThreshold, usdcDecimals, "USDC"),
		Pct(float64(q.SlippageBps)/100))
	jupSource := Source{From: "Jupiter", At: quotedAt, Detail: jupDetail}

	out.All = raw == held
	out.HeldDisplay = heldWords
	out.Sells = &Amount{Raw: strconv.FormatUint(raw, 10), Value: tokens(raw, decimals), Display: tokenWords(raw, decimals, sym), Source: balSource}
	usd := tokens(q.OutAmount, usdcDecimals)
	out.USD = &Amount{Value: usd, Display: "about " + money(usd), Source: Source{From: "Jupiter", At: quotedAt,
		Detail: jupDetail + " USDC is counted at $1."}}
	out.Expected = &Amount{Raw: strconv.FormatUint(q.OutAmount, 10), Value: usd, Display: tokenWords(q.OutAmount, usdcDecimals, "USDC"), Source: jupSource}
	out.Least = &Amount{Raw: strconv.FormatUint(q.OtherAmountThreshold, 10), Value: tokens(q.OtherAmountThreshold, usdcDecimals),
		Display: tokenWords(q.OtherAmountThreshold, usdcDecimals, "USDC"), Source: jupSource}
	drop := math.Max(size.DropPct, q.PriceImpactPct*100)
	name := pl.name
	if name == "" {
		name = sym + "'s largest pool"
	}
	out.Drop = &Drop{Pct: drop, Display: "Drops the price " + About(drop), MaxPct: s.maxDrop(), Pool: pl.address, PoolName: name, PoolUSD: pl.usd,
		PoolLine: fmt.Sprintf("%s, %s in the pool", name, money(pl.usd)), Jupiter: q.PriceImpactPct * 100,
		Source: Source{From: "CoinGecko API", At: pl.at, Answer: "/api/coins/" + req.Mint + "/responses/" + pl.hash,
			Detail: fmt.Sprintf("The money in %s at the daily check: %s. Selling %s into half of it drops the price %s. Jupiter's quote says %s.",
				name, money(pl.usd), tokenWords(raw, decimals, sym), About(size.DropPct), About(q.PriceImpactPct*100))}}
	poolsWord := "pools"
	if q.Hops == 1 {
		poolsWord = "pool"
	}
	out.Pools = &Pools{Count: q.Hops, Display: fmt.Sprintf("%d %s, found by Jupiter", q.Hops, poolsWord), Labels: q.Labels,
		Source: Source{From: "Jupiter", At: quotedAt, Detail: "Jupiter chose the pools: " + strings.Join(q.Labels, ", ") + "."}}
	out.Why = size.Why
	exp := quotedAt.Add(LastsFor)
	out.PreparedAt, out.ExpiresAt = &quotedAt, &exp
	fee := uint64(wallet.BaseFeeLamports) + uint64(simLimit)*s.cuPrice()/1_000_000
	out.Fee = &Fee{Lamports: fee, Display: "At most " + solWords(fee), Source: Source{From: "Solana's fee rules", At: quotedAt,
		Detail: "The base fee of 0.000005 SOL, plus a small priority fee so the sale lands quickly."}}
	if !hasUSDC {
		if rent, err := chain.GetMinimumBalanceForRentExemption(ctx, wallet.TokenAccountSize); err == nil {
			out.Fee.AccountLamports = rent
			out.Fee.AccountDisplay = fmt.Sprintf("plus %s set aside in the wallet for its first USDC account", solWords(rent))
		}
	}
	if !owner {
		out.State = StateNumbers
		out.Sentence = "Sell " + sym + " for USDC"
		out.Sub = "These are the numbers Mandate would use now. To prepare the sale, sign in with the wallet that holds " + sym + "."
		return out, nil
	}

	// The owner's transaction: Jupiter's instructions for this wallet,
	// compiled here with lookup tables read from Solana, test-run, sized
	// for its compute, then inspected. Never signed, never sent.
	sw, err := s.Jupiter.SwapInstructions(ctx, q, who)
	if err != nil {
		return jupFail(err), nil
	}
	tabs := map[wallet.PublicKey][]wallet.PublicKey{}
	var list []wallet.LookupTable
	for _, t := range sw.Tables {
		addrs, err := chain.GetAddressLookupTable(ctx, t)
		if err != nil {
			out.State = StateSolana
			out.Sentence = "Mandate could not finish preparing the sale just now."
			out.Sub = "Nothing was prepared. Try again in a minute."
			return out, nil
		}
		tabs[t] = addrs
		list = append(list, wallet.LookupTable{Key: t, Addresses: addrs})
	}
	hash, _, err := chain.GetLatestBlockhash(ctx)
	if err != nil {
		out.State = StateSolana
		out.Sentence = "Mandate could not finish preparing the sale just now."
		out.Sub = "Nothing was prepared. Try again in a minute."
		return out, nil
	}
	build := func(limit uint32) (*wallet.Transaction, error) {
		ixs := append([]wallet.Instruction{wallet.SetComputeUnitLimit(limit), wallet.SetComputeUnitPrice(s.cuPrice())}, sw.Instructions()...)
		return wallet.Compile(who, ixs, hash, list)
	}
	tx, err := build(simLimit)
	if err != nil {
		return s.refused(out, &Refusal{Reason: RefuseProgram, Sentence: "Jupiter's answer could not be built into a transaction for this wallet.", Detail: err.Error()}), nil
	}
	expect := Expect{Wallet: who, InputMint: mint, OutputMint: USDC, InputProgram: program, OutputProgram: wallet.TokenProgram,
		InAmount: raw, MinOut: q.OtherAmountThreshold, Tables: tabs, Owned: owned, MaxComputeUnitPrice: MaxComputeUnitPrice}
	if err := Inspect(tx, expect); err != nil {
		return s.refused(out, asRefusal(err)), nil
	}
	sim, err := chain.SimulateTransaction(ctx, tx.Serialize(), wallet.SimOptions{SigVerify: false, ReplaceRecentBlockhash: true, Commitment: wallet.Confirmed})
	if err != nil {
		out.State = StateSolana
		out.Sentence = "Mandate could not test the sale just now."
		out.Sub = "Nothing was prepared. Try again in a minute."
		return out, nil
	}
	if !sim.OK() {
		return s.refused(out, &Refusal{Reason: "simulation", Sentence: "The sale fails in a test run on Solana, so your wallet would fail to send it too.",
			Detail: string(sim.Err)}), nil
	}
	limit := uint32(min(uint64(simLimit), sim.UnitsConsumed*12/10+20_000))
	if tx, err = build(limit); err != nil {
		return s.refused(out, &Refusal{Reason: RefuseProgram, Sentence: "Jupiter's answer could not be built into a transaction for this wallet.", Detail: err.Error()}), nil
	}
	if err := Inspect(tx, expect); err != nil {
		return s.refused(out, asRefusal(err)), nil
	}
	out.Fee.Lamports = uint64(wallet.BaseFeeLamports) + uint64(limit)*s.cuPrice()/1_000_000
	out.Fee.Display = "About " + solWords(out.Fee.Lamports)
	out.Transaction = base64.StdEncoding.EncodeToString(tx.Serialize())
	out.State = StateReady
	out.Sentence = "Sell your " + sym + " for USDC"
	if sp.Heading != "" {
		out.Sentence = sp.Heading
	}
	out.Sub = ""
	return out, nil
}

func asRefusal(err error) *Refusal {
	var r *Refusal
	if errors.As(err, &r) {
		return r
	}
	return &Refusal{Reason: RefuseProgram, Sentence: "Mandate could not check the transaction.", Detail: err.Error()}
}

func (s *Service) refused(out Sale, r *Refusal) Sale {
	out.State, out.Refusal = StateRefused, r
	out.Sentence = "Mandate would not hand this sale to your wallet."
	out.Sub = r.Sentence + " Nothing was prepared, and nothing was signed."
	out.Transaction = ""
	return out
}

// spotPrice is one whole token's price in USDC before the sale: the
// quote's average price, put back by the drop Jupiter says it causes.
func spotPrice(q *jupiter.Quote, decimals uint8) float64 {
	in := tokens(q.InAmount, decimals)
	if in <= 0 {
		return 0
	}
	avg := tokens(q.OutAmount, usdcDecimals) / in
	if q.PriceImpactPct > 0 && q.PriceImpactPct < 0.5 {
		return avg / (1 - q.PriceImpactPct)
	}
	return avg
}

func tokens(raw uint64, decimals uint8) float64 {
	return float64(raw) / math.Pow10(int(decimals))
}

// tokenWords is an amount in full, cut to two decimals and never rounded
// up: "496,700,000 BONK", "9,060.41 USDC".
func tokenWords(raw uint64, decimals uint8, sym string) string {
	s := new(big.Int).SetUint64(raw).String()
	d := int(decimals)
	if len(s) <= d {
		s = strings.Repeat("0", d-len(s)+1) + s
	}
	whole, frac := s[:len(s)-d], s[len(s)-d:]
	if len(frac) > 2 {
		frac = frac[:2]
	}
	frac = strings.TrimRight(frac, "0")
	if whole == "0" && frac == "" && raw > 0 {
		// a very small amount keeps its significant digits
		f := strings.TrimRight(s[len(s)-d:], "0")
		return "0." + f + " " + sym
	}
	out := group(whole)
	if frac != "" {
		out += "." + frac
	}
	return out + " " + sym
}

func group(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var b strings.Builder
	pre := n % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < n; i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// money is a dollar amount: "$9,150", "$14.2 million", "$21.92".
func money(v float64) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("$%.1f million", v/1e6)
	case v >= 100:
		return "$" + group(strconv.FormatFloat(math.Round(v), 'f', 0, 64))
	case v >= 1:
		return fmt.Sprintf("$%.2f", v)
	}
	return fmt.Sprintf("$%.4f", v)
}

// solWords is lamports as SOL: "0.00002 SOL".
func solWords(l uint64) string {
	sol := float64(l) / wallet.LamportsPerSOL
	p := 2
	for p < 9 && sol < math.Pow10(-p+1) {
		p++
	}
	return trimFloat(sol, p) + " SOL"
}
