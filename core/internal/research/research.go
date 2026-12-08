// Package research joins Mandate to its research engine (research-core, a
// service on the compose network that is never published to the host).
//
// Coins go in one way only: a person brings them. A coin looked up on the
// coin page that passes the market and listing rules, and the researched
// holdings of a wallet someone signed in with or entered, are written into
// the engine through its own API the way its operator adds a coin: onto one
// list, then a deep dive asked for. Mandate adds nothing by itself, and
// nothing here finds coins.
//
// Each coin is sent once (mandate.research_subject keeps it, with the
// engine's ids), and at most MANDATE_RESEARCH_SUBJECTS_PER_DAY new coins a
// UTC day are sent, counted in public.usage_daily like every other daily cap.
//
// The engine's report on a coin is read back through the same API for the
// coin page, kept a minute. Nothing here calls an AI model: the engine's
// worker does the research, on its own daily cap.
//
// Without MANDATE_RESEARCH_URL nothing is sent or read. Without the write
// token (research_core_token in the keys folder, the same file research-core
// reads as its CORE_TOKEN_FILE) nothing is sent. When the engine is down the
// coin page and the wallet page work as they do without it.
package research

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/mandate/internal/notes"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"
)

// Ways a coin reaches the engine.
const (
	ViaCoin   = "coin"   // looked up on the coin page
	ViaWallet = "wallet" // a researched holding of a signed-in or entered wallet
)

// ListName is the engine list every coin a person brings goes on.
const ListName = "Brought to Mandate"

// Usage keys of the daily cap in public.usage_daily.
const (
	capSubject  = "research"
	capResource = "subjects"
)

var (
	// ErrOff means the engine is not configured, or its write token is absent.
	ErrOff = errors.New("research is not configured")
	// ErrCap means today's new coins are all sent.
	ErrCap = errors.New("today's coins for research are all sent")
)

// Config sets up the seam.
type Config struct {
	BaseURL string        // e.g. http://research-core:8787
	Token   func() string // the engine's write token, read at each write
	PerDay  int           // new coins sent a UTC day at most (0: none)
	// Allow, when set, is asked before a coin new to the engine is queued,
	// with the asking request's context (the visitor's own daily share);
	// an error leaves the coin unsent until it is next seen.
	Allow func(ctx context.Context) error
	// Names, when set, gives what Mandate knows of a coin as it is sent:
	// its ticker, its name and its CoinGecko id (any may be empty).
	Names func(ctx context.Context, mint string) (symbol, name, coinID string)
	Pool  *pgxpool.Pool
	HTTP  *http.Client // nil: a plain client; each call has its own timeout
	Now   func() time.Time
}

// Seam is the one way coins go into the engine, and its reports come back.
type Seam struct {
	cfg     Config
	counter fairuse.PGCounter

	listMu sync.Mutex
	listID string

	queueOnce sync.Once
	queue     chan job
	pendMu    sync.Mutex
	pending   map[string]bool

	cacheMu sync.Mutex
	cache   map[string]cached

	saidMu sync.Mutex
	said   string
}

type job struct{ mint, symbol, via string }

type cached struct {
	rep Report
	ok  bool
	at  time.Time
}

// CacheFor is how long a coin's report is kept before it is read again.
const CacheFor = time.Minute

// Timeouts of one call to the engine.
const (
	readTimeout  = 3 * time.Second
	writeTimeout = 20 * time.Second
)

// New builds the seam; nil when no base URL is set.
func New(cfg Config) *Seam {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.BaseURL == "" {
		return nil
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{}
	}
	return &Seam{cfg: cfg, counter: fairuse.PGCounter{Pool: cfg.Pool}, pending: map[string]bool{}, cache: map[string]cached{}}
}

// UseNames sets Config.Names after the seam is made (call it before coins
// are sent).
func (s *Seam) UseNames(f func(ctx context.Context, mint string) (symbol, name, coinID string)) {
	if s != nil {
		s.cfg.Names = f
	}
}

