package equity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Fictional companies and funds only: Harbor Lantern Systems (HLSX),
// Quarry Bell Foods (QBFC), Orchard Vale (OVH-B), and the Lantern Grid ETF
// (LGRD, series S000099001).

func chartJSON(closes []float64, vols []float64, start time.Time, splits string) string {
	var ts, cs, vs []string
	for i := range closes {
		d := start.AddDate(0, 0, i)
		ts = append(ts, fmt.Sprint(d.Add(14*time.Hour+30*time.Minute).Unix()))
		cs = append(cs, fmt.Sprint(closes[i]))
		vs = append(vs, fmt.Sprint(vols[i]))
	}
	ev := ""
	if splits != "" {
		ev = `,"events":{"splits":` + splits + `}`
	}
	return `{"chart":{"result":[{"meta":{"exchangeName":"NMS","instrumentType":"EQUITY","currency":"USD","gmtoffset":-14400},
		"timestamp":[` + strings.Join(ts, ",") + `],"indicators":{"quote":[{"close":[` + strings.Join(cs, ",") + `],"volume":[` + strings.Join(vs, ",") + `]}]}` + ev + `}],"error":null}}`
}

func TestParseYahooChartDaysAndSplits(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	rev := fmt.Sprint(start.AddDate(0, 0, 2).Add(13 * time.Hour).Unix())
	body := chartJSON([]float64{10, 11, 2.4, 2.5}, []float64{100, 200, 300, 400}, start,
		`{"`+rev+`":{"date":`+rev+`,"numerator":1,"denominator":5,"splitRatio":"1:5"}}`)
	h, err := ParseYahooChart("hlsx", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if h.Ticker != "HLSX" || len(h.Bars) != 4 || !h.Bars[0].Day.Equal(start) || h.InstrumentType != "EQUITY" {
		t.Fatalf("parsed %+v", h)
	}
	if dv, ok := h.DollarVolume(2); !ok || dv != (2.4*300+2.5*400)/2 {
		t.Fatalf("dollar volume %v %v", dv, ok)
	}
	s, ok := h.ReverseSplitSince(start)
	if !ok || !s.Reverse() || !s.Day.Equal(start.AddDate(0, 0, 2)) {
		t.Fatalf("reverse split %+v %v", s, ok)
	}
	if _, ok := h.ReverseSplitSince(start.AddDate(0, 0, 3)); ok {
		t.Fatal("a split before the window counted")
	}
	if _, err := ParseYahooChart("x", []byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found"}}}`)); err == nil {
		t.Fatal("an error answer parsed")
	}
}

func TestNormNameMatchesFilingsSpellings(t *testing.T) {
	for _, c := range [][2]string{
		{"HARBOR LANTERN SYSTEMS INC", "Harbor Lantern Systems Inc."},
		{"QUARRY BELL FOODS CORP /DE/", "Quarry Bell Foods Corporation"},
		{"ORCHARD VALE HOLDINGS", "Orchard Vale Holdings Ltd - Class B"},
		{"BRIGHT &amp; MOSS CO", "Bright & Moss Company"},
	} {
		if NormName(c[0]) != NormName(c[1]) {
			t.Fatalf("%q -> %q but %q -> %q", c[0], NormName(c[0]), c[1], NormName(c[1]))
		}
	}
}

func TestFramePeriods(t *testing.T) {
	for now, want := range map[string]string{"2026-10-13": "CY2026Q2I,CY2026Q1I", "2026-02-25": "CY2025Q4I,CY2025Q3I", "2026-02-10": "CY2025Q3I,CY2025Q2I",
		"2026-05-25": "CY2026Q1I,CY2025Q4I", "2026-01-05": "CY2025Q3I,CY2025Q2I"} {
		d, _ := time.Parse("2006-01-02", now)
		if got := strings.Join(FramePeriods(d), ","); got != want {
			t.Fatalf("%s: %s, want %s", now, got, want)
		}
	}
}

const nportXML = `<?xml version="1.0" encoding="UTF-8"?>
<edgarSubmission xmlns="http://www.sec.gov/edgar/nport"><formData><invstOrSecs>
<invstOrSec><name>Harbor Lantern Systems Inc</name><cusip>000000001</cusip><pctVal>21.5</pctVal><assetCat>EC</assetCat><invCountry>US</invCountry></invstOrSec>
<invstOrSec><name>Quarry Bell Foods Corp</name><cusip>000000002</cusip><pctVal>30.1</pctVal><assetCat>EC</assetCat><invCountry>US</invCountry></invstOrSec>
<invstOrSec><name>Fjord Kettle AS</name><cusip>000000003</cusip><pctVal>9.0</pctVal><assetCat>EC</assetCat><invCountry>NO</invCountry></invstOrSec>
<invstOrSec><name>Treasury Money Fund</name><cusip>000000004</cusip><pctVal>2.0</pctVal><assetCat>STIV</assetCat><invCountry>US</invCountry></invstOrSec>
</invstOrSecs></formData></edgarSubmission>`

type marketFake struct {
	srv                       *httptest.Server
	sec, fmp, yahoo, uaMissed atomic.Int32
}

func newMarketFake(t *testing.T) (*marketFake, *Client) {
	t.Helper()
	f := &marketFake{}
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isSEC := r.URL.Path == "/files/company_tickers_exchange.json" || r.URL.Path == "/files/company_tickers_mf.json" ||
			strings.HasPrefix(r.URL.Path, "/api/xbrl/") || strings.HasPrefix(r.URL.Path, "/cgi-bin/") || strings.HasPrefix(r.URL.Path, "/Archives/") ||
			strings.HasPrefix(r.URL.Path, "/LATEST/")
		if isSEC {
			f.sec.Add(1)
			if r.Header.Get("User-Agent") == "" || !strings.Contains(r.Header.Get("User-Agent"), "@") {
				f.uaMissed.Add(1)
			}
		}
		switch {
		case r.URL.Path == "/files/company_tickers_exchange.json":
			_, _ = w.Write([]byte(tickersJSON))
		case r.URL.Path == "/files/company_tickers_mf.json":
			_, _ = w.Write([]byte(`{"fields":["cik","seriesId","classId","symbol"],"data":[[1990900,"S000099001","C000099001","LGRD"]]}`))
		case strings.HasPrefix(r.URL.Path, "/api/xbrl/frames/dei/EntityCommonStockSharesOutstanding/shares/CY2026Q2I.json"):
			_, _ = w.Write([]byte(`{"data":[{"cik":1990001,"end":"2026-07-31","val":250000000}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/xbrl/frames/"):
			_, _ = w.Write([]byte(`{"data":[]}`))
		case r.URL.Path == "/api/xbrl/companyconcept/CIK0001990002/dei/EntityCommonStockSharesOutstanding.json":
			_, _ = w.Write([]byte(`{"units":{"shares":[{"end":"2025-12-31","val":90000000,"form":"10-K"},{"end":"2026-06-30","val":91000000,"form":"10-Q"}]}}`))
		case strings.HasPrefix(r.URL.Path, "/api/xbrl/companyconcept/"):
			http.NotFound(w, r)
		case r.URL.Path == "/cgi-bin/browse-edgar":
			if r.URL.Query().Get("CIK") != "S000099001" || r.URL.Query().Get("type") != "NPORT-P" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`<feed><entry><content><filing-date>2026-08-27</filing-date><filing-href>https://www.sec.gov/Archives/edgar/data/1990900/000199090026000001/0001990900-26-000001-index.htm</filing-href></content></entry></feed>`))
		case r.URL.Path == "/Archives/edgar/data/1990900/000199090026000001/primary_doc.xml":
			_, _ = w.Write([]byte(nportXML))
		case r.URL.Path == "/LATEST/search-index":
			if r.URL.Query().Get("ciks") == "0001990002" {
				_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"form":"10-Q","file_date":"2026-08-10"}}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":0},"hits":[]}}`))
		case r.URL.Path == "/submissions/CIK0001990001.json":
			_, _ = w.Write([]byte(subsHLSX))
		case strings.HasPrefix(r.URL.Path, "/v8/finance/chart/"):
			f.yahoo.Add(1)
			closes, vols := make([]float64, 25), make([]float64, 25)
			for i := range closes {
				closes[i], vols[i] = 40+float64(i), 1e6
			}
			_, _ = w.Write([]byte(chartJSON(closes, vols, start, "")))
		case strings.HasPrefix(r.URL.Path, "/stable/"):
			f.fmp.Add(1)
			switch r.URL.Path {
			case "/stable/profile":
				_ = json.NewEncoder(w).Encode([]map[string]any{{"symbol": "HLSX", "companyName": "Harbor Lantern Systems Inc.", "exchange": "NASDAQ",
					"price": 64.0, "marketCap": 1.6e10, "averageVolume": 900000, "isEtf": false, "isFund": false, "isActivelyTrading": true}})
			case "/stable/earnings-calendar":
				_, _ = w.Write([]byte(`[{"symbol":"HLSX","date":"2026-09-20","epsActual":1.32,"epsEstimated":1.10},{"symbol":"QBFC","date":"2026-09-21","epsActual":null,"epsEstimated":0.5}]`))
			case "/stable/biggest-gainers", "/stable/most-actives":
				_, _ = w.Write([]byte(`[{"symbol":"HLSX","name":"Harbor Lantern","price":64,"changesPercentage":9.5,"exchange":"NASDAQ"}]`))
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	c := &Client{HTTP: f.srv.Client(), SECWWW: f.srv.URL, SECData: f.srv.URL, FMPBase: f.srv.URL, YahooBase: f.srv.URL, SECEFTS: f.srv.URL,
		UA: "MandateTest test@example.com", FMPKey: "fixture-key", Now: func() time.Time { return time.Date(2026, 10, 13, 2, 0, 0, 0, time.UTC) }}
	return f, c
}

func TestETFHoldingsFromNPORTMatchedByName(t *testing.T) {
	f, c := newMarketFake(t)
	ctx := context.Background()
	set, err := c.ETFHoldings(ctx, "lgrd", 10)
	if err != nil {
		t.Fatal(err)
	}
	if set.Filed != "2026-08-27" || set.SeriesID != "S000099001" || !strings.HasSuffix(set.URL, "/primary_doc.xml") {
		t.Fatalf("set %+v", set)
	}
	// equity only, largest first; the foreign holding has no US listing
	var got []string
	for _, h := range set.Holdings {
		got = append(got, h.Name+"="+h.Ticker)
	}
	if strings.Join(got, ";") != "Quarry Bell Foods Corp=QBFC;Harbor Lantern Systems Inc=HLSX;Fjord Kettle AS=" || set.Unmatched != 1 {
		t.Fatalf("holdings %v, unmatched %d", got, set.Unmatched)
	}
	before := f.sec.Load()
	if _, err := c.ETFHoldings(ctx, "LGRD", 10); err != nil || f.sec.Load() != before {
		t.Fatalf("a second read went to EDGAR again (%d calls)", f.sec.Load()-before)
	}
	if _, err := c.ETFHoldings(ctx, "HLSX", 10); err == nil {
		t.Fatal("a company read as an ETF")
	}
	if f.uaMissed.Load() != 0 {
		t.Fatalf("%d sec.gov calls without the declared User-Agent", f.uaMissed.Load())
	}
}

func TestSharesFromFrameThenConcept(t *testing.T) {
	_, c := newMarketFake(t)
	ctx := context.Background()
	s, err := c.SharesOutstanding(ctx, "1990001")
	if err != nil || s.Shares != 250e6 || !strings.HasPrefix(s.Source, "sec_frames CY2026Q2I") {
		t.Fatalf("frame: %+v %v", s, err)
	}
	s, err = c.SharesOutstanding(ctx, "1990002")
	if err != nil || s.Shares != 91e6 || s.AsOf != "2026-06-30" {
		t.Fatalf("concept: %+v %v", s, err)
	}
	if _, err := c.SharesOutstanding(ctx, "1990003"); err == nil || !strings.Contains(err.Error(), "no current undimensioned") {
		t.Fatalf("per class filer: %v", err)
	}
}

// Every FMP and Yahoo call is counted before it is made, and none is made
// once the day's count says no.
func TestFMPAndYahooCallsCounted(t *testing.T) {
	f, c := newMarketFake(t)
	ctx := context.Background()
	var fmpTaken, yahooTaken int
	fmpLeft, yahooLeft := 2, 1
	c.Quota = func(context.Context) bool {
		if fmpLeft == 0 {
			return false
		}
		fmpLeft--
		fmpTaken++
		return true
	}
	c.YahooQuota = func(context.Context) bool {
		if yahooLeft == 0 {
			return false
		}
		yahooLeft--
		yahooTaken++
		return true
	}
	rows, err := c.EarningsCalendar(ctx, time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC))
	if err != nil || len(rows) != 2 {
		t.Fatalf("earnings %v %v", rows, err)
	}
	if sp, ok := rows[0].Surprise(); !ok || sp < 19.9 || sp > 20.1 {
		t.Fatalf("surprise %v %v", sp, ok)
	}
	if _, ok := rows[1].Surprise(); ok {
		t.Fatal("a missing actual made a surprise")
	}
	if ms, err := c.Movers(ctx, "biggest-gainers"); err != nil || len(ms) != 1 || ms[0].ChangePct != 9.5 {
		t.Fatalf("movers %v %v", ms, err)
	}
	// the FMP day is spent: the next list is refused before any call
	if _, err := c.Movers(ctx, "most-actives"); err != ErrNoFMP {
		t.Fatalf("over the count: %v", err)
	}
	if f.fmp.Load() != 2 || fmpTaken != 2 {
		t.Fatalf("FMP calls %d, counted %d", f.fmp.Load(), fmpTaken)
	}
	// cached answers spend nothing
	if _, err := c.Movers(ctx, "biggest-gainers"); err != nil || f.fmp.Load() != 2 {
		t.Fatalf("a cached list called again: %v", err)
	}
	if h, err := c.History(ctx, "HLSX", "1mo"); err != nil || len(h.Bars) != 25 {
		t.Fatalf("history %v", err)
	}
	if _, err := c.History(ctx, "HLSX", "1mo"); err != nil || f.yahoo.Load() != 1 {
		t.Fatalf("a cached history called again (%d)", f.yahoo.Load())
	}
	if _, err := c.History(ctx, "QBFC", "1y"); err == nil || f.yahoo.Load() != 1 || yahooTaken != 1 {
		t.Fatalf("over the Yahoo count: %v (%d calls)", err, f.yahoo.Load())
	}
}

func TestFactsForReadsEverySource(t *testing.T) {
	_, c := newMarketFake(t)
	ctx := context.Background()
	fs := c.FactsFor(ctx, "hlsx")
	if !fs.Listed || fs.SECExchange != "Nasdaq" || fs.Company == nil || fs.Company.SIC != "3572" || fs.Fund != nil {
		t.Fatalf("identity %+v", fs)
	}
	if fs.Shares == nil || fs.Profile == nil || fs.History == nil || fs.GoingConcern == nil || *fs.GoingConcern != 0 {
		t.Fatalf("sources %+v", fs)
	}
	sec, fmp, src := fs.MarketCap()
	if sec != 250e6*64 || fmp != 1.6e10 || !strings.Contains(src, "SEC shares") {
		t.Fatalf("market cap %v %v %s", sec, fmp, src)
	}
	lg := c.FactsFor(ctx, "LGRD")
	if lg.Fund == nil || lg.Listed {
		t.Fatalf("fund %+v", lg)
	}
}
