package clients

import "net/http"

// NewTestClient is a Client that sends all calls to rt, for tests (see clienttest).
// It has no rate limit and saves nothing.
func NewTestClient(rt http.RoundTripper) *Client {
	c := New("")
	c.http = &http.Client{Transport: rt}
	c.noLimit = true
	return c
}

// NewTestClients connects all services to one base URL with no rate limits, for tests.
func NewTestClients(base string) *Clients {
	h := New("")
	h.http = &http.Client{}
	h.noLimit = true
	return &Clients{
		HTTP:      h,
		CoinGecko: &CoinGecko{c: h, base: base},
		Solana:    &Solana{c: h, rpc: base + "/rpc"},
	}
}

// NewTestClientsKeyed is NewTestClients with an RPC URL that has a key (?api-key=, as Helius uses).
// It also has a snapshot directory.
// Tests use it to check that the store never keeps the key.
func NewTestClientsKeyed(base, rpcURL, helius, snapshotDir string) *Clients {
	c := NewTestClients(base)
	c.HTTP.snapshots = Snapshots{Dir: snapshotDir}
	c.Solana = &Solana{c: c.HTTP, rpc: rpcURL, helius: helius}
	return c
}
