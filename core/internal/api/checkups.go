package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/store"
)

// The public check-up: no sign-in. These routes sit outside the team
// routes and the write guard (Handler mounts them on the top mux), so
// anyone may start one; fair use bounds them instead (CheckupFair).
//
//	POST   /api/checkups                       start one: {address, monthly_spend?}
//	GET    /api/checkups/{id}                  progress, then the report
//	GET    /api/checkups/{id}/facts/{fact_id}  a fact behind a figure
//	GET    /api/checkups/{id}/responses/{hash} the stored answer behind a fact
//	POST   /api/checkups/{id}/retry?part=...   read again a part that could not be checked (not counted)
//	POST   /api/checkups/{id}/share            make (or read) the share link; the maker or a team member
//	DELETE /api/checkups/{id}/share            stop sharing; the maker or a team member
//	GET    /api/shares/{token}                 a shared report, read-only, addresses shortened
//	GET    /api/shares/{token}/facts/{fact_id}
//	GET    /api/shares/{token}/responses/{hash}
//
// The check-up's id is the maker's own link and is never shown to people
// the report is shared with: sharing makes a separate token (144 random
// bits) served at /r/{token}. The maker is whoever holds the maker secret
// POST /api/checkups hands back once (maker_secret): the web keeps it in
// the browser's local storage and sends it as the X-Checkup-Maker header;
// the core keeps only a keyed hash of it. Nothing lists check-ups. Every
// answer carries X-Robots-Tag: noindex.

// CheckupFair are the check-ups' fair-use numbers.
type CheckupFair struct {
	// PerDay is how many check-ups one visitor may run a day, resetting
	// at 00:00 UTC. Ones Solana did not answer are not counted.
	PerDay int
	// Reuse is how long a finished check-up of the same address is handed
	// out again instead of reading everything again.
	Reuse time.Duration
	// MaxRetries bounds how often one check-up may be read again.
	MaxRetries int
}

// Default fair use (MANDATE_CHECKUP_PER_DAY, MANDATE_CHECKUP_REUSE_MINUTES).
const (
	DefaultCheckupsPerDay = 10
	DefaultCheckupReuse   = 15 * time.Minute
	DefaultCheckupRetries = 5
)

// MakerHeader carries the maker secret.
const MakerHeader = "X-Checkup-Maker"

var checkupToken = regexp.MustCompile(`^[A-Za-z0-9_-]{22,64}$`)

