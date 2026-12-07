package coinresearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
)

// SOLMint is how SOL is addressed: its wrapped form's mint.
const SOLMint = cg.SOLMint

// Pack is everything Mandate reads about a coin with no AI, once a day,
// for everyone who opens the coin. A part that could not be read is left
// empty and named in Gaps.
type Pack struct {
	At     time.Time `json:"at"`
	Mint   string    `json:"mint"`
	CoinID string    `json:"coin_id"`
	Symbol string    `json:"symbol"`
	Name   string    `json:"name"`
	Image  string    `json:"image"`

	Profile    string   `json:"profile"`
	ProfileURL string   `json:"profile_url"`
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`

	Market   Market  `json:"market"`
	MarketAt *Stamp  `json:"market_at"`
	Links    []PLink `json:"links"`
	Watchers *int64  `json:"watchers"`

	Info    *Info    `json:"info"`
	Pools   []Pool   `json:"pools"`
	PoolsAt *Stamp   `json:"pools_at"`
	Top     []Holder `json:"top"`
	TopAt   *Stamp   `json:"top_at"`
	Holders []Point  `json:"holders"` // the count by day, oldest first
	Chain   *Chain   `json:"chain"`
	Llama   *Llama   `json:"llama"`

	Gaps []Gap `json:"gaps"`
}

// Stamp is where and when a part was read.
type Stamp struct {
	Source string    `json:"source"`
	URL    string    `json:"url"`
	At     time.Time `json:"at"`
}

// Market is the coin's market figures (null: not given).
type Market struct {
	PriceUSD  *float64 `json:"price_usd"`
	MarketCap *float64 `json:"market_cap"`
	FDV       *float64 `json:"fdv"`
	Volume24h *float64 `json:"volume_24h"`
	TVL       *float64 `json:"tvl"`
	Rank      *int     `json:"rank"`
	// The lowest and highest daily price of the last 365 days.
	Low52       *float64 `json:"low_52w"`
	High52      *float64 `json:"high_52w"`
	Circulating *float64 `json:"circulating"`
	Total       *float64 `json:"total"`
	Max         *float64 `json:"max"`
	ATH         *float64 `json:"ath"`
	ATHAt       string   `json:"ath_at"`
	Change24h   *float64 `json:"change_24h"`
	Change7d    *float64 `json:"change_7d"`
	Change30d   *float64 `json:"change_30d"`
}

// PLink is one of the project's own links, with where Mandate got it.
type PLink struct {
	Kind  string `json:"kind"` // website, x, telegram, discord, github, docs, explorer
	Label string `json:"label"`
	URL   string `json:"url"`
	From  string `json:"from"`
}

// Info is the token's on-chain summary as CoinGecko reads it.
type Info struct {
	Stamp
	Holders      *int64   `json:"holders"`
	Top10        *float64 `json:"top10"`
	Next10       *float64 `json:"next10"`
	Mint         string   `json:"mint_authority"` // no, yes or unknown
	Freeze       string   `json:"freeze_authority"`
	Creator      string   `json:"creator"`
	CreatorShare *float64 `json:"creator_share"`
}

// Pool is one trading pool.
type Pool struct {
	Address   string   `json:"address"`
	Dex       string   `json:"dex"`
	Pair      string   `json:"pair"`
	MoneyUSD  *float64 `json:"money_usd"`
	Volume24h *float64 `json:"volume_24h"`
	Trades24h int      `json:"trades_24h"`
	Traders24 int      `json:"traders_24h"`
	OpenedAt  string   `json:"opened_at"`
	PriceUSD  *float64 `json:"price_usd"`
	MarketCap *float64 `json:"market_cap"`
	FDV       *float64 `json:"fdv"`
}

// Holder is one of the largest wallets.
type Holder struct {
	Rank    int     `json:"rank"`
	Address string  `json:"address"`
	Share   float64 `json:"share"`
	Label   string  `json:"label"`
}

// Point is one dated number.
type Point struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// Chain is the mint account as Solana answers it.
type Chain struct {
	Stamp
	Program         string   `json:"program"` // Token or Token-2022
	Decimals        int      `json:"decimals"`
	Supply          float64  `json:"supply"`
	MintAuthority   string   `json:"mint_authority"` // "" when no one holds it
	FreezeAuthority string   `json:"freeze_authority"`
	Extensions      []string `json:"extensions"`
}

// Llama is a protocol's money and fees from DefiLlama.
type Llama struct {
	Stamp
	Slug       string   `json:"slug"`
	TVL        *float64 `json:"tvl"`
	Fees24h    *float64 `json:"fees_24h"`
	Fees30d    *float64 `json:"fees_30d"`
	Revenue30d *float64 `json:"revenue_30d"`
}

// Gap is one thing Mandate could not read, in plain words.
type Gap struct {
	What string `json:"what"`
	Line string `json:"line"`
}

// Chart is the coin's price over time, read apart from the pack so it can
// be read more often.
type Chart struct {
	At     time.Time               `json:"at"`
	Source string                  `json:"source"`
	Series map[string][][2]float64 `json:"series"` // range -> [ms, usd], oldest first
	Volume map[string][][2]float64 `json:"volume"`
	SOL    map[string]float64      `json:"sol"` // SOL's own change over 7d and 30d, percent
}

// CG is the part of the CoinGecko client the gatherer uses (cg.Client).
type CG interface {
	Live() bool
	Get(ctx context.Context, endpoint, path string, query url.Values) (cg.Answer, error)
}

// Gatherer reads a coin's pack and chart.
type Gatherer struct {
	CG CG
	// RPC is the Solana RPC URL ("" skips the mint account read).
	RPC  func() string
	HTTP *http.Client
	now  func() time.Time
	// stopped is set when the day's ceiling refused a call in this read.
	stopped bool
}

// get makes one CoinGecko call and notes when the day's ceiling refused it.
func (g *Gatherer) get(ctx context.Context, endpoint, path string, query url.Values) (cg.Answer, error) {
	a, err := g.CG.Get(ctx, endpoint, path, query)
	if errors.Is(err, ErrStop) {
		g.stopped = true
	}
	return a, err
}

func (g *Gatherer) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now().UTC()
}

func (g *Gatherer) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{Timeout: 25 * time.Second}
}

// CoinGecko credits what its on-chain endpoints answer (pools, trades,
// holders) to GeckoTerminal.
const (
	cgName = "CoinGecko"
	gtName = "GeckoTerminal"
)

func fp(v float64) *float64 { return &v }

// num reads a JSON number or numeric string; ok false for null or text.
func num(raw json.RawMessage) (float64, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

func nump(raw json.RawMessage) *float64 {
	if v, ok := num(raw); ok {
		return &v
	}
	return nil
}

func usd(m map[string]json.RawMessage) *float64 { return nump(m["usd"]) }

// plainText strips the markup CoinGecko's descriptions carry and keeps the
// first sentences, up to about max letters.
func plainText(s string, max int) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	t := strings.Join(strings.Fields(b.String()), " ")
	if len(t) <= max {
		return t
	}
	cut := t[:max]
	if i := strings.LastIndex(cut, ". "); i > max/3 {
		return cut[:i+1]
	}
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}

func httpURL(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// Pack reads the coin's pack. It makes at most seven CoinGecko calls, one
// Solana call and two DefiLlama calls. An error is returned only when
// nothing at all could be read.
func (g *Gatherer) Pack(ctx context.Context, mint string) (*Pack, error) {
	g.stopped = false
	p := &Pack{At: g.clock(), Mint: mint, Categories: []string{}, Tags: []string{}, Links: []PLink{}, Pools: []Pool{}, Top: []Holder{}, Holders: []Point{}, Gaps: []Gap{}}
	if g.CG == nil || !g.CG.Live() {
		return nil, errors.New("no CoinGecko key")
	}
	sol := mint == SOLMint
	read := 0
	if err := g.listing(ctx, p, sol); err == nil {
		read++
	} else if !errors.Is(err, errNotListed) {
		p.Gaps = append(p.Gaps, Gap{"listing", "Mandate could not read the coin's listing on CoinGecko today."})
	}
	if !sol {
		if err := g.info(ctx, p); err == nil {
			read++
		} else {
			p.Gaps = append(p.Gaps, Gap{"holders", "Mandate could not read how many wallets hold the coin today."})
		}
	}
	if err := g.pools(ctx, p); err == nil {
		read++
	} else {
		p.Gaps = append(p.Gaps, Gap{"pools", "Mandate could not read the coin's trading pools today."})
	}
	if g.stopped {
		return nil, ErrStop // a half-read coin is not kept; it is read whole tomorrow
	}
	if read == 0 {
		return nil, errors.New("nothing could be read")
	}
	if !sol {
		if err := g.top(ctx, p); err != nil {
			p.Gaps = append(p.Gaps, Gap{"top_holders", "Mandate could not read the largest wallets today."})
		}
		if err := g.holderTrend(ctx, p); err != nil || len(p.Holders) < 2 {
			p.Gaps = append(p.Gaps, Gap{"holder_trend", "Mandate has no history of how many wallets hold the coin."})
		}
		g.who(ctx, p)
		if err := g.chain(ctx, p); err != nil {
			p.Gaps = append(p.Gaps, Gap{"mint", "Mandate could not read the coin's own account on Solana today."})
		}
	}
	if p.CoinID != "" {
		g.llama(ctx, p)
		if year, _, err := g.marketChart(ctx, p.CoinID, 365); err == nil && len(year) > 30 {
			lo, hi := year[0][1], year[0][1]
			for _, pt := range year {
				lo, hi = math.Min(lo, pt[1]), math.Max(hi, pt[1])
			}
			if lo > 0 {
				p.Market.Low52, p.Market.High52 = &lo, &hi
			}
		}
	}
	// a coin CoinGecko does not list takes its market figures from its
	// largest pool
	if p.MarketAt == nil && len(p.Pools) > 0 {
		top := p.Pools[0]
		p.Market.PriceUSD, p.Market.MarketCap, p.Market.FDV = top.PriceUSD, top.MarketCap, top.FDV
		var vol float64
		for _, pl := range p.Pools {
			if pl.Volume24h != nil {
				vol += *pl.Volume24h
			}
		}
		p.Market.Volume24h = &vol
		p.MarketAt = p.PoolsAt
	}
	if g.stopped {
		return nil, ErrStop
	}
	g.labelHolders(p)
	return p, nil
}

var errNotListed = errors.New("not listed")

type cgCoin struct {
	ID          string            `json:"id"`
	Symbol      string            `json:"symbol"`
	Name        string            `json:"name"`
	WebSlug     string            `json:"web_slug"`
	Categories  []string          `json:"categories"`
	Description map[string]string `json:"description"`
	Image       map[string]string `json:"image"`
	Watchers    *int64            `json:"watchlist_portfolio_users"`
	Rank        *int              `json:"market_cap_rank"`
	Links       struct {
		Homepage   []string            `json:"homepage"`
		Whitepaper string              `json:"whitepaper"`
		Chat       []string            `json:"chat_url"`
		Announce   []string            `json:"announcement_url"`
		Forum      []string            `json:"official_forum_url"`
		Twitter    string              `json:"twitter_screen_name"`
		Telegram   string              `json:"telegram_channel_identifier"`
		Subreddit  string              `json:"subreddit_url"`
		Repos      map[string][]string `json:"repos_url"`
	} `json:"links"`
	MarketData struct {
		Price   map[string]json.RawMessage `json:"current_price"`
		Cap     map[string]json.RawMessage `json:"market_cap"`
		FDV     map[string]json.RawMessage `json:"fully_diluted_valuation"`
		Volume  map[string]json.RawMessage `json:"total_volume"`
		TVL     json.RawMessage            `json:"total_value_locked"`
		ATH     map[string]json.RawMessage `json:"ath"`
		ATHDate map[string]string          `json:"ath_date"`
		C24     json.RawMessage            `json:"price_change_percentage_24h"`
		C7      json.RawMessage            `json:"price_change_percentage_7d"`
		C30     json.RawMessage            `json:"price_change_percentage_30d"`
		Circ    json.RawMessage            `json:"circulating_supply"`
		Total   json.RawMessage            `json:"total_supply"`
		Max     json.RawMessage            `json:"max_supply"`
	} `json:"market_data"`
}

// listing reads the coin's CoinGecko listing: what it is, its market
// figures and the project's own links.
func (g *Gatherer) listing(ctx context.Context, p *Pack, sol bool) error {
	q := url.Values{"localization": {"false"}, "tickers": {"false"}, "community_data": {"true"}, "developer_data": {"false"}, "sparkline": {"false"}}
	ep, path := "/coins/{id}/contract/{contract_address}", "/api/v3/coins/solana/contract/"+p.Mint
	if sol {
		ep, path = "/coins/{id}", "/api/v3/coins/solana"
	}
	a, err := g.get(ctx, ep, path, q)
	if err != nil {
		if a.Status == http.StatusNotFound || strings.Contains(err.Error(), "404") {
			return errNotListed
		}
		return err
	}
	var c cgCoin
	if err := json.Unmarshal(a.Body, &c); err != nil || c.ID == "" {
		return errNotListed
	}
	p.CoinID, p.Symbol, p.Name = c.ID, strings.ToUpper(c.Symbol), c.Name
	p.Image = httpURL(c.Image["small"])
	p.Profile = plainText(c.Description["en"], 480)
	slug := c.WebSlug
	if slug == "" {
		slug = c.ID
	}
	p.ProfileURL = "https://www.coingecko.com/en/coins/" + slug
	for _, cat := range c.Categories {
		if cat != "" && !strings.Contains(cat, "Portfolio") && !strings.Contains(cat, "Ecosystem") && len(p.Categories) < 6 {
			p.Categories = append(p.Categories, cat)
		}
	}
	for _, cat := range c.Categories {
		if cat != "" {
			p.Tags = append(p.Tags, cat)
		}
	}
	md := c.MarketData
	var tvl *float64
	if v, ok := num(md.TVL); ok {
		tvl = &v
	} else {
		var m map[string]json.RawMessage
		if json.Unmarshal(md.TVL, &m) == nil {
			tvl = usd(m)
		}
	}
	p.Market = Market{PriceUSD: usd(md.Price), MarketCap: usd(md.Cap), FDV: usd(md.FDV), Volume24h: usd(md.Volume), TVL: tvl, Rank: c.Rank,
		Circulating: nump(md.Circ), Total: nump(md.Total), Max: nump(md.Max), ATH: usd(md.ATH), ATHAt: md.ATHDate["usd"],
		Change24h: nump(md.C24), Change7d: nump(md.C7), Change30d: nump(md.C30)}
	if p.Market.MarketCap != nil && *p.Market.MarketCap == 0 {
		p.Market.MarketCap = nil // CoinGecko prints 0 for a supply it has not confirmed
	}
	p.MarketAt = &Stamp{cgName, p.ProfileURL, a.FetchedAt}
	p.Watchers = c.Watchers
	from := "CoinGecko's listing"
	add := func(kind, label, u string) {
		if u = httpURL(u); u == "" {
			return
		}
		for _, l := range p.Links {
			if l.URL == u {
				return
			}
		}
		p.Links = append(p.Links, PLink{kind, label, u, from})
	}
	for _, h := range c.Links.Homepage {
		add("website", "Website", h)
	}
	if c.Links.Twitter != "" {
		add("x", "X", "https://x.com/"+c.Links.Twitter)
	}
	if c.Links.Telegram != "" {
		add("telegram", "Telegram", "https://t.me/"+c.Links.Telegram)
	}
	for _, u := range c.Links.Announce {
		if !strings.Contains(u, "discord") && !strings.Contains(u, "t.me") {
			add("announcements", "Announcements", u)
		}
	}
	for _, u := range append(c.Links.Chat, c.Links.Announce...) {
		switch {
		case strings.Contains(u, "discord"):
			add("discord", "Discord", u)
		case strings.Contains(u, "t.me"):
			add("telegram", "Telegram", u)
		default:
			add("community", "Community", u)
		}
	}
	for _, u := range c.Links.Repos["github"] {
		add("github", "GitHub", u)
	}
	add("docs", "Whitepaper", c.Links.Whitepaper)
	for _, u := range c.Links.Forum {
		add("forum", "Forum", u)
	}
	add("reddit", "Reddit", c.Links.Subreddit)
	return nil
}

// info reads holders, the largest wallets' share, the authorities and the
// creator from CoinGecko's on-chain token record.
func (g *Gatherer) info(ctx context.Context, p *Pack) error {
	a, err := g.get(ctx, "/onchain/networks/{network}/tokens/{address}/info", "/api/v3/onchain/networks/solana/tokens/"+p.Mint+"/info", nil)
	if err != nil {
		return err
	}
	var body struct {
		Data struct {
			Attributes struct {
				Name, Symbol string
				ImageURL     string   `json:"image_url"`
				CoinID       string   `json:"coingecko_coin_id"`
				Websites     []string `json:"websites"`
				Discord      string   `json:"discord_url"`
				Telegram     string   `json:"telegram_handle"`
				Twitter      string   `json:"twitter_handle"`
				Description  string   `json:"description"`
				Categories   []string `json:"categories"`
				Holders      struct {
					Count json.RawMessage            `json:"count"`
					Dist  map[string]json.RawMessage `json:"distribution_percentage"`
				} `json:"holders"`
				Mint     json.RawMessage `json:"mint_authority"`
				Freeze   json.RawMessage `json:"freeze_authority"`
				Dev      string          `json:"developer_address"`
				DevShare json.RawMessage `json:"developer_holding_percentage"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return err
	}
	at := body.Data.Attributes
	if at.Symbol == "" && at.Name == "" {
		return errors.New("no token record")
	}
	in := &Info{Stamp: Stamp{gtName, "https://www.geckoterminal.com/solana/tokens/" + p.Mint, a.FetchedAt}, Creator: at.Dev,
		Mint: yesNo(at.Mint), Freeze: yesNo(at.Freeze), Top10: nump(at.Holders.Dist["top_10"]), Next10: nump(at.Holders.Dist["11_20"]), CreatorShare: nump(at.DevShare)}
	if v, ok := num(at.Holders.Count); ok {
		n := int64(v)
		in.Holders = &n
	}
	p.Info = in
	if p.Symbol == "" {
		p.Symbol, p.Name = at.Symbol, at.Name
	}
	if p.Image == "" && !strings.Contains(at.ImageURL, "missing") {
		p.Image = httpURL(at.ImageURL)
	}
	if p.Profile == "" {
		p.Profile = plainText(at.Description, 480)
		p.ProfileURL = in.URL
	}
	for _, c := range at.Categories {
		dup := false
		for _, h := range p.Tags {
			dup = dup || strings.EqualFold(h, c)
		}
		if !dup && c != "" {
			p.Tags = append(p.Tags, c)
			if len(p.Categories) < 6 {
				p.Categories = append(p.Categories, c)
			}
		}
	}
	if len(p.Links) == 0 { // not listed: the links the token's own record gives
		from := "the token's record on GeckoTerminal"
		for _, w := range at.Websites {
			if u := httpURL(w); u != "" {
				p.Links = append(p.Links, PLink{"website", "Website", u, from})
			}
		}
		if at.Twitter != "" {
			p.Links = append(p.Links, PLink{"x", "X", "https://x.com/" + at.Twitter, from})
		}
		if at.Telegram != "" {
			p.Links = append(p.Links, PLink{"telegram", "Telegram", "https://t.me/" + at.Telegram, from})
		}
		if u := httpURL(at.Discord); u != "" {
			p.Links = append(p.Links, PLink{"discord", "Discord", u, from})
		}
	}
	return nil
}

