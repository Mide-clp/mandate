// Package activity is Activity (S22, PLAN-v3 1b place 4): what Mandate did,
// step by step, newest first, read from the tables the notes, the watch
// set, the daily check, the 7-day results and the check-up already keep.
// It writes nothing.
//
// The public list never names a person: notes are listed by their coin,
// check-ups by their count, and the only address it prints is the demo
// wallet's short form (Mandate's own sample). What waits for a signed-in
// member (fixes waiting for signatures in Squads) is added by the caller,
// which alone knows who is asking.
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/memo"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/watchset"
)

// Kinds of step, which are also the filters (with all).
const (
	KindWait   = "wait"
	KindNotes  = "notes"
	KindChecks = "checks"
	FilterAll  = "all"
)

// Link is where a step happened.
type Link struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// Step is one thing Mandate did. Lead is said in bold, Rest follows it;
// Quiet is the small line under it. Signature, when set, is a fingerprint
// on Solana the page links to its explorer.
type Step struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Glyph     string    `json:"glyph"`
	Tone      string    `json:"tone,omitempty"` // broken: drawn in red
	Lead      string    `json:"lead"`
	Rest      string    `json:"rest"`
	Quiet     string    `json:"quiet,omitempty"`
	Signature string    `json:"signature,omitempty"`
	Link      *Link     `json:"link,omitempty"`
}

// Out is GET /api/activity.
type Out struct {
	Sentence     string         `json:"sentence"`
	Sub          string         `json:"sub"`
	Empty        bool           `json:"empty"`
	Filter       string         `json:"filter"`
	Counts       map[string]int `json:"counts"`
	Waiting      []Step         `json:"waiting"`
	Steps        []Step         `json:"steps"`
	FirstNotesAt *time.Time     `json:"first_notes_at,omitempty"`
	Fixed        string         `json:"fixed"` // the fixed sentence under the list
	DataBy       string         `json:"data_by"`
}

// Feed builds Activity.
type Feed struct {
	Pool *pgxpool.Pool
	// Demo lists Mandate's demo wallets, read at each request; only their
	// short form is ever printed, and only theirs.
	Demo func() []string
	// FirstBatch is when the first notes are written (the empty state).
	FirstBatch func() time.Time
	Now        func() time.Time
}

// MaxSteps is the most steps one answer carries.
const MaxSteps = 300

// FixedPublic and FixedTeam are the product's fixed sentences.
const (
	FixedPublic = "Mandate only ever prepares; you sign in your own wallet."
	FixedTeam   = "Mandate only ever proposes; a person approves in Squads."
)

func (f *Feed) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

