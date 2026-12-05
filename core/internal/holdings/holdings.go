// Package holdings is the personal door's page (PLAN-v3 M3 and M5, design
// S19): paste a Solana wallet and see its largest holdings, worst first,
// each judged one with Mandate's latest note on the coin, its conditions,
// their state at the last daily check and when each last changed, plus
// what changed since the visitor's last visit.
//
// It never starts a note itself. Notes are written by the watch set's
// batches (internal/watchset), which also write the demo wallet's, and by
// the analyst's pass over signed-in wallets (notes.PassOwners): when the
// wallet's owner, signed in with it, opens its Holdings, the wallet is
// added to mandate.owner_wallet and its judged holdings get notes at the
// next pass, within the caps. The page says which: notes are coming, the
// day's caps are full, or notes cannot start now. A visitor is told that
// Mandate does not start notes for visitors. A holding with no note says
// so and shows its value. SOL and stablecoins are listed and not judged.
//
// Privacy: a wallet's address is never logged in full. Its holdings read
// is kept under the wallet hash (notes.WalletHash) for 24 hours, as the
// demo wallet's is. Only a signed-in owner's own wallet is kept with its
// address (mandate.owner_wallet, as sessions keep it), for 7 days after
// their latest visit. The last visit is the browser's: it
// sends ?since= and Mandate keeps nothing about the visit.
//
// Cost: a stored read from the last 24 hours costs nothing. A new read is
// one Solana call and one to four CoinGecko calls (token prices, 30 mints
// a call, and SOL's price), on the wallets' own daily allowance. No AI.
package holdings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/snapshot"
)

// Caps: a visitor sees the largest 5 holdings; the wallet's owner, signed
// in with it, and the demo wallet see the largest 12.
const (
	VisitorCap = 5
	FullCap    = notes.MaxHoldings
)

// States of a page.
const (
	StateReady      = "ready"       // at least one judged holding has a note
	StateWriting    = "writing"     // notes are being written and none is ready
	StateNoNotes    = "no_notes"    // judged holdings, none with a note yet
	StateNothing    = "nothing"     // only SOL and stablecoins
	StateEmpty      = "empty"       // no holding CoinGecko can price
	StateSampleOnly = "sample_only" // this copy has no connection to Solana
	StateLimit      = "limit"       // the wallets' CoinGecko calls for today are used
)

// Row states.
const (
	RowReady   = "ready"
	RowWriting = "writing"
	RowNone    = "none"
	RowListed  = "listed"
)

// Note is a holding's latest note as the row reads it.
type Note struct {
	ID         int64                `json:"id"`
	Call       *notes.CallOut       `json:"call"`
	WrittenAt  *time.Time           `json:"written_at"`
	Conditions []notes.ConditionOut `json:"conditions"`
}

// Row is one holding.
type Row struct {
	Rank     int      `json:"rank"`
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	Amount   *float64 `json:"amount,omitempty"` // a snapshot's sample wallet only
	ValueUSD *float64 `json:"value_usd"`
	Share    *float64 `json:"share"`
	Judged   bool     `json:"judged"`
	WhyNot   string   `json:"why_not,omitempty"`
	// State is ready, writing, none (no note yet) or listed (not judged).
	State string `json:"state"`
	// Worst is the worst condition state of the note (broken, close,
	// unknown, holds), empty with no note.
	Worst string `json:"worst"`
	// Tally is the marks in words: "2 of 4 within limit, 1 broken, 1 not
	// checked today".
	Tally string `json:"tally"`
	Note  *Note  `json:"note"`
	// BrokenID is the first broken condition's id, for its page and the
	// prepared sale (/coin/{mint}/broken/{id}); nil when none is broken.
	BrokenID *int64 `json:"broken_condition_id"`
}

// Change is one thing that changed since the last visit.
type Change struct {
	Symbol string    `json:"symbol"`
	Mint   string    `json:"mint"`
	State  string    `json:"state"`
	Words  string    `json:"words"`
	At     time.Time `json:"at"`
}