func yesNo(raw json.RawMessage) string {
	s := strings.ToLower(strings.Trim(strings.TrimSpace(string(raw)), `"`))
	switch s {
	case "no", "false":
		return "no"
	case "yes", "true":
		return "yes"
	}
	return "unknown"
}

// pools reads the coin's trading pools, largest by money first.
func (g *Gatherer) pools(ctx context.Context, p *Pack) error {
	a, err := g.get(ctx, "/onchain/networks/{network}/tokens/{token_address}/pools", "/api/v3/onchain/networks/solana/tokens/"+p.Mint+"/pools", url.Values{"page": {"1"}})
	if err != nil {
		return err
	}
	var body struct {
		Data []struct {
			Attributes struct {
				Address string                     `json:"address"`
				Name    string                     `json:"name"`
				Created string                     `json:"pool_created_at"`
				Reserve json.RawMessage            `json:"reserve_in_usd"`
				Price   json.RawMessage            `json:"token_price_usd"`
				Base    json.RawMessage            `json:"base_token_price_usd"`
				Cap     json.RawMessage            `json:"market_cap_usd"`
				FDV     json.RawMessage            `json:"fdv_usd"`
				Volume  map[string]json.RawMessage `json:"volume_usd"`
				Tx      map[string]struct {
					Buys, Sells int
					Traders     int `json:"unique_traders"`
				} `json:"transactions"`
			} `json:"attributes"`
			Relationships struct {
				Base struct{ Data struct{ ID string } } `json:"base_token"`
				Dex  struct{ Data struct{ ID string } } `json:"dex"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return err
	}
	for _, d := range body.Data {
		at := d.Attributes
		pl := Pool{Address: at.Address, Dex: dexName(d.Relationships.Dex.Data.ID), Pair: at.Name, MoneyUSD: nump(at.Reserve), Volume24h: nump(at.Volume["h24"]),
			Trades24h: at.Tx["h24"].Buys + at.Tx["h24"].Sells, Traders24: at.Tx["h24"].Traders, OpenedAt: at.Created, MarketCap: nump(at.Cap), FDV: nump(at.FDV)}
		pl.PriceUSD = nump(at.Price)
		if pl.PriceUSD == nil && strings.HasSuffix(d.Relationships.Base.Data.ID, p.Mint) {
			pl.PriceUSD = nump(at.Base)
		}
		p.Pools = append(p.Pools, pl)
	}
	sort.SliceStable(p.Pools, func(i, j int) bool { return val(p.Pools[i].MoneyUSD) > val(p.Pools[j].MoneyUSD) })
	p.PoolsAt = &Stamp{gtName, "https://www.geckoterminal.com/solana/tokens/" + p.Mint, a.FetchedAt}
	return nil
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

var dexNames = map[string]string{"raydium": "Raydium", "raydium-clmm": "Raydium", "raydium-cpmm": "Raydium", "raydium-launchlab": "Raydium LaunchLab",
	"orca": "Orca", "meteora": "Meteora", "meteora-dlmm": "Meteora", "meteora-damm-v2": "Meteora", "meteora-dbc": "Meteora", "pumpswap": "PumpSwap", "pump-fun": "pump.fun",
	"lifinity": "Lifinity", "phoenix": "Phoenix", "openbook": "OpenBook", "fluxbeam": "FluxBeam", "saber": "Saber", "pancakeswap-v3-solana": "PancakeSwap",
	"byreal": "Byreal", "manifest": "Manifest", "solfi": "SolFi", "humidifi": "HumidiFi", "tessera-v": "Tessera", "zerofi": "ZeroFi", "goonfi": "GoonFi", "moonshot": "Moonshot", "letsbonk": "LetsBonk"}

func dexName(id string) string {
	if n, ok := dexNames[id]; ok {
		return n
	}
	parts := strings.Split(strings.ReplaceAll(id, "_", "-"), "-")
	for i, w := range parts {
		if w != "" {
			parts[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(parts, " ")
}

// top reads the 20 largest wallets.
func (g *Gatherer) top(ctx context.Context, p *Pack) error {
	a, err := g.get(ctx, "/onchain/networks/{network}/tokens/{address}/top_holders", "/api/v3/onchain/networks/solana/tokens/"+p.Mint+"/top_holders", url.Values{"holders": {"20"}})
	if err != nil {
		return err
	}
	var body struct {
		Data struct {
			Attributes struct {
				Holders []struct {
					Rank    int             `json:"rank"`
					Address string          `json:"address"`
					Label   *string         `json:"label"`
					Pct     json.RawMessage `json:"percentage"`
				} `json:"holders"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return err
	}
	for _, h := range body.Data.Attributes.Holders {
		v, ok := num(h.Pct)
		if !ok || h.Address == "" {
			continue
		}
		hd := Holder{Rank: h.Rank, Address: h.Address, Share: v}
		if h.Label != nil && !strings.HasPrefix(*h.Label, "Wallet ") { // "Wallet 3" names nobody
			hd.Label = *h.Label
			if strings.EqualFold(hd.Label, "LP") || strings.EqualFold(hd.Label, "Liquidity Pool") {
				hd.Label = "Trading pool"
			}
		}
		p.Top = append(p.Top, hd)
	}
	if len(p.Top) == 0 {
		return errors.New("no holders")
	}
	p.TopAt = &Stamp{gtName, "https://solscan.io/token/" + p.Mint + "#holders", a.FetchedAt}
	return nil
}

// holderTrend reads the count of wallets that hold the coin, by day, over
// 30 days.
func (g *Gatherer) holderTrend(ctx context.Context, p *Pack) error {
	a, err := g.get(ctx, "/onchain/networks/{network}/tokens/{address}/holders_chart", "/api/v3/onchain/networks/solana/tokens/"+p.Mint+"/holders_chart", url.Values{"days": {"30"}})
	if err != nil {
		return err
	}
	var body struct {
		Data struct {
			Attributes struct {
				List [][]json.RawMessage `json:"token_holders_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return err
	}
	for _, row := range body.Data.Attributes.List {
		if len(row) < 2 {
			continue
		}
		var day string
		v, ok := num(row[1])
		if json.Unmarshal(row[0], &day) != nil || !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339, day)
		if err != nil {
			continue
		}
		p.Holders = append(p.Holders, Point{at.UTC(), v})
	}
	sort.Slice(p.Holders, func(i, j int) bool { return p.Holders[i].At.Before(p.Holders[j].At) })
	return nil
}

const (
	tokenProgram = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	token22      = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
)

// extensionWords names the Token-2022 extensions a holder should know of.
var extensionWords = map[string]string{
	"transferFeeConfig":        "A fee is taken on every transfer",
	"permanentDelegate":        "One address can move or burn anyone's holding",
	"transferHook":             "A program runs on every transfer and can refuse it",
	"defaultAccountState":      "New holdings can start frozen",
	"nonTransferable":          "Cannot be transferred",
	"confidentialTransferMint": "Amounts can be hidden",
	"interestBearingConfig":    "Shows a balance that grows with interest",
	"pausableConfig":           "Transfers can be paused",
	"mintCloseAuthority":       "The coin's account can be closed",
}

// chain reads the mint account from Solana: the program that owns it, its
// supply, who may make more or freeze, and Token-2022 extensions.
func (g *Gatherer) chain(ctx context.Context, p *Pack) error {
	rpc := ""
	if g.RPC != nil {
		rpc = g.RPC()
	}
	if rpc == "" {
		return errors.New("no rpc")
	}
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "getAccountInfo",
		"params": []any{p.Mint, map[string]any{"encoding": "jsonParsed", "commitment": "finalized"}}})
	var out struct {
		Result struct {
			Value *struct {
				Owner string `json:"owner"`
				Data  struct {
					Parsed struct {
						Info struct {
							Decimals        int     `json:"decimals"`
							Supply          string  `json:"supply"`
							MintAuthority   *string `json:"mintAuthority"`
							FreezeAuthority *string `json:"freezeAuthority"`
							Extensions      []struct {
								Extension string          `json:"extension"`
								State     json.RawMessage `json:"state"`
							} `json:"extensions"`
						} `json:"info"`
					} `json:"parsed"`
				} `json:"data"`
			} `json:"value"`
		} `json:"result"`
	}
	if err := g.post(ctx, rpc, req, &out); err != nil {
		return errors.New("no answer from Solana")
	}
	v := out.Result.Value
	if v == nil {
		return errors.New("no mint account")
	}
	in := v.Data.Parsed.Info
	c := &Chain{Stamp: Stamp{"Solana", "https://solscan.io/token/" + p.Mint, g.clock()}, Decimals: in.Decimals, Extensions: []string{}}
	switch v.Owner {
	case tokenProgram:
		c.Program = "Token"
	case token22:
		c.Program = "Token-2022"
	default:
		return errors.New("not a token mint")
	}
	if raw, err := strconv.ParseFloat(in.Supply, 64); err == nil {
		c.Supply = raw
		for i := 0; i < in.Decimals; i++ {
			c.Supply /= 10
		}
	}
	if in.MintAuthority != nil {
		c.MintAuthority = *in.MintAuthority
	}
	if in.FreezeAuthority != nil {
		c.FreezeAuthority = *in.FreezeAuthority
	}
	for _, e := range in.Extensions {
		w, ok := extensionWords[e.Extension]
		if !ok {
			continue
		}
		if e.Extension == "transferFeeConfig" {
			var st struct {
				Newer struct {
					BP int `json:"transferFeeBasisPoints"`
				} `json:"newerTransferFee"`
			}
			if json.Unmarshal(e.State, &st) == nil {
				if st.Newer.BP == 0 {
					continue // a fee of nothing is not worth a line
				}
				w = fmt.Sprintf("A fee of %s%% is taken on every transfer", strconv.FormatFloat(float64(st.Newer.BP)/100, 'f', -1, 64))
			}
		}
		c.Extensions = append(c.Extensions, w)
	}
	p.Chain = c
	return nil
}

func (g *Gatherer) post(ctx context.Context, u string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client().Do(req)
	if err != nil {
		return errors.New("no answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

func (g *Gatherer) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := g.client().Do(req)
	if err != nil {
		return errors.New("no answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

// llama reads a protocol's fees and revenue from DefiLlama, which keys its
// protocols by the coin's CoinGecko id. A coin that is no protocol there
// simply has none; that is not a gap.
func (g *Gatherer) llama(ctx context.Context, p *Pack) {
	slug := llamaSlug(p)
	if slug == "" {
		return
	}
	type sum struct {
		GeckoID  string   `json:"gecko_id"`
		Slug     string   `json:"slug"`
		Total24h *float64 `json:"total24h"`
		Total30d *float64 `json:"total30d"`
	}
	read := func(kind string) *sum {
		var s sum
		u := "https://api.llama.fi/summary/fees/" + url.PathEscape(slug) + "?dataType=" + kind + "&excludeTotalDataChart=true&excludeTotalDataChartBreakdown=true"
		if g.getJSON(ctx, u, &s) != nil || s.GeckoID != p.CoinID {
			return nil // another protocol with a like name is not this coin's
		}
		return &s
	}
	fees := read("dailyFees")
	if fees == nil {
		return
	}
	l := &Llama{Stamp: Stamp{"DefiLlama", "https://defillama.com/protocol/" + slug, g.clock()}, Slug: slug, TVL: p.Market.TVL, Fees24h: fees.Total24h, Fees30d: fees.Total30d}
	if rev := read("dailyRevenue"); rev != nil {
		l.Revenue30d = rev.Total30d
	}
	p.Llama = l
}

// llamaSlug guesses the protocol's DefiLlama name from the coin's own:
// "Jupiter" -> jupiter. The answer is checked against the coin's CoinGecko
// id before it is used.
func llamaSlug(p *Pack) string {
	n := strings.ToLower(strings.TrimSpace(p.Name))
	var b strings.Builder
	for _, r := range n {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// labelHolders names a large wallet that is one of the coin's pools.
func (g *Gatherer) labelHolders(p *Pack) {
	pool := map[string]string{}
	for _, pl := range p.Pools {
		pool[pl.Address] = pl.Dex + " pool"
	}
	for i, h := range p.Top {
		if h.Label == "" {
			p.Top[i].Label = pool[h.Address]
		}
	}
}

// Chart reads the coin's price history: 90 days by the hour and the last
// day in finer steps (two CoinGecko calls), and SOL's own 30 days (one
// call, kept by the caller across coins).
func (g *Gatherer) Chart(ctx context.Context, mint, coinID string) (*Chart, error) {
	c := &Chart{At: g.clock(), Source: cgName, Series: map[string][][2]float64{}, Volume: map[string][][2]float64{}}
	if coinID != "" {
		long, vol, err := g.marketChart(ctx, coinID, 90)
		if err != nil {
			return nil, err
		}
		c.cut(long, vol)
		if day, dvol, err := g.marketChart(ctx, coinID, 1); err == nil && len(day) > 2 {
			c.Series["24h"], c.Volume["24h"] = day, thin(dvol, 48)
		}
		return c, nil
	}
	c.Source = gtName
	hours, hv, err := g.ohlcv(ctx, mint, "hour", 720)
	if err != nil {
		return nil, err
	}
	days, dv, _ := g.ohlcv(ctx, mint, "day", 90)
	now := float64(g.clock().UnixMilli())
	c.Series["24h"], c.Volume["24h"] = since(hours, now, 1), since(hv, now, 1)
	c.Series["7d"], c.Volume["7d"] = since(hours, now, 7), since(hv, now, 7)
	c.Series["30d"], c.Volume["30d"] = since(hours, now, 30), bucket(since(hv, now, 30), 24)
	if len(days) > 31 {
		c.Series["90d"], c.Volume["90d"] = days, dv
	}
	c.clean()
	return c, nil
}

// cut splits 90 days of hourly points into the page's ranges.
func (c *Chart) cut(long, vol [][2]float64) {
	if len(long) == 0 {
		return
	}
	now := long[len(long)-1][0]
	c.Series["24h"] = since(long, now, 1)
	c.Series["7d"] = since(long, now, 7)
	c.Series["30d"] = thin(since(long, now, 30), 360)
	first := long[0][0]
	if now-first > 31*24*3600*1000 {
		c.Series["90d"] = thin(long, 360)
	}
	// CoinGecko's volume points are rolling 24-hour totals: one a day is the day's volume
	c.Volume["7d"] = daily(since(vol, now, 7))
	c.Volume["30d"] = daily(since(vol, now, 30))
	if _, ok := c.Series["90d"]; ok {
		c.Volume["90d"] = daily(vol)
	}
	c.clean()
}

func (c *Chart) clean() {
	for k, s := range c.Series {
		if len(s) < 3 {
			delete(c.Series, k)
			delete(c.Volume, k)
		}
	}
	for k, v := range c.Volume {
		if v == nil {
			c.Volume[k] = [][2]float64{}
		}
	}
}

func since(s [][2]float64, now float64, days int) [][2]float64 {
	from := now - float64(days)*24*3600*1000
	i := sort.Search(len(s), func(i int) bool { return s[i][0] >= from })
	return s[i:]
}

// thin keeps at most n points, evenly, always the last.
func thin(s [][2]float64, n int) [][2]float64 {
	if len(s) <= n || n < 2 {
		return s
	}
	out := make([][2]float64, 0, n)
	step := float64(len(s)-1) / float64(n-1)
	for i := 0; i < n; i++ {
		out = append(out, s[int(float64(i)*step+0.5)])
	}
	return out
}

// daily keeps the last point of each UTC day.
func daily(s [][2]float64) [][2]float64 {
	out := [][2]float64{}
	for _, p := range s {
		day := int64(p[0]) / 86400000
		if n := len(out); n > 0 && int64(out[n-1][0])/86400000 == day {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

// bucket sums every n points into one.
func bucket(s [][2]float64, n int) [][2]float64 {
	out := [][2]float64{}
	for i := 0; i < len(s); i += n {
		var sum float64
		j := i
		for ; j < len(s) && j < i+n; j++ {
			sum += s[j][1]
		}
		out = append(out, [2]float64{s[j-1][0], sum})
	}
	return out
}

func (g *Gatherer) marketChart(ctx context.Context, coinID string, days int) (prices, volumes [][2]float64, err error) {
	a, err := g.get(ctx, "/coins/{id}/market_chart", "/api/v3/coins/"+coinID+"/market_chart", url.Values{"vs_currency": {"usd"}, "days": {strconv.Itoa(days)}})
	if err != nil {
		return nil, nil, err
	}
	var body struct {
		Prices  [][2]float64 `json:"prices"`
		Volumes [][2]float64 `json:"total_volumes"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, nil, err
	}
	return body.Prices, body.Volumes, nil
}

func (g *Gatherer) ohlcv(ctx context.Context, mint, step string, limit int) (prices, volumes [][2]float64, err error) {
	a, err := g.get(ctx, "/onchain/networks/{network}/tokens/{token_address}/ohlcv/{timeframe}", "/api/v3/onchain/networks/solana/tokens/"+mint+"/ohlcv/"+step,
		url.Values{"aggregate": {"1"}, "limit": {strconv.Itoa(limit)}})
	if err != nil {
		return nil, nil, err
	}
	var body struct {
		Data struct {
			Attributes struct {
				List [][]float64 `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, nil, err
	}
	for _, r := range body.Data.Attributes.List {
		if len(r) < 6 {
			continue
		}
		prices = append(prices, [2]float64{r[0] * 1000, r[4]})
		volumes = append(volumes, [2]float64{r[0] * 1000, r[5]})
	}
	sort.Slice(prices, func(i, j int) bool { return prices[i][0] < prices[j][0] })
	sort.Slice(volumes, func(i, j int) bool { return volumes[i][0] < volumes[j][0] })
	if len(prices) < 3 {
		return nil, nil, errors.New("no price history")
	}
	return prices, volumes, nil
}

// change is the percent move of a series from days ago to its end; ok
// false when the series does not reach that far back.
func change(s [][2]float64, days float64) (float64, bool) {
	if len(s) < 2 {
		return 0, false
	}
	last := s[len(s)-1]
	from := last[0] - days*24*3600*1000
	if s[0][0] > from+days*24*3600*1000*0.08 { // the series starts well after the range does
		return 0, false
	}
	i := sort.Search(len(s), func(i int) bool { return s[i][0] >= from })
	if i >= len(s) || s[i][1] == 0 {
		return 0, false
	}
	return (last[1]/s[i][1] - 1) * 100, true
}

// Programs whose accounts hold coins for a stated purpose.
var holderPrograms = map[string]string{
	"LocpQgucEQHbqNABEYvBvwoxCPsSbG91A1QaQhQQqjn": "Lock contract (Jupiter Lock)",
	"strmRqUCoQUgGUan5YhzUZa6KqdzwX5L6FpUxfmKg5m": "Vesting contract (Streamflow)",
}

const systemProgram = "11111111111111111111111111111111"

// who labels the largest holders the source did not name, from Solana
// itself: an address owned by a program is a contract's account (a lock, a
// pool, a vault), not a person's wallet. One call for all of them. A
// wallet a person holds stays unnamed: Mandate does not guess who it is.
func (g *Gatherer) who(ctx context.Context, p *Pack) {
	rpc := ""
	if g.RPC != nil {
		rpc = g.RPC()
	}
	var ask []string
	var at []int
	for i, h := range p.Top {
		if h.Label == "" && h.Address != "" {
			ask, at = append(ask, h.Address), append(at, i)
		}
	}
	if rpc == "" || len(ask) == 0 {
		return
	}
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "getMultipleAccounts",
		"params": []any{ask, map[string]any{"encoding": "base64", "commitment": "finalized", "dataSlice": map[string]int{"offset": 0, "length": 0}}}})
	var out struct {
		Result struct {
			Value []*struct {
				Owner      string `json:"owner"`
				Executable bool   `json:"executable"`
			} `json:"value"`
		} `json:"result"`
	}
	if g.post(ctx, rpc, req, &out) != nil || len(out.Result.Value) != len(ask) {
		return
	}
	for k, v := range out.Result.Value {
		if v == nil {
			continue
		}
		switch v.Owner {
		case systemProgram, tokenProgram, token22, "":
			continue
		}
		label := holderPrograms[v.Owner]
		if label == "" {
			label = "A contract's account, not a personal wallet"
		}
		p.Top[at[k]].Label = label
	}
}
