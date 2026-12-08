package clients

import "testing"

// The CoinGecko Demo limit is for the key.
// Thus all clients in the process share one limiter for the host, also through WaitHost.
func TestCoinGeckoLimiterIsSharedAcrossClients(t *testing.T) {
	a, b := New(""), New("")
	la, lb := a.limiter("api.coingecko.com"), b.limiter("api.coingecko.com")
	if la != lb {
		t.Fatal("two clients got separate CoinGecko limiters")
	}
	if shared, _ := sharedLimiter("api.coingecko.com"); shared != la {
		t.Fatal("WaitHost and the clients use different limiters")
	}
	if a.limiter("api.llama.fi") == b.limiter("api.llama.fi") {
		t.Fatal("hosts without a per-key limit keep a limiter per client")
	}
	if NewTestClients("").HTTP.limiter("api.coingecko.com") == la {
		t.Fatal("test clients stay unlimited")
	}
}
