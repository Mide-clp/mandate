package clients

// These tests decode the vendor replies recorded by meme/scripts/vendor-check
// (gitignored; vendor data stays on the operator's machine, D19 A3). The
// folder is named by the LONGTAIL_VENDOR_FIXTURES environment variable; the
// tests read the files at test time and skip when the variable is unset or
// the folder or file is absent, and they assert against values computed
// from the same file, so no vendor data is copied into this repository.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fixtureEnv names the folder of recorded vendor replies.
const fixtureEnv = "LONGTAIL_VENDOR_FIXTURES"

// fixtureDir is the recorded replies folder, or skips the test when
// LONGTAIL_VENDOR_FIXTURES is unset or names no folder.
func fixtureDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv(fixtureEnv)
	if dir == "" {
		t.Skipf("%s not set; recorded vendor replies stay on the operator's machine", fixtureEnv)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skipf("%s=%s is not a folder", fixtureEnv, dir)
	}
	return dir
}

// recorded returns a fixture's response and its request URL, or skips.
func recorded(t *testing.T, name string) (json.RawMessage, string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir(t), name+".json"))
	if err != nil {
		t.Skipf("recorded reply %s not present (gitignored, written by meme/scripts/vendor-check)", name)
	}
	var f struct {
		Response json.RawMessage `json:"response"`
		Request  struct {
			URL string `json:"url"`
		} `json:"request"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return f.Response, f.Request.URL
}

// serve answers every request with body.
func serve(t *testing.T, body []byte) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestRecordedJupiterReplies(t *testing.T) {
	resp, _ := recorded(t, "jupiter.tokens.v2.search")
	var rows []map[string]any
	json.Unmarshal(resp, &rows)
	if len(rows) == 0 {
		t.Fatal("empty fixture")
	}
	id := rows[0]["id"].(string)
	v := testVendors(t, nil, map[string]string{"jupiter": serve(t, resp)})
	toks, _, err := v.Jupiter.SearchTokens(context.Background(), []string{id})
	if err != nil || toks[id] == nil {
		t.Fatalf("decode: %v", err)
	}
	tok := toks[id]
	if tok.ObservedAt().IsZero() || tok.PriceBlockID == nil || tok.USDPrice == nil || tok.MCap == nil || tok.Liquidity == nil || tok.HolderCount == nil {
		t.Fatalf("market fields missing: %+v", tok)
	}
	for name, s := range map[string]*JupStats{"stats5m": tok.Stats5m, "stats1h": tok.Stats1h, "stats6h": tok.Stats6h, "stats24h": tok.Stats24h} {
		raw := rows[0][name].(map[string]any)
		want := raw["buyVolume"].(float64) + raw["sellVolume"].(float64)
		if s == nil || s.VolumeUSD() == nil || *s.VolumeUSD() != want || s.NumBuys == nil || s.NumSells == nil {
			t.Fatalf("%s: %+v", name, s)
		}
	}
	audit := rows[0]["audit"].(map[string]any)
	if *tok.Audit.DevShare() != audit["devBalancePercentage"].(float64)/100 {
		t.Fatalf("dev share")
	}

	presp, _ := recorded(t, "jupiter.price.v3")
	v = testVendors(t, nil, map[string]string{"jupiter": serve(t, presp)})
	var praw map[string]map[string]any
	json.Unmarshal(presp, &praw)
	p, err := v.Jupiter.Prices(context.Background(), []string{SOLMint})
	if err != nil || p[SOLMint].USDPrice != praw[SOLMint]["usdPrice"].(float64) || p[SOLMint].PriceChange24h != praw[SOLMint]["priceChange24h"].(float64) {
		t.Fatalf("price v3: %+v %v", p, err)
	}
}

func TestRecordedDexScreenerReplies(t *testing.T) {
	resp, _ := recorded(t, "dexscreener.tokens.v1")
	var rows []map[string]any
	json.Unmarshal(resp, &rows)
	base := rows[0]["baseToken"].(map[string]any)["address"].(string)
	v := testVendors(t, nil, map[string]string{"dexscreener": serve(t, resp)})
	got, _, err := v.DexScreener.TokensMarket(context.Background(), "solana", []string{base})
	if err != nil || len(got[base]) != len(rows) {
		t.Fatalf("decode: %v %d", err, len(got[base]))
	}
	p := got[base][0]
	liq := rows[0]["liquidity"].(map[string]any)
	if p.Liquidity == nil || *p.Liquidity.USD != liq["usd"].(float64) || *p.Liquidity.Quote != liq["quote"].(float64) || p.PriceNative == "" ||
		p.Volume["m5"] == nil || p.Volume["h24"] == nil || p.MarketCap == nil {
		t.Fatalf("pair %+v", p)
	}
	if p.HasProfile() != (rows[0]["info"] != nil) {
		t.Fatal("dex_profile")
	}
	if _, has := rows[0]["boosts"]; !has && p.BoostsActive() != 0 {
		t.Fatal("dex_boosts_active is 0 when absent")
	}
	if p.QuotedInSOL() && BestSOLPair(got[base]) == nil {
		t.Fatal("best SOL pair")
	}
	for _, name := range []string{"dexscreener.token-boosts.latest", "dexscreener.token-profiles.latest"} {
		resp, _ := recorded(t, name)
		var raw []map[string]any
		json.Unmarshal(resp, &raw)
		v := testVendors(t, nil, map[string]string{"dexscreener": serve(t, resp)})
		var list []DSProfile
		if strings.Contains(name, "boosts") {
			list, _, err = v.DexScreener.BoostsLatest(context.Background())
		} else {
			list, _, err = v.DexScreener.ProfilesLatest(context.Background())
		}
		if err != nil || len(list) != len(raw) || list[0].TokenAddress == "" || list[0].ChainID == "" {
			t.Fatalf("%s: %v %d", name, err, len(list))
		}
		if strings.Contains(name, "boosts") && list[0].TotalAmount != raw[0]["totalAmount"].(float64) {
			t.Fatalf("%s totalAmount", name)
		}
	}
}

func TestRecordedGeckoTerminalReplies(t *testing.T) {
	for _, name := range []string{"geckoterminal.new_pools", "geckoterminal.trending_pools", "geckoterminal.pools.multi"} {
		resp, _ := recorded(t, name)
		var raw struct {
			Data []struct {
				Attributes    map[string]any `json:"attributes"`
				Relationships map[string]struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"relationships"`
			} `json:"data"`
		}
		json.Unmarshal(resp, &raw)
		v := testVendors(t, nil, map[string]string{"geckoterminal": serve(t, resp)})
		var pools []GTPoolDetail
		var err error
		switch name {
		case "geckoterminal.new_pools":
			pools, _, err = v.Gecko.NewPools(context.Background(), "solana", 1)
		case "geckoterminal.trending_pools":
			pools, _, err = v.Gecko.TrendingPoolsPage(context.Background(), "solana", 1)
		default:
			pools, _, err = v.Gecko.PoolsMulti(context.Background(), "solana", []string{"P"})
		}
		if err != nil || len(pools) != len(raw.Data) || len(pools) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		for i, p := range pools {
			a := raw.Data[i].Attributes
			if p.Address != a["address"] || p.CreatedAt.IsZero() || p.DEX == "" || p.BaseMint == "" || strings.HasPrefix(p.BaseMint, "solana_") {
				t.Fatalf("%s pool %d %+v", name, i, p)
			}
			// Null in the reply is nil here, never zero.
			if (a["market_cap_usd"] == nil) != (p.MarketCapUSD == nil) || (a["reserve_in_usd"] == nil) != (p.ReserveUSD == nil) {
				t.Fatalf("%s pool %d nulls", name, i)
			}
			tx := a["transactions"].(map[string]any)["h1"].(map[string]any)
			if p.Txns["h1"].Buyers != int64(tx["buyers"].(float64)) || p.Txns["h1"].Sellers != int64(tx["sellers"].(float64)) {
				t.Fatalf("%s pool %d uniques", name, i)
			}
		}
	}
	resp, _ := recorded(t, "geckoterminal.pools.trades")
	var raw struct {
		Data []struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	json.Unmarshal(resp, &raw)
	v := testVendors(t, nil, map[string]string{"geckoterminal": serve(t, resp)})
	trades, _, err := v.Gecko.PoolTrades(context.Background(), "solana", "P")
	if err != nil || len(trades) != len(raw.Data) {
		t.Fatalf("trades: %v", err)
	}
	for i, tr := range trades {
		a := raw.Data[i].Attributes
		from, _ := strconv.ParseFloat(a["from_token_amount"].(string), 64)
		if tr.TxHash != a["tx_hash"] || tr.Wallet != a["tx_from_address"] || (tr.Kind != "buy" && tr.Kind != "sell") ||
			tr.FromAmount == nil || *tr.FromAmount != from || tr.BlockTimestamp.IsZero() {
			t.Fatalf("trade %d %+v", i, tr)
		}
	}
}