// Since is "Since your last visit".
type Since struct {
	LastVisit time.Time `json:"last_visit"`
	Changes   []Change  `json:"changes"`
}

// Page is GET /api/wallets/{address}.
type Page struct {
	State    string     `json:"state"`
	Wallet   string     `json:"wallet"` // the short form only
	Sentence string     `json:"sentence"`
	Sub      string     `json:"sub"`
	ReadAt   *time.Time `json:"read_at"`
	// CheckedAt is the newest daily reading among the shown notes.
	CheckedAt *time.Time `json:"checked_at"`
	// TotalUSD is the value of the largest TotalOf holdings (at most 12).
	TotalUSD *float64 `json:"total_usd"`
	TotalOf  int      `json:"total_of"`
	// Count is how many holdings CoinGecko could price; Shown how many
	// rows are here; Cap the most this visitor sees (5 or 12).
	Count   int   `json:"count"`
	Shown   int   `json:"shown"`
	Cap     int   `json:"cap"`
	Capped  bool  `json:"capped"`
	Owner   bool  `json:"owner"` // signed in with this wallet
	Sample  bool  `json:"demo"`  // Mandate's demo wallet
	Judged  []Row `json:"judged"`
	Listed  []Row `json:"listed"`
	Writing int   `json:"writing"`
	// Since is set when the browser sent a last visit.
	Since *Since `json:"since"`
	// Snapshot is the snapshot's line when this is a snapshot's sample
	// wallet: read-only, never read again.
	Snapshot string `json:"snapshot,omitempty"`
}

// Service builds Holdings pages.
type Service struct {
	// Notes reads wallets and serves notes. Its Chain and Market are the
	// wallets' own (their own CoinGecko allowance); it has no Reader, so
	// it can never start a note.
	Notes *notes.Service
	// Connected says whether this copy can read a wallet it has not read
	// (a Solana RPC and live CoinGecko). Nil: connected.
	Connected func() bool
	// Demo lists Mandate's demo wallets, read at each request. Never
	// logged or sent in full.
	Demo func() []string
	// Signed is the wallet signed in on the request, or "".
	Signed func(r *http.Request) string
	// Snapshot is the loaded snapshot's sample wallet and its line, on a
	// copy with no keys; nil, or a nil wallet: none.
	Snapshot func(ctx context.Context) (*snapshot.SampleWallet, string)
	Now      func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) isDemo(address string) bool {
	if s.Demo == nil {
		return false
	}
	for _, d := range s.Demo() {
		if d == address {
			return true
		}
	}
	return false
}

// ErrSource means Solana or CoinGecko did not answer while reading.
var ErrSource = errors.New("a source did not answer")

var rank = map[string]int{notes.Broken: 0, notes.Close: 1, notes.Unknown: 2, notes.Holds: 3}

// Build is the page for a wallet. owner says the visitor is signed in
// with it; since is the browser's last visit (nil on a first visit).
func (s *Service) Build(ctx context.Context, address string, owner bool, since *time.Time) (Page, error) {
	p := Page{Wallet: notes.ShortAddress(address), Judged: []Row{}, Listed: []Row{}, Owner: owner, Sample: s.isDemo(address)}
	p.Cap = VisitorCap
	if owner || p.Sample {
		p.Cap = FullCap
	}
	if owner && !p.Sample {
		// the owner, signed in with this wallet: its holdings get notes
		if err := s.Notes.DB.AddOwner(ctx, address, s.now()); err != nil {
			return p, err
		}
	}
	hs, at, more, err := s.read(ctx, address)
	switch {
	case errors.Is(err, errNotConnected):
		p.State = StateSampleOnly
		p.Sentence = "Mandate is showing sample data only."
		p.Sub = "It has no connection to Solana here, so it cannot check other addresses. Nothing was saved."
		return p, nil
	case errors.Is(err, cg.ErrAllowanceUsed):
		p.State = StateLimit
		p.Sentence = "Mandate has used today's CoinGecko calls for reading wallets."
		p.Sub = "It can read this wallet again after 00:00 UTC. Nothing was saved."
		return p, nil
	case err != nil:
		return p, err
	}
	return s.fill(ctx, p, address, hs, at, more, since, nil)
}

