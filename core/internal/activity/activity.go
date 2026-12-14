// Package activity is Activity: what Mandate did on the coins it has notes
// on, newest first: each note written, each daily check with what changed
// in it, and each day calls were checked after 7 days. It reads the notes,
// the daily checks and the 7-day results, and writes nothing.
//
// The list never names a person: notes are listed by their coin and it
// prints no address.
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/pattern"
	"github.com/mide-clp/mandate/internal/usercoins"
	"github.com/mide-clp/mandate/internal/yours"
)

// Kinds of step, which are also the filters (with all).
const (
	KindNotes   = "notes"
	KindChecks  = "checks"
	KindResults = "results"
	// KindYours is what the signed-in wallet did itself: shown only to it,
	// when the wallet in view is its own (WithYours).
	KindYours = "yours"
	FilterAll = "all"
)

// Link is where a step happened.
type Link struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// Step is one thing Mandate did. Lead is said in bold, Rest follows it;
// Quiet is the small line under it.
type Step struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Glyph string    `json:"glyph"`
	Tone  string    `json:"tone,omitempty"` // broken: drawn in red
	Lead  string    `json:"lead"`
	Rest  string    `json:"rest"`
	Quiet string    `json:"quiet,omitempty"`
	Link  *Link     `json:"link,omitempty"`
}

// Out is GET /api/activity.
type Out struct {
	Sentence     string         `json:"sentence"`
	Sub          string         `json:"sub"`
	Empty        bool           `json:"empty"`
	Filter       string         `json:"filter"`
	Counts       map[string]int `json:"counts"`
	Steps        []Step         `json:"steps"`
	FirstNotesAt *time.Time     `json:"first_notes_at,omitempty"`
	// Wallet is the short form of the wallet the feed is scoped to: only
	// the steps on its researched coins. Empty: every coin.
	Wallet string `json:"wallet,omitempty"`
	DataBy string `json:"data_by"`
}

// Feed builds Activity.
type Feed struct {
	Pool *pgxpool.Pool
	// Desk tells each daily check's changes in the coin page's words.
	Desk *desk.Service
	// FirstBatch is when the first notes are written (the empty state).
	FirstBatch func() time.Time
	Now        func() time.Time
}

// MaxSteps is the most steps one answer carries.
const MaxSteps = 300

func (f *Feed) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

// Build is Activity with the steps of kind filter, on every coin.
func (f *Feed) Build(ctx context.Context, filter string) (Out, error) {
	return f.BuildFor(ctx, filter, nil)
}

// NoWallet is Activity with no wallet in view: Activity is only ever
// about a wallet's coins, so it has no steps.
func NoWallet(filter string) Out {
	switch filter {
	case KindNotes, KindChecks, KindResults:
	default:
		filter = FilterAll
	}
	return Out{Filter: filter, Counts: map[string]int{FilterAll: 0, KindNotes: 0, KindChecks: 0, KindResults: 0}, Steps: []Step{},
		Empty: true, Sentence: "Activity is about your coins.", Sub: "Sign in with your wallet, or enter a wallet's address, to see what Mandate does on its coins.",
		DataBy: "Powered by CoinGecko API"}
}

// ForWallet is Activity on the researched coins of a wallet's latest
// holdings read only. A wallet Mandate has not read has no steps.
func (f *Feed) ForWallet(ctx context.Context, filter, address string, own ...string) (Out, error) {
	_, at, hs, _, err := notes.DB{Pool: f.Pool}.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return Out{}, err
	}
	mints := []string{}
	seen := map[string]bool{}
	for _, h := range hs {
		if h.Judged && !seen[h.Mint] {
			seen[h.Mint] = true
			mints = append(mints, h.Mint)
		}
	}
	// the signed-in wallet's own Activity: every coin it brought too
	for _, m := range own {
		if m != "" && !seen[m] {
			seen[m] = true
			mints = append(mints, m)
		}
	}
	out, err := f.BuildFor(ctx, filter, mints)
	out.Wallet = notes.ShortAddress(address)
	if err == nil && out.Empty {
		out.FirstNotesAt = nil
		out.Sentence = "Nothing yet on this wallet's coins."
		out.Sub = "Activity lists each note Mandate writes on them, each daily check and what changed in it, and each call checked after 7 days."
		if at == nil && len(own) == 0 {
			out.Sentence = "Mandate has not read this wallet."
			out.Sub = "Open the wallet to see its coins. Activity then lists what Mandate does on them."
		}
	}
	return out, err
}