func TestRecordedSolanaTrackerReplies(t *testing.T) {
	resp, _ := recorded(t, "solanatracker.lighthouse")
	var raw []struct {
		Market string `json:"market"`
		Stats  map[string]struct {
			Volume struct {
				Total float64 `json:"total"`
			} `json:"volume"`
		} `json:"stats"`
	}
	json.Unmarshal(resp, &raw)
	v := testVendors(t, nil, map[string]string{"solanatracker": serve(t, resp)})
	ms, _, err := v.SolanaTracker.Lighthouse(context.Background())
	if err != nil || len(ms) != len(raw) {
		t.Fatalf("lighthouse: %v", err)
	}
	want, wantN := 0.0, 0
	for _, m := range raw {
		for _, k := range MemeMarkets {
			if m.Market == k {
				want += m.Stats["1h"].Volume.Total
				wantN++
			}
		}
	}
	if got, n := MarketVolume1h(ms, MemeMarkets); got != want || n != wantN {
		t.Fatalf("meme volume %v of %v, %d of %d", got, want, n, wantN)
	}

	sresp, _ := recorded(t, "solanatracker.stats")
	var sraw map[string]map[string]any
	json.Unmarshal(sresp, &sraw)
	v = testVendors(t, nil, map[string]string{"solanatracker": serve(t, sresp)})
	st, _, err := v.SolanaTracker.Stats(context.Background(), "T")
	if err != nil || len(st) != len(sraw) {
		t.Fatalf("stats: %v", err)
	}
	for _, w := range []string{"5m", "1h", "24h"} {
		if st[w].Buyers != int64(sraw[w]["buyers"].(float64)) || st[w].Sellers != int64(sraw[w]["sellers"].(float64)) {
			t.Fatalf("stats %s", w)
		}
	}

	hresp, _ := recorded(t, "solanatracker.holders.chart")
	v = testVendors(t, nil, map[string]string{"solanatracker": serve(t, hresp)})
	pts, _, err := v.SolanaTracker.HoldersChart(context.Background(), "T")
	if err != nil || len(pts) == 0 || pts[0].Time == 0 || pts[0].Holders == 0 {
		t.Fatalf("holders chart: %v", err)
	}

	mresp, _ := recorded(t, "solanatracker.tokens.multi")
	var mraw struct {
		Tokens map[string]json.RawMessage `json:"tokens"`
	}
	json.Unmarshal(mresp, &mraw)
	v = testVendors(t, nil, map[string]string{"solanatracker": serve(t, mresp)})
	toks, _, err := v.SolanaTracker.TokensMulti(context.Background(), []string{"T"})
	if err != nil || len(toks) != len(mraw.Tokens) {
		t.Fatalf("tokens multi: %v", err)
	}
	for mint, tok := range toks {
		if tok.Token.Mint != mint || len(tok.Pools) == 0 || tok.Pools[0].PoolID == "" || tok.Holders == 0 {
			t.Fatalf("tokens multi %s %+v", mint, tok)
		}
	}
}

