package equity

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Facts is everything the stock safety check reads about one ticker, read
// once before the checks run. Each source
// keeps its own error, so a check knows whether a number is missing because
// the data does not exist or because a service failed.
type Facts struct {
	Ticker string    `json:"ticker"`
	At     time.Time `json:"at"`

	// EDGAR ticker table and submissions record
	CIK         string   `json:"cik"`
	Name        string   `json:"name"`
	SECExchange string   `json:"sec_exchange"`
	Listed      bool     `json:"listed"`
	Company     *Company `json:"company,omitempty"`
	IdentityErr string   `json:"identity_err,omitempty"`

	// EDGAR fund list: a ticker in it is an ETF or a fund
	Fund    *Fund  `json:"fund,omitempty"`
	FundErr string `json:"fund_err,omitempty"`

	// SEC shares outstanding (frames or concept)
	Shares    *Shares `json:"shares,omitempty"`
	SharesErr string  `json:"shares_err,omitempty"`

	// FMP profile (price, market cap, average volume, flags)
	Profile    *Profile `json:"profile,omitempty"`
	ProfileErr string   `json:"profile_err,omitempty"`

	// Yahoo daily history (one year, splits)
	History    *History `json:"history,omitempty"`
	HistoryErr string   `json:"history_err,omitempty"`

	// EDGAR full text search for going concern doubt in the last 15 months
	GoingConcern    *int     `json:"going_concern_hits,omitempty"`
	GoingConcernIn  []string `json:"going_concern_in,omitempty"`
	GoingConcernURL string   `json:"going_concern_url,omitempty"`
	GoingConcernErr string   `json:"going_concern_err,omitempty"`
}

// Retryable reports an error worth another try later (a service failed),
// as opposed to data that does not exist.
func Retryable(errText string) bool {
	if errText == "" {
		return false
	}
	e := strings.ToLower(errText)
	for _, w := range []string{"http 404", "not in edgar", "no current undimensioned", "no undimensioned", "is not a cik", "lists no company"} {
		if strings.Contains(e, w) {
			return false
		}
	}
	return true
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// FactsFor reads a stock's facts: EDGAR first (identity, fund list, shares,
// submissions, going concern search; free), then one FMP profile (cached a
// week) and one year of Yahoo history (cached 6 hours).
func (c *Client) FactsFor(ctx context.Context, ticker string) Facts {
	f := Facts{Ticker: strings.ToUpper(strings.TrimSpace(ticker)), At: c.now().UTC()}
	cik, name, ex, ok, err := c.Listing(ctx, f.Ticker)
	switch {
	case err != nil:
		f.IdentityErr = err.Error()
	case !ok:
		f.IdentityErr = ErrUnknownTicker.Error() + ": " + f.Ticker
	default:
		f.CIK, f.Name, f.SECExchange, f.Listed = cik, name, ex, true
		if co, err := c.CompanyRecord(ctx, cik); err == nil {
			f.Company = &co
		} else {
			f.IdentityErr = err.Error()
		}
	}
	if funds, err := c.Funds(ctx); err == nil {
		if fd, ok := funds[f.Ticker]; ok {
			f.Fund = &fd
		}
	} else {
		f.FundErr = err.Error()
	}
	if f.CIK != "" {
		if s, err := c.SharesOutstanding(ctx, f.CIK); err == nil {
			f.Shares = &s
		} else {
			f.SharesErr = err.Error()
		}
		now := c.now().UTC()
		hits, in, u, err := c.FullText(ctx, f.CIK, "substantial doubt about", []string{"10-K", "10-Q", "20-F", "40-F"}, now.AddDate(0, -15, 0), now)
		f.GoingConcernURL = u
		if err == nil {
			f.GoingConcern, f.GoingConcernIn = &hits, in
		} else {
			f.GoingConcernErr = err.Error()
		}
	}
	if p, err := c.FMPProfile(ctx, f.Ticker); err == nil {
		f.Profile = p
	} else {
		f.ProfileErr = errText(err)
		if errors.Is(err, ErrNoFMP) {
			f.ProfileErr = ErrNoFMP.Error()
		}
	}
	if h, err := c.History(ctx, f.Ticker, "1y"); err == nil {
		f.History = &h
	} else {
		f.HistoryErr = err.Error()
	}
	return f
}

// Price is the confirmed price: FMP's when its profile is under a week
// old, with Yahoo's newest close beside it.
func (f Facts) Price() (fmp, yahoo float64, haveFMP, haveYahoo bool) {
	if f.Profile != nil && f.Profile.Price > 0 {
		fmp, haveFMP = f.Profile.Price, true
	}
	if f.History != nil {
		if b, ok := f.History.Last(); ok {
			yahoo, haveYahoo = b.Close, true
		}
	}
	return
}

// MarketCap is SEC shares outstanding times the price (FMP's, else Yahoo's
// close), and FMP's own market cap; source names what it rests on.
func (f Facts) MarketCap() (sec, fmp float64, source string) {
	pf, py, hf, hy := f.Price()
	if f.Shares != nil && f.Shares.Shares > 0 {
		switch {
		case hf:
			sec, source = f.Shares.Shares*pf, "SEC shares outstanding times the FMP price"
		case hy:
			sec, source = f.Shares.Shares*py, "SEC shares outstanding times the Yahoo close"
		}
	}
	if f.Profile != nil && f.Profile.MarketCap > 0 {
		fmp = f.Profile.MarketCap
		if source == "" {
			source = "FMP profile"
		}
	}
	return
}