// fill builds the page's rows and headline from a holdings read. amounts,
// when set, are each holding's amount by mint (a snapshot's sample wallet).
func (s *Service) fill(ctx context.Context, p Page, address string, hs []notes.Holding, at *time.Time, more int, since *time.Time, amounts map[string]*float64) (Page, error) {
	p.ReadAt = at
	p.Count = len(hs) + more
	shown := hs
	if len(shown) > p.Cap {
		shown = shown[:p.Cap]
	}
	p.Shown, p.Capped = len(shown), p.Count > len(shown) && p.Cap == VisitorCap
	var total float64
	for _, h := range hs {
		if h.ValueUSD != nil {
			total += *h.ValueUSD
		}
	}
	if total > 0 {
		p.TotalUSD, p.TotalOf = &total, len(hs)
	}
	var ready, none int
	for _, h := range shown {
		row := Row{Rank: h.Rank, Mint: h.Mint, Symbol: h.Symbol, ValueUSD: h.ValueUSD, Judged: h.Judged, WhyNot: h.WhyNot, State: RowListed, Amount: amounts[h.Mint]}
		if h.ValueUSD != nil && total > 0 {
			sh := *h.ValueUSD / total
			row.Share = &sh
		}
		if h.Mint == notes.WSOL {
			row.Name = "Solana"
		}
		if !h.Judged {
			p.Listed = append(p.Listed, row)
			continue
		}
		row.State = RowNone
		if _, err := s.Notes.DB.Writing(ctx, h.Mint); err == nil {
			row.State = RowWriting
		} else if !errors.Is(err, notes.ErrNotFound) {
			return p, err
		}
		n, err := s.Notes.DB.Latest(ctx, h.Mint)
		switch {
		case err == nil:
			out, err := s.Notes.View(ctx, n)
			if err != nil {
				return p, err
			}
			row.State, row.Name = RowReady, n.Token.Name
			row.Note = &Note{ID: out.ID, Call: out.Call, WrittenAt: out.WrittenAt, Conditions: out.Conditions}
			row.Worst, row.Tally = Worst(out.Conditions), Tally(out.Conditions)
			if row.Worst == notes.Broken {
				views, err := s.Notes.DB.Conditions(ctx, n.ID)
				if err != nil {
					return p, err
				}
				for _, v := range views {
					if v.State == notes.Broken {
						id := v.ID
						row.BrokenID = &id
						break
					}
				}
			}
			for _, c := range out.Conditions {
				if c.LastRead.At != nil && (p.CheckedAt == nil || c.LastRead.At.After(*p.CheckedAt)) {
					t := *c.LastRead.At
					p.CheckedAt = &t
				}
			}
			ready++
		case !errors.Is(err, notes.ErrNotFound):
			return p, err
		}
		switch row.State {
		case RowWriting:
			p.Writing++
		case RowNone:
			none++
		}
		p.Judged = append(p.Judged, row)
	}
	sort.SliceStable(p.Judged, func(i, j int) bool {
		a, b := p.Judged[i], p.Judged[j]
		if ra, rb := rowRank(a), rowRank(b); ra != rb {
			return ra < rb
		}
		return val(a.ValueUSD) > val(b.ValueUSD)
	})
	sort.SliceStable(p.Listed, func(i, j int) bool { return val(p.Listed[i].ValueUSD) > val(p.Listed[j].ValueUSD) })
	if since != nil {
		p.Since = &Since{LastVisit: *since, Changes: Changes(p.Judged, *since)}
	}
	line, err := s.notesLine(ctx, p, address, none)
	if err != nil {
		return p, err
	}
	p.State, p.Sentence, p.Sub = headline(p, ready, none, line)
	return p, nil
}

