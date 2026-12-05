package prices

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fake serves every upstream from one httptest server, routed by path.
type fake struct {
	fmpCalls     atomic.Int64
	yahooCalls   atomic.Int64
	cgCalls      atomic.Int64
	tokenCalls   atomic.Int64
	onchainCalls atomic.Int64
	dexCalls     atomic.Int64
	tokenAsked   []string
	onchainAsked []string
}

// serveRecorded answers with a CoinGecko body recorded live on 11 Oct 2026
// (testdata/cg_*.json, keys never recorded); a platform or network with no
// recording answers like CoinGecko does for nothing listed: {} .
func serveRecorded(w http.ResponseWriter, name string) {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		w.Write([]byte(`{}`))
		return
	}
	w.Write(b)
}

func (f *fake) handler(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case p == "/cg/api/v3/simple/price":
		f.cgCalls.Add(1)
		ids := strings.Split(r.URL.Query().Get("ids"), ",")
		var parts []string
		for _, id := range ids {
			switch id {
			case "solana":
				parts = append(parts, `"solana":{"usd":110.17}`)
			case "arbitrum":
				parts = append(parts, `"arbitrum":{"usd":0.17877}`)
			case "ghost":
				parts = append(parts, `"ghost":{}`)
			}
		}
		w.Write([]byte("{" + strings.Join(parts, ",") + "}"))
	case strings.HasPrefix(p, "/cg/api/v3/simple/token_price/"):
		f.tokenCalls.Add(1)
		f.tokenAsked = append(f.tokenAsked, r.URL.Query().Get("contract_addresses"))
		serveRecorded(w, "cg_token_price_"+strings.TrimPrefix(p, "/cg/api/v3/simple/token_price/")+".json")
	case strings.HasPrefix(p, "/cg/api/v3/onchain/simple/networks/"):
		f.onchainCalls.Add(1)
		rest := strings.TrimPrefix(p, "/cg/api/v3/onchain/simple/networks/")
		network, addrs, _ := strings.Cut(rest, "/token_price/")
		f.onchainAsked = append(f.onchainAsked, addrs)
		serveRecorded(w, "cg_onchain_"+network+".json")
	case strings.HasPrefix(p, "/dex/latest/dex/tokens/"):
		f.dexCalls.Add(1)
		if strings.HasSuffix(p, "/deadmint") || strings.Contains(p, "/DeadMint") {
			w.Write([]byte(`{"pairs":null}`))
			return
		}
		w.Write([]byte(`{"pairs":[
			{"url":"shallow","priceUsd":"0.0010","baseToken":{"symbol":"PUMP"},"liquidity":{"usd":1000}},
			{"url":"deep","priceUsd":"0.0042","baseToken":{"symbol":"PUMP"},"liquidity":{"usd":250000}},
			{"url":"none","priceUsd":"0.0099","baseToken":{"symbol":"PUMP"}}]}`))
	case p == "/fmp/stable/quote":
		f.fmpCalls.Add(1)
		if r.URL.Query().Get("apikey") != "k" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Query().Get("symbol") {
		case "NVDA":
			w.Write([]byte(`[{"symbol":"NVDA","price":217.75}]`))
		default:
			w.Write([]byte(`[]`))
		}
	case strings.HasPrefix(p, "/yahoo/v8/finance/chart/"):
		f.yahooCalls.Add(1)
		sym := strings.TrimPrefix(p, "/yahoo/v8/finance/chart/")
		price := map[string]string{"NVDA": "219.22", "PLTR": "180.5", "USDNGN=X": "1500"}[sym]
		if price == "" {
			w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found"}}}`))
			return
		}
		w.Write([]byte(`{"chart":{"result":[{"meta":{"regularMarketPrice":` + price + `}}]}}`))
	case p == "/frank/currencies":
		w.Write([]byte(`{"EUR":"Euro","GBP":"British Pound"}`))
	case p == "/frank/latest":
		if r.URL.Query().Get("base") != "USD" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"base":"USD","rates":{"EUR":0.8,"GBP":0.75}}`))
	case p == "/er/v6/latest/USD":
		w.Write([]byte(`{"result":"success","rates":{"KES":129.0,"NGN":1490}}`))
	default:
		w.WriteHeader(404)
	}
}

func newFake(t *testing.T) (*fake, *Sources) {
	t.Helper()
	f := &fake{}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	return f, &Sources{
		HTTP:          srv.Client(),
		CoinGeckoBase: srv.URL + "/cg",
		DexBase:       srv.URL + "/dex",
		FMPBase:       srv.URL + "/fmp",
		FMPKey:        "k",
		YahooBase:     srv.URL + "/yahoo",
		FrankBase:     srv.URL + "/frank",
		ERAPIBase:     srv.URL + "/er",
	}
}

var (
	inSession  = time.Date(2026, 8, 6, 15, 0, 0, 0, time.UTC)  // Thursday
	afterClose = time.Date(2026, 8, 6, 21, 0, 0, 0, time.UTC)  // Thursday evening
	weekend    = time.Date(2026, 8, 8, 15, 0, 0, 0, time.UTC)  // Saturday
	openEdge   = time.Date(2026, 8, 6, 13, 30, 0, 0, time.UTC) // first minute
	closeEdge  = time.Date(2026, 8, 6, 20, 0, 0, 0, time.UTC)  // last minute
	preOpen    = time.Date(2026, 8, 6, 13, 29, 0, 0, time.UTC)
)

func TestUSMarketOpen(t *testing.T) {
	for _, c := range []struct {
		at   time.Time
		want bool
	}{{inSession, true}, {afterClose, false}, {weekend, false}, {openEdge, true}, {closeEdge, true}, {preOpen, false}} {
		if got := USMarketOpen(c.at); got != c.want {
			t.Errorf("USMarketOpen(%s) = %v, want %v", c.at, got, c.want)
		}
	}
}

func TestCoinGeckoBatch(t *testing.T) {
	f, s := newFake(t)
	got, err := s.CoinGecko(context.Background(), []string{"solana", "arbitrum", "solana", "ghost"})
	if err != nil {
		t.Fatal(err)
	}
	if got["solana"] != 110.17 || got["arbitrum"] != 0.17877 {
		t.Fatalf("prices: %v", got)
	}
	if _, ok := got["ghost"]; ok {
		t.Fatal("an id without usd must be absent")
	}
	if f.cgCalls.Load() != 1 {
		t.Fatalf("want one batched call, got %d", f.cgCalls.Load())
	}
}

func TestDexDeepestPair(t *testing.T) {
	_, s := newFake(t)
	q, err := s.DexDeepest(context.Background(), "pumpmint")
	if err != nil {
		t.Fatal(err)
	}
	if q.Price != 0.0042 || q.Liquidity != 250000 || q.PairURL != "deep" {
		t.Fatalf("deepest pair: %+v", q)
	}
	if _, err := s.DexDeepest(context.Background(), "deadmint"); err == nil {
		t.Fatal("a token with no pairs must error")
	}
}

func TestStocksNeverCallFMPOutOfSession(t *testing.T) {
	for _, at := range []time.Time{afterClose, weekend, preOpen} {
		f, s := newFake(t)
		got, src := s.Stocks(context.Background(), []string{"NVDA", "PLTR"}, at)
		if f.fmpCalls.Load() != 0 {
			t.Fatalf("%s: FMP called %d times out of session", at, f.fmpCalls.Load())
		}
		if got["NVDA"] != 219.22 || src["NVDA"] != "yahoo" || got["PLTR"] != 180.5 {
			t.Fatalf("%s: %v %v", at, got, src)
		}
	}
}

func TestStocksFMPFirstInSessionYahooBackfills(t *testing.T) {
	f, s := newFake(t)
	got, src := s.Stocks(context.Background(), []string{"NVDA", "PLTR", "NOPE"}, inSession)
	if got["NVDA"] != 217.75 || src["NVDA"] != "fmp" {
		t.Fatalf("NVDA should come from FMP in session: %v %v", got, src)
	}
	if got["PLTR"] != 180.5 || src["PLTR"] != "yahoo" {
		t.Fatalf("PLTR should be backfilled by Yahoo: %v %v", got, src)
	}
	if _, ok := got["NOPE"]; ok {
		t.Fatal("unknown ticker must be absent")
	}
	if f.fmpCalls.Load() != 3 || f.yahooCalls.Load() != 2 {
		t.Fatalf("calls fmp=%d yahoo=%d", f.fmpCalls.Load(), f.yahooCalls.Load())
	}
}

func TestStocksWithoutKeyUseYahooOnly(t *testing.T) {
	f, s := newFake(t)
	s.FMPKey = ""
	got, src := s.Stocks(context.Background(), []string{"NVDA"}, inSession)
	if f.fmpCalls.Load() != 0 || src["NVDA"] != "yahoo" || got["NVDA"] != 219.22 {
		t.Fatalf("no key: fmp=%d %v %v", f.fmpCalls.Load(), got, src)
	}
}

func TestFMPDailyCap(t *testing.T) {
	f, s := newFake(t)
	s.FMPDailyCap = 2
	s.FMP(context.Background(), []string{"NVDA", "NVDA", "NVDA", "NVDA"}, inSession)
	if f.fmpCalls.Load() != 2 {
		t.Fatalf("cap 2, got %d calls", f.fmpCalls.Load())
	}
	s.FMP(context.Background(), []string{"NVDA"}, inSession.Add(24*time.Hour))
	if f.fmpCalls.Load() != 3 {
		t.Fatalf("the cap resets at the UTC day, got %d calls", f.fmpCalls.Load())
	}
}

func TestFXChain(t *testing.T) {
	_, s := newFake(t)
	got, src := s.FX(context.Background(), []string{"EUR", "NGN", "KES", "USD", "XXX"})
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-12 }
	if !near(got["EUR"], 1/0.8) || src["EUR"] != "frankfurter" {
		t.Fatalf("EUR via Frankfurter: %v %v", got, src)
	}
	if !near(got["NGN"], 1.0/1500) || src["NGN"] != "yahoo" {
		t.Fatalf("NGN via Yahoo USDNGN=X: %v %v", got, src)
	}
	if !near(got["KES"], 1.0/129) || src["KES"] != "er-api" {
		t.Fatalf("KES via open.er-api.com: %v %v", got, src)
	}
	if got["USD"] != 1 {
		t.Fatal("USD is 1")
	}
	if _, ok := got["XXX"]; ok {
		t.Fatal("an unquoted code must be absent, not zero")
	}
}

func TestQuoteRoutesEveryFamily(t *testing.T) {
	_, s := newFake(t)
	targets := []Target{
		{SubjectID: "sol", Kind: "coin", Identifier: "solana"},
		{SubjectID: "pump", Kind: "token", Chain: "solana", Identifier: "pumpmint"},
		{SubjectID: "nvda", Kind: "stock", Identifier: "nvda"},
		{SubjectID: "eur", Kind: "fx", Identifier: "EUR"},
		{SubjectID: "usd", Kind: "cash", Identifier: "USD"},
		{SubjectID: "odd", Kind: "selftest", Identifier: "x"},
	}
	marks, notes := Quote(context.Background(), s, targets, afterClose)
	by := map[string]Mark{}
	for _, m := range marks {
		by[m.SubjectID] = m
	}
	if by["sol"].Price != 110.17 || by["pump"].Price != 0.0042 || by["nvda"].Price != 219.22 || by["usd"].Price != 1 {
		t.Fatalf("marks: %+v", by)
	}
	if by["pump"].Liquidity == nil || *by["pump"].Liquidity != 250000 {
		t.Fatal("dex marks carry liquidity for the liquidity_change alert")
	}
	if by["eur"].Source != "frankfurter" || by["nvda"].Source != "yahoo" {
		t.Fatalf("sources: %+v", by)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "selftest") {
		t.Fatalf("notes: %v", notes)
	}
}

func TestStatusCooldown(t *testing.T) {
	r := &Refresher{}
	now := time.Now()
	if st := r.StatusAt(now); !st.CanRefresh || st.LastRefresh != nil {
		t.Fatalf("fresh: %+v", st)
	}
	r.last = now.Add(-2 * time.Minute)
	st := r.StatusAt(now)
	if st.CanRefresh || st.SecondsUntilNext != 180 {
		t.Fatalf("2 minutes after: %+v", st)
	}
	r.last = now.Add(-6 * time.Minute)
	if st := r.StatusAt(now); !st.CanRefresh || st.SecondsUntilNext != 0 {
		t.Fatalf("6 minutes after: %+v", st)
	}
}

func TestRedactDropsTheKey(t *testing.T) {
	if got := redact("https://x/stable/quote?symbol=A&apikey=secret"); strings.Contains(got, "secret") {
		t.Fatal(got)
	}
}

func TestPickCoinPrefersExactSymbolThenRank(t *testing.T) {
	coins := []CoinCandidate{
		{ID: "solstice", Symbol: "SLX", Rank: 3},
		{ID: "pump", Symbol: "PUMP", Rank: 5168},
		{ID: "pump-fun", Symbol: "PUMP", Rank: 70},
		{ID: "unranked-pump", Symbol: "pump"},
	}
	got, ok := PickCoin("pump", coins)
	if !ok || got.ID != "pump-fun" {
		t.Fatalf("got %+v", got)
	}
	got, ok = PickCoin("XYZ", coins)
	if !ok || got.ID != "solstice" {
		t.Fatalf("no exact match falls back to best rank overall: %+v", got)
	}
	if _, ok := PickCoin("A", nil); ok {
		t.Fatal("empty search resolves nothing")
	}
}

// The recorded CoinGecko answers (testdata/cg_*.json): JUP is listed and
// priced by /simple/token_price; two new pump.fun tokens are not listed but
// have on-chain pool prices; a made-up mint is priced by neither and falls
// to DexScreener's deepest pair.
const (
	jupMint   = "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"
	ghostMint = "GhostMint1111111111111111111111111111111111"
	rhToken   = "0x500CeE0c4184faF3B3d0Cf8c0380B57B2dE44607"
	baseUSDC  = "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"
)

func recorded(t *testing.T) (time.Time, []string) {
	t.Helper()
	var meta struct {
		RecordedAt    int64    `json:"recorded_at"`
		FreshUnlisted []string `json:"fresh_unlisted"`
	}
	b, err := os.ReadFile(filepath.Join("testdata", "cg_recorded.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &meta); err != nil || len(meta.FreshUnlisted) != 2 {
		t.Fatalf("recorded meta: %v %+v", err, meta)
	}
	return time.Unix(meta.RecordedAt, 0).UTC(), meta.FreshUnlisted
}

func TestTokenPricesCoinGeckoFirstThenOnchainThenDexScreener(t *testing.T) {
	t.Skip("needs recorded live CoinGecko answers, left out of this repository")
	f, s := newFake(t)
	at, fresh := recorded(t)
	targets := []Target{
		{SubjectID: "jup", Kind: "token", Chain: "solana", Identifier: jupMint},
		{SubjectID: "new1", Kind: "memecoin", Chain: "solana", Identifier: fresh[0]},
		{SubjectID: "new2", Kind: "token", Chain: "Solana", Identifier: fresh[1]},
		{SubjectID: "ghost", Kind: "token", Chain: "solana", Identifier: ghostMint},
		{SubjectID: "rh", Kind: "token", Chain: "robinhood", Identifier: rhToken},
		{SubjectID: "usdc", Kind: "token", Chain: "base", Identifier: baseUSDC},
		{SubjectID: "nochain", Kind: "token", Chain: "fantom", Identifier: "0xabc"},
	}
	marks, notes := Quote(context.Background(), s, targets, at.Add(time.Minute))
	by := map[string]Mark{}
	for _, m := range marks {
		by[m.SubjectID] = m
	}
	want := map[string]string{"jup": "coingecko", "new1": "coingecko_onchain", "new2": "coingecko_onchain", "ghost": "dexscreener",
		"rh": "coingecko_onchain", "usdc": "coingecko", "nochain": "dexscreener"}
	for id, src := range want {
		if by[id].Source != src || by[id].Price <= 0 {
			t.Errorf("%s: got %+v, want source %s", id, by[id], src)
		}
	}
	if math.Abs(by["jup"].Price-0.374792) > 1e-9 || math.Abs(by["usdc"].Price-0.999649) > 1e-9 {
		t.Fatalf("recorded prices: jup %v usdc %v", by["jup"].Price, by["usdc"].Price)
	}
	if by["ghost"].Price != 0.0042 {
		t.Fatalf("the fallback is the deepest pair: %+v", by["ghost"])
	}
	// every token still carries DexScreener's deepest-pair liquidity, whatever priced it
	for id, m := range by {
		if m.Liquidity == nil || *m.Liquidity != 250000 {
			t.Errorf("%s: liquidity %v", id, m.Liquidity)
		}
	}
	// one token_price call per platform, one on-chain call per platform with misses, only for the misses
	if f.tokenCalls.Load() != 3 || f.onchainCalls.Load() != 2 {
		t.Fatalf("calls: token %d onchain %d", f.tokenCalls.Load(), f.onchainCalls.Load())
	}
	for _, a := range f.onchainAsked {
		if strings.Contains(a, jupMint) {
			t.Fatalf("a token CoinGecko priced was asked on chain again: %s", a)
		}
	}
	if f.dexCalls.Load() != int64(len(targets)) {
		t.Fatalf("dexscreener calls %d", f.dexCalls.Load())
	}
	if len(notes) != 0 {
		t.Fatalf("notes: %v", notes)
	}
}

func TestTokenPricesSkipAStaleCoinGeckoPrice(t *testing.T) {
	t.Skip("needs recorded live CoinGecko answers, left out of this repository")
	f, s := newFake(t)
	at, _ := recorded(t)
	targets := []Target{{SubjectID: "jup", Kind: "token", Chain: "solana", Identifier: jupMint}}
	got, notes := TokenPrices(context.Background(), s, targets, at.Add(MaxTokenAge+time.Hour))
	if _, ok := got["jup"]; ok {
		t.Fatalf("a price older than %s was kept: %+v", MaxTokenAge, got)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "older than") {
		t.Fatalf("notes: %v", notes)
	}
	if f.onchainCalls.Load() != 1 || !strings.Contains(f.onchainAsked[0], jupMint) {
		t.Fatalf("the stale token goes to the on-chain price next: %v", f.onchainAsked)
	}
}

func TestTokenPricesBatchByPlatformLimit(t *testing.T) {
	f, s := newFake(t)
	var targets []Target
	for i := 0; i < TokenPriceBatch+5; i++ {
		targets = append(targets, Target{SubjectID: "t" + strconv.Itoa(i), Kind: "token", Chain: "solana", Identifier: "Mint" + strconv.Itoa(i)})
	}
	TokenPrices(context.Background(), s, targets, time.Now())
	if f.tokenCalls.Load() != 2 {
		t.Fatalf("token_price calls %d, want 2 batches", f.tokenCalls.Load())
	}
	if n := len(strings.Split(f.tokenAsked[0], ",")); n != TokenPriceBatch {
		t.Fatalf("first batch %d addresses", n)
	}
	// 55 misses on chain in batches of 30
	if f.onchainCalls.Load() != 2 || len(strings.Split(f.onchainAsked[0], ",")) != OnchainBatch {
		t.Fatalf("onchain calls %d %v", f.onchainCalls.Load(), len(f.onchainAsked))
	}
}

func TestCoinGeckoCallsShareOneLimiterAndTheKeyStaysInTheHeader(t *testing.T) {
	var waited []string
	var headerKey, queryKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headerKey = r.Header.Get("x-cg-demo-api-key")
		queryKey = r.URL.RawQuery
		if strings.Contains(r.URL.Path, "onchain") {
			w.WriteHeader(429)
			return
		}
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	s := &Sources{HTTP: srv.Client(), CoinGeckoBase: srv.URL, CoinGeckoKey: "placeholder-cg-key",
		Wait: func(ctx context.Context, host string) error { waited = append(waited, host); return nil }}
	tc := TokenChains["solana"]
	s.CoinGeckoTokens(context.Background(), tc, []string{"A"}, time.Now())
	_, err := s.CoinGeckoOnchain(context.Background(), tc, []string{"A"})
	if len(waited) != 2 {
		t.Fatalf("every call takes a turn from the shared limiter: %v", waited)
	}
	if headerKey != "placeholder-cg-key" || strings.Contains(queryKey, "placeholder-cg-key") {
		t.Fatal("the Demo key goes in the header only")
	}
	ok, errText, errAt := s.CoinGeckoStatus()
	if ok.IsZero() || errAt.IsZero() || !strings.Contains(errText, "http 429") || strings.Contains(errText, "placeholder-cg-key") {
		t.Fatalf("status: ok %v err %q at %v", ok, errText, errAt)
	}
	if err == nil {
		t.Fatal("a 429 is an error")
	}
}

// The shared FMP day: a refusing quota stops FMP calls before the local cap.
func TestFMPSharedQuota(t *testing.T) {
	f, s := newFake(t)
	asked := 0
	s.Quota = func(context.Context) bool { asked++; return asked <= 1 }
	s.FMP(context.Background(), []string{"NVDA", "NVDA", "NVDA"}, inSession)
	if f.fmpCalls.Load() != 1 || asked != 2 {
		t.Fatalf("quota allowed one: %d calls, asked %d", f.fmpCalls.Load(), asked)
	}
}
