package clienttest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

const fakeKey = "test-key-not-real"

// fakeAddr is a 44-character string in the form of an address. It is not a real account.
func fakeAddr(prefix string, i int) string {
	var d []byte
	for n := i + 1; n > 0; n /= 9 {
		d = append([]byte{byte('1' + n%9)}, d...)
	}
	s := prefix + string(d)
	return s + strings.Repeat("x", 44-len(s))
}

func get(t *testing.T, u string) *http.Request {
	t.Helper()
	r, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestName(t *testing.T) {
	cases := map[string]string{
		"https://pro-api.coingecko.com/api/v3/coins/markets?vs_currency=usd&ids=a,b":     "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json",
		"https://pro-api.coingecko.com/api/v3/coins/markets?ids=a%2Cb&vs_currency=usd":   "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json",
		"https://pro-api.coingecko.com/api/v3/key":                                       "pro-api.coingecko.com_api_v3_key.json",
		"https://Example.TEST:8443/x/y?api-key=" + fakeKey + "&b=2&a=1&token=" + fakeKey: "example.test_8443_x_y_a_1_b_2.json",
		"https://example.test/": "example.test.json",
	}
	for u, want := range cases {
		if got := Name(get(t, u)); got != want {
			t.Errorf("Name(%s) = %q, want %q", u, got, want)
		}
	}
	post, _ := http.NewRequest(http.MethodPost, "https://example.test/rpc", strings.NewReader("{}"))
	if got := Name(post); got != "POST_example.test_rpc.json" {
		t.Errorf("POST name = %q", got)
	}
	long := Name(get(t, "https://example.test/"+strings.Repeat("seg/", 100)))
	if len(long) != maxName+len(".json") || !strings.HasSuffix(long, ".json") {
		t.Errorf("long name %d bytes: %q", len(long), long)
	}
	if long == Name(get(t, "https://example.test/"+strings.Repeat("seg/", 101))) {
		t.Error("long names must differ by their hash")
	}
	tok := func(q string) string {
		return Name(get(t, "https://pro-api.coingecko.com/api/v3/onchain/networks/solana/pools/FakePool/ohlcv/day?"+q))
	}
	if tok("token=base") == tok("token=quote") {
		t.Error("token=base and token=quote share a name")
	}
	if n := tok("token=s3cretvalue"); strings.Contains(n, "s3cret") {
		t.Errorf("a token value leaked into %s", n)
	}
}

func TestFilesHitAndMiss(t *testing.T) {
	dir := t.TempDir()
	req := get(t, "https://example.test/thing?q=1")
	name := Name(req)
	write(t, dir, name, `{"ok":true}`)
	rt := &Files{Dir: dir}
	resp, err := rt.RoundTrip(req)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get(Header) != "1" || resp.Header.Get(NameHeader) != name {
		t.Fatalf("hit: %v %+v", err, resp)
	}
	resp, err = rt.RoundTrip(get(t, "https://example.test/other"))
	if err != nil || resp.StatusCode != 404 || resp.Header.Get(Header) != "1" {
		t.Fatalf("miss: %v %+v", err, resp)
	}
}

func TestCoinGecko(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "pro-api.coingecko.com_api_v3_search_trending.json",
		`{"coins":[{"item":{"id":"example-coin","name":"Example Coin","symbol":"EXC","market_cap_rank":7}}]}`)
	g := CoinGecko(dir)
	ctx := context.Background()
	start := time.Now()
	tr, r, err := g.Trending(ctx)
	if err != nil || len(tr.Coins) != 1 || tr.Coins[0].Item.ID != "example-coin" || tr.Coins[0].Item.MarketCapRank != 7 {
		t.Fatalf("trending = %+v, %v", tr, err)
	}
	if r.Path != "" || r.URL != "https://pro-api.coingecko.com/api/v3/search/trending" {
		t.Fatalf("resp = %+v", r)
	}
	for i := 0; i < 5; i++ { // a test client never waits on the pro host's limiter
		if _, _, err := g.Trending(clients.Fresh(ctx)); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) > time.Second {
		t.Fatal("waited on the rate limiter")
	}
	if _, _, err := g.Global(ctx); err == nil {
		t.Fatal("a call with no file must fail")
	}
	if _, err := g.Key(ctx); err == nil {
		t.Fatal("Key with no file must fail")
	}
}