// BuildFor is Activity with the steps of kind filter on the coins mints
// (nil: every coin).
func (f *Feed) BuildFor(ctx context.Context, filter string, mints []string) (Out, error) {
	switch filter {
	case KindNotes, KindChecks, KindResults, KindYours:
	default:
		filter = FilterAll
	}
	out := Out{Filter: filter, Counts: map[string]int{FilterAll: 0, KindNotes: 0, KindChecks: 0, KindResults: 0}, Steps: []Step{}, DataBy: "Powered by CoinGecko API"}
	var all []Step
	for _, part := range []func(context.Context, []string) ([]Step, error){f.noteSteps, f.checkSteps, f.gradeSteps} {
		s, err := part(ctx, mints)
		if err != nil {
			return out, err
		}
		all = append(all, s...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].At.Equal(all[j].At) {
			return all[i].ID > all[j].ID
		}
		return all[i].At.After(all[j].At)
	})
	notesN, checksN := 0, 0
	var since time.Time
	for _, s := range all {
		out.Counts[s.Kind]++
		switch s.Kind {
		case KindNotes:
			notesN++
			if since.IsZero() || s.At.Before(since) {
				since = s.At
			}
		case KindChecks:
			checksN++
		}
	}
	if len(all) > MaxSteps {
		all = all[:MaxSteps]
	}
	out.Counts[FilterAll] = out.Counts[KindNotes] + out.Counts[KindChecks] + out.Counts[KindResults]
	for _, s := range all {
		if filter == FilterAll || filter == s.Kind {
			out.Steps = append(out.Steps, s)
		}
	}
	out.Empty = len(all) == 0
	if out.Empty {
		out.Sentence = "Nothing yet."
		out.Sub = "Activity lists each note Mandate writes, each daily check and what changed in it, and each call checked after 7 days."
		if f.FirstBatch != nil {
			t := f.FirstBatch().UTC()
			out.FirstNotesAt = &t
			if t.After(f.now()) {
				out.Sentence = fmt.Sprintf("Nothing yet. Mandate writes its first notes at %s UTC on %s.", t.Format("15:04"), t.Format("2 Jan"))
			}
		}
		return out, nil
	}
	out.Sentence = fmt.Sprintf("Mandate has written %s and run %s since %s.", plural(notesN, "note", "notes"), plural(checksN, "daily check", "daily checks"), since.Format("2 January"))
	out.Sub = "Every step, newest first. Every note is also on the Record, right or wrong."
	return out, nil
}

// noteSteps: each note written, with its version on its coin and its call.
func (f *Feed) noteSteps(ctx context.Context, mints []string) ([]Step, error) {
	rows, err := f.Pool.Query(ctx, `select n.id, n.mint, n.symbol, n.written_at, n.call,
			(select count(*) from mandate.analyst_condition c where c.note_id = n.id),
			coalesce(cardinality(n.fact_ids), 0),
			row_number() over (partition by n.mint order by n.written_at, n.id),
			g.graded_at
		from mandate.analyst_note n left join mandate.analyst_grade g on g.note_id = n.id
		where n.status = 'ready' and n.written_at is not null and ($1::text[] is null or n.mint = any($1))
			and ($1::text[] is not null or n.id in (`+usercoins.NotesSQL+`))`, mints)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var id, version int64
		var mint, sym string
		var written time.Time
		var rawCall []byte
		var gradedAt *time.Time
		var conds, facts int
		if err := rows.Scan(&id, &mint, &sym, &written, &rawCall, &conds, &facts, &version, &gradedAt); err != nil {
			return nil, err
		}
		written = written.UTC()
		coin := sym
		if coin == "" {
			coin = notes.ShortAddress(mint)
		}
		s := Step{ID: fmt.Sprintf("note-%d", id), At: written, Kind: KindNotes, Glyph: "pen", Lead: "Wrote the first note on " + coin,
			Link: &Link{Label: "See " + coin, Href: "/coin/" + mint}}
		if version > 1 {
			s.Lead = "Wrote a new note on " + coin
		}
		var call notes.CanonicalCall
		if len(rawCall) > 0 && json.Unmarshal(rawCall, &call) == nil && call.Said != "" {
			s.Rest = fmt.Sprintf(": %s, how sure: %d of 100.", lowerFirst(notes.SaidWords(call.Said, call.Benchmark)), call.Confidence)
		} else {
			s.Rest = "."
		}
		if conds > 0 && facts > 0 {
			s.Rest += fmt.Sprintf(" %s, from %s.", plural(conds, "condition", "conditions"), plural(facts, "fact", "facts"))
		} else if conds > 0 {
			s.Rest += " " + plural(conds, "condition", "conditions") + "."
		}
		var quiet []string
		if gradedAt != nil {
			quiet = append(quiet, "Checked on "+gradedAt.UTC().Format("2 January"))
		} else if due := notes.GradedOn(written); due.After(f.now()) {
			quiet = append(quiet, "To be checked on "+due.Format("2 January"))
		} else {
			quiet = append(quiet, "The week ended on "+due.Format("2 January")+". It is marked as soon as the closing prices are in.")
		}
		s.Quiet = strings.Join(quiet, " · ")
		out = append(out, s)
	}
	return out, rows.Err()
}

