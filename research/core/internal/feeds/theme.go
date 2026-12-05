package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// ThemeFeed turns the coins that express a theme (leader, catch-up, picks
// and shovels) into finds, so they go through the
// safety check and the Scout and wait in Waiting for your sign-off like any
// other. It reads only the database (the theme scan ranks the coins). A
// proposed theme's coins come too, marked "theme not adopted yet"; a
// dismissed one's never.
//
// Each coin is sent once (theme_members.emitted_at). Catch-up coins are
// capped per theme per week (themes_max_members_to_signoff, default 5), so
// one theme cannot flood sign-off; leaders (at most 2) and picks and
// shovels (at most 3, and only coins CoinGecko knows) are bounded by the
// ranking. A coin already past the Scout, or researched, watched or held,
// is not sent again. Its switch is feed_theme_enabled; nothing is sent while
// the themes stage is off (themes_enabled).
type ThemeFeed struct{ pool *pgxpool.Pool }

// NewTheme builds the feed on the database.
func NewTheme(pool *pgxpool.Pool) *ThemeFeed { return &ThemeFeed{pool: pool} }

func (f *ThemeFeed) Name() string            { return "theme" }
func (f *ThemeFeed) Interval() time.Duration { return 6 * time.Hour }

const themeFeedQuery = `with due as (
		select m.theme_id, m.coingecko_id, coalesce(m.symbol, '') as symbol, coalesce(m.name, '') as name, m.role, coalesce(m.rank, 99) as rank,
		       m.numbers, coalesce(m.reason, '') as reason, t.name as theme, t.slug, t.status, t.market,
		       row_number() over (partition by m.theme_id, m.role order by m.rank nulls last, m.coingecko_id) as n,
		       (select count(*) from theme_members x where x.theme_id = m.theme_id and x.role = 'catch_up' and x.emitted_at > now() - interval '7 days') as sent_week,
		       (select l.symbol from theme_members l where l.theme_id = m.theme_id and l.role = 'leader' and l.removed_at is null order by l.rank nulls last limit 1) as leader
		from theme_members m join themes t on t.id = m.theme_id
		where t.status in ('proposed', 'active', 'weakening') and m.removed_at is null and m.emitted_at is null
		  and m.role in ('leader', 'catch_up', 'shovel')
		  and (m.role <> 'shovel' or exists (select 1 from cg_coins c where c.id = m.coingecko_id)
		       or exists (select 1 from theme_member_daily d where d.coingecko_id = m.coingecko_id))
		  and (m.coingecko_id not like 'us:%' or (t.market = 'stocks' and m.numbers ? 'mic'))
		  and not exists (select 1 from candidates c where ((m.coingecko_id not like 'us:%' and coalesce(c.chain, '') = '' and lower(c.identifier) = lower(m.coingecko_id))
		         or (m.coingecko_id like 'us:%' and c.kind = 'stock' and upper(replace(c.identifier, '.', '-')) = substr(m.coingecko_id, 4)))
		       and c.status in ('scouted', 'picked', 'awaiting_signoff', 'signoff_rejected', 'promoted'))
		  and not exists (select 1 from subjects s where ((s.kind = 'coin' and s.identifier = m.coingecko_id)
		         or (s.kind = 'stock' and m.coingecko_id like 'us:%' and upper(replace(s.identifier, '.', '-')) = substr(m.coingecko_id, 4)))
		       and s.status in ('researched', 'watchlist', 'promoted', 'position'))
	)
	select theme_id::text, coingecko_id, symbol, name, role, rank, numbers, reason, theme, slug, status, coalesce(leader, ''), market
	from due
	where (role <> 'catch_up' or n <= greatest($1::int - sent_week, 0))
	order by theme_id, case role when 'leader' then 0 when 'catch_up' then 1 else 2 end, rank`

