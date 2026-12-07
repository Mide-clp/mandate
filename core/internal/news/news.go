// Package news reads the news on each coin Mandate covers, on Mandate's own
// schedule and with no AI: a news search by the coin's name and ticker, and
// the crypto news sites' own feeds filtered to items that name the coin.
// What it stores is shared by everyone who opens the coin.
package news

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// SearchRoot is the news search (an RSS answer).
	SearchRoot = "https://news.google.com/rss/search"
	// Every is how often a coin's news is read again.
	Every = 6 * time.Hour
	// Keep is how old a stored item may be before it is dropped.
	Keep = 30 * 24 * time.Hour
	// PerPass is the most coins read in one pass.
	PerPass = 80
)

// Feed is one news site's own feed.
type Feed struct{ Name, URL string }

// Feeds are the crypto news sites read on every pass.
var Feeds = []Feed{
	{"Cointelegraph", "https://cointelegraph.com/rss"},
	{"Decrypt", "https://decrypt.co/feed"},
	{"The Block", "https://www.theblock.co/rss.xml"},
}

// Item is one stored headline.
type Item struct {
	Title     string     `json:"title"`
	URL       string     `json:"url"`
	Publisher string     `json:"publisher"`
	Source    string     `json:"source"` // search, or the site's name
	Published *time.Time `json:"published_at"`
}

// Coin is one coin whose news is read.
type Coin struct{ Mint, Symbol, Name string }

// Reader reads and stores.
type Reader struct {
	Pool       *pgxpool.Pool
	HTTP       *http.Client
	SearchRoot string
	Feeds      []Feed
	// Gap is the pause between two reads.
	Gap  time.Duration
	Now  func() time.Time
	Logf func(format string, args ...any)
}

