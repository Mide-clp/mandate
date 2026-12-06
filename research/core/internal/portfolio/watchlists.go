package portfolio

import (
	"log"

	"github.com/mide-clp/mandate/research/core/internal/labels"

	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/identity"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/queue"
)

// resolveStocks turns the background identity lookup on a stock add on;
// tests turn it off so nothing reaches sec.gov.
var resolveStocks = true

// Watchlist is one list.
type Watchlist struct {
	ID        string    `json:"id"`
	Owner     string    `json:"owner"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	Items     int       `json:"items"`
	LegacyID  *int      `json:"legacy_id,omitempty"`
	// ResearchOnAdd is the switch "Research coins I add to this list".
	ResearchOnAdd bool `json:"research_on_add"`
	// Purpose is "portfolio_ideas" on Mandate's second list, the
	// daily portfolio review's similar assets (review.go); empty otherwise.
	Purpose string `json:"purpose,omitempty"`
}

// WatchItem is one row of a list joined to its subject.
type WatchItem struct {
	ID           string     `json:"id"`
	WatchlistID  string     `json:"watchlist_id"`
	SubjectID    string     `json:"subject_id"`
	Kind         string     `json:"kind"`
	AssetType    string     `json:"asset_type"`
	Chain        string     `json:"chain"`
	Identifier   string     `json:"identifier"`
	Symbol       string     `json:"symbol"`
	Name         string     `json:"name"`
	Status       string     `json:"subject_status"`
	EntryPrice   *float64   `json:"entry_price"`
	EntryPriceAt *time.Time `json:"entry_price_at"`
	AddedAt      time.Time  `json:"added_at"`
	AddedBy      string     `json:"added_by"`
	Note         string     `json:"note"`
	PromotedAt   *time.Time `json:"promoted_at"`
	// RejectedAt is set while the subject is dropped: the row stays on the
	// list, marked, with its entry price, and the mark goes when the subject
	// comes back (an Undo inside the window never sets it). RejectedBy is
	// "you" when the operator rejected it, else the part of Mandate that
	// dropped it (a dead token, a settings rule, the trader).
	RejectedAt *time.Time `json:"rejected_at"`
	RejectedBy string     `json:"rejected_by,omitempty"`
	// Research is the coin's newest deep dive, an open one first, and its
	// newest report; ResearchNote is why the list's switch did not queue one.
	Research     *ItemResearch `json:"research"`
	ResearchNote string        `json:"research_note,omitempty"`
	// Labels are the asset's labels in chip order (Meme, Protocol, ...);
	// Sources are the feeds that found it (empty when you added it
	// yourself); Themes are the names of the proposed, adopted or weakening
	// themes it belongs to. The watchlist groups by all three.
	Labels  []string `json:"labels"`
	Sources []string `json:"sources"`
	Themes  []string `json:"themes"`
	// A stock's identity (migration 0036): its exchange, FMP sector and
	// industry, and SEC's SIC words; the page groups by sector.
	Exchange       string `json:"exchange,omitempty"`
	Sector         string `json:"sector,omitempty"`
	Industry       string `json:"industry,omitempty"`
	SICDescription string `json:"sic_description,omitempty"`
	// Idea is the daily review's idea on a Portfolio ideas row: which
	// position it is similar to, why, and the AI's line (review_api.go).
	Idea *ItemIdea `json:"idea,omitempty"`
	// Created is true when AddItem made the row (false when it was there).
	Created bool `json:"-"`

	// Place is where a crypto asset lives (chains.go); nil for a stock.
	Place *identity.Place `json:"place,omitempty"`
}

// ItemResearch is a card's research state.
type ItemResearch struct {
	JobID      string     `json:"job_id,omitempty"`
	Stage      string     `json:"stage"` // none, queued, waiting, researching, testing, writing, done, failed
	QueuedAt   *time.Time `json:"queued_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
	ReportID   string     `json:"report_id,omitempty"`
	ReportAt   *time.Time `json:"report_at,omitempty"`
	Score      *float64   `json:"score"`
	ValueWord  string     `json:"value_word,omitempty"`
	// Place is the deep dive's place in the line while it is queued: "4th in
	// line, about 30 minutes" (queue.SpotOf), so a card that says queued
	// also says how long.
	Place string `json:"place,omitempty"`
}

