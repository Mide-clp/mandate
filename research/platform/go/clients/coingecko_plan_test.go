package clients

import "testing"

func TestCoinGeckoPlanPicksHostAndHeader(t *testing.T) {
	const key = "made-up-cg-key"
	t.Setenv("MANDATE_RESEARCH_COINGECKO_PLAN", "")
	if CoinGeckoRoot(key) != "https://pro-api.coingecko.com" || CoinGeckoHeaders(key)["x-cg-pro-api-key"] != key {
		t.Fatal("the default plan is pro: pro-api.coingecko.com with x-cg-pro-api-key")
	}
	if CoinGeckoRoot("") != "https://api.coingecko.com" || CoinGeckoHeaders("") != nil {
		t.Fatal("without a key every call is keyless on the public host")
	}
	t.Setenv("MANDATE_RESEARCH_COINGECKO_PLAN", "demo")
	if CoinGeckoRoot(key) != "https://api.coingecko.com" || CoinGeckoHeaders(key)["x-cg-demo-api-key"] != key {
		t.Fatal("demo: api.coingecko.com with x-cg-demo-api-key")
	}
	if _, ok := sharedRates["pro-api.coingecko.com"]; !ok {
		t.Fatal("the pro host has a shared limiter")
	}
}
