package checkup

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/setup"
)

// Report is one check-up's answer, stored as the check-up's report and served by GET
// /api/checkups/{id} and, read-only, GET /api/shared/{token}. Every figure
// names the facts it came from (FactIDs); GET /api/checkups/{id}/facts/{n}
// opens each one with the stored CoinGecko answer or Solana read behind it.
type Report struct {
	Version int    `json:"version"` // 1
	Address string `json:"address"`
	Short   string `json:"address_short"`
	// Kind is squads (the multisig), squads_vault (a vault of one) or
	// wallet (a plain wallet: money and runway, signing not graded).
	Kind      string  `json:"kind"`
	KindWords string  `json:"kind_words"` // "Squads", "Wallet"
	Multisig  *string `json:"multisig"`   // Squads only
	// Vaults is how many of the team's vaults the money, runway and market
	// days count: every one holding money (1 for a plain wallet).
	Vaults int `json:"vaults"`
	// Vault is the first address whose balances were read (the pasted
	// vault, vault index 0 of a multisig, or the wallet); VaultShort its
	// short form.
	Vault      string `json:"vault"`
	VaultShort string `json:"vault_short"`
	VaultIndex *int   `json:"vault_index"`
	// AsOf is when the check-up read Solana; AsOfWords says it: "3 Dec,
	// 06:53 UTC".
	AsOf      time.Time `json:"as_of"`
	AsOfWords string    `json:"as_of_words"`
	// Verdict opens the page: "This Squads: two things need work. A fix
	// is ready for one." Never a team's name.
	Verdict Verdict `json:"verdict"`
	// Parts is "the check-up in four lines": signing, money, runway, days.
	Parts      []Part      `json:"parts"`
	Signing    *Signing    `json:"signing"` // nil for a plain wallet
	Money      Money       `json:"money"`
	Runway     Runway      `json:"runway"`
	MarketDays []MarketDay `json:"market_days"`
	Fix        Fix         `json:"fix"`
	// Done lists the parts written so far while the check-up works.
	Done    []string `json:"done"`
	Sources []string `json:"sources"`
}

// Grades of a part.
const (
	GradeGood       = setup.Good    // Good
	GradeWork       = setup.Work    // Needs work
	GradeUnknown    = setup.Unknown // Could not check
	GradeNone       = "none"        // Not graded (signing for a plain wallet)
	GradeNotChecked = "not_checked" // Not checked yet (market days not played)
)

// GradeWords are the grades as the page prints them.
var GradeWords = map[string]string{GradeGood: "Good", GradeWork: "Needs work", GradeUnknown: "Could not check",
	GradeNone: "Not checked", GradeNotChecked: "Waiting for its check", GradeDays: "2 market days"}

// Verdict is the page's opening sentence and the line under it.
type Verdict struct {
	Sentence      string `json:"sentence"`
	Sub           string `json:"sub"`
	NeedWork      int    `json:"need_work"`
	CouldNotCheck int    `json:"could_not_check"`
	FixReady      bool   `json:"fix_ready"`
}