// checkSteps: each daily check, with what changed in it.
func (f *Feed) checkSteps(ctx context.Context, mints []string) ([]Step, error) {
	if f.Desk == nil {
		return nil, nil
	}
	days, err := f.Desk.History(ctx)
	if err != nil {
		return nil, err
	}
	var first *time.Time // scoped: the first note on one of the coins
	if mints != nil {
		if err := f.Pool.QueryRow(ctx, `select min(written_at) from mandate.analyst_note
			where status = 'ready' and mint = any($1)`, mints).Scan(&first); err != nil {
			return nil, err
		}
		if first == nil {
			return nil, nil
		}
		in := map[string]bool{}
		for _, m := range mints {
			in[m] = true
		}
		for i := range days {
			var keep []desk.Change
			for _, c := range days[i].Changes {
				if in[c.CoinID] {
					keep = append(keep, c)
				}
			}
			days[i].Changes = keep
		}
	}
	out := make([]Step, 0, len(days))
	for _, d := range days {
		if first != nil && d.At.Before(*first) {
			continue
		}
		by := map[string][]string{}
		count := map[string]int{}
		for _, c := range d.Changes {
			count[c.State]++
			by[c.State] = addOnce(by[c.State], c.Coin)
		}
		var parts []string
		if n := count[desk.Broken]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d broke (%s)", n, names(by[desk.Broken])))
		}
		if n := count[desk.Out]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%s)", n, pick(n, "is outside its limit", "are outside their limits"), names(by[desk.Out])))
		}
		if n := count[desk.Unknown]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d could not be checked (%s)", n, names(by[desk.Unknown])))
		}
		if n := count[desk.Holds]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%s)", n, pick(n, "is back within its limit", "are back within their limits"), names(by[desk.Holds])))
		}
		s := Step{ID: "daily-" + d.At.Format("2006-01-02"), At: d.At.UTC(), Kind: KindChecks, Glyph: "check", Lead: "Daily check:",
			Rest: " No condition changed state.", Quiet: "Every condition is where it was at the check before."}
		if len(parts) > 0 {
			s.Rest = " " + capFirst(strings.Join(parts, ", ")) + "."
			top := d.Changes[0]
			s.Quiet = top.Coin + ": " + top.Text
			s.Link = &Link{Label: "See " + top.Coin, Href: top.Href}
		}
		switch {
		case count[desk.Broken] > 0:
			s.Glyph, s.Tone = "cross", "broken"
		case count[desk.Out] > 0:
			s.Glyph = "alert"
		}
		out = append(out, s)
	}
	return out, nil
}

