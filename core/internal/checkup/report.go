package checkup

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/setup"
)

// Report is one check-up's answer, stored as the check-up's report and
// served by GET /api/checkups/{id}. Every figure names the facts it came
// from (FactIDs): GET /api/checkups/{id}/facts/{fact_id} opens each one,
// with the stored CoinGecko answer or Solana read behind it.
type Report struct {
	Version int    `json:"version"` // 1
	Address string `json:"address"` // as pasted, in full (the page shows it to whoever has the link)
	Short   string `json:"address_short"`
	// Kind is squads (the multisig), squads_vault (a vault of one) or
	// wallet (a plain wallet: money and runway only, no setup grade).
	Kind      string  `json:"kind"`
	KindWords string  `json:"kind_words"` // "Squads", "Squads vault", "Wallet"
	Multisig  *string `json:"multisig"`   // Squads only
	// Vault is the address whose balances were read (vault index 0 of a
	// multisig, the pasted vault, or the wallet).
	Vault      string `json:"vault"`
	VaultIndex *int   `json:"vault_index"`
	// Name is the team's name for the sample team, else empty.
	Name   string  `json:"name,omitempty"`
	Sample bool    `json:"sample"`
	Banner *string `json:"banner"` // the sample banner, word for word
	// AsOf is when Solana was read; AsOfWords says it: "3 December 2026,
	// 10:00 UTC".
	AsOf      time.Time `json:"as_of"`
	AsOfWords string    `json:"as_of_words"`
	Headline  Headline  `json:"headline"`
	Setup     *Setup    `json:"setup"` // nil for a plain wallet
	Money     Money     `json:"money"`
	Runway    Runway    `json:"runway"`
	// Replays are named market days run against today's holdings (to come;
	// always present, empty for now).
	Replays []any    `json:"replays"`
	Sources []string `json:"sources"`
}

// Headline opens the report: "1 problem: 47.1% in one token (JUP), above
// the suggested 40% limit."
type Headline struct {
	Problems int       `json:"problems"`
	Sentence string    `json:"sentence"`
	Items    []Problem `json:"items"`
}

// Problem is one thing the check-up found wrong.
type Problem struct {
	Key     string  `json:"key"`  // setup, largest, stablecoins, runway
	Part    string  `json:"part"` // setup, money, runway
	Words   string  `json:"words"`
	FactIDs []int64 `json:"fact_ids"`
}

// Figure is one number: its value, unit, how it prints and the facts it
// came from.
type Figure struct {
	Value   *float64 `json:"value"`
	Unit    string   `json:"unit"`
	Display string   `json:"display"`
	FactIDs []int64  `json:"fact_ids"`
}

func fig(v float64, unit string, ids ...int64) *Figure {
	return &Figure{Value: &v, Unit: unit, Display: reading.Display(v, unit), FactIDs: nonZero(ids)}
}

func nonZero(ids []int64) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Setup is the signing setup and its grade (Squads only).
type Setup struct {
	Grade   setup.Grade `json:"grade"`
	Summary string      `json:"summary"`
	// Signatures needed, signers (members who can approve) and members.
	Threshold Figure `json:"threshold"`
	Signers   Figure `json:"signers"`
	Members   Figure `json:"members"`
	// TimeLock is in seconds; its Display is "none" or "24 hours".
	TimeLock Figure `json:"time_lock"`
	// ConfigAuthority is the short form of the one key that can change the
	// setup without signatures, if there is one.
	ConfigAuthority *string `json:"config_authority"`
}

// Money is what the address holds.
type Money struct {
	// PricesKnown is false when CoinGecko could not be read: amounts only.
	PricesKnown bool       `json:"prices_known"`
	Sentence    string     `json:"sentence"`
	Total       *Figure    `json:"total"`
	Holdings    []Holding  `json:"holdings"`
	Largest     *Largest   `json:"largest"`
	Stablecoins *Stables   `json:"stablecoins"`
	Exit        *Exit      `json:"exit"`
	Unpriced    []string   `json:"unpriced"`
	NotRead     *NotRead   `json:"not_read"`
	Notes       []string   `json:"notes"`
	Limits      MoneyLimit `json:"limits"`
}

// MoneyLimit are the limits the money part is read against: Mandate's
// starter rules (internal/seed).
type MoneyLimit struct {
	LargestShare float64 `json:"largest_share"` // 0.40
	StableShare  float64 `json:"stable_share"`  // 0.30
	RunwayMonths float64 `json:"runway_months"` // 9
}