// Build is Activity with the steps of kind filter, waiting first.
func (f *Feed) Build(ctx context.Context, filter string, waiting []Step) (Out, error) {
	switch filter {
	case KindWait, KindNotes, KindChecks:
	default:
		filter = FilterAll
	}
	out := Out{Filter: filter, Counts: map[string]int{}, Waiting: []Step{}, Steps: []Step{}, Fixed: FixedPublic, DataBy: "Data by CoinGecko API"}
	var all []Step
	for _, part := range []func(context.Context) ([]Step, error){f.noteSteps, f.readingSteps, f.gradeSteps, f.checkupSteps, f.watchsetSteps} {
		s, err := part(ctx)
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
	if len(all) > MaxSteps {
		all = all[:MaxSteps]
	}
	for i := range waiting {
		waiting[i].Kind = KindWait
	}
	out.Waiting = append(out.Waiting, waiting...)
	if len(waiting) > 0 {
		out.Fixed = FixedTeam
	}
	out.Counts[KindWait] = len(waiting)
	for _, s := range all {
		out.Counts[s.Kind]++
	}
	out.Counts[FilterAll] = len(all) + len(waiting)
	for _, s := range all {
		if filter == FilterAll || filter == s.Kind {
			out.Steps = append(out.Steps, s)
		}
	}
	out.Empty = len(all) == 0 && len(waiting) == 0
	out.Sentence, out.Sub = f.sentences(out)
	if out.Empty && f.FirstBatch != nil {
		t := f.FirstBatch().UTC()
		out.FirstNotesAt = &t
	}
	return out, nil
}

func (f *Feed) sentences(o Out) (string, string) {
	now := f.now()
	switch {
	case len(o.Waiting) == 1:
		return "One thing waits for you: " + lowerFirst(o.Waiting[0].Lead) + ".", "Everything Mandate did, newest first. " + FixedTeam
	case len(o.Waiting) > 1:
		return fmt.Sprintf("%d things wait for you: fixes waiting for signatures in Squads.", len(o.Waiting)), "Everything Mandate did, newest first. " + FixedTeam
	case o.Empty:
		sub := "Activity lists each note Mandate writes, each daily check and each call checked after 7 days."
		if f.FirstBatch != nil {
			if t := f.FirstBatch().UTC(); t.After(now) {
				sub = fmt.Sprintf("The first notes are written at %s UTC on %s. %s", t.Format("15:04"), t.Format("2 Jan 2006"), sub)
			}
		}
		return "Nothing yet.", sub
	}
	return "Nothing waits for you.", "Everything Mandate did, newest first: each note, each daily check and each call checked after 7 days."
}

// noteSteps: each note written, with its fingerprint when it landed with
// it, and a step of its own when the fingerprint landed later.
func (f *Feed) noteSteps(ctx context.Context) ([]Step, error) {
	demo := map[string]bool{}
	if f.Demo != nil {
		for _, a := range f.Demo() {
			demo[notes.WalletHash(a)] = true
		}
	}
	rows, err := f.Pool.Query(ctx, `select n.id, n.mint, n.symbol, n.written_at, n.call, n.number_check, n.wallet_hash, n.wallet_short,
			n.fingerprint_state, coalesce(n.fingerprint_signature, ''), n.fingerprinted_at,
			(select count(*) from mandate.analyst_condition c where c.note_id = n.id),
			g.graded_at, g.is_right
		from mandate.analyst_note n left join mandate.analyst_grade g on g.note_id = n.id
		where n.status = 'ready' and n.written_at is not null`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	type wallet struct {
		at    time.Time
		short string
		n     int
	}
	wallets := map[string]*wallet{} // the demo wallet's notes of one day, as one step
	for rows.Next() {
		var id int64
		var mint, sym, wHash, wShort, fpState, sig string
		var written time.Time
		var rawCall, rawCheck []byte
		var fpAt, gradedAt *time.Time
		var conds int
		var right *bool
		if err := rows.Scan(&id, &mint, &sym, &written, &rawCall, &rawCheck, &wHash, &wShort, &fpState, &sig, &fpAt, &conds, &gradedAt, &right); err != nil {
			return nil, err
		}
		written = written.UTC()
		coin := sym
		if coin == "" {
			coin = notes.ShortAddress(mint)
		}
		s := Step{ID: fmt.Sprintf("note-%d", id), At: written, Kind: KindNotes, Glyph: "pen",
			Lead: "Wrote the call on " + coin, Link: &Link{Label: "See the note", Href: "/coin/" + mint}}
		var call notes.CanonicalCall
		var rest []string
		if len(rawCall) > 0 && json.Unmarshal(rawCall, &call) == nil && call.Said != "" {
			s.Rest = fmt.Sprintf(": %s over 7 days, how sure: %d of 100.", lowerFirst(notes.SaidWords(call.Said, call.Benchmark)), call.Confidence)
		} else {
			s.Lead = "Wrote a note on " + coin
			s.Rest = "."
		}
		if conds > 0 {
			rest = append(rest, plural(conds, "condition", "conditions")+".")
		}
		if w := numbersWords(rawCheck); w != "" {
			rest = append(rest, w)
		}
		if len(rest) > 0 {
			s.Rest += " " + strings.Join(rest, " ")
		}
		var quiet []string
		landed := fpState == "landed" && sig != "" && fpAt != nil
		if landed && fpAt.Sub(written) <= time.Hour {
			s.Signature = sig
		} else if !landed {
			quiet = append(quiet, "Fingerprint waiting to go to Solana")
		}
		if gradedAt != nil {
			quiet = append(quiet, "Checked on "+gradedAt.UTC().Format("2 January"))
		} else {
			quiet = append(quiet, "To be checked on "+notes.GradedOn(written).Format("2 January"))
		}
		s.Quiet = strings.Join(quiet, " · ")
		out = append(out, s)
		if landed && fpAt.Sub(written) > time.Hour {
			out = append(out, Step{ID: fmt.Sprintf("fp-%d", id), At: fpAt.UTC(), Kind: KindNotes, Glyph: "shield",
				Lead:      "Put the fingerprint of the note on " + coin + " on Solana",
				Rest:      fmt.Sprintf(". The note was written on %s; the fingerprint shows it has not changed since.", written.Format("2 January, 15:04")),
				Signature: sig, Link: &Link{Label: "See the note", Href: "/coin/" + mint}})
		}
		if wHash != "" && demo[wHash] && wShort != "" {
			day := written.Format("2006-01-02")
			w := wallets[day]
			if w == nil {
				w = &wallet{at: written, short: wShort}
				wallets[day] = w
			}
			if written.Before(w.at) {
				w.at = written
			}
			w.n++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for day, w := range wallets {
		rest := fmt.Sprintf(": wrote notes on %d of its holdings.", w.n)
		if w.n == 1 {
			rest = ": wrote a note on 1 of its holdings."
		}
		// the look comes just before the notes it led to
		out = append(out, Step{ID: "wallet-" + day, At: w.at.Add(-time.Second), Kind: KindNotes, Glyph: "look",
			Lead: "Looked at the sample wallet " + w.short, Rest: rest, Quiet: "Balances from CoinGecko",
			Link: &Link{Label: "Go to Home", Href: "/"}})
	}
	return out, nil
}

// numbersWords says how a note's numbers matched CoinGecko.
func numbersWords(raw []byte) string {
	var c memo.Check
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &c) != nil {
		return ""
	}
	checked := max(c.Checked, len(c.Numbers))
	matched := checked - len(c.Unsourced)
	if len(c.Numbers) > 0 {
		matched = 0
		for _, x := range c.Numbers {
			if x.Matches {
				matched++
			}
		}
	}
	switch {
	case checked == 0:
		return ""
	case checked == 1 && matched == 1:
		return "The 1 number in it matched CoinGecko."
	case matched == checked:
		return fmt.Sprintf("All %d numbers in it matched CoinGecko.", checked)
	}
	return fmt.Sprintf("%d of %d numbers in it matched CoinGecko.", matched, checked)
}

// readingSteps: each day's daily check with its counts, and each condition
// that broke. The reading taken when a note was written is not a check.
func (f *Feed) readingSteps(ctx context.Context) ([]Step, error) {
	rows, err := f.Pool.Query(ctx, `select x.condition_id, x.mint, x.symbol, x.sentence, x.state, x.read_at, x.prev, x.k from (
			select r.condition_id, n.mint, n.symbol, c.sentence, r.state, r.read_at,
				lag(r.state) over w as prev, row_number() over w as k
			from mandate.analyst_reading r
			join mandate.analyst_condition c on c.id = r.condition_id
			join mandate.analyst_note n on n.id = c.note_id
			where n.status = 'ready'
			window w as (partition by r.condition_id order by r.read_at, r.id)) x
		where x.k > 1 order by x.read_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type day struct {
		at                    time.Time
		conds, close, unknown int
		coins                 map[string]bool
		broke, closeCoins     []string
	}
	days := map[string]*day{}
	var out []Step
	for rows.Next() {
		var cid int64
		var mint, sym, sentence, state string
		var at time.Time
		var prev *string
		var k int
		if err := rows.Scan(&cid, &mint, &sym, &sentence, &state, &at, &prev, &k); err != nil {
			return nil, err
		}
		at = at.UTC()
		coin := sym
		if coin == "" {
			coin = notes.ShortAddress(mint)
		}
		key := at.Format("2006-01-02")
		d := days[key]
		if d == nil {
			d = &day{coins: map[string]bool{}}
			days[key] = d
		}
		if at.After(d.at) {
			d.at = at
		}
		d.conds++
		d.coins[mint] = true
		switch state {
		case "close":
			d.close++
			d.closeCoins = addOnce(d.closeCoins, coin)
		case "unknown":
			d.unknown++
		case "broken":
			if prev == nil || *prev != "broken" {
				d.broke = append(d.broke, coin)
				out = append(out, Step{ID: fmt.Sprintf("broke-%d-%s", cid, key), At: at, Kind: KindChecks, Glyph: "cross", Tone: "broken",
					Lead: "A condition on " + coin + " broke", Rest: ": " + strings.TrimSuffix(sentence, ".") + ".",
					Quiet: "Found at the daily check on " + at.Format("2 January"),
					Link:  &Link{Label: "See what changed", Href: fmt.Sprintf("/coin/%s/broken/%d", mint, cid)}})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for key, d := range days {
		parts := []string{fmt.Sprintf(": checked %s on %s.", plural(d.conds, "condition", "conditions"), plural(len(d.coins), "coin", "coins"))}
		switch len(d.broke) {
		case 0:
			parts = append(parts, "None broke.")
		default:
			parts = append(parts, fmt.Sprintf("%d broke (%s).", len(d.broke), names(d.broke)))
		}
		if d.close > 0 {
			parts = append(parts, fmt.Sprintf("%d %s close to a limit (%s).", d.close, isAre(d.close), names(d.closeCoins)))
		}
		if d.unknown > 0 {
			parts = append(parts, fmt.Sprintf("%d could not be checked.", d.unknown))
		}
		s := Step{ID: "daily-" + key, At: d.at, Kind: KindChecks, Glyph: "check", Lead: "Daily check", Rest: strings.Join(parts, " "),
			Quiet: "Numbers from CoinGecko", Link: &Link{Label: "See the Record", Href: "/record?f=broken"}}
		if len(d.broke) > 0 {
			s.Glyph, s.Tone = "cross", "broken"
		} else {
			s.Link.Href = "/record"
		}
		out = append(out, s)
	}
	return out, nil
}

// gradeSteps: the calls checked at 7 days, one step a day.
func (f *Feed) gradeSteps(ctx context.Context) ([]Step, error) {
	rows, err := f.Pool.Query(ctx, `select to_char(graded_at at time zone 'utc', 'YYYY-MM-DD'), max(graded_at), count(*), count(*) filter (where is_right)
		from mandate.analyst_grade group by 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var key string
		var at time.Time
		var n, right int
		if err := rows.Scan(&key, &at, &n, &right); err != nil {
			return nil, err
		}
		lead := fmt.Sprintf("Checked %s that %s 7 days old", plural(n, "call", "calls"), wasWere(n))
		out = append(out, Step{ID: "grades-" + key, At: at.UTC(), Kind: KindChecks, Glyph: "record", Lead: lead,
			Rest:  fmt.Sprintf(": %d right, %d wrong.", right, n-right),
			Quiet: "Prices from CoinGecko", Link: &Link{Label: "See the Record", Href: "/record"}})
	}
	return out, rows.Err()
}

// checkupSteps: how many check-ups were run each day, and nothing else
// about them.
func (f *Feed) checkupSteps(ctx context.Context) ([]Step, error) {
	rows, err := f.Pool.Query(ctx, `select to_char(created_at at time zone 'utc', 'YYYY-MM-DD'), max(coalesce(finished_at, created_at)), count(*)
		from mandate.checkup where status = 'ready' group by 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var key string
		var at time.Time
		var n int
		if err := rows.Scan(&key, &at, &n); err != nil {
			return nil, err
		}
		out = append(out, Step{ID: "checkups-" + key, At: at.UTC(), Kind: KindChecks, Glyph: "look",
			Lead: "Ran " + plural(n, "check-up", "check-ups"), Rest: " for addresses people pasted.",
			Quiet: "Mandate does not list whose they were", Link: &Link{Label: "Run a check-up", Href: "/"}})
	}
	return out, rows.Err()
}

// watchsetSteps: the freezing of the watch set and its batches.
func (f *Feed) watchsetSteps(ctx context.Context) ([]Step, error) {
	var out []Step
	var frozen *time.Time
	var coins int
	if err := f.Pool.QueryRow(ctx, `select (select frozen_at from mandate.watchset), (select count(*) from mandate.watchset_coin)`).Scan(&frozen, &coins); err != nil {
		return nil, err
	}
	if frozen != nil {
		out = append(out, Step{ID: "watchset", At: frozen.UTC(), Kind: KindNotes, Glyph: "sheet",
			Lead: "Froze the watch set", Rest: fmt.Sprintf(": %s chosen by a rule, before any note was written.", plural(coins, "coin", "coins")),
			Quiet: "Market values from CoinGecko", Link: &Link{Label: "See the rule", Href: "/record#rule"}})
	}
	rows, err := f.Pool.Query(ctx, `select b.day, b.ranks, b.started_at, b.finished_at, b.started, b.skipped, b.failed, b.wallet_notes,
		(select count(*) from mandate.analyst_note n where not n.snapshot and n.status = 'ready' and n.created_at >= b.started_at and n.created_at <= coalesce(b.finished_at, now())),
		(select count(*) from mandate.analyst_note n where not n.snapshot and n.status = 'failed' and n.created_at >= b.started_at and n.created_at <= coalesce(b.finished_at, now())
			and not exists (select 1 from mandate.analyst_note r where r.id = n.retry_note_id and r.status = 'ready')),
		(select count(*) from mandate.analyst_note n join mandate.analyst_note r on r.id = n.retry_note_id and r.status = 'ready'
			where not n.snapshot and n.status = 'failed' and n.created_at >= b.started_at and n.created_at <= coalesce(b.finished_at, now()))
		from mandate.watchset_batch b order by b.day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day, started, skipped, failed, wallet, written, notWritten, later int
		var ranks string
		var at time.Time
		var done *time.Time
		if err := rows.Scan(&day, &ranks, &at, &done, &started, &skipped, &failed, &wallet, &written, &notWritten, &later); err != nil {
			return nil, err
		}
		rest := fmt.Sprintf(": started %s on the coins ranked %s.", plural(started, "note", "notes"), strings.TrimPrefix(ranks, "ranks "))
		if done == nil {
			rest = fmt.Sprintf(": writing notes on the coins ranked %s.", strings.TrimPrefix(ranks, "ranks "))
		}
		if skipped > 0 {
			rest += fmt.Sprintf(" %s already had a note from the last 24 hours.", plural(skipped, "coin", "coins"))
		}
		if failed > 0 {
			rest += fmt.Sprintf(" %d could not be started.", failed)
		}
		if wallet > 0 {
			rest += fmt.Sprintf(" %s on the sample wallet's holdings.", plural(wallet, "note", "notes"))
		}
		// what became of the notes started (they are written after the batch hands them on)
		// (a note tried again later, on its own, and written then counts as written later)
		if notWritten > 0 || later > 0 {
			all := written + later
			rest += fmt.Sprintf(" %d %s written", all, plural2(all, "was", "were"))
			if later > 0 {
				rest += fmt.Sprintf(", %d of them later", later)
			}
			if notWritten > 0 {
				rest += fmt.Sprintf("; %d could not be written", notWritten)
			}
			rest += "."
		}
		out = append(out, Step{ID: fmt.Sprintf("batch-%d", day), At: at.UTC(), Kind: KindNotes, Glyph: "layers",
			Lead: fmt.Sprintf("Watch set, day %d of %d", day, watchset.Batches), Rest: rest, Link: &Link{Label: "See the Record", Href: "/record"}})
	}
	return out, rows.Err()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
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

// plural2 picks the singular or plural word for n.
func plural2(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
