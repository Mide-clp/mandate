// Package coinpage is the coin door (PLAN-v3 M4): paste a ticker or a mint
// and get one coin's page, no wallet needed. GET /api/coins/{q} answers with
// the coin's latest Mandate note (the call for 7 days against SOL, the case,
// the case against, its conditions with their latest readings, when it was
// written and where its fingerprint is), or, when Mandate has written no
// note on it, the coin's measures now (internal/tokenmeasures) and a plain
// sentence saying so. It never starts a note: notes are written by the
// watch set's batches in the analyst service.
//
// Cost: a coin with a note costs no CoinGecko call. A ticker is found among
// Mandate's notes and the watch set first (free), else through the paste
// box's resolver (2 calls, its own allowance, cached an hour). A coin with
// no note shows the daily collection's readings when there are any (free),
// else reads its measures once (about 7 calls, the coin pages' own daily
// allowance) and keeps them for CacheFor.
package coinpage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/resolve"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

// CacheFor is how long a coin's measures, read for its page, serve every
// visitor.
const CacheFor = 6 * time.Hour

// States of a page.
const (
	StateNote      = "note"       // Mandate's latest note on the coin
	StateMeasures  = "measures"   // no note yet: the coin's measures now
	StateNotFound  = "not_found"  // CoinGecko does not know the ticker or the mint
	StateNotSolana = "not_solana" // CoinGecko knows the coin but it has no Solana mint
)

// Fingerprint states.
const (
	FPOnSolana = "on_solana"
	FPWaiting  = "waiting"
	FPNone     = "none"
)

// MeasureNow is one measure as the page prints it.
type MeasureNow struct {
	ID           string     `json:"id"`
	Label        string     `json:"label"`
	Unit         string     `json:"unit"`
	Value        *float64   `json:"value"`
	Text         string     `json:"text,omitempty"`
	Display      string     `json:"display"`
	AsOf         *time.Time `json:"as_of"`
	Why          string     `json:"why,omitempty"`
	ResponseHash string     `json:"response_hash,omitempty"`
	Endpoint     string     `json:"endpoint,omitempty"`
	JSONPath     string     `json:"json_path,omitempty"`
	How          string     `json:"how,omitempty"`
}