func TestCoinGeckoOnchain(t *testing.T) {
	dir := t.TempDir()
	pool := fakeAddr("FakePool", 4)
	name := func(rawURL string) string { return Name(get(t, rawURL)) }
	root := clients.CoinGeckoProRoot + "/api/v3"
	write(t, dir, name(root+"/onchain/networks/solana/pools/"+pool+"?include=dex"),
		`{"data":{"id":"solana_`+pool+`","type":"pool","attributes":{"address":"`+pool+`","name":"EXT / SOL","reserve_in_usd":"5000","transactions":{"h24":{"buys":3,"sells":4,"buyers":2,"sellers":1}}},
		"relationships":{"dex":{"data":{"id":"example-dex","type":"dex"}}}}}`)
	write(t, dir, name(root+"/onchain/networks/solana/pools/"+pool+"/ohlcv/day?limit=2"),
		`{"data":{"id":"r","type":"ohlcv_request_response","attributes":{"ohlcv_list":[[1700006400,1,1,1,1,9]]}},"meta":{}}`)
	write(t, dir, name(root+"/simple/price?vs_currencies=usd&ids=example-coin"), `{"example-coin":{"usd":3}}`)
	write(t, dir, name(root+"/onchain/categories?page=1"), `{"data":[{"id":"example-category","type":"category","attributes":{"name":"Example","h24_tx_count":5}}]}`)

	g := CoinGecko(dir)
	ctx := context.Background()
	p, _, err := g.OnchainPool(ctx, "", pool, url.Values{"include": {"dex"}})
	if err != nil || p.Data.Attributes.Name != "EXT / SOL" || p.Data.Rel("dex").ID != "example-dex" || p.Data.Attributes.Transactions["h24"].Sellers != 1 {
		t.Fatalf("pool = %+v, %v", p, err)
	}
	o, _, err := g.OnchainPoolOHLCV(ctx, "", pool, "day", clients.CGOHLCVOpts{Limit: 2})
	if err != nil || len(o.Candles()) != 1 || o.Candles()[0].Volume != 9 {
		t.Fatalf("ohlcv = %+v, %v", o, err)
	}
	sp, _, err := g.SimplePrice(ctx, []string{"example-coin"}, nil, nil)
	if err != nil || *sp["example-coin"]["usd"] != 3 {
		t.Fatalf("simple price = %v, %v", sp, err)
	}
	var cats clients.CGOnchainCategories
	if _, err := g.Get(ctx, "/onchain/categories?page=1", &cats); err != nil || cats.Data[0].Attributes.H24TxCount != 5 {
		t.Fatalf("Get = %+v, %v", cats, err)
	}
	if _, _, err := g.OnchainDexes(ctx, "", 0); err == nil {
		t.Fatal("a call with no file must fail")
	}
}

func TestNameBody(t *testing.T) {
	post := func(body string) (*http.Request, []byte) {
		r, _ := http.NewRequest(http.MethodPost, "https://rpc.example.test/?api-key="+fakeKey, strings.NewReader(body))
		return r, []byte(body)
	}
	a := `{"jsonrpc":"2.0","id":1,"method":"getBalance","params":["` + fakeAddr("FakeWallet", 1) + `"]}`
	aReordered := "{ \"method\": \"getBalance\",\n \"params\": [\"" + fakeAddr("FakeWallet", 1) + "\"], \"id\": 1, \"jsonrpc\": \"2.0\" }"
	b := `{"jsonrpc":"2.0","id":1,"method":"getBalance","params":["` + fakeAddr("FakeWallet", 2) + `"]}`
	c := `{"jsonrpc":"2.0","id":1,"method":"getSlot","params":[]}`
	na, nr, nb, nc := NameBody(post(a)), NameBody(post(aReordered)), NameBody(post(b)), NameBody(post(c))
	if !strings.HasPrefix(na, "POST_rpc.example.test_body-") || !strings.HasSuffix(na, ".json") || len(na) != len("POST_rpc.example.test_body-")+12+len(".json") {
		t.Fatalf("name = %q", na)
	}
	if strings.Contains(na, fakeKey) {
		t.Fatal("key in name")
	}
	if na != nr {
		t.Errorf("key order and whitespace must not change the name: %q vs %q", na, nr)
	}
	if na == nb || na == nc || nb == nc {
		t.Errorf("different params or methods must differ: %q %q %q", na, nb, nc)
	}
	if NameBody(post(`{"n":12345678901234567890}`)) == NameBody(post(`{"n":12345678901234567891}`)) {
		t.Error("large numbers collapsed")
	}
	if NameBody(post("a=1")) == NameBody(post("a=2")) {
		t.Error("raw bodies must differ")
	}
	r, _ := post("")
	if NameBody(r, nil) != "POST_rpc.example.test.json" {
		t.Errorf("empty body must keep Name: %q", NameBody(r, nil))
	}
	g := get(t, "https://rpc.example.test/x")
	if NameBody(g, []byte(a)) != Name(g) {
		t.Error("GET must keep Name")
	}
}

func TestFilesHashBody(t *testing.T) {
	dir := t.TempDir()
	rpc := "https://rpc.example.test/"
	for _, m := range []string{"getSlot", "getHealth"} {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": m, "params": []any{}})
		req, _ := http.NewRequest(http.MethodPost, rpc, nil)
		write(t, dir, NameBody(req, body), fmt.Sprintf(`{"result":%q}`, m))
	}
	c := Client(&Files{Dir: dir, HashBody: true})
	ctx := context.Background()
	for _, m := range []string{"getSlot", "getHealth"} {
		var out struct{ Result string }
		if _, err := c.PostJSON(ctx, rpc, nil, map[string]any{"params": []any{}, "method": m, "id": 1, "jsonrpc": "2.0"}, &out); err != nil || out.Result != m {
			t.Fatalf("%s: %+v %v", m, out, err)
		}
	}
	if _, err := c.PostJSON(ctx, rpc, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "getVersion"}, nil); err == nil {
		t.Fatal("a body with no file must fail")
	}
	// HashBody off: all POSTs to the URL have one name.
	if _, err := Client(&Files{Dir: dir}).PostJSON(ctx, rpc, nil, map[string]any{"method": "getSlot"}, nil); err == nil {
		t.Fatal("HashBody off must miss the per-body files")
	}
}
