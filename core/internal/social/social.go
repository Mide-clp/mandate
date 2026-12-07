package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/cg"
)

const (
	TelegramRoot = "https://t.me"
	DiscordRoot  = "https://discord.com/api/v10"
	// ClientName is the plain name sent with every read.
	ClientName = "Mandate/1.0 (one read a day of public counts)"
	// LinksAge is how long a coin's channel links are kept before they are
	// looked up again on CoinGecko.
	LinksAge = 7 * 24 * time.Hour
	// DefaultHour is the UTC hour from which the day's readings may start.
	DefaultHour = 18
)

// Reader takes the day's readings.
type Reader struct {
	Pool *pgxpool.Pool
	// CG looks up each coin's links (its Allow counts the calls).
	CG *cg.Client
	// HTTP reads Telegram and Discord. It must not follow redirects (a
	// redirect from t.me/s/ means there is no public preview).
	HTTP *http.Client
	// TelegramRoot and DiscordRoot are the services' addresses (tests point
	// them at a local server).
	TelegramRoot, DiscordRoot string
	Hour                      int
	// Gap is the pause between two reads.
	Gap  time.Duration
	Now  func() time.Time
	Logf func(format string, args ...any)
}

// New builds a Reader with the live addresses.
func New(pool *pgxpool.Pool, c *cg.Client) *Reader {
	return &Reader{
		Pool: pool, CG: c,
		HTTP:         &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		TelegramRoot: TelegramRoot, DiscordRoot: DiscordRoot, Hour: DefaultHour, Gap: time.Second,
	}
}

func (r *Reader) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *Reader) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

// Summary is what one run did.
type Summary struct {
	Day     string
	Coins   int
	Read    int
	Failed  int
	Lookups int
	Refused []string
	Stopped string
}

// errRefused says a service turned a read down; that source stops for the day.
var errRefused = errors.New("refused")

// RunDay takes today's readings for every watch-set coin not yet read today.
// It can run again the same day: a coin and source already stored is skipped.
func (r *Reader) RunDay(ctx context.Context) (Summary, error) {
	return r.run(ctx, false)
}

// RunNew reads only coins outside the watch set that have never been read:
// a coin someone has just started to hold or follow is not kept waiting
// for the day's hour.
func (r *Reader) RunNew(ctx context.Context) (Summary, error) { return r.run(ctx, true) }

func (r *Reader) run(ctx context.Context, onlyNew bool) (Summary, error) {
	day := r.now().Truncate(24 * time.Hour)
	s := Summary{Day: day.Format("2006-01-02")}
	n, err := r.findHeld(ctx)
	s.Lookups += n
	if err != nil {
		s.Stopped = err.Error()
	}
	coins, err := r.coins(ctx, onlyNew)
	if err != nil {
		return s, err
	}
	s.Coins = len(coins)
	refused := map[string]bool{}
	for _, coin := range coins {
		if ctx.Err() != nil {
			return s, ctx.Err()
		}
		t, err := r.have(ctx, day, coin, "telegram")
		if err != nil {
			return s, err
		}
		dd, err := r.have(ctx, day, coin, "discord")
		if err != nil {
			return s, err
		}
		if t && dd {
			continue
		}
		ch, looked, err := r.channels(ctx, coin)
		if looked {
			s.Lookups++
		}
		if err != nil {
			// the day's lookups are used, or CoinGecko failed: try again next run
			s.Stopped = err.Error()
			break
		}
		for _, src := range []string{"telegram", "discord"} {
			if refused[src] {
				continue
			}
			done, err := r.have(ctx, day, coin, src)
			if err != nil {
				return s, err
			}
			if done {
				continue
			}
			rd := Reading{Day: day, CoinID: coin, Source: src}
			name := ch.Telegram
			if src == "discord" {
				name = ch.Discord
			}
			if name == "" {
				rd.Error = "no public " + map[string]string{"telegram": "Telegram channel", "discord": "Discord invite"}[src] + " listed"
			} else if src == "telegram" {
				err = r.telegram(ctx, name, &rd)
			} else {
				err = r.discord(ctx, name, &rd)
			}
			if errors.Is(err, errRefused) {
				refused[src] = true
				s.Refused = append(s.Refused, src)
				r.logf("social: %s turned a read down; no more %s reads today", src, src)
				continue
			}
			if err != nil {
				rd.Error = err.Error()
			}
			if rd.FetchedAt.IsZero() {
				rd.FetchedAt = r.now()
			}
			if err := r.save(ctx, rd); err != nil {
				return s, err
			}
			if rd.Error == "" {
				s.Read++
			} else {
				s.Failed++
			}
		}
	}
	return s, nil
}

