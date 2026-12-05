// Package tokenmeasures is the closed list of per-token measures a holding's
// condition may use (PLAN-v3 M2), and the readers that take each one from
// CoinGecko through internal/cg, so every reading names the stored answer
// and the JSON path it came from.
//
// Only what our CoinGecko key can measure is listed. A condition on
// anything else (fund flows, team behaviour, who sells, news) cannot be
// written: the drafter is given this list and the reviewer refuses a
// condition outside it.
//
// New for Mandate. The shape (an id, a plain label, a unit, where it is
// read) follows the research system's metric registry; nothing is copied
// from its code or data.
package tokenmeasures

// Units a measure is in.
const (
	UnitCount   = "count"   // a whole number
	UnitShare   = "share"   // 0 to 1, shown as a percent
	UnitPercent = "percent" // a change, in percent
	UnitUSD     = "usd"
	UnitRatio   = "ratio" // one figure over another
	UnitWord    = "word"  // none, live or unknown
)

// Measure is one reading a condition may use.
type Measure struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	// Endpoints are the CoinGecko endpoints the reading needs, in the
	// order they are called.
	Endpoints []string `json:"endpoints"`
	// History is true when past values can be read from CoinGecko later
	// (a condition can be checked against last week); false when CoinGecko
	// only ever answers "now", so a past value exists only if we stored it
	// on the day (the daily collection does, for these).
	History bool `json:"history"`
	// ListedOnly is true when only tokens CoinGecko lists as coins have it.
	ListedOnly bool `json:"listed_only,omitempty"`
	// Calls is the CoinGecko calls one reading costs on its own, not
	// counting answers shared with other measures of the same token.
	Calls int `json:"calls"`
	// How says how the number is worked out, in plain words.
	How string `json:"how"`
}

// Endpoint templates (CoinGecko's documented paths, below /api/v3).
const (
	EPTokenInfo    = "/onchain/networks/{network}/tokens/{address}/info"
	EPHoldersChart = "/onchain/networks/{network}/tokens/{address}/holders_chart"
	EPToken        = "/onchain/networks/{network}/tokens/{address}"
	EPTokensMulti  = "/onchain/networks/{network}/tokens/multi/{addresses}"
	EPPoolsMulti   = "/onchain/networks/{network}/pools/multi/{addresses}"
	EPTokenOHLCV   = "/onchain/networks/{network}/tokens/{address}/ohlcv/{timeframe}"
	EPCoin         = "/coins/{id}"
	EPMarketChart  = "/coins/{id}/market_chart"
	EPWalletTokens = "/onchain/wallets/{wallet}/balances"
)

// Measure ids.
const (
	Holders         = "holders"
	HoldersChange7  = "holders_change_7d"
	HoldersChange30 = "holders_change_30d"
	Top10Share      = "top10_share"
	CreatorShare    = "creator_share"
	MintAuthority   = "mint_authority"
	FreezeAuthority = "freeze_authority"
	PoolMoney       = "pool_money"
	VolumeVs30d     = "volume_vs_30d_average"
	PriceVsSOL7     = "price_vs_sol_7d"
	PriceVsSOL30    = "price_vs_sol_30d"
	FDVToMarketCap  = "fdv_to_market_cap"
	ChangeVsBTC30   = "change_vs_btc_30d"
)

// Registry is every measure, in the order PLAN-v3 M2 lists them.
var Registry = []Measure{
	{ID: Holders, Label: "holders", Unit: UnitCount, Endpoints: []string{EPTokenInfo}, History: true, Calls: 1,
		How: "The number of wallets holding the token now. Its past values come from the holders chart (daily for 30 days)."},
	{ID: HoldersChange7, Label: "change in holders over 7 days", Unit: UnitPercent, Endpoints: []string{EPHoldersChart}, History: true, Calls: 1,
		How: "Holders now against the first point of the 7-day holders chart, in percent."},
	{ID: HoldersChange30, Label: "change in holders over 30 days", Unit: UnitPercent, Endpoints: []string{EPHoldersChart}, History: true, Calls: 1,
		How: "Holders now against the first point of the 30-day holders chart, in percent."},
	{ID: Top10Share, Label: "share held by the 10 largest holders", Unit: UnitShare, Endpoints: []string{EPTokenInfo}, Calls: 1,
		How: "CoinGecko's top-10 holder percentage. Only ever now."},
	{ID: CreatorShare, Label: "share held by the token's creator", Unit: UnitShare, Endpoints: []string{EPTokenInfo}, Calls: 1,
		How: "CoinGecko's developer holding percentage. Only ever now."},
	{ID: MintAuthority, Label: "whether new tokens can still be made", Unit: UnitWord, Endpoints: []string{EPTokenInfo}, Calls: 1,
		How: "The mint authority: none (no one can make more), live, or unknown."},
	{ID: FreezeAuthority, Label: "whether holdings can be frozen", Unit: UnitWord, Endpoints: []string{EPTokenInfo}, Calls: 1,
		How: "The freeze authority: none, live, or unknown."},
	{ID: PoolMoney, Label: "money in the token's trading pools", Unit: UnitUSD, Endpoints: []string{EPToken}, Calls: 1,
		How: "The total reserve in US dollars across the token's pools. Only ever now; up to 30 tokens a call through tokens/multi."},
	{ID: VolumeVs30d, Label: "24-hour trading against its 30-day average", Unit: UnitRatio, Endpoints: []string{EPToken, EPTokenOHLCV}, History: true, Calls: 2,
		How: "The largest pool's trading in the last 24 hours over the average of its 30 full days before today. 1 is an ordinary day."},
	{ID: PriceVsSOL7, Label: "price against SOL over 7 days", Unit: UnitPercent, Endpoints: []string{EPToken, EPTokenOHLCV, EPMarketChart}, History: true, Calls: 3,
		How: "The token's change over 7 days less SOL's, as one ratio. It is (price now / price 7 days ago) / (SOL now / SOL 7 days ago) - 1, in percent."},
	{ID: PriceVsSOL30, Label: "price against SOL over 30 days", Unit: UnitPercent, Endpoints: []string{EPToken, EPTokenOHLCV, EPMarketChart}, History: true, Calls: 3,
		How: "As over 7 days, across 30."},
	{ID: FDVToMarketCap, Label: "fully diluted value against market value", Unit: UnitRatio, Endpoints: []string{EPToken, EPCoin}, Calls: 1,
		How: "Fully diluted value over market value: above 1 means tokens still to come. From the pools' numbers, else CoinGecko's coin page."},
	{ID: ChangeVsBTC30, Label: "change against BTC over 30 days", Unit: UnitPercent, Endpoints: []string{EPMarketChart}, History: true, ListedOnly: true, Calls: 2,
		How: "For tokens CoinGecko lists as coins: (price now / 30 days ago) / (BTC now / 30 days ago) - 1, in percent."},
}

// Find returns the measure with this id.
func Find(id string) (Measure, bool) {
	for _, m := range Registry {
		if m.ID == id {
			return m, true
		}
	}
	return Measure{}, false
}