// WithPlaces fills each queued deep dive's place in the line, reading the
// queue once and only when a card has one queued.
func WithPlaces(ctx context.Context, pool *pgxpool.Pool, items []WatchItem) []WatchItem {
	queued := false
	for _, it := range items {
		if it.Research != nil && it.Research.JobID != "" && (it.Research.Stage == "queued" || it.Research.Stage == "waiting") {
			queued = true
			break
		}
	}
	if !queued {
		return items
	}
	b, err := queue.ReadBoard(ctx, pool, time.Now().UTC(), 1, nil)
	if err != nil {
		return items
	}
	for i := range items {
		r := items[i].Research
		if r == nil || r.JobID == "" || (r.Stage != "queued" && r.Stage != "waiting") {
			continue
		}
		if sp := queue.SpotOf(b, r.JobID); sp != nil {
			r.Place = sp.Words
			// a reason that no longer holds is not waiting: the job is due
			if sp.State == "next" {
				r.Stage = "queued"
			}
		}
	}
	return items
}

// researchStage names a job's stage from its status, its error (a requeued
// job says "waiting: ...") and the role of its running session.
func researchStage(status, errText, role string) string {
	switch status {
	case "queued":
		if strings.HasPrefix(errText, "waiting") {
			return "waiting"
		}
		return "queued"
	case "running":
		switch role {
		case "synthesis":
			return "writing"
		case "contrarian":
			return "testing"
		}
		return "researching"
	case "done":
		return "done"
	case "failed", "cancelled", "parked":
		return "failed"
	}
	return "none"
}

var (
	// ErrForbidden is a write the owner rules refuse: Mandate writing a
	// user list, or anyone deleting Mandate list.
	ErrForbidden = errors.New("forbidden by the watchlist owner rules")
	// ErrNotFound is a missing list, item or subject.
	ErrNotFound = errors.New("not found")
)

// CanWrite is the ownership rule: Mandate may only touch its own list;
// the operator may touch any list.
func CanWrite(owner, actor string) bool {
	if actor == "mandate" {
		return owner == "mandate"
	}
	return true
}

// ListWatchlists returns every list with its item count, Mandate list first.
func ListWatchlists(ctx context.Context, pool *pgxpool.Pool) ([]Watchlist, error) {
	rows, err := pool.Query(ctx, `select w.id::text, w.owner, w.name, w.created_at, w.legacy_id,
		(select count(*) from watchlist_items i where i.watchlist_id = w.id), w.research_on_add, coalesce(w.purpose, '')
		from watchlists w order by (w.owner = 'mandate' and w.purpose is null) desc, (w.owner = 'mandate') desc, w.created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Watchlist{}
	for rows.Next() {
		var w Watchlist
		if err := rows.Scan(&w.ID, &w.Owner, &w.Name, &w.CreatedAt, &w.LegacyID, &w.Items, &w.ResearchOnAdd, &w.Purpose); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// CreateWatchlist makes a user list.
func CreateWatchlist(ctx context.Context, pool *pgxpool.Pool, name string) (*Watchlist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	w := Watchlist{Owner: "user", Name: name}
	err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', $1) returning id::text, created_at`, name).Scan(&w.ID, &w.CreatedAt)
	return &w, err
}

func listOwner(ctx context.Context, q pgx.Tx, id string) (string, error) {
	var owner string
	err := q.QueryRow(ctx, `select owner from watchlists where id = $1`, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return owner, err
}

// DeleteWatchlist removes a user list and its items. Mandate list is
// undeletable.
func DeleteWatchlist(ctx context.Context, pool *pgxpool.Pool, id string) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		owner, err := listOwner(ctx, tx, id)
		if err != nil {
			return err
		}
		if owner == "mandate" {
			return fmt.Errorf("%w: Mandate list cannot be deleted", ErrForbidden)
		}
		_, err = tx.Exec(ctx, `delete from watchlists where id = $1`, id)
		return err
	})
}

// openJobMatch is a research job about subject s: by its subject_id, or by
// the identity the worker upserts on when the job was queued without one.
const openJobMatch = `j.kind in ('research', 'research_single') and (j.subject_id = s.id
	or (j.subject_id is null and j.subject->>'identifier' = s.identifier and coalesce(j.subject->>'chain', '') = coalesce(s.chain, '')))`