func (s *Server) checkupHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/checkups", s.postCheckup)
	mux.HandleFunc("GET /api/checkups/latest", s.getLatestCheckup)
	mux.HandleFunc("GET /api/checkups/{id}", s.getCheckup)
	mux.HandleFunc("GET /api/checkups/{id}/facts/{fact_id}", s.getCheckupFact)
	mux.HandleFunc("GET /api/checkups/{id}/responses/{hash}", s.getCheckupResponse)
	mux.HandleFunc("POST /api/checkups/{id}/retry", s.postCheckupRetry)
	mux.HandleFunc("POST /api/checkups/{id}/share", s.postCheckupShare)
	mux.HandleFunc("DELETE /api/checkups/{id}/share", s.deleteCheckupShare)
	mux.HandleFunc("GET /api/shares/{token}", s.getShared)
	mux.HandleFunc("GET /api/shares/{token}/facts/{fact_id}", s.getSharedFact)
	mux.HandleFunc("GET /api/shares/{token}/responses/{hash}", s.getSharedResponse)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A report is for whoever has its link: never in a search engine.
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if s.Checkups == nil {
			problem(w, http.StatusServiceUnavailable, "checkups_off", "Check-ups are not running on this server.")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// isCheckupPath reports whether p is one of the public check-up routes.
func isCheckupPath(p string) bool {
	return p == "/api/checkups" || strings.HasPrefix(p, "/api/checkups/") || strings.HasPrefix(p, "/api/shares/")
}

var (
	saltOnce sync.Once
	salt     []byte
)

func (s *Server) hashKey() []byte {
	var key []byte
	if s.RequesterKey != nil {
		key = s.RequesterKey()
	}
	if len(key) == 0 {
		saltOnce.Do(func() {
			salt = make([]byte, 32)
			_, _ = rand.Read(salt)
		})
		key = salt
	}
	return key
}

func (s *Server) keyed(purpose, v string) string {
	m := hmac.New(sha256.New, s.hashKey())
	m.Write([]byte(purpose + "\x00" + v))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// requester is a keyed hash of the caller's address: enough to count
// check-ups per day, never the IP itself.
func (s *Server) requester(r *http.Request) string {
	return s.keyed("checkup requester", fairuse.ClientIP(r))
}

// isMaker reports whether the request carries the maker secret of cu.
func (s *Server) isMaker(r *http.Request, cu store.Checkup) bool {
	secret := r.Header.Get(MakerHeader)
	if secret == "" || cu.Maker == "" {
		return false
	}
	return hmac.Equal([]byte(s.keyed("checkup maker", secret)), []byte(cu.Maker))
}

// isTeamMember reports whether the signed-in wallet is a member of the
// team kept for the check-up's Squads. The team is the report's multisig, so
// a check-up opened from a vault's address finds it too.
func (s *Server) isTeamMember(r *http.Request, cu store.Checkup) bool {
	if s.Guard == nil || s.Store == nil || !strings.HasPrefix(cu.Kind, "squads") {
		return false
	}
	id, ok := s.Guard.Identify(r)
	if !ok || id.Subject == "" {
		return false
	}
	ms := cu.Address
	var rep struct {
		Multisig string `json:"multisig"`
	}
	if json.Unmarshal(cu.Report, &rep) == nil && rep.Multisig != "" {
		ms = rep.Multisig
	}
	team, err := s.Store.TeamByMultisig(r.Context(), ms)
	if err != nil {
		return false
	}
	teams, err := s.Store.TeamsForWallet(r.Context(), id.Subject)
	if err != nil {
		return false
	}
	for _, t := range teams {
		if t.ID == team.ID {
			return true
		}
	}
	return false
}

func (s *Server) sameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") != "" && !s.Guard.OriginAllowed(r) {
		problem(w, http.StatusForbidden, "foreign_page", "Use Mandate's own page for this.")
		return false
	}
	return true
}

type checkupIn struct {
	Address      string   `json:"address"`
	MonthlySpend *float64 `json:"monthly_spend"`
}

type checkupOut struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// Reused is true when the same address was checked a few minutes ago
	// and that answer is handed out again under this new link.
	Reused bool `json:"reused"`
	// MakerSecret is handed out once: it lets this browser share the
	// report, see its views and stop sharing (X-Checkup-Maker).
	MakerSecret string `json:"maker_secret"`
}

// LineCheckups is the line at the day's check-up limit.
const LineCheckups = "You've reached today's limit for check-ups. Check-ups you already ran, and shared links, still open."