// heldSQL is the coins someone holds (and Mandate researches), has on
// their list, or had researched in depth, outside the watch set.
const heldSQL = `select distinct m.mint from (
		select mint from mandate.analyst_holding where judged and read_at > now() - interval '7 days'
		union select mint from mandate.user_list
		union select mint from mandate.research_subject) m
	where m.mint <> '' and not exists (select 1 from mandate.watchset_coin w where w.mint = m.mint)`

// NoCoin marks a held coin CoinGecko does not list: it has no channels.
const NoCoin = "mint:"

// findHeld looks up, on CoinGecko, the channels of held and followed coins
// it has none for (or none newer than LinksAge). It returns the calls made.
func (r *Reader) findHeld(ctx context.Context) (int, error) {
	rows, err := r.Pool.Query(ctx, heldSQL+` and not exists (select 1 from mandate.social_channel c where c.mint = m.mint and c.found_at > $1) order by 1 limit 50`, r.now().Add(-LinksAge))
	if err != nil {
		return 0, err
	}
	mints, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, mint := range mints {
		a, err := r.CG.Get(ctx, "/coins/{id}/contract/{contract_address}", "/coins/solana/contract/"+url.PathEscape(mint), nil)
		if errors.Is(err, cg.ErrAllowanceUsed) || errors.Is(err, cg.ErrNoKey) {
			return n, err
		}
		n++
		var d struct {
			ID string `json:"id"`
		}
		coin, ch := NoCoin+mint, Channels{}
		switch {
		case err == nil && json.Unmarshal(a.Body, &d) == nil && d.ID != "":
			coin, ch = d.ID, LinksOf(a.Body)
		case a.Status == 404:
			// not listed: kept as such, asked again after LinksAge
		default:
			continue // CoinGecko did not answer: the next run asks again
		}
		if _, err := r.Pool.Exec(ctx, `insert into mandate.social_channel (coin_id, telegram, discord, found_at, response_hash, mint)
			values ($1, nullif($2, ''), nullif($3, ''), $4, nullif($5, ''), $6)
			on conflict (coin_id) do update set telegram = excluded.telegram, discord = excluded.discord,
			found_at = excluded.found_at, response_hash = excluded.response_hash, mint = excluded.mint`, coin, ch.Telegram, ch.Discord, r.now(), a.Hash, mint); err != nil {
			return n, err
		}
	}
	return n, nil
}

// coins is the watch set, then the held and followed coins CoinGecko
// lists; onlyNew keeps just the latter that have no reading at all.
func (r *Reader) coins(ctx context.Context, onlyNew bool) ([]string, error) {
	var out []string
	if !onlyNew {
		rows, err := r.Pool.Query(ctx, `select coin_id from mandate.watchset_coin where coin_id <> '' order by rank`)
		if err != nil {
			return nil, err
		}
		if out, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return nil, err
		}
	}
	q := `select c.coin_id from mandate.social_channel c where c.coin_id not like 'mint:%' and c.mint in (` + heldSQL + `)
		and not exists (select 1 from mandate.watchset_coin w where w.coin_id = c.coin_id)`
	if onlyNew {
		q += ` and not exists (select 1 from mandate.social_reading s where s.coin_id = c.coin_id)`
	}
	rows, err := r.Pool.Query(ctx, q+` order by 1`)
	if err != nil {
		return nil, err
	}
	more, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return append(out, more...), err
}

func (r *Reader) have(ctx context.Context, day time.Time, coin, src string) (bool, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `select count(*) from mandate.social_reading where day = $1 and coin_id = $2 and source = $3`, day, coin, src).Scan(&n)
	return n > 0, err
}

// Channels are where a coin's public channels are.
type Channels struct{ Telegram, Discord string }