func TestRecordedHeliusReplies(t *testing.T) {
	resp, _ := recorded(t, "helius.das.getTokenAccounts")
	var raw struct {
		Result struct {
			Cursor        string `json:"cursor"`
			TokenAccounts []struct {
				Owner  string `json:"owner"`
				Amount uint64 `json:"amount"`
			} `json:"token_accounts"`
		} `json:"result"`
	}
	json.Unmarshal(resp, &raw)
	v := testVendors(t, nil, map[string]string{"helius": serve(t, resp)})
	page, _, err := v.HeliusDAS.TokenAccounts(context.Background(), "M", "", 10)
	if err != nil || len(page.Accounts) != len(raw.Result.TokenAccounts) || page.Cursor != raw.Result.Cursor || page.LastIndexedSlot == 0 {
		t.Fatalf("token accounts: %v", err)
	}
	for i, a := range page.Accounts {
		if a.Owner != raw.Result.TokenAccounts[i].Owner || a.Amount != raw.Result.TokenAccounts[i].Amount {
			t.Fatalf("account %d", i)
		}
	}

	aresp, _ := recorded(t, "helius.das.getAsset")
	v = testVendors(t, nil, map[string]string{"helius": serve(t, aresp)})
	asset, _, err := v.HeliusDAS.Asset(context.Background(), "M")
	if err != nil || asset.Name == "" || asset.Symbol == "" || asset.JSONURI == "" || asset.TokenProgram == "" || asset.Supply == 0 {
		t.Fatalf("asset: %+v %v", asset, err)
	}

	mresp, _ := recorded(t, "helius.rpc.getMultipleAccounts")
	var mraw struct {
		Result struct {
			Context struct {
				Slot uint64 `json:"slot"`
			} `json:"context"`
			Value []struct {
				Data struct {
					Parsed struct {
						Info struct {
							Supply string `json:"supply"`
						} `json:"info"`
					} `json:"parsed"`
				} `json:"data"`
			} `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(mresp, &mraw)
	v = testVendors(t, nil, map[string]string{"helius": serve(t, mresp)})
	addrs := make([]string, len(mraw.Result.Value))
	for i := range addrs {
		addrs[i] = "A" + strconv.Itoa(i)
	}
	slot, mints, _, err := v.HeliusRPC.Mints(context.Background(), addrs)
	if err != nil || slot != mraw.Result.Context.Slot || len(mints) != len(addrs) {
		t.Fatalf("mints: %v", err)
	}
	if strconv.FormatUint(mints["A0"].Supply, 10) != mraw.Result.Value[0].Data.Parsed.Info.Supply {
		t.Fatal("supply")
	}

	hresp, _ := recorded(t, "helius.rpc.getTransactionsForAddress")
	v = testVendors(t, nil, map[string]string{"helius": serve(t, hresp)})
	hist, _, err := v.HeliusRPC.TransactionsForAddress(context.Background(), "A", HistoryOptions{Limit: 10})
	if err != nil || len(hist.Data) == 0 || hist.PaginationToken == "" {
		t.Fatalf("history: %v", err)
	}
}
