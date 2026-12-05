// Package social reads a coin's public Telegram channel and Discord server
// once a day and stores the numbers (mandate.social_reading).
//
// Carried from crypto-research-harness worker/worker/data/social.py (the
// Telegram and Discord parts: tg_handle, parse_count, parse_tg_page,
// parse_tg_preview, discord_code, parse_discord_invite), in Go.
package social

import (
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrUnavailable says the source has nothing readable for this name.
var ErrUnavailable = errors.New("not readable")

func unavailable(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUnavailable, fmt.Sprintf(format, args...))
}

var (
	countRe    = regexp.MustCompile(`(?i)^([0-9]*\.?[0-9]+)([KMB]?)$`)
	tagBr      = regexp.MustCompile(`<br\s*/?>`)
	tagAny     = regexp.MustCompile(`<[^>]+>`)
	spaces     = regexp.MustCompile(`\s+`)
	tgNameRe   = regexp.MustCompile(`^[A-Za-z0-9_]{4,32}$`)
	discordRe  = regexp.MustCompile(`^[A-Za-z0-9-]{2,40}$`)
	tgExtra    = regexp.MustCompile(`class="tgme_page_extra">([^<]+)<`)
	tgCountRe  = regexp.MustCompile(`([0-9][0-9 \x{00a0}\x{202f},]*)\s+(subscribers|members|online)`)
	tgTitle    = regexp.MustCompile(`(?s)class="tgme_page_title"[^>]*>(.*?)</div>`)
	tgHdrTitle = regexp.MustCompile(`(?s)class="tgme_channel_info_header_title"[^>]*>(.*?)</div>`)
	tgCounter  = regexp.MustCompile(`class="counter_value">([^<]+)</span>\s*<span class="counter_type">([^<]+)</span>`)
	tgPost     = regexp.MustCompile(`data-post="([^"]+)"`)
	tgTime     = regexp.MustCompile(`<time[^>]*datetime="([^"]+)"`)
	tgViews    = regexp.MustCompile(`class="tgme_widget_message_views">([^<]+)<`)
)

// ParseCount reads "5.01K", "9.36M", "5 005" or "1,234" as an integer
// (abbreviated forms are approximate). ok is false when it is not a count.
func ParseCount(text string) (int64, bool) {
	t := strings.TrimSpace(text)
	for _, s := range []string{"\u00a0", "\u202f", "\u2009", ",", " "} {
		t = strings.ReplaceAll(t, s, "")
	}
	m := countRe.FindStringSubmatch(t)
	if m == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	mult := map[string]float64{"": 1, "K": 1e3, "M": 1e6, "B": 1e9}[strings.ToUpper(m[2])]
	return int64(math.Round(f * mult)), true
}

func clean(fragment string) string {
	fragment = tagBr.ReplaceAllString(fragment, " ")
	fragment = tagAny.ReplaceAllString(fragment, "")
	return strings.TrimSpace(spaces.ReplaceAllString(html.UnescapeString(fragment), " "))
}