// Part is one of the four lines.
type Part struct {
	ID         string `json:"id"` // signing, money, runway, days
	Name       string `json:"name"`
	Grade      string `json:"grade"`
	GradeWords string `json:"grade_words"`
	Line       string `json:"line"`
	Say        string `json:"say"`
	// Retry is true when the part could not be checked and asking again
	// may help (POST /api/checkups/{id}/retry?part=...).
	Retry bool `json:"retry"`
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

// priceFig is a token's price: four significant figures under a dollar.
func priceFig(v float64, ids ...int64) *Figure {
	f := fig(v, "usd", ids...)
	f.Display = reading.Price(v)
	return f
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

// Signing is the signing setup graded against the Solana security
// standard (internal/setup), with the facts behind each row.
type Signing struct {
	setup.Grade
	// Facts are the facts behind each row (by row key: threshold, spare,
	// timelock, config, limits), behind "what the standard asks" (std)
	// and behind "Like Drift" (drift).
	Facts map[string][]int64 `json:"facts"`
	// ConfigAuthority is the short form of the settings key, if any.
	ConfigAuthority *string `json:"config_authority"`
	// Retry: the spending limits could not be read.
	Retry bool `json:"retry"`
}

// Money is what the address holds.
type Money struct {
	Grade string `json:"grade"`
	// PricesKnown is false when CoinGecko could not be read: amounts only.
	PricesKnown bool `json:"prices_known"`
	// Partial is true when some tokens have no price: shares are of what
	// could be priced.
	Partial bool    `json:"partial"`
	Line    string  `json:"line"`
	Say     string  `json:"say"`
	Total   *Figure `json:"total"`
	// TotalWords follows the total in the address line: "in the treasury",
	// "priced, LUMA left out".
	TotalWords string    `json:"total_words"`
	Holdings   []Holding `json:"holdings"`
	Largest    *Largest  `json:"largest"`
	Stables    *Figure   `json:"stablecoins"`
	Exit       *Exit     `json:"exit"`
	Unpriced   []string  `json:"unpriced"`
	NotRead    *NotRead  `json:"not_read"`
	// CouldNotCheck are the money figures that could not be read, each a
	// sentence ("How far a sale would move the JUP price: ...").
	CouldNotCheck []string `json:"could_not_check"`
	// Limit is the suggested largest share (Mandate's starter rule, 40%).
	Limit *Figure `json:"limit"`
}

// NotRead counts the tokens left out when an address holds more than a
// check-up reads.
type NotRead struct {
	Tokens   int    `json:"tokens"`
	Sentence string `json:"sentence"`
}

// Holding is one row of the token table: Value, Share of the treasury,
// Days to sell, Note; with the amount and both CoinGecko prices behind it.
type Holding struct {
	Mint   string  `json:"mint"`
	Symbol string  `json:"symbol"`
	Name   string  `json:"name"`
	Stable bool    `json:"stable"`
	Amount *Figure `json:"amount"`
	// PricePools is CoinGecko's price from the token's pools; PriceMarket
	// its market price. Price is the one used, Value the amount at it.
	PricePools  *Figure `json:"price_pools"`
	PriceMarket *Figure `json:"price_market"`
	Price       *Figure `json:"price"`
	Value       *Figure `json:"value"`
	Share       *Figure `json:"share"`
	// DaysToSell: the value over a tenth of a day's trading; "Within a
	// day" under 1; nil when it could not be checked.
	DaysToSell *Figure `json:"days_to_sell"`
	Note       string  `json:"note"`
	Flag       string  `json:"flag"`
}

// Largest is the biggest token that is not a stablecoin.
type Largest struct {
	Symbol string  `json:"symbol"`
	Mint   string  `json:"mint"`
	Share  *Figure `json:"share"`
	Limit  *Figure `json:"limit"`
	Above  bool    `json:"above"`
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
	Sentence   string  `json:"sentence"`
}

// Runway is stablecoins over what left the treasury in the last 90 days
// apart from swaps, on a 0 to 18 months scale with the suggested 9 months.
type Runway struct {
	Grade        string  `json:"grade"`
	Known        bool    `json:"known"`
	Line         string  `json:"line"`
	Say          string  `json:"say"`
	Months       *Figure `json:"months"`
	MonthlySpend *Figure `json:"monthly_spend"`
	Stablecoins  *Figure `json:"stablecoins"`
	Minimum      *Figure `json:"minimum"`
	ScaleMonths  float64 `json:"scale_months"` // 18
	// SpendFrom is estimated (what left the treasury, read on Solana),
	// given (with the check-up), or none.
	SpendFrom        string   `json:"spend_from"`
	Payments         int      `json:"payments"`
	TransactionsRead int      `json:"transactions_read"`
	Days             int      `json:"days"`
	LeftOut          []string `json:"left_out"`
	Note             string   `json:"note"`
	Retry            bool     `json:"retry"`
	// OneOffs name each payment left out of monthly spending as a
	// one-off, one sentence each.
	OneOffs []string `json:"one_offs"`
	// IfAgain is the runway if a payment the size of the largest one-off
	// came on top of a usual month (nil without one-offs).
	IfAgain *Figure `json:"if_again,omitempty"`
}

// MarketDay is a named market day run against today's holdings: each of
// the largest tokens moved from its price at 00:00 UTC to its lowest hourly
// price that day (CoinGecko), the rest kept at the check-up's price.
type MarketDay struct {
	ID         string `json:"id"`
	Date       string `json:"date"`
	Name       string `json:"name"`
	What       string `json:"what"`
	Grade      string `json:"grade"`
	GradeWords string `json:"grade_words"`
	// Sentence is the day in one line: "10 October 2025: this treasury
	// would have fallen 18.4%, to $51,200. JUP fell most." or "Could not
	// check: CoinGecko has no price for JUP on that day."
	Sentence string `json:"sentence"`
	// Fall is the percent lost, After the value after the day, Lost the
	// dollars lost; each opens its working down to CoinGecko's answers.
	Fall         *Figure `json:"fall,omitempty"`
	After        *Figure `json:"after,omitempty"`
	Lost         *Figure `json:"lost,omitempty"`
	Worst        string  `json:"worst,omitempty"`
	Says         string  `json:"says,omitempty"`
	Moves        []Move  `json:"moves,omitempty"`
	RunwayBefore *Figure `json:"runway_before,omitempty"`
	RunwayAfter  *Figure `json:"runway_after,omitempty"`
	FixSaves     *Figure `json:"fix_saves,omitempty"`
	FixLine      string  `json:"fix_line,omitempty"`
	// NoPrice names the tokens CoinGecko has no price for that day; they
	// stay at their price at the check-up.
	NoPrice []string `json:"no_price,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// MarketDays are the two named days, before they are played.
func MarketDays() []MarketDay {
	out := make([]MarketDay, 0, len(namedDays))
	for _, d := range namedDays {
		out = append(out, MarketDay{ID: d.id, Date: d.date, Name: d.name, What: d.what, Grade: GradeNotChecked, GradeWords: GradeWords[GradeNotChecked],
			Sentence: "Mandate has not put these holdings through this day."})
	}
	return out
}

// Fix is the one sale that would bring the largest token back inside the
// suggested limit, sized in code from pool depth (internal/sizing).
type Fix struct {
	// Status is ready (a Squads: the agent can propose it once watched),
	// yourself (a plain wallet: you make it), none (no sale would help, or
	// none fits) or not_needed (nothing over the limit).
	Status      string `json:"status"`
	StatusWords string `json:"status_words"`
	// Title is the fix as it would be filed: "Sell 19,315 JUP for at least
	// 4,425 USDC".
	Title       string   `json:"title"`
	Sentence    string   `json:"sentence"`
	Fixes       *Figure  `json:"fixes"` // the share it fixes
	SellSymbol  string   `json:"sell_symbol"`
	SellAmount  *Figure  `json:"sell_amount"`
	BuySymbol   string   `json:"buy_symbol"`
	MinReceived *Figure  `json:"min_received"`
	Worth       *Figure  `json:"worth"`
	After       *Figure  `json:"after"`
	Limit       *Figure  `json:"limit"`
	Step        int      `json:"step"`
	Steps       int      `json:"steps"`
	Path        []string `json:"path"`
	Never       string   `json:"never,omitempty"`
}

// ---- words ----

// about rounds an estimate to three significant figures.
func about(v float64) float64 {
	if v == 0 {
		return 0
	}
	d := math.Pow(10, math.Floor(math.Log10(math.Abs(v)))-2)
	return math.Round(v/d) * d
}

// aboutPercent is an estimated percent in a sentence: whole numbers from
// 10%, one decimal from 1%, two below.
//
// It carries its own "about", and never says "about under":
// a move too small to print is "under 0.01%".
func aboutPercent(p float64) string {
	if p >= 10 {
		return fmt.Sprintf("about %.0f%%", p)
	}
	return aboutWords(reading.Percent(p))
}

// aboutWords puts "about" before an estimate, unless the estimate is
// already a bound ("under 0.01%", "less than $1"): never "about under".
func aboutWords(s string) string {
	for _, bound := range []string{"under ", "less than ", "over ", "more than "} {
		if strings.HasPrefix(s, bound) {
			return s
		}
	}
	return "about " + s
}

// limitFig is a limit as the report prints it: "40%", "9 months".
func limitFig(v float64, unit string) *Figure {
	f := fig(v, unit)
	f.Display = reading.Value(v, unit)
	return f
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// verdict builds the opening: "2 of 4 parts
// of this Squads need work." and the line under it, which names the
// problems and says the fix is for the money: "Too few signers must
// approve, and too much is in one token. Mandate has a fix ready for the
// money. Runway is good. Select any number to see its source."
func verdict(kind string, parts []Part, fixReady bool, signWhy string) Verdict {
	who := "this Squads"
	if kind == KindWallet {
		who = "this wallet"
	}
	v := Verdict{FixReady: fixReady}
	var work, good, unknown, notYet, whys []string
	for _, p := range parts {
		switch p.Grade {
		case GradeWork:
			work = append(work, p.Name)
			why := workWhy[p.ID]
			if p.ID == "signing" && signWhy != "" {
				why = signWhy
			}
			if why != "" {
				whys = append(whys, why)
			}
		case GradeGood:
			good = append(good, p.Name)
		case GradeUnknown:
			unknown = append(unknown, p.Name)
		case GradeNotChecked:
			notYet = append(notYet, p.Name)
		}
	}
	v.NeedWork, v.CouldNotCheck = len(work), len(unknown)
	if len(work) == 0 {
		v.Sentence = "Nothing in " + who + " needs work."
		// never "nothing needs work" alone when a part could not be checked
		if len(unknown) == 1 {
			v.Sentence += " 1 part could not be fully checked."
		} else if len(unknown) > 1 {
			v.Sentence += fmt.Sprintf(" %d parts could not be fully checked.", len(unknown))
		}
	} else {
		// of the parts that were checked: a wallet has no signers to
		// check, and a part not checked yet is not counted
		checked := len(work) + len(good) + len(unknown)
		for _, p := range parts {
			if p.Grade == GradeDays {
				checked++
			}
		}
		v.Sentence = fmt.Sprintf("%d of %d parts of %s %s work.", len(work), checked, who, verb(len(work), "needs", "need"))
	}
	var sub []string
	if len(whys) > 0 {
		sub = append(sub, capFirst(strings.Join(whys, ", and "))+".")
	} else if len(work) > 0 {
		sub = append(sub, capFirst(lowerNames(work))+" "+verb(len(work), "needs", "need")+" work.")
	}
	if fixReady {
		sub = append(sub, "Mandate has a fix ready for the money.")
	}
	if len(good) > 0 {
		sub = append(sub, capFirst(lowerNames(good))+" "+verb(len(good), "is", "are")+" good.")
	}
	if len(unknown) > 0 {
		sub = append(sub, capFirst(lowerNames(unknown))+" could not be fully checked.")
	}
	if len(notYet) > 0 {
		sub = append(sub, capFirst(lowerNames(notYet))+" "+verb(len(notYet), "waits", "wait")+" for a first check.")
	}
	if kind == KindWallet {
		sub = append(sub, "Mandate only checks who must sign for a Squads.")
	}
	sub = append(sub, "Select any number to see its source.")
	v.Sub = strings.Join(sub, " ")
	return v
}

// signingWhy names the first signing row that fails, in the reader's
// words, so the verdict says what the signing part says.
func signingWhy(s *Signing) string {
	if s == nil {
		return ""
	}
	for _, r := range s.Rows {
		if r.Grade != setup.Work {
			continue
		}
		switch r.Key {
		case "threshold":
			return "too few signers must approve"
		case "spare":
			return "too few signers could be lost"
		case "timelock":
			return "the waiting time before money moves is too short"
		case "config":
			return "one settings key can change the signers"
		case "limits":
			return "a member can move money alone"
		}
	}
	return ""
}

// workWhy names the one part that needs work, in the reader's words.
var workWhy = map[string]string{
	"signing": "too few signers must approve",
	"money":   "too much is in one token",
	"runway":  "the stablecoins do not last long enough",
}

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// lowerNames joins part names as a sentence says them: "signing and money".
func lowerNames(names []string) string {
	var out []string
	for _, n := range names {
		switch n {
		case "Who must sign":
			n = "who must sign"
		case DaysName:
			n = "the bad market day part"
		}
		out = append(out, strings.ToLower(n[:1])+n[1:])
	}
	return joinAnd(out)
}

func kindWords(kind string) string {
	if kind == KindWallet {
		return "Wallet"
	}
	return "Squads"
}

// holder is how a sentence names what was read: "the treasury" for a
// Squads, "the wallet" otherwise.
func holder(kind string) string {
	if kind == KindWallet {
		return "the wallet"
	}
	return "the treasury"
}

// yours names the holder: anyone may check any address, so it is "this
// wallet" or "this treasury", never "your".
func yours(kind string) string {
	if kind == KindWallet {
		return "this wallet"
	}
	return "this treasury"
}

// whose is the holder's possessive: "this wallet's" or "this treasury's".
func whose(kind string) string {
	if kind == KindWallet {
		return "this wallet's"
	}
	return "this treasury's"
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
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

// daysWords is days to sell as the table prints it.
func daysWords(d float64) string {
	if d < 1 {
		return "Within a day"
	}
	return reading.Display(d, "days")
}
