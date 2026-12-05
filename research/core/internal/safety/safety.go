// Package safety is the read-only token safety check, Mandate's
// replacement for the old app's /api/token-intelligence: for a Solana token,
// who can still mint or freeze it, how many hold it, how much the ten largest
// accounts hold, and its market (24 hour volume, market cap, money in its
// pools). It reads the Solana RPC (Helius when a key exists) and DexScreener
// through the core's shared client, so the per-host rate limits apply, and it
// keeps each answer for CacheFor. It never stores or returns a credential:
// sources are named by their key-free URLs (clients.SafeURL) and every error
// is redacted before it is sent.
package safety

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// CacheFor is how long one check is reused; a refresh inside MinRefresh of
// the last fetch is answered from the cache too.
const (
	CacheFor   = 15 * time.Minute
	MinRefresh = time.Minute
	// holderWant caps the holder count at two Helius pages (2,000 owners);
	// past that the answer is "at least 2,000".
	holderWant = 2000
	// thinVolume is the 24 hour volume under which trading is called thin.
	thinVolume = 1000.0
)

// Levels, mildest first.
const (
	OK      = "ok"
	Watch   = "watch"
	Risk    = "risk"
	Unknown = "unknown"
)

// Mint is the parsed mint account.
type Mint struct {
	MintAuthority   *string  `json:"mint_authority"`
	FreezeAuthority *string  `json:"freeze_authority"`
	Program         string   `json:"program"` // token or token-2022
	Extensions      []string `json:"extensions"`
	Dangerous       []string `json:"dangerous_extensions"`
	Supply          string   `json:"supply"`
	Decimals        int      `json:"decimals"`
}

// Holders is the owner count seen; AtLeast means the count stopped at the cap.
type Holders struct {
	Count   int  `json:"count"`
	AtLeast bool `json:"at_least"`
}

// Market is the best DexScreener pair by liquidity.
type Market struct {
	PriceUSD     float64    `json:"price_usd"`
	LiquidityUSD float64    `json:"liquidity_usd"`
	Volume24hUSD float64    `json:"volume_24h_usd"`
	MarketCapUSD float64    `json:"market_cap_usd"`
	FDVUSD       float64    `json:"fdv_usd"`
	Dex          string     `json:"dex"`
	PairURL      string     `json:"pair_url"`
	PairCreated  *time.Time `json:"pair_created_at"`
	Pairs        int        `json:"pairs"`
}

// Check is one judged fact; Limit is the threshold it was judged against.
type Check struct {
	Key   string  `json:"key"`
	Level string  `json:"level"`
	Value any     `json:"value"`
	Limit float64 `json:"limit,omitempty"`
}

// Link is an outside page for a closer look.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Report is the whole answer.
type Report struct {
	SubjectID  string            `json:"subject_id"`
	Ticker     string            `json:"ticker"`
	Kind       string            `json:"kind"`
	Chain      string            `json:"chain"`
	Address    string            `json:"address"`
	Applicable bool              `json:"applicable"`
	Reason     string            `json:"reason,omitempty"`
	Level      string            `json:"level"`
	CheckedAt  time.Time         `json:"checked_at"`
	Cached     bool              `json:"cached"`
	Mint       *Mint             `json:"mint"`
	Holders    *Holders          `json:"holders"`
	Top10Share *float64          `json:"top10_share"`
	Market     *Market           `json:"market"`
	Checks     []Check           `json:"checks"`
	Links      []Link            `json:"links"`
	Sources    []string          `json:"sources"`
	Errors     map[string]string `json:"errors,omitempty"`
}

// Service answers checks, caching each by mint.
type Service struct {
	pool *pgxpool.Pool
	svc  *clients.Clients
	now  func() time.Time

	mu       sync.Mutex
	cache    map[string]Report
	inflight map[string]chan struct{}
}

// New makes a service; svc may be nil, and then every check says so.
func New(pool *pgxpool.Pool, svc *clients.Clients) *Service {
	return &Service{pool: pool, svc: svc, now: time.Now, cache: map[string]Report{}, inflight: map[string]chan struct{}{}}
}