// nextMidnight is when the day's check-ups reset: 00:00 UTC.
func nextMidnight(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// NoTeamLine is said for an address that looks like a Squads vault whose
// team Mandate did not find in its recent transactions.
const NoTeamLine = "This looks like a Squads vault, but none of its recent transactions came from its team, so Mandate could not find the team. Paste the team's address instead: in the Squads app it is under Settings."

// SolanaDownLine is said when Solana did not answer.
const SolanaDownLine = "Mandate could not reach Solana just now. Try again in a minute."

func (s *Server) postCheckup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !s.sameOrigin(w, r) {
		return
	}
	var in checkupIn
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send the address to check, such as {\"address\": \"...\"}.")
		return
	}
	address, err := checkup.Parse(in.Address)
	if errors.Is(err, checkup.ErrNotChecked) {
		problem(w, http.StatusBadRequest, "not_checked", err.Error())
		return
	} else if err != nil {
		problem(w, http.StatusBadRequest, "bad_address", checkup.ErrAddress.Error())
		return
	}
	if in.MonthlySpend != nil && (math.IsNaN(*in.MonthlySpend) || *in.MonthlySpend <= 0 || *in.MonthlySpend > 1e12) {
		problem(w, http.StatusBadRequest, "bad_monthly_spend", "A monthly spend is a dollar amount above zero, such as 58000.")
		return
	}
	now := s.now()
	who := s.requester(r)
	if !s.Checkups.ReadsAddresses() {
		notReading(w)
		return
	}
	// a check-up is of a Squads team: a wallet or a coin is pointed to its
	// own page, and nothing is counted
	if s.CheckupKind != nil {
		kctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		kind, multisig, err := s.CheckupKind(kctx, address)
		cancel()
		switch {
		case errors.Is(err, checkup.ErrVaultRead):
			problem(w, http.StatusBadGateway, "solana", checkup.ErrVaultRead.Error())
			return
		case err != nil:
			problem(w, http.StatusBadGateway, "solana", SolanaDownLine)
			return
		case kind == "vault":
			// looks like a Squads vault, but its team is not in its recent transactions
			writeJSON(w, http.StatusBadRequest, struct {
				Problem
				Address string `json:"address"`
			}{Problem{Error: "no_team", Sentence: NoTeamLine}, address})
			return
		case kind == "wallet":
			writeJSON(w, http.StatusBadRequest, struct {
				Problem
				Address string `json:"address"`
			}{Problem{Error: "wallet", Sentence: "This is a wallet, not a Squads team."}, address})
			return
		case kind == "mint":
			writeJSON(w, http.StatusBadRequest, struct {
				Problem
				Address string `json:"address"`
			}{Problem{Error: "coin", Sentence: "This is a coin, not a Squads team."}, address})
			return
		case kind != "squads":
			problem(w, http.StatusBadRequest, "not_checked", checkup.ErrNotChecked.Error())
			return
		}
		// a vault is checked as its Squads: one address, one history
		if multisig != "" && multisig != address {
			address = multisig
		}
		if s.CheckedSquads != nil && s.Guard != nil {
			if id, ok := s.Guard.Identify(r); ok && id.Subject != "" && multisig != "" {
				s.CheckedSquads(ctx, id.Subject, multisig)
			}
		}
	}
	fair := s.CheckupFair
	// the day's count: the operator (admin token) has none; a signed-in
	// wallet has its own; signed out, the visitors at one network address
	// share one
	counted, limited := who, fair.PerDay > 0 && !s.Operator(r)
	if s.Guard != nil {
		if id, ok := s.Guard.Identify(r); ok && id.Subject != "" {
			counted = s.keyed("checkup requester", "wallet\x00"+id.Subject)
		}
	}
	if limited {
		n, err := s.Store.CheckupsSince(ctx, counted, nextMidnight(now).AddDate(0, 0, -1))
		if err != nil {
			internalError(w, err)
			return
		}
		if n >= fair.PerDay {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(nextMidnight(now).Sub(now).Seconds()))))
			// daily: the refusal lasts until resets_at (00:00 UTC);
			// latest: the address's newest check-up, so a limit never hides
			// a result that exists
			writeJSON(w, http.StatusTooManyRequests, struct {
				Problem
				Daily    bool           `json:"daily"`
				ResetsAt time.Time      `json:"resets_at"`
				Latest   *latestCheckup `json:"latest"`
			}{Problem{Error: "limit", Sentence: LineCheckups}, true, nextMidnight(now), s.latestOf(ctx, address)})
			return
		}
	}
	secret, err := store.NewToken()
	if err != nil {
		internalError(w, err)
		return
	}
	maker := s.keyed("checkup maker", secret)
	if fair.Reuse > 0 {
		if prev, err := s.Store.RecentCheckup(ctx, address, in.MonthlySpend, now.Add(-fair.Reuse)); err == nil {
			cu, err := s.Store.ReuseCheckup(ctx, prev, counted, maker)
			if err != nil {
				internalError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, checkupOut{ID: cu.ID, Status: cu.Status, Reused: true, MakerSecret: secret})
			return
		} else if !errors.Is(err, store.ErrNotFound) {
			internalError(w, err)
			return
		}
	}
	cu, err := s.Store.CreateCheckup(ctx, address, in.MonthlySpend, counted, maker)
	if err != nil {
		internalError(w, err)
		return
	}
	log.Printf("check-up %s of %s started", cu.ID[:4], checkup.Short(address))
	s.Checkups.Start(cu, who)
	writeJSON(w, http.StatusAccepted, checkupOut{ID: cu.ID, Status: cu.Status, MakerSecret: secret})
}

