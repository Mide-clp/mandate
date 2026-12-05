package clients

import (
	"os"
	"strings"
)

// CoinGecko plans. MANDATE_RESEARCH_COINGECKO_PLAN is pro (the default) or
// demo. A Pro key goes to pro-api.coingecko.com in x-cg-pro-api-key; a Demo
// key to api.coingecko.com in x-cg-demo-api-key. Without a key every call
// goes to the public api.coingecko.com with no key header.
const (
	CoinGeckoProRoot  = "https://pro-api.coingecko.com"
	CoinGeckoDemoRoot = "https://api.coingecko.com"
)

// CoinGeckoPro reports whether the configured plan is Pro.
func CoinGeckoPro() bool {
	return strings.ToLower(strings.TrimSpace(os.Getenv("MANDATE_RESEARCH_COINGECKO_PLAN"))) != "demo"
}

// CoinGeckoRoot is the API root for a key on the configured plan.
func CoinGeckoRoot(key string) string {
	if key != "" && CoinGeckoPro() {
		return CoinGeckoProRoot
	}
	return CoinGeckoDemoRoot
}

// CoinGeckoHeaders carries the key in the header its plan expects; nil
// without a key.
func CoinGeckoHeaders(key string) map[string]string {
	if key == "" {
		return nil
	}
	if CoinGeckoPro() {
		return map[string]string{"x-cg-pro-api-key": key}
	}
	return map[string]string{"x-cg-demo-api-key": key}
}
