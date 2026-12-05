package portfolio

// The one-off for coins watched before Watch put them on Mandate picks
// (core -watch-picks, dry run unless -apply). It looks at every subject in
// status watchlist or promoted that is not on Mandate picks yet and sorts
// them in two:
//
//   - added: watched through the Watch verb (a subject_events row to
//     watchlist written by the console, the only writer of Watch), or on no
//     list at all. Rows other writers left, such as the legacy migration's
//     candidate to watchlist at 10 Oct 00:53 (actor migration), are not a
//     Watch. These go on Mandate picks, dated by
//     the Watch (added_at is the event's time), priced by the stored mark
//     nearest after the Watch within a day, else by a live quote now (the
//     price sources: CoinGecko by id or contract, DexScreener behind it),
//     else with no entry price (a protocol with no token, say). added_by is
//     "user" for a Watch pressed in the console, "mandate" for a coin on no
//     list.
//   - left: on one of the operator's own lists with no Watch event, so the
//     status came from adding it there (EnsureSubject lifts it). These stay
//     where the operator put them.
//
// Idempotent: a subject on Mandate picks is never looked at, and the insert
// is on conflict do nothing. A dry run does every read and write inside a
// transaction and rolls it back, so it prints exactly what -apply would do.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BackfillRow is one subject the one-off looked at.
type BackfillRow struct {
	SubjectID  string
	Name       string
	Status     string
	Action     string // added, left
	Why        string
	AddedAt    *time.Time
	AddedBy    string
	EntryPrice *float64
	EntrySrc   string
	ItemID     string
}

// BackfillPicks runs the one-off. quote prices what has no stored mark; nil
// skips live quotes.
func BackfillPicks(ctx context.Context, pool *pgxpool.Pool, quote Quoter, apply bool) ([]BackfillRow, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	listID, _, err := MandateList(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select s.id::text, coalesce(s.symbol, s.name, s.identifier, ''), s.status,
			w.ts, coalesce(w.actor, ''),
			(select string_agg(l.name, ', ' order by l.name) from watchlist_items i join watchlists l on l.id = i.watchlist_id
			 where i.subject_id = s.id and l.owner = 'user')
		from subjects s
		left join lateral (select e.ts, e.actor from subject_events e where e.subject_id = s.id and e.to_status = 'watchlist'
			and e.actor = 'console' order by e.ts desc limit 1) w on true
		where s.status in ('watchlist', 'promoted')
		  and not exists (select 1 from watchlist_items i where i.subject_id = s.id and i.watchlist_id = $1)
		order by s.created_at`, listID)
	if err != nil {
		return nil, err
	}
	var out []BackfillRow
	for rows.Next() {
		var r BackfillRow
		var watchedAt *time.Time
		var actor string
		var lists *string
		if err := rows.Scan(&r.SubjectID, &r.Name, &r.Status, &watchedAt, &actor, &lists); err != nil {
			rows.Close()
			return nil, err
		}
		switch {
		case watchedAt != nil:
			r.Action, r.Why, r.AddedAt, r.AddedBy = "added", "watched with Watch on "+watchedAt.UTC().Format("2 Jan 15:04 UTC"), watchedAt, "user"
		case lists == nil:
			r.Action, r.Why, r.AddedBy = "added", "watched but on no list", "mandate"
		default:
			word := "list"
			if strings.Contains(*lists, ", ") {
				word = "lists"
			}
			r.Action, r.Why = "left", "on your "+word+" "+*lists+" with no Watch; left there"
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range out {
		r := &out[i]
		if r.Action != "added" {
			continue
		}
		e := storedEntry(ctx, tx, r.SubjectID, r.AddedAt)
		if e.Price == nil && quote != nil {
			e = QuoteEntry(ctx, tx, quote, r.SubjectID, now)
			if e.Price != nil {
				e.Source = "live " + e.Source
			}
		}
		r.EntryPrice, r.EntrySrc = e.Price, e.Source
		var added any
		if r.AddedAt != nil {
			added = *r.AddedAt
		}
		if err := tx.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price, entry_price_at, added_by, added_at, note)
			values ($1, $2, $3, $4, $5, coalesce($6::timestamptz, now()), 'Watched before Watch put coins on Mandate picks; added by the one-off')
			on conflict (watchlist_id, subject_id) do nothing returning id::text`,
			listID, r.SubjectID, e.Price, e.At, r.AddedBy, added).Scan(&r.ItemID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", r.Name, err)
		}
	}
	if apply {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// storedEntry is the stored mark nearest after at (within a day), else the
// newest before it; nothing when at is nil or no mark is stored.
func storedEntry(ctx context.Context, tx pgx.Tx, subjectID string, at *time.Time) Entry {
	if at == nil {
		return Entry{}
	}
	var p float64
	var ts time.Time
	var src string
	err := tx.QueryRow(ctx, `select price_usd, ts, source from price_history where subject_id = $1 and price_usd > 0
		and ts between $2::timestamptz - interval '1 day' and $2::timestamptz + interval '1 day'
		order by (ts >= $2) desc, abs(extract(epoch from ts - $2)) limit 1`, subjectID, *at).Scan(&p, &ts, &src)
	if err != nil {
		return Entry{}
	}
	return Entry{Price: &p, At: &ts, Source: "stored " + src}
}

// PrintBackfill writes the one-off's report.
func PrintBackfill(w io.Writer, rows []BackfillRow, apply bool) {
	mode := "DRY RUN (rolled back; pass -apply to write)"
	if apply {
		mode = "APPLIED"
	}
	added, left := 0, 0
	for _, r := range rows {
		if r.Action == "added" {
			added++
		} else {
			left++
		}
	}
	fmt.Fprintf(w, "Mandate picks one-off, %s\n", mode)                                                                                                       // words-ok: operator script output, names the stored list
	fmt.Fprintf(w, "%d subject(s) in status watchlist or promoted are not on Mandate picks: %d added, %d left on your own lists\n\n", len(rows), added, left) // words-ok: operator script output
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ACTION\tNAME\tSTATUS\tADDED BY\tADDED AT\tENTRY PRICE\tWHY")
	for _, r := range rows {
		at, by, price := "", "", ""
		if r.Action == "added" {
			at, by, price = "now", r.AddedBy, "none"
			if r.AddedAt != nil {
				at = r.AddedAt.UTC().Format("2006-01-02 15:04")
			}
			if r.EntryPrice != nil {
				price = fmt.Sprintf("%g (%s)", *r.EntryPrice, r.EntrySrc)
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Action, clip(r.Name, 24), r.Status, by, at, price, r.Why)
	}
	_ = tw.Flush()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "."
}
