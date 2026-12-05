package social

import "testing"

func TestParseCount(t *testing.T) {
	for in, want := range map[string]int64{"5.01K": 5010, "9.36M": 9360000, "5 005": 5005, "1,234": 1234, "5 005": 5005, "12": 12} {
		if got, ok := ParseCount(in); !ok || got != want {
			t.Errorf("ParseCount(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	if _, ok := ParseCount("lots"); ok {
		t.Error("a word is not a count")
	}
}

func TestTelegramHandle(t *testing.T) {
	for in, want := range map[string]string{"@coinchannel": "coinchannel", "https://t.me/s/coinchannel": "coinchannel", "t.me/coinchannel": "coinchannel", "coinchannel": "coinchannel"} {
		if got, err := TelegramHandle(in); err != nil || got != want {
			t.Errorf("TelegramHandle(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"https://t.me/+abcdef", "t.me/joinchat", "ab", "https://t.me/"} {
		if _, err := TelegramHandle(bad); err == nil {
			t.Errorf("TelegramHandle(%q) should fail", bad)
		}
	}
}

func TestParseTelegramPages(t *testing.T) {
	page := `<div class="tgme_page_title" dir="auto"><span>Coin News</span></div><div class="tgme_page_extra">12 345 subscribers</div>`
	p := ParseTelegramPage(page)
	if p.Subscribers == nil || *p.Subscribers != 12345 || p.Title != "Coin News" {
		t.Fatalf("page: %+v", p)
	}
	group := `<div class="tgme_page_extra">2 000 members, 150 online</div>`
	g := ParseTelegramPage(group)
	if g.Members == nil || *g.Members != 2000 || g.Online == nil || *g.Online != 150 {
		t.Fatalf("group: %+v", g)
	}
	prev := `<div class="tgme_channel_info_header_title"><span>Coin News</span></div>
<span class="counter_value">12.3K</span> <span class="counter_type">subscribers</span>
<div class="tgme_widget_message_wrap"><div data-post="coinnews/10"><span class="tgme_widget_message_views">4.1K</span><time datetime="2026-12-04T10:00:00+00:00"></time></div></div>
<div class="tgme_widget_message_wrap"><div data-post="coinnews/11"><span class="tgme_widget_message_views">900</span><time datetime="2026-12-05T10:00:00+00:00"></time></div></div>`
	v := ParseTelegramPreview(prev)
	if len(v.Posts) != 2 || *v.Posts[0].Views != 4100 || v.Counters["subscribers"] != 12300 || v.Posts[1].Date.Day() != 5 {
		t.Fatalf("preview: %+v", v)
	}
	if m, _ := Median([]float64{4100, 900}); m != 2500 {
		t.Fatalf("median %v", m)
	}
}

func TestDiscordAndLinks(t *testing.T) {
	if c, err := DiscordCode("https://discord.gg/abcDEF"); err != nil || c != "abcDEF" {
		t.Fatalf("code %q %v", c, err)
	}
	ch := LinksOf([]byte(`{"links":{"telegram_channel_identifier":"coinnews","chat_url":["https://discord.com/invite/abc-12",""]}}`))
	if ch.Telegram != "coinnews" || ch.Discord != "abc-12" {
		t.Fatalf("links %+v", ch)
	}
	ch = LinksOf([]byte(`{"links":{"telegram_channel_identifier":"","chat_url":["https://t.me/coingroup"]}}`))
	if ch.Telegram != "coingroup" || ch.Discord != "" {
		t.Fatalf("links from chat %+v", ch)
	}
}
