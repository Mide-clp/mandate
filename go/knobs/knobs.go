// copy-lint-ignore-file: harness settings and alerts carried in the platform; no Long Tail app shows these words.

// Package knobs is the registry of every typed setting the operator can
// change that is not a table of its own: what it is called in plain words,
// its type, its limits, its default and who reads it. Each value lives as a
// row in `settings`; a missing row reads as the default. Readers call the
// typed getters at the moment they need the value, so a change applies on
// the next tick or job without a restart.
package knobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Kind is the value's type on the wire.
type Kind string

const (
	Number  Kind = "number"  // a float
	Integer Kind = "integer" // a whole number
	Boolean Kind = "boolean"
	Text    Kind = "text"
	Choice  Kind = "choice" // one of Options
	List    Kind = "list"   // strings; with Options, each must be one of them
	Clock   Kind = "time"   // "HH:MM", or "" for off when Optional
	Object  Kind = "json"   // validated by Check
)

// Option is one allowed value and how the page names it.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Knob is one setting.
type Knob struct {
	Key      string   `json:"key"`
	Section  string   `json:"section"`
	Label    string   `json:"label"`
	Help     string   `json:"help"`
	Kind     Kind     `json:"kind"`
	Default  any      `json:"default"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Options  []Option `json:"options,omitempty"`
	Optional bool     `json:"optional,omitempty"` // a Clock or Text that may be empty
	MinItems int      `json:"min_items,omitempty"`
	ReadBy   string   `json:"read_by"`
	Money    bool     `json:"money,omitempty"` // the page asks for a second confirmation
	// Env names the environment variable whose value seeds the row on the
	// first start of the process that reads it; after that the row wins.
	Env   string                             `json:"env,omitempty"`
	Check func(json.RawMessage) (any, error) `json:"-"`
}

func f(v float64) *float64 { return &v }

// Sections in page order, with their plain titles.
var Sections = []Option{
	{"research", "Research behaviour"},
	{"discovery", "Finding coins"},
	{"themes", "Themes"},
	{"deciding", "Waiting on you"},
	{"lead", "Lead agent"},
	{"asks", "Asking about an asset"},
	{"portfolio", "Portfolio and watchlist"},
	{"rhythm", "Time and schedules"},
	{"alerts", "Alerts"},
	{"money", "Money checks"},
	{"housekeeping", "Housekeeping"},
	{"console", "The console itself"},
}

// Researchers that can be switched off; Scout, Contrarian and Synthesis
// always run because a case is not finished without them.
var Researchers = []Option{
	{"project", "Project"}, {"social", "Social"}, {"narrative", "Narrative"}, {"onchain", "On-chain"},
}

// Agents is every role a research case can use.
var Agents = []string{"scout", "project", "social", "narrative", "onchain", "contrarian", "synthesis"}

// Chains the DexScreener feed understands.
var Chains = []Option{
	{"solana", "Solana"}, {"ethereum", "Ethereum"}, {"base", "Base"}, {"bsc", "BNB Chain"}, {"arbitrum", "Arbitrum"},
	{"polygon", "Polygon"}, {"avalanche", "Avalanche"}, {"sui", "Sui"}, {"ton", "TON"}, {"robinhood", "Robinhood Chain"},
}

// GeckoNetworks are the GeckoTerminal networks the feed may read (its ids;
// "robinhood" is Robinhood Chain, listed by GeckoTerminal on 12 Oct 2026).
var GeckoNetworks = []Option{
	{"eth", "Ethereum"}, {"base", "Base"}, {"arbitrum", "Arbitrum"}, {"solana", "Solana"}, {"robinhood", "Robinhood Chain"},
	{"bsc", "BNB Chain"}, {"polygon_pos", "Polygon"}, {"avax", "Avalanche"}, {"sui-network", "Sui"}, {"ton", "TON"},
}

// AlertEvents are the events that can send an alert.
var AlertEvents = []Option{
	{"provider_paused", "An AI service paused"}, {"budget_threshold", "A budget warning crossed"},
	{"thesis_broken", "A thesis broke"}, {"price_move", "A big price move"},
	{"theme_status", "A theme weakened or was invalidated"}, {"theme_new", "A new theme was proposed"},
	{"portfolio_review", "The daily portfolio review finished"},
}

// Registry is every knob, in page order within each section.
var Registry = []Knob{
	// Research behaviour
	{Key: "ai_fallback", Section: "research", Label: "Move to another AI service when one reaches its cap", Kind: Boolean, Default: true,
		Help:   "When on, a step whose own list in AI models has no service with room (each one off, at its own cap, cooling down or without a key) moves to another AI service that can do it, with its model of the same tier, as long as the daily cap and the stage budget have room. A service you turned off is never used, and a row you turned off for a step keeps its service out of that step. Your own list is always tried first.",
		ReadBy: "worker, before every claim and every model choice; core, Controls, the queue and AI models"},
	{Key: "research_max_turns", Section: "research", Label: "Most steps per AI session", Kind: Integer, Default: 60, Min: f(1), Max: f(500), Unit: "steps",
		Help: "An AI session stops after this many back-and-forth steps, finished or not.", ReadBy: "worker, at the start of every job", Env: "HARNESS_RUN_MAX_TURNS"},
	{Key: "research_wall_seconds", Section: "research", Label: "Longest time per AI session", Kind: Integer, Default: 1200, Min: f(60), Max: f(7200), Unit: "seconds",
		Help: "An AI session is stopped after this long. It never runs past the whole job's time limit (WORKER_WALL_SECONDS, 1200 seconds today), whatever is set here.", ReadBy: "worker, at the start of every job", Env: "HARNESS_RUN_WALL_SECONDS"},
	{Key: "research_allowed_domains", Section: "research", Label: "Websites research may visit", Kind: List, Default: []string{"*"}, MinItems: 1,
		Help:   "One website per line, for example coingecko.com. A star on its own means any public website. Private and internal addresses are always blocked.",
		ReadBy: "worker, at the start of every job", Env: "HARNESS_ALLOWED_DOMAINS", Check: checkDomains},
	{Key: "research_roles", Section: "research", Label: "Researchers on every case", Kind: List, Default: []string{"project", "social", "narrative", "onchain"},
		Options: Researchers, MinItems: 2, Help: "Which researchers argue each case. The Contrarian and Synthesis always run. Fewer researchers is cheaper and thinner.",
		ReadBy: "worker, at the start of every case"},
	{Key: "research_team", Section: "research", Label: "Each researcher's share and limits", Kind: Object, Default: map[string]any{},
		Help:   "Per researcher: share of the session budget, most steps and longest time. Empty means the agent file's own numbers.",
		ReadBy: "worker, at the start of every job", Check: checkTeam},
	{Key: "research_fetch_cap_session", Section: "research", Label: "Most pages per AI session", Kind: Integer, Default: 15, Min: f(1), Max: f(200), Unit: "pages",
		Help: "A researcher may fetch or search at most this many pages in one session; past it, fetches are refused and it writes its report from what it found. Fewer is cheaper and thinner.", ReadBy: "worker, at the start of every job"},
	{Key: "research_fetch_cap_turn", Section: "research", Label: "Most pages per step", Kind: Integer, Default: 3, Min: f(1), Max: f(20), Unit: "pages",
		Help: "A researcher may fetch at most this many pages in one step. Every page read stays in the conversation for the next steps, so a burst of pages is paid for several times.", ReadBy: "worker, at the start of every job"},
	{Key: "research_fetch_chars", Section: "research", Label: "Characters of each page shown", Kind: Integer, Default: 6000, Min: f(1000), Max: f(40000), Unit: "characters",
		Help: "How much of a fetched page the AI reads. The whole page is still saved as a snapshot. 6,000 keeps an API answer or a docs page's opening; long pages lose their tail.", ReadBy: "worker, at the start of every job"},
	{Key: "research_no_data_turns", Section: "research", Label: "Steps before giving up on no data", Kind: Integer, Default: 4, Min: f(1), Max: f(60), Unit: "steps",
		Help: "A researcher that has recorded no evidence after this many steps stops and reports \"no usable data\" with what it tried, instead of spending the rest of its budget.", ReadBy: "worker, at the start of every job"},
	{Key: "workflow_gate_hours", Section: "research", Label: "Time to answer a workflow's question", Kind: Integer, Default: 48, Min: f(1), Max: f(24 * 30), Unit: "hours",
		Help: "A self-improvement workflow waiting on your approval gives up after this long.", ReadBy: "core workflow driver"},
	{Key: "improve_weekly_budget_usd", Section: "research", Label: "Weekly budget for self-improvement", Kind: Number, Default: 25, Min: f(0), Max: f(10000), Unit: "USD", Money: true,
		Help: "The improve workflow stops starting runs once a week's spend reaches this.", ReadBy: "core workflow driver"},
	{Key: "rerearch_enabled", Section: "research", Label: "Research watched coins again", Kind: Boolean, Default: false,
		Help: "When on, a watched coin is researched again when one of its thesis conditions breaks or its facts change materially, never more often than the gap and the daily limit below. Research costs money: it needs an AI service on.", ReadBy: "core, re-research trigger, every 30 minutes"},
	{Key: "rerearch_min_gap_hours", Section: "research", Label: "Wait before researching a coin again", Kind: Integer, Default: 72, Min: f(1), Max: f(24 * 90), Unit: "hours",
		Help: "The shortest gap between two cases on the same coin.", ReadBy: "core, re-research trigger"},
	{Key: "rerearch_daily_cap", Section: "research", Label: "Most re-researched coins a day", Kind: Integer, Default: 3, Min: f(0), Max: f(50), Unit: "coins",
		Help: "The re-research trigger starts at most this many cases a day (UTC). 0 starts none.", ReadBy: "core, re-research trigger"},

	// Finding coins
	{Key: "feeds_enabled", Section: "discovery", Label: "Look for new coins", Kind: Boolean, Default: true,
		Help: "The master switch for every feed below. The same switch as Find new in Controls; the safety check and the Scout have their own there.", ReadBy: "core feed loops, every tick", Env: "FEEDS_ENABLED"},
	{Key: "feed_dexscreener_enabled", Section: "discovery", Label: "DexScreener", Kind: Boolean, Default: true, Help: "Paid token profiles and boosts, above floors.", ReadBy: "core feed loop"},
	{Key: "feed_dexscreener_minutes", Section: "discovery", Label: "Check DexScreener every", Kind: Integer, Default: 10, Min: f(2), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_coingecko_enabled", Section: "discovery", Label: "CoinGecko", Kind: Boolean, Default: true, Help: "Trending searches.", ReadBy: "core feed loop"},
	{Key: "feed_coingecko_minutes", Section: "discovery", Label: "Check CoinGecko every", Kind: Integer, Default: 30, Min: f(5), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_defillama_enabled", Section: "discovery", Label: "DefiLlama new listings", Kind: Boolean, Default: true, Help: "Newly listed protocols and the biggest rises in money locked.", ReadBy: "core feed loop"},
	{Key: "feed_defillama_minutes", Section: "discovery", Label: "Check DefiLlama every", Kind: Integer, Default: 60, Min: f(10), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_dexscreener_min_liquidity_usd", Section: "discovery", Label: "DexScreener: least money in its pool", Kind: Number, Default: 50000, Min: f(0), Max: f(1e9), Unit: "USD",
		Help: "A paid DexScreener listing is kept only when its best pool holds at least this much. 0 keeps every one.", ReadBy: "core feed loop"},
	{Key: "feed_dexscreener_min_volume_usd", Section: "discovery", Label: "DexScreener: least trading in 24 hours", Kind: Number, Default: 50000, Min: f(0), Max: f(1e10), Unit: "USD",
		Help: "A paid DexScreener listing is kept only when its best pool traded at least this much in the last 24 hours. 0 keeps every one.", ReadBy: "core feed loop"},
	{Key: "feed_dexscreener_daily_cap", Section: "discovery", Label: "DexScreener: most new finds a day", Kind: Integer, Default: 20, Min: f(0), Max: f(1000), Unit: "finds",
		Help: "Paid listings are mostly memecoins. Past this many new finds in a day (UTC), DexScreener only updates the ones already found. 0 takes none.", ReadBy: "core feed loop"},
	{Key: "feed_defillama_fees_enabled", Section: "discovery", Label: "DefiLlama fee growth", Kind: Boolean, Default: true, Help: "Protocols whose fees grew strongly this week.", ReadBy: "core feed loop"},
	{Key: "feed_defillama_fees_minutes", Section: "discovery", Label: "Check DefiLlama fees every", Kind: Integer, Default: 360, Min: f(60), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_defillama_fees_min_usd", Section: "discovery", Label: "Fee growth: least fees in 7 days", Kind: Number, Default: 50000, Min: f(0), Max: f(1e10), Unit: "USD",
		Help: "A protocol counts only when it earned at least this much in fees over the last 7 days.", ReadBy: "core feed loop"},
	{Key: "feed_defillama_fees_min_growth_pct", Section: "discovery", Label: "Fee growth: least rise on the week before", Kind: Number, Default: 50, Min: f(0), Max: f(10000), Unit: "%",
		Help: "This week's fees must be at least this much above the week before's.", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_enabled", Section: "discovery", Label: "GeckoTerminal trending pools", Kind: Boolean, Default: true, Help: "Pools trending on chosen networks, above floors. Free, no key.", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_minutes", Section: "discovery", Label: "Check GeckoTerminal every", Kind: Integer, Default: 30, Min: f(10), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_networks", Section: "discovery", Label: "GeckoTerminal networks", Kind: List, Default: []string{"eth", "base", "arbitrum", "solana", "robinhood"}, Options: GeckoNetworks, MinItems: 1,
		Help: "One call per network each check, spaced 4 seconds apart to stay well under GeckoTerminal's free limit.", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_min_volume_usd", Section: "discovery", Label: "GeckoTerminal: least trading in 24 hours", Kind: Number, Default: 250000, Min: f(0), Max: f(1e10), Unit: "USD", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_min_liquidity_usd", Section: "discovery", Label: "GeckoTerminal: least money in the pool", Kind: Number, Default: 50000, Min: f(0), Max: f(1e10), Unit: "USD", ReadBy: "core feed loop"},
	{Key: "feed_geckoterminal_min_age_hours", Section: "discovery", Label: "GeckoTerminal: youngest pool kept", Kind: Integer, Default: 24, Min: f(0), Max: f(24 * 365), Unit: "hours",
		Help: "Pools younger than this are skipped: most rugs happen in the first day.", ReadBy: "core feed loop"},
	{Key: "feed_exchange_listings_enabled", Section: "discovery", Label: "New exchange listings", Kind: Boolean, Default: true, Help: "Coins newly listed on Binance, Coinbase or OKX.", ReadBy: "core feed loop"},
	{Key: "feed_exchange_listings_minutes", Section: "discovery", Label: "Check exchange listings every", Kind: Integer, Default: 1440, Min: f(60), Max: f(10080), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_coingecko_categories_enabled", Section: "discovery", Label: "CoinGecko categories", Kind: Boolean, Default: true, Help: "A daily snapshot of every category, and the category tags labels use.", ReadBy: "core feed loop"},
	{Key: "feed_coingecko_categories_minutes", Section: "discovery", Label: "Snapshot CoinGecko categories every", Kind: Integer, Default: 1440, Min: f(360), Max: f(10080), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "feed_mispricing_enabled", Section: "discovery", Label: "Price away from its valuation", Kind: Boolean, Default: false,
		Help: "Known coins whose price today sits outside the fair value range of their latest report. Reads only the harness's own data.", ReadBy: "core feed loop"},
	{Key: "feed_mispricing_minutes", Section: "discovery", Label: "Check valuations every", Kind: Integer, Default: 360, Min: f(30), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "discovery_chains", Section: "discovery", Label: "Chains to watch", Kind: List, Default: []string{}, Options: Chains,
		Help: "Only new tokens on these chains are kept. None ticked means every chain.", ReadBy: "core feed loops"},
	{Key: "fact_pack_daily_cap", Section: "discovery", Label: "Most fact packs a day", Kind: Integer, Default: 40, Min: f(0), Max: f(1000), Unit: "packs",
		Help: "The nightly sweep builds at most this many fact packs, stalest first.", ReadBy: "core nightly schedule"},

	// Themes (docs/plan/themes.md; the operator's decisions of 12 Oct 2026)
	{Key: "themes_enabled", Section: "themes", Label: "Look for themes", Kind: Boolean, Default: false,
		Help:   "Once a day the harness looks for several coins moving together against BTC for one reason (no AI), drafts a name and a thesis for the strongest few on the cheap model, and sends their coins on to the safety check. The same switch as Themes in Controls.",
		ReadBy: "core theme scan and theme feed; worker, before every theme draft"},
	{Key: "themes_daily_ai_cap", Section: "themes", Label: "Most theme drafts a day", Kind: Integer, Default: 3, Min: f(0), Max: f(20), Unit: "drafts",
		Help: "Each draft is one cheap AI call naming a theme and its thesis. 0 drafts none (themes are still detected).", ReadBy: "core theme scan; worker theme draft"},
	{Key: "feed_theme_enabled", Section: "themes", Label: "Send theme coins to the safety check", Kind: Boolean, Default: true,
		Help: "A theme's leader, catch-up coins and picks and shovels become new finds, then wait for your sign-off like any other.", ReadBy: "core feed loop"},
	{Key: "feed_theme_minutes", Section: "themes", Label: "Check theme coins every", Kind: Integer, Default: 360, Min: f(30), Max: f(1440), Unit: "minutes", ReadBy: "core feed loop"},
	{Key: "themes_max_members_to_signoff", Section: "themes", Label: "Catch-up coins per theme a week", Kind: Integer, Default: 5, Min: f(0), Max: f(50), Unit: "coins",
		Help: "So one theme cannot flood Waiting for your sign-off.", ReadBy: "core theme feed"},
	{Key: "themes_leader_rel_btc_pct", Section: "themes", Label: "Leader: least rise against BTC in 30 days", Kind: Number, Default: 30, Min: f(5), Max: f(1000), Unit: "%",
		Help: "A coin this far ahead of BTC over 30 days, with the volume and size below, is a leader breakout: the early signal.", ReadBy: "core theme scan"},
	{Key: "themes_leader_volume_ratio", Section: "themes", Label: "Leader: least volume against its month", Kind: Number, Default: 1.5, Min: f(1), Max: f(20), Unit: "x",
		Help: "The last 7 days' average volume over the last 30 days'.", ReadBy: "core theme scan"},
	{Key: "themes_leader_min_mcap_usd", Section: "themes", Label: "Leader: smallest market cap", Kind: Number, Default: 1e9, Min: f(0), Max: f(1e13), Unit: "USD",
		Help: "Small coins spike on a theme and fade; they are catch-up candidates, never the trigger.", ReadBy: "core theme scan"},
	{Key: "themes_breadth_median_pct", Section: "themes", Label: "Breadth: least median rise against BTC", Kind: Number, Default: 20, Min: f(0), Max: f(1000), Unit: "%",
		Help: "The confirmation signal: the median member's 30 day rise against BTC, with at least half the members up 10%.", ReadBy: "core theme scan"},
	{Key: "themes_category_share_pct", Section: "themes", Label: "Category: least rise in market share", Kind: Number, Default: 25, Min: f(0), Max: f(1000), Unit: "%",
		Help: "A category's share of the whole market up this much in 30 days, with volume up 1.5 times. Needs 30 days of the harness's own snapshots.", ReadBy: "core theme scan"},
	// Stock themes (13 Oct 2026): the same stage, measured against SPY.
	{Key: "themes_stock_etf_rel_spy_pct", Section: "themes", Label: "Stocks: least ETF rise against SPY in 30 days", Kind: Number, Default: 10, Min: f(1), Max: f(200), Unit: "%",
		Help: "A sector or thematic ETF this far ahead of SPY over 30 days, on the volume below, is an ETF breakout. A technology ETF must also be ahead of QQQ.", ReadBy: "core theme scan"},
	{Key: "themes_stock_etf_volume_ratio", Section: "themes", Label: "Stocks: least ETF volume against its month", Kind: Number, Default: 1.3, Min: f(1), Max: f(10), Unit: "x",
		Help: "The ETF's dollar volume, the last 5 trading days' average over the last 21's.", ReadBy: "core theme scan"},
	{Key: "themes_stock_leader_rel_spy_pct", Section: "themes", Label: "Stocks: leader's least rise against SPY in 30 days", Kind: Number, Default: 25, Min: f(5), Max: f(500), Unit: "%",
		Help: "A holding this far ahead of SPY, on 1.5 times its usual volume, above $5, $20M a day traded and the market cap below, leads the theme.", ReadBy: "core theme scan"},
	{Key: "themes_stock_leader_volume_ratio", Section: "themes", Label: "Stocks: leader's least volume against its month", Kind: Number, Default: 1.5, Min: f(1), Max: f(20), Unit: "x",
		ReadBy: "core theme scan"},
	{Key: "themes_stock_leader_min_mcap_usd", Section: "themes", Label: "Stocks: leader's smallest market cap", Kind: Number, Default: 2e9, Min: f(3e8), Max: f(1e13), Unit: "USD",
		Help: "Confirmed from SEC shares outstanding (or the FMP profile), never from Yahoo alone.", ReadBy: "core theme scan"},
	{Key: "themes_stock_breadth_median_pct", Section: "themes", Label: "Stocks: breadth, least median rise against SPY", Kind: Number, Default: 5, Min: f(0), Max: f(200), Unit: "%",
		Help: "The confirmation signal: the median holding this far ahead of SPY over 30 days, with at least half the holdings up as much.", ReadBy: "core theme scan"},
	{Key: "themes_stock_earnings_beat_pct", Section: "themes", Label: "Stocks: earnings beat counted from", Kind: Number, Default: 5, Min: f(0), Max: f(500), Unit: "%",
		Help: "Reported EPS this far above the estimate (FMP's earnings calendar). Three such beats in one ETF's holdings within two weeks, each with the rise below, is an earnings cluster.", ReadBy: "core theme scan"},
	{Key: "themes_stock_earnings_reaction_pct", Section: "themes", Label: "Stocks: least rise against SPY after a beat", Kind: Number, Default: 4, Min: f(0), Max: f(200), Unit: "%",
		Help: "From the close before the report to the close of the session after it.", ReadBy: "core theme scan"},
	{Key: "schedule_themes", Section: "themes", Label: "Look for themes at", Kind: Clock, Default: "20:30",
		Help: "Before the fact packs, so theme theses are checked on that night's numbers.", ReadBy: "core theme scan"},
	// The daily theme review (20 Oct 2026): code only, after the thesis
	// checks; its cheap notes are paid from the Themes budget.
	{Key: "themes_review_enabled", Section: "themes", Label: "Review my themes every day", Kind: Boolean, Default: true,
		Help:   "After the nightly thesis checks, the harness works out in code what changed in each theme (its leader, breadth, strength, volume, conditions and news) and gives it a stage: emerging, building, leading, fading or ended. No AI unless a theme changed enough for a cheap note, at most the number below a day.",
		ReadBy: "core daily theme review"},
	{Key: "themes_review_ai_cap", Section: "themes", Label: "Most theme notes a day", Kind: Integer, Default: 2, Min: f(0), Max: f(10), Unit: "notes",
		Help: "Each note is one cheap AI call saying what changed in a theme and why, from the Themes budget. 0 writes none; the review still runs.", ReadBy: "core daily theme review; worker theme note"},
	{Key: "schedule_theme_review", Section: "themes", Label: "Review my themes at", Kind: Clock, Default: "21:45",
		Help: "After the thesis checks at 21:30, so the review reads that night's conditions.", ReadBy: "core daily theme review"},

	// The lead agent (migration 0060, 22 Oct 2026): once a day it reads the
	// harness's own state and proposes chains of actions; nothing runs until
	// you accept. Off until you switch it on from its page.
	{Key: "lead_enabled", Section: "lead", Label: "Let the lead propose actions", Kind: Boolean, Default: false, Money: true,
		Help:   "Once a day, after the portfolio review, the lead reads what the harness already knows and proposes at most a few chains of actions, each with its reason, evidence and cost. Nothing runs until you accept it on the Lead page. Its own AI call is paid from the Lead budget in Controls ($0.15 a day unless you change it).",
		ReadBy: "core lead pass; worker, before every lead plan"},
	{Key: "lead_max_chains", Section: "lead", Label: "Most chains the lead proposes a day", Kind: Integer, Default: 3, Min: f(0), Max: f(10), Unit: "chains",
		Help: "3 by default, up to 10. Fewer, merged proposals are easier to judge; a higher limit makes its one daily answer longer, still inside the Lead budget. 0 lets it run and propose nothing.", ReadBy: "core lead pass"},
	{Key: "lead_expiry_hours", Section: "lead", Label: "A proposal expires after", Kind: Integer, Default: 48, Min: f(6), Max: f(168), Unit: "hours",
		Help: "An expired proposal is never run; the lead may propose it again with fresh evidence.", ReadBy: "core lead pass and page"},
	{Key: "schedule_lead", Section: "lead", Label: "Let the lead read the day at", Kind: Clock, Default: "22:30",
		Help: "After the daily portfolio review at 22:00, so it reads that night's review.", ReadBy: "core lead pass"},
	{Key: "lead_trust_min_days", Section: "lead", Label: "Track record before a type may be trusted", Kind: Integer, Default: 28, Min: f(7), Max: f(365), Unit: "days",
		Help: "How long a type of proposal must have been made before you may let it accept itself.", ReadBy: "core lead trust panel"},
	{Key: "lead_trust_min_proposals", Section: "lead", Label: "Proposals before a type may be trusted", Kind: Integer, Default: 20, Min: f(5), Max: f(500), Unit: "proposals",
		ReadBy: "core lead trust panel"},
	{Key: "lead_trust_min_accept_pct", Section: "lead", Label: "Acceptance before a type may be trusted", Kind: Number, Default: 85, Min: f(50), Max: f(100), Unit: "%",
		ReadBy: "core lead trust panel"},

	// Ask Harness (migration 0062, 6 Nov 2026): a question you type on an
	// asset's page, answered from stored data and, when you tick it, fresh
	// web research. Off until you switch it on; nothing runs before you
	// press Ask, and what it proposes waits for your Accept or Deny.
	{Key: "asks_enabled", Section: "asks", Label: "Answer my questions about an asset", Kind: Boolean, Default: false, Money: true,
		Help:   "When on, an asset's page takes a question (for example the upside against the downside risk), and one AI call answers it from what we store, with at most two web searches when you tick Fresh web research. Each question is paid from the Asks budget in Controls ($1.00 a day unless you change it) and never costs more than the caps below.",
		ReadBy: "core, before every question is queued; worker, before every answer"},
	{Key: "asks_cap_usd", Section: "asks", Label: "Most one question may cost", Kind: Number, Default: 0.10, Min: f(0.01), Max: f(2), Unit: "USD", Money: true,
		Help: "Without fresh web research. A question waits while the Asks budget has less than this left today.", ReadBy: "core, the cost shown before Ask; worker, before every answer"},
	{Key: "asks_cap_fresh_usd", Section: "asks", Label: "Most one question with fresh web research may cost", Kind: Number, Default: 0.40, Min: f(0.01), Max: f(5), Unit: "USD", Money: true,
		Help: "Web searches are billed per search once the month's free allowance is used, so a fresh question may cost more.", ReadBy: "core, the cost shown before Ask; worker, before every answer"},

	// Waiting on you
	{Key: "deep_dive_signoff", Section: "deciding", Label: "Ask me before each deep dive", Kind: Boolean, Default: true,
		Help:   "When on, a find the Scout rates high waits for your sign-off before its deep dive is queued, so you choose what gets the most expensive research. When off, it is queued at once, as before. Research you start yourself never waits.",
		ReadBy: "worker, at the end of every scout job; core, the sign-off list"},
	{Key: "promote_floor", Section: "deciding", Label: "Score a find needs to ask you", Kind: Integer, Default: 0, Min: f(0), Max: f(100), Unit: "of 100",
		Help: "Finds scoring below this never reach Waiting on you. 0 asks about every find.", ReadBy: "core, Waiting on you"},
	{Key: "drop_below_score", Section: "deciding", Label: "Drop finds scoring below", Kind: Integer, Default: 0, Min: f(0), Max: f(100), Unit: "of 100",
		Help: "Finds below this are dropped without asking. 0 drops nothing.", ReadBy: "core housekeeping, every 10 minutes"},
	{Key: "queue_rows", Section: "deciding", Label: "Rows to show", Kind: Integer, Default: 0, Min: f(0), Max: f(200), Unit: "rows",
		Help: "The most decisions shown at once; the rest wait below a count. 0 shows them all.", ReadBy: "core, Waiting on you"},
	{Key: "later_hours", Section: "deciding", Label: "Not now hides a row for", Kind: Integer, Default: 4, Min: f(1), Max: f(24 * 14), Unit: "hours",
		ReadBy: "core, Not now"},
	{Key: "undo_window_seconds", Section: "deciding", Label: "Time to undo Watch or Reject", Kind: Integer, Default: 7, Min: f(3), Max: f(60), Unit: "seconds",
		ReadBy: "core, undo"},

	// Portfolio and watchlist. Not offered yet: a display currency for the
	// book (the portfolio API answers in USD and the console has no FX
	// conversion of its own).
	{Key: "price_refresh_minutes", Section: "portfolio", Label: "Refresh prices every", Kind: Integer, Default: 30, Min: f(5), Max: f(1440), Unit: "minutes", ReadBy: "core price loop"},
	{Key: "price_manual_cooldown_minutes", Section: "portfolio", Label: "Wait between manual refreshes", Kind: Integer, Default: 5, Min: f(1), Max: f(120), Unit: "minutes", ReadBy: "core price refresh"},
	{Key: "default_portfolio", Section: "portfolio", Label: "Default portfolio", Kind: Text, Default: "", Optional: true,
		Help: "The portfolio name the book opens on. Empty means the first one.", ReadBy: "console, Portfolio screen"},
	{Key: "thesis_stale_days", Section: "portfolio", Label: "Call a thesis out of date after", Kind: Integer, Default: 45, Min: f(7), Max: f(365), Unit: "days",
		Help:   "A thesis this old is marked out of date once newer research exists and the company has filed results since (a 10-Q, a 10-K or an 8-K with results). Newer research that disagrees with it marks it out of date at any age. Nothing is rebuilt or replaced on its own.",
		ReadBy: "core, the thesis block and What needs you"},
	{Key: "dead_token_days", Section: "portfolio", Label: "Drop a coin with no trading for", Kind: Integer, Default: 0, Min: f(0), Max: f(365), Unit: "days",
		Help: "A watched or candidate token with no DexScreener trading pair for this many days is dropped, with the reason kept. Held coins are never dropped and nothing is deleted. 0 keeps every coin.", ReadBy: "core dead token rule, hourly"},

	// The daily portfolio review (core/internal/portfolio/review.go, 14 Oct
	// 2026): off until the operator turns it on, on the Portfolio jobs stage.
	{Key: "portfolio_review_enabled", Section: "portfolio", Label: "Review my positions every day", Kind: Boolean, Default: false,
		Help:   "After the nightly fact packs and thesis checks: one cheap note per open position, a deep dive only when one is needed, and similar assets ranked into Portfolio ideas. Notes and lines are paid from the Portfolio jobs budget, deep dives from Deep research's. Nothing is added to the paper book.",
		ReadBy: "core daily portfolio review"},
	{Key: "portfolio_review_research_days", Section: "portfolio", Label: "Research a position again after", Kind: Integer, Default: 30, Min: f(7), Max: f(365), Unit: "days",
		Help: "The review asks for a deep dive when a position's newest research is older than this.", ReadBy: "core daily portfolio review"},
	{Key: "portfolio_review_move_pct", Section: "portfolio", Label: "A large move is", Kind: Number, Default: 10, Min: f(2), Max: f(100), Unit: "%",
		Help: "A position whose price moved at least this much in a day is researched again (within the daily limit).", ReadBy: "core daily portfolio review"},
	{Key: "portfolio_review_daily_dives", Section: "portfolio", Label: "Most deep dives the review asks for a day", Kind: Integer, Default: 2, Min: f(0), Max: f(10), Unit: "deep dives",
		Help: "Past this, and whenever the Deep research budget has no room, the rest wait for the following days, oldest first. 0 asks for none.", ReadBy: "core daily portfolio review"},
	{Key: "portfolio_ideas_daily", Section: "portfolio", Label: "Similar assets a day", Kind: Integer, Default: 5, Min: f(0), Max: f(20), Unit: "assets",
		Help: "The top ranked similar assets added to Portfolio ideas each day, each with one line on why it fits next to a position (one cheap call for all of them). 0 adds none.", ReadBy: "core daily portfolio review"},
	{Key: "portfolio_ideas_min_stock_mcap_usd", Section: "portfolio", Label: "Ideas: smallest stock market cap", Kind: Number, Default: 2e9, Min: f(3e8), Max: f(1e13), Unit: "USD",
		Help: "Mid to high cap only: a stock below this, or whose size is not known, is never suggested.", ReadBy: "core daily portfolio review"},
	{Key: "portfolio_ideas_min_crypto_mcap_usd", Section: "portfolio", Label: "Ideas: smallest coin market cap", Kind: Number, Default: 1e8, Min: f(1e7), Max: f(1e13), Unit: "USD",
		Help: "A coin below this, or whose size is not known, is never suggested.", ReadBy: "core daily portfolio review"},

	// Time and schedules
	{Key: "time_zone", Section: "rhythm", Label: "Your time zone", Kind: Text, Default: "UTC",
		Help: "Every time on screen and every schedule below uses it. For example Pacific/Auckland or Europe/Bucharest.", ReadBy: "core schedules and console", Check: checkZone},
	{Key: "budget_day", Section: "rhythm", Label: "A budget day starts at", Kind: Choice, Default: "utc",
		Options: []Option{{"utc", "Midnight UTC (how the AI services bill)"}, {"local", "Midnight in your time zone"}}, ReadBy: "worker and core budget checks"},
	{Key: "schedule_fact_packs", Section: "rhythm", Label: "Build fact packs at", Kind: Clock, Default: "21:00", ReadBy: "core nightly schedule"},
	{Key: "schedule_monitor", Section: "rhythm", Label: "Check every thesis at", Kind: Clock, Default: "21:30", ReadBy: "core nightly schedule"},
	{Key: "schedule_portfolio_review", Section: "rhythm", Label: "Review my positions at", Kind: Clock, Default: "22:00", ReadBy: "core daily portfolio review"},
	{Key: "schedule_grading", Section: "rhythm", Label: "Grade past calls at", Kind: Clock, Default: "00:50", ReadBy: "core retro loop"},
	{Key: "schedule_audit", Section: "rhythm", Label: "Audit the ledger at", Kind: Clock, Default: "00:20", ReadBy: "core ledger loop"},
	{Key: "digest_time", Section: "rhythm", Label: "Send the daily summary at", Kind: Clock, Default: "08:00", ReadBy: "core alerts loop"},
	{Key: "weekly_watch_enabled", Section: "rhythm", Label: "Read the weekly changelogs", Kind: Boolean, Default: false,
		Help:   "Once a week the harness reads the changelogs it depends on and an AI analyst suggests improvements for you to approve. It spends AI money, so it is off until you turn it on.",
		ReadBy: "core workflow schedule, every minute"},
	{Key: "weekly_watch_day", Section: "rhythm", Label: "Read the changelogs on", Kind: Choice, Default: "monday",
		Options: []Option{{"monday", "Monday"}, {"tuesday", "Tuesday"}, {"wednesday", "Wednesday"}, {"thursday", "Thursday"},
			{"friday", "Friday"}, {"saturday", "Saturday"}, {"sunday", "Sunday"}}, ReadBy: "core workflow schedule"},
	{Key: "weekly_watch_time", Section: "rhythm", Label: "Read the changelogs at", Kind: Clock, Default: "07:00",
		Help: "In UTC, like the other schedules.", ReadBy: "core workflow schedule"},
	{Key: "workflow_code_timeout_minutes", Section: "rhythm", Label: "Longest a code step may take", Kind: Integer, Default: 90, Min: f(5), Max: f(1440), Unit: "minutes",
		Help:   "A research, plan, implement or test step of an improvement that has not finished in this time, queued or running, fails instead of waiting forever.",
		ReadBy: "core workflow driver, every tick"},

	// Alerts
	{Key: "alerts_channel", Section: "alerts", Label: "Where alerts go", Kind: Choice, Default: "console",
		Options: []Option{{"console", "Only this console"}, {"telegram", "Telegram"}, {"pushover", "Pushover"}, {"telegram_then_pushover", "Telegram, then Pushover if it fails"}},
		Help:    "Every alert is always in the console's notifications. Telegram and Pushover need their keys as secret files; until a channel is connected alerts stay in the console only.", ReadBy: "core alerts loop"},
	{Key: "alert_events", Section: "alerts", Label: "Which events alert", Kind: List, Default: []string{"provider_paused", "budget_threshold", "thesis_broken", "price_move", "theme_status"},
		Options: AlertEvents, ReadBy: "core alerts loop"},
	{Key: "quiet_hours_start", Section: "alerts", Label: "Quiet from", Kind: Clock, Default: "", Optional: true,
		Help: "Alerts in quiet hours wait for the daily summary. Leave both empty for no quiet hours.", ReadBy: "core alerts loop"},
	{Key: "quiet_hours_end", Section: "alerts", Label: "Quiet until", Kind: Clock, Default: "", Optional: true, ReadBy: "core alerts loop"},

	// Money checks
	{Key: "reconciliation_tolerances", Section: "money", Label: "How far our figures may drift", Kind: Object,
		Default: map[string]any{"per_model_cents": 1, "pending_window_min": 60, "inbox_floor": 0.10, "inbox_percent": 5},
		Help:    "How far our ledger may differ from an AI service's own figure before it is flagged.", ReadBy: "core reconciliation", Check: checkTolerances},

	// Housekeeping
	{Key: "keep_snapshots_days", Section: "housekeeping", Label: "Keep raw page copies for", Kind: Integer, Default: 0, Min: f(0), Max: f(3650), Unit: "days",
		Help: "Copies of web pages research read. Copies a report cites are kept. 0 keeps them forever.", ReadBy: "core housekeeping, daily"},
	{Key: "keep_session_logs_days", Section: "housekeeping", Label: "Keep AI session logs for", Kind: Integer, Default: 0, Min: f(0), Max: f(3650), Unit: "days",
		Help: "Each step an AI session took. 0 keeps them forever.", ReadBy: "core housekeeping, daily"},
	{Key: "keep_notifications_days", Section: "housekeeping", Label: "Keep notifications for", Kind: Integer, Default: 180, Min: f(0), Max: f(3650), Unit: "days",
		Help:   "Read FYI notifications go after 30 days (sooner when this is shorter); everything else after this many days. An unread notification that needs you is never removed. 0 keeps them forever.",
		ReadBy: "core housekeeping, daily"},
	{Key: "keep_evidence_days", Section: "housekeeping", Label: "Keep uncited evidence for", Kind: Integer, Default: 0, Min: f(0), Max: f(3650), Unit: "days",
		Help: "Evidence no report cites. Cited evidence is always kept. 0 keeps it forever.", ReadBy: "core housekeeping, daily"},
	{Key: "running_jobs_when_stopped", Section: "housekeeping", Label: "When you stop everything, running jobs", Kind: Choice, Default: "abort",
		Options: []Option{{"abort", "Stop at their next step"}, {"finish", "Finish first"}}, ReadBy: "core stop and worker"},

	// The console. Not offered yet (nothing would read them): the order of the
	// Home desk cards and a compact number format; they join when Home and
	// the money formatter can follow them.
	{Key: "console_first_page", Section: "console", Label: "Page that opens first", Kind: Choice, Default: "/",
		Options: []Option{{"/", "Home"}, {"/live", "Activity"}, {"/research", "Research"}, {"/watchlist", "Watchlists"}, {"/portfolio", "Portfolio"}, {"/money", "Money"}, {"/tape", "Activity log"}}, ReadBy: "console"},
	{Key: "console_density", Section: "console", Label: "Density", Kind: Choice, Default: "comfortable",
		Options: []Option{{"comfortable", "Comfortable"}, {"compact", "Compact"}}, ReadBy: "console"},
	{Key: "console_motion", Section: "console", Label: "Motion", Kind: Choice, Default: "full",
		Options: []Option{{"full", "Full"}, {"reduced", "Reduced"}, {"none", "None"}}, ReadBy: "console"},
}

var index = func() map[string]*Knob {
	m := map[string]*Knob{}
	for i := range Registry {
		m[Registry[i].Key] = &Registry[i]
	}
	return m
}()

// Find returns the knob for a key.
func Find(key string) (*Knob, bool) {
	k, ok := index[key]
	return k, ok
}

// Querier is the part of a pool or transaction the getters need.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Raw reads the stored value; ok is false when there is no usable row.
func Raw(ctx context.Context, q Querier, key string) (json.RawMessage, bool) {
	var raw []byte
	if err := q.QueryRow(ctx, `select value from settings where key = $1`, key).Scan(&raw); err != nil || len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	return raw, true
}

// Value is the effective value: the stored row when it validates, else the
// default. A row that no longer validates (an old shape) reads as the
// default rather than breaking its reader.
func Value(ctx context.Context, q Querier, key string) any {
	k, ok := Find(key)
	if !ok {
		return nil
	}
	if raw, ok := Raw(ctx, q, key); ok {
		if v, err := Validate(k, raw); err == nil {
			return v
		}
	}
	return k.Default
}

// Int reads an integer knob.
func Int(ctx context.Context, q Querier, key string) int {
	switch v := Value(ctx, q, key).(type) {
	case int:
		return v
	case float64:
		return int(v)
	case int64:
		return int(v)
	}
	return 0
}

// Float reads a number knob.
func Float(ctx context.Context, q Querier, key string) float64 {
	switch v := Value(ctx, q, key).(type) {
	case int:
		return float64(v)
	case float64:
		return v
	}
	return 0
}

// Bool reads a boolean knob.
func Bool(ctx context.Context, q Querier, key string) bool {
	b, _ := Value(ctx, q, key).(bool)
	return b
}

// String reads a text, choice or clock knob.
func String(ctx context.Context, q Querier, key string) string {
	s, _ := Value(ctx, q, key).(string)
	return s
}

// Strings reads a list knob.
func Strings(ctx context.Context, q Querier, key string) []string {
	switch v := Value(ctx, q, key).(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// Minutes reads an integer knob counted in minutes as a duration.
func Minutes(ctx context.Context, q Querier, key string) time.Duration {
	return time.Duration(Int(ctx, q, key)) * time.Minute
}

// Location is the operator's time zone, UTC when unset or unknown.
func Location(ctx context.Context, q Querier) *time.Location {
	if loc, err := time.LoadLocation(String(ctx, q, "time_zone")); err == nil {
		return loc
	}
	return time.UTC
}

// ClockOf reads a clock knob as hour and minute; ok is false when empty.
func ClockOf(ctx context.Context, q Querier, key string) (hh, mm int, ok bool) {
	return ParseClock(String(ctx, q, key))
}

var clockRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

// ParseClock reads "HH:MM".
func ParseClock(s string) (int, int, bool) {
	m := clockRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	return h, mi, true
}

// Validate checks a value against its knob and returns it normalised (the
// Go value the getters return). The error is a sentence for the page.
func Validate(k *Knob, raw json.RawMessage) (any, error) {
	if k.Check != nil {
		return k.Check(raw)
	}
	switch k.Kind {
	case Number, Integer:
		var v float64
		if err := json.Unmarshal(raw, &v); err != nil {
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return nil, fmt.Errorf("%s must be a number", k.Label)
			}
			p, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return nil, fmt.Errorf("%s must be a number", k.Label)
			}
			v = p
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%s must be a number", k.Label)
		}
		if k.Kind == Integer && v != math.Trunc(v) {
			return nil, fmt.Errorf("%s must be a whole number", k.Label)
		}
		if k.Min != nil && v < *k.Min {
			return nil, fmt.Errorf("%s must be at least %s%s", k.Label, num(*k.Min), unit(k))
		}
		if k.Max != nil && v > *k.Max {
			return nil, fmt.Errorf("%s must be at most %s%s", k.Label, num(*k.Max), unit(k))
		}
		if k.Kind == Integer {
			return int(v), nil
		}
		return v, nil
	case Boolean:
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s must be on or off", k.Label)
		}
		return v, nil
	case Text:
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s must be text", k.Label)
		}
		v = strings.TrimSpace(v)
		if v == "" && !k.Optional {
			return nil, fmt.Errorf("%s cannot be empty", k.Label)
		}
		if len(v) > 200 {
			return nil, fmt.Errorf("%s is too long", k.Label)
		}
		return v, nil
	case Choice:
		var v string
		if err := json.Unmarshal(raw, &v); err != nil || !hasOption(k.Options, v) {
			return nil, fmt.Errorf("%s must be one of: %s", k.Label, labels(k.Options))
		}
		return v, nil
	case Clock:
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s must be a time like 21:30", k.Label)
		}
		v = strings.TrimSpace(v)
		if v == "" && k.Optional {
			return "", nil
		}
		if _, _, ok := ParseClock(v); !ok {
			return nil, fmt.Errorf("%s must be a time like 21:30", k.Label)
		}
		return v, nil
	case List:
		var v []string
		if err := json.Unmarshal(raw, &v); err != nil {
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return nil, fmt.Errorf("%s must be a list", k.Label)
			}
			v = splitList(s)
		}
		out := []string{}
		seen := map[string]bool{}
		for _, x := range v {
			x = strings.TrimSpace(x)
			if x == "" || seen[x] {
				continue
			}
			if len(k.Options) > 0 && !hasOption(k.Options, x) {
				return nil, fmt.Errorf("%s: %q is not one of %s", k.Label, x, labels(k.Options))
			}
			seen[x] = true
			out = append(out, x)
		}
		if len(out) < k.MinItems {
			return nil, fmt.Errorf("%s needs at least %d", k.Label, k.MinItems)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s has no validator", k.Key)
}

func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' })
}

func hasOption(opts []Option, v string) bool {
	for _, o := range opts {
		if o.Value == v {
			return true
		}
	}
	return false
}

func labels(opts []Option) string {
	ls := make([]string, len(opts))
	for i, o := range opts {
		ls[i] = o.Label
	}
	return strings.Join(ls, ", ")
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func unit(k *Knob) string {
	if k.Unit == "" {
		return ""
	}
	return " " + k.Unit
}

var domainRe = regexp.MustCompile(`^(\*|([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63})$`)

func checkDomains(raw json.RawMessage) (any, error) {
	var v []string
	if err := json.Unmarshal(raw, &v); err != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, errors.New("websites must be a list")
		}
		v = splitList(s)
	}
	out := []string{}
	seen := map[string]bool{}
	for _, d := range v {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
		d = strings.TrimSuffix(d, "/")
		if d == "" || seen[d] {
			continue
		}
		if !domainRe.MatchString(d) {
			return nil, fmt.Errorf("%q is not a website name like coingecko.com", d)
		}
		seen[d] = true
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, errors.New("list at least one website, or a star for any public website")
	}
	if len(out) > 1 && seen["*"] {
		return nil, errors.New("a star already means any website; remove it or the others")
	}
	return out, nil
}

// TeamEntry is one researcher's override.
type TeamEntry struct {
	BudgetShare *float64 `json:"budget_share,omitempty"`
	MaxTurns    *int     `json:"max_turns,omitempty"`
	WallSeconds *int     `json:"wall_seconds,omitempty"`
}

func checkTeam(raw json.RawMessage) (any, error) {
	var v map[string]TeamEntry
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, errors.New("each researcher's limits must be an object of numbers")
	}
	out := map[string]any{}
	known := map[string]bool{}
	for _, a := range Agents {
		known[a] = true
	}
	for name, e := range v {
		if !known[name] {
			return nil, fmt.Errorf("there is no researcher called %q", name)
		}
		m := map[string]any{}
		if e.BudgetShare != nil {
			if *e.BudgetShare <= 0 || *e.BudgetShare > 1 {
				return nil, fmt.Errorf("%s: the share of the session budget must be above 0 and at most 100%%", name)
			}
			m["budget_share"] = *e.BudgetShare
		}
		if e.MaxTurns != nil {
			if *e.MaxTurns < 1 || *e.MaxTurns > 500 {
				return nil, fmt.Errorf("%s: most steps must be 1 to 500", name)
			}
			m["max_turns"] = *e.MaxTurns
		}
		if e.WallSeconds != nil {
			if *e.WallSeconds < 30 || *e.WallSeconds > 7200 {
				return nil, fmt.Errorf("%s: longest time must be 30 to 7200 seconds", name)
			}
			m["wall_seconds"] = *e.WallSeconds
		}
		if len(m) > 0 {
			out[name] = m
		}
	}
	return out, nil
}

func checkZone(raw json.RawMessage) (any, error) {
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, errors.New("the time zone must be text")
	}
	v = strings.TrimSpace(v)
	if v == "" {
		v = "UTC"
	}
	if _, err := time.LoadLocation(v); err != nil {
		return nil, fmt.Errorf("%q is not a time zone name; try one like Pacific/Auckland or Europe/Bucharest", v)
	}
	return v, nil
}

// Tolerances is the reconciliation_tolerances shape.
type Tolerances struct {
	PerModelCents float64 `json:"per_model_cents"`
	PendingMin    float64 `json:"pending_window_min"`
	InboxFloor    float64 `json:"inbox_floor"`
	InboxPercent  float64 `json:"inbox_percent"`
}

func checkTolerances(raw json.RawMessage) (any, error) {
	t := Tolerances{PerModelCents: 1, PendingMin: 60, InboxFloor: 0.10, InboxPercent: 5}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, errors.New("the tolerances must be numbers")
	}
	switch {
	case t.PerModelCents < 0 || t.PerModelCents > 10000:
		return nil, errors.New("the drift per model must be 0 to 10,000 cents")
	case t.PendingMin < 0 || t.PendingMin > 24*60:
		return nil, errors.New("the waiting window must be 0 to 1,440 minutes")
	case t.InboxFloor < 0 || t.InboxFloor > 1000:
		return nil, errors.New("the smallest flagged gap must be $0 to $1,000")
	case t.InboxPercent < 0 || t.InboxPercent > 100:
		return nil, errors.New("the flagged percentage must be 0 to 100")
	}
	return map[string]any{"per_model_cents": t.PerModelCents, "pending_window_min": t.PendingMin,
		"inbox_floor": t.InboxFloor, "inbox_percent": t.InboxPercent}, nil
}

// SeedFromEnv writes, for every knob with an Env whose row is missing, the
// environment's value when it validates. The first start of a process that
// knows the variable seeds the row; after that the database wins.
func SeedFromEnv(ctx context.Context, exec func(ctx context.Context, sql string, args ...any) error) {
	for i := range Registry {
		k := &Registry[i]
		if k.Env == "" {
			continue
		}
		v, ok := os.LookupEnv(k.Env)
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		raw := envJSON(k, v)
		norm, err := Validate(k, raw)
		if err != nil {
			continue
		}
		b, _ := json.Marshal(norm)
		_ = exec(ctx, `insert into settings (key, value) values ($1, $2) on conflict (key) do nothing`, k.Key, b)
	}
}

func envJSON(k *Knob, v string) json.RawMessage {
	v = strings.TrimSpace(v)
	switch k.Kind {
	case Boolean:
		return json.RawMessage(strconv.FormatBool(v == "true" || v == "1" || v == "yes"))
	case Number, Integer:
		return json.RawMessage(v)
	}
	b, _ := json.Marshal(v)
	return b
}

// SlotOf reads a daily time setting and the operator's time zone, for a
// scheduled pass (loops.DailyAt asks it on every check). An unset or bad
// value is the pass's own default time, in the zone.
func SlotOf(q Querier, key string, defHH, defMM int) func(ctx context.Context) (int, int, *time.Location) {
	return func(ctx context.Context) (int, int, *time.Location) {
		hh, mm, ok := ClockOf(ctx, q, key)
		if !ok {
			hh, mm = defHH, defMM
		}
		return hh, mm, Location(ctx, q)
	}
}