const selectItems = `select i.id::text, i.watchlist_id::text, i.subject_id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''),
	coalesce(s.symbol, ''), coalesce(s.name, ''), s.status, i.entry_price::float8, i.entry_price_at, i.added_at, i.added_by,
	coalesce(i.note, ''), i.promoted_at,
	case when s.status = 'dropped' then coalesce(d.ts, s.updated_at) end, coalesce(d.actor, ''),
	coalesce(i.research_note, ''),
	coalesce(j.id, ''), coalesce(j.status, ''), coalesce(j.err, ''), coalesce(j.role, ''), j.created_at, j.finished_at,
	coalesce(rp.id, ''), rp.created_at, rp.score_total, coalesce(rp.value_word, ''),
	coalesce(s.labels, '{}'),
	coalesce((select c.feeds from candidates c where c.subject_id = s.id order by c.last_seen desc limit 1), '{}'),
	coalesce(s.meta->>'exchange', ''), coalesce(s.meta->>'sector', ''), coalesce(s.meta->>'industry', ''), coalesce(s.meta->>'sic_description', ''),
	coalesce((select array_agg(distinct t.name order by t.name) from theme_members m join themes t on t.id = m.theme_id
		where m.removed_at is null and m.role <> 'excluded' and t.status in ('proposed', 'active', 'weakening')
		  and (m.subject_id = s.id or (s.kind = 'coin' and m.coingecko_id = s.identifier) or m.coingecko_id = s.meta->>'coingecko_id'
		       or (s.kind = 'stock' and m.coingecko_id = 'us:' || upper(replace(s.identifier, '.', '-'))))), '{}')
	from watchlist_items i join subjects s on s.id = i.subject_id
	left join lateral (select e.ts, e.actor from subject_events e where e.subject_id = s.id and e.to_status = 'dropped'
		order by e.ts desc limit 1) d on s.status = 'dropped'
	left join lateral (select j.id::text, j.status, coalesce(left(j.error, 300), '') as err, j.created_at, j.finished_at,
		(select r.role from runs r where r.job_id = j.id and r.status = 'running' order by r.started_at desc limit 1) as role
		from jobs j where ` + openJobMatch + `
		order by (j.status in ('queued', 'running')) desc, j.created_at desc limit 1) j on true
	left join lateral (select p.id::text, p.created_at, p.score_total::float8 as score_total, p.value_word from reports p
		where p.subject_id = s.id order by p.created_at desc limit 1) rp on true`

func scanItem(rows pgx.Rows) (WatchItem, error) {
	var it WatchItem
	var r ItemResearch
	var jobStatus, jobErr, role string
	if err := rows.Scan(&it.ID, &it.WatchlistID, &it.SubjectID, &it.Kind, &it.Chain, &it.Identifier, &it.Symbol, &it.Name,
		&it.Status, &it.EntryPrice, &it.EntryPriceAt, &it.AddedAt, &it.AddedBy, &it.Note, &it.PromotedAt,
		&it.RejectedAt, &it.RejectedBy, &it.ResearchNote,
		&r.JobID, &jobStatus, &jobErr, &role, &r.QueuedAt, &r.FinishedAt,
		&r.ReportID, &r.ReportAt, &r.Score, &r.ValueWord, &it.Labels, &it.Sources,
		&it.Exchange, &it.Sector, &it.Industry, &it.SICDescription, &it.Themes); err != nil {
		return it, err
	}
	it.Labels = labels.Normalise(it.Labels)
	if it.Themes == nil {
		it.Themes = []string{}
	}
	if it.Sources == nil {
		it.Sources = []string{}
	}
	it.AssetType = LegacyAssetType(it.Kind)
	if it.RejectedAt != nil {
		if it.RejectedBy == "console" || it.RejectedBy == "" {
			it.RejectedBy = "you"
		}
	} else {
		it.RejectedBy = ""
	}
	r.Stage = researchStage(jobStatus, jobErr, role)
	if r.Stage == "failed" {
		r.Error = jobErr
	}
	if r.JobID == "" && r.ReportID != "" {
		r.Stage = "done"
	}
	it.Research = &r
	return it, nil
}

