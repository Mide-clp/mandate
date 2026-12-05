package equity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Fictional companies only: Harbor Lantern Systems (HLSX, Nasdaq) and
// Quarry Bell Foods (QBFC, filed under NYSE, listed on NYSE American).
const tickersJSON = `{"fields":["cik","name","ticker","exchange"],"data":[
	[1990001,"HARBOR LANTERN SYSTEMS INC","HLSX","Nasdaq"],
	[1990002,"QUARRY BELL FOODS CORP","QBFC","NYSE"],
	[1990003,"ORCHARD VALE HOLDINGS","OVH-B","NYSE"],
	[1990001,"HARBOR LANTERN SYSTEMS INC","HLSXW","Nasdaq"]]}`

const subsHLSX = `{"cik":"0001990001","entityType":"operating","sic":"3572","sicDescription":"Computer Storage Devices",
	"name":"Harbor Lantern Systems Inc.","tickers":["HLSX"],"exchanges":["Nasdaq"],"fiscalYearEnd":"0630",
	"filings":{"recent":{
	 "accessionNumber":["0001990001-26-000031","0001990001-26-000030","0001990099-26-000007","0001990001-26-000022"],
	 "filingDate":["2026-10-01","2026-08-28","2026-08-20","2026-05-08"],
	 "reportDate":["2026-09-30","2026-06-30","2026-08-18","2026-03-31"],
	 "form":["8-K","10-K","4","10-Q"],
	 "items":["2.02,9.01","","",""],
	 "primaryDocument":["hlsx-8k_20261001.htm","hlsx-20260630.htm","xslF345X06/form4.xml","hlsx-20260331.htm"],
	 "primaryDocDescription":["8-K","10-K","FORM 4","10-Q"]}}}`

type fake struct {
	srv      *httptest.Server
	sec, fmp atomic.Int32
	uaSeen   atomic.Value
}

func newFake(t *testing.T) (*fake, *Client) {
	t.Helper()
	f := &fake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/files/company_tickers_exchange.json":
			f.sec.Add(1)
			f.uaSeen.Store(r.Header.Get("User-Agent"))
			_, _ = w.Write([]byte(tickersJSON))
		case r.URL.Path == "/submissions/CIK0001990001.json":
			f.sec.Add(1)
			_, _ = w.Write([]byte(subsHLSX))
		case strings.HasPrefix(r.URL.Path, "/submissions/"):
			f.sec.Add(1)
			http.NotFound(w, r)
		case r.URL.Path == "/stable/profile":
			f.fmp.Add(1)
			if r.URL.Query().Get("apikey") != "fixture-key" {
				w.WriteHeader(401)
				return
			}
			sym := r.URL.Query().Get("symbol")
			rows := []map[string]any{}
			switch sym {
			case "HLSX":
				rows = append(rows, map[string]any{"symbol": "HLSX", "companyName": "Harbor Lantern Systems Inc.", "exchange": "NASDAQ",
					"sector": "Technology", "industry": "Computer Hardware", "cik": "0001990001"})
			case "QBFC":
				rows = append(rows, map[string]any{"symbol": "QBFC", "companyName": "Quarry Bell Foods Corp.", "exchange": "AMEX",
					"sector": "Consumer Defensive", "industry": "Packaged Foods", "cik": "0001990002"})
			}
			_ = json.NewEncoder(w).Encode(rows)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	c := &Client{HTTP: f.srv.Client(), SECWWW: f.srv.URL, SECData: f.srv.URL, FMPBase: f.srv.URL,
		UA: "MandateTest test@example.com", FMPKey: "fixture-key"}
	return f, c
}

func TestResolveFromEdgarAndProfile(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	id, err := c.Resolve(ctx, "hlsx")
	if err != nil {
		t.Fatal(err)
	}
	if id.CIK != "1990001" || id.Name != "Harbor Lantern Systems Inc." || id.MIC != "XNAS" || id.Exchange != "Nasdaq" ||
		id.SIC != "3572" || id.SICDescription != "Computer Storage Devices" || id.Sector != "Technology" ||
		id.Industry != "Computer Hardware" || id.FiscalYearEnd != "0630" {
		t.Fatalf("identity %+v", id)
	}
	if strings.Join(id.Sources, ",") != "sec_tickers,sec_submissions,fmp_profile" {
		t.Fatalf("sources %v", id.Sources)
	}
	if ua, _ := f.uaSeen.Load().(string); ua != "MandateTest test@example.com" {
		t.Fatalf("SEC was called without the declared User-Agent: %q", ua)
	}
	// cached: the table, the submissions and the profile are not asked again
	secBefore, fmpBefore := f.sec.Load(), f.fmp.Load()
	if _, err := c.Resolve(ctx, "HLSX"); err != nil {
		t.Fatal(err)
	}
	if f.sec.Load() != secBefore || f.fmp.Load() != fmpBefore {
		t.Fatalf("a second resolve called again: sec %d to %d, fmp %d to %d", secBefore, f.sec.Load(), fmpBefore, f.fmp.Load())
	}
}