// notesLine says when this wallet's holdings without a note get one: for
// the owner, within the hour, or after the day's caps reset, or not now;
// for a visitor, that Mandate does not start notes for visitors. It is
// empty when every judged holding shown has a note or one being written.
func (s *Service) notesLine(ctx context.Context, p Page, address string, none int) (string, error) {
	if none == 0 || p.Snapshot != "" {
		return "", nil // a snapshot's line says it writes no notes
	}
	switch {
	case p.Sample:
		return "Mandate writes this sample wallet's notes in its own batches, not on request.", nil
	case !p.Owner:
		return fmt.Sprintf("Mandate does not start notes for visitors. If this is your wallet, sign in with it to get a note on each of its largest %d holdings.", FullCap), nil
	}
	now := s.now()
	o, err := s.Notes.DB.Owner(ctx, notes.WalletHash(address))
	if err != nil && !errors.Is(err, notes.ErrNotFound) {
		return "", err
	}
	if err == nil && o.PassedAt != nil && now.Sub(*o.PassedAt) < notes.CacheFor {
		at, next := o.PassedAt.UTC(), o.PassedAt.UTC().Add(notes.CacheFor)
		return fmt.Sprintf("Mandate last started notes for this wallet at %s UTC, and does so once a day. The holdings without a note can get one after %s UTC on %s.",
			at.Format("15:04"), next.Format("15:04"), next.Format("Mon 2 Jan")), nil
	}
	lp, err := s.Notes.DB.LastOwnerPass(ctx)
	if errors.Is(err, notes.ErrNotFound) || (err == nil && now.Sub(lp.At) > time.Hour) {
		return "Mandate is not starting new notes just now, so these holdings have no note yet.", nil
	}
	if err != nil {
		return "", err
	}
	today := now.Truncate(24 * time.Hour)
	switch lp.Kind {
	case notes.PassRefused:
		return "Mandate's AI provider is turning notes away just now, so no new note starts. These holdings can get notes once it answers again.", nil
	case notes.PassDay:
		if !lp.At.Before(today) {
			return "Mandate has started as many notes as it allows itself today. These holdings can get theirs after 00:00 UTC.", nil
		}
	case notes.PassFull:
		if !lp.At.Before(today) {
			return fmt.Sprintf("Mandate has started notes for as many signed-in wallets as it allows itself today (%d). This wallet can get its notes after 00:00 UTC.", lp.PerDay), nil
		}
	case notes.PassOff:
		return "Mandate is not starting new notes just now, so these holdings have no note yet.", nil
	}
	return "Mandate writes a note on each of these holdings at its next pass, " + within(lp.Every) + ".", nil
}

// within is when the next pass comes, in words, from the pass's cadence.
func within(every time.Duration) string {
	if every <= 0 || every <= 45*time.Minute {
		return "within the hour"
	}
	h := int((every + 15*time.Minute + time.Hour - 1) / time.Hour)
	return fmt.Sprintf("within %d hours", h)
}

var errNotConnected = errors.New("not connected")

// read is the wallet's stored holdings read from the last 24 hours, else a
// new read (when this copy is connected).
func (s *Service) read(ctx context.Context, address string) ([]notes.Holding, *time.Time, int, error) {
	_, at, hs, more, err := s.Notes.DB.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return nil, nil, 0, err
	}
	if at != nil && s.now().Sub(*at) < notes.CacheFor {
		return hs, at, more, nil
	}
	if s.Connected != nil && !s.Connected() {
		if at != nil {
			return hs, at, more, nil // an older read is better than none on a copy that cannot read
		}
		return nil, nil, 0, errNotConnected
	}
	if _, err := s.Notes.ReadWallet(ctx, address); err != nil {
		if errors.Is(err, cg.ErrAllowanceUsed) {
			if at != nil {
				return hs, at, more, nil
			}
			return nil, nil, 0, err
		}
		return nil, nil, 0, fmt.Errorf("%w: %s", ErrSource, strings.ReplaceAll(err.Error(), address, notes.ShortAddress(address)))
	}
	_, at, hs, more, err = s.Notes.DB.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return nil, nil, 0, err
	}
	if at == nil {
		now := s.now()
		at = &now // nothing CoinGecko can price: nothing was stored
	}
	return hs, at, more, nil
}

