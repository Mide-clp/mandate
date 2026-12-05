package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/quota"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// RegisterPeerRoutes serves the theme page's controls over its coins and
// categories. Every write needs the bearer or a console session.
//
//	GET    /api/theme-categories?q=perp        the category list, for the add box
//	PUT    /api/themes/{id}/categories/{cat}   add a category (yours)
//	DELETE /api/themes/{id}/categories/{cat}   remove one; the mapping never adds it back
//	DELETE /api/themes/{id}/members/{coin}     remove a coin; the scan never adds it back
//	POST   /api/themes/{id}/find               "Find related coins": map and read now
func RegisterPeerRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard, c *clients.Clients) {
	a := &handler{pool: pool, guard: guard}
	p := &peerHandler{handler: a, c: c}
	mux.HandleFunc("GET /api/theme-categories", p.catalog)
	mux.HandleFunc("PUT /api/themes/{id}/categories/{cat}", a.write(p.addCategory))
	mux.HandleFunc("DELETE /api/themes/{id}/categories/{cat}", a.write(p.removeCategory))
	mux.HandleFunc("DELETE /api/themes/{id}/members/{coin}", a.write(p.removeMember))
	mux.HandleFunc("POST /api/themes/{id}/find", a.write(p.find))
}

type peerHandler struct {
	*handler
	c *clients.Clients
}

// FindTimeout bounds one "Find related coins" (at most a few CoinGecko
// calls through the shared limiter).
const FindTimeout = 90 * time.Second

func cryptoTheme(ctx context.Context, q DB, idOrSlug string) (Theme, error) {
	t, err := Get(ctx, q, idOrSlug)
	if err != nil {
		return t, err
	}
	if t.Market == "stocks" {
		return t, Refusal{"A stock theme's companies come from its ETF's holdings; CoinGecko categories are for crypto themes."}
	}
	return t, nil
}

