package check

import (
	"context"
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/safety"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/valuation"
)

// Gather is how a check turns a vault's balances into stored facts: names,
// amounts, both prices, values and the total (Price), then the pools and
// price history the measures read (Markets). The hourly check and the
// public check-up (internal/checkup) both use it, so a number is gathered
// one way everywhere. The order of the writes is the order the check has
// always written them in: a recorded investigation names facts by id.
type Gather struct {
	Store *store.Store
	CG    *cg.Client
	// Chain reads the mints for the safety checks (Safety only).
	Chain     chainread.Reader
	Tolerance float64
	// Safety reads each token's authorities and largest holders.
	Safety bool
	// History reads 30 days of daily prices for each token not a
	// stablecoin.
	History bool
	// StablePools reads the pools of stablecoins too (Markets).
	StablePools bool
	// NoPrices stores the amounts only, named by Names: no CoinGecko call.
	NoPrices bool
	// Names names a mint when CoinGecko is not asked (NoPrices).
	Names func(mint string) string
}

// Token is one held token as gathered.
type Token struct {
	Meta       cg.TokenMeta
	Bal        chainread.Balance
	AmountFact int64
	AFact      int64
	BFact      int64
	A, B       *float64
}

// Priced is the vault priced and stored.
type Priced struct {
	Mints     []string // sorted
	Labels    map[string]string
	By        map[string]*Token
	Vault     valuation.Vault
	Stable    map[string]bool
	Holdings  []store.SnapshotHolding
	Measures  []measures.Holding
	Safety    []safety.Result
	TotalFact int64
	// Partial is true when a holding could not be valued.
	Partial bool
}

