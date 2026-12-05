package cmc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A placeholder key: never a real one.
const testKey = "placeholder-cmc-key"

// memGuard is a guard in memory: a day's credits and a ceiling.
type memGuard struct {
	mu       sync.Mutex
	used     int
	ceiling  int
	taken    int
	settled  []int
	refusals int
}

func (g *memGuard) Take(_ context.Context, class Class, credits int) (bool, string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.taken++
	u := Usage{Today: g.used, MonthLimit: MonthlyCredits}
	if ok, why := Allow(u, class, credits); !ok {
		g.refusals++
		return false, why, nil
	}
	if g.ceiling > 0 && g.used+credits > g.ceiling {
		g.refusals++
		return false, "test ceiling", nil
	}
	g.used += credits
	return true, "", nil
}

func (g *memGuard) Settle(_ context.Context, reserved, actual int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.used += actual - reserved
	g.settled = append(g.settled, actual)
}

// fixture reads a synthetic CoinMarketCap answer from testdata.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type recorded struct {
	mu    sync.Mutex
	calls []*http.Request
}

func (r *recorded) add(req *http.Request) {
	r.mu.Lock()
	r.calls = append(r.calls, req.Clone(context.Background()))
	r.mu.Unlock()
}

func (r *recorded) n() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func newClient(t *testing.T, h http.HandlerFunc) (*Client, *recorded, *memGuard) {
	t.Helper()
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	g := &memGuard{}
	return &Client{Base: srv.URL, Key: testKey, HTTP: srv.Client(), Guard: g}, rec, g
}

// The key goes in the X-CMC_PRO_API_KEY header and nowhere else: not the
// URL, not an error, not a note.
func TestAuthHeaderOnly(t *testing.T) {
	var notes []string
	c, rec, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v3/cryptocurrency/quotes/latest" && r.URL.Query().Get("id") == "9" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"status":{"error_code":1001,"error_message":"This API Key is invalid.","credit_count":0}}`))
			return
		}
		w.Write(fixture(t, "quotes_object.json"))
	})
	c.Note = func(ok bool, e string) { notes = append(notes, e) }
	if _, err := c.Quotes(context.Background(), Essential, []int{101}); err != nil {
		t.Fatal(err)
	}
	_, err := c.Quotes(context.Background(), Essential, []int{9})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 401 || ae.Code != 1001 {
		t.Fatalf("401: %v", err)
	}
	for _, r := range rec.calls {
		if got := r.Header.Get("X-CMC_PRO_API_KEY"); got != testKey {
			t.Fatalf("header: %q", got)
		}
		if strings.Contains(r.URL.String(), testKey) || r.URL.Query().Has("CMC_PRO_API_KEY") {
			t.Fatalf("the key reached the URL: %s", r.URL)
		}
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(strings.Join(notes, " "), testKey) {
		t.Fatal("the key reached an error or a note")
	}
}

// With no key nothing is asked.
func TestOffMakesNoCall(t *testing.T) {
	c, rec, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) })
	c.Key = "  "
	if _, err := c.Quotes(context.Background(), Essential, []int{1}); !errors.Is(err, ErrOff) {
		t.Fatalf("off: %v", err)
	}
	if _, err := c.Map(context.Background(), Optional); !errors.Is(err, ErrOff) {
		t.Fatalf("map off: %v", err)
	}
	if _, err := c.DexPrice(context.Background(), "solana", "FakeMint1111111111111111111111111111111111"); !errors.Is(err, ErrOff) {
		t.Fatalf("dex off: %v", err)
	}
	var nilClient *Client
	if nilClient.On() {
		t.Fatal("a nil client is off")
	}
	if rec.n() != 0 {
		t.Fatalf("%d calls with no key", rec.n())
	}
}

