package themes

import (
	"fmt"
	"strconv"
	"strings"
)

func formatFloat(v float64, places int) string { return strconv.FormatFloat(v, 'f', places, 64) }

// usd is a compact dollar figure: $1.2B, $340M, $12k.
func usd(v float64) string {
	switch a := v; {
	case a >= 1e12:
		return "$" + trim(v/1e12, 1) + "T"
	case a >= 1e9:
		return "$" + trim(v/1e9, 1) + "B"
	case a >= 1e6:
		return "$" + trim(v/1e6, 0) + "M"
	case a >= 1e3:
		return "$" + trim(v/1e3, 0) + "k"
	}
	return "$" + trim(v, 0)
}

func sym(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s)
}

// benchOf is the benchmark a reading is against, as sentences say it.
func benchOf(n CoinNumbers) string {
	if n.Bench == "" {
		return "BTC"
	}
	return n.Bench
}

func leaderReason(symbol string, n CoinNumbers) string {
	mc := usd(n.MarketCap) + " market cap"
	if n.MarketCap <= 0 {
		mc = "market cap not confirmed"
	}
	return fmt.Sprintf("%s led: %s against %s in 30 days on %sx its usual volume, %s.",
		sym(symbol), pct(n.RelBTC30), benchOf(n), trim(n.VolRatio, 1), mc)
}

func catchUpReason(symbol, leader string, n, lead CoinNumbers) string {
	b := benchOf(n)
	return fmt.Sprintf("%s moves with %s (correlation %s against %s) but is %s against %s in 30 days to %s's %s.",
		sym(symbol), sym(leader), trim(n.CorrLeader, 2), b, pct(n.RelBTC30), b, sym(leader), pct(lead.RelBTC30))
}

// StatusWord is a status as the console names it.
func StatusWord(status string) string {
	switch status {
	case "candidate":
		return "Watching"
	case "proposed":
		return "Proposed"
	case "active":
		return "Active"
	case "weakening":
		return "Weakening"
	case "invalidated":
		return "Invalidated"
	case "expired":
		return "Expired"
	case "dismissed":
		return "Dismissed"
	}
	return status
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