// rowRank orders judged rows: the worst note state first, then notes being
// written, then holdings with no note.
func rowRank(r Row) int {
	switch r.State {
	case RowReady:
		return rank[r.Worst]
	case RowWriting:
		return 4
	}
	return 5
}

func val(p *float64) float64 {
	if p == nil {
		return -1
	}
	return *p
}

// Worst is the worst state among conditions (holds with none).
func Worst(cs []notes.ConditionOut) string {
	w := notes.Holds
	for _, c := range cs {
		st := c.State
		if _, ok := rank[st]; !ok {
			st = notes.Unknown
		}
		if rank[st] < rank[w] {
			w = st
		}
	}
	return w
}

// Tally is a row's marks in words (HANDOFF 5 Dec): "2 of 4 within limit,
// 1 broken, 1 not checked today". Close counts as within its limit.
func Tally(cs []notes.ConditionOut) string {
	n := map[string]int{}
	for _, c := range cs {
		st := c.State
		if _, ok := rank[st]; !ok {
			st = notes.Unknown
		}
		n[st]++
	}
	out := []string{fmt.Sprintf("%d of %d within limit", n[notes.Holds]+n[notes.Close], len(cs))}
	if n[notes.Broken] > 0 {
		out = append(out, fmt.Sprintf("%d broken", n[notes.Broken]))
	}
	if n[notes.Close] > 0 {
		out = append(out, fmt.Sprintf("%d close", n[notes.Close]))
	}
	if n[notes.Unknown] > 0 {
		out = append(out, fmt.Sprintf("%d not checked today", n[notes.Unknown]))
	}
	return strings.Join(out, ", ")
}

// Changes lists what changed since the last visit, worst first, then
// newest: every condition whose state started after it, except a
// condition of a note written after it that is within its limit (a new
// note is not a change of state).
func Changes(rows []Row, since time.Time) []Change {
	out := []Change{}
	for _, r := range rows {
		if r.Note == nil {
			continue
		}
		fresh := r.Note.WrittenAt != nil && r.Note.WrittenAt.After(since)
		for _, c := range r.Note.Conditions {
			if c.Changed == nil || !c.Changed.After(since) {
				continue
			}
			if c.State == notes.Holds && fresh {
				continue
			}
			out = append(out, Change{Symbol: r.Symbol, Mint: r.Mint, State: c.State, Words: changeWords(r.Symbol, c), At: *c.Changed})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].State] != rank[out[j].State] {
			return rank[out[i].State] < rank[out[j].State]
		}
		return out[i].At.After(out[j].At)
	})
	return out
}

func readWords(c notes.ConditionOut) string {
	if c.LastRead.Display == "" || c.LastRead.Display == "not known" {
		return ""
	}
	return fmt.Sprintf(" It was at %s, and the limit is %s.", c.LastRead.Display, c.Limit.Display)
}