// gradeSteps: the calls checked at 7 days, one step a day.
func (f *Feed) gradeSteps(ctx context.Context, mints []string) ([]Step, error) {
	rows, err := f.Pool.Query(ctx, `with g as (select g.* from mandate.analyst_grade g join mandate.analyst_note n on n.id = g.note_id
			where ($1::text[] is null or n.mint = any($1)) and ($1::text[] is not null or n.id in (`+usercoins.NotesSQL+`)))
		select to_char(graded_at at time zone 'utc', 'YYYY-MM-DD'), max(graded_at), count(*), count(*) filter (where is_right),
			(select count(*) from g g2 where g2.graded_at < min(g.graded_at))
		from g group by 1`, mints)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var key string
		var at time.Time
		var n, right, before int
		if err := rows.Scan(&key, &at, &n, &right, &before); err != nil {
			return nil, err
		}
		lead := fmt.Sprintf("Checked %s after 7 days.", plural(n, "call", "calls"))
		if before == 0 {
			lead = fmt.Sprintf("Checked the first %s after 7 days.", plural(n, "call", "calls"))
			if n == 1 {
				lead = "Checked the first call after 7 days."
			}
		}
		out = append(out, Step{ID: "grades-" + key, At: at.UTC(), Kind: KindResults, Glyph: "record", Lead: lead,
			Rest:  fmt.Sprintf(" %d %s right and %d %s wrong.", right, pick(right, "was", "were"), n-right, pick(n-right, "was", "were")),
			Quiet: "Each coin against its benchmark, from CoinGecko prices 7 days apart.", Link: &Link{Label: "See the Record", Href: "/record"}})
	}
	return out, rows.Err()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// names lists up to 5 coins, then how many more.
func names(xs []string) string {
	if len(xs) <= 5 {
		return strings.Join(xs, ", ")
	}
	return strings.Join(xs[:5], ", ") + fmt.Sprintf(" and %d more", len(xs)-5)
}

func addOnce(xs []string, x string) []string {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// pick picks the singular or plural words for n.
func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// WithYours adds to out what wallet did itself: questions it asked, research
// in depth it started, coins it added to or took off its list. Call it only
// when wallet is signed in and is the wallet in view: nobody else, signed in
// or out, is shown these.
func (f *Feed) WithYours(ctx context.Context, out Out, wallet string) (Out, error) {
	evs, err := yours.Of(ctx, f.Pool, wallet, MaxSteps)
	if err != nil {
		return out, err
	}
	out.Counts[KindYours] = len(evs)
	out.Counts[FilterAll] += len(evs)
	if len(evs) == 0 {
		return out, nil
	}
	// the person's own steps count: Activity is not empty, and when nothing
	// has happened on their coins yet the sentence says what is shown
	if out.Empty {
		out.Empty = false
		out.FirstNotesAt = nil
		out.Sentence = "What you did on Mandate, newest first."
		out.Sub = "Each note Mandate writes on your coins, each daily check and each call checked after 7 days shows here too."
	}
	if out.Filter != FilterAll && out.Filter != KindYours {
		return out, nil
	}
	for _, e := range evs {
		coin := e.Symbol
		if coin == "" {
			coin = notes.ShortAddress(e.Mint)
		}
		s := Step{ID: "yours-" + e.ID, At: e.At, Kind: KindYours, Quiet: "Only you see this.",
			Link: &Link{Label: "See " + coin, Href: "/coin/" + e.Mint}}
		switch e.Kind {
		case yours.Ask:
			s.Glyph, s.Lead, s.Rest = "question", "You asked about "+coin, ""
			s.Link.Label = "See your answer"
		case yours.Dive:
			s.Glyph, s.Lead = "research", "You had "+coin+" researched in depth"
		case yours.ListAdd:
			s.Glyph, s.Lead = "list", "You added "+coin+" to your list"
		case yours.ListRemove:
			s.Glyph, s.Lead = "list", "You took "+coin+" off your list"
		case yours.Pattern:
			// the symbol is the exit's key; the link is the wallet's own page
			s.Glyph, s.Lead = "pattern", "Mandate found your pattern"
			if ex, ok := pattern.ExitByKey(e.Symbol); ok {
				s.Rest = ": " + ex.Words()
			}
			s.Link = &Link{Label: "See your pattern", Href: "/#pattern"}
		case yours.Sale:
			s.Glyph, s.Lead, s.Rest = "sale", "Mandate prepared a sale of "+coin, " that follows your pattern, for you to sign"
			s.Quiet = "Only you see this. Mandate prepares the change; you approve it in your own wallet."
		default:
			continue
		}
		out.Steps = append(out.Steps, s)
	}
	sort.SliceStable(out.Steps, func(i, j int) bool {
		if out.Steps[i].At.Equal(out.Steps[j].At) {
			return out.Steps[i].ID > out.Steps[j].ID
		}
		return out.Steps[i].At.After(out.Steps[j].At)
	})
	if len(out.Steps) > MaxSteps {
		out.Steps = out.Steps[:MaxSteps]
	}
	out.Empty = false
	return out, nil
}