// RegisterRoutes mounts GET /api/portfolio/assets/{subject}/safety.
func RegisterRoutes(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("GET /api/portfolio/assets/{subject}/safety", s.handle)
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type subject struct{ id, kind, chain, ident, ticker string }

func (s *Service) subject(ctx context.Context, ref string) (*subject, error) {
	ref = strings.TrimSpace(ref)
	q := `select id::text, kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(symbol, name, identifier, '') from subjects where `
	var row pgx.Row
	if uuidRe.MatchString(ref) {
		row = s.pool.QueryRow(ctx, q+`id = $1`, ref)
	} else {
		row = s.pool.QueryRow(ctx, q+`upper(coalesce(symbol, name, identifier)) = upper($1) or identifier = $1 order by created_at limit 1`, ref)
	}
	var x subject
	if err := row.Scan(&x.id, &x.kind, &x.chain, &x.ident, &x.ticker); err != nil {
		return nil, err
	}
	return &x, nil
}

func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	subj, err := s.subject(r.Context(), r.PathValue("subject"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such asset"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": clients.RedactText(err.Error())})
		return
	}
	rep := s.Check(r.Context(), subj, r.URL.Query().Get("refresh") == "1")
	writeJSON(w, http.StatusOK, rep)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) base(subj *subject) Report {
	return Report{SubjectID: subj.id, Ticker: subj.ticker, Kind: subj.kind, Chain: subj.chain, Address: subj.ident,
		Level: Unknown, Checks: []Check{}, Links: []Link{}, Sources: []string{}}
}

// Check runs (or reuses) the safety check for one subject.
func (s *Service) Check(ctx context.Context, subj *subject, refresh bool) Report {
	if subj.kind != "token" || !strings.EqualFold(subj.chain, "solana") || subj.ident == "" {
		rep := s.base(subj)
		rep.CheckedAt = s.now().UTC()
		switch {
		case subj.kind == "token":
			rep.Reason = "The safety check reads Solana tokens; this token is on another chain."
		case subj.kind == "coin":
			rep.Reason = "An established coin has no single token account to check; the check is for tokens bought by address."
		default:
			rep.Reason = "Only tokens have a mint to check."
		}
		return rep
	}
	key := subj.ident
	for {
		s.mu.Lock()
		if c, ok := s.cache[key]; ok {
			age := s.now().Sub(c.CheckedAt)
			if age < CacheFor && (!refresh || age < MinRefresh) {
				s.mu.Unlock()
				c.Cached = true
				c.SubjectID, c.Ticker = subj.id, subj.ticker
				return c
			}
		}
		if ch, ok := s.inflight[key]; ok {
			s.mu.Unlock()
			select {
			case <-ch:
				refresh = false
				continue
			case <-ctx.Done():
				rep := s.base(subj)
				rep.Errors = map[string]string{"check": "the request ended before the check finished"}
				return rep
			}
		}
		ch := make(chan struct{})
		s.inflight[key] = ch
		s.mu.Unlock()
		// The fetch outlives a client that hangs up, so its answer still lands in the cache.
		fctx, cancel := context.WithTimeout(clients.Fresh(context.WithoutCancel(ctx)), 45*time.Second)
		rep := s.fetch(fctx, subj)
		cancel()
		s.mu.Lock()
		if len(rep.Errors) < 3 { // a total outage is not worth keeping for 15 minutes
			s.cache[key] = rep
		}
		delete(s.inflight, key)
		close(ch)
		s.mu.Unlock()
		return rep
	}
}