// TelegramHandle turns "@name", "name", "t.me/name" or "t.me/s/name" into a
// public channel name.
func TelegramHandle(raw string) (string, error) {
	h := strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if strings.Contains(h, "t.me/") || strings.Contains(h, "telegram.me/") {
		u := h
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		p, err := url.Parse(u)
		if err != nil {
			return "", unavailable("not a Telegram link")
		}
		var parts []string
		for _, s := range strings.Split(strings.Trim(p.Path, "/"), "/") {
			if s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 && parts[0] == "s" {
			parts = parts[1:]
		}
		if len(parts) == 0 {
			return "", unavailable("no Telegram channel name in the link")
		}
		h = parts[0]
	}
	if strings.HasPrefix(h, "+") || strings.EqualFold(h, "joinchat") {
		return "", unavailable("a private Telegram invite has no public preview")
	}
	if !tgNameRe.MatchString(h) {
		return "", unavailable("%q is not a public Telegram name", raw)
	}
	return h, nil
}

// TelegramPage is what t.me/<name> shows: the exact count line.
type TelegramPage struct {
	Line                         string
	Title                        string
	Subscribers, Members, Online *int64
}

// ParseTelegramPage reads the t.me/<name> page.
func ParseTelegramPage(text string) TelegramPage {
	var out TelegramPage
	if m := tgExtra.FindStringSubmatch(text); m != nil {
		out.Line = clean(m[1])
	}
	for _, m := range tgCountRe.FindAllStringSubmatch(out.Line, -1) {
		n, ok := ParseCount(m[1])
		if !ok {
			continue
		}
		v := n
		switch m[2] {
		case "subscribers":
			out.Subscribers = &v
		case "members":
			out.Members = &v
		case "online":
			out.Online = &v
		}
	}
	if m := tgTitle.FindStringSubmatch(text); m != nil {
		out.Title = clean(m[1])
	}
	return out
}

// Post is one post in the t.me/s/<name> preview.
type Post struct {
	ID    string
	Date  time.Time
	Views *int64
}

// TelegramPreview is what t.me/s/<name> shows.
type TelegramPreview struct {
	Title    string
	Counters map[string]int64
	Posts    []Post
}

// ParseTelegramPreview reads the t.me/s/<name> page.
func ParseTelegramPreview(text string) TelegramPreview {
	out := TelegramPreview{Counters: map[string]int64{}}
	if m := tgHdrTitle.FindStringSubmatch(text); m != nil {
		out.Title = clean(m[1])
	}
	for _, m := range tgCounter.FindAllStringSubmatch(text, -1) {
		if n, ok := ParseCount(m[1]); ok {
			out.Counters[strings.TrimSpace(m[2])] = n
		}
	}
	blocks := strings.Split(text, `<div class="tgme_widget_message_wrap`)
	for _, b := range blocks[1:] {
		pm := tgPost.FindStringSubmatch(b)
		if pm == nil {
			continue
		}
		p := Post{ID: pm[1]}
		if tm := tgTime.FindStringSubmatch(b); tm != nil && len(tm[1]) >= 19 {
			if t, err := time.Parse("2006-01-02T15:04:05", tm[1][:19]); err == nil {
				p.Date = t.UTC()
			}
		}
		if vm := tgViews.FindStringSubmatch(b); vm != nil {
			if n, ok := ParseCount(vm[1]); ok {
				p.Views = &n
			}
		}
		out.Posts = append(out.Posts, p)
	}
	return out
}

// Median of the values; ok is false for none.
func Median(xs []float64) (float64, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2], true
	}
	return (s[n/2-1] + s[n/2]) / 2, true
}

// DiscordCode turns an invite link or code into the code.
func DiscordCode(raw string) (string, error) {
	c := strings.TrimSpace(raw)
	if strings.Contains(c, "/") {
		u := c
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		p, err := url.Parse(u)
		if err != nil {
			return "", unavailable("not a Discord link")
		}
		parts := strings.Split(strings.Trim(p.Path, "/"), "/")
		c = parts[len(parts)-1]
	}
	if !discordRe.MatchString(c) {
		return "", unavailable("%q is not a Discord invite code or link", raw)
	}
	return c, nil
}

// DiscordInvite is the part of discord.com/api/v10/invites/<code> read.
type DiscordInvite struct {
	Guild *struct {
		Name     string   `json:"name"`
		Features []string `json:"features"`
	} `json:"guild"`
	Members *int64 `json:"approximate_member_count"`
	Online  *int64 `json:"approximate_presence_count"`
}

// Flags are the server's features Discord grants or a server opts into.
func (d DiscordInvite) Flags() string {
	if d.Guild == nil {
		return "none"
	}
	have := map[string]bool{}
	for _, f := range d.Guild.Features {
		have[f] = true
	}
	var out []string
	for _, f := range []string{"VERIFIED", "PARTNERED", "COMMUNITY", "DISCOVERABLE"} {
		if have[f] {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}