func (s *Seam) now() time.Time {
	if s.cfg.Now != nil {
		return s.cfg.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Seam) token() string {
	if s.cfg.Token == nil {
		return ""
	}
	return strings.TrimSpace(s.cfg.Token())
}

// sayOnce logs a line when it differs from the last one, so an engine that
// is down is said once, not on every page.
func (s *Seam) sayOnce(msg string) {
	s.saidMu.Lock()
	defer s.saidMu.Unlock()
	if msg != s.said {
		log.Printf("research: %s", msg)
		s.said = msg
	}
}

// Short is a coin's address in the short form logs use.
func Short(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// What Request did with a coin.
const (
	BringOff    = "off"    // the engine is not set up, or the coin has no address
	BringHave   = "have"   // the engine has the coin already, or it is on its way
	BringQueued = "queued" // the coin is on its way to the engine now
	BringLimit  = "limit"  // the asker's own share of new coins for today is used
	BringFull   = "full"   // today's new coins are all sent, or too many wait
)

// Bring sends a coin to the engine in the background, once; it never
// blocks the page that asked. A coin the engine has already costs nothing;
// a new one first takes the asker's share (Config.Allow). A nil seam does
// nothing.
func (s *Seam) Bring(ctx context.Context, mint, symbol, via string) {
	_ = s.Request(ctx, mint, symbol, via)
}

// Request is Bring that says what it did (the Bring words above). The
// asker's share is taken only when the coin can still be sent today.
func (s *Seam) Request(ctx context.Context, mint, symbol, via string) string {
	if s == nil || mint == "" || s.token() == "" {
		return BringOff
	}
	s.pendMu.Lock()
	waiting := s.pending[mint]
	s.pendMu.Unlock()
	if waiting {
		return BringHave
	}
	if _, _, ok, err := s.Added(ctx, mint); err != nil {
		return BringOff
	} else if ok {
		return BringHave
	}
	if n, err := s.SentToday(ctx); err != nil {
		return BringOff
	} else if n >= s.cfg.PerDay {
		return BringFull
	}
	if s.cfg.Allow != nil {
		if err := s.cfg.Allow(ctx); err != nil {
			return BringLimit
		}
	}
	s.queueOnce.Do(func() {
		s.queue = make(chan job, 256)
		go s.drain()
	})
	s.pendMu.Lock()
	if s.pending[mint] {
		s.pendMu.Unlock()
		return BringHave
	}
	s.pending[mint] = true
	s.pendMu.Unlock()
	select {
	case s.queue <- job{mint, symbol, via}:
		return BringQueued
	default:
		s.pendMu.Lock()
		delete(s.pending, mint)
		s.pendMu.Unlock()
		s.sayOnce("too many coins waiting to be sent; " + Short(mint) + " is sent when it is next seen")
		return BringFull
	}
}

// drain sends queued coins one at a time, so the daily count is exact.
func (s *Seam) drain() {
	for j := range s.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 2*writeTimeout)
		err := s.Add(ctx, j.mint, j.symbol, j.via)
		cancel()
		s.pendMu.Lock()
		delete(s.pending, j.mint)
		s.pendMu.Unlock()
		switch {
		case err == nil:
		case errors.Is(err, ErrCap):
			s.sayOnce(err.Error())
		default:
			s.sayOnce(fmt.Sprintf("could not send %s: %v", Short(j.mint), err))
		}
	}
}