// New builds a Reader with the live addresses.
func New(pool *pgxpool.Pool) *Reader {
	return &Reader{Pool: pool, HTTP: &http.Client{Timeout: 25 * time.Second}, SearchRoot: SearchRoot, Feeds: Feeds, Gap: time.Second}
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

type entry struct {
	Title   string `xml:"title"`
	Link    string `xml:"-"`
	Links   []link `xml:"link"`
	Desc    string `xml:"description"`
	Summary string `xml:"summary"`
	Pub     string `xml:"pubDate"`
	Updated string `xml:"updated"`
	Source  string `xml:"source"`
}

type link struct {
	Href string `xml:"href,attr"`
	Text string `xml:",chardata"`
}

// Parse reads the items of an RSS or Atom answer.
func Parse(body []byte) []entry {
	var out []entry
	d := xml.NewDecoder(strings.NewReader(string(body)))
	d.Strict = false
	for {
		t, err := d.Token()
		if err != nil {
			return out
		}
		if se, ok := t.(xml.StartElement); ok && (se.Name.Local == "item" || se.Name.Local == "entry") {
			var e entry
			if d.DecodeElement(&e, &se) == nil {
				for _, l := range e.Links {
					if e.Link = strings.TrimSpace(first(l.Href, l.Text)); e.Link != "" {
						break
					}
				}
				out = append(out, e)
			}
		}
	}
}

func when(s string) *time.Time {
	s = strings.TrimSpace(s)
	for _, f := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC822Z, time.RFC822} {
		if t, err := time.Parse(f, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

var (
	noise  = regexp.MustCompile(`[^a-z0-9 ]+`)
	suffix = regexp.MustCompile(`\s+-\s+[A-Za-z0-9 .'&]+$`)
	tags   = regexp.MustCompile(`<[^>]+>`)
)

// titleKey is a headline with its " - Publisher" ending, case and
// punctuation taken off: the same story counts once.
func titleKey(title string) string {
	t := noise.ReplaceAllString(strings.ToLower(suffix.ReplaceAllString(strings.TrimSpace(title), "")), " ")
	return strings.Join(strings.Fields(t), " ")
}

// names says whether text names the coin: its name, or its ticker as a
// word in capitals (a ticker of one or two letters is not looked for).
// noise matches pages that name a coin and tell nothing about it: price
// converters, price forecasts, how-to-buy guides and live price pages.
var noPage = regexp.MustCompile(`(?i)^\s*convert\s+\d|\bprice prediction\b|\bprice forecast\b|\bhow to buy\b|\bwhere to buy\b|\blive price\b|\bprice today\b|\bprice chart\b|\bto (usd|eur|gbp|inr|pln|huf|try|brl|php|idr|ngn|jpy|krw|aud|cad)\b.*\b(convert|calculator|exchange rate)\b|\b(converter|calculator)\b|\bcoin price\s*\|`)

// Noise reports whether a headline is such a page.
func Noise(title string) bool { return noPage.MatchString(title) }

func names(c Coin, text string) bool {
	if Noise(text) {
		return false
	}
	if n := strings.TrimSpace(c.Name); len(n) >= 3 {
		if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(n) + `\b`).MatchString(text) {
			return true
		}
	}
	if s := strings.ToUpper(strings.TrimSpace(c.Symbol)); len(s) >= 3 {
		return regexp.MustCompile(`(^|[^A-Za-z0-9])\$?` + regexp.QuoteMeta(s) + `($|[^A-Za-z0-9])`).MatchString(text)
	}
	return false
}

func (r *Reader) get(ctx context.Context, u string) ([]byte, error) {
	if r.Gap > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(r.Gap):
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; news reader)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return nil, errors.New("no answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// Due lists the coins whose news is older than Every or never read: coins
// a user brought (held, on a list, or entered for research).
func (r *Reader) Due(ctx context.Context) ([]Coin, error) {
	rows, err := r.Pool.Query(ctx, `with c as (
			select mint, symbol, coalesce(name, '') as name, 1 as o from mandate.analyst_holding where judged and read_at > now() - interval '7 days'
			union all select mint, symbol, name, 2 from mandate.user_list
			union all select r.mint, coalesce(c.symbol, ''), coalesce(c.name, ''), 3 from mandate.research_subject r
				left join mandate.coin_research c on c.mint = r.mint),
		one as (select distinct on (mint) mint, symbol, name from c where mint <> '' and symbol <> '' order by mint, o, name desc)
		select one.mint, one.symbol, one.name from one left join mandate.coin_news_read n on n.mint = one.mint
		where n.read_at is null or n.read_at < $1 order by n.read_at nulls first, one.mint limit $2`, r.now().Add(-Every), PerPass)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Coin, error) {
		var c Coin
		return c, row.Scan(&c.Mint, &c.Symbol, &c.Name)
	})
}

// Run reads the news of every coin that is due. It returns how many coins
// were read and how many new items were stored.
func (r *Reader) Run(ctx context.Context) (coins, stored int, err error) {
	due, err := r.Due(ctx)
	if err != nil || len(due) == 0 {
		return 0, 0, err
	}
	type site struct {
		name  string
		items []entry
	}
	var sites []site
	for _, f := range r.Feeds {
		body, err := r.get(ctx, f.URL)
		if err != nil {
			r.logf("news: %s: %v", f.Name, err)
			continue
		}
		sites = append(sites, site{f.Name, Parse(body)})
	}
	cut := r.now().Add(-Keep)
	for _, c := range due {
		if ctx.Err() != nil {
			return coins, stored, ctx.Err()
		}
		var items []Item
		problem := ""
		q := c.Symbol + " crypto"
		if c.Name != "" && !strings.EqualFold(c.Name, c.Symbol) {
			q = `"` + c.Name + `" ` + c.Symbol + " crypto"
		}
		body, err := r.get(ctx, r.SearchRoot+"?"+url.Values{"q": {q}, "hl": {"en-US"}, "gl": {"US"}, "ceid": {"US:en"}}.Encode())
		if err != nil {
			problem = "search: " + err.Error()
		}
		for _, e := range Parse(body) {
			// the search is loose: keep what names the coin in its headline
			if !names(c, e.Title) {
				continue
			}
			pub := strings.TrimSpace(e.Source)
			title := strings.TrimSpace(e.Title)
			if pub != "" {
				title = strings.TrimSuffix(title, " - "+pub)
			}
			items = append(items, Item{Title: title, URL: strings.TrimSpace(e.Link), Publisher: pub, Source: "search", Published: when(first(e.Pub, e.Updated))})
		}
		for _, s := range sites {
			for _, e := range s.items {
				if !names(c, e.Title+" "+tags.ReplaceAllString(first(e.Desc, e.Summary), " ")) {
					continue
				}
				items = append(items, Item{Title: strings.TrimSpace(e.Title), URL: strings.TrimSpace(e.Link), Publisher: s.name, Source: s.name, Published: when(first(e.Pub, e.Updated))})
			}
		}
		found := 0
		for _, it := range items {
			key := titleKey(it.Title)
			if key == "" || !strings.HasPrefix(it.URL, "http") || (it.Published != nil && it.Published.Before(cut)) {
				continue
			}
			tag, err := r.Pool.Exec(ctx, `insert into mandate.coin_news (mint, title_key, title, url, publisher, source, published_at, read_at)
				values ($1,$2,$3,$4,$5,$6,$7,$8) on conflict (mint, title_key) do nothing`, c.Mint, key, it.Title, it.URL, it.Publisher, it.Source, it.Published, r.now())
			if err != nil {
				return coins, stored, err
			}
			found++
			stored += int(tag.RowsAffected())
		}
		if _, err := r.Pool.Exec(ctx, `insert into mandate.coin_news_read (mint, read_at, found, error) values ($1,$2,$3,$4)
			on conflict (mint) do update set read_at = excluded.read_at, found = excluded.found, error = excluded.error`, c.Mint, r.now(), found, problem); err != nil {
			return coins, stored, err
		}
		coins++
	}
	_, err = r.Pool.Exec(ctx, `delete from mandate.coin_news where coalesce(published_at, read_at) < $1`, cut)
	return coins, stored, err
}

func first(a ...string) string {
	for _, s := range a {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// Latest lists a coin's newest stored items, and when its news was last read.
func Latest(ctx context.Context, pool *pgxpool.Pool, mint string, n int) ([]Item, *time.Time, error) {
	var at *time.Time
	if err := pool.QueryRow(ctx, `select read_at from mandate.coin_news_read where mint = $1`, mint).Scan(&at); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}
	rows, err := pool.Query(ctx, `select title, url, publisher, source, published_at from mandate.coin_news where mint = $1
		order by published_at desc nulls last, read_at desc limit $2`, mint, n*6)
	if err != nil {
		return nil, at, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Item, error) {
		var it Item
		return it, row.Scan(&it.Title, &it.URL, &it.Publisher, &it.Source, &it.Published)
	})
	// pages stored before a kind of page was known as noise (converters,
	// forecasts) must not crowd the real news out of the newest n
	kept := items[:0]
	for _, it := range items {
		if !Noise(it.Title) && len(kept) < n {
			kept = append(kept, it)
		}
	}
	return kept, at, err
}

// Loop runs Run every `every`.
func (r *Reader) Loop(ctx context.Context, every time.Duration) {
	for {
		if coins, stored, err := r.Run(ctx); err != nil {
			r.logf("news: %v", err)
		} else if coins > 0 {
			r.logf("news: read %d coins, %d new items", coins, stored)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
