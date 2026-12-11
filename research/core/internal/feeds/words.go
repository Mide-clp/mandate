package feeds

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// compactUSD prints money the way the console does: $940, $3.1k, $1.2M.
func compactUSD(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	f := func(x float64, unit string) string {
		t := strconv.FormatFloat(math.Round(x*10)/10, 'f', 1, 64)
		return sign + "$" + strings.TrimSuffix(t, ".0") + unit
	}
	switch {
	case v >= 1e9:
		return f(v/1e9, "B")
	case v >= 1e6:
		return f(v/1e6, "M")
	case v >= 1e3:
		return f(v/1e3, "k")
	}
	return sign + "$" + strconv.FormatFloat(math.Round(v), 'f', 0, 64)
}

// plainCount prints a whole count with thousands commas.
func plainCount(v float64) string {
	n := int64(math.Round(v))
	s := strconv.FormatInt(n, 10)
	if n < 0 {
		return s
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// signedPct prints a change: "+34%", "-12%".
func signedPct(v float64) string {
	r := math.Round(v)
	if r > 0 {
		return fmt.Sprintf("+%.0f%%", r)
	}
	return fmt.Sprintf("%.0f%%", r)
}

// daysWord prints an age in days: "today", "1 day", "12 days".
func daysWord(d time.Duration) string {
	n := int(d.Hours() / 24)
	switch {
	case n <= 0:
		return "today"
	case n == 1:
		return "1 day ago"
	}
	return strconv.Itoa(n) + " days ago"
}

// ReasonFor rebuilds a find's "why found" line from what a feed stored
// (its name, signals and when it was first seen), for rows found before
// feeds wrote a reason, and for any feed that set none. The live feeds
// write richer lines themselves.
func ReasonFor(feed string, signals map[string]float64, firstSeen time.Time) string {
	switch feed {
	case "dexscreener":
		if a, ok := signals["boost_amount"]; ok {
			if a > 0 {
				return fmt.Sprintf("Paid DexScreener boost (%s boosts)", plainCount(a))
			}
			return "Paid DexScreener boost"
		}
		return "Paid DexScreener profile"
	case "coingecko":
		return "Trending search on CoinGecko"
	case "defillama":
		if at, ok := signals["listed_at"]; ok && at > 0 {
			listed := time.Unix(int64(at), 0)
			if firstSeen.Sub(listed) <= llamaNewDays*24*time.Hour {
				return "New on DefiLlama, listed " + daysWord(firstSeen.Sub(listed))
			}
		}
		if ch, ok := signals["tvl_change_7d_pct"]; ok {
			return tvlWords(ch, signals["tvl_usd"])
		}
		return "Listed on DefiLlama"
	case "defillama_fees":
		return feesWords(signals["fees_change_7d_pct"], signals["fees_7d_usd"])
	case "geckoterminal":
		return "Trending on GeckoTerminal"
	case "exchange_listings":
		return "Newly listed on an exchange"
	case "mispricing":
		if g, ok := signals["gap_now_pct"]; ok {
			if g > 0 {
				return fmt.Sprintf("Price %.0f%% below its fair value", g)
			}
			return fmt.Sprintf("Price %.0f%% above its fair value", -g)
		}
		return "Price outside its fair value range"
	case "theme":
		if r, ok := signals["theme_rel_btc_30d"]; ok {
			return fmt.Sprintf("Part of a theme, %+.0f%% against Bitcoin in 30 days", r)
		}
		return "Part of a theme"
	case "manual":
		return "Added by you"
	}
	if feed == "" {
		return ""
	}
	return "Listed by " + feed
}

func tvlWords(change, tvl float64) string {
	verb := "up"
	if change < 0 {
		verb = "down"
	}
	s := fmt.Sprintf("Money locked %s %.0f%% in 7 days", verb, math.Abs(change))
	if tvl > 0 {
		s += " to " + compactUSD(tvl)
	}
	return s
}

func feesWords(change, week float64) string {
	s := fmt.Sprintf("Fees up %.0f%% in 7 days", change)
	if week > 0 {
		s += " to " + compactUSD(week) + " a week"
	}
	return s
}