// NotRead counts the tokens left out when an address holds more than a
// check-up reads.
type NotRead struct {
	Tokens   int    `json:"tokens"`
	Sentence string `json:"sentence"`
}

// Holding is one token held, with both CoinGecko prices.
type Holding struct {
	Mint   string `json:"mint"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Stable bool   `json:"stable"`
	Amount Figure `json:"amount"`
	// PricePools is CoinGecko's price from the token's pools; PriceMarket
	// its market price. Price is the one used, Value the amount at it.
	PricePools   *Figure `json:"price_pools"`
	PriceMarket  *Figure `json:"price_market"`
	Price        *Figure `json:"price"`
	Value        *Figure `json:"value"`
	Share        *Figure `json:"share"`
	Flag         string  `json:"flag"`
	FlagSentence string  `json:"flag_sentence,omitempty"`
}

// Largest is the biggest token that is not a stablecoin.
type Largest struct {
	Symbol   string  `json:"symbol"`
	Mint     string  `json:"mint"`
	Share    *Figure `json:"share"`
	Limit    *Figure `json:"limit"`
	Above    bool    `json:"above"`
	Sentence string  `json:"sentence"`
}

// Stables is the stablecoin share.
type Stables struct {
	Share    *Figure `json:"share"`
	Value    *Figure `json:"value"`
	Limit    *Figure `json:"limit"`
	Below    bool    `json:"below"`
	Sentence string  `json:"sentence"`
}

// Exit is how far selling a quarter of the largest token would move its
// price, from its deepest pool.
type Exit struct {
	Symbol     string  `json:"symbol"`
	Mint       string  `json:"mint"`
	SellAmount *Figure `json:"sell_amount"`
	SellValue  *Figure `json:"sell_value"`
	PriceMove  *Figure `json:"price_move"`
	PoolDepth  *Figure `json:"pool_depth"`
	Pool       string  `json:"pool"`
	Known      bool    `json:"known"`
	Sentence   string  `json:"sentence"`
}

// Runway is how many months the stablecoins cover.
type Runway struct {
	Known        bool    `json:"known"`
	Months       *Figure `json:"months"`
	MonthlySpend *Figure `json:"monthly_spend"`
	Stablecoins  *Figure `json:"stablecoins"`
	Minimum      *Figure `json:"minimum"`
	Below        bool    `json:"below"`
	// SpendFrom is estimated (from payments read on Solana), given (with
	// the check-up), team (the sample team's own) or none.
	SpendFrom        string `json:"spend_from"`
	Payments         int    `json:"payments"`
	TransactionsRead int    `json:"transactions_read"`
	Days             int    `json:"days"`
	Sentence         string `json:"sentence"`
	SpendSentence    string `json:"spend_sentence"`
}

// ---- words ----

// about rounds an estimate to three significant figures (PRODUCT-VOICE).
func about(v float64) float64 {
	if v == 0 {
		return 0
	}
	d := math.Pow(10, math.Floor(math.Log10(math.Abs(v)))-2)
	return math.Round(v/d) * d
}

// aboutPercent is an estimated percent in a sentence: whole numbers from
// 10%, one decimal from 1%, two below.
func aboutPercent(p float64) string {
	if p >= 10 {
		return fmt.Sprintf("%.0f%%", p)
	}
	return reading.Percent(p)
}

// limitPercent is a limit as a sentence says it: "40%".
func limitPercent(share float64) string { return reading.Value(share, "share") }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// headline is the opening sentence: "No problems found.", "1 problem:
// X.", "2 problems: X; Y."
func headline(items []Problem) Headline {
	h := Headline{Problems: len(items), Items: items}
	if h.Items == nil {
		h.Items = []Problem{}
	}
	if len(items) == 0 {
		h.Sentence = "No problems found."
		return h
	}
	var words []string
	for _, p := range items {
		words = append(words, p.Words)
	}
	h.Sentence = plural(len(items), "problem", "problems") + ": " + strings.Join(words, "; ") + "."
	return h
}

func kindWords(kind string) string {
	switch kind {
	case KindSquads:
		return "Squads"
	case KindSquadsVault:
		return "Squads vault"
	}
	return "Wallet"
}

// holder is how a sentence names what was read: "the treasury" for a
// Squads, "this wallet" otherwise.
func holder(kind string) string {
	if kind == KindWallet {
		return "this wallet"
	}
	return "the treasury"
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
