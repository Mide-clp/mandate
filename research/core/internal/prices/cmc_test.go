package prices

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
)

// A dead token: address shaped, with no pool on DexScreener and no CoinGecko
// price (the fake answers both with nothing).
const deadMint = "DeadMint11111111111111111111111111111111111"

// cmcFake is a CoinMarketCap stand in: id 101 has a price, 102 has none;
// the DEX price answers for any address. Synthetic answers in the
// documented shape, placeholder coins only.
type cmcFake struct {
	mu        sync.Mutex
	quoteIDs  []string
	dexAsked  []string
	refuse    bool
	classes   []cmc.Class
	keyHeader []string
}

func (f *cmcFake) Take(_ context.Context, class cmc.Class, credits int) (bool, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.classes = append(f.classes, class)
	if f.refuse {
		return false, "the day's 450 credits are used; the next UTC day starts again", nil
	}
	return true, "", nil
}

func (f *cmcFake) Settle(context.Context, int, int) {}

func (f *cmcFake) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.keyHeader = append(f.keyHeader, r.Header.Get("X-CMC_PRO_API_KEY"))
	f.mu.Unlock()
	switch r.URL.Path {
	case "/v3/cryptocurrency/quotes/latest":
		f.mu.Lock()
		f.quoteIDs = append(f.quoteIDs, r.URL.Query().Get("id"))
		f.mu.Unlock()
		var parts []string
		for _, id := range strings.Split(r.URL.Query().Get("id"), ",") {
			switch id {
			case "101":
				parts = append(parts, `{"id":101,"name":"[Coin A]","symbol":"CNA","slug":"coin-a","quote":{"USD":{"price":0.0042,"last_updated":"2026-10-20T12:00:00.000Z"}}}`)
			case "102":
				parts = append(parts, `{"id":102,"name":"[Coin B]","symbol":"CNB","slug":"coin-b","quote":{}}`)
			}
		}
		w.Write([]byte(`{"status":{"error_code":0,"credit_count":1},"data":[` + strings.Join(parts, ",") + `]}`))
	case "/v1/dex/token/price":
		f.mu.Lock()
		f.dexAsked = append(f.dexAsked, r.URL.Query().Get("platform")+":"+r.URL.Query().Get("address"))
		f.mu.Unlock()
		w.Write([]byte(`{"status":{"error_code":0,"credit_count":1},"data":{"a":"x","sym":"TKE","p":0.000123,"l":52000}}`))
	default:
		w.WriteHeader(404)
	}
}

func withCMCFake(t *testing.T, s *Sources) *cmcFake {
	t.Helper()
	f := &cmcFake{}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	s.CMC = &cmc.Client{Base: srv.URL, Key: "placeholder-cmc-key", HTTP: srv.Client(), Guard: f}
	return f
}

func byID(marks []Mark) map[string]Mark {
	out := map[string]Mark{}
	for _, m := range marks {
		out[m.SubjectID] = m
	}
	return out
}

// The fallback order: the usual route first; what it leaves unpriced and
// has a CoinMarketCap id is asked in one batch; a token with no id whose
// pool DexScreener misses is asked on the DEX API. A coin the usual route
// priced is never asked at CoinMarketCap.
func TestCoinMarketCapFallbackOrder(t *testing.T) {
	f, s := newFake(t)
	c := withCMCFake(t, s)
	targets := []Target{
		{SubjectID: "sol", Kind: "coin", Identifier: "solana", CMCID: 5},
		{SubjectID: "ghost", Kind: "coin", Identifier: "ghost", CMCID: 101},
		{SubjectID: "noroute", Kind: "protocol", Identifier: "fixture-swap", CMCID: 102},
		{SubjectID: "dead", Kind: "token", Chain: "solana", Identifier: deadMint},
		{SubjectID: "nvda", Kind: "stock", Identifier: "nvda", CMCID: 101},
	}
	marks, notes, why := QuoteWhy(Scheduled(context.Background()), s, targets, afterClose)
	by := byID(marks)
	if by["sol"].Source != "coingecko" || by["ghost"].Source != "coinmarketcap" || by["ghost"].Price != 0.0042 {
		t.Fatalf("marks: %+v", by)
	}
	if m := by["dead"]; m.Source != "coinmarketcap_dex" || m.Price != 0.000123 || m.Liquidity == nil || *m.Liquidity != 52000 {
		t.Fatalf("dex: %+v", m)
	}
	if by["nvda"].Source != "yahoo" {
		t.Fatalf("a stock never goes to CoinMarketCap: %+v", by["nvda"])
	}
	if _, ok := by["noroute"]; ok {
		t.Fatal("no CoinMarketCap price was invented")
	}
	if !strings.Contains(why["noroute"], "no token for it is known yet") || !strings.Contains(why["noroute"], "CoinMarketCap has no price for it either") {
		t.Fatalf("why: %q", why["noroute"])
	}
	if _, ok := why["ghost"]; ok {
		t.Fatalf("a priced coin keeps no reason: %q", why["ghost"])
	}
	if len(c.quoteIDs) != 1 || c.quoteIDs[0] != "101,102" {
		t.Fatalf("one batch of the unpriced ids: %v", c.quoteIDs)
	}
	if len(c.dexAsked) != 1 || c.dexAsked[0] != "solana:"+deadMint {
		t.Fatalf("dex asked: %v", c.dexAsked)
	}
	if c.classes[0] != cmc.Essential {
		t.Fatalf("the scheduled check is essential: %v", c.classes)
	}
	if c.classes[len(c.classes)-1] != cmc.Optional {
		t.Fatalf("the DEX price is optional: %v", c.classes)
	}
	if f.cgCalls.Load() == 0 {
		t.Fatal("CoinGecko was still asked first")
	}
	found := false
	for _, n := range notes {
		found = found || strings.Contains(n, "coinmarketcap priced 2")
	}
	if !found {
		t.Fatalf("notes: %v", notes)
	}
	for _, h := range c.keyHeader {
		if h != "placeholder-cmc-key" {
			t.Fatalf("the key header: %q", h)
		}
	}
	// a watchlist opened between checks is optional
	c.classes = nil
	// (102 had no price, so it is not cached and is asked again)
	if _, _, _ = QuoteWhy(context.Background(), s, targets[2:3], afterClose); len(c.classes) != 1 || c.classes[0] != cmc.Optional {
		t.Fatalf("a live view is optional: %v", c.classes)
	}
}

