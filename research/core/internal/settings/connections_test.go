package settings

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CoinGecko and Blockscout show as connections like the AI keys: present or
// missing (the core's own mount, or the worker's report for a key only the
// worker mounts), last success and last error, never the key.
func TestDataKeyConnections(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	dir := t.TempDir()
	cg := filepath.Join(dir, "cg")
	if err := os.WriteFile(cg, []byte("placeholder-cg-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COINGECKO_API_KEY_FILE", cg)
	t.Setenv("BLOCKSCOUT_API_KEY_FILE", "")
	t.Setenv("BLOCKSCOUT_API_KEY", "")
	if _, err := pool.Exec(ctx, `delete from connection_status where name in ('coingecko', 'blockscout')`); err != nil {
		t.Fatal(err)
	}
	find := func() map[string]Connection {
		out, err := Connections(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]Connection{}
		for _, c := range out {
			by[c.Name] = c
		}
		return by
	}
	by := find()
	if c := by["coingecko"]; c.Present == nil || !*c.Present || c.LastSuccess != nil {
		t.Fatalf("coingecko before any call: %+v", c)
	}
	if c := by["blockscout"]; c.Present == nil || *c.Present {
		t.Fatalf("blockscout with nothing reported is missing: %+v", c)
	}
	// the worker reports the Blockscout key and a refusal; the core's price refresh records a CoinGecko success
	for _, q := range []string{
		`insert into connection_status (name, present, reported_by, last_success, updated_at) values ('blockscout', true, 'worker', now() - interval '1 hour', now())`,
		`update connection_status set last_error = 'HTTP 402: Blockscout PRO: this endpoint is on the paid plan; unavailable', last_error_at = now() where name = 'blockscout'`,
		`insert into connection_status (name, present, reported_by, last_success, updated_at) values ('coingecko', true, 'core', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	by = find()
	bs := by["blockscout"]
	if bs.Present == nil || !*bs.Present || !strings.Contains(bs.Detail, "reported by the worker") || bs.LastSuccess == nil ||
		bs.LastError == nil || !strings.Contains(*bs.LastError, "402") {
		t.Fatalf("blockscout: %+v", bs)
	}
	if by["coingecko"].LastSuccess == nil {
		t.Fatalf("coingecko: %+v", by["coingecko"])
	}
	raw, _ := json.Marshal(by)
	if strings.Contains(string(raw), "placeholder-cg-key") {
		t.Fatal("a key value reached the connections payload")
	}
}

// CoinMarketCap shows as a connection: missing with its signup advice when
// no key is configured; present with the credits used today and this month
// when it is; never the key.
func TestCoinMarketCapConnection(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	t.Setenv("COINMARKETCAP_API_KEY", "")
	t.Setenv("COINMARKETCAP_API_KEY_FILE", "")
	find := func() Connection {
		out, err := Connections(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range out {
			if c.Name == "coinmarketcap" {
				return c
			}
		}
		t.Fatal("no coinmarketcap connection")
		return Connection{}
	}
	c := find()
	if c.Present == nil || *c.Present || c.Credits != nil || !strings.Contains(c.Advice, "coinmarketcap.com/api") || !strings.Contains(c.Advice, "tech team") {
		t.Fatalf("missing: %+v", c)
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "cmc")
	if err := os.WriteFile(f, []byte("placeholder-cmc-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COINMARKETCAP_API_KEY_FILE", f)
	for _, q := range []string{
		`delete from api_calls where host = 'pro-api.coinmarketcap.com'`,
		`delete from cmc_key_usage`,
		`insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, 'pro-api.coinmarketcap.com', 7)`,
		`insert into connection_status (name, present, reported_by, last_success, last_error, last_error_at, updated_at)
			values ('coinmarketcap', true, 'core', now(), 'coinmarketcap /v3/cryptocurrency/quotes/latest: http 429 (error 1008)', now(), now())
			on conflict (name) do update set last_success = excluded.last_success, last_error = excluded.last_error, last_error_at = excluded.last_error_at`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from api_calls where host = 'pro-api.coinmarketcap.com'`)
		_, _ = pool.Exec(ctx, `delete from connection_status where name = 'coinmarketcap'`)
	})
	c = find()
	if c.Present == nil || !*c.Present || c.Credits == nil || c.Credits.Today != 7 || c.Credits.Month < 7 || c.Credits.MonthLimit != 15000 ||
		c.LastSuccess == nil || c.LastError == nil || !strings.Contains(*c.LastError, "1008") {
		t.Fatalf("present: %+v %+v", c, c.Credits)
	}
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), "placeholder-cmc-key") || !strings.Contains(string(raw), `"credits"`) {
		t.Fatalf("payload: %s", raw)
	}
}
