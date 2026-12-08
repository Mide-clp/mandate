// Package holdings is the personal door's page: paste a Solana wallet and
// see its largest holdings, worst first, each judged one with Mandate's latest note on the coin, its conditions,
// their state at the last daily check and when each last changed, plus
// what changed since the visitor's last visit.
//
// It never starts a note itself. Notes are written for
// people (a coin page, an owner's wallet) and by
// the analyst's pass over signed-in wallets (notes.PassOwners): when the
// wallet's owner, signed in with it, opens its Holdings, the wallet is
// added to mandate.owner_wallet and its judged holdings get notes at the
// next pass, within the caps. The page says which: notes are coming, the
// day's caps are full, or notes cannot start now. A visitor is told that
// Mandate does not start notes for visitors. A holding with no note says
// so and shows its value. SOL and stablecoins are listed and not judged.
//
// Privacy: a wallet's address is never logged in full. Its holdings read
// is kept under the wallet hash (notes.WalletHash) for 24 hours. Only a signed-in owner's own wallet is kept with its
// address (mandate.owner_wallet, as sessions keep it), for 7 days after
// their latest visit. The last visit is the browser's: it
// sends ?since= and Mandate keeps nothing about the visit.
//
// Cost: a stored read from the last 24 hours costs nothing. A new read is
// one Solana call and one to four CoinGecko calls (token prices, 30 mints
// a call, and SOL's price), within the wallets' own daily cap. No AI.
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
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
)

// StartsPerOpen is the most notes one opening of a wallet starts, largest
// holdings first; the rest start when it is opened again.
const StartsPerOpen = 3

// Caps: a visitor sees the largest 5 holdings; the wallet's owner, signed
// in with it, sees every researched one (at most notes.MaxHoldings).
const (
	VisitorCap = 5
	FullCap    = notes.MaxHoldings
)

// States of a page.
const (
	StateReady       = "ready"       // at least one judged holding has a note
	StateWriting     = "writing"     // notes are being written and none is ready
	StateNoNotes     = "no_notes"    // judged holdings, none with a note yet
	StateNothing     = "nothing"     // only SOL and stablecoins
	StateLeftOut     = "left_out"    // it has coins, and the rules leave every one out
	StateEmpty       = "empty"       // no coin at all
	StateUnavailable = "unavailable" // this copy cannot read Solana now
	StateLimit       = "limit"       // the wallets' daily cap is reached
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
	ValueUSD *float64 `json:"value_usd"`
	Share    *float64 `json:"share"`
	Judged   bool     `json:"judged"`
	WhyNot   string   `json:"why_not,omitempty"`
	// Reason is why a shown coin is not researched: stablecoin or wrapped_sol.
	Reason string `json:"reason,omitempty"`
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
	// Research is the coin's id in the research engine, once it is there
	// (its full research is /research/coin/{subject_id}).
	Research *RowResearch `json:"research,omitempty"`
}

// RowResearch is a holding's id in the research engine.
type RowResearch struct {
	SubjectID string `json:"subject_id"`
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
	// ReadNote says why read_at is older than an hour when Mandate could
	// not read again: today's allowance for reading wallets is used, or it
	// cannot read wallets right now; "" when the read is fresh.
	ReadNote string `json:"read_note"`
	// ResetsAt is when Mandate reads wallets again (the next 00:00 UTC),
	// set with a read_note about today's wallet reads being used up.
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	// CheckedAt is the newest daily reading among the shown notes.
	CheckedAt *time.Time `json:"checked_at"`
	// TotalUSD is the value of every coin in the wallet with a price,
	// TotalOf of them: researched, shown or left out.
	TotalUSD *float64 `json:"total_usd"`
	TotalOf  int      `json:"total_of"`
	// Count is how many holdings CoinGecko could price; Shown how many
	// rows are here; Cap the most this visitor sees (5 or 12).
	Count   int   `json:"count"`
	Shown   int   `json:"shown"`
	Cap     int   `json:"cap"`
	Capped  bool  `json:"capped"`
	Owner   bool  `json:"owner"` // signed in with this wallet
	Judged  []Row `json:"judged"`
	Listed  []Row `json:"listed"`
	Writing int   `json:"writing"`
	// Since is set when the browser sent a last visit.
	Since *Since `json:"since"`
	// Skipped is the one line of how many coins are researched, how many
	// are shown and not researched, and how many are left out and why;
	// LeftOut the coins left out, largest first; Rules the thresholds.
	Skipped string              `json:"skipped"`
	LeftOut []Left              `json:"left_out"`
	Rules   holdingrules.Rules  `json:"rules"`
	Counts  holdingrules.Counts `json:"counts"`
}

