package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

type fixture struct {
	Provider string         `json:"provider"`
	Model    string         `json:"model"`
	CalledAt time.Time      `json:"called_at"`
	Usage    map[string]any `json:"usage"`
	Expect   struct {
		CostUSD        *string `json:"cost_usd"`
		RateTier       string  `json:"rate_tier"`
		UnpricedReason string  `json:"unpriced_reason"`
		Thoughts       *int64  `json:"thoughts"`
	} `json:"expect"`
}

func loadFixtures(t *testing.T) map[string]fixture {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "usage", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(files)
	out := map[string]fixture{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var fx fixture
		if err := json.Unmarshal(b, &fx); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[filepath.Base(f)] = fx
	}
	return out
}

func tableV1(t *testing.T) *Table {
	t.Helper()
	tb, ok := Get("2026-10-09.1")
	if !ok {
		t.Fatal("price table 2026-10-09.1 not embedded")
	}
	return tb
}

// TestPriceFixtures prices the acceptance fixtures to their 8-digit amounts.
func TestPriceFixtures(t *testing.T) {
	tb := tableV1(t)
	fixtures := loadFixtures(t)
	if len(fixtures) != 7 {
		t.Fatalf("want 7 fixtures, got %d", len(fixtures))
	}
	for name, fx := range fixtures {
		t.Run(name, func(t *testing.T) {
			row := PriceCall(fx.Provider, fx.Model, fx.Usage, fx.CalledAt, tb)
			if fx.Expect.CostUSD == nil {
				if row.CostUSD != nil {
					t.Fatalf("want unpriced, got %s", Money(*row.CostUSD))
				}
				if row.UnpricedReason == nil || *row.UnpricedReason != fx.Expect.UnpricedReason {
					t.Fatalf("want reason %q, got %v", fx.Expect.UnpricedReason, row.UnpricedReason)
				}
				if row.PriceTableVersion != nil {
					t.Fatalf("an unpriced row carries no version until Price unpriced rows runs")
				}
				return
			}
			if row.CostUSD == nil {
				t.Fatalf("want %s, got unpriced (%v)", *fx.Expect.CostUSD, row.UnpricedReason)
			}
			if got := Money(*row.CostUSD); got != *fx.Expect.CostUSD {
				t.Fatalf("want %s, got %s", *fx.Expect.CostUSD, got)
			}
			if row.RateTier == nil || *row.RateTier != fx.Expect.RateTier {
				t.Fatalf("want tier %q, got %v", fx.Expect.RateTier, row.RateTier)
			}
			if row.PriceTableVersion == nil || *row.PriceTableVersion != "2026-10-09.1" {
				t.Fatalf("want version on the row, got %v", row.PriceTableVersion)
			}
			if fx.Expect.Thoughts != nil && (row.Thoughts == nil || *row.Thoughts != *fx.Expect.Thoughts) {
				t.Fatalf("want thoughts %d, got %v", *fx.Expect.Thoughts, row.Thoughts)
			}
			if row.UnpricedReason != nil {
				t.Fatalf("priced row with a reason: %s", *row.UnpricedReason)
			}
		})
	}
}

// TestWorkedExample checks the skill's social turn bucket by bucket.
func TestWorkedExample(t *testing.T) {
	tb := tableV1(t)
	usage := map[string]any{"prompt_tokens": 52000.0, "prompt_cache_hit_tokens": 40000.0, "prompt_cache_miss_tokens": 12000.0, "completion_tokens": 2500.0}
	row := PriceCall("deepseek", "deepseek-v4-pro", usage, time.Date(2026, 10, 13, 7, 30, 0, 0, time.UTC), tb)
	want := map[string]string{"uncached": "0.01584000", "cache_read": "0.00176000", "output": "0.00990000", "total": "0.02750000"}
	got := map[string]string{"uncached": Money(*row.CostUncachedInput), "cache_read": Money(*row.CostCacheRead), "output": Money(*row.CostOutput), "total": Money(*row.CostUSD)}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: want %s, got %s", k, v, got[k])
		}
	}
	if *row.UncachedInput != 12000 || *row.CacheRead != 40000 || *row.Output != 2500 {
		t.Errorf("buckets: %d %d %d", *row.UncachedInput, *row.CacheRead, *row.Output)
	}
	if row.CacheWrite5m != nil || row.Thoughts != nil || row.WebSearches != nil {
		t.Errorf("buckets DeepSeek does not report must be nil")
	}
}