// latestCheckup is an address's newest finished check-up: its link, when it
// was made, and the address it is filed under (the Squads for a vault).
type latestCheckup struct {
	ID        string    `json:"id"`
	CheckedAt time.Time `json:"at"`
	Status    string    `json:"status"`
	Address   string    `json:"address"`
	Kind      string    `json:"kind"`
}

// latestOf is address's newest finished check-up, or nil.
func (s *Server) latestOf(ctx context.Context, address string) *latestCheckup {
	cu, err := s.Store.LatestCheckup(ctx, address)
	if err != nil {
		return nil
	}
	out := &latestCheckup{ID: cu.ID, CheckedAt: cu.CreatedAt.UTC(), Status: cu.Status, Address: cu.Address, Kind: cu.Kind}
	if cu.FinishedAt != nil {
		out.CheckedAt = cu.FinishedAt.UTC()
	}
	var rep struct {
		Multisig string `json:"multisig"`
	}
	if json.Unmarshal(cu.Report, &rep) == nil && rep.Multisig != "" {
		out.Address = rep.Multisig
	}
	return out
}

// getLatestCheckup is GET /api/checkups/latest?address=: the address's
// newest finished check-up (pasted as the Squads, its vault or a wallet), so
// a page opens a result that exists before anyone checks again. 404 none.
func (s *Server) getLatestCheckup(w http.ResponseWriter, r *http.Request) {
	address, err := checkup.Parse(r.URL.Query().Get("address"))
	if errors.Is(err, checkup.ErrNotChecked) {
		problem(w, http.StatusBadRequest, "not_checked", err.Error())
		return
	} else if err != nil {
		problem(w, http.StatusBadRequest, "bad_address", checkup.ErrAddress.Error())
		return
	}
	l := s.latestOf(r.Context(), address)
	if l == nil {
		problem(w, http.StatusNotFound, "none", "Mandate has not checked this address yet.")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// notReading answers while the copy cannot read Solana: nothing is
// started, saved or counted.
func notReading(w http.ResponseWriter) {
	problem(w, http.StatusServiceUnavailable, "unavailable", "Check-ups are not available right now. Try again later.")
}

// checkupView is GET /api/checkups/{id} and GET /api/shares/{token}.
type checkupView struct {
	// ID is the check-up's own link; empty on a shared link.
	ID      string `json:"id"`
	Address string `json:"address"`
	Kind    string `json:"kind"`
	// Status is working, ready or could_not_finish; Error says why one
	// could not finish: failed (Solana did not answer; not counted) or
	// notfound (not a Squads and nothing to price).
	Status string `json:"status"`
	Error  string `json:"error"`
	// Step is the read under way (waiting, reading_address,
	// reading_balances, reading_prices, reading_payments, market_days;
	// done when finished). Reads lists the five reads with their state.
	Step         string          `json:"step"`
	StepSentence string          `json:"step_sentence"`
	StepDetail   json.RawMessage `json:"step_detail"`
	Reads        []readView      `json:"reads"`
	// Waiting is how many check-ups wait for a free place (while waiting).
	Waiting  int             `json:"waiting"`
	Sentence string          `json:"sentence,omitempty"` // why it could not finish
	Report   json.RawMessage `json:"report"`
	Retries  int             `json:"retries"`
	// FactsBase is where the facts behind the figures are read:
	// {facts_base}facts/{id} and {facts_base}responses/{hash}.
	FactsBase  string     `json:"facts_base"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// Mine is true for the maker; CanShare for the maker and the team's
	// members; Share is the live share link, for those who can share.
	Mine     bool       `json:"mine"`
	CanShare bool       `json:"can_share"`
	Share    *shareView `json:"share"`
	Shared   bool       `json:"shared"`
}

type readView struct {
	Step   string `json:"step"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// State is done, now or later.
	State string `json:"state"`
}

type shareView struct {
	Token  string    `json:"token"`
	Path   string    `json:"path"` // /r/{token}
	Views  int       `json:"views"`
	MadeAt time.Time `json:"made_at"`
}

func notFoundCheckup(w http.ResponseWriter) {
	problem(w, http.StatusNotFound, "no_checkup", "There is no check-up at this link. Check that all of it was copied.")
}

func (s *Server) findCheckup(w http.ResponseWriter, r *http.Request) (store.Checkup, bool) {
	id := r.PathValue("id")
	if !checkupToken.MatchString(id) {
		notFoundCheckup(w)
		return store.Checkup{}, false
	}
	cu, err := s.Store.Checkup(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFoundCheckup(w)
		return cu, false
	}
	if err != nil {
		internalError(w, err)
		return cu, false
	}
	return cu, true
}

func (s *Server) view(cu store.Checkup) checkupView {
	v := checkupView{ID: cu.ID, Address: cu.Address, Kind: cu.Kind, Status: cu.Status, Error: cu.Error, Step: cu.Step, StepDetail: cu.StepDetail,
		Report: cu.Report, Retries: cu.Retries, CreatedAt: cu.CreatedAt, FinishedAt: cu.FinishedAt, FactsBase: "/api/checkups/" + cu.ID + "/"}
	if len(v.StepDetail) == 0 {
		v.StepDetail = json.RawMessage("{}")
	}
	if len(v.Report) == 0 {
		v.Report = json.RawMessage("null")
	}
	at := -1
	for i, rd := range checkup.Reads {
		if rd.Step == cu.Step {
			at = i
		}
	}
	if cu.Status != store.CheckupWorking {
		v.Step, at = "done", len(checkup.Reads)
	}
	for i, rd := range checkup.Reads {
		st := "later"
		switch {
		case i < at:
			st = "done"
		case i == at:
			st = "now"
			v.StepSentence = rd.Title
			if day := stepDay(cu.StepDetail); rd.Step == checkup.StepMarketDays && day != "" {
				v.StepSentence = "Checking " + day
			}
		}
		v.Reads = append(v.Reads, readView{Step: rd.Step, Title: rd.Title, Detail: rd.Detail, State: st})
	}
	switch cu.Status {
	case store.CheckupWorking:
		if cu.Step == checkup.StepWaiting {
			v.Waiting = s.Checkups.Waiting()
			v.StepSentence = "Waiting for a free place"
		}
	case store.CheckupCouldNotFinish:
		v.Sentence = cu.Reason
	}
	return v
}

func (s *Server) getCheckup(w http.ResponseWriter, r *http.Request) {
	cu, ok := s.findCheckup(w, r)
	if !ok {
		return
	}
	v := s.view(cu)
	v.Mine = s.isMaker(r, cu)
	if v.Mine || s.isTeamMember(r, cu) {
		v.CanShare = true
		if sh, err := s.Store.LiveShare(r.Context(), cu.ID); err == nil {
			v.Share = &shareView{Token: sh.Token, Path: "/r/" + sh.Token, Views: sh.Views, MadeAt: sh.CreatedAt}
		}
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) getCheckupFact(w http.ResponseWriter, r *http.Request) {
	cu, ok := s.findCheckup(w, r)
	if !ok {
		return
	}
	s.writeFact(w, r, cu, false)
}

func (s *Server) getCheckupResponse(w http.ResponseWriter, r *http.Request) {
	cu, ok := s.findCheckup(w, r)
	if !ok {
		return
	}
	s.writeResponse(w, r, cu, false)
}

func (s *Server) writeFact(w http.ResponseWriter, r *http.Request, cu store.Checkup, shared bool) {
	id, err := strconv.ParseInt(r.PathValue("fact_id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return
	}
	f, err := s.Store.CheckupFact(r.Context(), cu.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		problem(w, http.StatusNotFound, "not_found", "This figure is not part of this check-up.")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if shared {
		writeRaw(w, http.StatusOK, shortened(cu, f))
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) writeResponse(w http.ResponseWriter, r *http.Request, cu store.Checkup, shared bool) {
	resp, err := s.Store.CheckupResponse(r.Context(), cu.ID, r.PathValue("hash"))
	if errors.Is(err, store.ErrNotFound) {
		problem(w, http.StatusNotFound, "not_found", "This answer is not part of this check-up.")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if shared {
		// Solana's answers name the address in full; a shared link never
		// gives the address away.
		b, _ := json.Marshal(resp)
		if strings.Contains(string(b), cu.Address) || addressesIn(cu, b) {
			problem(w, http.StatusForbidden, "names_address", "This answer from Solana names the address, so a shared link does not show it. The figure's fact shows how it was read.")
			return
		}
		writeRaw(w, http.StatusOK, b)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func writeRaw(w http.ResponseWriter, code int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

// fullAddresses are the addresses a shared link must not give away: the
// one pasted, its multisig and the treasury it read.
func fullAddresses(cu store.Checkup) []string {
	out := []string{cu.Address}
	var r struct {
		Multisig *string `json:"multisig"`
		Vault    string  `json:"vault"`
	}
	_ = json.Unmarshal(cu.Report, &r)
	if r.Multisig != nil && *r.Multisig != "" {
		out = append(out, *r.Multisig)
	}
	if r.Vault != "" {
		out = append(out, r.Vault)
	}
	return out
}

func addressesIn(cu store.Checkup, b []byte) bool {
	for _, a := range fullAddresses(cu) {
		if strings.Contains(string(b), a) {
			return true
		}
	}
	return false
}

// shortened is v as JSON with every full address of the check-up written
// short (first 4 and last 4).
func shortened(cu store.Checkup, v any) []byte {
	b, _ := json.Marshal(v)
	s := string(b)
	for _, a := range fullAddresses(cu) {
		s = strings.ReplaceAll(s, a, checkup.Short(a))
	}
	return []byte(s)
}

// retryable reports whether part of cu may be read again: the check-up
// could not finish because Solana did not answer, or the part says so.
func retryable(cu store.Checkup, part string) bool {
	if cu.Status == store.CheckupCouldNotFinish {
		return cu.Error == store.CheckupFailed
	}
	if cu.Status != store.CheckupReady {
		return false
	}
	var r checkup.Report
	if json.Unmarshal(cu.Report, &r) != nil {
		return false
	}
	for _, p := range r.Parts {
		if (part == "" || part == "all" || p.ID == part) && p.Retry {
			return true
		}
	}
	return (part == "" || part == "all" || part == "signing") && r.Signing != nil && r.Signing.Retry
}

// postCheckupRetry reads a check-up again when one of its parts could not
// be checked (part: signing, money, runway or all). The whole check-up is
// read again under the same link, so every figure stays consistent; it is
// not counted against the day's check-ups.
func (s *Server) postCheckupRetry(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	cu, ok := s.findCheckup(w, r)
	if !ok {
		return
	}
	part := r.URL.Query().Get("part")
	switch part {
	case "", "all", "signing", "money", "runway":
	default:
		problem(w, http.StatusBadRequest, "bad_part", "A part is signing, money or runway.")
		return
	}
	if !s.Checkups.ReadsAddresses() {
		notReading(w)
		return
	}
	if cu.ReusedFrom != nil || !retryable(cu, part) {
		problem(w, http.StatusConflict, "nothing_to_retry", "Everything in this part was checked. There is nothing to read again.")
		return
	}
	maxRetries := s.CheckupFair.MaxRetries
	if maxRetries <= 0 {
		maxRetries = DefaultCheckupRetries
	}
	if cu.Retries >= maxRetries {
		problem(w, http.StatusTooManyRequests, "limit", "This check-up cannot be read again. Start a new check-up of the address instead.")
		return
	}
	cu, err := s.Store.RetryCheckup(r.Context(), cu.ID)
	if errors.Is(err, store.ErrNotFound) {
		problem(w, http.StatusConflict, "nothing_to_retry", "This check-up is already being read.")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	s.Checkups.Start(cu, s.requester(r))
	writeJSON(w, http.StatusAccepted, checkupOut{ID: cu.ID, Status: cu.Status})
}

func (s *Server) makerOnly(w http.ResponseWriter, r *http.Request) (store.Checkup, bool) {
	if !s.sameOrigin(w, r) {
		return store.Checkup{}, false
	}
	cu, ok := s.findCheckup(w, r)
	if !ok {
		return cu, false
	}
	if !s.isMaker(r, cu) && !s.isTeamMember(r, cu) {
		problem(w, http.StatusForbidden, "not_maker", "Only the browser that ran this check-up, or a member of its team, can share it or stop sharing it.")
		return cu, false
	}
	return cu, true
}

func (s *Server) postCheckupShare(w http.ResponseWriter, r *http.Request) {
	cu, ok := s.makerOnly(w, r)
	if !ok {
		return
	}
	if cu.Status != store.CheckupReady {
		problem(w, http.StatusConflict, "not_ready", "A check-up can be shared once it is finished.")
		return
	}
	sh, err := s.Store.ShareCheckup(r.Context(), cu.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, shareView{Token: sh.Token, Path: "/r/" + sh.Token, Views: sh.Views, MadeAt: sh.CreatedAt})
}

func (s *Server) deleteCheckupShare(w http.ResponseWriter, r *http.Request) {
	cu, ok := s.makerOnly(w, r)
	if !ok {
		return
	}
	n, err := s.Store.StopSharing(r.Context(), cu.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stopped": n})
}

func notShared(w http.ResponseWriter) {
	problem(w, http.StatusNotFound, "no_share", "This link does not open a report. It may have been copied in part, or its maker stopped sharing it.")
}

func (s *Server) findShared(w http.ResponseWriter, r *http.Request, view bool) (store.Checkup, store.CheckupShare, bool) {
	token := r.PathValue("token")
	if !checkupToken.MatchString(token) {
		notShared(w)
		return store.Checkup{}, store.CheckupShare{}, false
	}
	cu, sh, err := s.Store.SharedCheckup(r.Context(), token, view)
	if errors.Is(err, store.ErrNotFound) {
		notShared(w)
		return cu, sh, false
	}
	if err != nil {
		internalError(w, err)
		return cu, sh, false
	}
	return cu, sh, true
}

// getShared is a shared report: fixed at the check-up's time, read-only,
// with the addresses written short and no link back to the maker's own.
// Each open counts one view.
func (s *Server) getShared(w http.ResponseWriter, r *http.Request) {
	cu, sh, ok := s.findShared(w, r, r.Header.Get(MakerHeader) == "")
	if !ok {
		return
	}
	v := s.view(cu)
	v.ID, v.Address, v.Shared, v.Retries = "", checkup.Short(cu.Address), true, 0
	v.FactsBase = "/api/shares/" + sh.Token + "/"
	writeRaw(w, http.StatusOK, shortened(cu, v))
}

func (s *Server) getSharedFact(w http.ResponseWriter, r *http.Request) {
	cu, _, ok := s.findShared(w, r, false)
	if !ok {
		return
	}
	s.writeFact(w, r, cu, true)
}

func (s *Server) getSharedResponse(w http.ResponseWriter, r *http.Request) {
	cu, _, ok := s.findShared(w, r, false)
	if !ok {
		return
	}
	s.writeResponse(w, r, cu, true)
}

// stepDay is the market day a check-up is playing, from its step detail.
func stepDay(detail json.RawMessage) string {
	var d struct {
		Day string `json:"day"`
	}
	if len(detail) == 0 || json.Unmarshal(detail, &d) != nil {
		return ""
	}
	return d.Day
}