// Quotes are batched QuoteBatch ids a call, one credit each, and reused
// within QuoteTTL.
func TestQuotesBatchAndCache(t *testing.T) {
	var asked [][]string
	var mu sync.Mutex
	c, rec, g := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		ids := strings.Split(r.URL.Query().Get("id"), ",")
		mu.Lock()
		asked = append(asked, ids)
		mu.Unlock()
		if r.URL.Query().Get("skip_invalid") != "true" || r.URL.Query().Get("convert") != "USD" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		var parts []string
		for _, id := range ids {
			parts = append(parts, `{"id":`+id+`,"slug":"coin-`+id+`","symbol":"C","quote":{"USD":{"price":1.5,"last_updated":"2026-10-20T12:00:00.000Z"}}}`)
		}
		w.Write([]byte(`{"status":{"error_code":0,"credit_count":1},"data":[` + strings.Join(parts, ",") + `]}`))
	})
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	ids := make([]int, 0, 230)
	for i := 1; i <= 230; i++ {
		ids = append(ids, i)
	}
	ids = append(ids, 5, 7, 0, -1) // duplicates and nonsense are dropped
	got, err := c.Quotes(context.Background(), Essential, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 230 || rec.n() != 3 {
		t.Fatalf("priced %d in %d calls", len(got), rec.n())
	}
	for _, a := range asked {
		if len(a) > QuoteBatch {
			t.Fatalf("a batch of %d", len(a))
		}
	}
	if g.used != 3 {
		t.Fatalf("credits %d, want 3", g.used)
	}
	if q := got[5]; q.Price != 1.5 || q.Slug != "coin-5" || q.LastUpdated.IsZero() {
		t.Fatalf("quote: %+v", q)
	}
	// within the TTL: no call
	now = now.Add(QuoteTTL - time.Minute)
	if _, err := c.Quotes(context.Background(), Essential, []int{1, 2, 3}); err != nil || rec.n() != 3 {
		t.Fatalf("cached: %v, %d calls", err, rec.n())
	}
	now = now.Add(2 * time.Minute)
	if _, err := c.Quotes(context.Background(), Essential, []int{1}); err != nil || rec.n() != 4 {
		t.Fatalf("after the TTL: %v, %d calls", err, rec.n())
	}
}

// Both quote shapes the docs show decode: quote as an object keyed by
// currency, and as an array of quotes with their symbol; data as an array
// or as an object keyed by id.
func TestQuoteShapes(t *testing.T) {
	for _, name := range []string{"quotes_object.json", "quotes_array.json", "quotes_by_id.json"} {
		t.Run(name, func(t *testing.T) {
			c, _, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, name)) })
			got, err := c.Quotes(context.Background(), Essential, []int{101, 102})
			if err != nil {
				t.Fatal(err)
			}
			if got[101].Price != 0.0042 || got[101].Slug != "coin-a" {
				t.Fatalf("101: %+v", got[101])
			}
			if _, ok := got[102]; ok {
				t.Fatalf("a coin with no USD price is left out: %+v", got[102])
			}
		})
	}
}

// A 429 is an APIError with CoinMarketCap's code; the reserved credit is
// settled to nothing (errors count no credits), and the next batch is still
// tried.
func TestErrorsSettleToZero(t *testing.T) {
	c, rec, g := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Query().Get("id"), "1,") {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"status":{"error_code":"1008","error_message":"You've exceeded your API Key's HTTP request rate limit.","credit_count":0}}`))
			return
		}
		w.Write([]byte(`{"status":{"error_code":0,"credit_count":1},"data":[]}`))
	})
	ids := make([]int, 0, 150)
	for i := 1; i <= 150; i++ {
		ids = append(ids, i)
	}
	_, err := c.Quotes(context.Background(), Essential, ids)
	var ae *APIError
	if !errors.As(err, &ae) || !ae.RateLimited() || ae.Code != 1008 || !strings.Contains(ae.Error(), "error 1008") {
		t.Fatalf("429: %v", err)
	}
	if rec.n() != 2 {
		t.Fatalf("the second batch is still tried: %d calls", rec.n())
	}
	if g.used != 1 || len(g.settled) != 2 || g.settled[0] != 0 {
		t.Fatalf("credits %d, settled %v", g.used, g.settled)
	}
}

// The guard refuses before any request, and the refusal stops the batches.
func TestGuardRefusesBeforeCalling(t *testing.T) {
	c, rec, g := newClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"data":[]}`)) })
	g.used = DailyCeiling - DailyReserve // the reserve is all that is left
	_, err := c.Quotes(context.Background(), Optional, []int{1})
	var be *BudgetError
	if !errors.As(err, &be) || !strings.Contains(be.Why, "kept for the scheduled price check") {
		t.Fatalf("optional at the reserve: %v", err)
	}
	if rec.n() != 0 {
		t.Fatal("a refused call reached the server")
	}
	if _, err := c.Quotes(context.Background(), Essential, []int{1}); err != nil || rec.n() != 1 {
		t.Fatalf("essential may use the reserve: %v", err)
	}
	g.used = DailyCeiling
	ids := make([]int, 0, 250)
	for i := 1; i <= 250; i++ {
		ids = append(ids, 1000+i)
	}
	if _, err := c.Quotes(context.Background(), Essential, ids); !errors.As(err, &be) || rec.n() != 1 {
		t.Fatalf("at the ceiling: %v, %d calls", err, rec.n())
	}
	c.Guard = nil
	if _, err := c.Quotes(context.Background(), Essential, []int{77}); !errors.As(err, &be) {
		t.Fatalf("no guard refuses: %v", err)
	}
}