func changeWords(sym string, c notes.ConditionOut) string {
	s := lowerFirst(strings.TrimSuffix(c.Sentence, "."))
	switch c.State {
	case notes.Broken:
		return sym + " broke a condition: " + s + "." + readWords(c)
	case notes.Close:
		return sym + " is close to a limit: " + s + "." + readWords(c)
	case notes.Holds:
		return sym + " is back within a limit: " + s + "."
	}
	w := "Mandate could not check one condition on " + sym + ": " + s + "."
	if c.StateWhy != "" {
		w += " " + strings.TrimSuffix(c.StateWhy, ".") + "."
	}
	return w
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func names(rs []Row) string {
	var ss []string
	for _, r := range rs {
		ss = append(ss, r.Symbol)
	}
	switch len(ss) {
	case 0:
		return ""
	case 1:
		return ss[0]
	}
	return strings.Join(ss[:len(ss)-1], ", ") + " and " + ss[len(ss)-1]
}

func holdingsWord(n int) string {
	if n == 1 {
		return "holding"
	}
	return "holdings"
}

// headline is the page's state and its two lines, leading with what
// happened to this wallet (HANDOFF 5 Dec, Holdings item 2).
func headline(p Page, ready, none int, line string) (string, string, string) {
	listed := ""
	if len(p.Listed) > 0 {
		listed = " SOL and stablecoins are listed, not judged."
	}
	n := len(p.Judged)
	switch {
	case p.Shown == 0:
		return StateEmpty, "Mandate found no coins in this wallet that it can price.",
			"It counts the coins CoinGecko has a price for. Check that the address was copied whole."
	case n == 0:
		if p.Capped {
			return StateNothing, fmt.Sprintf("This wallet's largest %d holdings are SOL and stablecoins, so Mandate has no call to make on them.", p.Shown),
				"Mandate judges other coins against SOL. Type a coin name on Home to see a call."
		}
		return StateNothing, "This wallet holds only SOL and stablecoins, so Mandate has no call to make.",
			"Mandate judges other coins against SOL. Type a coin name on Home to see a call."
	case ready == 0 && p.Writing > 0:
		return StateWriting, fmt.Sprintf("Mandate is writing a note on %d of this wallet's %s.", p.Writing, holdingsWord(p.Writing)),
			"A note says how the coin should do against SOL this week, and what would prove it wrong. You can leave and come back to this page."
	case ready == 0:
		return StateNoNotes, fmt.Sprintf("Mandate has no note yet on this wallet's %d judged %s.", n, holdingsWord(n)),
			strings.TrimSpace(line + " Each holding's value is below." + listed)
	}
	var broken, close []Row
	for _, r := range p.Judged {
		switch r.Worst {
		case notes.Broken:
			broken = append(broken, r)
		case notes.Close:
			close = append(close, r)
		}
	}
	var sub []string
	var sentence string
	if len(broken) > 0 {
		b := broken[0]
		if n == 1 {
			sentence = fmt.Sprintf("A warning sign went off on %s, this wallet's one judged holding.", b.Symbol)
		} else {
			sentence = fmt.Sprintf("A warning sign went off on %s, one of this wallet's %d judged holdings.", b.Symbol, n)
		}
		for _, c := range b.Note.Conditions {
			if c.State == notes.Broken {
				sub = append(sub, strings.TrimSuffix(c.Sentence, ".")+"."+readWords(c))
				break
			}
		}
		if len(broken) > 1 {
			sub = append(sub, fmt.Sprintf("%s also %s a broken condition.", names(broken[1:]), map[bool]string{true: "has", false: "have"}[len(broken) == 2]))
		}
	} else if ready == n {
		sentence = fmt.Sprintf("Every condition on this wallet's %d judged %s is within its limit.", n, holdingsWord(n))
		if n == 1 {
			sentence = "Every condition on this wallet's one judged holding is within its limit."
		}
	} else {
		sentence = fmt.Sprintf("No warning sign has gone off on the %d of this wallet's holdings with a note.", ready)
		if ready == 1 {
			sentence = "No warning sign has gone off on the one holding with a note."
		}
	}
	if len(close) > 0 {
		verb := "is"
		if len(close) > 1 {
			verb = "are"
		}
		sub = append(sub, fmt.Sprintf("%s %s close to a limit.", names(close), verb))
	}
	if none > 0 {
		sub = append(sub, fmt.Sprintf("%d more %s no note yet.", none, map[bool]string{true: "has", false: "have"}[none == 1]))
		if line != "" {
			sub = append(sub, line)
		}
	}
	return StateReady, sentence, strings.TrimSpace(strings.Join(sub, " ") + listed)
}

// ---- route ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

// ParseSince reads the browser's last visit: RFC 3339, or milliseconds
// since 1970. A time in the future, or unreadable, is no last visit.
func ParseSince(v string, now time.Time) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		var ms int64
		if _, err := fmt.Sscanf(v, "%d", &ms); err != nil || ms <= 0 {
			return nil
		}
		t = time.UnixMilli(ms)
	}
	t = t.UTC()
	if t.After(now.Add(time.Minute)) {
		return nil
	}
	return &t
}