func (s *Service) fetch(ctx context.Context, subj *subject) Report {
	rep := s.base(subj)
	rep.Applicable = true
	rep.CheckedAt = s.now().UTC()
	mint := subj.ident
	rep.Links = []Link{
		{Label: "RugCheck", URL: "https://rugcheck.xyz/tokens/" + mint},
		{Label: "Solscan", URL: "https://solscan.io/token/" + mint},
	}
	errs := map[string]string{}
	note := func(k string, err error) { errs[k] = clients.RedactText(err.Error()) }
	if s.svc == nil || s.svc.Solana == nil || s.svc.DexScreener == nil {
		rep.Errors = map[string]string{"check": "the core has no market clients configured"}
		return rep
	}
	t := gate.Defaults
	if s.pool != nil {
		t = gate.Load(ctx, s.pool)
	}
	rep.Sources = append(rep.Sources, s.svc.Solana.RPCURL())

	mi, _, err := s.svc.Solana.Mint(ctx, mint)
	if err != nil {
		note("mint", err)
	} else {
		m := &Mint{MintAuthority: mi.MintAuthority, FreezeAuthority: mi.FreezeAuthority, Program: "token",
			Extensions: append([]string{}, mi.Extensions...), Dangerous: []string{}, Supply: mi.Supply, Decimals: mi.Decimals}
		if mi.Owner == "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb" {
			m.Program = "token-2022"
		}
		for _, e := range mi.Extensions {
			switch e {
			case "transferFeeConfig", "transferHook", "permanentDelegate", "nonTransferable", "defaultAccountState":
				m.Dangerous = append(m.Dangerous, e)
			}
		}
		rep.Mint = m
		rep.Checks = append(rep.Checks,
			Check{Key: "mint_authority", Level: pick(m.MintAuthority == nil, OK, Risk), Value: m.MintAuthority},
			Check{Key: "freeze_authority", Level: pick(m.FreezeAuthority == nil, OK, Risk), Value: m.FreezeAuthority})
		if m.Program == "token-2022" {
			rep.Checks = append(rep.Checks, Check{Key: "extensions", Level: pick(len(m.Dangerous) == 0, OK, Risk), Value: m.Dangerous})
		}
		accts, _, err := s.svc.Solana.LargestAccounts(ctx, mint)
		if err != nil {
			note("top10", err)
		} else if share, err := clients.TopShare(accts, mi.Supply, 10); err != nil {
			note("top10", err)
		} else {
			rep.Top10Share = &share
			rep.Checks = append(rep.Checks, Check{Key: "top10_share", Level: pick(share <= t.MaxTop10Share, OK, Watch), Value: share, Limit: t.MaxTop10Share})
		}
	}

	if s.svc.Solana.HasHelius() {
		n, _, _, err := s.svc.Solana.HolderCountAtLeast(ctx, mint, holderWant)
		if err != nil {
			note("holders", err)
		} else {
			rep.Holders = &Holders{Count: n, AtLeast: n >= holderWant}
			rep.Checks = append(rep.Checks, Check{Key: "holders", Level: pick(n >= t.MinHolders, OK, Watch), Value: n, Limit: float64(t.MinHolders)})
		}
	} else {
		rep.Checks = append(rep.Checks, Check{Key: "holders", Level: Unknown, Value: nil, Limit: float64(t.MinHolders)})
	}

	pairs, r, err := s.svc.DexScreener.TokenPairs(ctx, "solana", mint)
	if r != nil {
		rep.Sources = append(rep.Sources, clients.HostOnly(r.URL))
	}
	switch {
	case err != nil:
		note("market", err)
	case len(pairs) == 0:
		rep.Checks = append(rep.Checks, Check{Key: "liquidity", Level: Risk, Value: 0.0, Limit: t.MinLiquidityUSD})
	default:
		p := pairs[0]
		m := &Market{PriceUSD: clients.ParsePrice(p.PriceUsd), LiquidityUSD: p.Liquidity.Usd, Volume24hUSD: p.Volume.H24,
			MarketCapUSD: p.MarketCap, FDVUSD: p.FDV, Dex: p.DexID, PairURL: clients.SafeURL(p.URL), Pairs: len(pairs)}
		if p.PairCreatedAt > 0 {
			c := time.UnixMilli(p.PairCreatedAt).UTC()
			m.PairCreated = &c
		}
		rep.Market = m
		liq := OK
		if m.LiquidityUSD < t.MinLiquidityUSD/10 {
			liq = Risk
		} else if m.LiquidityUSD < t.MinLiquidityUSD {
			liq = Watch
		}
		rep.Checks = append(rep.Checks,
			Check{Key: "liquidity", Level: liq, Value: m.LiquidityUSD, Limit: t.MinLiquidityUSD},
			Check{Key: "volume_24h", Level: pick(m.Volume24hUSD >= thinVolume, OK, Watch), Value: m.Volume24hUSD, Limit: thinVolume})
		if m.PairURL != "" {
			rep.Links = append(rep.Links, Link{Label: "DexScreener", URL: m.PairURL})
		}
	}
	if len(errs) > 0 {
		rep.Errors = errs
	}
	rep.Level = Worst(rep.Checks)
	return rep
}

func pick(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

// Worst is the overall level: any risk, else any watch, else ok when at
// least one check ran, else unknown.
func Worst(cs []Check) string {
	out := Unknown
	rank := map[string]int{Unknown: 0, OK: 1, Watch: 2, Risk: 3}
	for _, c := range cs {
		if c.Level != Unknown && rank[c.Level] > rank[out] {
			out = c.Level
		}
	}
	return out
}

// CheckMint runs the check for a bare Solana mint (no subject row), for tools.
func (s *Service) CheckMint(ctx context.Context, mint string) Report {
	return s.Check(ctx, &subject{kind: "token", chain: "solana", ident: mint, ticker: mint}, false)
}
