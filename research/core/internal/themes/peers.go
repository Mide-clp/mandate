package themes

// Peers: the coins that belong to a theme (13 Oct 2026). The operator named
// a Perpetual futures theme with Hyperliquid and it never found Aster, dYdX,
// GMX or Jupiter: an operator theme had no CoinGecko categories, and the
// categories Mandate stored were only the 13 the labels use. Here a
// crypto theme maps itself to CoinGecko categories (its seed coins' own
// categories, its name against the category list, the draft's merge advice,
// the detector's category and the operator's own choices), reads those
// categories' members on demand (cached a day, counted under the themes
// ceiling), ranks the union with the detector's rules, and lists the
// tracked coins that move with its seeds against BTC as candidates. No AI.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

const (
	// MaxMappedCategories is the most categories the mapping chooses for a
	// theme; the operator may add up to MaxThemeCategories in all.
	MaxMappedCategories = 3
	MaxThemeCategories  = 6
	// MaxSeedLookups bounds the seed coins whose categories are read.
	MaxSeedLookups = 3
	// CategoryCacheFor is how long a category's members are reused.
	CategoryCacheFor = 20 * time.Hour
	// CoinCategoriesCacheFor is how long a coin's own categories are reused.
	CoinCategoriesCacheFor = 7 * 24 * time.Hour
	// FindBackfills bounds the 365 day backfills one "Find related coins"
	// or start-up pass makes; the nightly scan backfills the rest.
	FindBackfills = 10
	// SimilarLow and SimilarHigh are the "same range" band: a coin whose
	// market cap is within 0.2x to 5x of a seed's.
	SimilarLow, SimilarHigh = 0.2, 5.0
	// MovesWith: a tracked coin whose BTC relative daily returns follow a
	// seed's (30 day correlation at least 0.5, and at least 0.4 over 90
	// days when it has them) is a candidate, at most MaxMovesWith a theme.
	MovesWithCorr30 = 0.5
	MovesWithCorr90 = 0.4
	MaxMovesWith    = 8
)

// broad categories hold too much of the market to say what a coin is about;
// a seed's membership in one is not a reason to map a theme to it (a name
// match or the operator still can).
var broad = map[string]bool{"decentralized-finance-defi": true, "governance": true, "infrastructure": true, "dao": true,
	"defi": true, "analytics": true, "yield-farming": true}

// HowWord is how a category was matched, in words.
func HowWord(how string) string {
	switch how {
	case "seed":
		return "a seed coin's own category"
	case "name":
		return "matches the theme's name"
	case "draft":
		return "the draft's advice"
	case "detector":
		return "the category the detector found it in"
	case "operator":
		return "added by you"
	}
	return how
}

// ThemeCategory is one row of theme_categories.
type ThemeCategory struct {
	ID      string         `json:"category_id"`
	Name    string         `json:"name"`
	How     string         `json:"how"`
	SetBy   string         `json:"set_by"`
	Detail  map[string]any `json:"detail"`
	Removed bool           `json:"removed"`
}