// Added reports whether a coin was already sent, with the engine's ids.
func (s *Seam) Added(ctx context.Context, mint string) (subjectID, itemID string, ok bool, err error) {
	err = s.cfg.Pool.QueryRow(ctx, `select subject_id, item_id from mandate.research_subject where mint = $1`, mint).Scan(&subjectID, &itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	return subjectID, itemID, err == nil, err
}

// SentToday is how many new coins were sent today.
func (s *Seam) SentToday(ctx context.Context) (int, error) {
	return s.counter.Count(ctx, s.now().Truncate(24*time.Hour), capSubject, capResource)
}

// item is the engine's list row as its API returns it.
type item struct {
	ID        string    `json:"id"`
	SubjectID string    `json:"subject_id"`
	AddedAt   time.Time `json:"added_at"`
	Research  *struct {
		JobID    string `json:"job_id"`
		Stage    string `json:"stage"`
		ReportID string `json:"report_id"`
	} `json:"research"`
}

// Redo asks for a new deep dive on a coin the engine has, inside the
// asker's daily share (Config.Allow). BringQueued: asked; BringHave: one is
// waiting already, and no share is used; BringLimit: the share is used;
// BringOff: the engine does not have the coin or did not take it.
func (s *Seam) Redo(ctx context.Context, mint string) string {
	if s == nil || mint == "" || s.token() == "" {
		return BringOff
	}
	sid, item, ok, err := s.Added(ctx, mint)
	if err != nil || !ok || item == "" {
		return BringOff
	}
	var open []struct {
		Status string `json:"status"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/jobs?kind=research&subject_id="+url.QueryEscape(sid), nil, &open, http.StatusOK); err != nil {
		return BringOff
	}
	for _, j := range open {
		if j.Status == "queued" || j.Status == "running" {
			return BringHave
		}
	}
	if s.cfg.Allow != nil {
		if err := s.cfg.Allow(ctx); err != nil {
			return BringLimit
		}
	}
	var out map[string]any
	if err := s.call(ctx, writeTimeout, http.MethodPost, "/api/watchlist-items/"+url.PathEscape(item)+"/research", map[string]any{}, &out,
		http.StatusCreated, http.StatusConflict); err != nil {
		return BringOff
	}
	if _, refused := out["error"]; refused {
		return BringHave
	}
	return BringQueued
}

// Add sends one coin now: it goes on the engine's list and a deep dive is
// asked for. A coin sent before is left as it is; a new one counts against
// today's cap and is refused once the cap is reached.
func (s *Seam) Add(ctx context.Context, mint, symbol, via string) error {
	return s.add(ctx, mint, symbol, via, true)
}

// add puts a coin on the engine's list; dive asks for its deep dive too.
func (s *Seam) add(ctx context.Context, mint, symbol, via string, dive bool) error {
	if s == nil || s.token() == "" {
		return ErrOff
	}
	if via != ViaCoin && via != ViaWallet {
		return fmt.Errorf("unknown way in %q", via)
	}
	if _, _, ok, err := s.Added(ctx, mint); err != nil || ok {
		return err
	}
	if n, err := s.SentToday(ctx); err != nil {
		return err
	} else if n >= s.cfg.PerDay {
		return ErrCap
	}
	list, err := s.list(ctx)
	if err != nil {
		return err
	}
	note := "Looked up on Mandate"
	if via == ViaWallet {
		note = "Held in a wallet on Mandate"
	}
	if symbol != "" {
		note += " (" + strings.ToUpper(symbol) + ")"
	}
	body := map[string]string{"token_address": mint, "chain": "solana", "asset_type": "crypto", "note": note, "symbol": symbol}
	if s.cfg.Names != nil {
		sym, name, coinID := s.cfg.Names(ctx, mint)
		if body["symbol"] == "" {
			body["symbol"] = sym
		}
		body["name"], body["listed_id"] = name, coinID
	}
	var it item
	if err := s.call(ctx, writeTimeout, http.MethodPost, "/api/watchlists/"+list+"/items", body, &it, http.StatusCreated); err != nil {
		return err
	}
	if it.ID == "" || it.SubjectID == "" {
		return errors.New("the list answered without the coin's ids")
	}
	if dive && (it.Research == nil || (it.Research.JobID == "" && it.Research.ReportID == "")) {
		// already queued (409) is fine
		if err := s.call(ctx, writeTimeout, http.MethodPost, "/api/watchlist-items/"+it.ID+"/research", map[string]any{}, nil,
			http.StatusCreated, http.StatusConflict); err != nil {
			return err
		}
	}
	tag, err := s.cfg.Pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, $2, $3, $4)
		on conflict (mint) do nothing`, mint, it.SubjectID, it.ID, via)
	if err != nil {
		return err
	}
	// Only a coin new to the engine counts: one already on its list (sent
	// before this copy kept it) costs nothing today.
	if tag.RowsAffected() == 1 && (it.AddedAt.IsZero() || s.now().Sub(it.AddedAt.UTC()) < 10*time.Minute) {
		if _, _, err := s.counter.Incr(ctx, s.now().Truncate(24*time.Hour), capSubject, capResource, max(s.cfg.PerDay, 1)); err != nil {
			return err
		}
	}
	s.forget(mint)
	return nil
}

// list finds the engine list coins go on, making it the first time.
func (s *Seam) list(ctx context.Context) (string, error) {
	s.listMu.Lock()
	defer s.listMu.Unlock()
	if s.listID != "" {
		return s.listID, nil
	}
	var lists []struct {
		ID    string `json:"id"`
		Owner string `json:"owner"`
		Name  string `json:"name"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/watchlists", nil, &lists, http.StatusOK); err != nil {
		return "", err
	}
	for _, l := range lists {
		if l.Name == ListName && l.Owner != "mandate" {
			s.listID = l.ID
			return l.ID, nil
		}
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := s.call(ctx, writeTimeout, http.MethodPost, "/api/watchlists", map[string]string{"name": ListName}, &made, http.StatusCreated); err != nil {
		return "", err
	}
	if made.ID == "" {
		return "", errors.New("the new list has no id")
	}
	s.listID = made.ID
	return made.ID, nil
}

// statusError is an answer from the engine with a status the call did not
// want (not 404).
type statusError struct {
	code        int
	where, text string
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: %d %s", e.where, e.code, e.text) }

// errNotFound is a 404 from the engine.
var errNotFound = errors.New("not found")

// call makes one request to the engine. Writes carry the token; it is never
// put in an error or a log line.
func (s *Seam) call(ctx context.Context, timeout time.Duration, method, path string, body, out any, want ...int) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("Authorization", "Bearer "+s.token())
	}
	resp, err := s.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("the engine could not be reached (%s %s)", method, path)
	}
	defer resp.Body.Close()
	ok := false
	for _, c := range want {
		ok = ok || resp.StatusCode == c
	}
	if !ok {
		if resp.StatusCode == http.StatusNotFound {
			return errNotFound
		}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return &statusError{code: resp.StatusCode, where: method + " " + path, text: strings.TrimSpace(string(msg))}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func (s *Seam) forget(mint string) {
	s.cacheMu.Lock()
	delete(s.cache, mint)
	s.cacheMu.Unlock()
}

// ErrNotSent means the coin is not in the research engine yet, so nothing
// can be asked about it.
var ErrNotSent = errors.New("the coin is not in the research engine yet")

// Refused is the engine turning a question away (its limits or its
// switches); Code is its HTTP status. Its text is for the log only.
type Refused struct {
	Code int
	Text string
}

func (r Refused) Error() string {
	return fmt.Sprintf("the research engine refused the question (%d): %s", r.Code, r.Text)
}

// Ask puts a question about a coin to the engine, which answers it in the
// background; the answer appears among the coin's asks.
// The question is the asking wallet's own: its id is kept with the wallet
// (as a hash), and only that wallet reads it back (Mine, the door).
func (s *Seam) Ask(ctx context.Context, mint, question, wallet string) error {
	if s == nil || s.token() == "" {
		return ErrOff
	}
	subject, _, ok, err := s.Added(ctx, mint)
	if err != nil {
		return err
	}
	if !ok {
		// A coin the person brings can be asked about at once: it goes on
		// the engine's list (a new coin for today's cap) without a deep dive.
		if err := s.add(ctx, mint, "", ViaCoin, false); err != nil {
			return err
		}
		if subject, _, ok, err = s.Added(ctx, mint); err != nil {
			return err
		} else if !ok {
			return ErrNotSent
		}
	}
	var made struct {
		Ask struct {
			ID string `json:"id"`
		} `json:"ask"`
	}
	err = s.call(ctx, writeTimeout, http.MethodPost, "/api/subjects/"+subject+"/asks", map[string]any{"question": question}, &made, http.StatusCreated)
	if err == nil {
		s.noteAsk(ctx, made.Ask.ID, subject, wallet)
	}
	var se *statusError
	if errors.As(err, &se) {
		return Refused{Code: se.code, Text: se.text}
	}
	if err == nil {
		s.forget(mint) // the next read shows the question
	}
	return err
}

// noteAsk keeps whose question a question is.
func (s *Seam) noteAsk(ctx context.Context, askID, subject, wallet string) {
	if s == nil || s.cfg.Pool == nil || askID == "" || wallet == "" {
		return
	}
	if _, err := s.cfg.Pool.Exec(ctx, `insert into mandate.research_ask (ask_id, subject_id, wallet_hash) values ($1, $2, $3)
		on conflict (ask_id) do nothing`, askID, subject, notes.WalletHash(wallet)); err != nil {
		log.Printf("research: could not keep whose question it is: %s", clients.RedactText(err.Error()))
	}
}

// AsksOf are the ids of the questions a wallet asked ("" subject: on any
// coin). Signed out, or on a failure, none.
func (s *Seam) AsksOf(ctx context.Context, wallet, subject string) map[string]bool {
	out := map[string]bool{}
	if s == nil || s.cfg.Pool == nil || wallet == "" {
		return out
	}
	rows, err := s.cfg.Pool.Query(ctx, `select ask_id from mandate.research_ask where wallet_hash = $1 and ($2 = '' or subject_id = $2)`,
		notes.WalletHash(wallet), subject)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// Mine are a wallet's own questions on a coin, newest first, read from the
// engine now. ok is false when the engine could not be read or the coin was
// never sent.
func (s *Seam) Mine(ctx context.Context, mint, wallet string) ([]Ask, bool) {
	out := []Ask{}
	if s == nil || wallet == "" {
		return out, false
	}
	subject, _, ok, err := s.Added(ctx, mint)
	if err != nil || !ok {
		return out, false
	}
	own := s.AsksOf(ctx, wallet, subject)
	if len(own) == 0 {
		return out, true
	}
	var asks askList
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/subjects/"+subject+"/asks", nil, &asks, http.StatusOK); err != nil {
		return out, false
	}
	kept := asks.Asks[:0]
	for _, a := range asks.Asks {
		if own[a.ID] {
			kept = append(kept, a)
		}
	}
	asks.Asks = kept
	return mapAsks(asks), true
}
