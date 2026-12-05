package social

import (
	"context"
	"os"
	"testing"
)

// TestLiveRead reads one real channel and one real invite when
// SOCIAL_LIVE_TG and SOCIAL_LIVE_DISCORD name them (never in CI).
func TestLiveRead(t *testing.T) {
	tg, dc := os.Getenv("SOCIAL_LIVE_TG"), os.Getenv("SOCIAL_LIVE_DISCORD")
	if tg == "" && dc == "" {
		t.Skip("set SOCIAL_LIVE_TG and SOCIAL_LIVE_DISCORD to read live")
	}
	r := New(nil, nil)
	if tg != "" {
		var rd Reading
		err := r.telegram(context.Background(), tg, &rd)
		t.Logf("telegram %s: err=%v subs=%v members=%v posts=%v/%v/%v views=%v newest=%v", tg, err, deref(rd.Subscribers), deref(rd.Members),
			derefI(rd.PostsInPreview), derefI(rd.Posts7), derefI(rd.Posts30), rd.MedianViews != nil && *rd.MedianViews > 0, rd.NewestPost)
	}
	if dc != "" {
		var rd Reading
		err := r.discord(context.Background(), dc, &rd)
		t.Logf("discord %s: err=%v members=%v online=%v flags=%s", dc, err, deref(rd.Members), deref(rd.Online), rd.ServerFlags)
	}
}

func deref(p *int64) int64 {
	if p == nil {
		return -1
	}
	return *p
}

func derefI(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}
