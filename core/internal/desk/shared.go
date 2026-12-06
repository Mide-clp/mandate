package desk

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/mide-clp/mandate/internal/news"
	"github.com/mide-clp/mandate/internal/social"
)

// shared adds what Mandate reads on its own schedule for everyone, with no
// AI, to a coin that has none of it from a note: the day's Telegram and
// Discord counts, and the latest news. Reading it asks no provider.
func (s *Service) shared(ctx context.Context, c *Coin) {
	if c.Mint == "" || s.Pool == nil {
		return
	}
	if len(c.News) == 0 {
		if items, at, err := news.Latest(ctx, s.Pool, c.Mint, 12); err == nil {
			c.NewsReadAt = at
			for _, it := range items {
				n := News{Title: it.Title, URL: it.URL, Publisher: it.Publisher}
				if it.Published != nil {
					n.Published = it.Published.UTC().Format(time.RFC3339)
				}
				c.News = append(c.News, n)
			}
		}
	}
	for _, f := range c.Facts {
		if f.Group == GroupSocial {
			return
		}
	}
	var coin string
	if err := s.Pool.QueryRow(ctx, `select coin_id from (
		select coin_id, 0 as o from mandate.watchset_coin where mint = $1 and coin_id <> ''
		union all select coin_id, 1 from mandate.social_channel where mint = $1) k order by o limit 1`, c.Mint).Scan(&coin); err != nil {
		return
	}
	rs, err := social.Readings(ctx, s.Pool, coin, 30)
	if err != nil {
		return
	}
	type measure struct {
		key, source string
		of          func(social.Reading) *int64
	}
	for _, m := range []measure{
		{"telegram_subscribers", "telegram", func(r social.Reading) *int64 { return r.Subscribers }},
		{"discord_members", "discord", func(r social.Reading) *int64 { return r.Members }},
		{"discord_online", "discord", func(r social.Reading) *int64 { return r.Online }},
	} {
		var newest *social.Reading
		trend := []TrendPoint{}
		for i := len(rs) - 1; i >= 0; i-- { // oldest first
			r := rs[i]
			v := m.of(r)
			if r.Source != m.source || r.Error != "" || v == nil {
				continue
			}
			trend = append(trend, TrendPoint{At: r.Day, Value: float64(*v)})
			newest = &rs[i]
		}
		if newest == nil {
			continue
		}
		v := float64(*m.of(*newest))
		at := newest.FetchedAt.UTC()
		f := Fact{N: len(c.Facts) + 1, Key: m.key, Group: GroupSocial, Label: labelOf(m.key, "", c.Symbol), Display: thousands(int64(v)),
			Source: map[string]string{"telegram": "Telegram", "discord": "Discord"}[m.source], Where: newest.URL, AsOf: &at,
			Used: []string{}, Trend: []TrendPoint{}, measure: m.key, value: &v}
		if len(trend) > 1 {
			f.Trend = trend
			f.Sub = movedWords(trend[0].Value, v, len(trend))
		}
		c.Facts = append(c.Facts, f)
	}
}

// newsLevel words the News tile from the shared read when no note did.
func (s *Service) newsLevel(c *Coin, sym string) {
	if l, ok := c.Checks[GroupNews]; !ok || l.Level != "unknown" || c.NewsReadAt == nil {
		return
	}
	n := len(c.News)
	if n == 0 {
		c.Checks[GroupNews] = Level{"ok", fmt.Sprintf("Mandate found no news on %s in the last 30 days.", sym)}
		return
	}
	c.Checks[GroupNews] = Level{"ok", fmt.Sprintf("Mandate read %d %s on %s. No condition rests on the news.", n, plural(n, "headline", "headlines"), sym)}
}

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// movedWords says how a count moved over the days read.
func movedWords(from, to float64, days int) string {
	if from <= 0 {
		return ""
	}
	p := (to - from) / from * 100
	switch {
	case p > -0.05 && p < 0.05:
		return fmt.Sprintf("Flat over %d days of readings", days)
	case p > 0:
		return fmt.Sprintf("Up %.1f%% over %d days of readings", p, days)
	}
	return fmt.Sprintf("Down %.1f%% over %d days of readings", -p, days)
}
