package themes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// gdeltFake answers GDELT with status (200 serves a 3 month timeline of 10
// articles a day, 30 in the last week) and counts the calls.
func gdeltFake(t *testing.T, status *int) (*httptest.Server, *int) {
	t.Helper()
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/doc/doc", func(w http.ResponseWriter, r *http.Request) {
		calls++
		if *status != 200 {
			w.WriteHeader(*status)
			return
		}
		var data []string
		end := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
		for k := 89; k >= 0; k-- {
			v := "10"
			if k < 7 {
				v = "30"
			}
			data = append(data, `{"date": "`+end.AddDate(0, 0, -k).Format("20060102T150405Z")+`", "value": `+v+`}`)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"timeline": [{"series": "Article Count", "data": [` + strings.Join(data, ",") + `]}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func newsTheme(t *testing.T, pool *pgxpool.Pool, slug, name string) Theme {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	th, err := Create(ctx, tx, NewTheme{Slug: slug, Name: name, Source: "operator", Status: "active", CreatedBy: "operator", Terms: []string{name, "[Coin A]"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return th
}

// One theme a night in rotation, one try a call: a 429 makes one call, not
// three; the retry waits an hour, stops after NewsAttempts, and a good read
// stores the timeline, the velocity signal and moves the rotation on.
func TestNewsRotationAndRetry(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	a := newsTheme(t, pool, "tt-news-a", "Alpha theme")
	b := newsTheme(t, pool, "tt-news-b", "Beta theme")
	status := 429
	srv, calls := gdeltFake(t, &status)
	c := clients.NewTestClients(srv.URL)
	now := time.Date(2026, 10, 20, 20, 30, 0, 0, time.UTC)
	s := &Scanner{Pool: pool, C: c, Now: func() time.Time { return now }}
	res := Result{}
	if n := s.news(ctx, now, &res); n != 0 || *calls != 1 {
		t.Fatalf("a refused read: %d signals, %d calls (one try only)", n, *calls)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "tt-news-a news") || !strings.Contains(res.Notes[0], "tried again later today") {
		t.Fatalf("notes %v", res.Notes)
	}
	// the same night again reads nothing more
	if s.news(ctx, now, &res); *calls != 1 {
		t.Fatalf("a second scan the same day called GDELT again: %d", *calls)
	}
	// too soon to retry
	if read, err := NewsRetry(ctx, pool, c, now.Add(30*time.Minute)); err != nil || read || *calls != 1 {
		t.Fatalf("retry too soon: %v %v %d", read, err, *calls)
	}
	// an hour later, still refused, then refused again until the attempts run out
	for i := 2; i <= NewsAttempts; i++ {
		if read, _ := NewsRetry(ctx, pool, c, now.Add(time.Duration(i-1)*61*time.Minute)); read {
			t.Fatal("a refused retry said it read")
		}
	}
	if *calls != NewsAttempts {
		t.Fatalf("%d calls for %d attempts", *calls, NewsAttempts)
	}
	if read, _ := NewsRetry(ctx, pool, c, now.Add(3*time.Hour+20*time.Minute)); read || *calls != NewsAttempts {
		t.Fatalf("a retry past the attempts: %d calls", *calls)
	}
	var tries int
	var errText string
	_ = pool.QueryRow(ctx, `select attempts, coalesce(error, '') from theme_news_reads where theme_id = $1`, a.ID).Scan(&tries, &errText)
	if tries != NewsAttempts || !strings.Contains(errText, "status 429") {
		t.Fatalf("tries %d error %q", tries, errText)
	}
	// the next night GDELT answers: the theme never read well is first again
	status = 200
	next := now.AddDate(0, 0, 1)
	s.Now = func() time.Time { return next }
	if n := s.news(ctx, next, &Result{}); n != 1 {
		t.Fatalf("a good read with the week at 3x fires the velocity signal: %d", n)
	}
	var days, sig int
	_ = pool.QueryRow(ctx, `select count(*) from theme_news_daily where theme_id = $1`, a.ID).Scan(&days)
	_ = pool.QueryRow(ctx, `select count(*) from theme_signals where kind = 'news_velocity' and theme_id = $1`, a.ID).Scan(&sig)
	if days != 90 || sig != 1 {
		t.Fatalf("stored %d days, %d signals", days, sig)
	}
	turn, ok, err := NewsTurn(ctx, pool)
	if err != nil || !ok || turn.ID != b.ID {
		t.Fatalf("the rotation moves on to the theme not read yet: %+v %v %v", turn.Slug, ok, err)
	}
}

// The scan notes are kept for the Themes page, credentials redacted.
func TestScanRunsAreKept(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	recordScan(ctx, pool, "crypto", "2026-10-20", nil, []string{"CoinGecko allowance for themes reached", "x news: status 429"}, map[string]any{"calls": 12})
	recordScan(ctx, pool, "stocks", "2026-10-20", context.DeadlineExceeded, nil, map[string]any{"history_calls": 3})
	runs := ScanRuns(ctx, pool)
	if len(runs) != 2 || runs[0].Market != "crypto" || len(runs[0].Notes) != 2 || !runs[0].OK {
		t.Fatalf("runs %+v", runs)
	}
	if runs[1].OK || len(runs[1].Notes) != 1 || !strings.Contains(runs[1].Notes[0], "the scan stopped") {
		t.Fatalf("stocks %+v", runs[1])
	}
}