// Price stores the balances, names and both prices of every token, values
// the vault and stores each value and the total. stables are the mints
// counted as stablecoins; subject names the treasury on the total's fact.
func (g Gather) Price(ctx context.Context, sc store.Scope, bals *chainread.Balances, balHash string, stables []string, subject string, now time.Time) (*Priced, error) {
	s := g.Store
	var err error
	p := &Priced{Labels: map[string]string{}, By: map[string]*Token{}, Stable: map[string]bool{}}
	for _, b := range bals.Items {
		if b.Raw == 0 {
			continue
		}
		m := b.Mint
		if b.Native || m == "" {
			m = WSOL
		}
		if _, dup := p.By[m]; dup {
			p.By[m].Bal.Raw += b.Raw
			continue
		}
		p.By[m] = &Token{Bal: b}
		p.Mints = append(p.Mints, m)
	}
	sort.Strings(p.Mints)

	// Names, decimals and coin ids; then both prices.
	if len(p.Mints) > 0 && !g.NoPrices {
		meta, err := g.CG.TokensMulti(ctx, p.Mints)
		if err != nil {
			return nil, fmt.Errorf("could not read token names from CoinGecko: %w", err)
		}
		for _, m := range p.Mints {
			t := p.By[m]
			t.Meta = meta[m]
			if t.Meta.Symbol == "" {
				t.Meta.Symbol = short(m)
			}
			// CoinGecko sends some symbols HTML-escaped ("M&amp;Ms"): say them as written
			t.Meta.Symbol = html.UnescapeString(t.Meta.Symbol)
			p.Labels[m] = strings.ToUpper(t.Meta.Symbol)
		}
	} else {
		for _, m := range p.Mints {
			sym := ""
			if g.Names != nil {
				sym = g.Names(m)
			}
			if sym == "" {
				sym = short(m)
			}
			p.By[m].Meta.Symbol = sym
			p.Labels[m] = sym
		}
	}
	labels := p.Labels
	for _, m := range p.Mints {
		t := p.By[m]
		amt := valuation.Amount(t.Bal.Raw, t.Bal.Decimals)
		id, err := s.AddChain(ctx, sc, store.ChainFact{Name: "balance", Label: labels[m] + " balance", Subject: m, SubjectLabel: labels[m],
			Unit: "tokens", Value: &amt, Slot: bals.Slot, At: bals.ReadAt, ResponseHash: balHash, JSONPath: "balances[" + m + "]"})
		if err != nil {
			return nil, err
		}
		t.AmountFact = id
	}
	if len(p.Mints) > 0 && !g.NoPrices {
		a, errA := g.CG.OnchainTokenPrice(ctx, p.Mints, labels)
		b, errB := g.CG.SimpleTokenPrice(ctx, p.Mints, labels)
		if errA != nil && errB != nil {
			return nil, fmt.Errorf("could not price the vault: %w", errA)
		}
		for _, m := range p.Mints {
			t := p.By[m]
			if d, ok := a[m]; ok && d.Value != nil {
				if t.AFact, err = s.AddDraft(ctx, sc, d); err != nil {
					return nil, err
				}
				t.A = d.Value
			}
			if d, ok := b[m]; ok && d.Value != nil {
				if t.BFact, err = s.AddDraft(ctx, sc, d); err != nil {
					return nil, err
				}
				t.B = d.Value
			}
		}
	}

	// Value the vault.
	var ins []valuation.Input
	for _, m := range p.Mints {
		t := p.By[m]
		in := valuation.Input{Mint: m, Symbol: labels[m], Raw: t.Bal.Raw, Decimals: t.Bal.Decimals, AmountFactID: t.AmountFact}
		if t.A != nil {
			in.A = &valuation.Price{USD: *t.A, FactID: t.AFact}
		}
		if t.B != nil {
			in.B = &valuation.Price{USD: *t.B, FactID: t.BFact}
		}
		ins = append(ins, in)
	}
	tol := g.Tolerance
	if tol <= 0 {
		tol = valuation.DefaultTolerance
	}
	v := valuation.Value(ins, tol)
	p.Vault = v
	for _, m := range stables {
		p.Stable[m] = true
	}
	if !g.NoPrices && g.CG != nil && len(p.Mints) > 0 {
		// Any other coin counts too when CoinGecko puts it in its USD
		// stablecoin category and its price is within PegBand of $1 now,
		// so a coin that loses its peg stops counting.
		if cat, err := g.CG.USDStablecoins(ctx); err == nil {
			for _, m := range p.Mints {
				if t := p.By[m]; !p.Stable[m] && cat[t.Meta.CoinID] && Pegged(t.B, t.A) {
					p.Stable[m] = true
				}
			}
		}
	}
	safetyOf := map[string]safety.Result{}
	if g.Safety {
		for _, m := range p.Mints {
			sr := g.safety(ctx, sc, m, labels[m], p.By[m].Bal.Native)
			safetyOf[m] = sr
			p.Safety = append(p.Safety, sr)
		}
	}
	for _, h := range v.Holdings {
		t := p.By[h.Mint]
		var valFact int64
		if h.ValueUSD != nil {
			valFact, err = s.AddDerived(ctx, sc, store.Derived{Name: "value_usd", Label: h.Symbol + " value", Subject: h.Mint, SubjectLabel: h.Symbol,
				Unit: "usd", Value: h.ValueUSD, Formula: "balance × price", Worked: fmt.Sprintf("%s × %s", reading.Display(h.Amount, "tokens"), money(h.PriceUSD)),
				Parents: h.FactIDs, At: now})
			if err != nil {
				return nil, err
			}
		} else {
			p.Partial = true
		}
		if h.Flag != "ok" {
			p.Partial = p.Partial || h.Flag == "unpriced"
		}
		ids := h.FactIDs
		if valFact != 0 {
			ids = append([]int64{valFact}, ids...)
		}
		sh := store.SnapshotHolding{Mint: h.Mint, Symbol: h.Symbol, Name: t.Meta.Name, Amount: h.Amount, Decimals: h.Decimals,
			Stable: p.Stable[h.Mint], PriceAFact: t.AFact, PriceBFact: t.BFact, AmountFact: t.AmountFact, ValueFact: valFact,
			PriceUSD: h.PriceUSD, ValueUSD: h.ValueUSD, Share: h.Share, Flag: h.Flag, GapPct: h.GapPct, FlagSentence: h.FlagSentence}
		if g.Safety {
			sh.Safety = safetyView(safetyOf[h.Mint])
		}
		p.Holdings = append(p.Holdings, sh)
		p.Measures = append(p.Measures, measures.Holding{Mint: h.Mint, Symbol: h.Symbol, Amount: h.Amount, PriceUSD: h.PriceUSD, ValueUSD: h.ValueUSD,
			Flag: h.Flag, Native: h.Mint == WSOL && t.Bal.Native, FactIDs: ids})
	}
	if v.TotalUSD != nil {
		if p.TotalFact, err = s.AddDerived(ctx, sc, store.Derived{Name: "total_usd", Label: "Treasury total", Subject: subject, SubjectLabel: "Treasury",
			Unit: "usd", Value: v.TotalUSD, Formula: v.Formula, Worked: v.Worked, Parents: v.FactIDs, At: now}); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// PegBand is how far from $1 a stablecoin's price may be and still count.
const PegBand = 0.02

// Pegged reports whether a coin's price is within PegBand of $1: the market
// price when CoinGecko gives one, else the pool price.
func Pegged(market, pool *float64) bool {
	p := market
	if p == nil {
		p = pool
	}
	return p != nil && math.Abs(*p-1) <= PegBand+1e-9
}

// StableMints are the mints counted as stablecoins, sorted.
func (p *Priced) StableMints() []string {
	out := []string{}
	for m, ok := range p.Stable {
		if ok {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

// Markets adds to in the pools of every token that is not a stablecoin
// (with StablePools, of every token) and, with History, its daily prices,
// each stored as a fact. It reads the tokens in p.Mints.
func (g Gather) Markets(ctx context.Context, sc store.Scope, p *Priced, in *measures.Inputs) {
	s := g.Store
	if in.History == nil {
		in.History = map[string][]measures.PricePoint{}
	}
	for _, m := range p.Mints {
		t := p.By[m]
		if !p.Stable[m] || g.StablePools {
			pools, err := g.CG.TokenPools(ctx, m, p.Labels[m])
			if err == nil {
				for _, pl := range pools {
					rid, _ := s.AddDraft(ctx, sc, pl.Reserve)
					vid, _ := s.AddDraft(ctx, sc, pl.Volume24h)
					mp := measures.Pool{Address: pl.Address, Mint: m, FactIDs: []int64{rid, vid}}
					if pl.Reserve.Value != nil {
						mp.ReserveUSD = *pl.Reserve.Value
					}
					if pl.Volume24h.Value != nil {
						mp.Volume24hUSD = *pl.Volume24h.Value
					}
					in.Pools = append(in.Pools, mp)
				}
			}
		}
		if g.History && !p.Stable[m] && t.Meta.CoinID != "" {
			pts, err := g.CG.MarketChart(ctx, t.Meta.CoinID, m, p.Labels[m], HistoryDays)
			if err == nil {
				for i, pt := range pts {
					if pt.Price.Value == nil {
						continue
					}
					var id int64
					if i == 0 || i == len(pts)-1 { // store the two ends the change is worked from
						id, _ = s.AddDraft(ctx, sc, pt.Price)
					}
					in.History[m] = append(in.History[m], measures.PricePoint{At: pt.At, PriceUSD: *pt.Price.Value, FactID: id})
				}
			}
		}
	}
}

// safety reads both sources for one token. Native SOL has no authorities.
func (g Gather) safety(ctx context.Context, sc store.Scope, mint, symbol string, native bool) safety.Result {
	var chain safety.Chain
	if native {
		chain.OK = true
	} else if m, err := g.Chain.Mint(ctx, mint); err != nil {
		chain.Err = "Not read on Solana"
	} else if m.Exists {
		chain.OK = true
		if m.MintAuthority {
			chain.MintAuthority = strp("live")
		}
		if m.FreezeAuthority {
			chain.FreezeAuthority = strp("live")
		}
	}
	var cgs safety.CoinGecko
	info, err := g.CG.TokenInfo(ctx, mint, symbol)
	if err == nil && info.Found && info.MintAuthority != "unknown" && info.FreezeAuthority != "unknown" {
		cgs.Found = true
		if info.MintAuthority == "live" {
			cgs.MintAuthority = strp("live")
		}
		if info.FreezeAuthority == "live" {
			cgs.FreezeAuthority = strp("live")
		}
	}
	if err == nil && info.Top10Share != nil && info.Top10Share.Value != nil {
		v := *info.Top10Share.Value
		cgs.Top10Share = &v
		if id, err := g.Store.AddDraft(ctx, sc, *info.Top10Share); err == nil {
			cgs.FactIDs = append(cgs.FactIDs, id)
		}
	}
	return safety.Assess(mint, symbol, chain, cgs, 0)
}
