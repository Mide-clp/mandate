package desk

import (
	"regexp"
	"strconv"
	"strings"
)

// plainReason is one sentence for a raw reason a fact reader wrote ("CoinGecko
// reports total_issues=None for x", "HTTPError: HTTP Error 403"), which may
// join several with "; ". Packs written since 7 Dec carry the sentence
// already (worker facts/plain.py, the same rules); this words the older ones.
// It returns "" when no rule fits, and the caller words it as before.
func plainReason(raw string) string {
	if m := rawDays.FindString(raw); m != "" { // its own "; " is not two parts
		l, _ := plainPart(m)
		return l
	}
	for _, part := range strings.Split(raw, ";") {
		if l, ok := plainPart(strings.TrimSpace(part)); ok {
			return l
		}
	}
	if raw != "" && rawErr.MatchString(raw) {
		return "Mandate could not read the source when it gathered the facts."
	}
	return ""
}

var (
	rawErr     = regexp.MustCompile(`(?i)http ?error|urlerror|ssl|errno|exception|traceback|timed? ?out|rate limit|status \d{3}|\{`)
	rawDays    = regexp.MustCompile(`only (\d+) day\(s\) of Mandate's own (\w+) readings; a condition needs (\d+)`)
	rawHistory = regexp.MustCompile(`needs (\d+) days of history`)
)

func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return strconv.Itoa(n) + " days"
}

// plainPart words one part; ok is false for a part a person cannot use (an
// error the reader hit) or one no rule knows.
func plainPart(p string) (string, bool) {
	low := strings.ToLower(p)
	switch {
	case p == "":
		return "", false
	case rawErr.MatchString(p):
		return "", false
	}
	if m := rawDays.FindStringSubmatch(p); m != nil {
		have, _ := strconv.Atoi(m[1])
		need, _ := strconv.Atoi(m[3])
		return "Mandate has read " + capFirst(m[2]) + " on " + days(have) + " so far and needs " + days(need) + " before it can use it.", true
	}
	if m := rawHistory.FindStringSubmatch(p); m != nil {
		n, _ := strconv.Atoi(m[1])
		return "Mandate has not kept this long enough yet: it needs " + days(n) + " of readings.", true
	}
	for _, r := range []struct {
		has  []string
		line string
	}{
		{[]string{"lists no github repository"}, "CoinGecko lists no code repository for this coin."},
		{[]string{"developer_data", "total_issues", "issue counts"}, "CoinGecko has no code activity for this coin."},
		{[]string{"defillama", "is not a protocol", "tvl history"}, "DefiLlama does not track money kept in this coin's app."},
		{[]string{"no public discord"}, "The project lists no public Discord."},
		{[]string{"discord invite"}, "The project's Discord invite no longer works."},
		{[]string{"no public telegram"}, "The project lists no public Telegram channel."},
		{[]string{"no reading yet"}, "Mandate has not read this yet. It reads community counts once a day."},
		{[]string{"no coingecko_id"}, "CoinGecko does not list this coin."},
		{[]string{"sentiment_votes"}, "CoinGecko has no votes on this coin."},
		{[]string{"no description"}, "CoinGecko has no description of this coin."},
		{[]string{"no start date", "genesis"}, "CoinGecko gives no start date."},
	} {
		for _, h := range r.has {
			if strings.Contains(low, h) {
				return r.line, true
			}
		}
	}
	if strings.ContainsAny(p, "_=") || strings.Contains(" "+low+" ", " none ") {
		return "The source had no number for it when the facts were gathered.", true
	}
	return "", false
}
