package clients

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// The rug screen's client additions (the M3 brief 12, W1), on synthetic
// replies shaped like the ones recorded on 8 Nov 2026.

const t22Mint = `{"program":"spl-token-2022","parsed":{"type":"mint","info":{"decimals":6,"freezeAuthority":null,` +
	`"isInitialized":true,"mintAuthority":null,"supply":"1000000000000000","extensions":[` +
	`{"extension":"metadataPointer","state":{"authority":null,"metadataAddress":"MintA"}},` +
	`{"extension":"tokenMetadata","state":{"additionalMetadata":[],"mint":"MintA","name":"N","symbol":"S","updateAuthority":null,"uri":"https://x"}}]}},"space":500}`

const splMint = `{"program":"spl-token","parsed":{"type":"mint","info":{"decimals":6,"freezeAuthority":"Frz",` +
	`"isInitialized":true,"mintAuthority":"Mnt","supply":"42"}},"space":82}`

const tokAcct = `{"program":"spl-token-2022","parsed":{"type":"account","info":{"isNative":false,"mint":"MintA","owner":"Wallet1",` +
	`"state":"initialized","tokenAmount":{"amount":"12345","decimals":6,"uiAmount":0.012345,"uiAmountString":"0.012345"}}},"space":170}`

func rpcServer(t *testing.T, answer func(method string, params json.RawMessage) string) *Vendors {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(b, &req); err != nil {
			t.Errorf("request %s", b)
		}
		w.Write([]byte(answer(req.Method, req.Params)))
	}))
	t.Cleanup(srv.Close)
	v, err := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, NoWait: true, Bases: map[string]string{"helius": srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParsedAccountsMintsTokenAccountsAndBytes(t *testing.T) {
	var asked string
	v := rpcServer(t, func(method string, params json.RawMessage) string {
		asked = string(params)
		return `{"jsonrpc":"2.0","id":1,"result":{"context":{"slot":77},"value":[` +
			`{"data":` + t22Mint + `,"executable":false,"lamports":1,"owner":"TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb","space":500},` +
			`{"data":` + tokAcct + `,"executable":false,"lamports":2,"owner":"TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb","space":170},` +
			`{"data":["AQID","base64"],"executable":false,"lamports":3,"owner":"Curve","space":3},` +
			`null]}}`
	})
	read, _, err := v.HeliusRPC.ParsedAccounts(context.Background(), []string{"MintA", "Ata", "CurveA", "Gone"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, `"jsonParsed"`) {
		t.Fatalf("params %s", asked)
	}
	if read.Slot != 77 || len(read.Accounts) != 4 || read.Accounts[3] != nil {
		t.Fatalf("read %+v", read)
	}
	m, ok, err := read.Accounts[0].Mint()
	if err != nil || !ok {
		t.Fatalf("mint %v %v", ok, err)
	}
	if m.Supply != 1e15 || m.Decimals != 6 || m.MintAuthority != nil || m.FreezeAuthority != nil {
		t.Fatalf("mint %+v", m)
	}
	if got := m.ExtensionNames(); !reflect.DeepEqual(got, []string{"metadataPointer", "tokenMetadata"}) {
		t.Fatalf("extensions %v", got)
	}
	if !m.HasTokenMetadata || m.MetadataUpdateAuthority != nil {
		t.Fatalf("metadata authority %v %v", m.HasTokenMetadata, m.MetadataUpdateAuthority)
	}
	if m.MetadataName != "N" || m.MetadataSymbol != "S" || m.MetadataURI != "https://x" {
		t.Fatalf("metadata name, symbol and uri %q %q %q", m.MetadataName, m.MetadataSymbol, m.MetadataURI)
	}
	if _, ok, _ := read.Accounts[1].Mint(); ok {
		t.Fatal("a token account is not a mint")
	}
	ta, ok, err := read.Accounts[1].TokenAccount()
	if err != nil || !ok || ta.Owner != "Wallet1" || ta.Mint != "MintA" || ta.Amount != 12345 || ta.Address != "Ata" {
		t.Fatalf("token account %+v %v %v", ta, ok, err)
	}
	if a := read.Accounts[2]; a.Parsed != nil || string(a.Data) != "\x01\x02\x03" || a.Owner != "Curve" {
		t.Fatalf("bytes %+v", a)
	}
}

func TestMintsKeepExtensionsAndAuthorities(t *testing.T) {
	v := rpcServer(t, func(string, json.RawMessage) string {
		return `{"jsonrpc":"2.0","id":1,"result":{"context":{"slot":5},"value":[` +
			`{"data":` + t22Mint + `,"lamports":1,"owner":"TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb","space":500},` +
			`{"data":` + splMint + `,"lamports":1,"owner":"TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA","space":82}]}}`
	})
	_, mints, _, err := v.HeliusRPC.Mints(context.Background(), []string{"MintA", "MintB"})
	if err != nil {
		t.Fatal(err)
	}
	if a := mints["MintA"]; a == nil || len(a.Extensions) != 2 || !a.HasTokenMetadata {
		t.Fatalf("MintA %+v", a)
	}
	b := mints["MintB"]
	if b == nil || len(b.Extensions) != 0 || b.HasTokenMetadata || b.MintAuthority == nil || *b.FreezeAuthority != "Frz" || b.Supply != 42 {
		t.Fatalf("MintB %+v", b)
	}
}

func TestTokenLargestAccounts(t *testing.T) {
	v := rpcServer(t, func(method string, _ json.RawMessage) string {
		if method != "getTokenLargestAccounts" {
			t.Errorf("method %s", method)
		}
		return `{"jsonrpc":"2.0","id":1,"result":{"context":{"slot":9},"value":[` +
			`{"address":"A1","amount":"900","decimals":6,"uiAmount":0.0009,"uiAmountString":"0.0009"},` +
			`{"address":"A2","amount":"100","decimals":6,"uiAmount":0.0001,"uiAmountString":"0.0001"}]}}`
	})
	read, r, err := v.HeliusRPC.TokenLargestAccounts(context.Background(), "MintA")
	if err != nil || r == nil || r.Hash == "" {
		t.Fatal(err)
	}
	if read.Slot != 9 || len(read.Accounts) != 2 || read.Accounts[0].Address != "A1" || read.Accounts[0].Amount != 900 {
		t.Fatalf("read %+v", read)
	}

	lag := rpcServer(t, func(string, json.RawMessage) string {
		return `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"Invalid param: could not find mint"}}`
	})
	_, _, err = lag.HeliusRPC.TokenLargestAccounts(context.Background(), "Fresh")
	var re *RPCError
	if !errors.As(err, &re) || re.Code != -32602 {
		t.Fatalf("a mint the node has not seen is an RPCError: %v", err)
	}
}

const goplusReply = `{"code":1,"message":"ok","result":{"MintA":{` +
	`"balance_mutable_authority":{"authority":[],"status":"0"},"closable":{"authority":[],"status":"0"},"creators":[],` +
	`"default_account_state":"1","default_account_state_upgradable":{"authority":[],"status":"0"},` +
	`"freezable":{"authority":[],"status":"0"},"mintable":{"authority":[],"status":"0"},` +
	`"metadata":{"description":"d","name":"N","symbol":"S","uri":"https://x"},` +
	`"metadata_mutable":{"metadata_upgrade_authority":[{"address":"Upd","malicious_address":0}],"status":"1"},` +
	`"non_transferable":"0","total_supply":"1000000000","transfer_fee":{},` +
	`"transfer_fee_upgradable":{"authority":[],"status":"0"},"transfer_hook":[],` +
	`"transfer_hook_upgradable":{"authority":[],"status":"0"},"trusted_token":0}}}`

func TestGoPlusSolanaEveryFieldBothSpellingsKeyless(t *testing.T) {
	var auth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		if !strings.HasPrefix(r.URL.Path, "/api/v1/solana/token_security") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Write([]byte(goplusReply))
	}))
	defer srv.Close()
	g := NewDeskGoPlus(srv.Client(), "", "", srv.URL)
	s, r, err := g.SolanaToken(context.Background(), "MintA")
	if err != nil || r == nil {
		t.Fatal(err)
	}
	if auth.Load().(string) != "" {
		t.Fatal("a desk client without a key calls keyless")
	}
	if s.NonTransferableStatus() != "0" || s.NonTransferable != "0" || s.NoneTransferable != "" {
		t.Fatalf("non transferable %q %q", s.NonTransferable, s.NoneTransferable)
	}
	if !s.MetadataMutable.Status.set() || len(s.MetadataMutable.MetadataUpgradeAuthority) != 1 || s.DefaultAccountState != "1" ||
		s.TrustedToken != "0" || s.TotalSupply != "1000000000" || s.Closable.Set() || s.Metadata.Name != "N" {
		t.Fatalf("fields %+v", s)
	}
	for _, k := range []string{"holders", "lp_holders", "dex"} {
		for _, p := range s.Present {
			if p == k {
				t.Fatalf("%s is not in the reply but Present lists it", k)
			}
		}
	}
	if len(s.Present) != 16 {
		t.Fatalf("present %v", s.Present)
	}

	// The docs' spelling.
	docs := strings.Replace(goplusReply, `"non_transferable":"0"`, `"none_transferable":"1"`, 1)
	var v GoPlusSolana
	if err := json.Unmarshal([]byte(docs[strings.Index(docs, `"MintA":`)+8:len(docs)-2]), &v); err != nil {
		t.Fatal(err)
	}
	if v.NonTransferableStatus() != "1" {
		t.Fatalf("docs spelling %q", v.NonTransferableStatus())
	}
}