// Page is GET /api/coins/{q}.
type Page struct {
	State  string `json:"state"`
	Q      string `json:"q"`
	Mint   string `json:"mint"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	// Sentence opens the page; Sub is the line under it.
	Sentence string         `json:"sentence"`
	Sub      string         `json:"sub"`
	Note     *notes.NoteOut `json:"note"`
	// ConditionIDs are the note's conditions' ids by their number, for the
	// link to a condition's own page (S20).
	ConditionIDs map[int]int64 `json:"condition_ids"`
	// Fingerprint is on_solana (with its time and transaction), waiting
	// (the note has its hash but the memo has not landed) or none.
	Fingerprint      string     `json:"fingerprint_state"`
	FingerprintWords string     `json:"fingerprint_words"`
	FingerprintAt    *time.Time `json:"fingerprint_at"`
	Signature        string     `json:"fingerprint_signature,omitempty"`
	// Writing is true while a note on the coin is being written.
	// Since is the call's tracker: the coin's change since the note was
	// written less its benchmark's (not the 7-day result).
	Since        *Since          `json:"since"`
	Writing      bool            `json:"writing"`
	WritingSince *time.Time      `json:"writing_since,omitempty"`
	Past         []notes.PastOut `json:"past"`
	// Measures are the coin's measures now (no note only); MeasuresFrom
	// is collected (Mandate's daily collection), read (for this page) or
	// none (could not be read).
	Measures     []MeasureNow `json:"measures"`
	MeasuresFrom string       `json:"measures_from"`
	MeasuresAt   *time.Time   `json:"measures_at"`
	// FactsBase is where the page's numbers open: {facts_base}facts/{id}
	// and {facts_base}responses/{hash}.
	FactsBase string `json:"facts_base"`
}

// Service builds coin pages.
type Service struct {
	Pool     *pgxpool.Pool
	Notes    *notes.Service
	Resolver *resolve.Resolver // may be nil: tickers outside the notes and the watch set are not found
	Reader   *tokenmeasures.Reader
	Now      func() time.Time

	mu     sync.Mutex
	cache  map[string]cachedMeasures
	prices map[string]cachedSince
	bench  struct {
		at       time.Time
		sol, btc *tokenmeasures.Series
	}
}

type cachedMeasures struct {
	at time.Time
	m  []MeasureNow
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

var tickerRE = regexp.MustCompile(`^\$?([A-Za-z0-9]{2,10})$`)

// ErrSource means CoinGecko or Solana did not answer while finding the coin.
var ErrSource = errors.New("a source could not be read")

// IsAddress reports whether q is a whole Solana address.
func IsAddress(q string) bool {
	_, err := wallet.ParsePublicKey(q)
	return err == nil
}

// find turns q into a coin: its mint, ticker and name.
func (s *Service) find(ctx context.Context, q string) (notes.Token, string, error) {
	if IsAddress(q) {
		t := notes.Token{Mint: q}
		if n, err := s.Notes.DB.Latest(ctx, q); err == nil {
			t = n.Token
		} else if w, ok := s.watchCoin(ctx, "mint", q); ok {
			t = w
		}
		return t, "", nil
	}
	m := tickerRE.FindStringSubmatch(q)
	if m == nil {
		return notes.Token{}, StateNotFound, nil
	}
	sym := strings.ToUpper(m[1])
	if t, err := s.Notes.DB.BySymbol(ctx, sym); err == nil {
		return t, "", nil
	}
	if t, ok := s.watchCoin(ctx, "symbol", sym); ok {
		return t, "", nil
	}
	if s.Resolver == nil {
		return notes.Token{Symbol: sym}, StateNotFound, nil
	}
	r, err := s.Resolver.Resolve(ctx, "$"+sym)
	if err != nil {
		return notes.Token{Symbol: sym}, "", ErrSource
	}
	switch {
	case r.Kind != resolve.KindCoin:
		return notes.Token{Symbol: sym}, StateNotFound, nil
	case r.Mint == "":
		return notes.Token{Symbol: r.Symbol, Name: r.Name, CoinID: r.ID}, StateNotSolana, nil
	}
	return notes.Token{Mint: r.Mint, Symbol: r.Symbol, Name: r.Name, CoinID: r.ID}, "", nil
}

// watchCoin finds a coin in the frozen watch set by its mint or ticker.
func (s *Service) watchCoin(ctx context.Context, by, v string) (notes.Token, bool) {
	q := `select mint, symbol, name, coin_id from mandate.watchset_coin where mint = $1 limit 1`
	if by == "symbol" {
		q = `select mint, symbol, name, coin_id from mandate.watchset_coin where upper(symbol) = $1 order by rank limit 1`
	}
	var t notes.Token
	if err := s.Pool.QueryRow(ctx, q, v).Scan(&t.Mint, &t.Symbol, &t.Name, &t.CoinID); err != nil {
		return t, false
	}
	t.Symbol = strings.ToUpper(t.Symbol)
	return t, true
}

func (s *Service) name(t notes.Token) string {
	switch {
	case t.Symbol != "":
		return strings.ToUpper(t.Symbol)
	case t.Mint != "":
		return notes.ShortAddress(t.Mint)
	}
	return "this coin"
}

// Page builds the page for q (a ticker or a mint).
func (s *Service) Page(ctx context.Context, q string) (Page, error) {
	q = strings.TrimSpace(q)
	p := Page{Q: q, Past: []notes.PastOut{}, Measures: []MeasureNow{}, Fingerprint: FPNone}
	t, state, err := s.find(ctx, q)
	if err != nil {
		return p, err
	}
	p.Mint, p.Symbol, p.Name = t.Mint, strings.ToUpper(t.Symbol), t.Name
	who := s.name(t)
	switch state {
	case StateNotFound:
		p.State = StateNotFound
		p.Sentence = fmt.Sprintf("Mandate cannot find %s on CoinGecko.", strings.ToUpper(strings.TrimPrefix(q, "$")))
		if IsAddress(q) {
			p.Sentence = "Mandate cannot find this coin on CoinGecko."
		}
		p.Sub = "Check the name or the address was copied whole, or paste a Squads or a wallet address on Home."
		return p, nil
	case StateNotSolana:
		p.State = StateNotSolana
		p.Sentence = fmt.Sprintf("%s is not a coin on Solana.", who)
		p.Sub = "Mandate only writes about coins on Solana. Paste a Squads or a wallet address, or a Solana coin's address."
		return p, nil
	}
	p.FactsBase = "/api/coins/" + t.Mint + "/"

	if w, err := s.Notes.DB.Writing(ctx, t.Mint); err == nil {
		at := w.CreatedAt
		p.Writing, p.WritingSince = true, &at
	}
	past, err := s.Notes.DB.Past(ctx, t.Mint, 20)
	if err != nil {
		return p, err
	}
	n, err := s.Notes.DB.Latest(ctx, t.Mint)
	switch {
	case err == nil:
		out, err := s.Notes.View(ctx, n)
		if err != nil {
			return p, err
		}
		if err := s.fillReads(ctx, out); err != nil {
			return p, err
		}
		// A limit as a sentence says it: "40%", not "40.0%".
		for i := range out.Conditions {
			if l := &out.Conditions[i].Limit; l.Value != nil {
				l.Display = reading.Value(*l.Value, out.Conditions[i].Unit)
			}
		}
		p.State, p.Note = StateNote, out
		if p.ConditionIDs, err = s.conditionIDs(ctx, n.ID); err != nil {
			return p, err
		}
		if p.Symbol == "" {
			p.Symbol = strings.ToUpper(n.Token.Symbol)
		}
		s.fingerprint(&p, n)
		p.Since = s.since(ctx, n)
		p.Sentence, p.Sub = noteSentence(who, out)
		for _, x := range past {
			if x.ID != n.ID {
				p.Past = append(p.Past, notes.PastView(x))
			}
		}
		return p, nil
	case !errors.Is(err, notes.ErrNotFound):
		return p, err
	}

	p.State = StateMeasures
	p.Sentence = fmt.Sprintf("Mandate has not written a note on %s yet.", who)
	p.Sub = "Below are its numbers from CoinGecko now. A note would add what Mandate expects, and what would prove it wrong."
	if p.Writing {
		p.Sub = "Mandate is writing one now. Below are its numbers from CoinGecko until it is ready."
	}
	s.measures(ctx, &p)
	return p, nil
}

// noteSentence opens a page with a note, in the designer's words (5 Dec):
// "Mandate says JUP will end the week ahead of SOL." and a line that counts
// the conditions within their limits and names a close one with both
// numbers; when one is broken, it leads with the warning sign.
func noteSentence(who string, n *notes.NoteOut) (string, string) {
	said := ""
	if n.Call != nil {
		said = lowerFirst(n.Call.SaidWords)
	}
	total := len(n.Conditions)
	var within, unknown int
	var close, broken *notes.ConditionOut
	for i := range n.Conditions {
		c := &n.Conditions[i]
		switch c.State {
		case notes.Holds:
			within++
		case notes.Close:
			within++
			if close == nil {
				close = c
			}
		case notes.Broken:
			if broken == nil {
				broken = c
			}
		default:
			unknown++
		}
	}
	daily := "Mandate checks each condition once a day."
	if broken != nil {
		sentence := fmt.Sprintf("A warning sign has gone off on %s: %s.", who, lowerFirst(strings.TrimSuffix(broken.Sentence, ".")))
		if said != "" {
			sentence = fmt.Sprintf("Mandate said %s would end the week %s. A warning sign has gone off: %s.", who, said, lowerFirst(strings.TrimSuffix(broken.Sentence, ".")))
		}
		sub := fmt.Sprintf("It was at %s at the last check, and the limit is %s. That is 1 of the %d conditions in the note. %s",
			broken.LastRead.Display, broken.Limit.Display, total, daily)
		return sentence, sub
	}
	sentence := fmt.Sprintf("Mandate's note on %s.", who)
	if said != "" {
		sentence = fmt.Sprintf("Mandate says %s will end the week %s.", who, said)
	}
	var sub []string
	switch {
	case total == 0:
	case total == 1 && within == 1:
		sub = append(sub, "The one condition in the note is within its limit.")
	case total == 2 && within == 2:
		sub = append(sub, "Both conditions in the note are within their limits.")
	case within == total:
		sub = append(sub, fmt.Sprintf("All %d conditions in the note are within their limits.", total))
	default:
		sub = append(sub, fmt.Sprintf("%d of the %d conditions in the note are within their limits.", within, total))
	}
	if close != nil {
		sub = append(sub, fmt.Sprintf("One is close: %s. It was at %s at the last check, and the limit is %s.",
			lowerFirst(strings.TrimSuffix(close.Sentence, ".")), close.LastRead.Display, close.Limit.Display))
	}
	if unknown == 1 {
		sub = append(sub, "Mandate could not check 1 of them at the last check.")
	} else if unknown > 1 {
		sub = append(sub, fmt.Sprintf("Mandate could not check %d of them at the last check.", unknown))
	}
	if total > 0 {
		sub = append(sub, daily)
	}
	return sentence, strings.Join(sub, " ")
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// fingerprint says where the note's fingerprint is. It is never dated
// before it landed.
func (s *Service) fingerprint(p *Page, n notes.Note) {
	switch {
	case n.FPState == "landed" && n.FPSignature != nil:
		p.Fingerprint, p.Signature, p.FingerprintAt = FPOnSolana, *n.FPSignature, n.FPAt
		p.FingerprintWords = "Its fingerprint is on Solana, so nobody can change the note without it showing."
		if n.FPAt != nil {
			p.FingerprintWords = fmt.Sprintf("Its fingerprint went to Solana on %s UTC, so nobody can change the note without it showing.",
				n.FPAt.UTC().Format("2 Jan 2006, 15:04"))
		}
	case n.SHA256 != nil && *n.SHA256 != "":
		p.Fingerprint, p.FingerprintWords = FPWaiting, "Waiting to be put on Solana."
	default:
		p.Fingerprint, p.FingerprintWords = FPNone, ""
	}
}

// measures fills the coin's measures now: the daily collection's latest
// readings when there are any, else one read for this page.
func (s *Service) measures(ctx context.Context, p *Page) {
	if got, at := s.collected(ctx, p.Mint); len(got) > 0 {
		p.Measures, p.MeasuresFrom, p.MeasuresAt = got, "collected", at
		return
	}
	s.mu.Lock()
	c, ok := s.cache[p.Mint]
	s.mu.Unlock()
	if ok && s.now().Sub(c.at) < CacheFor {
		at := c.at
		p.Measures, p.MeasuresFrom, p.MeasuresAt = c.m, "read", &at
		return
	}
	if s.Reader == nil {
		p.MeasuresFrom = "none"
		return
	}
	sol, btc := s.benchmarks(ctx)
	rs := s.Reader.All(ctx, "solana", p.Mint, sol, btc)
	var out []MeasureNow
	read := 0
	for _, r := range rs {
		m := fromReading(r)
		if r.OK() {
			read++
		}
		out = append(out, m)
	}
	if read == 0 {
		p.MeasuresFrom = "none"
		log.Printf("coin page %s: no measure could be read", notes.ShortAddress(p.Mint))
		return
	}
	at := s.now()
	s.mu.Lock()
	if s.cache == nil {
		s.cache = map[string]cachedMeasures{}
	}
	s.cache[p.Mint] = cachedMeasures{at: at, m: out}
	s.mu.Unlock()
	p.Measures, p.MeasuresFrom, p.MeasuresAt = out, "read", &at
}

// benchmarks are SOL's and BTC's daily prices, read once an hour.
func (s *Service) benchmarks(ctx context.Context) (sol, btc *tokenmeasures.Series) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Sub(s.bench.at) > time.Hour {
		s.bench.sol, s.bench.btc, s.bench.at = nil, nil, s.now()
	}
	if s.bench.sol == nil {
		if x, err := s.Reader.MarketChart(ctx, tokenmeasures.SOLCoin, 31); err == nil {
			s.bench.sol = &x
		}
	}
	if s.bench.btc == nil {
		if x, err := s.Reader.MarketChart(ctx, tokenmeasures.BTCCoin, 31); err == nil {
			s.bench.btc = &x
		}
	}
	return s.bench.sol, s.bench.btc
}

// collected is the daily collection's readings of the token on its latest
// day, if that day is no older than yesterday.
func (s *Service) collected(ctx context.Context, mint string) ([]MeasureNow, *time.Time) {
	rows, err := s.Pool.Query(ctx, `select r.measure, r.value, r.text, r.unit, r.response_hash, r.json_path, r.fetched_at, coalesce(x.endpoint, '')
		from mandate.collect_reading r left join mandate.response x on x.hash = r.response_hash
		where r.network = 'solana' and r.address = $1 and r.pool = '' and r.day >= $2::date - 1
		and r.day = (select max(day) from mandate.collect_reading where network = 'solana' and address = $1 and pool = '')`, mint, s.now())
	if err != nil {
		return nil, nil
	}
	defer rows.Close()
	got := map[string]MeasureNow{}
	var latest *time.Time
	for rows.Next() {
		var id, unit, hash, path, ep string
		var v *float64
		var text *string
		var at time.Time
		if err := rows.Scan(&id, &v, &text, &unit, &hash, &path, &at, &ep); err != nil {
			return nil, nil
		}
		r := tokenmeasures.Reading{Measure: id, Value: v, Unit: unit, AsOf: at, Sources: []tokenmeasures.Source{{Hash: hash, Endpoint: ep, Path: path}}}
		if text != nil {
			r.Text = *text
		}
		got[id] = fromReading(r)
		if latest == nil || at.After(*latest) {
			a := at.UTC()
			latest = &a
		}
	}
	if len(got) == 0 {
		return nil, nil
	}
	var out []MeasureNow
	for _, m := range tokenmeasures.Registry {
		if g, ok := got[m.ID]; ok {
			out = append(out, g)
		}
	}
	return out, latest
}

// fromReading is one reading as the page prints it.
func fromReading(r tokenmeasures.Reading) MeasureNow {
	m, _ := tokenmeasures.Find(r.Measure)
	out := MeasureNow{ID: r.Measure, Label: capFirst(m.Label), Unit: r.Unit, Value: r.Value, Text: r.Text, How: m.How}
	if out.Unit == "" {
		out.Unit = m.Unit
	}
	if !r.AsOf.IsZero() {
		at := r.AsOf.UTC()
		out.AsOf = &at
	}
	if len(r.Sources) > 0 {
		out.ResponseHash, out.Endpoint, out.JSONPath = r.Sources[0].Hash, r.Sources[0].Endpoint, r.Sources[0].Path
	}
	switch {
	case r.Reason != "":
		out.Why, out.Display = r.Reason, "Could not check"
	case r.Value != nil:
		out.Display = display(*r.Value, out.Unit)
	case r.Text != "":
		out.Display = wordDisplay(r.Measure, r.Text)
	default:
		out.Display = "Could not check"
	}
	return out
}

func display(v float64, unit string) string {
	switch unit {
	case tokenmeasures.UnitRatio:
		return strconv.FormatFloat(round2(v), 'f', -1, 64) + " times"
	case tokenmeasures.UnitPercent:
		s := reading.Percent(v)
		if v > 0 {
			s = "+" + s
		}
		return s
	}
	return reading.Display(v, unit)
}

func round2(v float64) float64 {
	if v >= 10 {
		return float64(int64(v*10+0.5)) / 10
	}
	return float64(int64(v*100+0.5)) / 100
}

func wordDisplay(id, w string) string {
	switch id + ":" + w {
	case tokenmeasures.MintAuthority + ":none":
		return "No one can make more"
	case tokenmeasures.MintAuthority + ":live":
		return "Someone can still make more"
	case tokenmeasures.FreezeAuthority + ":none":
		return "No one can freeze them"
	case tokenmeasures.FreezeAuthority + ":live":
		return "Someone can still freeze them"
	}
	if w == "unknown" {
		return "Not known"
	}
	return w
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- routes ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

// Handler serves, public and read-only:
//
//	GET /api/coins/{q}                   the coin page for a ticker or a mint
//	GET /api/coins/{q}/conditions/{id}   one condition of a note on the coin (S20)
//	GET /api/coins/{mint}/facts/{id}     one of the coin's note facts, with its CoinGecko answer
//	GET /api/coins/{mint}/responses/{hash} a stored CoinGecko answer behind the page
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/coins/{q}", func(w http.ResponseWriter, r *http.Request) {
		q := r.PathValue("q")
		if len(q) > 64 {
			problem(w, http.StatusBadRequest, "bad_coin", "That is not a coin's ticker or address.")
			return
		}
		p, err := s.Page(r.Context(), q)
		if errors.Is(err, ErrSource) {
			problem(w, http.StatusBadGateway, "source", "Mandate has no prices for this coin just now. Try again in a minute.")
			return
		}
		if err != nil {
			log.Printf("coin page: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
			return
		}
		writeJSON(w, http.StatusOK, p)
	})
	mux.HandleFunc("GET /api/coins/{q}/conditions/{id}", func(w http.ResponseWriter, r *http.Request) {
		q := r.PathValue("q")
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 || len(q) > 64 {
			problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
			return
		}
		p, err := s.Condition(r.Context(), q, id)
		switch {
		case errors.Is(err, ErrNoCondition):
			problem(w, http.StatusNotFound, "not_found", "This condition is not in any of Mandate's notes on this coin.")
		case errors.Is(err, ErrSource):
			problem(w, http.StatusBadGateway, "source", "Mandate has no prices for this coin just now. Try again in a minute.")
		case err != nil:
			log.Printf("condition page: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
		default:
			writeJSON(w, http.StatusOK, p)
		}
	})
	mux.HandleFunc("GET /api/coins/{mint}/facts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 || !IsAddress(r.PathValue("mint")) {
			problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
			return
		}
		f, err := s.fact(r.Context(), r.PathValue("mint"), id)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, http.StatusNotFound, "not_found", "This number is not part of this coin's page.")
			return
		}
		if err != nil {
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not read this number just now.")
			return
		}
		writeJSON(w, http.StatusOK, f)
	})
	mux.HandleFunc("GET /api/coins/{mint}/responses/{hash}", func(w http.ResponseWriter, r *http.Request) {
		a, err := s.answer(r.Context(), r.PathValue("hash"))
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, http.StatusNotFound, "not_found", "This answer is not part of this coin's page.")
			return
		}
		if err != nil {
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not read this answer just now.")
			return
		}
		writeJSON(w, http.StatusOK, a)
	})
	return mux
}

// Fact is a note fact in the shape the page's number panel reads.
type Fact struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Label        string     `json:"label"`
	SubjectLabel string     `json:"subject_label"`
	Value        *float64   `json:"value"`
	TextValue    *string    `json:"text_value"`
	Unit         string     `json:"unit"`
	Display      string     `json:"display"`
	AsOf         time.Time  `json:"as_of"`
	Source       string     `json:"source"`
	Endpoint     *string    `json:"endpoint"`
	FetchedAt    *time.Time `json:"fetched_at"`
	ResponseHash *string    `json:"response_hash"`
	JSONPath     *string    `json:"json_path"`
	Formula      *string    `json:"formula"`
	Worked       *string    `json:"worked"`
	Parents      []Fact     `json:"parents"`
	Recorded     bool       `json:"recorded"`
	Slot         *int64     `json:"slot"`
}

func (s *Service) fact(ctx context.Context, mint string, id int64) (Fact, error) {
	var f Fact
	var rec *bool
	err := s.Pool.QueryRow(ctx, `select f.id, f.name, f.label, f.value::float8, f.text_value, f.unit, f.display, f.as_of, f.source,
		x.endpoint, x.fetched_at, f.response_hash, f.json_path, f.formula, f.worked, x.recorded
		from mandate.analyst_fact f left join mandate.response x on x.hash = f.response_hash where f.id = $1 and f.mint = $2`, id, mint).
		Scan(&f.ID, &f.Name, &f.Label, &f.Value, &f.TextValue, &f.Unit, &f.Display, &f.AsOf, &f.Source, &f.Endpoint, &f.FetchedAt,
			&f.ResponseHash, &f.JSONPath, &f.Formula, &f.Worked, &rec)
	if rec != nil {
		f.Recorded = *rec
	}
	f.Parents = []Fact{}
	f.SubjectLabel = f.Label
	return f, err
}

// Answer is a stored CoinGecko answer as the page's number panel reads it.
type Answer struct {
	Hash      string          `json:"hash"`
	Source    string          `json:"source"`
	Endpoint  string          `json:"endpoint"`
	Status    int             `json:"status"`
	FetchedAt time.Time       `json:"fetched_at"`
	Bytes     int             `json:"bytes"`
	Recorded  bool            `json:"recorded"`
	Body      json.RawMessage `json:"body"`
	Pruned    bool            `json:"pruned"`
}

// answer is a stored CoinGecko market answer. Wallet balance answers are
// never served here: they name a person's wallet.
func (s *Service) answer(ctx context.Context, hash string) (Answer, error) {
	var a Answer
	var body []byte
	err := s.Pool.QueryRow(ctx, `select hash, source, endpoint, status, fetched_at, bytes, recorded, body from mandate.response
		where hash = $1 and source = 'coingecko' and endpoint not like '%wallets%' and url not like '%/wallets/%'`, hash).
		Scan(&a.Hash, &a.Source, &a.Endpoint, &a.Status, &a.FetchedAt, &a.Bytes, &a.Recorded, &body)
	if err != nil {
		return a, err
	}
	a.FetchedAt = a.FetchedAt.UTC()
	if len(body) == 0 || !json.Valid(body) {
		a.Pruned, a.Body = true, json.RawMessage("null")
	} else {
		a.Body = body
	}
	return a, nil
}
