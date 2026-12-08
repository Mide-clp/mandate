package resolve

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/testkit"
	"github.com/mide-clp/mandate/internal/testkit/synth"
	"github.com/mide-clp/mandate/internal/vault"
	"github.com/mide-clp/mandate/internal/visitor"
)

// key makes a synthetic address from a name at run time, so no address is
// written in the source.
func key(name string) wallet.PublicKey {
	return wallet.PublicKey(sha256.Sum256([]byte("mandate resolve test " + name)))
}

type account struct {
	owner wallet.PublicKey
	data  []byte
}

// fakeRPC answers as Solana would from a map; no network.
type fakeRPC struct {
	accounts map[string]account
	calls    int
	fail     bool
	failSigs bool // getSignaturesForAddress errors (a transaction Solana cannot hand back)
	mu       sync.Mutex
}

func (f *fakeRPC) Call(_ context.Context, method string, params any, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail {
		return fmt.Errorf("fake RPC: down")
	}
	ps, _ := params.([]any)
	first, _ := ps[0].(string)
	var res any
	switch method {
	case "getAccountInfo":
		a, ok := f.accounts[first]
		if !ok {
			res = map[string]any{"context": map[string]any{"slot": 1}, "value": nil}
			break
		}
		res = map[string]any{"context": map[string]any{"slot": 1}, "value": map[string]any{"owner": a.owner.String(), "lamports": 1,
			"data": []string{base64.StdEncoding.EncodeToString(a.data), "base64"}}}
	case "getSignaturesForAddress":
		if f.failSigs {
			return fmt.Errorf("fake RPC: transaction version not supported")
		}
		res = []any{}
	case "getBalance":
		res = map[string]any{"context": map[string]any{"slot": 1}, "value": 0}
	case "getTokenAccountsByOwner":
		res = map[string]any{"context": map[string]any{"slot": 1}, "value": []any{}}
	default:
		return fmt.Errorf("fake RPC: no answer for %s", method)
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

func setup(t *testing.T) (*Resolver, *fakeRPC, map[string]wallet.PublicKey) {
	t.Helper()
	f := &fakeRPC{accounts: map[string]account{}}
	k := map[string]wallet.PublicKey{"mint": key("mint"), "mint22": key("mint22"), "tokacct": key("tokacct"),
		"multisig": key("multisig"), "wallet": key("wallet")}
	f.accounts[k["mint"].String()] = account{wallet.TokenProgram, make([]byte, 82)}
	m22 := make([]byte, 200)
	m22[165] = 1
	f.accounts[k["mint22"].String()] = account{wallet.Token2022Program, m22}
	f.accounts[k["tokacct"].String()] = account{wallet.TokenProgram, make([]byte, 165)}
	f.accounts[k["multisig"].String()] = account{squads.ProgramID, squads.EncodeMultisig(&squads.Multisig{
		CreateKey: key("create"), Threshold: 2, Members: []squads.Member{
			{Key: key("m1"), Permissions: squads.PermInitiate | squads.PermVote | squads.PermExecute},
			{Key: key("m2"), Permissions: squads.PermInitiate | squads.PermVote | squads.PermExecute}}})}

	// Recorded CoinGecko answers (replay: no key, no network).
	dir := t.TempDir()
	put := func(path string, q url.Values, body string) {
		if err := os.WriteFile(filepath.Join(dir, synth.FixtureName(path, q)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("/api/v3/search", url.Values{"query": {"exa"}}, `{"coins":[
		{"id":"exa-small","name":"Exa Small","symbol":"EXA","market_cap_rank":900},
		{"id":"exa","name":"Example","symbol":"EXA","market_cap_rank":42},
		{"id":"exam","name":"Exam","symbol":"EXAM","market_cap_rank":1}]}`)
	coinQ := url.Values{"localization": {"false"}, "tickers": {"false"}, "market_data": {"false"}, "community_data": {"false"},
		"developer_data": {"false"}, "sparkline": {"false"}}
	put("/api/v3/coins/exa", coinQ, `{"id":"exa","platforms":{"ethereum":"0xabc","solana":"`+k["mint"].String()+`"}}`)
	put("/api/v3/search", url.Values{"query": {"nosuch"}}, `{"coins":[{"id":"other","symbol":"OTH"}]}`)
	put("/api/v3/onchain/networks/solana/tokens/"+k["mint"].String(), nil,
		`{"data":{"attributes":{"address":"`+k["mint"].String()+`","symbol":"EXA","name":"Example"}}}`)
	r := &Resolver{CG: testkit.CG(dir, nil), RPC: func() vault.Caller { return f }}
	return r, f, k
}

func TestResolve(t *testing.T) {
	r, _, k := setup(t)
	ctx := context.Background()
	cases := []struct {
		q    string
		want Result
	}{
		{"$exa", Result{Kind: KindCoin, ID: "exa", Symbol: "EXA", Name: "Example", Mint: k["mint"].String()}},
		{"NOSUCH", Result{Kind: KindUnknown}},
		{k["mint"].String(), Result{Kind: KindMint, ID: k["mint"].String(), Symbol: "EXA", Name: "Example"}},
		{k["mint22"].String(), Result{Kind: KindMint, ID: k["mint22"].String()}},
		{k["tokacct"].String(), Result{Kind: KindWallet, ID: k["tokacct"].String()}},
		{k["multisig"].String(), Result{Kind: KindSquads, ID: k["multisig"].String()}},
		{k["wallet"].String(), Result{Kind: KindWallet, ID: k["wallet"].String()}},
		{"hello world", Result{Kind: KindUnknown}},
		{"X", Result{Kind: KindUnknown}},
	}
	for _, c := range cases {
		got, err := r.Resolve(ctx, c.q)
		if err != nil || got != c.want {
			t.Errorf("%q: got %+v %v, want %+v", c.q, got, err, c.want)
		}
	}
}

func TestResolveCachesKnownAnswers(t *testing.T) {
	r, f, k := setup(t)
	ctx := context.Background()
	if _, err := r.Resolve(ctx, k["wallet"].String()); err != nil {
		t.Fatal(err)
	}
	n := f.calls
	f.fail = true
	got, err := r.Resolve(ctx, k["wallet"].String())
	if err != nil || got.Kind != KindWallet || f.calls != n {
		t.Fatalf("%+v %v, calls %d then %d", got, err, n, f.calls)
	}
	r.now = func() time.Time { return time.Now().Add(2 * CacheFor) }
	if _, err := r.Resolve(ctx, k["wallet"].String()); err == nil {
		t.Fatal("an old answer was used past the hour")
	}
}

func get(h http.Handler, q string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/resolve?q="+url.QueryEscape(q), nil)
	req.RemoteAddr = "192.0.2.1:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// An unknown text is never counted; known ones are, up to PerDay; a source
// that does not answer is a 502 and not counted.
func TestHandlerFairUse(t *testing.T) {
	r, f, k := setup(t)
	h := &Handler{Resolver: r, Counter: fairuse.NewMemCounter(), PerDay: 2, Key: func() []byte { return []byte("k") }}
	for range 5 {
		if w := get(h, "NOSUCH"); w.Code != 200 {
			t.Fatalf("unknown: %d", w.Code)
		}
	}
	if w := get(h, "$exa"); w.Code != 200 {
		t.Fatalf("coin: %d %s", w.Code, w.Body)
	}
	f.fail = true
	if w := get(h, k["mint22"].String()); w.Code != http.StatusBadGateway {
		t.Fatalf("down: %d", w.Code)
	}
	f.fail = false
	w := get(h, k["mint22"].String())
	var res Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Kind != KindMint {
		t.Fatalf("mint: %d %s", w.Code, w.Body)
	}
	if w := get(h, k["wallet"].String()); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("third known: %d", w.Code)
	}
	if w := get(h, "NOSUCH"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("after the limit: %d", w.Code)
	}
	// at the limit, what is already known still answers and is not counted:
	// a text this visitor resolved today, or one Mandate has answered
	for _, q := range []string{"$exa", k["mint22"].String()} {
		if w := get(h, q); w.Code != 200 {
			t.Fatalf("known %q at the limit: %d", q, w.Code)
		}
	}
	// the operator's own checks are past any visitor's limit
	req := httptest.NewRequest(http.MethodGet, "/api/resolve?q="+k["wallet"].String(), nil)
	req = req.WithContext(visitor.AsOperator(req.Context()))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("operator: %d %s", rec.Code, rec.Body)
	}
}

// A Squads Mandate already has (Orca, read many times today) never counts
// and answers at the limit, with no call to Solana; a vault answers as its
// multisig. Only a new address counts.
func TestHandlerKnownSquadsIsFree(t *testing.T) {
	r, f, k := setup(t)
	ms := k["multisig"].String()
	vaultAddr := k["wallet"].String() // stands in for a vault the database has
	r.KnownSquads = func(_ context.Context, a string) (Result, bool) {
		if a == ms || a == vaultAddr {
			return Result{Kind: KindSquads, ID: ms}, true
		}
		return Result{}, false
	}
	h := &Handler{Resolver: r, Counter: fairuse.NewMemCounter(), PerDay: 1, Key: func() []byte { return []byte("k") }}
	if w := get(h, k["mint22"].String()); w.Code != 200 {
		t.Fatalf("new address: %d", w.Code)
	}
	if w := get(h, k["tokacct"].String()); w.Code != http.StatusTooManyRequests {
		t.Fatalf("second new address: %d", w.Code)
	}
	f.fail = true // no call to Solana is needed
	for range 3 {
		for _, q := range []string{ms, vaultAddr} {
			w := get(h, q)
			var res Result
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Kind != KindSquads || res.ID != ms {
				t.Fatalf("known Squads %q at the limit: %d %s", q[:4], w.Code, w.Body)
			}
		}
	}
}

// An address off the curve whose transactions Solana would not hand back
// is not called a wallet: the cause is said (the handler answers 502 with
// it), and nothing is kept.
func TestResolveVaultReadFails(t *testing.T) {
	r, f, k := setup(t)
	f.failSigs = true
	a := offCurve(t, "busy vault")
	f.accounts[a.String()] = account{wallet.SystemProgram, nil}
	if _, err := r.Resolve(context.Background(), a.String()); !errors.Is(err, checkup.ErrVaultRead) {
		t.Fatalf("err %v, want ErrVaultRead", err)
	}
	_ = k
	h := &Handler{Resolver: r}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/resolve?q="+a.String(), nil))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "recent transactions") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// An account like a Squads vault (off the curve, held by the system
// program) whose team is not in its transactions is a vault, never kept.
func TestResolveVaultWithNoTeam(t *testing.T) {
	r, f, _ := setup(t)
	kept := map[string]Result{}
	r.Keep = func(_ context.Context, key string, x Result) { kept[key] = x }
	a := offCurve(t, "lonely vault")
	f.accounts[a.String()] = account{wallet.SystemProgram, nil}
	got, err := r.Resolve(context.Background(), a.String())
	if err != nil || got.Kind != KindVault || got.ID != a.String() {
		t.Fatalf("%+v %v", got, err)
	}
	if len(kept) != 0 {
		t.Fatalf("kept %v", kept)
	}
}

// offCurve is a test address off the curve, as a vault's is.
func offCurve(t *testing.T, name string) wallet.PublicKey {
	t.Helper()
	for i := range 64 {
		k := key(fmt.Sprintf("%s %d", name, i))
		if !wallet.OnCurve(k) {
			return k
		}
	}
	t.Fatal("no address off the curve")
	return wallet.PublicKey{}
}

// A coin Mandate already has is answered with no call; an answer that does
// not change is kept and read back; a wallet's is never kept; a wallet on
// the curve has none of its transactions read.
func TestResolveKnownAndKept(t *testing.T) {
	r, f, k := setup(t)
	ctx := context.Background()
	kept := map[string]Result{}
	r.Keep = func(_ context.Context, key string, x Result) { kept[key] = x }
	r.Kept = func(_ context.Context, key string) (Result, bool) { x, ok := kept[key]; return x, ok }
	r.Known = func(_ context.Context, addr string) (Result, bool) {
		if addr == k["mint22"].String() {
			return Result{Kind: KindMint, ID: addr, Symbol: "TWO", Name: "Two"}, true
		}
		return Result{}, false
	}
	got, err := r.Resolve(ctx, k["mint22"].String())
	if err != nil || got.Symbol != "TWO" || f.calls != 0 {
		t.Fatalf("known coin: %+v %v after %d calls", got, err, f.calls)
	}
	if _, err := r.Resolve(ctx, k["mint"].String()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve(ctx, k["wallet"].String()); err != nil {
		t.Fatal(err)
	}
	if _, ok := kept[k["mint"].String()]; !ok || len(kept) != 2 {
		t.Fatalf("kept: %d answers", len(kept))
	}
	if _, ok := kept[k["wallet"].String()]; ok {
		t.Fatal("a wallet's answer was kept")
	}
	// after a restart the kept answer is read with no call
	r.cache = nil
	n := f.calls
	f.fail = true
	if got, err := r.Resolve(ctx, k["mint"].String()); err != nil || got.Kind != KindMint || f.calls != n {
		t.Fatalf("kept answer: %+v %v, calls %d then %d", got, err, n, f.calls)
	}
}

func TestWalletOnTheCurveReadsNoTransactions(t *testing.T) {
	r, f, _ := setup(t)
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	var a wallet.PublicKey
	copy(a[:], pub)
	got, err := r.Resolve(context.Background(), a.String())
	if err != nil || got.Kind != KindWallet || f.calls != 1 {
		t.Fatalf("%+v %v after %d calls", got, err, f.calls)
	}
}
