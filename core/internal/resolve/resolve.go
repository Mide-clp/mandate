// Package resolve says what a pasted text is, for the front door's one
// paste box: GET /api/resolve?q= answers
// {kind: squads | vault | wallet | mint | coin | unknown, id, symbol?, name?}.
//
//   - A ticker (2 to 10 letters, an optional leading $) is looked up with
//     CoinGecko's search: the coin whose symbol matches, the highest by
//     market value, with its Solana mint where it has one.
//   - An address is read on Solana: a token mint; else a Squads multisig or
//     one of its vaults (internal/checkup's classification), whose id is the
//     multisig; an account like a Squads vault (off the curve, held by
//     Solana's system program) whose team is not found is a vault, with its
//     own id; else a wallet.
//   - Anything else, or a ticker CoinGecko does not know, is unknown.
//
// Public, with fair use: a visitor may resolve PerDay texts a day (resetting
// 00:00 UTC), and an unknown answer is not counted. CoinGecko answers are
// stored (internal/cg) and a text resolved in the last hour is answered
// again without calling anyone. Addresses are personal: nothing here logs
// one.
package resolve

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
	"github.com/mide-clp/mandate/internal/vault"
	"github.com/mide-clp/mandate/internal/visitor"
)

// Kinds.
const (
	KindSquads = "squads"
	// KindVault is an address that looks like a Squads vault (off the
	// curve, held by the system program) whose team Mandate did not find in
	// its recent transactions. It is not kept: the team may be found later.
	KindVault   = "vault"
	KindWallet  = "wallet"
	KindMint    = "mint"
	KindCoin    = "coin"
	KindUnknown = "unknown"
)

// Result is the answer. For a coin, Mint is its Solana mint when it has one.
type Result struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Symbol string `json:"symbol,omitempty"`
	Name   string `json:"name,omitempty"`
	Mint   string `json:"mint,omitempty"`
}

// Endpoints used.
const (
	EPSearch = "/search"
	EPCoin   = "/coins/{id}"
)

var ticker = regexp.MustCompile(`^\$?([A-Za-z]{2,10})$`)

// Resolver resolves pasted texts.
type Resolver struct {
	CG  *cg.Client
	RPC func() vault.Caller
	// MaxVaultLookups bounds the transactions read to find a vault's
	// multisig (checkup.MaxVaultLookups when 0).
	MaxVaultLookups int
	// Known answers an address Mandate already has as a coin, with no
	// call to Solana or CoinGecko; nil: none is known.
	Known func(ctx context.Context, addr string) (Result, bool)
	// KnownSquads answers an address Mandate already has as a Squads or
	// one of its vaults (a team, a treasury, a kept Squads), its id the
	// multisig, with no call; nil: none is known.
	KnownSquads func(ctx context.Context, addr string) (Result, bool)
	// Kept and Keep hold answers that do not change (a coin's address, a
	// ticker, a multisig) across restarts; nil: memory only.
	Kept func(ctx context.Context, key string) (Result, bool)
	Keep func(ctx context.Context, key string, r Result)

	mu    sync.Mutex
	cache map[string]cached
	now   func() time.Time
}

type cached struct {
	r  Result
	at time.Time
}

// NameWait is how long a coin's name may take before the address is
// answered without it.
const NameWait = 1500 * time.Millisecond

// CacheFor is how long a resolved text is answered again without a call.
const CacheFor = time.Hour

