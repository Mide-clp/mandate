package gate

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// The stock safety check, the minimum that
// lets a stock find (a theme's leader or catch-up) reach the Scout and
// sign-off: listed on a major US exchange, an operating company (no ETF,
// fund, SPAC, unit or warrant), a market cap, price and dollar volume above
// the floors, no reverse split in 12 months (all hard), and two soft flags:
// going concern doubt in a recent annual or quarterly report, and filings
// current. Every number is confirmed by SEC EDGAR or FMP where they can
// give it; Yahoo's chart (unofficial) is the second reading, never the only
// one, except where no other free source exists (the 20 day dollar volume,
// splits), and the evidence says so.

func isStock(c Candidate) bool { return c.Kind == "stock" && c.Identifier != "" }

// StockFacts reads a stock's facts before the checks; tests replace it.
var StockFacts = func(ctx context.Context, pool *pgxpool.Pool, ticker string) equity.Facts {
	return equity.Shared(pool).FactsFor(ctx, ticker)
}

// ResolveStock resolves a passed stock's identity in the background (EDGAR,
// then one FMP profile); tests replace it.
var ResolveStock = equity.ResolveLater

// stockSubject finds the stock's subject by its ticker whatever its
// exchange (a stock already on a list keeps its row), else makes one with
// the listing's MIC in chain, as the stock identity keeps it.
func stockSubject(ctx context.Context, tx pgx.Tx, c Candidate) (string, error) {
	tk := strings.ToUpper(strings.TrimSpace(c.Identifier))
	var sid string
	err := tx.QueryRow(ctx, `select id::text from subjects where kind = 'stock' and upper(identifier) in ($1, replace($1, '-', '.'))
		order by created_at limit 1`, tk).Scan(&sid)
	if err == nil {
		_, err = tx.Exec(ctx, `update subjects set updated_at = now(), chain = coalesce(chain, nullif($2, '')) where id = $1`, sid, strings.ToUpper(c.Chain))
		return sid, err
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	name := c.Name
	if name == "" {
		name = tk
	}
	err = tx.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, url, status)
		values ('stock', nullif($1, ''), $2, $3, nullif($4, ''), 'candidate') returning id::text`,
		strings.ToUpper(c.Chain), tk, name, c.URL).Scan(&sid)
	return sid, err
}

func stockFacts(c Candidate) (*equity.Facts, Result, bool) {
	if c.Stock == nil {
		return nil, skipped("the stock's facts were not read"), false
	}
	return c.Stock, Result{}, true
}

// sourceErr turns a source's error into a skip: a retry when a service
// failed, missing data when the data does not exist.
func sourceErr(what, errText string) Result {
	if equity.Retryable(errText) {
		return Result{Skipped: true, Retry: true, Error: what + ": " + errText}
	}
	return skipped(what + ": " + errText)
}

func edgarURL(f *equity.Facts) string {
	if f.CIK != "" {
		return "https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&CIK=" + f.CIK
	}
	return "https://www.sec.gov/files/company_tickers_exchange.json"
}

func usdWord(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("$%.1fB", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("$%.0fM", v/1e6)
	}
	return fmt.Sprintf("$%.2f", v)
}

// ---- listed on a major US exchange

type listedExchange struct{}

func (listedExchange) Name() string             { return "listed_exchange" }
func (listedExchange) Component() string        { return "risk" }
func (listedExchange) Hard() bool               { return true }
func (listedExchange) Applies(c Candidate) bool { return isStock(c) }
func (listedExchange) Run(_ context.Context, c Candidate, _ *clients.Clients, _ Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	if !f.Listed {
		if f.IdentityErr != "" && equity.Retryable(f.IdentityErr) && !strings.Contains(f.IdentityErr, "lists no company") {
			return sourceErr("SEC EDGAR", f.IdentityErr)
		}
		return fail(fmt.Sprintf("SEC EDGAR lists no company with the ticker %s", f.Ticker), f.IdentityErr, edgarURL(f), "primary", "", 0)
	}
	ex := excerptJSON(map[string]any{"ticker": f.Ticker, "cik": f.CIK, "exchange": f.SECExchange, "name": f.Name})
	switch strings.ToUpper(f.SECExchange) {
	case "NASDAQ", "NYSE", "NYSE AMERICAN", "AMEX":
		return pass(fmt.Sprintf("%s is listed on %s (SEC EDGAR)", f.Ticker, f.SECExchange), ex, edgarURL(f), "primary", "", 1)
	}
	where := f.SECExchange
	if where == "" {
		where = "no exchange"
	}
	return fail(fmt.Sprintf("%s trades on %s, not Nasdaq, NYSE or NYSE American", f.Ticker, where), ex, edgarURL(f), "primary", "", 0)
}

// ---- an operating company: no ETF, fund, SPAC, unit, warrant or right

type instrumentType struct{}

func (instrumentType) Name() string             { return "instrument_type" }
func (instrumentType) Component() string        { return "risk" }
func (instrumentType) Hard() bool               { return true }
func (instrumentType) Applies(c Candidate) bool { return isStock(c) }

// suffixKinds are the share class suffixes of units, warrants and rights.
var suffixKinds = map[string]string{"-U": "a unit", "-UN": "a unit", "-WT": "a warrant", "-W": "a warrant", "-WS": "a warrant", "-R": "a right", "-RT": "a right"}

func (instrumentType) Run(_ context.Context, c Candidate, _ *clients.Clients, _ Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	url := edgarURL(f)
	if f.FundErr != "" {
		return sourceErr("SEC fund list", f.FundErr)
	}
	if f.Fund != nil {
		return fail(fmt.Sprintf("%s is a fund or ETF on SEC EDGAR's fund list (series %s), not a company", f.Ticker, f.Fund.SeriesID),
			excerptJSON(f.Fund), "https://www.sec.gov/files/company_tickers_mf.json", "primary", "", 0)
	}
	for suf, what := range suffixKinds {
		if strings.HasSuffix(strings.ToUpper(f.Ticker), suf) {
			return fail(fmt.Sprintf("%s is %s, not common stock", f.Ticker, what), f.Ticker, url, "primary", "", 0)
		}
	}
	if f.Company == nil {
		if f.IdentityErr != "" {
			return sourceErr("SEC submissions", f.IdentityErr)
		}
		return skipped("no SEC submissions record")
	}
	if f.Company.SIC == "6770" {
		return fail(fmt.Sprintf("%s is a blank check company (SIC 6770, a SPAC)", f.Ticker), excerptJSON(map[string]any{"sic": f.Company.SIC,
			"sic_description": f.Company.SICDescription}), f.Company.URL, "primary", "", 0)
	}
	if p := f.Profile; p != nil && (p.IsETF || p.IsFund) {
		return fail(fmt.Sprintf("FMP's profile marks %s as an ETF or fund", f.Ticker), excerptJSON(map[string]any{"is_etf": p.IsETF, "is_fund": p.IsFund}),
			p.URL, "secondary", "", 0)
	}
	if h := f.History; h != nil && h.InstrumentType != "" && !strings.EqualFold(h.InstrumentType, "EQUITY") {
		return fail(fmt.Sprintf("Yahoo lists %s as %s, not a company's shares", f.Ticker, strings.ToLower(h.InstrumentType)), h.InstrumentType,
			"https://finance.yahoo.com/quote/"+f.Ticker, "unofficial", "", 0)
	}
	return pass(fmt.Sprintf("%s is an operating company (SEC SIC %s, %s), not on the fund list", f.Ticker, f.Company.SIC, f.Company.SICDescription),
		excerptJSON(map[string]any{"sic": f.Company.SIC, "sic_description": f.Company.SICDescription, "entity_type": f.Company.EntityType}),
		f.Company.URL, "primary", "", 1)
}

// ---- market cap: SEC shares outstanding times the price, or FMP's

type stockMarketCap struct{}

func (stockMarketCap) Name() string             { return "stock_market_cap" }
func (stockMarketCap) Component() string        { return "liquidity" }
func (stockMarketCap) Hard() bool               { return true }
func (stockMarketCap) Applies(c Candidate) bool { return isStock(c) }
func (stockMarketCap) Run(_ context.Context, c Candidate, _ *clients.Clients, t Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	sec, fmp, src := f.MarketCap()
	ex := map[string]any{"sec_based": sec, "fmp": fmp, "source": src}
	if f.Shares != nil {
		ex["shares"], ex["shares_as_of"], ex["shares_source"] = f.Shares.Shares, f.Shares.AsOf, f.Shares.Source
	}
	url := edgarURL(f)
	if f.Shares != nil {
		url = f.Shares.URL
	} else if f.Profile != nil {
		url = f.Profile.URL
	}
	if sec <= 0 && fmp <= 0 {
		noFMP := f.ProfileErr == equity.ErrNoFMP.Error()
		if equity.Retryable(f.ProfileErr) && !noFMP {
			return sourceErr("FMP profile", f.ProfileErr)
		}
		if noFMP && f.SharesErr != "" && equity.Retryable(f.SharesErr) {
			return sourceErr("SEC shares outstanding", f.SharesErr)
		}
		why := strings.TrimSpace(strings.Join([]string{f.SharesErr, f.ProfileErr}, "; "))
		if noFMP {
			// FMP's day may be spent: try again later rather than drop on a missing figure
			return Result{Skipped: true, Retry: true, Error: "market cap not confirmed by SEC or FMP yet: " + why}
		}
		return skipped("market cap not confirmed by SEC or FMP: " + why)
	}
	// both sources must clear the floor when both answered: never pass on the higher alone
	low := sec
	if low <= 0 || (fmp > 0 && fmp < low) {
		low = fmp
	}
	claim := fmt.Sprintf("market cap %s (%s)", usdWord(low), src)
	if sec > 0 && fmp > 0 {
		claim = fmt.Sprintf("market cap %s from SEC shares outstanding, %s from FMP", usdWord(sec), usdWord(fmp))
	}
	if low >= t.MinStockMarketCapUSD {
		return pass(claim, excerptJSON(ex), url, "primary", "", low)
	}
	return fail(claim+fmt.Sprintf(" (below the %s floor)", usdWord(t.MinStockMarketCapUSD)), excerptJSON(ex), url, "primary", "", low)
}

// ---- price floor: FMP's price, Yahoo's close beside it

type priceFloor struct{}

func (priceFloor) Name() string             { return "price_floor" }
func (priceFloor) Component() string        { return "liquidity" }
func (priceFloor) Hard() bool               { return true }
func (priceFloor) Applies(c Candidate) bool { return isStock(c) }
func (priceFloor) Run(_ context.Context, c Candidate, _ *clients.Clients, t Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	pf, py, hf, hy := f.Price()
	ex := excerptJSON(map[string]any{"fmp_price": pf, "yahoo_close": py, "fmp_at": profileAt(f)})
	if !hf {
		if hy && py < t.MinStockPriceUSD {
			// a failing reading may rest on Yahoo: it can only keep a stock out
			return fail(fmt.Sprintf("price $%.2f (Yahoo close; FMP not read)", py), ex, "https://finance.yahoo.com/quote/"+f.Ticker, "unofficial", "", py)
		}
		return Result{Skipped: true, Retry: true, Error: "price not confirmed by FMP yet (" + f.ProfileErr + ")"}
	}
	low := pf
	if hy && py < low {
		low = py
	}
	claim := fmt.Sprintf("price $%.2f (FMP)", pf)
	if hy {
		claim += fmt.Sprintf(", $%.2f last close (Yahoo)", py)
	}
	if low >= t.MinStockPriceUSD {
		return pass(claim, ex, f.Profile.URL, "secondary", "", low)
	}
	return fail(claim+fmt.Sprintf(" (below the $%.0f floor)", t.MinStockPriceUSD), ex, f.Profile.URL, "secondary", "", low)
}

func profileAt(f *equity.Facts) string {
	if f.Profile == nil {
		return ""
	}
	return f.Profile.FetchedAt.Format(time.RFC3339)
}

// ---- 20 day dollar volume: Yahoo's bars, FMP's average volume as the check

type dollarVolume struct{}

func (dollarVolume) Name() string             { return "dollar_volume" }
func (dollarVolume) Component() string        { return "liquidity" }
func (dollarVolume) Hard() bool               { return true }
func (dollarVolume) Applies(c Candidate) bool { return isStock(c) }
func (dollarVolume) Run(_ context.Context, c Candidate, _ *clients.Clients, t Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	var y float64
	var hy bool
	if f.History != nil {
		y, hy = f.History.DollarVolume(20)
	}
	var fm float64
	if p := f.Profile; p != nil && p.AverageVolume > 0 && p.Price > 0 {
		fm = p.AverageVolume * p.Price
	}
	ex := excerptJSON(map[string]any{"yahoo_20d_usd": y, "fmp_average_volume_usd": fm})
	switch {
	case !hy && fm <= 0:
		if f.HistoryErr != "" {
			return sourceErr("Yahoo history", f.HistoryErr)
		}
		return skipped("no trading history to read the dollar volume from")
	case hy && fm > 0:
		low := y
		if fm < low {
			low = fm
		}
		claim := fmt.Sprintf("20 day dollar volume %s (Yahoo), %s from FMP's average volume", usdWord(y), usdWord(fm))
		if low >= t.MinStockDollarVolumeUSD {
			return pass(claim, ex, f.Profile.URL, "secondary", "", low)
		}
		return fail(claim+fmt.Sprintf(" (below the %s floor)", usdWord(t.MinStockDollarVolumeUSD)), ex, f.Profile.URL, "secondary", "", low)
	case hy:
		if y < t.MinStockDollarVolumeUSD {
			return fail(fmt.Sprintf("20 day dollar volume %s (Yahoo)", usdWord(y)), ex, "https://finance.yahoo.com/quote/"+f.Ticker, "unofficial", "", y)
		}
		return Result{Skipped: true, Retry: true, Error: "dollar volume not confirmed by FMP yet (" + f.ProfileErr + ")"}
	default:
		claim := fmt.Sprintf("average dollar volume %s (FMP)", usdWord(fm))
		if fm >= t.MinStockDollarVolumeUSD {
			return pass(claim, ex, f.Profile.URL, "secondary", "", fm)
		}
		return fail(claim, ex, f.Profile.URL, "secondary", "", fm)
	}
}

// ---- no reverse split in 12 months

type reverseSplit struct{}

func (reverseSplit) Name() string             { return "reverse_split" }
func (reverseSplit) Component() string        { return "risk" }
func (reverseSplit) Hard() bool               { return true }
func (reverseSplit) Applies(c Candidate) bool { return isStock(c) }
func (reverseSplit) Run(_ context.Context, c Candidate, _ *clients.Clients, _ Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	if f.History == nil {
		return sourceErr("Yahoo history", firstNonEmptyStr(f.HistoryErr, "not read"))
	}
	since := f.At.AddDate(-1, 0, 0)
	// the SEC cross check: an 8-K item 5.03 (articles amended) is how a reverse split is usually filed
	var amended []string
	if f.Company != nil {
		for _, fl := range f.Company.Filings {
			if fl.Form == "8-K" && strings.Contains(fl.Items, "5.03") && fl.Filed >= since.Format("2006-01-02") {
				amended = append(amended, fl.Filed)
			}
		}
	}
	ex := excerptJSON(map[string]any{"splits": f.History.Splits, "sec_8k_item_5_03": amended})
	if s, ok := f.History.ReverseSplitSince(since); ok {
		return fail(fmt.Sprintf("a 1 for %.0f reverse split on %s", s.Denominator/s.Numerator, s.Day.Format("2 Jan 2006")), ex,
			"https://finance.yahoo.com/quote/"+f.Ticker+"/history", "unofficial", "", 1)
	}
	claim := "no reverse split in 12 months (Yahoo's split history)"
	rel := "unofficial"
	if f.Company != nil {
		rel = "secondary"
		if len(amended) == 0 {
			claim += "; no 8-K item 5.03 on EDGAR either"
		} else {
			claim += fmt.Sprintf("; EDGAR shows %d 8-K item 5.03 (articles amended) to read", len(amended))
		}
	}
	return pass(claim, ex, edgarURL(f), rel, "", 0)
}

// ---- soft: going concern doubt in a recent 10-K or 10-Q

type goingConcern struct{}

func (goingConcern) Name() string             { return "going_concern" }
func (goingConcern) Component() string        { return "risk" }
func (goingConcern) Hard() bool               { return false }
func (goingConcern) Applies(c Candidate) bool { return isStock(c) }
func (goingConcern) Run(_ context.Context, c Candidate, _ *clients.Clients, _ Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	if f.GoingConcern == nil {
		return skipped("EDGAR full text search not read: " + firstNonEmptyStr(f.GoingConcernErr, "no CIK"))
	}
	ex := excerptJSON(map[string]any{"hits": *f.GoingConcern, "in": f.GoingConcernIn})
	if *f.GoingConcern == 0 {
		return pass("no \"substantial doubt\" language in its annual or quarterly reports of the last 15 months", ex, f.GoingConcernURL, "primary", "", 0)
	}
	return fail(fmt.Sprintf("\"substantial doubt\" appears in %d of its reports of the last 15 months (going concern language, or a risk factor to read)",
		*f.GoingConcern), ex, f.GoingConcernURL, "primary", "", float64(*f.GoingConcern))
}

// ---- soft: filings current

type filingCurrent struct{}

func (filingCurrent) Name() string             { return "filing_current" }
func (filingCurrent) Component() string        { return "risk" }
func (filingCurrent) Hard() bool               { return false }
func (filingCurrent) Applies(c Candidate) bool { return isStock(c) }
func (filingCurrent) Run(_ context.Context, c Candidate, _ *clients.Clients, _ Thresholds) Result {
	f, r, ok := stockFacts(c)
	if !ok {
		return r
	}
	if f.Company == nil {
		return skipped("no SEC submissions record")
	}
	var newest, late string
	for _, fl := range f.Company.Filings {
		switch fl.Form {
		case "10-Q", "10-K", "20-F", "40-F", "10-K/A", "10-Q/A":
			if fl.Filed > newest {
				newest = fl.Form + " " + fl.Filed
			}
		case "NT 10-K", "NT 10-Q", "NT 20-F":
			if fl.Filed >= f.At.AddDate(-1, 0, 0).Format("2006-01-02") {
				late = fl.Form + " " + fl.Filed
			}
		}
	}
	ex := excerptJSON(map[string]any{"newest_report": newest, "late_notice": late})
	if late != "" {
		return fail("filed a late filing notice ("+late+") in the last 12 months", ex, f.Company.URL, "primary", "", 0)
	}
	if newest == "" {
		return fail("no annual or quarterly report on EDGAR", ex, f.Company.URL, "primary", "", 0)
	}
	filed, _ := time.Parse("2006-01-02", newest[strings.LastIndex(newest, " ")+1:])
	limit := 135 * 24 * time.Hour
	if strings.HasPrefix(newest, "20-F") || strings.HasPrefix(newest, "40-F") {
		limit = 400 * 24 * time.Hour // a foreign filer reports once a year
	}
	if f.At.Sub(filed) <= limit {
		return pass("its newest report is current ("+newest+")", ex, f.Company.URL, "primary", "", 1)
	}
	return fail("its newest report is old ("+newest+")", ex, f.Company.URL, "primary", "", 0)
}

func firstNonEmptyStr(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}