// The rule apart from the database.
func TestAllow(t *testing.T) {
	cases := []struct {
		u     Usage
		class Class
		ok    bool
	}{
		{Usage{Today: 0, MonthLimit: 15000}, Optional, true},
		{Usage{Today: 299, MonthLimit: 15000}, Optional, true},
		{Usage{Today: 300, MonthLimit: 15000}, Optional, false},
		{Usage{Today: 300, MonthLimit: 15000}, Essential, true},
		{Usage{Today: 450, MonthLimit: 15000}, Essential, false},
		{Usage{Month: 13600, MonthLimit: 15000}, Optional, false},
		{Usage{Month: 13600, MonthLimit: 15000}, Essential, true},
		{Usage{Month: 14900, MonthLimit: 15000}, Essential, false},
	}
	for i, c := range cases {
		if ok, why := Allow(c.u, c.class, 1); ok != c.ok || (!ok && why == "") {
			t.Errorf("case %d: %v %q", i, ok, why)
		}
	}
}

// /v1/key/info counts no credits: it skips the guard.
func TestKeyUsage(t *testing.T) {
	c, rec, g := newClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "key_info.json")) })
	k, err := c.KeyUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if k.MonthLimit != 15000 || k.MinuteLimit != 50 || k.DayUsed != 12 || k.MonthUsed != 340 || k.MonthLeft == nil || *k.MonthLeft != 14660 {
		t.Fatalf("key info: %+v", k)
	}
	if g.taken != 0 || rec.calls[0].URL.Path != "/v1/key/info" {
		t.Fatalf("guard taken %d times", g.taken)
	}
}

// The map is read page by page with its platform, one credit a page.
func TestMapPages(t *testing.T) {
	c, rec, g := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("aux") != "platform" || r.URL.Query().Get("listing_status") != "active" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		w.Write(fixture(t, "map.json"))
	})
	all, err := c.Map(context.Background(), Optional)
	if err != nil {
		t.Fatal(err)
	}
	if rec.n() != 1 || g.used != 1 || len(all) != 6 {
		t.Fatalf("%d rows in %d calls, %d credits", len(all), rec.n(), g.used)
	}
	if all[2].TokenAddress() == "" || all[2].PlatformSlug() != "solana" {
		t.Fatalf("platform: %+v", all[2])
	}
}

// The DEX price: by platform and address, once a DexEvery per token, and
// only on the chains it knows.
func TestDexPrice(t *testing.T) {
	c, rec, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/dex/token/price" || r.URL.Query().Get("platform") != "solana" {
			t.Errorf("asked %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		w.Write(fixture(t, "dex_price.json"))
	})
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	const mint = "FakeMint1111111111111111111111111111111111"
	q, err := c.DexPrice(context.Background(), "solana", mint)
	if err != nil || q.Price != 0.000123 || q.Liquidity != 52000 {
		t.Fatalf("dex: %+v %v", q, err)
	}
	if _, err := c.DexPrice(context.Background(), "solana", mint); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("again at once: %v", err)
	}
	now = now.Add(DexEvery)
	if _, err := c.DexPrice(context.Background(), "sol", mint); err != nil {
		t.Fatalf("after DexEvery: %v", err)
	}
	if _, err := c.DexPrice(context.Background(), "robinhood", "0xfeedfacefeedfacefeedfacefeedfacefeedface"); err == nil {
		t.Fatal("a chain the DEX map does not name is not asked")
	}
	if rec.n() != 2 {
		t.Fatalf("%d calls", rec.n())
	}
}

func TestCurrencyURL(t *testing.T) {
	if u := CurrencyURL("coin-a"); u != "https://coinmarketcap.com/currencies/coin-a/" {
		t.Fatalf("url: %q", u)
	}
	for _, bad := range []string{"", "Coin-A", "-a", "a/b", "a?b", "javascript:x", "a b"} {
		if CurrencyURL(bad) != "" {
			t.Errorf("%q gave a URL", bad)
		}
	}
}