func TestDeepSeekTier(t *testing.T) {
	tb := &Table{Version: "t", DeepSeekHolidays: []string{"2026-10-14"}}
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 10, 13, 1, 0, 0, 0, time.UTC), "peak"},
		{time.Date(2026, 10, 13, 3, 59, 0, 0, time.UTC), "peak"},
		{time.Date(2026, 10, 13, 4, 0, 0, 0, time.UTC), "off_peak"},
		{time.Date(2026, 10, 13, 6, 0, 0, 0, time.UTC), "peak"},
		{time.Date(2026, 10, 13, 9, 59, 0, 0, time.UTC), "peak"},
		{time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC), "off_peak"},
		{time.Date(2026, 10, 13, 0, 30, 0, 0, time.UTC), "off_peak"},
		{time.Date(2026, 10, 17, 7, 30, 0, 0, time.UTC), "off_peak"},                     // Saturday
		{time.Date(2026, 10, 14, 7, 30, 0, 0, time.UTC), "off_peak"},                     // holiday
		{time.Date(2026, 10, 13, 20, 30, 0, 0, time.FixedZone("NZDT", 13*3600)), "peak"}, // 07:30 UTC
	}
	for _, c := range cases {
		if got := DeepSeekTier(c.at, tb); got != c.want {
			t.Errorf("%s: want %s, got %s", c.at, c.want, got)
		}
	}
}

func TestUnknownProviderAndGoogleCompat(t *testing.T) {
	tb := tableV1(t)
	row := PriceCall("mistral", "mistral-large", map[string]any{"prompt_tokens": 10.0}, time.Now(), tb)
	if row.CostUSD != nil || row.UnpricedReason == nil || *row.UnpricedReason != UnknownProvider {
		t.Fatalf("want unknown_provider, got %v", row.UnpricedReason)
	}
	compat := map[string]any{"prompt_tokens": 1023.0, "completion_tokens": 899.0,
		"prompt_tokens_details": map[string]any{"cached_tokens": 768.0}, "completion_tokens_details": map[string]any{"reasoning_tokens": 566.0}}
	row = PriceCall("google", "gemini-3.8-flash", compat, time.Now(), tb)
	if *row.UncachedInput != 255 || *row.CacheRead != 768 || *row.Output != 899 || *row.Thoughts != 566 {
		t.Fatalf("google compat buckets: %d %d %d %d", *row.UncachedInput, *row.CacheRead, *row.Output, *row.Thoughts)
	}
	// 255 * 0.75 + 768 * 0.075 + 899 * 3.75, per million
	want := decimal.RequireFromString("0.00362010")
	if !row.CostUSD.Equal(want) {
		t.Fatalf("want %s, got %s", Money(want), Money(*row.CostUSD))
	}
	// the same usage sent as DeepSeek would bucket differently: the provider decides, not the field names
	row = PriceCall("deepseek", "deepseek-v4-pro", compat, time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC), tb)
	if row.Thoughts != nil {
		t.Fatalf("DeepSeek rows carry no thoughts bucket")
	}
}

func TestAnthropicCacheWriteBuckets(t *testing.T) {
	tb := tableV1(t)
	usage := map[string]any{"input_tokens": 1000.0, "output_tokens": 100.0, "cache_creation_input_tokens": 3000.0,
		"cache_creation": map[string]any{"ephemeral_5m_input_tokens": 2000.0, "ephemeral_1h_input_tokens": 1000.0}, "cache_read_input_tokens": 0.0}
	row := PriceCall("anthropic", "claude-sonnet-5-5", usage, time.Now(), tb)
	if *row.CacheWrite5m != 2000 || *row.CacheWrite1h != 1000 {
		t.Fatalf("cache write split: %v %v", row.CacheWrite5m, row.CacheWrite1h)
	}
	// 1000*2.00 + 2000*2.50 + 1000*4.00 + 0*0.20 + 100*10 per million = 0.002 + 0.005 + 0.004 + 0.001
	if got := Money(*row.CostUSD); got != "0.01200000" {
		t.Fatalf("want 0.01200000, got %s", got)
	}
	if row.CostCacheWrite == nil || Money(*row.CostCacheWrite) != "0.00900000" {
		t.Fatalf("cache write cost: %v", row.CostCacheWrite)
	}
}

