package tokenmeasures

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/testkit"
	"github.com/mide-clp/mandate/internal/testkit/synth"
)

// Synthetic answers in CoinGecko's shapes; made-up names that are not
// address-shaped. No test touches the network.

func ans(endpoint, body string) cg.Answer {
	return cg.Answer{Endpoint: endpoint, Body: []byte(body), Hash: "h-" + endpoint, FetchedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
}

const infoBody = `{"data":{"attributes":{"coingecko_coin_id":"example","mint_authority":"no","freeze_authority":"Some1","developer_holding_percentage":"2.5",
 "holders":{"count":1000,"distribution_percentage":{"top_10":"40.5","rest":"59.5"}}}}}`

func TestRegistryIsComplete(t *testing.T) {
	want := []string{Holders, HoldersChange7, HoldersChange30, Top10Share, CreatorShare, MintAuthority, FreezeAuthority,
		PoolMoney, VolumeVs30d, PriceVsSOL7, PriceVsSOL30, FDVToMarketCap, ChangeVsBTC30}
	if len(Registry) != len(want) {
		t.Fatalf("%d measures, want %d", len(Registry), len(want))
	}
	for i, m := range Registry {
		if m.ID != want[i] || m.Label == "" || m.Unit == "" || len(m.Endpoints) == 0 || m.Calls < 1 || m.How == "" {
			t.Fatalf("measure %d: %+v", i, m)
		}
	}
	// The now-only measures are the ones the daily collection must store.
	for _, id := range []string{Top10Share, CreatorShare, MintAuthority, FreezeAuthority, PoolMoney, FDVToMarketCap} {
		if m, _ := Find(id); m.History {
			t.Fatalf("%s should be now only", id)
		}
	}
}

func TestParseInfo(t *testing.T) {
	rs, coin, err := ParseInfo(ans(EPTokenInfo, infoBody))
	if err != nil || coin != "example" {
		t.Fatal(coin, err)
	}
	got := map[string]Reading{}
	for _, r := range rs {
		got[r.Measure] = r
	}
	if *got[Holders].Value != 1000 || math.Abs(*got[Top10Share].Value-0.405) > 1e-9 || math.Abs(*got[CreatorShare].Value-0.025) > 1e-9 {
		t.Fatalf("%+v", got)
	}
	if got[MintAuthority].Text != "none" || got[FreezeAuthority].Text != "live" {
		t.Fatalf("authorities %q %q", got[MintAuthority].Text, got[FreezeAuthority].Text)
	}
	if s := got[Top10Share].Sources[0]; s.Hash != "h-"+EPTokenInfo || s.Path != "data.attributes.holders.distribution_percentage.top_10" {
		t.Fatalf("source %+v", s)
	}
	if _, _, err := ParseInfo(ans(EPTokenInfo, `{"data":null}`)); err != cg.ErrNoData {
		t.Fatal(err)
	}
	// No holder figures: said, not guessed.
	rs, _, _ = ParseInfo(ans(EPTokenInfo, `{"data":{"attributes":{}}}`))
	for _, r := range rs {
		if r.Measure == Holders && r.Reason == "" {
			t.Fatal("holders without a figure")
		}
	}
}

const multiBody = `{"data":[
 {"attributes":{"address":"tokA","symbol":"AAA","name":"A","coingecko_coin_id":"a-coin","total_reserve_in_usd":"1234.5","fdv_usd":"200","market_cap_usd":"100","volume_usd":{"h24":"50"}},
  "relationships":{"top_pools":{"data":[{"id":"solana_poolA1"},{"id":"solana_poolA2"}]}}},
 {"attributes":{"address":"tokB","symbol":"BBB","name":"B","coingecko_coin_id":null,"total_reserve_in_usd":null,"fdv_usd":"10","market_cap_usd":null,"volume_usd":{}},
  "relationships":{"top_pools":{"data":[]}}}],
 "included":[{"id":"solana_poolA1","attributes":{"address":"poolA1","reserve_in_usd":"1000","volume_usd":{"h24":"300"}}}]}`

func TestParseTokensMulti(t *testing.T) {
	m, err := ParseTokensMulti(ans(EPTokensMulti, multiBody))
	if err != nil {
		t.Fatal(err)
	}
	a, b := m["tokA"], m["tokB"]
	if *a.PoolMoney.Value != 1234.5 || a.PoolMoney.Sources[0].Path != "data[0].attributes.total_reserve_in_usd" {
		t.Fatalf("%+v", a.PoolMoney)
	}
	if *a.FDVToMarketCap.Value != 2 || len(a.TopPools) != 2 || a.TopPools[0] != "poolA1" || a.CoinID != "a-coin" {
		t.Fatalf("%+v", a)
	}
	if a.TopPoolVolume24h == nil || *a.TopPoolVolume24h.Value != 300 {
		t.Fatal("top pool volume")
	}
	if b.PoolMoney.OK() || b.FDVToMarketCap.OK() || b.CoinID != "" {
		t.Fatalf("%+v", b)
	}
}

func TestParsePoolsMulti(t *testing.T) {
	ps, err := ParsePoolsMulti(ans(EPPoolsMulti, `{"data":[{"id":"solana_poolA1","attributes":{"address":"poolA1","name":"AAA / USDC","reserve_in_usd":"1000.5","volume_usd":{"h24":"7"}}},
		{"id":"solana_poolX","attributes":{"address":"poolX","reserve_in_usd":null}}]}`))
	if err != nil || len(ps) != 1 || *ps[0].Money.Value != 1000.5 || *ps[0].Volume24h.Value != 7 {
		t.Fatalf("%+v %v", ps, err)
	}
}

func holdersBody(start time.Time, days int, from, to float64) string {
	var pts []string
	for i := 0; i <= days; i++ {
		n := from + (to-from)*float64(i)/float64(days)
		pts = append(pts, fmt.Sprintf(`["%s",%.0f]`, start.AddDate(0, 0, i).Format("2006-01-02T15:04:05.000Z"), n))
	}
	return `{"data":{"attributes":{"token_holders_list":[` + strings.Join(pts, ",") + `]}}}`
}

func TestParseHoldersChange(t *testing.T) {
	start := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	r, err := ParseHoldersChange(ans(EPHoldersChart, holdersBody(start, 30, 1000, 1100)), 30)
	if err != nil || r.Measure != HoldersChange30 || math.Abs(*r.Value-10) > 1e-9 || len(r.Sources) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	// Ten days of points cannot stand for thirty.
	r, _ = ParseHoldersChange(ans(EPHoldersChart, holdersBody(start, 10, 1000, 1100)), 30)
	if r.OK() || !strings.Contains(r.Reason, "10 days") {
		t.Fatalf("%+v", r)
	}
}

// candles newest first, opening at today's midnight going back.
func candlesBody(today time.Time, n int, closeAt func(i int) float64, vol float64) string {
	var cs []string
	for i := 0; i < n; i++ {
		cs = append(cs, fmt.Sprintf("[%d,1,1,1,%g,%g]", today.AddDate(0, 0, -i).Unix(), closeAt(i), vol))
	}
	return `{"data":{"attributes":{"ohlcv_list":[` + strings.Join(cs, ",") + `]}}}`
}

func TestVolumeAgainstAverage(t *testing.T) {
	today := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	ca := ans(EPTokenOHLCV, candlesBody(today, 32, func(int) float64 { return 1 }, 100))
	c, err := ParseCandles(ca)
	if err != nil {
		t.Fatal(err)
	}
	v := 250.0
	vol := Reading{Measure: VolumeVs30d, Value: &v, Sources: []Source{{Hash: "h"}}}
	r := VolumeAgainstAverage(vol, c, ca, today.Add(10*time.Hour))
	if !r.OK() || *r.Value != 2.5 || len(r.Sources) != 2 {
		t.Fatalf("%+v", r)
	}
	short, _ := ParseCandles(ans(EPTokenOHLCV, candlesBody(today, 5, func(int) float64 { return 1 }, 100)))
	if VolumeAgainstAverage(vol, short, ca, today).OK() {
		t.Fatal("five days stood for thirty")
	}
}

func TestAgainst(t *testing.T) {
	today := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	// The token doubled over 7 days (2 now, 1 then); SOL rose 25%.
	tok, _ := ParseCandles(ans(EPTokenOHLCV, candlesBody(today, 32, func(i int) float64 {
		if i == 0 {
			return 2
		}
		return 1
	}, 1)))
	ts, ok := SeriesFromCandles(tok, ans(EPTokenOHLCV, ""))
	if !ok {
		t.Fatal("series")
	}
	var pts [][2]float64
	for i := 31; i >= 1; i-- {
		pts = append(pts, [2]float64{float64(today.AddDate(0, 0, -i).UnixMilli()), 100})
	}
	pts = append(pts, [2]float64{float64(today.Add(9 * time.Hour).UnixMilli()), 125})
	b, _ := json.Marshal(map[string]any{"prices": pts})
	sol, err := ParseMarketChart(ans(EPMarketChart, string(b)))
	if err != nil {
		t.Fatal(err)
	}
	r := Against(PriceVsSOL7, ts, sol, 7, today.Add(10*time.Hour), "SOL")
	if !r.OK() || math.Abs(*r.Value-60) > 1e-9 {
		t.Fatalf("%+v", r)
	}
	if Against(PriceVsSOL30, ts, sol, 40, today, "SOL").OK() {
		t.Fatal("a day with no price was read")
	}
}

// All, answered from recorded answers (replay, no key): every measure is
// read or says why, and each reading names its stored answer.
func TestAllOnRecordedAnswers(t *testing.T) {
	today := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	put := func(path string, q url.Values, body string) {
		if err := os.WriteFile(filepath.Join(dir, synth.FixtureName(path, q)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := "/api/v3/onchain/networks/solana/tokens/tokA"
	put(base+"/info", nil, infoBody)
	for _, d := range []int{7, 30} {
		put(base+"/holders_chart", url.Values{"days": {fmt.Sprint(d)}}, holdersBody(today.AddDate(0, 0, -d), d, 1000, 1050))
	}
	put(base, url.Values{"include": {"top_pools"}}, `{"data":{"attributes":{"address":"tokA","total_reserve_in_usd":"5","fdv_usd":"3","market_cap_usd":"1"},
		"relationships":{"top_pools":{"data":[{"id":"solana_poolA1"}]}}},
		"included":[{"id":"solana_poolA1","attributes":{"volume_usd":{"h24":"100"}},"relationships":{"base_token":{"data":{"id":"solana_otherTok"}}}}]}`)
	put(base+"/ohlcv/day", url.Values{"aggregate": {"1"}, "limit": {"32"}},
		candlesBody(today, 32, func(int) float64 { return 1 }, 100))
	var pts [][2]float64
	for i := 31; i >= 0; i-- {
		pts = append(pts, [2]float64{float64(today.AddDate(0, 0, -i).UnixMilli()), 10})
	}
	chart, _ := json.Marshal(map[string]any{"prices": pts})
	for _, id := range []string{SOLCoin, BTCCoin, "example"} {
		put("/api/v3/coins/"+id+"/market_chart", url.Values{"vs_currency": {"usd"}, "days": {"31"}, "interval": {"daily"}}, string(chart))
	}
	s := &sink{}
	rd := &Reader{CG: testkit.CG(dir, s), Now: func() time.Time { return today.Add(10 * time.Hour) }}
	rs := rd.All(context.Background(), "solana", "tokA", nil, nil)
	if len(rs) != len(Registry) {
		t.Fatalf("%d readings", len(rs))
	}
	for _, r := range rs {
		if !r.OK() {
			t.Fatalf("%s: %s", r.Measure, r.Reason)
		}
		if len(r.Sources) == 0 || r.Sources[0].Hash == "" {
			t.Fatalf("%s names no answer", r.Measure)
		}
	}
	if len(s.got) < 8 {
		t.Fatalf("%d answers stored", len(s.got))
	}
}

type sink struct{ got []cg.Answer }

func (s *sink) SaveAnswer(_ context.Context, a cg.Answer) error { s.got = append(s.got, a); return nil }