// channels returns the stored links, looking them up on CoinGecko when they
// are missing or older than LinksAge. looked says a CoinGecko call was made.
func (r *Reader) channels(ctx context.Context, coin string) (Channels, bool, error) {
	var ch Channels
	var tg, dc *string
	var found time.Time
	err := r.Pool.QueryRow(ctx, `select telegram, discord, found_at from mandate.social_channel where coin_id = $1`, coin).Scan(&tg, &dc, &found)
	if err == nil && r.now().Sub(found) < LinksAge {
		if tg != nil {
			ch.Telegram = *tg
		}
		if dc != nil {
			ch.Discord = *dc
		}
		return ch, false, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ch, false, err
	}
	q := url.Values{"localization": {"false"}, "tickers": {"false"}, "market_data": {"false"},
		"community_data": {"false"}, "developer_data": {"false"}, "sparkline": {"false"}}
	a, err := r.CG.Get(ctx, "/coins/{id}", "/coins/"+url.PathEscape(coin), q)
	if err != nil {
		return ch, true, err
	}
	ch = LinksOf(a.Body)
	_, err = r.Pool.Exec(ctx, `insert into mandate.social_channel (coin_id, telegram, discord, found_at, response_hash)
		values ($1, nullif($2, ''), nullif($3, ''), $4, $5)
		on conflict (coin_id) do update set telegram = excluded.telegram, discord = excluded.discord,
		found_at = excluded.found_at, response_hash = excluded.response_hash`, coin, ch.Telegram, ch.Discord, r.now(), a.Hash)
	return ch, true, err
}

// LinksOf reads the Telegram channel and the Discord invite from a CoinGecko
// /coins/{id} answer.
func LinksOf(body []byte) Channels {
	var d struct {
		Links struct {
			Telegram string   `json:"telegram_channel_identifier"`
			Chat     []string `json:"chat_url"`
		} `json:"links"`
	}
	var ch Channels
	if json.Unmarshal(body, &d) != nil {
		return ch
	}
	if h, err := TelegramHandle(d.Links.Telegram); err == nil && d.Links.Telegram != "" {
		ch.Telegram = h
	}
	for _, u := range d.Links.Chat {
		lu := strings.ToLower(u)
		if ch.Telegram == "" && (strings.Contains(lu, "t.me/") || strings.Contains(lu, "telegram.me/")) {
			if h, err := TelegramHandle(u); err == nil {
				ch.Telegram = h
			}
		}
		if ch.Discord == "" && (strings.Contains(lu, "discord.gg/") || strings.Contains(lu, "discord.com/invite/")) {
			if c, err := DiscordCode(u); err == nil {
				ch.Discord = c
			}
		}
	}
	return ch
}

// Reading is one stored row.
type Reading struct {
	Day            time.Time  `json:"day"`
	CoinID         string     `json:"coin_id"`
	Source         string     `json:"source"`
	Handle         string     `json:"handle"`
	Subscribers    *int64     `json:"subscribers"`
	Members        *int64     `json:"members"`
	Online         *int64     `json:"online"`
	PostsInPreview *int       `json:"posts_in_preview"`
	Posts7         *int       `json:"posts_7d"`
	Posts30        *int       `json:"posts_30d"`
	MedianViews    *float64   `json:"median_views"`
	NewestPost     *time.Time `json:"newest_post"`
	ServerFlags    string     `json:"server_flags"`
	URL            string     `json:"url"`
	FetchedAt      time.Time  `json:"fetched_at"`
	Error          string     `json:"error"`
}