func TestRepriceStampsVersion(t *testing.T) {
	tb := tableV1(t)
	fx := loadFixtures(t)
	rows := []Row{
		PriceCall("anthropic", "claude-sonnet-9", fx["unknown_model.json"].Usage, time.Now(), tb),
		PriceCall("anthropic", "claude-sonnet-5-5", map[string]any{}, time.Now(), tb),
	}
	v2 := *tb
	v2.Version = "2026-10-09.2"
	v2.Models = append(append([]ModelPrice(nil), tb.Models...), ModelPrice{Model: "claude-sonnet-9", Provider: "anthropic",
		Tiers: map[string]Rates{"standard": tb.Find("anthropic", "claude-sonnet-5-5").Tiers["standard"]}})
	for i := range rows {
		Reprice(&rows[i], &v2)
	}
	if rows[0].CostUSD == nil || Money(*rows[0].CostUSD) != "0.03740000" || *rows[0].PriceTableVersion != "2026-10-09.2" {
		t.Fatalf("sonnet-9 should price at the new version: %v %v", rows[0].CostUSD, rows[0].PriceTableVersion)
	}
	if rows[1].CostUSD != nil || *rows[1].UnpricedReason != NoUsage || *rows[1].PriceTableVersion != "2026-10-09.2" {
		t.Fatalf("no_usage keeps its reason and gets the version: %v %v %v", rows[1].CostUSD, rows[1].UnpricedReason, rows[1].PriceTableVersion)
	}
}

func TestFormatUSD(t *testing.T) {
	cases := map[string]string{"0.02750000": "$0.028", "4.92000000": "$4.92", "0.0045": "$0.005", "0.057": "$0.057", "1": "$1.00", "0.61": "$0.610",
		"0": "$0.000", "0.0004": "<$0.001", "0.0005": "$0.001", "0.9996": "$1.00", "-0.05": "-$0.050"}
	for in, want := range cases {
		if got := FormatUSD(decimal.RequireFromString(in)); got != want {
			t.Errorf("%s: want %s, got %s", in, want, got)
		}
	}
}

func TestTableVersionsAndDeepSeekAlias(t *testing.T) {
	if Current() == nil || Current().Version != "2026-12-03.1" {
		t.Fatalf("current table: %v", Current())
	}
	if Current().Find("google", "gemini-3.1-flash-lite") == nil {
		t.Fatal("gemini-3.1-flash-lite (the fallback when flash is overloaded) must be priced")
	}
	if Current().Find("deepseek", "deepseek-flash") == nil {
		t.Fatal("the policy sends deepseek-flash; the table must price it")
	}
	if Current().Find("deepseek", "claude-sonnet-5-5") != nil {
		t.Fatal("a model row is matched on provider and model together")
	}
}

func TestEstimateUSD(t *testing.T) {
	for in, want := range map[string]string{
		"0": "$0.00", "-1": "$0.00", "0.00032": "$0.0003", "0.00049": "$0.0005", "0.0000041": "$0.000004",
		"0.0005": "$0.001", "0.002": "$0.002", "0.0042": "$0.004", "0.00996": "$0.01", "0.0123": "$0.01", "1.274": "$1.27",
	} {
		if got := EstimateUSD(decimal.RequireFromString(in)); got != want {
			t.Errorf("EstimateUSD(%s) = %s, want %s", in, got, want)
		}
		if strings.Contains(EstimateUSD(decimal.RequireFromString(in)), "under") {
			t.Errorf("%s: an estimate never says under", in)
		}
	}
}

// The 2026-11-08.1 table: Sonnet 5.5's cache read at 0.10, and Gemini 3.8
// Flash's announced 1 Jan 2027 rates scheduled, not in force before then.
func TestScheduledRatesStartOnTheirDate(t *testing.T) {
	tb, ok := Get("2026-11-08.1")
	if !ok {
		t.Fatal("price table 2026-11-08.1 not embedded")
	}
	if got := tb.Find("anthropic", "claude-sonnet-5-5").Tiers["standard"].CacheRead.String(); got != "0.1" {
		t.Fatalf("sonnet cache read %s", got)
	}
	before := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	after := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := tb.FindAt("google", "gemini-3.8-flash", before).Tiers["le_200k"].UncachedInput.String(); got != "0.75" {
		t.Fatalf("gemini before 2027: %s", got)
	}
	if got := tb.FindAt("google", "gemini-3.8-flash", after).Tiers["le_200k"].Output.String(); got != "7.5" {
		t.Fatalf("gemini from 2027: %s", got)
	}
	usage := map[string]any{"promptTokenCount": 1_000_000.0, "candidatesTokenCount": 0.0}
	if r := PriceCall("google", "gemini-3.8-flash", usage, after, tb); r.CostUSD == nil || r.CostUSD.String() != "1.5" {
		t.Fatalf("a 2027 call is priced at the 2027 rate: %v", r.CostUSD)
	}
}
