package api

// The asset page's two reads beside GET /api/subjects/{id}:
//
//   - GET /api/subjects/{id}/market: what the asset is worth and how it has
//     moved (package prices, Market), read on demand from the free sources
//     by kind, cached five minutes, bounded by a timeout, with Mandate's
//     own price marks and the find's signals filling what the sources left
//     short. Read only: nothing is written, not even a price mark.
//   - GET /api/subjects/{id}/finding: why Mandate found it and what the
//     checks said: the find (feed, when, how often, the listing), the safety
//     check per check in plain words with its numbers, the Scout's rating,
//     one line, reasons, red flags and questions, the sign-off state with the
//     deep dive's cost in the sign-off list's words, and any deep dive on its
//     way. Labels, the find's reason and the Scout's thesis line are read when
//     the columns or fields exist (migration 0035) and are null otherwise.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/identity"
	researchlabels "github.com/mide-clp/mandate/research/core/internal/labels"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
)

func (s *Server) marketRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/subjects/{id}/market", s.subjectMarket)
	mux.HandleFunc("GET /api/subjects/{id}/finding", s.subjectFinding)
}

// WithMarket sets the market reader (tests point one at httptest servers).
func (s *Server) WithMarket(m *prices.Market) *Server {
	s.market = m
	return s
}

func (s *Server) marketReader() *prices.Market {
	s.marketOnce.Do(func() {
		if s.market == nil {
			s.market = prices.NewMarket(prices.Shared(s.pool).Sources())
		}
	})
	return s.market
}

// MarketTarget maps an asset's identity to the ids each market family needs.
func MarketTarget(id identity.Identity, subjectIdentifier string) prices.MarketTarget {
	t := prices.MarketTarget{Kind: id.Kind, CoinGeckoID: id.CoinGeckoID, Chain: id.Chain, Address: id.Address, Ticker: id.Ticker}
	switch id.Kind {
	case "protocol", "project":
		slug := strings.TrimSpace(id.Identifier)
		if slug == "" {
			slug = strings.TrimSpace(subjectIdentifier)
		}
		if slug != "" && identity.Shape(slug) == "" && !strings.Contains(slug, "/") {
			t.Slug = slug
		}
	case "stock":
		if t.Ticker == "" {
			t.Ticker = strings.ToUpper(strings.TrimSpace(subjectIdentifier))
		}
	}
	best := -1.0
	for _, p := range id.Pairs {
		liq := 0.0
		if p.LiquidityUSD != nil {
			liq = *p.LiquidityUSD
		}
		if p.Address != "" && liq > best {
			best, t.Pool = liq, p.Address
		}
	}
	return t
}

type marketBody struct {
	SubjectID string `json:"subject_id"`
	Kind      string `json:"kind"`
	prices.MarketView
	StoredMarks int `json:"stored_marks"`
}

func (s *Server) subjectMarket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in, err := identity.Load(ctx, s.pool, r.PathValue("id"))
	if errors.Is(err, identity.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		log.Printf("market: %v", err)
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	id := identity.Build(in)
	target := MarketTarget(id, in.Subject.Identifier)
	marks, err := s.storedMarks(ctx, in.Subject.ID)
	if err != nil {
		log.Printf("market marks: %v", err)
	}
	signals, at := latestSignals(in.Candidates)

	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	view := s.marketReader().Read(rctx, target)
	var days []prices.Point
	if len(view.Series) == 0 {
		var src string
		if days, src, err = s.cmcHistory(ctx, in.Subject.ID); err != nil {
			log.Printf("market cmc history: %v", err)
		} else {
			prices.History(&view, days, src)
		}
	}
	prices.Stored(&view, marks, signals, at)
	if view.PriceUSD == nil && len(days) > 0 {
		last := days[len(days)-1]
		p, t := last.V, time.UnixMilli(last.T).UTC()
		view.PriceUSD, view.AsOf = &p, &t
		view.Notes = append(view.Notes, "The price is CoinMarketCap's last daily quote.")
	}
	writeJSON(w, http.StatusOK, marketBody{SubjectID: in.Subject.ID, Kind: in.Subject.Kind, MarketView: view, StoredMarks: len(marks)})
}

