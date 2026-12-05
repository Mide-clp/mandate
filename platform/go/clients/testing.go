package clients

import "net/http"

// NewTestClient is a Client whose calls all go to rt, with no rate limit and
// nothing saved: for tests (see clienttest).
func NewTestClient(rt http.RoundTripper) *Client {
	c := New("")
	c.http = &http.Client{Transport: rt}
	c.noLimit = true
	return c
}

// NewTestClients points every service at one base URL with no rate limits, for tests.
func NewTestClients(base string) *Clients {
	h := New("")
	h.http = &http.Client{}
	h.noLimit = true
	return &Clients{
		HTTP:        h,
		DexScreener: &DexScreener{c: h, base: base},
		CoinGecko:   &CoinGecko{c: h, base: base},
		DefiLlama:   &DefiLlama{c: h, base: base},
		Gecko:       &GeckoTerminal{c: h, base: base},
		Exchanges:   &Exchanges{c: h, base: base},
		RugCheck:    &RugCheck{c: h, base: base},
		GoPlus:      &GoPlus{c: h},
		GitHub:      &GitHub{c: h, base: base},
		Solana:      &Solana{c: h, rpc: base + "/rpc"},
		GDELT:       &GDELT{c: h, base: base},
	}
}

// NewTestClientsKeyed is NewTestClients with a keyed RPC URL (as Helius
// takes it, ?api-key=) and a snapshot directory, for tests that prove the
// key is never stored.
func NewTestClientsKeyed(base, rpcURL, helius, snapshotDir string) *Clients {
	c := NewTestClients(base)
	c.HTTP.snapshots = Snapshots{Dir: snapshotDir}
	c.Solana = &Solana{c: c.HTTP, rpc: rpcURL, helius: helius}
	return c
}