func (f FlexString) set() bool { return f == "1" }

func TestGoPlusTokenSharedUnderConcurrency(t *testing.T) {
	var tokens atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/token" {
			tokens.Add(1)
			w.Write([]byte(`{"code":1,"result":{"access_token":"tok","expires_in":3600}}`))
			return
		}
		if r.Header.Get("Authorization") != "tok" {
			t.Errorf("authorization %q", r.Header.Get("Authorization"))
		}
		w.Write([]byte(goplusReply))
	}))
	defer srv.Close()
	g := NewDeskGoPlus(srv.Client(), "k", "s", srv.URL)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := g.SolanaToken(context.Background(), "MintA"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := tokens.Load(); n != 1 {
		t.Fatalf("the access token is fetched once and shared, got %d fetches", n)
	}
}

func TestRugCheckSummaryAndFullReport(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/tokens/MintA/report/summary":
			w.Write([]byte(`{"lpLockedPct":0,"risks":[],"score":1,"score_normalised":1,"tokenProgram":"TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb","tokenType":""}`))
		case "/v1/tokens/MintB/report/summary":
			w.Write([]byte(`{"lpLockedPct":17.3,"risks":[{"description":"d","level":"warn","name":"Mutable metadata","score":100,"value":""}],"score":101,"score_normalised":7}`))
		case "/v1/tokens/MintA/report":
			w.Write([]byte(`{"mint":"MintA","rugged":true,"score":1,"risks":[],"markets":[],"totalHolders":2,` +
				`"detectedAt":"2026-11-08T01:02:03Z","graphInsidersDetected":0,"creator":"Dev","creatorBalance":5,` +
				`"launchpad":{"name":"Pump.Fun","platform":"pump.fun","url":"https://pump.fun"},` +
				`"topHolders":[{"address":"A1","amount":900,"decimals":6,"pct":90,"uiAmount":0.0009,"uiAmountString":"0.0009","owner":"O1","insider":false}],` +
				`"unknown_field":{"x":1}}`))
		case "/v1/tokens/Fresh/report/summary":
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	rc := NewDeskRugCheck(srv.Client(), srv.URL)
	ctx := context.Background()
	s, r, err := rc.Summary(ctx, "MintA")
	if err != nil || r == nil || len(s.Raw) == 0 {
		t.Fatal(err)
	}
	if s.Risks == nil || len(s.Risks) != 0 || *s.Score != 1 || *s.LPLockedPct != 0 || *s.ScoreNormalised != 1 {
		t.Fatalf("summary %+v", s)
	}
	b, _, err := rc.Summary(ctx, "MintB")
	if err != nil || len(b.Risks) != 1 || b.Risks[0].Level != "warn" || *b.LPLockedPct != 17.3 {
		t.Fatalf("summary B %+v %v", b, err)
	}
	if _, _, err := rc.Summary(ctx, "Fresh"); err == nil || !strings.Contains(err.Error(), "status 404") {
		t.Fatalf("404 %v", err)
	}
	rep, _, err := rc.Report(ctx, "MintA")
	if err != nil || len(rep.Raw) == 0 {
		t.Fatal(err)
	}
	f, err := rep.Full()
	if err != nil {
		t.Fatal(err)
	}
	if !f.Rugged || f.TotalHolders != 2 || f.DetectedAt != "2026-11-08T01:02:03Z" || len(f.TopHolders) != 1 ||
		f.TopHolders[0].Owner != "O1" || f.Launchpad == nil || f.Launchpad.Name != "Pump.Fun" {
		t.Fatalf("full %+v", f)
	}
}