// cmcHistory is the subject's CoinMarketCap daily prices for the last year,
// oldest first, and the page they are sourced to.
func (s *Server) cmcHistory(ctx context.Context, subjectID string) ([]prices.Point, string, error) {
	rows, err := s.pool.Query(ctx, `select (extract(epoch from q.day::timestamp at time zone 'utc') * 1000)::bigint, q.price::float8, coalesce(t.cmc_slug, '')
		from subject_tokens t join cmc_quote_daily q on q.cmc_id = t.cmc_id
		where t.subject_id = $1 and q.price > 0 and q.day > current_date - 366 order by q.day`, subjectID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []prices.Point
	slug := ""
	for rows.Next() {
		var p prices.Point
		if err := rows.Scan(&p.T, &p.V, &slug); err != nil {
			return nil, "", err
		}
		out = append(out, p)
	}
	src := "CoinMarketCap daily history"
	if slug != "" {
		src += " (coinmarketcap.com/currencies/" + slug + ")"
	}
	return out, src, rows.Err()
}

// storedMarks is Mandate's own marks for the last 90 days, oldest first.
func (s *Server) storedMarks(ctx context.Context, subjectID string) ([]prices.Point, error) {
	rows, err := s.pool.Query(ctx, `select (extract(epoch from ts) * 1000)::bigint, price_usd from price_history
		where subject_id = $1 and price_usd > 0 and ts > now() - interval '90 days' order by ts limit 20000`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []prices.Point
	for rows.Next() {
		var p prices.Point
		if err := rows.Scan(&p.T, &p.V); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// latestSignals is the newest find's signals and when it was last seen.
func latestSignals(cs []identity.Candidate) (map[string]float64, *time.Time) {
	var best *identity.Candidate
	for i := range cs {
		if len(cs[i].Signals) > 0 && (best == nil || cs[i].FirstSeen.After(best.FirstSeen)) {
			best = &cs[i]
		}
	}
	if best == nil {
		return nil, nil
	}
	at := best.FirstSeen
	if best.GateAt != nil {
		at = *best.GateAt
	}
	return best.Signals, &at
}

// Finding is GET /api/subjects/{id}/finding.
type Finding struct {
	SubjectID string           `json:"subject_id"`
	Symbol    string           `json:"symbol,omitempty"`
	Candidate *FindCandidate   `json:"candidate"`
	Checks    *FindChecks      `json:"checks"`
	Scout     *FindScout       `json:"scout"`
	Signoff   FindSignoff      `json:"signoff"`
	Research  FindResearch     `json:"research"`
	Estimate  signoff.Estimate `json:"estimate"`
}

// FindCandidate is the find behind the asset: where and when it was seen.
type FindCandidate struct {
	ID         string             `json:"id"`
	Status     string             `json:"status"`
	Next       string             `json:"next"`
	Feed       string             `json:"feed"`
	Feeds      []string           `json:"feeds"`
	FeedWords  string             `json:"feed_words"`
	Why        string             `json:"why"`
	FirstSeen  time.Time          `json:"first_seen"`
	LastSeen   time.Time          `json:"last_seen"`
	SeenCount  int                `json:"seen_count"`
	URL        string             `json:"url,omitempty"`
	DropReason string             `json:"drop_reason,omitempty"`
	Signals    map[string]float64 `json:"signals"`
	// Null (reason) or [] (labels) until the find is labelled.
	Reason *string  `json:"reason"`
	Labels []string `json:"labels"`
}

// FindCheck is one safety check: its plain name, what it found with its
// numbers, and what failing it means.
type FindCheck struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Tier        string   `json:"tier"`  // hard or soft
	State       string   `json:"state"` // pass, fail, skipped, retry, not_configured
	Says        string   `json:"says"`
	Fails       string   `json:"fails"`
	Value       *float64 `json:"value"`
	Source      string   `json:"source,omitempty"`
	SourceURL   string   `json:"source_url,omitempty"`
	Reliability string   `json:"reliability,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// FindChecks is the safety check's verdict.
type FindChecks struct {
	Passed     *bool       `json:"passed"`
	At         *time.Time  `json:"at"`
	Version    string      `json:"version,omitempty"`
	Hard       int         `json:"hard"`
	HardPassed int         `json:"hard_passed"`
	Soft       int         `json:"soft"`
	SoftPassed int         `json:"soft_passed"`
	SoftShare  *float64    `json:"soft_share"`
	Rows       []FindCheck `json:"rows"`
	Reasons    []string    `json:"reasons"`
	Holders    *float64    `json:"holders"`
	Top10Pct   *float64    `json:"top10_pct"`
	// Who the two numbers above were read from, by name, so a page credits
	// the right source. Both come from Solana itself.
	HoldersSource string `json:"holders_source,omitempty"`
	Top10Source   string `json:"top10_pct_source,omitempty"`
	Summary       string `json:"summary"`
}

// FindScout is the Scout's read.
type FindScout struct {
	Rating     string     `json:"rating"` // low, medium, high, very high
	Priority   int        `json:"priority"`
	Score      int        `json:"score"`
	Confidence float64    `json:"confidence"`
	OneLine    string     `json:"one_line"`
	Why        []string   `json:"why"`
	RedFlags   []string   `json:"red_flags"`
	Questions  []string   `json:"questions"`
	Category   string     `json:"category,omitempty"`
	Model      string     `json:"model,omitempty"`
	CostUSD    *float64   `json:"cost_usd"`
	At         *time.Time `json:"at"`
	// Thesis is the Scout's thesis line; null until the Scout has read it.
	Thesis *string `json:"thesis"`
}

// FindSignoff is where the find stands on the sign-off list.
type FindSignoff struct {
	On          bool       `json:"on"`
	State       string     `json:"state"` // waiting, rejected, approved, none
	CandidateID string     `json:"candidate_id,omitempty"`
	DecidedAt   *time.Time `json:"decided_at"`
	DecidedBy   string     `json:"decided_by,omitempty"`
}

// FindResearch is a deep dive on its way, if any.
type FindResearch struct {
	JobID        string     `json:"job_id,omitempty"`
	JobStatus    string     `json:"job_status,omitempty"`
	BundleID     string     `json:"bundle_id,omitempty"`
	BundleStatus string     `json:"bundle_status,omitempty"`
	BundleAt     *time.Time `json:"bundle_at"`
	Running      bool       `json:"running"`
}

// checkNames names each safety check neutrally, for a row that may pass.
var checkNames = map[string]string{
	"blocklist":                "Blocklist",
	"mint_authority_revoked":   "Minting switched off",
	"freeze_authority_revoked": "Freezing switched off",
	"token2022_extensions":     "Token features",
	"top10_concentration":      "Top 10 wallets",
	"holder_count":             "Holders",
	"liquidity_usd":            "Liquidity",
	"volume_to_liquidity":      "Volume to liquidity",
	"pair_age":                 "Trading pair age",
	"lp_locked_or_burned":      "Pool liquidity locked or burned",
	"goplus_flags":             "Contract scanner",
	"website_and_social":       "Website and socials",
	"tvl_floor":                "TVL",
	"fees_exist":               "Fees earned",
	"dev_activity":             "Work on its code",
	"mcap_band":                "Market cap",
}

// checkOrder puts the checks in the order an operator reads them: who
// controls it, who holds it, how it trades, what it is.
var checkOrder = []string{"blocklist", "mint_authority_revoked", "freeze_authority_revoked", "token2022_extensions", "goplus_flags",
	"top10_concentration", "holder_count", "liquidity_usd", "lp_locked_or_burned", "volume_to_liquidity", "pair_age",
	"tvl_floor", "fees_exist", "mcap_band", "dev_activity", "website_and_social"}

func checkRank(name string) int {
	for i, n := range checkOrder {
		if n == name {
			return i
		}
	}
	return len(checkOrder)
}

type gateRow struct {
	Pass          bool    `json:"pass"`
	Skipped       bool    `json:"skipped"`
	Retry         bool    `json:"retry"`
	NotConfigured bool    `json:"not_configured"`
	Value         float64 `json:"value"`
	Claim         string  `json:"claim"`
	SourceURL     string  `json:"source_url"`
	Reliability   string  `json:"reliability"`
	Error         string  `json:"error"`
}

type gateDoc struct {
	Passed    *bool              `json:"passed"`
	Version   string             `json:"version"`
	Hard      map[string]gateRow `json:"hard"`
	Soft      map[string]gateRow `json:"soft"`
	SoftShare *float64           `json:"soft_share"`
	Reasons   []string           `json:"reasons"`
	RanAt     *time.Time         `json:"ran_at"`
}

// Checks turns a stored gate verdict into rows in plain words.
func Checks(raw []byte, gateAt *time.Time) *FindChecks {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var g gateDoc
	if json.Unmarshal(raw, &g) != nil {
		return nil
	}
	out := &FindChecks{Passed: g.Passed, At: gateAt, Version: g.Version, SoftShare: g.SoftShare, Rows: []FindCheck{}, Reasons: []string{}}
	if out.At == nil {
		out.At = g.RanAt
	}
	add := func(tier string, m map[string]gateRow) {
		for name, r := range m {
			c := FindCheck{Name: name, Label: checkNames[name], Tier: tier, Says: plainMoney(r.Claim), Fails: checkWords[name],
				SourceURL: r.SourceURL, Reliability: r.Reliability, Error: r.Error}
			if c.Label == "" {
				c.Label = upper(strings.ReplaceAll(name, "_", " "))
			}
			switch {
			case r.NotConfigured:
				c.State = "not_configured"
			case r.Retry:
				c.State = "retry"
			case r.Skipped:
				c.State = "skipped"
			case r.Pass:
				c.State = "pass"
			default:
				c.State = "fail"
			}
			if r.Value != 0 && !math.IsNaN(r.Value) {
				v := r.Value
				c.Value = &v
			}
			if u, err := url.Parse(r.SourceURL); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
				c.Source = creditOf(u)
			} else {
				c.SourceURL = ""
				if strings.HasPrefix(r.SourceURL, "settings://") {
					c.Source = "your settings"
				}
			}
			if c.Says == "" && c.Error != "" {
				c.Says = "could not be checked: " + c.Error
			}
			out.Rows = append(out.Rows, c)
			if tier == "hard" {
				out.Hard++
				if c.State == "pass" {
					out.HardPassed++
				}
			} else {
				out.Soft++
				if c.State == "pass" {
					out.SoftPassed++
				}
			}
			if name == "holder_count" && c.Value != nil {
				out.Holders = c.Value
				out.HoldersSource = "Solana"
			}
			if name == "top10_concentration" && c.Value != nil {
				v := *c.Value
				if v <= 1 {
					v *= 100
				}
				out.Top10Pct = &v
				out.Top10Source = "Solana"
			}
		}
	}
	add("hard", g.Hard)
	add("soft", g.Soft)
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.Tier != b.Tier {
			return a.Tier == "hard"
		}
		return checkRank(a.Name) < checkRank(b.Name) || (checkRank(a.Name) == checkRank(b.Name) && a.Name < b.Name)
	})
	for _, r := range g.Reasons {
		out.Reasons = append(out.Reasons, CheckWords(r))
	}
	switch {
	case g.Passed == nil:
		out.Summary = "Not judged yet."
	case *g.Passed:
		out.Summary = "Passed: " + plural(out.HardPassed, "hard check") + " of " + itoa(out.Hard)
		if out.Soft > 0 {
			out.Summary += ", " + itoa(out.SoftPassed) + " of " + itoa(out.Soft) + " softer ones"
		}
		out.Summary += "."
	default:
		out.Summary = "Dropped at the safety check."
		if len(out.Reasons) > 0 && out.Reasons[0] != "" {
			out.Summary = "Dropped: " + strings.ToLower(out.Reasons[0][:1]) + out.Reasons[0][1:] + "."
		}
	}
	return out
}

// RatingWord names the Scout's priority.
func RatingWord(p int) string {
	switch {
	case p >= 3:
		return "very high"
	case p == 2:
		return "high"
	case p == 1:
		return "medium"
	}
	return "low"
}

type scoutDoc struct {
	OneLine    string   `json:"one_line"`
	Why        []string `json:"why"`
	RedFlags   []string `json:"red_flags"`
	Questions  []string `json:"research_questions"`
	Confidence float64  `json:"confidence"`
	Category   string   `json:"category"`
	Model      string   `json:"model"`
	CostUSD    *float64 `json:"cost_usd"`
	Priority   *int     `json:"priority"`
	Thesis     *string  `json:"thesis"`
	ThesisLine *string  `json:"thesis_line"`
}

// Scout reads a stored Scout verdict; nil when there is none.
func Scout(raw []byte, priority *int, at *time.Time) *FindScout {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return nil
	}
	var d scoutDoc
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	p := 0
	switch {
	case priority != nil:
		p = *priority
	case d.Priority != nil:
		p = *d.Priority
	}
	out := &FindScout{Rating: RatingWord(p), Priority: p, Confidence: d.Confidence, OneLine: d.OneLine, Why: nonNil(d.Why),
		RedFlags: nonNil(d.RedFlags), Questions: nonNil(d.Questions), Category: d.Category, Model: d.Model, CostUSD: d.CostUSD, At: at}
	out.Score = int(math.Min(100, math.Round(float64(p)*25+d.Confidence*25)))
	for _, t := range []*string{d.Thesis, d.ThesisLine} {
		if t != nil && strings.TrimSpace(*t) != "" {
			v := strings.TrimSpace(*t)
			out.Thesis = &v
			break
		}
	}
	return out
}

func nonNil(xs []string) []string {
	out := []string{}
	for _, x := range xs {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Labels reads a labels value of any shape the feeds may store: a
// text array, a jsonb array of strings, or of objects with a label or name.
func Labels(raw []byte) []string {
	out := []string{}
	if len(raw) == 0 {
		return out
	}
	var xs []any
	if json.Unmarshal(raw, &xs) != nil {
		return out
	}
	seen := map[string]bool{}
	for _, x := range xs {
		var s string
		switch v := x.(type) {
		case string:
			s = v
		case map[string]any:
			for _, k := range []string{"label", "name", "key"} {
				if t, ok := v[k].(string); ok && t != "" {
					s = t
					break
				}
			}
		}
		s = strings.TrimSpace(s)
		if s != "" && !seen[strings.ToLower(s)] {
			seen[strings.ToLower(s)] = true
			out = append(out, s)
		}
	}
	return out
}

func (s *Server) subjectFinding(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	var subjectID, symbol string
	err := s.pool.QueryRow(ctx, `select id::text, coalesce(symbol, '') from subjects where id::text = $1`, id).Scan(&subjectID, &symbol)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeDBErr(w, err)
		return
	}
	out, err := s.finding(ctx, subjectID, symbol)
	if err != nil {
		log.Printf("finding: %v", err)
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) finding(ctx context.Context, subjectID, symbol string) (Finding, error) {
	out := Finding{SubjectID: subjectID, Symbol: strings.ToUpper(symbol), Signoff: FindSignoff{State: "none"}}
	out.Signoff.On = signoff.On(ctx, s.pool)
	// The find: the one the Scout read, else the newest. to_jsonb reads the
	// labels and reason columns without naming them, so this works whether
	// or not migration 0035 has added them.
	var (
		c                    FindCandidate
		feeds                []string
		signals, gate, scout []byte
		labels               []byte
		reason               *string
		sym                  string
		priority             *int
		gateAt, scoutedAt    *time.Time
		decidedAt            *time.Time
		decidedBy            string
	)
	err := s.pool.QueryRow(ctx, `select c.id::text, c.status, coalesce(c.feed, ''), coalesce(c.feeds, '{}'), c.first_seen, c.last_seen, c.seen_count,
		coalesce(c.url, ''), coalesce(c.drop_reason, ''), coalesce(c.signals, '{}'::jsonb), c.gate_result, c.gate_at, c.scout, c.priority, c.scouted_at,
		coalesce(c.symbol, ''), to_jsonb(c)->'labels', nullif(btrim(to_jsonb(c)->>'reason'), ''), c.signoff_decided_at, coalesce(c.signoff_by, '')
		from candidates c where c.subject_id = $1
		order by (c.scout is not null) desc, c.last_seen desc limit 1`, subjectID).
		Scan(&c.ID, &c.Status, &c.Feed, &feeds, &c.FirstSeen, &c.LastSeen, &c.SeenCount, &c.URL, &c.DropReason, &signals, &gate, &gateAt,
			&scout, &priority, &scoutedAt, &sym, &labels, &reason, &decidedAt, &decidedBy)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return out, err
	default:
		if out.Symbol == "" {
			out.Symbol = strings.ToUpper(sym)
		}
		c.Feeds = feeds
		if len(c.Feeds) == 0 && c.Feed != "" {
			c.Feeds = []string{c.Feed}
		}
		words := make([]string, 0, len(c.Feeds))
		for _, f := range c.Feeds {
			words = append(words, identity.FeedLabel(f))
		}
		c.FeedWords = andWords(words)
		c.Why = "Listed by " + c.FeedWords
		if c.SeenCount > 1 {
			c.Why += ", seen " + itoa(c.SeenCount) + " times"
		}
		c.Signals = map[string]float64{}
		_ = json.Unmarshal(signals, &c.Signals)
		c.Reason, c.Labels = reason, researchlabels.Normalise(Labels(labels))
		p := -1
		if priority != nil {
			p = *priority
		}
		c.Next = nextFor(c.Status, p)
		out.Candidate = &c
		out.Checks = Checks(gate, gateAt)
		out.Scout = Scout(scout, priority, scoutedAt)
		out.Signoff.CandidateID = c.ID
		switch c.Status {
		case signoff.Waiting:
			out.Signoff.State = "waiting"
		case signoff.Rejected:
			out.Signoff.State, out.Signoff.DecidedAt, out.Signoff.DecidedBy = "rejected", decidedAt, decidedBy
		default:
			if decidedAt != nil {
				out.Signoff.State, out.Signoff.DecidedAt, out.Signoff.DecidedBy = "approved", decidedAt, decidedBy
			}
		}
	}
	var jobID, jobStatus string
	err = s.pool.QueryRow(ctx, `select id::text, status from jobs where subject_id = $1 and kind in ('research', 'research_single')
		and status in ('queued', 'running') order by created_at desc limit 1`, subjectID).Scan(&jobID, &jobStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out.Research.JobID, out.Research.JobStatus = jobID, jobStatus
	err = s.pool.QueryRow(ctx, `select id::text, status, started_at from run_bundles where subject_id = $1 order by started_at desc limit 1`, subjectID).
		Scan(&out.Research.BundleID, &out.Research.BundleStatus, &out.Research.BundleAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	b := out.Research.BundleStatus
	out.Research.Running = jobID != "" || b == "running" || b == "queued" || b == "waiting"
	out.Estimate = signoff.Quote(ctx, s.pool)
	return out, nil
}

// creditOf names who a check's number was read from, the way a page credits
// it: the service's own name, never the address of the door it was read at.
func creditOf(u *url.URL) string {
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	switch {
	case strings.Contains(h, "coingecko.com") && strings.Contains(u.Path, "/onchain"), strings.Contains(h, "geckoterminal.com"):
		return "GeckoTerminal"
	case strings.Contains(h, "coingecko.com"):
		return "CoinGecko"
	case strings.Contains(h, "llama.fi"), strings.Contains(h, "defillama.com"):
		return "DefiLlama"
	case strings.Contains(h, "helius"), strings.Contains(h, "solana.com"), strings.Contains(h, "rpc"):
		return "Solana"
	}
	return h
}