// Poll lists the theme coins due, and marks each sent.
func (f *ThemeFeed) Poll(ctx context.Context) ([]Event, error) {
	if !knobs.Bool(ctx, f.pool, "themes_enabled") {
		return nil, nil
	}
	rows, err := f.pool.Query(ctx, themeFeedQuery, knobs.Int(ctx, f.pool, "themes_max_members_to_signoff"))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	type sent struct{ theme, coin string }
	var out []Event
	var marks []sent
	for rows.Next() {
		var themeID, coin, symbol, name, role, reason, theme, slug, status, leader, market string
		var rank int
		var raw []byte
		if err := rows.Scan(&themeID, &coin, &symbol, &name, &role, &rank, &raw, &reason, &theme, &slug, &status, &leader, &market); err != nil {
			rows.Close()
			return nil, err
		}
		nums := map[string]any{}
		_ = json.Unmarshal(raw, &nums)
		sig := map[string]float64{"theme_rank": float64(rank)}
		for _, k := range []string{"rel_btc_30d", "rel_btc_7d", "rel_spy_30d", "rel_spy_7d", "corr_leader", "market_cap", "volume_24h", "dollar_volume_20d", "vol_ratio"} {
			if v, ok := nums[k].(float64); ok {
				sig["theme_"+k] = v
			}
		}
		body, _ := json.Marshal(map[string]any{"theme_id": themeID, "theme": theme, "slug": slug, "role": role, "theme_status": status,
			"adopted": status != "proposed", "numbers": nums, "market": market})
		bench := "BTC"
		if market == "stocks" {
			bench = "SPY"
		}
		ev := Event{
			Feed: f.Name(), Kind: "coin", Identifier: coin, Name: name, Symbol: strings.ToUpper(symbol),
			URL: "https://www.coingecko.com/en/coins/" + coin, SourceURL: "mandate:theme/" + slug, SeenAt: now,
			Signals: sig, Links: map[string]string{"coingecko": "https://www.coingecko.com/en/coins/" + coin},
			Raw: body, Reason: ThemeReasonVs(bench, theme, status, role, strings.ToUpper(symbol), strings.ToUpper(leader), reason, nums),
		}
		if strings.HasPrefix(coin, "us:") {
			// a stock: the candidate is the ticker on its listing (ISO MIC in chain, as the stock identity keeps it)
			tk := strings.TrimPrefix(coin, "us:")
			mic, _ := nums["mic"].(string)
			cik, _ := nums["cik"].(string)
			ev.Kind, ev.Identifier, ev.Chain, ev.Symbol = "stock", tk, mic, tk
			ev.URL, ev.Links = "", map[string]string{}
			if cik != "" {
				ev.URL = "https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&CIK=" + cik
				ev.Links["edgar"] = ev.URL
			}
			ev.Reason = ThemeReasonVs(bench, theme, status, role, tk, strings.ToUpper(strings.TrimPrefix(leader, "us:")), reason, nums)
		}
		out = append(out, ev)
		marks = append(marks, sent{themeID, coin})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, m := range marks {
		if _, err := f.pool.Exec(ctx, `update theme_members set emitted_at = now() where theme_id = $1 and coingecko_id = $2`, m.theme, m.coin); err != nil {
			return out, err
		}
	}
	return out, nil
}

// ThemeReason is why the theme feed listed a coin, in one line: the theme,
// whether it is adopted, and the coin's part in it.
func ThemeReason(theme, status, role, symbol, leader, reason string, nums map[string]any) string {
	return ThemeReasonVs("BTC", theme, status, role, symbol, leader, reason, nums)
}

// ThemeReasonVs is ThemeReason against a benchmark (BTC for a coin, SPY
// for a stock).
func ThemeReasonVs(bench, theme, status, role, symbol, leader, reason string, nums map[string]any) string {
	head := "Theme " + theme
	k30 := "rel_btc_30d"
	if bench != "BTC" {
		k30 = "rel_" + strings.ToLower(bench) + "_30d"
	}
	if status == "proposed" {
		head += " (theme not adopted yet)"
	}
	num := func(k string) (float64, bool) { v, ok := nums[k].(float64); return v, ok }
	switch role {
	case "leader":
		if r, ok := num(k30); ok {
			return fmt.Sprintf("%s: %s leads it, %+.0f%% against %s in 30 days.", head, symbol, r, bench)
		}
		return fmt.Sprintf("%s: %s leads it.", head, symbol)
	case "catch_up":
		if r, ok := num(k30); ok && leader != "" {
			return fmt.Sprintf("%s: %s moves with %s but is only %+.0f%% against %s in 30 days, so it may catch up.", head, symbol, leader, r, bench)
		}
		return fmt.Sprintf("%s: %s may catch up to its leader.", head, symbol)
	case "shovel":
		why := strings.TrimSuffix(strings.TrimSpace(reason), ".")
		if why != "" {
			return fmt.Sprintf("%s: %s is picks and shovels for it (unverified): %s.", head, symbol, lowerFirst(why))
		}
		return fmt.Sprintf("%s: %s is picks and shovels for it (unverified).", head, symbol)
	}
	return head + ": " + symbol + "."
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
