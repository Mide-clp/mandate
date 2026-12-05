package themes

// News velocity from GDELT (migration 0050). Until 20 Oct 2026 the scan read
// every proposed and adopted theme's article counts in one burst each night,
// and GDELT answered every night with 429s and TLS handshake timeouts, so
// theme_news_daily stayed empty. Now:
//
//   - one theme a night, in rotation: the theme whose last good read is the
//     oldest (never read first). One read stores the whole 3 month daily
//     timeline, so a theme read every few nights still has every day;
//   - one try per call (clients.Once): no retry inside the call, so a 429
//     is not answered with two more calls a few seconds later; the client
//     keeps GDELT calls more than 6 seconds apart (7);
//   - a failed read is tried again later the same UTC day from the 15 minute
//     tick, at most NewsAttempts times, NewsRetryAfter apart.
//
// theme_news_reads keeps each try: the theme, the day, how many tries, the
// last error. The review reads the counts once they are there.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

const (
	// NewsAttempts is the most GDELT reads one theme gets on one day.
	NewsAttempts = 4
	// NewsRetryAfter is the wait between them.
	NewsRetryAfter = time.Hour
)

// newsQuery is a theme's GDELT query: its first four search terms, OR'd,
// a term with a space quoted. Empty when it has none.
func newsQuery(t Theme) string {
	var q []string
	for _, term := range t.Terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		if strings.Contains(term, " ") {
			term = `"` + strings.ReplaceAll(term, `"`, "") + `"`
		}
		q = append(q, term)
		if len(q) == 4 {
			break
		}
	}
	if len(q) == 0 {
		return ""
	}
	query := strings.Join(q, " OR ")
	if len(q) > 1 {
		query = "(" + query + ")"
	}
	return query
}

// NewsTurn is the theme whose news is read tonight: among the proposed and
// adopted themes with search terms, the one whose last good read is the
// oldest, never read first, then by name. ok is false when none qualifies.
func NewsTurn(ctx context.Context, q DB) (Theme, bool, error) {
	var id string
	err := q.QueryRow(ctx, `select t.id::text from themes t
		where t.status in ('proposed', 'active', 'weakening') and cardinality(t.search_terms) > 0
		order by (select max(r.day) from theme_news_reads r where r.theme_id = t.id and r.ok) nulls first, t.name, t.id
		limit 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Theme{}, false, nil
	}
	if err != nil {
		return Theme{}, false, err
	}
	t, err := Get(ctx, q, id)
	return t, err == nil, err
}

// news is the scan's news step: tonight's theme in the rotation, unless a
// read already happened today (a second scan the same day reads nothing).
func (s *Scanner) news(ctx context.Context, day time.Time, res *Result) int {
	if s.C == nil || s.C.GDELT == nil {
		return 0
	}
	var done bool
	_ = s.Pool.QueryRow(ctx, `select exists (select 1 from theme_news_reads where day = $1)`, Day(day)).Scan(&done)
	if done {
		return 0
	}
	t, ok, err := NewsTurn(ctx, s.Pool)
	if err != nil || !ok {
		return 0
	}
	n, err := s.readNews(ctx, t, day)
	if err != nil {
		res.Notes = append(res.Notes, t.Slug+" news: "+err.Error()+"; tried again later today")
	}
	return n
}

// readNews reads one theme's GDELT timeline once and records the try; it
// stores the daily counts and the velocity signal when the read worked.
func (s *Scanner) readNews(ctx context.Context, t Theme, day time.Time) (int, error) {
	query := newsQuery(t)
	if query == "" {
		return 0, nil
	}
	d := Day(day)
	if _, err := s.Pool.Exec(ctx, `insert into theme_news_reads (theme_id, day, attempts, last_at) values ($1, $2, 1, $3)
		on conflict (theme_id, day) do update set attempts = theme_news_reads.attempts + 1, last_at = excluded.last_at`, t.ID, d, s.now()); err != nil {
		return 0, err
	}
	counts, _, err := s.C.GDELT.Volume(clients.Once(clients.NoSnapshot(clients.Fresh(ctx))), query)
	if err != nil {
		msg := clients.RedactText(err.Error())
		_, _ = s.Pool.Exec(ctx, `update theme_news_reads set ok = false, error = $3 where theme_id = $1 and day = $2`, t.ID, d, msg)
		return 0, errors.New(msg)
	}
	total := 0
	for dd, v := range counts {
		total += int(v)
		if _, err := s.Pool.Exec(ctx, `insert into theme_news_daily (theme_id, day, articles) values ($1, $2, $3)
			on conflict (theme_id, day) do update set articles = excluded.articles`, t.ID, dd, int(v)); err != nil {
			return 0, err
		}
	}
	if _, err := s.Pool.Exec(ctx, `update theme_news_reads set ok = true, error = null, articles = $3 where theme_id = $1 and day = $2`, t.ID, d, total); err != nil {
		return 0, err
	}
	var series []float64
	for k := 27; k >= 0; k-- {
		series = append(series, counts[d.AddDate(0, 0, -k)])
	}
	if r, fires, ok := NewsVelocity(series); ok && fires {
		id := t.ID
		if err := RecordSignal(ctx, s.Pool, &id, d, "news_velocity", t.Slug, r, map[string]any{"ratio_7v28": round(r, 2), "query": query,
			"line": fmt.Sprintf("Articles on %s ran %sx their 4 week rate this week.", t.Name, trim(r, 1))}); err == nil {
			return 1, nil
		}
	}
	return 0, nil
}

// NewsRetry tries today's failed news read again, at most NewsAttempts
// times a day and NewsRetryAfter apart. It returns whether it read.
func NewsRetry(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, now time.Time) (bool, error) {
	if c == nil || c.GDELT == nil {
		return false, nil
	}
	var id string
	err := pool.QueryRow(ctx, `select theme_id::text from theme_news_reads where day = $1 and not ok and attempts < $2 and last_at < $3
		order by last_at limit 1`, Day(now), NewsAttempts, now.Add(-NewsRetryAfter)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	t, err := Get(ctx, pool, id)
	if err != nil {
		return false, err
	}
	s := &Scanner{Pool: pool, C: c, Now: func() time.Time { return now }}
	_, err = s.readNews(ctx, t, now)
	return err == nil, err
}
