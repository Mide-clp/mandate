package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// GET /api/subjects/{id}/cmc and /api/cmc/regime read back what the core
// stored, with placeholder coins: the profile with links one per kind and
// contracts by chain, the claims note, the newest quote, and the regime.
func TestCMCEndpoints(t *testing.T) {
	pool := testPool(t)
	server, srv := watchServer(t, pool, 1)
	ctx := context.Background()
	must := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var sid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', 'coin-a-api', '[Coin A] ' || gen_random_uuid(), 'watchlist') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from subject_tokens where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from cmc_asset_info where cmc_id = 9201`)
		_, _ = pool.Exec(ctx, `delete from cmc_quote_daily where cmc_id = 9201`)
		_, _ = pool.Exec(ctx, `delete from cmc_regime_daily where day = '2099-01-01'`)
	})
	must(`insert into subject_tokens (subject_id, source, coingecko_id, cmc_id, cmc_slug, cmc_source) values ($1, 'coingecko', 'coin-a', 9201, 'coin-a', 'map')`, sid)
	must(`insert into cmc_asset_info (cmc_id, slug, name, symbol, tags, urls, contracts, notice) values (9201, 'coin-a', '[Coin A]', 'CNA',
		'[{"slug":"defi","name":"DeFi","group":"CATEGORY"}]', '{"website":["https://coin-a.example.com/","https://coin-a.example.org/"],"source_code":["https://github.com/coin-a-example/protocol"]}',
		'[{"chain":"solana","address":"FakeMint1111"},{"chain":"ethereum","address":"0x1111111111111111111111111111111111111111"}]', '[notice]')`)
	must(`insert into cmc_quote_daily (cmc_id, day, price, market_cap_dominance) values (9201, current_date - 2, 1, 0.01), (9201, current_date - 1, 2, 0.02)`)
	must(`insert into cmc_regime_daily (day, fear_greed, fear_greed_label, btc_dominance) values ('2099-01-01', 38, 'Fear', 58.2)`)

	get := func(path string, out any) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+watchToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil && resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode
	}
	var v struct {
		CMCID   int    `json:"cmc_id"`
		URL     string `json:"url"`
		Source  string `json:"source"`
		Profile struct {
			Links     []struct{ Kind, URL string }   `json:"links"`
			Contracts []struct{ Chain string }       `json:"contracts"`
			Tags      []struct{ Name, Group string } `json:"tags"`
			Claims    string                         `json:"claims"`
			Notice    string                         `json:"notice"`
		} `json:"profile"`
		Quote struct {
			Day   string  `json:"day"`
			Price float64 `json:"price"`
		} `json:"quote"`
		HistoryDays int `json:"history_days"`
		Regime      struct {
			FearGreed int `json:"fear_greed"`
		} `json:"regime"`
	}
	if code := get("/api/subjects/"+sid+"/cmc", &v); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if v.CMCID != 9201 || v.URL != "https://coinmarketcap.com/currencies/coin-a/" || v.Source != "coinmarketcap.com/currencies/coin-a" {
		t.Fatalf("match: %+v", v)
	}
	if len(v.Profile.Links) != 2 || v.Profile.Links[0].URL != "https://coin-a.example.com/" || len(v.Profile.Contracts) != 2 ||
		v.Profile.Contracts[0].Chain != "ethereum" || v.Profile.Tags[0].Group != "CATEGORY" || v.Profile.Claims == "" || v.Profile.Notice != "[notice]" {
		t.Fatalf("profile: %+v", v.Profile)
	}
	if v.Quote.Day != time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02") && v.Quote.Day != time.Now().AddDate(0, 0, -1).Format("2006-01-02") || v.Quote.Price != 2 || v.HistoryDays != 2 || v.Regime.FearGreed != 38 {
		t.Fatalf("quote and regime: %+v", v)
	}
	if code := get("/api/subjects/00000000-0000-0000-0000-000000000000/cmc", nil); code != http.StatusNotFound {
		t.Fatalf("missing: %d", code)
	}
	// the asset page's chart falls back to this history
	days, src, err := server.cmcHistory(ctx, sid)
	if err != nil || len(days) != 2 || days[1].V != 2 || src != "CoinMarketCap daily history (coinmarketcap.com/currencies/coin-a)" {
		t.Fatalf("history: %v %q %v", days, src, err)
	}
	var reg struct {
		Latest struct {
			Day string `json:"day"`
		} `json:"latest"`
		Days []any `json:"days"`
	}
	if code := get("/api/cmc/regime", &reg); code != http.StatusOK || reg.Latest.Day != "2099-01-01" || len(reg.Days) == 0 {
		t.Fatalf("regime: %d %+v", code, reg)
	}
}