// Left is a coin the holdings rules leave out of research.
type Left struct {
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name,omitempty"`
	ValueUSD *float64 `json:"value_usd"`
	Share    *float64 `json:"share"` // of the wallet's value, every priced coin counted
	Rule     string   `json:"rule"`  // value, market, delisted or cap
	Detail   string   `json:"detail"`
	// Anyway: a signed-in person can have it researched anyway
	// (POST /api/coin/{mint}/note?anyway=1): worth the least value held or
	// more, and left out for its market or for being past the largest.
	Anyway    bool     `json:"anyway"`
	Trades24h *int     `json:"trades_24h,omitempty"`
	PoolUSD   *float64 `json:"pool_usd,omitempty"`
}

// Service builds Holdings pages.
type Service struct {
	// Conditions is the coin research's count of a coin's conditions, the
	// one its page shows; ok false when the research has none. Nil: rows
	// count their note's conditions.
	Conditions func(ctx context.Context, mint string) (ConditionsSum, bool)
	// Notes reads wallets and serves notes. Its Chain and Market are the
	// wallets' own (their own daily cap); notes start only through
	// StartNote.
	Notes *notes.Service
	// Connected says whether this copy can read a wallet it has not read
	// (a Solana RPC and live CoinGecko). Nil: connected.
	Connected func() bool
	// Signed is the wallet signed in on the request, or "".
	Signed func(r *http.Request) string
	// StartNote starts a researched holding's note for whoever opened the
	// wallet, signed in or not, inside the notes' and the visitor's limits
	// (an error wrapping notes.ErrDayLimit is a day's limit). Nil: the page
	// never starts a note.
	StartNote func(ctx context.Context, t notes.Token) error
	// Subject is a coin's id in the research engine, "" when it is not
	// there. Nil: no row carries one.
	Subject func(ctx context.Context, mint string) string
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// ErrSource means Solana or CoinGecko did not answer while reading.
var ErrSource = errors.New("a source could not be read")

// Out is a condition outside its limit on some checks, not yet broken
// (a note the thesis engine wrote keeps it as "close").
const Out = "out"

var rank = map[string]int{notes.Broken: 0, Out: 1, notes.Unknown: 2, notes.Holds: 3}

// settle maps a note's condition states to the page's: "close" is
// outside its limit for a note the thesis engine wrote, and within its
// limit (near it) for an earlier note.
func settle(cs []notes.ConditionOut, engine bool) {
	for i := range cs {
		if cs[i].State == notes.Close {
			if engine {
				cs[i].State, cs[i].StateWords = Out, "Outside its limit"
			} else {
				// near its limit is not a change of state
				cs[i].State, cs[i].StateWords, cs[i].Changed = notes.Holds, "Within limit", nil
			}
		}
	}
}

// engineNote says whether the thesis engine wrote a note.
func (s *Service) engineNote(ctx context.Context, noteID int64) bool {
	var ok bool
	_ = s.Notes.DB.Pool.QueryRow(ctx, `select exists (select 1 from mandate.thesis where note_id = $1)`, noteID).Scan(&ok)
	return ok
}

// Build is the page for a wallet. owner says the visitor is signed in
// with it; since is the browser's last visit (nil on a first visit).
func (s *Service) Build(ctx context.Context, address string, owner bool, since *time.Time) (Page, error) {
	p := Page{Wallet: notes.ShortAddress(address), Judged: []Row{}, Listed: []Row{}, LeftOut: []Left{}, Owner: owner, Rules: s.Notes.HoldingRules()}
	p.Cap = VisitorCap
	if owner {
		p.Cap = FullCap
	}
	if owner {
		// the owner, signed in with this wallet: its holdings get notes
		if err := s.Notes.DB.AddOwner(ctx, address, s.now()); err != nil {
			return p, err
		}
	}
	hs, at, more, held, err := s.read(ctx, address)
	p.ReadNote, p.ResetsAt = readNote(held, at), resetsAt(held, s.now())
	switch {
	case errors.Is(err, errNotConnected):
		p.State = StateUnavailable
		p.Sentence = "Mandate cannot read wallets right now."
		p.Sub = "Try again later. Nothing was saved."
		return p, nil
	case errors.Is(err, cg.ErrAllowanceUsed):
		p.State = StateLimit
		p.Sentence = "Mandate cannot read wallets again until 00:00 UTC."
		p.Sub = "Nothing was saved."
		return p, nil
	case err != nil:
		return p, err
	}
	return s.fill(ctx, p, address, hs, at, more, since)
}

// BuildAll is Build over several addresses read as one, a treasury's
// vaults: the same coin in two vaults is one row with the amounts and
// values added, read_at is the oldest read, and a vault that cannot be read
// fails the whole page (a partial treasury would understate it). One
// address is Build.
func (s *Service) BuildAll(ctx context.Context, addresses []string, since *time.Time) (Page, error) {
	if len(addresses) <= 1 {
		a := ""
		if len(addresses) == 1 {
			a = addresses[0]
		}
		return s.Build(ctx, a, false, since)
	}
	p := Page{Wallet: notes.ShortAddress(addresses[0]), Judged: []Row{}, Listed: []Row{}, LeftOut: []Left{}, Rules: s.Notes.HoldingRules(), Cap: VisitorCap}
	heldAny := ""
	var all []notes.Holding
	var at *time.Time
	more := 0
	for _, a := range addresses {
		hs, t, m, held, err := s.read(ctx, a)
		if held != "" {
			heldAny = held
		}
		switch {
		case errors.Is(err, errNotConnected):
			p.State, p.Sentence, p.Sub = StateUnavailable, "Mandate cannot read wallets right now.", "Try again later. Nothing was saved."
			return p, nil
		case errors.Is(err, cg.ErrAllowanceUsed):
			p.State, p.Sentence, p.Sub = StateLimit, "Mandate cannot read wallets again until 00:00 UTC.", "Nothing was saved."
			return p, nil
		case err != nil:
			return p, err
		}
		if t != nil && (at == nil || t.Before(*at)) {
			at = t
		}
		all = append(all, hs...)
		more += m
	}
	p.ReadNote, p.ResetsAt = readNote(heldAny, at), resetsAt(heldAny, s.now())
	return s.fill(ctx, p, addresses[0], MergeHoldings(all), at, more, since)
}

// MergeHoldings adds up the same coin's rows (amounts and values; a row
// researched in either is researched), largest first, ranked again.
func MergeHoldings(hs []notes.Holding) []notes.Holding {
	by := map[string]int{}
	var out []notes.Holding
	add := func(a, b *float64) *float64 {
		switch {
		case a == nil:
			return b
		case b == nil:
			return a
		}
		v := *a + *b
		return &v
	}
	for _, h := range hs {
		i, ok := by[h.Mint]
		if !ok {
			by[h.Mint] = len(out)
			out = append(out, h)
			continue
		}
		o := &out[i]
		o.ValueUSD, o.Amount = add(o.ValueUSD, h.ValueUSD), add(o.Amount, h.Amount)
		if h.Judged && !o.Judged {
			o.Judged, o.Rule, o.WhyNot = true, "", ""
		}
		if o.Symbol == "" {
			o.Symbol, o.Name = h.Symbol, h.Name
		}
	}
	sort.SliceStable(out, func(x, y int) bool { return val(out[x].ValueUSD) > val(out[y].ValueUSD) })
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// hasNote says whether a coin has a note, or one being written.
func (s *Service) hasNote(ctx context.Context, mint string) bool {
	if _, err := s.Notes.DB.Writing(ctx, mint); err == nil {
		return true
	}
	_, err := s.Notes.DB.Latest(ctx, mint)
	return err == nil
}

// fill builds the page's rows and headline from a holdings read.
func (s *Service) fill(ctx context.Context, p Page, address string, hs []notes.Holding, at *time.Time, more int, since *time.Time) (Page, error) {
	p.ReadAt = at
	var kept []notes.Holding
	vs := make([]holdingrules.Verdict, 0, len(hs))
	for i, h := range hs {
		v := holdingrules.Verdict{Code: h.Rule, Reason: h.WhyNot}
		// a left-out coin someone had researched anyway (it has a note, or
		// one is being written) is a researched row from then on
		if p.Rules.AnywayFor(v, h.ValueUSD) && s.hasNote(ctx, h.Mint) {
			v = holdingrules.Verdict{}
			h.Judged, h.Rule, h.WhyNot = true, "", ""
			hs[i] = h
		}
		// A read stored before each coin carried its rule set only SOL and
		// stablecoins aside. SOL is researched now, and so is a row of the
		// page; the others are stablecoins. So the count of researched coins
		// is always the number of researched rows.
		if v.Code == "" && !h.Judged {
			if h.Mint == notes.WSOL {
				h.Judged, h.WhyNot = true, ""
			} else {
				h.Rule = holdingrules.Stable
				v.Code = holdingrules.Stable
			}
			hs[i] = h
		}
		vs = append(vs, v)
		if v.Shown() {
			kept = append(kept, h)
			continue
		}
		p.LeftOut = append(p.LeftOut, Left{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, ValueUSD: h.ValueUSD, Rule: h.Rule, Detail: h.WhyNot,
			Anyway: p.Rules.AnywayFor(v, h.ValueUSD), Trades24h: h.Trades24h, PoolUSD: h.PoolUSD})
	}
	// the left out, largest first: those worth the least value held or
	// more come before the small ones, a coin with no price last
	sort.SliceStable(p.LeftOut, func(i, j int) bool {
		a, b := p.LeftOut[i].ValueUSD, p.LeftOut[j].ValueUSD
		switch {
		case a == nil || b == nil:
			return a != nil
		}
		return *a > *b
	})
	// The wallet's value, and each row's share of it, cover every coin
	// with a price: researched, shown or left out.
	all := hs
	if len(hs) > 0 {
		p.Counts = holdingrules.Count(vs)
		p.Skipped = p.Rules.Line(p.Counts)
	}
	hs = kept
	p.Count = len(hs) + more
	shown := hs
	if len(shown) > p.Cap {
		shown = shown[:p.Cap]
	}
	p.Shown, p.Capped = len(shown), p.Count > len(shown) && p.Cap == VisitorCap
	var total float64
	priced := 0
	for _, h := range all {
		if h.ValueUSD != nil {
			total += *h.ValueUSD
			priced++
		}
	}
	if total > 0 {
		p.TotalUSD, p.TotalOf = &total, priced
		for i := range p.LeftOut {
			if v := p.LeftOut[i].ValueUSD; v != nil {
				sh := *v / total
				p.LeftOut[i].Share = &sh
			}
		}
	}
	var ready, none, started int
	var startErr error
	for _, h := range shown {
		row := Row{Rank: h.Rank, Mint: h.Mint, Symbol: h.Symbol, ValueUSD: h.ValueUSD, Judged: h.Judged, WhyNot: h.WhyNot, Reason: h.Rule, State: RowListed}
		if h.ValueUSD != nil && total > 0 {
			sh := *h.ValueUSD / total
			row.Share = &sh
		}
		row.Name = h.Name
		if h.Mint == notes.WSOL {
			row.Name = "Solana"
		}
		// SOL and stablecoins are shown and not researched.
		if !h.Judged {
			p.Listed = append(p.Listed, row)
			continue
		}
		row.State = RowNone
		if s.Subject != nil {
			if id := s.Subject(ctx, h.Mint); id != "" {
				row.Research = &RowResearch{SubjectID: id}
			}
		}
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
			settle(out.Conditions, s.engineNote(ctx, n.ID))
			row.State = RowReady
			if n.Token.Name != "" {
				row.Name = n.Token.Name
			}
			row.Note = &Note{ID: out.ID, Call: out.Call, WrittenAt: out.WrittenAt, Conditions: out.Conditions}
			row.Worst, row.Tally = Worst(out.Conditions), Tally(out.Conditions)
			// the coin's page leads with the research's conditions: the row says the same
			if s.Conditions != nil {
				if sum, ok := s.Conditions(ctx, row.Mint); ok && sum.Total > 0 {
					row.Worst, row.Tally = sum.Worst(), sum.Tally()
				}
			}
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
		if row.State == RowNone && s.StartNote != nil && startErr == nil && started < StartsPerOpen {
			if err := s.StartNote(ctx, notes.Token{Mint: h.Mint, Symbol: h.Symbol, Name: row.Name}); err != nil {
				startErr = err
			} else {
				row.State = RowWriting
				started++
			}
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
	if s.StartNote != nil && none > 0 {
		line = startWords(startErr)
	}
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
	if none == 0 {
		return "", nil
	}
	switch {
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
		return "Mandate is not starting new notes just now, so these holdings have no note yet.", nil
	case notes.PassDay:
		if !lp.At.Before(today) {
			return NotesLimitLine, nil
		}
	case notes.PassFull:
		if !lp.At.Before(today) {
			return NotesLimitLine, nil
		}
	case notes.PassOff:
		return "Mandate is not starting new notes just now, so these holdings have no note yet.", nil
	}
	return "Mandate writes a note on each of these holdings at its next pass, " + within(lp.Every) + ".", nil
}

// NotesLimitLine is said when the day's notes are all started.
const NotesLimitLine = "Mandate has reached today's limit for new notes. More at 00:00 UTC."

// startWords says why holdings are left with no note after the page
// started what it could.
func startWords(err error) string {
	switch {
	case err == nil:
		return fmt.Sprintf("Mandate starts %d notes each time this wallet is opened, largest first. Open it again to start the rest.", StartsPerOpen)
	case errors.Is(err, notes.ErrDayLimit):
		return NotesLimitLine
	}
	return "Mandate could not start the notes just now. Try again in a minute."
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
// new read (when this copy is connected). Reading a wallet starts no
// research: research in depth starts only when a signed-in wallet presses
// Research it now on a coin.
//
// held is why an older stored read is given instead of a new one:
// heldLimit (today's CoinGecko allowance for wallet reads is used) or
// heldOffline (this copy cannot read); "" when the read is under an hour
// old or new.
func (s *Service) read(ctx context.Context, address string) ([]notes.Holding, *time.Time, int, string, error) {
	return s.readStored(ctx, address)
}

// Why an older read is given.
const (
	heldLimit   = "limit"
	heldOffline = "offline"
)

// resetsAt is the next 00:00 UTC for an old read given because today's
// wallet reads are used up; nil otherwise.
func resetsAt(held string, now time.Time) *time.Time {
	if held != heldLimit {
		return nil
	}
	r := now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	return &r
}

// readNote is the page's line for an older read given because Mandate
// could not read again.
func readNote(held string, at *time.Time) string {
	if at == nil {
		return ""
	}
	when := at.UTC().Format("15:04") + " UTC"
	if d := time.Now().UTC().Truncate(24 * time.Hour); at.UTC().Before(d) {
		when = at.UTC().Format("2 Jan, 15:04") + " UTC"
	}
	switch held {
	case heldLimit:
		return "Mandate has read all the wallets it can today, so these are the coins as read at " + when + ". It reads them again after 00:00 UTC."
	case heldOffline:
		return "Mandate cannot read wallets right now, so these are the coins as read at " + when + "."
	}
	return ""
}

// ReadEvery is how old a wallet's stored read may be when it is opened
// before Solana is asked again.
const ReadEvery = time.Hour

func (s *Service) readStored(ctx context.Context, address string) ([]notes.Holding, *time.Time, int, string, error) {
	_, at, hs, more, err := s.Notes.DB.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return nil, nil, 0, "", err
	}
	if at != nil && s.now().Sub(*at) < ReadEvery && !notes.Outdated(hs) {
		return hs, at, more, "", nil
	}
	if s.Connected != nil && !s.Connected() {
		if at != nil {
			return hs, at, more, heldOffline, nil // an older read is better than none on a copy that cannot read
		}
		return nil, nil, 0, "", errNotConnected
	}
	if _, err := s.Notes.ReadWalletNow(ctx, address); err != nil {
		if errors.Is(err, cg.ErrAllowanceUsed) {
			if at != nil {
				return hs, at, more, heldLimit, nil
			}
			return nil, nil, 0, "", err
		}
		return nil, nil, 0, "", fmt.Errorf("%w: %s", ErrSource, strings.ReplaceAll(err.Error(), address, notes.ShortAddress(address)))
	}
	_, at, hs, more, err = s.Notes.DB.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return nil, nil, 0, "", err
	}
	if at == nil {
		now := s.now()
		at = &now // nothing CoinGecko can price: nothing was stored
	}
	return hs, at, more, "", nil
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

// ConditionsSum is the coin research's one count of every condition on a
// coin (the coin page's), by state.
type ConditionsSum struct {
	State      string // broken, close, unchecked or holds
	Total      int
	Holding    int
	Close      int
	Broken     int
	NotChecked int
}

// Worst is the sum's state as a row's worst state.
func (c ConditionsSum) Worst() string {
	switch {
	case c.Broken > 0:
		return notes.Broken
	case c.Close > 0:
		return notes.Close
	case c.Holding == 0:
		return notes.Unknown
	}
	return notes.Holds
}

// Tally is the sum in a row's words: "4 of 5 within limit, 1 close to its limit".
func (c ConditionsSum) Tally() string {
	out := []string{fmt.Sprintf("%d of %d within limit", c.Holding, c.Total)}
	if c.Close > 0 {
		out = append(out, fmt.Sprintf("%d close to %s", c.Close, map[bool]string{true: "its limit", false: "their limits"}[c.Close == 1]))
	}
	if c.Broken > 0 {
		out = append(out, fmt.Sprintf("%d broken", c.Broken))
	}
	if c.NotChecked > 0 {
		out = append(out, fmt.Sprintf("%d not checked yet", c.NotChecked))
	}
	return strings.Join(out, ", ")
}

// Tally is a row's marks in words: "2 of 4 within limit,
// 1 outside its limit, 1 broken".
func Tally(cs []notes.ConditionOut) string {
	n := map[string]int{}
	for _, c := range cs {
		st := c.State
		if _, ok := rank[st]; !ok {
			st = notes.Unknown
		}
		n[st]++
	}
	out := []string{fmt.Sprintf("%d of %d within limit", n[notes.Holds], len(cs))}
	if n[Out] > 0 {
		out = append(out, fmt.Sprintf("%d outside its limit", n[Out]))
	}
	if n[notes.Broken] > 0 {
		out = append(out, fmt.Sprintf("%d broken", n[notes.Broken]))
	}
	if n[notes.Unknown] > 0 {
		out = append(out, fmt.Sprintf("%d could not be checked", n[notes.Unknown]))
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
	case Out:
		return sym + " is outside a limit: " + s + "." + readWords(c)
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

// leftOutSub is the line under the headline when every coin is left out.
const leftOutSub = "Each coin here is left out for the reason shown below. You can still open any coin by its name or address."

// headline is the page's state and its two lines, by the worst state on
// the wallet's coins.
func headline(p Page, ready, none int, line string) (string, string, string) {
	n := p.Shown
	coins := fmt.Sprintf("%d %s", n, map[bool]string{true: "coin", false: "coins"}[n == 1])
	// with coins left out, the wallet has more than the page's rows
	has := "This wallet has " + coins + "."
	if p.Counts.Total > n {
		has = fmt.Sprintf("This wallet has %d coins; %d %s here.", p.Counts.Total, n, map[bool]string{true: "is", false: "are"}[n == 1])
	}
	switch {
	case p.Shown == 0 && p.Counts.Total == 1:
		return StateLeftOut, "This wallet has 1 coin, and Mandate does not research it.", leftOutSub
	case p.Shown == 0 && p.Counts.Total > 1:
		return StateLeftOut, fmt.Sprintf("This wallet has %d coins, and Mandate researches none of them.", p.Counts.Total), leftOutSub
	case p.Shown == 0:
		return StateEmpty, "Mandate found no coins in this wallet.", "It lists the coins CoinGecko has a price for."
	case ready == 0 && p.Writing > 0:
		return StateWriting, fmt.Sprintf("Mandate is writing a note on %d of the %s in this wallet.", p.Writing, coins),
			"A note says how the coin should do against SOL this week, and what would prove it wrong. You can leave and come back to this page."
	case ready == 0:
		return StateNothing, has + " Mandate has no note on any of them yet.", strings.TrimSpace(line)
	}
	var broken, out []Row
	for _, r := range p.Judged {
		switch r.Worst {
		case notes.Broken:
			broken = append(broken, r)
		case Out:
			out = append(out, r)
		}
	}
	var sub []string
	var sentence string
	switch {
	case len(broken) > 0:
		b := broken[0]
		sentence = fmt.Sprintf("A condition broke on %s, one of the %s in this wallet.", b.Symbol, coins)
		if n == 1 {
			sentence = fmt.Sprintf("A condition broke on %s, the one coin in this wallet.", b.Symbol)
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
	case len(out) == 1:
		sentence = has + " " + out[0].Symbol + " has a condition outside its limit."
	case len(out) > 1:
		sentence = has + " " + names(out) + " have conditions outside their limits."
	case ready == len(p.Judged) && len(p.Listed) == 0:
		sentence = has + " Every condition on them is within its limit."
		if n == 1 {
			sentence = has + " Every condition on it is within its limit."
		}
	default:
		sentence = has + fmt.Sprintf(" Every condition on the %d with a note is within its limit.", ready)
	}
	if len(broken) > 0 && len(out) > 0 {
		sub = append(sub, fmt.Sprintf("%s %s outside a limit.", names(out), map[bool]string{true: "is", false: "are"}[len(out) == 1]))
	}
	if none > 0 {
		sub = append(sub, fmt.Sprintf("%d more %s no note yet.", none, map[bool]string{true: "has", false: "have"}[none == 1]))
		if line != "" {
			sub = append(sub, line)
		}
	}
	return StateReady, sentence, strings.TrimSpace(strings.Join(sub, " "))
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
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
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

func (s *Service) serve(w http.ResponseWriter, r *http.Request, a string, owner bool) {
	p, err := s.Build(r.Context(), a, owner, ParseSince(r.URL.Query().Get("since"), s.now()))
	if errors.Is(err, ErrSource) {
		log.Printf("holdings: wallet %s: %s", notes.ShortAddress(a), clients.RedactText(strings.ReplaceAll(err.Error(), a, notes.ShortAddress(a))))
		problem(w, http.StatusBadGateway, "source", "Mandate could not read this wallet just now. Nothing was saved. Try again in a minute.")
		return
	}
	if err != nil {
		log.Printf("holdings: wallet %s: %s", notes.ShortAddress(a), clients.RedactText(strings.ReplaceAll(err.Error(), a, notes.ShortAddress(a))))
		problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// Summary is a wallet's total value and how many of its researched coins
// have a broken condition, from what Mandate stored at its last read: no
// read of Solana or CoinGecko, and no note is started.
type Summary struct {
	TotalUSD *float64   `json:"total_usd"`
	NeedYou  int        `json:"need_you"`
	ReadAt   *time.Time `json:"read_at"`
}

// Summarize reads a wallet's Summary; a wallet never read has a nil total.
func (s *Service) Summarize(ctx context.Context, address string) (Summary, error) {
	_, at, hs, _, err := s.Notes.DB.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		if errors.Is(err, notes.ErrNotFound) {
			return Summary{}, nil
		}
		return Summary{}, err
	}
	out := Summary{ReadAt: at}
	var total float64
	priced := false
	for _, h := range hs {
		if h.ValueUSD != nil {
			total += *h.ValueUSD
			priced = true
		}
		if !h.Judged {
			continue
		}
		n, err := s.Notes.DB.Latest(ctx, h.Mint)
		if err != nil {
			continue
		}
		v, err := s.Notes.View(ctx, n)
		if err != nil {
			continue
		}
		settle(v.Conditions, s.engineNote(ctx, n.ID))
		if Worst(v.Conditions) == notes.Broken {
			out.NeedYou++
		}
	}
	// a wallet read and found holding nothing is worth $0, not unknown
	if priced || (len(hs) == 0 && at != nil) {
		out.TotalUSD = &total
	}
	return out, nil
}