// Handler serves, public and read-only:
//
//	GET /api/wallets/{address}?since=  a wallet's Holdings page; since is the browser's last visit
//	GET /api/wallets/sample?since=     the demo wallet's, when one is set (its address is never sent)
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	// The demo wallet's Holdings, opened by name so its address never
	// reaches a browser or a URL (the page prints only its short form).
	mux.HandleFunc("GET /api/wallets/sample", func(w http.ResponseWriter, r *http.Request) {
		if sw, line := s.snapshotWallet(r.Context()); sw != nil {
			p, err := s.BuildSnapshot(r.Context(), sw, line, ParseSince(r.URL.Query().Get("since"), s.now()))
			if err != nil {
				log.Printf("holdings: the snapshot's sample wallet: %s", clients.RedactText(err.Error()))
				problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		a := s.SampleWallet()
		if a == "" {
			problem(w, http.StatusNotFound, "no_sample", "This copy of Mandate has no sample wallet. Paste a wallet address instead.")
			return
		}
		s.serve(w, r, a, false)
	})
	mux.HandleFunc("GET /api/wallets/{address}", func(w http.ResponseWriter, r *http.Request) {
		a := r.PathValue("address")
		if _, err := wallet.ParsePublicKey(a); err != nil {
			problem(w, http.StatusBadRequest, "bad_address", "That is not a whole Solana address. Paste all of it.")
			return
		}
		s.serve(w, r, a, s.Signed != nil && s.Signed(r) == a)
	})
	return mux
}

func (s *Service) snapshotWallet(ctx context.Context) (*snapshot.SampleWallet, string) {
	if s.Snapshot == nil {
		return nil, ""
	}
	return s.Snapshot(ctx)
}

// HasSample says GET /api/wallets/sample has a wallet to show: a snapshot's
// sample wallet, or a demo wallet.
func (s *Service) HasSample(ctx context.Context) bool {
	if sw, _ := s.snapshotWallet(ctx); sw != nil {
		return true
	}
	return s.SampleWallet() != ""
}

// BuildSnapshot is the page of a snapshot's sample wallet: its holdings as
// the snapshot carries them, with the snapshot's notes, labelled with its
// line. It reads nothing from Solana or CoinGecko and stores nothing.
func (s *Service) BuildSnapshot(ctx context.Context, sw *snapshot.SampleWallet, line string, since *time.Time) (Page, error) {
	p := Page{Wallet: sw.Short, Judged: []Row{}, Listed: []Row{}, Sample: true, Cap: FullCap, Snapshot: line}
	hs := make([]notes.Holding, 0, len(sw.Holdings))
	amounts := map[string]*float64{}
	for _, h := range sw.Holdings {
		hs = append(hs, notes.Holding{Rank: h.Rank, Mint: h.Mint, Symbol: h.Symbol, ValueUSD: h.ValueUSD, Judged: h.Judged, WhyNot: h.WhyNot})
		amounts[h.Mint] = h.Amount
	}
	at := sw.ReadAt.UTC()
	return s.fill(ctx, p, "", hs, &at, sw.More, since, amounts)
}

// SampleWallet is the first demo wallet, or "" when none is set.
func (s *Service) SampleWallet() string {
	if s.Demo == nil {
		return ""
	}
	if d := s.Demo(); len(d) > 0 {
		if _, err := wallet.ParsePublicKey(d[0]); err == nil {
			return d[0]
		}
	}
	return ""
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request, a string, owner bool) {
	p, err := s.Build(r.Context(), a, owner, ParseSince(r.URL.Query().Get("since"), s.now()))
	if errors.Is(err, ErrSource) {
		log.Printf("holdings: wallet %s: %s", notes.ShortAddress(a), clients.RedactText(strings.ReplaceAll(err.Error(), a, notes.ShortAddress(a))))
		problem(w, http.StatusBadGateway, "source", "Solana or CoinGecko did not answer just now. Nothing was saved. Try again in a minute.")
		return
	}
	if err != nil {
		log.Printf("holdings: wallet %s: %s", notes.ShortAddress(a), clients.RedactText(strings.ReplaceAll(err.Error(), a, notes.ShortAddress(a))))
		problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, p)
}