func (s *Resolver) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Resolve says what q is. An error means a source did not answer (not
// counted, and not unknown: the visitor may try again).
func (s *Resolver) Resolve(ctx context.Context, q string) (Result, error) {
	q = strings.TrimSpace(q)
	key := q
	if m := ticker.FindStringSubmatch(q); m != nil {
		key = "$" + strings.ToUpper(m[1])
	}
	s.mu.Lock()
	if c, ok := s.cache[key]; ok && s.clock().Sub(c.at) < CacheFor {
		s.mu.Unlock()
		return c.r, nil
	}
	s.mu.Unlock()
	remember := func(r Result) {
		s.mu.Lock()
		if s.cache == nil {
			s.cache = map[string]cached{}
		}
		s.cache[key] = cached{r, s.clock()}
		s.mu.Unlock()
	}
	if s.Kept != nil {
		if r, ok := s.Kept(ctx, key); ok {
			remember(r)
			return r, nil
		}
	}

	if s.KnownSquads != nil && ticker.FindStringSubmatch(q) == nil {
		if r, ok := s.KnownSquads(ctx, q); ok {
			remember(r)
			return r, nil
		}
	}
	var r Result
	var err error
	switch m := ticker.FindStringSubmatch(q); {
	case m != nil:
		r, err = s.coin(ctx, m[1])
	default:
		if a, perr := checkup.ParseAddress(q); perr == nil {
			r, err = s.address(ctx, a)
		} else {
			r = Result{Kind: KindUnknown}
		}
	}
	if err != nil {
		return Result{}, err
	}
	if r.Kind != KindUnknown {
		remember(r)
		// A wallet's answer is not kept: it is one read, and a wallet's
		// address is its owner's.
		if s.Keep != nil && r.Kind != KindWallet && r.Kind != KindVault && (r.Kind != KindCoin || r.Mint != "") {
			s.Keep(ctx, key, r)
		}
	}
	return r, nil
}

// Has reports whether q is already known, so answering it calls no one: a
// text answered in the last hour or kept, a coin Mandate follows, or a
// Squads or vault it already has.
func (s *Resolver) Has(ctx context.Context, q string) bool {
	q = strings.TrimSpace(q)
	key := q
	m := ticker.FindStringSubmatch(q)
	if m != nil {
		key = "$" + strings.ToUpper(m[1])
	}
	s.mu.Lock()
	c, ok := s.cache[key]
	s.mu.Unlock()
	if ok && s.clock().Sub(c.at) < CacheFor {
		return true
	}
	if s.Kept != nil {
		if _, ok := s.Kept(ctx, key); ok {
			return true
		}
	}
	if m != nil {
		return false
	}
	if s.KnownSquads != nil {
		if _, ok := s.KnownSquads(ctx, q); ok {
			return true
		}
	}
	if s.Known != nil {
		if _, ok := s.Known(ctx, q); ok {
			return true
		}
	}
	return false
}

// coin looks a ticker up: search, then the coin's page for its Solana mint.
func (s *Resolver) coin(ctx context.Context, sym string) (Result, error) {
	a, err := s.CG.Get(ctx, EPSearch, "/api/v3/search", url.Values{"query": {strings.ToLower(sym)}})
	if err != nil {
		if !s.CG.Live() {
			return Result{Kind: KindUnknown}, nil // no key: no ticker is known
		}
		return Result{}, err
	}
	var body struct {
		Coins []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Symbol string `json:"symbol"`
			Rank   *int   `json:"market_cap_rank"`
		} `json:"coins"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return Result{}, errors.New("CoinGecko search: unreadable answer")
	}
	type hit struct {
		id, name, symbol string
		rank             int
	}
	var hits []hit
	for _, c := range body.Coins {
		if !strings.EqualFold(c.Symbol, sym) {
			continue
		}
		rank := 1 << 30
		if c.Rank != nil {
			rank = *c.Rank
		}
		hits = append(hits, hit{c.ID, c.Name, c.Symbol, rank})
	}
	if len(hits) == 0 {
		return Result{Kind: KindUnknown}, nil
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].rank < hits[j].rank })
	h := hits[0]
	r := Result{Kind: KindCoin, ID: h.id, Symbol: strings.ToUpper(h.symbol), Name: h.name}
	ca, err := s.CG.Get(ctx, EPCoin, "/api/v3/coins/"+h.id, url.Values{"localization": {"false"}, "tickers": {"false"},
		"market_data": {"false"}, "community_data": {"false"}, "developer_data": {"false"}, "sparkline": {"false"}})
	if err != nil {
		return r, nil // the coin is known; its mint could not be read now
	}
	var coin struct {
		Platforms map[string]string `json:"platforms"`
	}
	if json.Unmarshal(ca.Body, &coin) == nil {
		if m := strings.TrimSpace(coin.Platforms["solana"]); m != "" {
			if _, err := checkup.ParseAddress(m); err == nil {
				r.Mint = m
			}
		}
	}
	return r, nil
}

// Address is what an address is on Solana: squads (ID the multisig, for a
// vault too), wallet or mint. An error is Solana's: it did not answer.
func (s *Resolver) Address(ctx context.Context, a wallet.PublicKey) (Result, error) {
	return s.address(ctx, a)
}

// address reads what an address is on Solana.
func (s *Resolver) address(ctx context.Context, a wallet.PublicKey) (Result, error) {
	if s.Known != nil {
		if r, ok := s.Known(ctx, a.String()); ok {
			return r, nil
		}
	}
	c := s.RPC()
	isMint, owner, err := readAccount(ctx, c, a)
	if err != nil {
		return Result{}, err
	}
	if isMint {
		r := Result{Kind: KindMint, ID: a.String()}
		if s.CG != nil {
			// the name is a nicety: the page is not kept waiting for it
			ctx, cancel := context.WithTimeout(ctx, NameWait)
			defer cancel()
			if ta, err := s.CG.Get(ctx, tokenmeasures.EPToken, "/api/v3/onchain/networks/solana/tokens/"+a.String(), nil); err == nil {
				if t, err := tokenmeasures.ParseToken(ta); err == nil {
					r.Symbol, r.Name = t.Symbol, t.Name
				}
			}
		}
		return r, nil
	}
	// A multisig's vaults sit at addresses off the curve and the multisig
	// itself is an account of the Squads program; an address on the curve
	// that no program owns is a person's wallet, and none of its
	// transactions are read.
	if wallet.OnCurve(a) && (owner == "" || owner == wallet.SystemProgram.String()) {
		return Result{Kind: KindWallet, ID: a.String()}, nil
	}
	n := s.MaxVaultLookups
	if n <= 0 {
		n = checkup.MaxVaultLookups
	}
	f, err := checkup.Classify(ctx, c, a, n)
	if err != nil {
		// Solana answered the account read above but not the reads that
		// look for its team: the cause is said, never "a wallet"
		return Result{}, err
	}
	switch f.Kind {
	case checkup.KindSquads, checkup.KindSquadsVault:
		return Result{Kind: KindSquads, ID: f.Multisig}, nil
	}
	if !wallet.OnCurve(a) && owner == wallet.SystemProgram.String() {
		return Result{Kind: KindVault, ID: a.String()}, nil
	}
	return Result{Kind: KindWallet, ID: a.String()}, nil
}

// SPL mints are 82 bytes; a Token-2022 mint with extensions is longer and
// says so in its account-type byte (1 mint, 2 token account) at 165.
const (
	mintLen        = 82
	accountTypeAt  = 165
	accountTypeMnt = 1
)

// readAccount says whether a is a coin's address, and which program owns
// the account ("" when there is no account).
func readAccount(ctx context.Context, c vault.Caller, a wallet.PublicKey) (bool, string, error) {
	var res struct {
		Value *struct {
			Owner string   `json:"owner"`
			Data  []string `json:"data"`
		} `json:"value"`
	}
	if err := c.Call(ctx, "getAccountInfo", []any{a.String(), map[string]any{"encoding": "base64", "commitment": wallet.Confirmed}}, &res); err != nil {
		return false, "", errors.New("could not read the address on Solana")
	}
	if res.Value == nil {
		return false, "", nil
	}
	if len(res.Value.Data) == 0 {
		return false, res.Value.Owner, nil
	}
	owner := res.Value.Owner
	if owner != wallet.TokenProgram.String() && owner != wallet.Token2022Program.String() {
		return false, owner, nil
	}
	data, err := base64.StdEncoding.DecodeString(res.Value.Data[0])
	if err != nil {
		return false, owner, nil
	}
	switch {
	case len(data) == mintLen:
		return true, owner, nil
	case len(data) > accountTypeAt && owner == wallet.Token2022Program.String():
		return data[accountTypeAt] == accountTypeMnt, owner, nil
	}
	return false, owner, nil
}

// Handler serves GET /api/resolve?q= with fair use.
type Handler struct {
	Resolver *Resolver
	// Counter counts each visitor's resolves a day; PerDay is the most.
	Counter fairuse.Counter
	PerDay  int
	// Key hashes the visitor's address (never stored raw).
	Key func() []byte
	Now func() time.Time
}

// DefaultPerDay is a visitor's resolves a day (MANDATE_RESOLVE_PER_DAY).
const DefaultPerDay = 100

func (h *Handler) visitor(r *http.Request) string {
	var k []byte
	if h.Key != nil {
		k = h.Key()
	}
	m := hmac.New(sha256.New, k)
	m.Write([]byte("resolve visitor\x00" + fairuse.ClientIP(r)))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// textKey is a pasted text as the day's count keeps it: keyed, never raw.
func (h *Handler) textKey(q string) string {
	var k []byte
	if h.Key != nil {
		k = h.Key()
	}
	m := hmac.New(sha256.New, k)
	m.Write([]byte("resolve text\x00" + strings.TrimSpace(q)))
	return hex.EncodeToString(m.Sum(nil))[:24]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type problem struct {
	Error    string `json:"error"`
	Sentence string `json:"sentence"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, problem{"method", "Use GET."})
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 64 {
		writeJSON(w, http.StatusOK, Result{Kind: KindUnknown})
		return
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	day := now.Truncate(24 * time.Hour)
	per := h.PerDay
	if per <= 0 {
		per = DefaultPerDay
	}
	who := h.visitor(r)
	// the operator's own checks (admin token) count against no visitor's share
	counted := h.Counter != nil && !visitor.Operator(r.Context())
	// only a text new to Mandate and to this visitor today counts, and a
	// known one answers at the limit too: a Squads or vault Mandate has, a
	// text answered or kept, or one this visitor resolved today
	seen := "resolved:" + h.textKey(q)
	if counted {
		if n, err := h.Counter.Count(r.Context(), day, who, seen); err == nil && n > 0 {
			counted = false
		} else if h.Resolver.Has(r.Context(), q) {
			counted = false
		}
	}
	if counted {
		if n, err := h.Counter.Count(r.Context(), day, who, "resolve"); err == nil && n >= per {
			w.Header().Set("Retry-After", fmt.Sprint(int(day.Add(24*time.Hour).Sub(now).Seconds())+1))
			writeJSON(w, http.StatusTooManyRequests, problem{"limit",
				"You've reached today's limit for lookups."})
			return
		}
	}
	res, err := h.Resolver.Resolve(r.Context(), q)
	if errors.Is(err, checkup.ErrVaultRead) {
		writeJSON(w, http.StatusBadGateway, problem{"solana", checkup.ErrVaultRead.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, problem{"source", "Mandate could not look this up just now. Try again in a minute."})
		return
	}
	if res.Kind != KindUnknown && counted {
		_, _, _ = h.Counter.Incr(r.Context(), day, who, "resolve", per)
		_, _, _ = h.Counter.Incr(r.Context(), day, who, seen, 1<<30)
	}
	writeJSON(w, http.StatusOK, res)
}