// Categories reads a theme's categories (removed ones too when all).
func Categories(ctx context.Context, q DB, themeID string, all bool) ([]ThemeCategory, error) {
	where := ` and c.removed_at is null`
	if all {
		where = ``
	}
	rows, err := q.Query(ctx, `select c.category_id, coalesce(nullif(c.name, ''), (select s.name from category_snapshots s where s.category_id = c.category_id order by s.day desc limit 1), c.category_id),
		c.how, c.set_by, c.detail, c.removed_at is not null from theme_categories c where c.theme_id = $1`+where+`
		order by c.removed_at nulls first, case c.how when 'operator' then 0 when 'detector' then 1 when 'name' then 2 when 'seed' then 3 else 4 end, c.added_at, c.category_id`, themeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ThemeCategory{}
	for rows.Next() {
		var c ThemeCategory
		var detail []byte
		if err := rows.Scan(&c.ID, &c.Name, &c.How, &c.SetBy, &detail, &c.Removed); err != nil {
			return nil, err
		}
		c.Detail = map[string]any{}
		_ = json.Unmarshal(detail, &c.Detail)
		out = append(out, c)
	}
	return out, rows.Err()
}

// syncCategoryIDs writes the theme's live categories into themes.category_ids,
// which the scan, the draft and the page read.
func syncCategoryIDs(ctx context.Context, q DB, themeID string) error {
	_, err := q.Exec(ctx, `update themes set category_ids = coalesce((select array_agg(category_id order by added_at, category_id) from theme_categories
		where theme_id = $1 and removed_at is null), '{}') where id = $1`, themeID)
	return err
}

// cacheGet reads a cached CoinGecko answer younger than maxAge into out.
func cacheGet(ctx context.Context, q DB, kind, key string, maxAge time.Duration, now time.Time, out any) bool {
	var body []byte
	if err := q.QueryRow(ctx, `select body from coingecko_reads where kind = $1 and key = $2 and read_at > $3`, kind, key, now.Add(-maxAge)).Scan(&body); err != nil {
		return false
	}
	return json.Unmarshal(body, out) == nil
}

func cachePut(ctx context.Context, q DB, kind, key string, now time.Time, v any) {
	b, _ := json.Marshal(v)
	_, _ = q.Exec(ctx, `insert into coingecko_reads (kind, key, read_at, body) values ($1, $2, $3, $4)
		on conflict (kind, key) do update set read_at = excluded.read_at, body = excluded.body`, kind, key, now, b)
}

// cachedMarket is a category member as cached (the markets row the scan reads).
type cachedMarket struct {
	ID        string   `json:"id"`
	Symbol    string   `json:"symbol"`
	Name      string   `json:"name"`
	Price     float64  `json:"price"`
	MarketCap float64  `json:"market_cap"`
	Volume    float64  `json:"volume"`
	Change7   *float64 `json:"change_7d,omitempty"`
	Change30  *float64 `json:"change_30d,omitempty"`
}

// readCategory is a category's members by market cap: from today's cache,
// or one CoinGecko call (counted by call) whose answer is stored as today's
// bars, as coin_categories tags and in the cache.
func (s *Scanner) readCategory(ctx context.Context, cid string, call func() bool) ([]clients.CGMarketChange, bool, error) {
	now := s.now()
	var cached []cachedMarket
	if cacheGet(ctx, s.Pool, "category_members", cid, CategoryCacheFor, now, &cached) {
		out := make([]clients.CGMarketChange, 0, len(cached))
		for _, m := range cached {
			out = append(out, clients.CGMarketChange{CGMarket: clients.CGMarket{ID: m.ID, Symbol: m.Symbol, Name: m.Name, Price: m.Price, MarketCap: m.MarketCap,
				TotalVolume: m.Volume}, Change7d: m.Change7, Change30d: m.Change30})
		}
		return out, true, nil
	}
	if !call() {
		return nil, false, errQuota
	}
	ms, _, err := s.C.CoinGecko.MarketsInCategory(clients.NoSnapshot(clients.Fresh(ctx)), cid)
	if err != nil {
		return nil, false, err
	}
	body := make([]cachedMarket, 0, len(ms))
	ids := make([]string, 0, len(ms))
	ranks := make([]int32, 0, len(ms))
	for i, m := range ms {
		if m.ID == "" {
			continue
		}
		body = append(body, cachedMarket{ID: m.ID, Symbol: m.Symbol, Name: m.Name, Price: m.Price, MarketCap: m.MarketCap, Volume: m.TotalVolume,
			Change7: m.Change7d, Change30: m.Change30d})
		ids = append(ids, m.ID)
		ranks = append(ranks, int32(i+1))
	}
	cachePut(ctx, s.Pool, "category_members", cid, now, body)
	if _, err := s.Pool.Exec(ctx, `insert into coin_categories (coin_id, category_id, rank, seen_at)
		select id, $1, r, now() from unnest($2::text[], $3::int[]) as t(id, r)
		on conflict (coin_id, category_id) do update set rank = excluded.rank, seen_at = now()`, cid, ids, ranks); err != nil {
		return ms, false, err
	}
	_, _ = s.Pool.Exec(ctx, `delete from coin_categories where category_id = $1 and seen_at < now() - interval '3 days'`, cid)
	if err := s.saveToday(ctx, Day(now), ms, map[string][2]string{}); err != nil {
		return ms, false, err
	}
	return ms, false, nil
}

var errQuota = errors.New("the CoinGecko allowance for themes is used up for today")

// coinInfo is a coin's symbol, name and CoinGecko category names.
type coinInfo struct {
	Symbol     string   `json:"symbol"`
	Name       string   `json:"name"`
	Categories []string `json:"categories"`
}

// coinCategories is a coin's own CoinGecko categories (a week's cache, or
// one call).
func (s *Scanner) coinCategories(ctx context.Context, id string, call func() bool) (coinInfo, error) {
	now := s.now()
	var ci coinInfo
	if cacheGet(ctx, s.Pool, "coin_categories", id, CoinCategoriesCacheFor, now, &ci) {
		return ci, nil
	}
	if !call() {
		return ci, errQuota
	}
	cc, _, err := s.C.CoinGecko.CoinCategories(clients.NoSnapshot(clients.Fresh(ctx)), id)
	if err != nil {
		return ci, err
	}
	ci = coinInfo{Symbol: cc.Symbol, Name: cc.Name, Categories: cc.Categories}
	if ci.Categories == nil {
		ci.Categories = []string{}
	}
	cachePut(ctx, s.Pool, "coin_categories", id, now, ci)
	return ci, nil
}

// catalogRow is one category in the newest snapshot.
type catalogRow struct {
	ID, Name  string
	MarketCap float64
	Volume    float64
}

// catalog is the newest category list (the categories feed's daily
// snapshot, or the scan's), by id and by lower-cased name.
func catalog(ctx context.Context, q DB) (map[string]catalogRow, map[string]string, error) {
	rows, err := q.Query(ctx, `select distinct on (category_id) category_id, name, coalesce(market_cap, 0), coalesce(volume_24h, 0)
		from category_snapshots where day > (now() at time zone 'utc')::date - 8 order by category_id, day desc`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byID, byName := map[string]catalogRow{}, map[string]string{}
	for rows.Next() {
		var c catalogRow
		if err := rows.Scan(&c.ID, &c.Name, &c.MarketCap, &c.Volume); err != nil {
			return nil, nil, err
		}
		byID[c.ID] = c
		byName[strings.ToLower(c.Name)] = c.ID
	}
	return byID, byName, rows.Err()
}

var wordRE = regexp.MustCompile(`[a-z0-9]+`)

// stop words say nothing about what a theme is.
var stop = map[string]bool{"coin": true, "coins": true, "token": true, "tokens": true, "crypto": true, "the": true, "and": true, "of": true,
	"theme": true, "protocol": true, "protocols": true, "network": true, "sector": true, "play": true, "plays": true, "narrative": true,
	"on": true, "in": true, "for": true, "a": true, "an": true, "my": true, "new": true, "re": true, "rating": true, "rerating": true}

// nameWords are a name's content words, stemmed (a plural's s dropped).
func nameWords(s string) []string {
	var out []string
	for _, w := range wordRE.FindAllString(strings.ToLower(s), -1) {
		if stop[w] {
			continue
		}
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out = append(out, w)
	}
	return out
}

// NameMatches scores categories against a theme's name: the count of the
// name's content words a category's name or id carries. Only the best
// scoring categories are returned (ties, largest market cap first).
func NameMatches(theme string, cats map[string]catalogRow) []string {
	tw := nameWords(theme)
	if len(tw) == 0 {
		return nil
	}
	type hit struct {
		id   string
		n    int
		mcap float64
	}
	var hits []hit
	best := 0
	for id, c := range cats {
		if Generic(id) {
			continue
		}
		have := map[string]bool{}
		for _, w := range nameWords(c.Name) {
			have[w] = true
		}
		for _, w := range nameWords(strings.ReplaceAll(id, "-", " ")) {
			have[w] = true
		}
		n := 0
		for _, w := range tw {
			if have[w] {
				n++
			}
		}
		if n == 0 {
			continue
		}
		hits = append(hits, hit{id, n, c.MarketCap})
		if n > best {
			best = n
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].n != hits[j].n {
			return hits[i].n > hits[j].n
		}
		if hits[i].mcap != hits[j].mcap {
			return hits[i].mcap > hits[j].mcap
		}
		return hits[i].id < hits[j].id
	})
	var out []string
	for _, h := range hits {
		if h.n == best {
			out = append(out, h.id)
		}
	}
	return out
}

// CategoryChoice is one category the mapping weighed.
type CategoryChoice struct {
	ID    string   `json:"category_id"`
	How   string   `json:"how"`
	Score float64  `json:"score"`
	Seeds []string `json:"seeds,omitempty"`
}

// ChooseCategories weighs the candidates: a name match scores 2, a seed
// category the share of seeds in it, the draft's advice 1, a broad
// category minus 2; those at 1 or more are kept, strongest first (the
// smaller, more specific category first on a tie), at most n.
func ChooseCategories(named []string, seedCats map[string][]string, seeds int, draft []string, n int) []CategoryChoice {
	by := map[string]*CategoryChoice{}
	get := func(id, how string) *CategoryChoice {
		c, ok := by[id]
		if !ok {
			c = &CategoryChoice{ID: id, How: how}
			by[id] = c
		}
		return c
	}
	for _, id := range named {
		get(id, "name").Score += 2
	}
	for id, who := range seedCats {
		c := get(id, "seed")
		c.Seeds = who
		if seeds > 0 {
			c.Score += float64(len(who)) / float64(seeds)
		}
	}
	for _, id := range draft {
		get(id, "draft").Score++
	}
	var out []CategoryChoice
	for _, c := range by {
		if broad[c.ID] {
			c.Score -= 2
		}
		if c.Score >= 1 {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// seedsOf are the coins a theme starts from: the operator's (seed or set
// by the operator), else its leaders, else its two largest members.
func seedsOf(ms []MemberRow) []MemberRow {
	var out []MemberRow
	for _, m := range ms {
		if m.Removed == nil && m.Role != string(Exclude) && (m.SetBy == "seed" || m.SetBy == "operator") {
			out = append(out, m)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, m := range ms {
		if m.Removed == nil && m.Role == string(Leader) {
			out = append(out, m)
		}
	}
	if len(out) > 0 {
		return out
	}
	live := []MemberRow{}
	for _, m := range ms {
		if m.Removed == nil && m.Role != string(Exclude) {
			live = append(live, m)
		}
	}
	sort.SliceStable(live, func(i, j int) bool {
		return numOr(live[i].Numbers, "market_cap") > numOr(live[j].Numbers, "market_cap")
	})
	if len(live) > 2 {
		live = live[:2]
	}
	return live
}

func numOr(raw json.RawMessage, k string) float64 {
	if v := numF(raw, k); v != nil {
		return *v
	}
	return 0
}

// MapResult is what one mapping chose.
type MapResult struct {
	Added   []string         `json:"added"`
	Weighed []CategoryChoice `json:"weighed"`
}

// mapCategories resolves a crypto theme's CoinGecko categories and stores
// them in theme_categories (an operator-removed one is never added back).
func (s *Scanner) mapCategories(ctx context.Context, t Theme, ms []MemberRow, call func() bool, notes *[]string) (MapResult, error) {
	var res MapResult
	byID, byName, err := catalog(ctx, s.Pool)
	if err != nil {
		return res, err
	}
	if len(byID) == 0 && call() {
		// no snapshot this week (the categories feed is off): one list read
		if cats, _, err := s.C.CoinGecko.Categories(clients.NoSnapshot(clients.Fresh(ctx))); err == nil {
			if err := saveCategories(ctx, s.Pool, Day(s.now()), cats); err != nil {
				return res, err
			}
			if byID, byName, err = catalog(ctx, s.Pool); err != nil {
				return res, err
			}
		} else {
			*notes = append(*notes, "categories: "+err.Error())
		}
	}
	have, err := Categories(ctx, s.Pool, t.ID, true)
	if err != nil {
		return res, err
	}
	known := map[string]bool{}
	for _, c := range have {
		known[c.ID] = true
	}
	// the category ids the theme already carries (the detector's, or the draft's merge)
	var draftMerge []string
	if len(t.Draft) > 0 {
		var d struct {
			Merge []string `json:"merge"`
		}
		if json.Unmarshal(t.Draft, &d) == nil {
			draftMerge = d.Merge
		}
	}
	for _, cid := range t.Categories {
		if known[cid] {
			continue
		}
		how := "detector"
		if contains(draftMerge, cid) {
			how = "draft"
		}
		if _, err := s.Pool.Exec(ctx, `insert into theme_categories (theme_id, category_id, name, how) values ($1, $2, $3, $4) on conflict do nothing`,
			t.ID, cid, byID[cid].Name, how); err != nil {
			return res, err
		}
		known[cid] = true
	}
	// the seeds' own categories
	seeds := seedsOf(ms)
	if len(seeds) > MaxSeedLookups {
		seeds = seeds[:MaxSeedLookups]
	}
	seedCats := map[string][]string{}
	looked := 0
	for _, sd := range seeds {
		ci, err := s.coinCategories(ctx, sd.Coin, call)
		if err != nil {
			*notes = append(*notes, sd.Coin+" categories: "+err.Error())
			continue
		}
		looked++
		for _, nm := range ci.Categories {
			cid, ok := byName[strings.ToLower(nm)]
			if !ok || Generic(cid) {
				continue
			}
			seedCats[cid] = append(seedCats[cid], sd.Coin)
		}
	}
	named := NameMatches(t.Name, byID)
	var draftOnly []string
	for _, cid := range draftMerge {
		if _, ok := byID[cid]; ok {
			draftOnly = append(draftOnly, cid)
		}
	}
	live := 0
	for _, c := range have {
		if !c.Removed {
			live++
		}
	}
	room := MaxMappedCategories
	if live >= MaxThemeCategories {
		room = 0
	}
	choices := ChooseCategories(named, seedCats, looked, draftOnly, MaxThemeCategories)
	res.Weighed = choices
	for _, c := range choices {
		if room <= 0 {
			break
		}
		if known[c.ID] {
			continue
		}
		detail := map[string]any{"score": round(c.Score, 2)}
		if len(c.Seeds) > 0 {
			detail["seeds"] = c.Seeds
		}
		b, _ := json.Marshal(detail)
		tag, err := s.Pool.Exec(ctx, `insert into theme_categories (theme_id, category_id, name, how, detail) values ($1, $2, $3, $4, $5) on conflict do nothing`,
			t.ID, c.ID, byID[c.ID].Name, c.How, b)
		if err != nil {
			return res, err
		}
		if tag.RowsAffected() > 0 {
			res.Added = append(res.Added, c.ID)
			room--
		}
	}
	return res, syncCategoryIDs(ctx, s.Pool, t.ID)
}

// PeerResult is what one refresh of a theme's peers did.
type PeerResult struct {
	Calls      int      `json:"calls"`
	Categories []string `json:"categories"`
	Mapped     []string `json:"categories_added"`
	Added      []string `json:"members_added"`
	Removed    []string `json:"members_removed"`
	MovesWith  []string `json:"moves_with"`
	Notes      []string `json:"notes,omitempty"`
	Line       string   `json:"line"`
}

// PeerOptions say what a refresh may do.
type PeerOptions struct {
	Map       bool // resolve the categories again
	Backfills int  // 365 day backfills it may start
	By        string
}

// RefreshPeers maps a crypto theme to its categories, reads their members
// (cached a day), ranks the union with the detector's rules, stores the
// coins that move with its seeds, and says what changed.
func (s *Scanner) RefreshPeers(ctx context.Context, t Theme, o PeerOptions) (PeerResult, error) {
	res := PeerResult{Categories: []string{}, Mapped: []string{}, Added: []string{}, Removed: []string{}, MovesWith: []string{}}
	if t.Market == "stocks" {
		return res, nil
	}
	call := func() bool {
		if !s.take(ctx) {
			res.Notes = append(res.Notes, "CoinGecko allowance for themes reached")
			return false
		}
		res.Calls++
		return true
	}
	ms, err := Members(ctx, s.Pool, t.ID, true)
	if err != nil {
		return res, err
	}
	if o.Map {
		mr, err := s.mapCategories(ctx, t, ms, call, &res.Notes)
		if err != nil {
			return res, err
		}
		res.Mapped = nonNil(mr.Added)
		cachePut(ctx, s.Pool, "theme_map", t.ID, s.now(), map[string]any{"weighed": mr.Weighed, "added": mr.Added})
	}
	cats, err := Categories(ctx, s.Pool, t.ID, false)
	if err != nil {
		return res, err
	}
	names := map[string][2]string{}
	for _, m := range ms {
		names[m.Coin] = [2]string{m.Symbol, m.Name}
	}
	// the union of the categories' members above the floor, largest first
	pool := map[string]clients.CGMarketChange{}
	readAll := true
	for _, c := range cats {
		res.Categories = append(res.Categories, c.ID)
		got, _, err := s.readCategory(ctx, c.ID, call)
		if err != nil {
			readAll = false
			res.Notes = append(res.Notes, c.ID+": "+err.Error())
			continue
		}
		for _, m := range got {
			if m.ID == "" || m.ID == BTC || m.MarketCap < MinMemberMcap {
				continue
			}
			names[m.ID] = [2]string{m.Symbol, m.Name}
			if x, ok := pool[m.ID]; !ok || m.MarketCap > x.MarketCap {
				pool[m.ID] = m
			}
		}
	}
	union := make([]clients.CGMarketChange, 0, len(pool))
	for _, m := range pool {
		union = append(union, m)
	}
	sort.Slice(union, func(i, j int) bool {
		if union[i].MarketCap != union[j].MarketCap {
			return union[i].MarketCap > union[j].MarketCap
		}
		return union[i].ID < union[j].ID
	})
	if len(union) > MaxMembers {
		union = union[:MaxMembers]
	}
	inUnion := map[string]bool{}
	ids := []string{}
	for _, m := range union {
		inUnion[m.ID] = true
		ids = append(ids, m.ID)
	}
	// the members that stay whatever the categories say: the operator's,
	// the draft's shovels, and every member while no category was read
	excluded := map[string]bool{}
	for _, m := range ms {
		if m.Role == string(Exclude) {
			excluded[m.Coin] = true
			continue
		}
		if m.Removed != nil || inUnion[m.Coin] {
			continue
		}
		if m.SetBy == "seed" || m.SetBy == "operator" || m.Role == string(Shovel) || len(cats) == 0 || !readAll {
			ids = append(ids, m.Coin)
		}
	}
	// backfill the coins big enough to be a catch-up (and the seeds)
	big := []string{BTC}
	for _, m := range union {
		if m.MarketCap > Defaults.CatchUpMinMcap && !excluded[m.ID] {
			big = append(big, m.ID)
		}
	}
	for _, m := range seedsOf(ms) {
		big = append(big, m.Coin)
	}
	var sr Result
	s.backfillUpTo(ctx, big, call, &sr, o.Backfills)
	res.Notes = append(res.Notes, sr.Notes...)
	th := ThresholdsFrom(ctx, s.Pool)
	ser, err := LoadSeries(ctx, s.Pool, append(uniq(ids), BTC), Day(s.now()).AddDate(0, 0, -400))
	if err != nil {
		return res, err
	}
	btc := ser[BTC]
	b, ok := btc.Last()
	if !ok {
		res.Notes = append(res.Notes, "no bitcoin history yet")
	}
	day := b.Day
	var btc30 *float64
	if then, ok2 := btc.At(day.AddDate(0, 0, -30)); ok && ok2 && then.Price > 0 {
		v := (b.Price/then.Price - 1) * 100
		btc30 = &v
	}
	withHistory := map[string]Series{}
	for _, id := range uniq(ids) {
		if excluded[id] {
			continue
		}
		if len(ser[id]) >= 31 && ok {
			withHistory[id] = ser[id]
		}
	}
	var ranked []Ranked
	if ok {
		ranked = Rank(withHistory, btc, day, th, func(id string) string { return names[id][0] })
	}
	in := map[string]bool{}
	for _, r := range ranked {
		in[r.ID] = true
	}
	for _, id := range uniq(ids) {
		if in[id] || excluded[id] {
			continue
		}
		n := CoinNumbers{ID: id}
		if m, ok := pool[id]; ok {
			n.MarketCap, n.Volume, n.Price = m.MarketCap, m.TotalVolume, m.Price
			if rel, ok := relFromChanges(m.Change30d, btc30); ok {
				n.RelBTC30, n.Has30 = rel, true
			}
		} else if x, ok := ser[id].Last(); ok {
			n.MarketCap, n.Volume, n.Price = x.MarketCap, x.Volume, x.Price
		}
		ranked = append(ranked, Ranked{CoinNumbers: n, Role: Member, Rank: len(ranked) + 1})
	}
	added, err := SetRanked(ctx, s.Pool, t.ID, ranked, names)
	if err != nil {
		return res, err
	}
	capOf := func(id string) float64 {
		if m, ok := pool[id]; ok {
			return m.MarketCap
		}
		return 0
	}
	sort.SliceStable(added, func(i, j int) bool { return capOf(added[i]) > capOf(added[j]) })
	res.Added = nonNil(added)
	// a member Mandate added that no category holds any more leaves
	if len(cats) > 0 && readAll {
		rows, err := s.Pool.Query(ctx, `update theme_members set removed_at = now(), reason = 'No longer in the theme''s categories.'
			where theme_id = $1 and removed_at is null and set_by = 'detector' and role not in ('shovel', 'excluded') and not (coingecko_id = any($2))
			returning coingecko_id`, t.ID, ids)
		if err != nil {
			return res, err
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				res.Removed = append(res.Removed, id)
			}
		}
		rows.Close()
	}
	if ok {
		mw, err := s.movesWith(ctx, t, day)
		if err != nil {
			res.Notes = append(res.Notes, "moves with: "+err.Error())
		}
		res.MovesWith = nonNil(mw)
	}
	res.Line = peersLine(t, cats, res, names)
	if len(res.Added) > 0 || len(res.Mapped) > 0 || len(res.Removed) > 0 {
		_ = AddEvent(ctx, s.Pool, t.ID, "peers", map[string]any{"line": res.Line, "categories": res.Mapped, "added": res.Added,
			"removed": res.Removed, "calls": res.Calls, "by": firstNonEmpty(o.By, "mandate")})
	}
	return res, nil
}

func peersLine(t Theme, cats []ThemeCategory, r PeerResult, names map[string][2]string) string {
	var cn []string
	for _, c := range cats {
		cn = append(cn, c.Name)
	}
	if len(cats) == 0 {
		return fmt.Sprintf("No CoinGecko category fits %s yet; add one, or add coins by hand.", t.Name)
	}
	line := fmt.Sprintf("Read %s for %s", joinAnd(cn), t.Name)
	if len(r.Added) > 0 {
		line += fmt.Sprintf(": %s joined", joinSyms(firstN(r.Added, 6), names))
		if len(r.Added) > 6 {
			line += fmt.Sprintf(" and %d more", len(r.Added)-6)
		}
	} else {
		line += ": no new coins"
	}
	if len(r.Removed) > 0 {
		line += fmt.Sprintf("; %s left", joinSyms(firstN(r.Removed, 4), names))
	}
	if len(r.MovesWith) > 0 {
		if len(r.MovesWith) == 1 {
			line += "; 1 coin moves with it"
		} else {
			line += fmt.Sprintf("; %d coins move with it", len(r.MovesWith))
		}
	}
	return line + "."
}

func firstN(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// relCorr is the correlation of two coins' BTC relative daily log returns
// over the n days ending at day.
func relCorr(a, b, btc Series, day time.Time, n int) (float64, bool) {
	x, ok1 := relReturns(a, btc, day, n)
	y, ok2 := relReturns(b, btc, day, n)
	if !ok1 || !ok2 {
		return 0, false
	}
	return pearson(x, y)
}

// MovesWith is one candidate that moves with a seed.
type MovesWith struct {
	ID     string
	With   string
	Corr30 float64
	Corr90 float64
	Has90  bool
}

// MovesWithOf picks the coins whose BTC relative returns follow a seed's:
// 30 day correlation at least MovesWithCorr30 and, when 90 days exist, at
// least MovesWithCorr90; the strongest first, at most MaxMovesWith.
func MovesWithOf(seeds []string, cands []string, ser map[string]Series, btc Series, day time.Time) []MovesWith {
	var out []MovesWith
	for _, c := range cands {
		best := MovesWith{ID: c, Corr30: math.Inf(-1)}
		for _, sd := range seeds {
			if sd == c {
				continue
			}
			c30, ok := relCorr(ser[c], ser[sd], btc, day, 30)
			if !ok || c30 < best.Corr30 {
				continue
			}
			c90, ok90 := relCorr(ser[c], ser[sd], btc, day, 90)
			best = MovesWith{ID: c, With: sd, Corr30: c30, Corr90: c90, Has90: ok90}
		}
		if best.With == "" || best.Corr30 < MovesWithCorr30 || (best.Has90 && best.Corr90 < MovesWithCorr90) {
			continue
		}
		out = append(out, best)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Corr30 != out[j].Corr30 {
			return out[i].Corr30 > out[j].Corr30
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > MaxMovesWith {
		out = out[:MaxMovesWith]
	}
	return out
}

// movesWith stores the tracked coins that move with the theme's seeds
// (held, watched, other themes' members, and every coin with a month of
// Mandate's own history) as candidates; no CoinGecko call.
func (s *Scanner) movesWith(ctx context.Context, t Theme, day time.Time) ([]string, error) {
	ms, err := Members(ctx, s.Pool, t.ID, true)
	if err != nil {
		return nil, err
	}
	var seeds []string
	for _, m := range seedsOf(ms) {
		seeds = append(seeds, m.Coin)
	}
	skip := map[string]bool{BTC: true}
	for _, m := range ms {
		if m.Removed == nil || m.Role == string(Exclude) {
			skip[m.Coin] = true
		}
	}
	rows, err := s.Pool.Query(ctx, `select distinct id from (
			select s.identifier as id from subjects s where s.kind = 'coin' and (s.status in ('watchlist', 'promoted', 'position')
				or exists (select 1 from watchlist_items w where w.subject_id = s.id)
				or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))
			union select m.coingecko_id from theme_members m join themes x on x.id = m.theme_id
				where m.removed_at is null and m.role <> 'excluded' and x.market = 'crypto' and x.status in ('candidate', 'proposed', 'active', 'weakening')
			union select d.coingecko_id from theme_member_daily d where d.day > $1::date - 40 group by d.coingecko_id having count(*) >= 31
		) x where id is not null and id <> '' and id not like 'us:%' limit 800`, day)
	if err != nil {
		return nil, err
	}
	var cands []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && !skip[id] {
			cands = append(cands, id)
		}
	}
	rows.Close()
	sort.Strings(cands)
	ser, err := LoadSeries(ctx, s.Pool, append(append(cands, seeds...), BTC), day.AddDate(0, 0, -95))
	if err != nil {
		return nil, err
	}
	picked := MovesWithOf(seeds, cands, ser, ser[BTC], day)
	return storeMovesWith(ctx, s.Pool, t.ID, picked, ser, day)
}

func storeMovesWith(ctx context.Context, pool *pgxpool.Pool, themeID string, picked []MovesWith, ser map[string]Series, day time.Time) ([]string, error) {
	var ids []string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from theme_peers where theme_id = $1 and kind = 'moves_with'`, themeID); err != nil {
			return err
		}
		for _, p := range picked {
			nums := map[string]any{"corr_30d": round(p.Corr30, 3), "with": p.With}
			if p.Has90 {
				nums["corr_90d"] = round(p.Corr90, 3)
			}
			if b, ok := ser[p.ID].At(day); ok {
				nums["market_cap"], nums["price_usd"], nums["volume_24h"] = round(b.MarketCap, 0), b.Price, round(b.Volume, 0)
			} else if b, ok := ser[p.ID].Last(); ok {
				nums["market_cap"], nums["price_usd"], nums["volume_24h"] = round(b.MarketCap, 0), b.Price, round(b.Volume, 0)
			}
			if r, ok := RelBTC(ser[p.ID], ser[BTC], day, 30); ok {
				nums["rel_btc_30d"] = round(r, 2)
			}
			b, _ := json.Marshal(nums)
			if _, err := tx.Exec(ctx, `insert into theme_peers (theme_id, coingecko_id, kind, symbol, name, numbers)
				values ($1, $2, 'moves_with', (select symbol from cg_coins where id = $2), (select name from cg_coins where id = $2), $3)`, themeID, p.ID, b); err != nil {
				return err
			}
			ids = append(ids, p.ID)
		}
		return nil
	})
	return ids, err
}

// refreshPeersAll refreshes every live crypto theme (the nightly scan):
// the mapping once a day per theme, the categories from the day's cache.
func (s *Scanner) refreshPeersAll(ctx context.Context, res *Result, backfills int) error {
	live, err := liveThemesOf(ctx, s.Pool, "crypto")
	if err != nil {
		return err
	}
	for _, t := range live {
		var stamp map[string]any
		mapped := cacheGet(ctx, s.Pool, "theme_map", t.ID, CategoryCacheFor, s.now(), &stamp)
		pr, err := s.RefreshPeers(ctx, t, PeerOptions{Map: !mapped, Backfills: max(backfills, 0)})
		if err != nil {
			return err
		}
		backfills -= FindBackfills
		res.Calls += pr.Calls
		res.Notes = append(res.Notes, pr.Notes...)
		if !contains(res.Updated, t.Slug) && !contains(res.New, t.Slug) {
			res.Updated = append(res.Updated, t.Slug)
		}
	}
	return nil
}

// mapPending gives every live crypto theme that was never mapped (an
// operator theme named before this build, or one named a minute ago) its
// categories and members now, between scans.
func (s *Scanner) mapPending(ctx context.Context) error {
	rows, err := s.Pool.Query(ctx, `select t.id::text from themes t where t.market = 'crypto' and t.status in ('candidate', 'proposed', 'active', 'weakening')
		and not exists (select 1 from coingecko_reads r where r.kind = 'theme_map' and r.key = t.id::text) order by t.first_detected_at limit 3`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		t, err := Get(ctx, s.Pool, id)
		if err != nil {
			return err
		}
		pr, err := s.RefreshPeers(ctx, t, PeerOptions{Map: true, Backfills: FindBackfills})
		if err != nil {
			return err
		}
		s.logf("%s: mapped to %v, %d coins added, %d moving with it, %d CoinGecko calls%s", t.Slug, pr.Categories, len(pr.Added), len(pr.MovesWith), pr.Calls, notes(pr.Notes))
	}
	return nil
}

// BackfillNames repairs members stored without a name, or with a name in
// the symbol's place (an operator coin typed as "Hyperliquid" before its
// CoinGecko listing was known): from the coin list, the cached reads, the
// Mandate's assets, and at most one markets call for the rest.
func (s *Scanner) BackfillNames(ctx context.Context, allowCall bool) (int, error) {
	rows, err := s.Pool.Query(ctx, `select distinct coingecko_id from theme_members where coingecko_id not like 'us:%' and (coalesce(name, '') = '' or coalesce(symbol, '') = ''
		or (lower(symbol) = lower(coingecko_id) and length(symbol) > 6) or symbol ~ '\s' or (symbol ~ '[A-Z]' and symbol ~ '[a-z]'))`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}
	found := map[string][2]string{}
	for _, id := range ids {
		if sy, nm := s.knownName(ctx, id); sy != "" && nm != "" {
			found[id] = [2]string{sy, nm}
		}
	}
	var rest []string
	for _, id := range ids {
		if _, ok := found[id]; !ok {
			rest = append(rest, id)
		}
	}
	if len(rest) > 0 && allowCall && s.take(ctx) {
		ms, _, err := s.C.CoinGecko.MarketsChange(clients.NoSnapshot(clients.Fresh(ctx)), firstN(rest, 250))
		if err == nil {
			for _, m := range ms {
				if m.ID != "" && m.Symbol != "" {
					found[m.ID] = [2]string{m.Symbol, m.Name}
				}
			}
		} else {
			s.logf("names: %v", err)
		}
	}
	n := 0
	for id, nm := range found {
		tag, err := s.Pool.Exec(ctx, `update theme_members set symbol = $2, name = $3 where coingecko_id = $1 and (symbol is distinct from $2 or name is distinct from $3)`, id, nm[0], nm[1])
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// knownName is a coin's symbol and name from what Mandate already
// stores: the CoinGecko coin list, the cached coin and category reads.
func (s *Scanner) knownName(ctx context.Context, id string) (string, string) {
	var sy, nm string
	if s.Pool.QueryRow(ctx, `select symbol, name from cg_coins where id = $1`, id).Scan(&sy, &nm) == nil && sy != "" {
		return sy, nm
	}
	sy, nm = knownCoinName(ctx, s.Pool, id)
	return sy, nm
}