// Readings lists a coin's stored readings of the last `days` UTC days,
// newest first: what the fact pack reads instead of asking Telegram or
// Discord again.
func Readings(ctx context.Context, pool *pgxpool.Pool, coinID string, days int) ([]Reading, error) {
	rows, err := pool.Query(ctx, `select day, coin_id, source, coalesce(handle, ''), subscribers, members, online,
		posts_in_preview, posts_7d, posts_30d, median_views::float8, newest_post, coalesce(server_flags, ''), url, fetched_at,
		coalesce(error, '')
		from mandate.social_reading where coin_id = $1 and day > (now() at time zone 'utc')::date - $2::int
		order by day desc, source`, coinID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reading{}
	for rows.Next() {
		var rd Reading
		if err := rows.Scan(&rd.Day, &rd.CoinID, &rd.Source, &rd.Handle, &rd.Subscribers, &rd.Members, &rd.Online,
			&rd.PostsInPreview, &rd.Posts7, &rd.Posts30, &rd.MedianViews, &rd.NewestPost, &rd.ServerFlags, &rd.URL,
			&rd.FetchedAt, &rd.Error); err != nil {
			return nil, err
		}
		out = append(out, rd)
	}
	return out, rows.Err()
}

func (r *Reader) get(ctx context.Context, u, accept string) (int, []byte, error) {
	if r.Gap > 0 {
		select {
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case <-time.After(r.Gap):
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", ClientName)
	req.Header.Set("Accept", accept)
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("could not be reached")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("could not be read")
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
		return resp.StatusCode, nil, errRefused
	}
	return resp.StatusCode, body, nil
}

func (r *Reader) telegram(ctx context.Context, handle string, rd *Reading) error {
	rd.Handle = handle
	rd.URL = r.TelegramRoot + "/" + handle
	status, body, err := r.get(ctx, rd.URL, "text/html")
	if err != nil {
		return err
	}
	rd.FetchedAt = r.now()
	if status == http.StatusNotFound {
		return fmt.Errorf("Telegram has no public channel or group named %s", handle)
	}
	page := ParseTelegramPage(string(body))
	if page.Subscribers == nil && page.Members == nil {
		return fmt.Errorf("t.me/%s shows no subscriber or member count", handle)
	}
	rd.Subscribers, rd.Members, rd.Online = page.Subscribers, page.Members, page.Online
	status, body, err = r.get(ctx, r.TelegramRoot+"/s/"+handle, "text/html")
	if errors.Is(err, errRefused) {
		return nil // the counts are stored; the posts wait for tomorrow
	}
	if err != nil || (status >= 300 && status < 400) || !strings.Contains(string(body), "tgme_widget_message_wrap") {
		return nil // a group, or the preview is turned off: no posts to count
	}
	p := ParseTelegramPreview(string(body))
	var views []float64
	n, n7, n30 := 0, 0, 0
	var newest time.Time
	now := r.now()
	for _, post := range p.Posts {
		if post.Date.IsZero() {
			continue
		}
		n++
		age := now.Sub(post.Date)
		if age <= 7*24*time.Hour {
			n7++
		}
		if age <= 30*24*time.Hour {
			n30++
		}
		if post.Date.After(newest) {
			newest = post.Date
		}
		if post.Views != nil {
			views = append(views, float64(*post.Views))
		}
	}
	if n == 0 {
		return nil
	}
	rd.PostsInPreview, rd.Posts7, rd.Posts30 = &n, &n7, &n30
	rd.NewestPost = &newest
	if m, ok := Median(views); ok {
		rd.MedianViews = &m
	}
	return nil
}

func (r *Reader) discord(ctx context.Context, code string, rd *Reading) error {
	rd.Handle = code
	rd.URL = r.DiscordRoot + "/invites/" + url.PathEscape(code) + "?with_counts=true&with_expiration=true"
	status, body, err := r.get(ctx, rd.URL, "application/json")
	if err != nil {
		return err
	}
	rd.FetchedAt = r.now()
	if status == http.StatusNotFound {
		return fmt.Errorf("Discord invite %s is invalid or expired", code)
	}
	if status != http.StatusOK {
		return fmt.Errorf("Discord answered %d", status)
	}
	var d DiscordInvite
	if err := json.Unmarshal(body, &d); err != nil {
		return fmt.Errorf("Discord's answer could not be read")
	}
	if d.Members == nil {
		return fmt.Errorf("the invite shows no member count")
	}
	rd.Members, rd.Online, rd.ServerFlags = d.Members, d.Online, d.Flags()
	return nil
}

func (r *Reader) save(ctx context.Context, rd Reading) error {
	var errText *string
	if rd.Error != "" {
		errText = &rd.Error
	}
	_, err := r.Pool.Exec(ctx, `insert into mandate.social_reading (day, coin_id, source, handle, subscribers, members, online,
		posts_in_preview, posts_7d, posts_30d, median_views, newest_post, server_flags, url, fetched_at, error)
		values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10, $11, $12, nullif($13, ''), $14, $15, $16)
		on conflict (day, coin_id, source) do nothing`,
		rd.Day, rd.CoinID, rd.Source, rd.Handle, rd.Subscribers, rd.Members, rd.Online, rd.PostsInPreview, rd.Posts7, rd.Posts30,
		rd.MedianViews, rd.NewestPost, rd.ServerFlags, rd.URL, rd.FetchedAt, errText)
	return err
}

// Due says the day's readings may start.
func (r *Reader) Due() bool { return r.now().Hour() >= r.Hour }

// Loop runs RunDay every `every` once the hour is reached, while ready.
// Coins already read today are skipped, so later runs only fill gaps.
func (r *Reader) Loop(ctx context.Context, every time.Duration, ready func() bool) {
	last := ""
	for {
		if ready == nil || ready() {
			run := r.RunNew
			if r.Due() {
				run = r.RunDay
			}
			s, err := run(ctx)
			if err != nil {
				r.logf("social: %v", err)
			} else if s.Read+s.Failed > 0 || s.Day != last {
				r.logf("social: %s: %d coins, %d read, %d without a count, %d link lookups%s", s.Day, s.Coins, s.Read, s.Failed, s.Lookups,
					map[bool]string{true: ", stopped: " + s.Stopped, false: ""}[s.Stopped != ""])
			}
			last = s.Day
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
