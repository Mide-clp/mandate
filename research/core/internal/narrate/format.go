package narrate

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/roles"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// FormatUSD prints a known cost through the ledger's one money rule
// (ledger.FormatUSD): three decimals below $1 ("$0.610", "$0.000" for a
// known zero, "<$0.001" for a value that rounds to zero), two at or above.
// The float is converted by its shortest decimal form, so 0.0045 rounds
// half up to $0.005. Callers that do not know a cost print "unpriced" or
// nothing, never this function's "$0.000".
func FormatUSD(x float64) string {
	if x < 0 {
		x = 0
	}
	return ledger.FormatUSD(decimal.NewFromFloat(x))
}

// FormatUSDCompact prints a market figure such as liquidity or a gate
// threshold: cost format under $1,000, then "$120k", then "$2.1M".
func FormatUSDCompact(x float64) string {
	switch {
	case x < 1000:
		if x == math.Trunc(x) {
			return fmt.Sprintf("$%.0f", x)
		}
		return FormatUSD(x)
	case x < 1_000_000:
		return fmt.Sprintf("$%sk", trimFloat(x/1000, 0))
	default:
		return fmt.Sprintf("$%sM", trimFloat(x/1_000_000, 1))
	}
}

// FormatTokens prints a token count: integer below 1000, one decimal k
// below 10k, integer k to 999k, one decimal M above.
func FormatTokens(n int64) string {
	f := float64(n)
	switch {
	case n < 1000:
		return fmt.Sprintf("%d", n)
	case n < 10_000:
		return fmt.Sprintf("%.1fk", f/1000)
	case n < 1_000_000:
		return fmt.Sprintf("%dk", int64(math.Round(f/1000)))
	default:
		return fmt.Sprintf("%.1fM", f/1_000_000)
	}
}

// FormatDuration prints an elapsed time: "14 s", "2 min 10 s", "11 min",
// "1 h 04 min".
func FormatDuration(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	if s < 0 {
		s = 0
	}
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 600:
		if s%60 == 0 {
			return fmt.Sprintf("%d min", s/60)
		}
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	case s < 3600:
		return fmt.Sprintf("%d min", int64(math.Round(float64(s)/60)))
	default:
		return fmt.Sprintf("%d h %02d min", s/3600, (s%3600)/60)
	}
}

// Clock prints hh:mm UTC, the only clock form a sentence uses.
func Clock(t time.Time) string {
	return t.UTC().Format("15:04")
}

// ClockSeconds prints hh:mm:ss UTC for the tape's timestamp column.
func ClockSeconds(t time.Time) string {
	return t.UTC().Format("15:04:05")
}

// ClockOrDate prints hh:mm when t is on the same UTC day as now, else
// "Wed 8 Oct 14:02".
func ClockOrDate(t, now time.Time) string {
	t, now = t.UTC(), now.UTC()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return Clock(t)
	}
	return fmt.Sprintf("%s %d %s %s", t.Format("Mon"), t.Day(), t.Format("Jan"), Clock(t))
}

// FormatRelative is only for the digest divider, the presence strip and
// the freshness line: "Now" under a minute, then "4 min ago", "2 h ago".
func FormatRelative(d time.Duration) string {
	if d < time.Minute {
		return "Now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
}

// Score prints "{n}/100".
func Score(x float64) string {
	return fmt.Sprintf("%d/100", int(math.Round(x)))
}

// Band is the scout's word for a score: strong at 70 and above, fair from
// 40 to 69, weak below 40.
func Band(score float64) string {
	switch {
	case score >= 70:
		return "strong"
	case score >= 40:
		return "fair"
	default:
		return "weak"
	}
}

// ConfidenceWord maps a probability to the closed confidence set.
func ConfidenceWord(p float64) string {
	switch {
	case p >= 0.9:
		return "very likely"
	case p >= 0.7:
		return "likely"
	case p >= 0.4:
		return "as likely as not"
	case p >= 0.2:
		return "unlikely"
	default:
		return "very unlikely"
	}
}

// countWord spells small counts the way the copy does ("three 529
// responses"); ten and above stay digits.
func countWord(n int) string {
	words := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprintf("%d", n)
}

// plural appends s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// trimFloat prints a float with at most prec decimals and no trailing zeros.
func trimFloat(x float64, prec int) string {
	s := fmt.Sprintf("%.*f", prec, x)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// titleRole turns a role id into its actor form: "project_researcher" to
// "Project researcher".
func titleRole(role string) string {
	// a market's own devil's advocate or final review (contrarian_equity)
	// is named as the crypto one is, by its stage in the roles registry
	switch roles.StageOf(strings.TrimSpace(role)) {
	case roles.Challenge:
		return "Contrarian"
	case roles.Review:
		return events.ActorSynthesis
	}
	role = strings.TrimSpace(strings.ReplaceAll(role, "_", " "))
	if role == "" {
		return "Role"
	}
	return strings.ToUpper(role[:1]) + role[1:]
}

// shortID prints a hash or uuid at seven characters.
func shortID(id string) string {
	if len(id) > 12 {
		return id[:7]
	}
	return id
}