// Main: CoinMarketCap first, the usual route not asked; when CoinMarketCap
// has nothing the usual route is; a probe asks the usual route first.
func TestCoinMarketCapMain(t *testing.T) {
	f, s := newFake(t)
	c := withCMCFake(t, s)
	marks, _, _ := QuoteWhy(Scheduled(context.Background()), s, []Target{{SubjectID: "a", Kind: "coin", Identifier: "solana", CMCID: 101, CMCMain: true}}, afterClose)
	if m := byID(marks)["a"]; m.Source != "coinmarketcap" || f.cgCalls.Load() != 0 {
		t.Fatalf("main: %+v, CoinGecko calls %d", m, f.cgCalls.Load())
	}
	marks, _, _ = QuoteWhy(Scheduled(context.Background()), s, []Target{{SubjectID: "b", Kind: "coin", Identifier: "solana", CMCID: 102, CMCMain: true}}, afterClose)
	if m := byID(marks)["b"]; m.Source != "coingecko" || len(c.quoteIDs) != 2 {
		t.Fatalf("main with no CoinMarketCap price: %+v, CoinMarketCap calls %v", m, c.quoteIDs)
	}
	before := len(c.quoteIDs)
	marks, _, _ = QuoteWhy(Scheduled(context.Background()), s, []Target{{SubjectID: "c", Kind: "coin", Identifier: "solana", CMCID: 101, CMCMain: true, CMCProbe: true}}, afterClose)
	if m := byID(marks)["c"]; m.Source != "coingecko" || len(c.quoteIDs) != before {
		t.Fatalf("probe: %+v, CoinMarketCap calls %v", m, c.quoteIDs)
	}
}

// With no key, or no client, nothing changes and nothing is asked.
func TestCoinMarketCapOffChangesNothing(t *testing.T) {
	_, s := newFake(t)
	c := withCMCFake(t, s)
	s.CMC.Key = ""
	targets := []Target{{SubjectID: "ghost", Kind: "coin", Identifier: "ghost", CMCID: 101}, {SubjectID: "dead", Kind: "token", Chain: "solana", Identifier: deadMint}}
	marks, _, why := QuoteWhy(Scheduled(context.Background()), s, targets, afterClose)
	if len(marks) != 0 || strings.Contains(why["ghost"], "CoinMarketCap") || len(c.keyHeader) != 0 {
		t.Fatalf("keyless: %+v %v, %d calls", marks, why, len(c.keyHeader))
	}
	s.CMC = nil
	if marks, _, _ := QuoteWhy(context.Background(), s, targets, afterClose); len(marks) != 0 {
		t.Fatalf("no client: %+v", marks)
	}
}

// A refusal by the credit guard is said in the reason, and nothing is asked.
func TestCoinMarketCapRefusedIsSaid(t *testing.T) {
	_, s := newFake(t)
	c := withCMCFake(t, s)
	c.refuse = true
	_, _, why := QuoteWhy(Scheduled(context.Background()), s, []Target{{SubjectID: "ghost", Kind: "coin", Identifier: "ghost", CMCID: 101}}, afterClose)
	if !strings.Contains(why["ghost"], `CoinGecko has no price for the id "ghost"`) || !strings.Contains(why["ghost"], "CoinMarketCap was not asked (the day's 450 credits are used") {
		t.Fatalf("why: %q", why["ghost"])
	}
	if len(c.quoteIDs) != 0 {
		t.Fatal("a refused call reached the server")
	}
}