// AddCategory adds a CoinGecko category to a theme (the operator's own
// choice), or brings back one the operator removed.
func AddCategory(ctx context.Context, pool *pgxpool.Pool, idOrSlug, cat, by string) (ThemeCategory, error) {
	t, err := cryptoTheme(ctx, pool, idOrSlug)
	if err != nil {
		return ThemeCategory{}, err
	}
	cat = strings.ToLower(strings.TrimSpace(cat))
	byID, byName, err := catalog(ctx, pool)
	if err != nil {
		return ThemeCategory{}, err
	}
	if _, ok := byID[cat]; !ok {
		if id, ok := byName[cat]; ok {
			cat = id
		} else {
			return ThemeCategory{}, Refusal{fmt.Sprintf("CoinGecko has no category %q in this week's list. Pick one from the list.", cat)}
		}
	}
	live, err := Categories(ctx, pool, t.ID, false)
	if err != nil {
		return ThemeCategory{}, err
	}
	for _, c := range live {
		if c.ID == cat {
			return c, Conflict{fmt.Sprintf("%s already reads %s.", t.Name, c.Name)}
		}
	}
	if len(live) >= MaxThemeCategories {
		return ThemeCategory{}, Conflict{fmt.Sprintf("%s reads %d categories already, the most a theme reads; remove one first.", t.Name, MaxThemeCategories)}
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into theme_categories (theme_id, category_id, name, how, set_by) values ($1, $2, $3, 'operator', 'operator')
			on conflict (theme_id, category_id) do update set how = 'operator', set_by = 'operator', removed_at = null, added_at = now()`,
			t.ID, cat, byID[cat].Name); err != nil {
			return err
		}
		if err := syncCategoryIDs(ctx, tx, t.ID); err != nil {
			return err
		}
		return AddEvent(ctx, tx, t.ID, "category_added", map[string]any{"category": cat, "by": by,
			"line": fmt.Sprintf("%s added the CoinGecko category %s.", upperFirst(by), byID[cat].Name)})
	})
	if err != nil {
		return ThemeCategory{}, err
	}
	return ThemeCategory{ID: cat, Name: byID[cat].Name, How: "operator", SetBy: "operator", Detail: map[string]any{}}, nil
}

// RemoveCategory takes a category off a theme; the mapping never adds it
// back, and the coins only it brought leave on the next read.
func RemoveCategory(ctx context.Context, pool *pgxpool.Pool, idOrSlug, cat, by string) (Theme, error) {
	t, err := cryptoTheme(ctx, pool, idOrSlug)
	if err != nil {
		return t, err
	}
	var name string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `update theme_categories set removed_at = now(), set_by = 'operator' where theme_id = $1 and category_id = $2 and removed_at is null
			returning coalesce(nullif(name, ''), category_id)`, t.ID, cat).Scan(&name)
		if err == pgx.ErrNoRows {
			// a category the mapping has not stored (from themes.category_ids): remember the no
			if _, err := tx.Exec(ctx, `insert into theme_categories (theme_id, category_id, how, set_by, removed_at) values ($1, $2, 'operator', 'operator', now())
				on conflict (theme_id, category_id) do update set removed_at = coalesce(theme_categories.removed_at, now()), set_by = 'operator'`, t.ID, cat); err != nil {
				return err
			}
			if !contains(t.Categories, cat) {
				return Refusal{fmt.Sprintf("%s does not read the category %s.", t.Name, cat)}
			}
			name = catLabel(ctx, tx, cat)
		} else if err != nil {
			return err
		}
		if err := syncCategoryIDs(ctx, tx, t.ID); err != nil {
			return err
		}
		return AddEvent(ctx, tx, t.ID, "category_removed", map[string]any{"category": cat, "by": by,
			"line": fmt.Sprintf("%s removed the CoinGecko category %s.", upperFirst(by), name)})
	})
	if err != nil {
		return t, err
	}
	return Get(ctx, pool, t.ID)
}

// RemoveMember takes a coin off a theme (removed, not excluded: it is no
// longer listed; the scan never adds it back).
func RemoveMember(ctx context.Context, pool *pgxpool.Pool, idOrSlug, coin, by string) error {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return err
	}
	var symbol string
	err = pool.QueryRow(ctx, `update theme_members set removed_at = now(), set_by = 'operator', reason = 'Removed by you.'
		where theme_id = $1 and coingecko_id = $2 and removed_at is null returning coalesce(nullif(symbol, ''), coingecko_id)`, t.ID, coin).Scan(&symbol)
	if err == pgx.ErrNoRows {
		return Refusal{fmt.Sprintf("%s is not one of %s's coins.", coin, t.Name)}
	}
	if err != nil {
		return err
	}
	_, _ = pool.Exec(ctx, `delete from theme_peers where theme_id = $1 and coingecko_id = $2`, t.ID, coin)
	return AddEvent(ctx, pool, t.ID, "member_removed", map[string]any{"coin": coin, "by": by,
		"line": fmt.Sprintf("%s removed %s from the theme.", upperFirst(by), sym(symbol))})
}

// Find is "Find related coins": the theme's categories mapped again, their
// members read (cached a day) and ranked, and the coins that move with it,
// inside the themes' daily CoinGecko ceiling. Refused while Themes is
// switched off or paused (a stopped stage spends nothing), and while the
// nightly scan runs (it does the same work).
func Find(ctx context.Context, pool *pgxpool.Pool, c *clients.Clients, idOrSlug, by string) (PeerResult, error) {
	t, err := cryptoTheme(ctx, pool, idOrSlug)
	if err != nil {
		return PeerResult{}, err
	}
	if c == nil {
		return PeerResult{}, Conflict{"The core has no CoinGecko client; nothing was read."}
	}
	if controls.Stopped(ctx, pool, "themes") {
		return PeerResult{}, Conflict{"Themes is switched off or paused, so it reads nothing; switch it on in Controls to look for related coins."}
	}
	if !scanMu.TryLock() {
		return PeerResult{}, Conflict{"The nightly theme scan is running and maps this theme too; try again in a few minutes."}
	}
	defer scanMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, FindTimeout)
	defer cancel()
	s := &Scanner{Pool: pool, C: c}
	pr, err := s.RefreshPeers(ctx, t, PeerOptions{Map: true, Backfills: FindBackfills, By: by})
	if err != nil {
		return pr, err
	}
	if t.Status == "active" || t.Status == "weakening" {
		_, _ = QueueThesis(ctx, pool, t, false)
	}
	return pr, nil
}

// CategoryView is one category on the theme page.
type CategoryView struct {
	ID        string   `json:"category_id"`
	Name      string   `json:"name"`
	How       string   `json:"how"`
	HowWord   string   `json:"how_word"`
	SetBy     string   `json:"set_by"`
	Removed   bool     `json:"removed"`
	MarketCap *float64 `json:"market_cap"`
	Coins     int      `json:"coins"`
	Seeds     []string `json:"seeds"`
}

// PeerView is a coin that moves with the theme's seeds.
type PeerView struct {
	ID         string   `json:"coingecko_id"`
	Symbol     string   `json:"symbol"`
	Name       string   `json:"name"`
	With       string   `json:"with"`
	WithSymbol string   `json:"with_symbol"`
	Corr30     *float64 `json:"corr_30d"`
	Corr90     *float64 `json:"corr_90d"`
	MarketCap  *float64 `json:"market_cap"`
	RelBTC30   *float64 `json:"rel_btc_30d"`
	Href       *string  `json:"href"`
}

// SizeRef is a coin and its value, for the "same range" band.
type SizeRef struct {
	ID        string  `json:"coingecko_id"`
	Symbol    string  `json:"symbol"`
	MarketCap float64 `json:"market_cap"`
	Ratio     float64 `json:"ratio"`
}

// SimilarView is the "similar size" group: coins valued within 0.2x to 5x
// of a seed's market cap, and the nearest ones when none is.
type SimilarView struct {
	Low     *float64  `json:"low"`
	High    *float64  `json:"high"`
	Seeds   []SizeRef `json:"seeds"`
	Coins   []SizeRef `json:"coins"`
	Nearest []SizeRef `json:"nearest"`
	Line    string    `json:"line"`
}

// PeersView is the theme page's coins-and-categories block.
type PeersView struct {
	Categories []CategoryView `json:"categories"`
	MovesWith  []PeerView     `json:"moves_with"`
	Similar    SimilarView    `json:"similar"`
	Seeds      []string       `json:"seeds"`
	MappedAt   *time.Time     `json:"mapped_at"`
	CallsToday int            `json:"calls_today"`
	CallsCap   int            `json:"calls_cap"`
	CanFind    bool           `json:"can_find"`
	FindWhy    string         `json:"find_why"`
}

// PeersOf builds a crypto theme's peers block (nil for a stock theme).
func PeersOf(ctx context.Context, pool *pgxpool.Pool, t Theme) (*PeersView, error) {
	if t.Market == "stocks" {
		return nil, nil
	}
	v := &PeersView{Categories: []CategoryView{}, MovesWith: []PeerView{}, Seeds: []string{},
		Similar:    SimilarView{Seeds: []SizeRef{}, Coins: []SizeRef{}, Nearest: []SizeRef{}},
		CallsToday: quota.Used(ctx, pool, QuotaHost), CallsCap: DailyCalls, CanFind: true}
	if controls.Stopped(ctx, pool, "themes") {
		v.CanFind, v.FindWhy = false, "Themes is switched off or paused, so it reads nothing."
	} else if v.CallsToday >= DailyCalls {
		v.CanFind, v.FindWhy = false, fmt.Sprintf("The themes' %d CoinGecko calls for today are used up.", DailyCalls)
	}
	var at time.Time
	if pool.QueryRow(ctx, `select read_at from coingecko_reads where kind = 'theme_map' and key = $1`, t.ID).Scan(&at) == nil {
		u := at.UTC()
		v.MappedAt = &u
	}
	cats, err := Categories(ctx, pool, t.ID, true)
	if err != nil {
		return nil, err
	}
	byID, _, err := catalog(ctx, pool)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		if c.Removed && c.SetBy != "operator" {
			continue
		}
		cv := CategoryView{ID: c.ID, Name: c.Name, How: c.How, HowWord: HowWord(c.How), SetBy: c.SetBy, Removed: c.Removed, Seeds: []string{}}
		if r, ok := byID[c.ID]; ok && r.MarketCap > 0 {
			m := r.MarketCap
			cv.MarketCap = &m
		}
		if xs, ok := c.Detail["seeds"].([]any); ok {
			for _, x := range xs {
				if s, ok := x.(string); ok {
					cv.Seeds = append(cv.Seeds, s)
				}
			}
		}
		_ = pool.QueryRow(ctx, `select count(*)::int from coin_categories where category_id = $1`, c.ID).Scan(&cv.Coins)
		v.Categories = append(v.Categories, cv)
	}
	ms, err := Members(ctx, pool, t.ID, false)
	if err != nil {
		return nil, err
	}
	symOf := map[string]string{}
	for _, m := range ms {
		symOf[m.Coin] = sym(firstNonEmpty(m.Symbol, m.Coin))
	}
	seeds := seedsOf(ms)
	isSeed := map[string]bool{}
	for _, s := range seeds {
		isSeed[s.Coin] = true
		v.Seeds = append(v.Seeds, s.Coin)
	}
	rows, err := pool.Query(ctx, `select p.coingecko_id, coalesce(p.symbol, ''), coalesce(p.name, ''), p.numbers,
		(select s.id::text from subjects s where s.kind = 'coin' and s.identifier = p.coingecko_id order by s.created_at limit 1)
		from theme_peers p where p.theme_id = $1 and p.kind = 'moves_with'
		and not exists (select 1 from theme_members m where m.theme_id = p.theme_id and m.coingecko_id = p.coingecko_id and (m.removed_at is null or m.set_by = 'operator'))
		order by (p.numbers->>'corr_30d')::float8 desc nulls last, p.coingecko_id`, t.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pv PeerView
		var nums json.RawMessage
		var sid *string
		if err := rows.Scan(&pv.ID, &pv.Symbol, &pv.Name, &nums, &sid); err != nil {
			rows.Close()
			return nil, err
		}
		pv.Symbol = sym(firstNonEmpty(pv.Symbol, pv.ID))
		pv.Corr30, pv.Corr90, pv.MarketCap, pv.RelBTC30 = numF(nums, "corr_30d"), numF(nums, "corr_90d"), numF(nums, "market_cap"), numF(nums, "rel_btc_30d")
		var with struct {
			With string `json:"with"`
		}
		_ = json.Unmarshal(nums, &with)
		pv.With, pv.WithSymbol = with.With, symOf[with.With]
		if sid != nil {
			h := "/assets/" + *sid
			pv.Href = &h
		}
		v.MovesWith = append(v.MovesWith, pv)
	}
	rows.Close()
	// the "same range" band around the seeds' market caps
	var others []SizeRef
	for _, m := range ms {
		c := numOr(m.Numbers, "market_cap")
		if m.Role == string(Exclude) || c <= 0 {
			continue
		}
		r := SizeRef{ID: m.Coin, Symbol: symOf[m.Coin], MarketCap: c}
		if isSeed[m.Coin] {
			v.Similar.Seeds = append(v.Similar.Seeds, r)
		} else {
			others = append(others, r)
		}
	}
	for _, p := range v.MovesWith {
		if p.MarketCap != nil && *p.MarketCap > 0 {
			others = append(others, SizeRef{ID: p.ID, Symbol: p.Symbol, MarketCap: *p.MarketCap})
		}
	}
	v.Similar.Coins, v.Similar.Nearest, v.Similar.Low, v.Similar.High = SimilarSize(v.Similar.Seeds, others)
	v.Similar.Line = similarLine(v.Similar)
	return v, nil
}

// SimilarSize splits coins into those valued within SimilarLow to
// SimilarHigh of a seed's market cap (ratio to the nearest seed, largest
// first) and, when none is, the three nearest by that ratio.
func SimilarSize(seeds, coins []SizeRef) (in, nearest []SizeRef, low, high *float64) {
	in, nearest = []SizeRef{}, []SizeRef{}
	if len(seeds) == 0 {
		return in, nearest, nil, nil
	}
	lo, hi := math.Inf(1), 0.0
	for _, s := range seeds {
		lo, hi = math.Min(lo, s.MarketCap*SimilarLow), math.Max(hi, s.MarketCap*SimilarHigh)
	}
	low, high = &lo, &hi
	ratio := func(c float64) float64 {
		best := 0.0
		for _, s := range seeds {
			r := c / s.MarketCap
			if best == 0 || math.Abs(math.Log(r)) < math.Abs(math.Log(best)) {
				best = r
			}
		}
		return best
	}
	seen := map[string]bool{}
	var all []SizeRef
	for _, c := range coins {
		if seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		c.Ratio = round(ratio(c.MarketCap), 2)
		all = append(all, c)
		r := ratio(c.MarketCap)
		if r >= SimilarLow && r <= SimilarHigh {
			in = append(in, c)
		}
	}
	sort.Slice(in, func(i, j int) bool { return in[i].MarketCap > in[j].MarketCap })
	if len(in) == 0 {
		sort.Slice(all, func(i, j int) bool {
			return math.Abs(math.Log(all[i].Ratio)) < math.Abs(math.Log(all[j].Ratio))
		})
		nearest = append(nearest, firstNSize(all, 3)...)
	}
	return in, nearest, low, high
}

func firstNSize(xs []SizeRef, n int) []SizeRef {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func similarLine(s SimilarView) string {
	if len(s.Seeds) == 0 {
		return "No seed coin has a market cap yet."
	}
	var ss []string
	for _, x := range s.Seeds {
		ss = append(ss, x.Symbol)
	}
	band := fmt.Sprintf("%s to %s", usd(*s.Low), usd(*s.High))
	if len(s.Coins) > 0 {
		return fmt.Sprintf("%s valued %s, within 0.2x to 5x of %s.", plural(len(s.Coins), "coin", "coins"), band, joinAnd(ss))
	}
	if len(s.Nearest) == 0 {
		return fmt.Sprintf("No other coin is valued %s (0.2x to 5x of %s).", band, joinAnd(ss))
	}
	var ns []string
	for _, x := range s.Nearest {
		ns = append(ns, fmt.Sprintf("%s at %sx", x.Symbol, trim(x.Ratio, 2)))
	}
	return fmt.Sprintf("No other coin is valued %s (0.2x to 5x of %s); the nearest are %s.", band, joinAnd(ss), joinAnd(ns))
}

func (p *peerHandler) catalog(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	byID, _, err := catalog(r.Context(), p.pool)
	if err != nil {
		fail(w, err)
		return
	}
	type row struct {
		ID        string  `json:"category_id"`
		Name      string  `json:"name"`
		MarketCap float64 `json:"market_cap"`
	}
	out := []row{}
	for id, c := range byID {
		if Generic(id) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Name), q) && !strings.Contains(id, q) {
			continue
		}
		out = append(out, row{id, c.Name, round(c.MarketCap, 0)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MarketCap != out[j].MarketCap {
			return out[i].MarketCap > out[j].MarketCap
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > 20 {
		out = out[:20]
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}

// refreshAfter reads the theme again after the operator changed its
// categories: no mapping, at most a few backfills, cached categories free.
func (p *peerHandler) refreshAfter(ctx context.Context, t Theme) *PeerResult {
	if p.c == nil || controls.Stopped(ctx, p.pool, "themes") || !scanMu.TryLock() {
		Kick()
		return nil
	}
	defer scanMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, FindTimeout)
	defer cancel()
	s := &Scanner{Pool: p.pool, C: p.c}
	pr, err := s.RefreshPeers(ctx, t, PeerOptions{Backfills: 3, By: "you"})
	if err != nil {
		return nil
	}
	return &pr
}

func (p *peerHandler) addCategory(w http.ResponseWriter, r *http.Request) {
	c, err := AddCategory(r.Context(), p.pool, r.PathValue("id"), r.PathValue("cat"), "you")
	if err != nil {
		fail(w, err)
		return
	}
	t, _ := Get(r.Context(), p.pool, r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"category": c, "result": p.refreshAfter(r.Context(), t)})
}

func (p *peerHandler) removeCategory(w http.ResponseWriter, r *http.Request) {
	t, err := RemoveCategory(r.Context(), p.pool, r.PathValue("id"), r.PathValue("cat"), "you")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"category_ids": nonNil(t.Categories), "result": p.refreshAfter(r.Context(), t)})
}

func (p *peerHandler) removeMember(w http.ResponseWriter, r *http.Request) {
	if err := RemoveMember(r.Context(), p.pool, r.PathValue("id"), r.PathValue("coin"), "you"); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": r.PathValue("coin")})
}

func (p *peerHandler) find(w http.ResponseWriter, r *http.Request) {
	pr, err := Find(r.Context(), p.pool, p.c, r.PathValue("id"), "you")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": pr})
}
