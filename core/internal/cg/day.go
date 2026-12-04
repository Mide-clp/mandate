package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Endpoint templates for one past day's hourly prices.
const (
	EPCoinRange     = "/coins/{id}/market_chart/range"
	EPContractRange = "/coins/{id}/contract/{contract_address}/market_chart/range"
)

// SOLMint is the wrapped SOL mint; a past day of SOL is read under the
// coin id "solana", not through the contract lookup.
const SOLMint = "So11111111111111111111111111111111111111112"

// Cache hands back an answer already stored for a URL (a past day never
// changes, so one answer serves every check-up).
type Cache interface {
	AnswerByURL(ctx context.Context, url string) (Answer, bool, error)
}

// DayCall is the call for one token's hourly prices on one UTC day: SOL
// by its coin id, any other token by its Solana mint.
func DayCall(mint string, day time.Time) (endpoint, path string, q url.Values) {
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	q = url.Values{"vs_currency": {"usd"}, "from": {strconv.FormatInt(from.Unix(), 10)},
		"to": {strconv.FormatInt(from.Add(24*time.Hour).Unix(), 10)}, "interval": {"hourly"}}
	if mint == SOLMint {
		return EPCoinRange, "/api/v3/coins/solana/market_chart/range", q
	}
	return EPContractRange, "/api/v3/coins/solana/contract/" + mint + "/market_chart/range", q
}

// DayURL is the key-free URL DayCall is stored under.
func DayURL(mint string, day time.Time) string {
	_, path, q := DayCall(mint, day)
	return clients.SafeURL(clients.CoinGeckoProRoot + path + "?" + q.Encode())
}

// Day is one token's prices on one past day: the first hourly price (at
// 00:00 UTC) and the lowest that day, each a Draft naming its JSON path.
// Open and Low are nil when CoinGecko has no price for the token that day.
type Day struct {
	Open, Low *Draft
	Answer    Answer
}

// DayPrices reads one token's hourly prices on day, from cache when it is
// stored already (no call is made then).
func (c *Client) DayPrices(ctx context.Context, cache Cache, mint, label string, day time.Time) (Day, error) {
	endpoint, path, q := DayCall(mint, day)
	var a Answer
	found := false
	if cache != nil {
		if got, ok, err := cache.AnswerByURL(ctx, DayURL(mint, day)); err == nil && ok {
			a, found = got, true
		}
	}
	if !found {
		var err error
		a, err = c.Get(ctx, endpoint, path, q)
		if err != nil {
			// A token CoinGecko does not know by its mint answers 404: no price.
			if a.Status == 404 && !c.Replaying() {
				return Day{Answer: a}, nil
			}
			return Day{}, err
		}
	}
	return ParseDay(a, mint, label, day)
}

// ParseDay reads the prices that fall on day from a range answer.
func ParseDay(a Answer, mint, label string, day time.Time) (Day, error) {
	d := Day{Answer: a}
	if a.Status == 404 {
		return d, nil
	}
	var body struct {
		Prices [][2]float64 `json:"prices"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return d, fmt.Errorf("CoinGecko %s: unreadable answer", a.Endpoint)
	}
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	words := from.Format("2 January 2006")
	openI, lowI := -1, -1
	for i, p := range body.Prices {
		at := time.UnixMilli(int64(p[0])).UTC()
		if at.Before(from) || !at.Before(to) || p[1] <= 0 {
			continue
		}
		if openI < 0 {
			openI = i
		}
		if lowI < 0 || p[1] < body.Prices[lowI][1] {
			lowI = i
		}
	}
	if openI < 0 {
		return d, nil
	}
	mk := func(name, what string, i int) *Draft {
		p := body.Prices[i]
		at := time.UnixMilli(int64(p[0])).UTC()
		x := draft(a, name, fmt.Sprintf("%s price %s on %s", label, what, words), mint, label, "usd", fmt.Sprintf("prices[%d][1]", i), p[1], at)
		return &x
	}
	d.Open = mk("price_usd_day_open", "at "+time.UnixMilli(int64(body.Prices[openI][0])).UTC().Format("15:04")+" UTC", openI)
	d.Low = mk("price_usd_day_low", "at its lowest, "+time.UnixMilli(int64(body.Prices[lowI][0])).UTC().Format("15:04")+" UTC,", lowI)
	return d, nil
}