// Items lists a watchlist's rows, newest first.
func Items(ctx context.Context, pool *pgxpool.Pool, watchlistID string) ([]WatchItem, error) {
	rows, err := pool.Query(ctx, selectItems+` where i.watchlist_id = $1 order by i.added_at desc`, watchlistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WatchItem{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LegacyAssetType maps a subject kind back to the watchlist's asset_type
// (crypto for a contract address token, coin for a CoinGecko id, stock).
func LegacyAssetType(kind string) string {
	switch kind {
	case "coin", "stock", "fx", "cash":
		return kind
	}
	return "crypto"
}

// SubjectSpec is how a new asset arrives from the console: the legacy
// asset_type plus the identifier the operator typed.
type SubjectSpec struct {
	AssetType   string // crypto (contract address), coin (symbol or CoinGecko id), stock, fx, cash
	Identifier  string
	Chain       string
	Symbol      string
	CoinGeckoID string
	// Name and ListedID are what the sender already knows about a coin
	// added by its address: its name and its CoinGecko id.
	Name     string
	ListedID string
}

var (
	base58 = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
	evm    = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
)

// DetectChain is the migration's chain rule: base58 of 32 to 44 characters
// is a Solana mint, 0x plus 40 hex is an EVM contract, anything else unknown.
func DetectChain(address string) string {
	switch {
	case base58.MatchString(address):
		return "solana"
	case evm.MatchString(address):
		return "evm"
	}
	return ""
}

// NormaliseSpec turns a spec into the subject identity (kind, chain,
// identifier). Coins need resolving first; this is the pure part.
func NormaliseSpec(sp SubjectSpec) (kind, chain, identifier string, err error) {
	id := strings.TrimSpace(sp.Identifier)
	if id == "" {
		return "", "", "", errors.New("a ticker or contract address is required")
	}
	switch strings.ToLower(strings.TrimSpace(sp.AssetType)) {
	case "", "crypto", "token":
		if sp.CoinGeckoID != "" {
			return "coin", "", strings.TrimSpace(sp.CoinGeckoID), nil
		}
		ch := sp.Chain
		if ch == "" {
			ch = DetectChain(id)
		}
		if ch == "" {
			// A symbol, not an address: it is a coin and needs resolving.
			return "coin", "", "", nil
		}
		return "token", ch, id, nil
	case "coin":
		if sp.CoinGeckoID != "" {
			return "coin", "", sp.CoinGeckoID, nil
		}
		return "coin", "", "", nil
	case "stock":
		return "stock", "", strings.ToUpper(id), nil
	case "fx":
		return "fx", "", strings.ToUpper(id), nil
	case "cash":
		return "cash", "", strings.ToUpper(id), nil
	}
	return "", "", "", fmt.Errorf("asset_type must be crypto, coin, stock, fx or cash, not %q", sp.AssetType)
}

// EnsureSubject finds or creates the subject a spec names, resolving a coin
// symbol through CoinGecko search when no id was given. A new subject starts
// in status watchlist; an existing early stage subject is lifted to it.
func EnsureSubject(ctx context.Context, pool *pgxpool.Pool, src *prices.Sources, sp SubjectSpec, status string) (*SubjectInfo, error) {
	kind, chain, ident, err := NormaliseSpec(sp)
	if err != nil {
		return nil, err
	}
	symbol := strings.ToUpper(strings.TrimSpace(sp.Symbol))
	name, listed := strings.TrimSpace(sp.Name), ""
	if kind == "token" {
		listed = strings.TrimSpace(sp.ListedID)
	}
	if kind == "coin" && ident == "" {
		id, sym, ok := src.ResolveCoin(ctx, sp.Identifier)
		if !ok {
			return nil, fmt.Errorf("%w: no coin matches %q; check the symbol or add it by contract address", ErrNotFound, sp.Identifier)
		}
		ident, symbol = id, sym
	}
	if symbol == "" && (kind == "stock" || kind == "fx" || kind == "cash") {
		symbol = ident
	}
	var id string
	if kind == "stock" {
		// A stock is its ticker whatever its exchange: the resolver fills the
		// exchange (chain) later, and the add bar only knows the ticker.
		err = pool.QueryRow(ctx, `select id::text from subjects where kind = 'stock' and upper(identifier) = upper($1)
			order by (coalesce(meta->>'cik', '') <> '') desc, created_at limit 1`, ident).Scan(&id)
	} else {
		err = pool.QueryRow(ctx, `select id::text from subjects where kind = $1 and coalesce(chain, '') = $2 and identifier = $3
			order by created_at limit 1`, kind, chain, ident).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		var chainArg, symArg any
		if chain != "" {
			chainArg = chain
		}
		if symbol != "" {
			symArg = symbol
		}
		err = pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, symbol, status, meta)
			values ($1, $2, $3, coalesce(nullif($6, ''), $4), $4, $5,
				case when $7 <> '' then jsonb_build_object('coingecko_id', $7::text) else '{}'::jsonb end)
			returning id::text`, kind, chainArg, ident, symArg, status, name, listed).Scan(&id)
	} else if err == nil {
		_, err = pool.Exec(ctx, `update subjects set symbol = coalesce(symbol, nullif($2, '')),
			name = coalesce(name, nullif($4, ''), nullif($2, '')),
			meta = case when $5 <> '' and coalesce(meta->>'coingecko_id', '') = ''
				then coalesce(meta, '{}'::jsonb) || jsonb_build_object('coingecko_id', $5::text) else meta end,
			status = case when status in ('candidate', 'scouted', 'researched') and $3 = 'watchlist' then 'watchlist' else status end,
			updated_at = now() where id = $1`, id, symbol, status, name, listed)
	}
	if err != nil {
		return nil, err
	}
	infos, err := SubjectInfos(ctx, pool, []string{id})
	if err != nil {
		return nil, err
	}
	s := infos[id]
	return &s, nil
}

// Target turns a subject into what the price sources need.
func (s SubjectInfo) Target() prices.Target {
	return prices.Target{SubjectID: s.ID, Kind: s.Kind, Chain: s.Chain, Identifier: s.Identifier, Symbol: s.Symbol}
}

// AddItemInput is one add to a list.
type AddItemInput struct {
	WatchlistID string
	Spec        SubjectSpec
	SubjectID   string // an existing subject instead of a spec
	Actor       string // user or Mandate
	Note        string
}

// AddItem puts a subject on a list with its entry price taken live now. The
// Mandate can only add to its own list; an unknown or unpriceable asset is
// refused rather than parked as a dead row.
func AddItem(ctx context.Context, pool *pgxpool.Pool, ref *prices.Refresher, in AddItemInput) (*WatchItem, error) {
	if in.Actor == "" {
		in.Actor = "user"
	}
	var owner string
	if err := pool.QueryRow(ctx, `select owner from watchlists where id = $1`, in.WatchlistID).Scan(&owner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if !CanWrite(owner, in.Actor) {
		return nil, fmt.Errorf("%w: Mandate may not write to a user list", ErrForbidden)
	}
	var subj *SubjectInfo
	if in.SubjectID != "" {
		infos, err := SubjectInfos(ctx, pool, []string{in.SubjectID})
		if err != nil {
			return nil, err
		}
		s, ok := infos[in.SubjectID]
		if !ok {
			return nil, ErrNotFound
		}
		subj = &s
	} else {
		s, err := EnsureSubject(ctx, pool, ref.Sources(), in.Spec, "watchlist")
		if err != nil {
			return nil, err
		}
		subj = s
	}
	if subj.Kind == "stock" {
		// a stock's CIK, exchange and sector come from SEC EDGAR and FMP, in
		// the background so the add never waits on them
		var cik string
		_ = pool.QueryRow(ctx, `select coalesce(meta->>'cik', '') from subjects where id = $1`, subj.ID).Scan(&cik)
		if cik == "" && resolveStocks {
			equity.ResolveLater(pool, subj.ID)
		}
	}
	if err := labels.FillSubject(ctx, pool, subj.ID); err != nil {
		log.Printf("watchlist: labels for %s: %v", subj.ID, err)
	}
	marks, _ := prices.Quote(ctx, ref.Sources(), []prices.Target{subj.Target()}, time.Now().UTC())
	var entry *float64
	now := time.Now().UTC()
	if len(marks) > 0 {
		p := marks[0].Price
		entry = &p
		_ = prices.Store(ctx, pool, marks, now)
	} else if subj.Kind == "stock" || subj.Kind == "coin" {
		return nil, fmt.Errorf("%w: no market data for %s; check the ticker", ErrNotFound, subj.Ticker())
	}
	var note any
	if strings.TrimSpace(in.Note) != "" {
		note = strings.TrimSpace(in.Note)
	}
	var itemID string
	var created bool
	err := pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price, entry_price_at, added_by, note)
		values ($1, $2, $3, case when $3::numeric is null then null else $4::timestamptz end, $5, $6)
		on conflict (watchlist_id, subject_id) do update set note = coalesce(excluded.note, watchlist_items.note)
		returning id::text, (xmax = 0)`, in.WatchlistID, subj.ID, entry, now, in.Actor, note).Scan(&itemID, &created)
	if err != nil {
		return nil, err
	}
	it, err := itemByID(ctx, pool, itemID)
	if err != nil {
		return nil, err
	}
	it.Created = created
	return it, nil
}

// itemByID reads one row the way Items does.
func itemByID(ctx context.Context, pool *pgxpool.Pool, itemID string) (*WatchItem, error) {
	rows, err := pool.Query(ctx, selectItems+` where i.id = $1`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, ErrNotFound
	}
	it, err := scanItem(rows)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// ItemPrices quotes every item of a list live, keyed by item id, the legacy
// /{id}/prices; assetType narrows to one legacy asset_type.
func ItemPrices(ctx context.Context, pool *pgxpool.Pool, ref *prices.Refresher, watchlistID, assetType string) (map[string]map[string]any, error) {
	items, err := Items(ctx, pool, watchlistID)
	if err != nil {
		return nil, err
	}
	want := strings.ToLower(strings.TrimSpace(assetType))
	var kept []WatchItem
	for _, it := range items {
		if want != "" && it.AssetType != want {
			continue
		}
		kept = append(kept, it)
	}
	return quoteItems(ctx, pool, ref.Sources(), kept, time.Now().UTC()), nil
}
