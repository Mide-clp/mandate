package desk

import (
	"regexp"
	"testing"
	"time"
)

func TestRawReasonsReadAsPlainWords(t *testing.T) {
	for raw, want := range map[string]string{
		"CoinGecko reports no developer_data.commit_count_4_weeks for jito-governance-token":                                                                 "CoinGecko has no code activity for this coin.",
		"CoinGecko lists no GitHub repository for jito-governance-token; CoinGecko reports total_issues=None for jito-governance-token, cannot form a ratio": "CoinGecko lists no code repository for this coin.",
		"HTTPError: HTTP Error 403: rate limit exceeded; only 0 snapshot(s) of pull_requests_merged for orca, needs 30 days of history":                      "Mandate has not kept this long enough yet: it needs 30 days of readings.",
		"jito-governance-token: 'jito-governance-token' is not a chain DefiLlama tracks; JTO: 'JTO' is not a chain DefiLlama tracks":                         "DefiLlama does not track money kept in this coin's app.",
		"only 1 day(s) of Mandate's own discord readings; a condition needs 5":                                                                               "Mandate has read Discord on 1 day so far and needs 5 days before it can use it.",
		"no discord reading: Discord invite 98SPpykTf5 is invalid or expired":                                                                                "The project's Discord invite no longer works.",
		"HTTPError: HTTP Error 500: Internal Server Error":                                                                                                   "Mandate could not read the source when it gathered the facts.",
		"CoinGecko gives no start date": "CoinGecko gives no start date.",
	} {
		if got := reasonWords(raw); got != want {
			t.Errorf("%q\n got %q\nwant %q", raw, got, want)
		}
	}
	// a reason no rule knows is worded as before
	if got := reasonWords("the project paused its token"); got != "The project paused its token." {
		t.Errorf("unknown: %q", got)
	}
}

func TestEngineMeasureNamesHaveLabels(t *testing.T) {
	raw := regexp.MustCompile(`[._]|^(Dev|Social|Chain|Revenue|Value) `)
	for _, k := range []string{"metrics.social.discord_members", "metrics.dev.commits_4w", "metrics.dev.issue_close_ratio", "metrics.dev.prs_merged_30d",
		"market.dev_stars", "market.dev_forks", "market.dev_prs_merged_total", "metrics.chain.tvl", "metrics.chain.tvl_change_30d",
		"metrics.revenue.fees_1y", "metrics.revenue.fees_30d", "metrics.value.mcap_to_fees", "market.genesis_date", "social.telegram_subscribers"} {
		if l := labelOf(k, "", "JTO"); raw.MatchString(l) {
			t.Errorf("%s reads %q", k, l)
		}
	}
}

func TestEachMissingThingOnce(t *testing.T) {
	c := &Coin{Missing: []Missing{{Group: GroupSocial, Label: "Discord members", Reason: "a"}, {Group: GroupSocial, Label: "Discord members", Reason: "b"}}}
	groupGaps(c)
	if len(c.Missing) != 1 || c.Missing[0].Reason != "a" {
		t.Fatalf("%+v", c.Missing)
	}
}

func TestUnreadNamesTheSourceAndDay(t *testing.T) {
	on := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	for _, c := range []struct{ key, raw, label, want string }{
		{"metrics.revenue.fees_30d", "HTTPError: HTTP Error 500: Internal Server Error", "Fees paid in 30 days", "Mandate could not read DefiLlama for fees paid in 30 days on 7 Dec."},
		{"metrics.dev.commits_4w", "GitHub: HTTPError: HTTP Error 403: rate limit exceeded", "Code changes in 4 weeks", "Mandate could not read GitHub for code changes in 4 weeks on 7 Dec."},
		{"market.ath", "URLError: <urlopen error [Errno -5]>", "Highest price ever", "Mandate could not read CoinGecko for highest price ever on 7 Dec."},
		{"geckoterminal.pool_count", "HTTPError 502", "Pools it trades in", "Mandate could not read GeckoTerminal for pools it trades in on 7 Dec."},
		{"metrics.social.telegram_subscribers", "timeout", "Telegram channel subscribers", "Mandate could not read Telegram for Telegram channel subscribers on 7 Dec."},
		{"something.else", "HTTPError 500", "Something", couldNotRead},
	} {
		if got := unreadLine(c.key, c.raw, c.label, &on); got != c.want {
			t.Errorf("%s: %q", c.key, got)
		}
	}
	if got := unreadLine("metrics.revenue.fees_1y", "HTTPError 500", "Fees paid in a year", nil); got != "Mandate could not read DefiLlama for fees paid in a year." {
		t.Errorf("no day: %q", got)
	}
}