func TestResolveAmexAndShareClassAndUnknown(t *testing.T) {
	_, c := newFake(t)
	ctx := context.Background()
	id, err := c.Resolve(ctx, "QBFC")
	if err != nil {
		t.Fatal(err)
	}
	// EDGAR says NYSE; FMP's AMEX is NYSE American, so the MIC is XASE
	if id.MIC != "XASE" || id.Exchange != "NYSE American" || id.Sector != "Consumer Defensive" {
		t.Fatalf("amex %+v", id)
	}
	// no submissions record answered: identity still resolves from the table
	if id.SIC != "" || !strings.Contains(strings.Join(id.Sources, ","), "sec_tickers") {
		t.Fatalf("partial %+v", id)
	}
	if id, err := c.Resolve(ctx, "OVH.B"); err != nil || id.CIK != "1990003" {
		t.Fatalf("share class with a dot: %+v %v", id, err)
	}
	if _, err := c.Resolve(ctx, "NOPE"); !errors.Is(err, ErrUnknownTicker) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestNoUserAgentNoCall(t *testing.T) {
	f, c := newFake(t)
	c.UA = ""
	if _, err := c.Resolve(context.Background(), "HLSX"); !errors.Is(err, ErrNoUserAgent) {
		t.Fatalf("want ErrNoUserAgent, got %v", err)
	}
	if f.sec.Load() != 0 {
		t.Fatal("sec.gov was called without a User-Agent")
	}
}

func TestProfileRespectsQuotaAndKey(t *testing.T) {
	f, c := newFake(t)
	refused := 0
	c.Quota = func(context.Context) bool { refused++; return false }
	id, err := c.Resolve(context.Background(), "HLSX")
	if err != nil {
		t.Fatal(err)
	}
	if f.fmp.Load() != 0 || refused != 1 || id.Sector != "" || id.MIC != "XNAS" {
		t.Fatalf("quota refused: fmp calls %d, asked %d, %+v", f.fmp.Load(), refused, id)
	}
	_, c2 := newFake(t)
	c2.FMPKey = ""
	id, _ = c2.Resolve(context.Background(), "HLSX")
	if id.Sector != "" || id.SICDescription == "" {
		t.Fatalf("no key: %+v", id)
	}
}

func TestFilingsNewestFirstWithLinks(t *testing.T) {
	_, c := newFake(t)
	fs, err := c.Filings(context.Background(), "0001990001", []string{"10-K", "10-Q", "8-K"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 3 || fs[0].Form != "8-K" || fs[0].Items != "2.02,9.01" || fs[1].Form != "10-K" {
		t.Fatalf("filings %+v", fs)
	}
	if !strings.HasSuffix(fs[0].URL, "/Archives/edgar/data/1990001/000199000126000031/hlsx-8k_20261001.htm") ||
		!strings.HasSuffix(fs[0].IndexURL, "/000199000126000031/0001990001-26-000031-index.htm") {
		t.Fatalf("links %s %s", fs[0].URL, fs[0].IndexURL)
	}
	all, _ := c.Filings(context.Background(), "1990001", nil, 2)
	if len(all) != 2 {
		t.Fatalf("limit: %d", len(all))
	}
}

func TestMICAndNames(t *testing.T) {
	cases := map[[2]string]string{{"Nasdaq", ""}: "XNAS", {"NYSE", "NYSE"}: "XNYS", {"NYSE", "AMEX"}: "XASE", {"CBOE", ""}: "BATS",
		{"OTC", ""}: "OTCM", {"", "NASDAQ"}: "XNAS", {"", ""}: ""}
	for in, want := range cases {
		if got := MIC(in[0], in[1]); got != want {
			t.Errorf("MIC(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
	if ExchangeName("XNAS") != "Nasdaq" || ExchangeName("XASE") != "NYSE American" || ExchangeName("??") != "" {
		t.Fatal("exchange names")
	}
	if PadCIK("1990001") != "0001990001" || TrimCIK("0001990001") != "1990001" || PadCIK("x") != "" {
		t.Fatal("cik forms")
	}
	if strings.Contains(redact("https://example.test/stable/profile?symbol=HLSX&apikey=secret-value"), "secret-value") {
		t.Fatal("key in a logged URL")
	}
}
