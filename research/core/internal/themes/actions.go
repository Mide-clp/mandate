package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Refusal is a request the operator can fix, in a sentence for the page.
type Refusal struct{ Msg string }

func (r Refusal) Error() string { return r.Msg }

// Conflict is an action the theme's status does not allow.
type Conflict struct{ Msg string }

func (c Conflict) Error() string { return c.Msg }

// Adopt makes a proposal (or a theme still being watched) active: the
// operator's yes. Its thesis is built next (thesis_build, the compile tier).
func Adopt(ctx context.Context, pool *pgxpool.Pool, idOrSlug, by string) (Theme, error) {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return t, err
	}
	if t.Status != "candidate" && t.Status != "proposed" {
		return t, Conflict{fmt.Sprintf("%s is %s; only a proposal can be adopted.", t.Name, strings.ToLower(StatusWord(t.Status)))}
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update themes set status = 'active', status_at = now(), adopted_at = now(), adopted_by = $2,
			status_reason = 'Adopted by ' || $2 where id = $1`, t.ID, by); err != nil {
			return err
		}
		return AddEvent(ctx, tx, t.ID, "adopted", map[string]any{"by": by, "line": fmt.Sprintf("%s adopted the %s theme.", upperFirst(by), t.Name)})
	})
	if err != nil {
		return t, err
	}
	t, _ = Get(ctx, pool, t.ID)
	Narrate(ctx, pool, events.ActorYou, events.Approved, t, fmt.Sprintf("You adopted the %s theme; its thesis and invalidation are written next.", t.Name), nil)
	_, _ = QueueThesis(ctx, pool, t, false)
	return t, nil
}

// Dismiss says no to a theme. Coins already sent on stay where they are;
// the scan will not open the same category again for 30 days.
func Dismiss(ctx context.Context, pool *pgxpool.Pool, idOrSlug, by, note string) (Theme, error) {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return t, err
	}
	if t.Status == "dismissed" {
		return t, Conflict{t.Name + " is already dismissed."}
	}
	line := fmt.Sprintf("%s dismissed the %s theme.", upperFirst(by), t.Name)
	if note != "" {
		line = strings.TrimSuffix(line, ".") + ": " + note
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update themes set status = 'dismissed', status_at = now(), status_reason = $2 where id = $1`, t.ID, line); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update thesis set status = 'closed', superseded_at = now(), supersede_reason = 'theme dismissed'
			where subject_id = $1 and status in ('active', 'proposed')`, t.SubjectID); err != nil {
			return err
		}
		return AddEvent(ctx, tx, t.ID, "dismissed", map[string]any{"by": by, "note": note, "line": line, "from": t.Status})
	})
	if err != nil {
		return t, err
	}
	t, _ = Get(ctx, pool, t.ID)
	Narrate(ctx, pool, events.ActorYou, events.Rejected, t, line, nil)
	return t, nil
}

// Close ends an adopted theme: its thesis is closed and its status expired.
func Close(ctx context.Context, pool *pgxpool.Pool, idOrSlug, by string) (Theme, error) {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return t, err
	}
	switch t.Status {
	case "active", "weakening", "invalidated", "expired":
	default:
		return t, Conflict{fmt.Sprintf("%s is %s; only an adopted theme can be closed.", t.Name, strings.ToLower(StatusWord(t.Status)))}
	}
	line := fmt.Sprintf("%s closed the %s theme.", upperFirst(by), t.Name)
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update themes set status = 'expired', status_at = now(), status_reason = $2 where id = $1`, t.ID, line); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update thesis set status = 'closed', superseded_at = now(), supersede_reason = 'theme closed'
			where subject_id = $1 and status in ('active', 'proposed')`, t.SubjectID); err != nil {
			return err
		}
		return AddEvent(ctx, tx, t.ID, "closed", map[string]any{"by": by, "line": line, "from": t.Status})
	})
	if err != nil {
		return t, err
	}
	return Get(ctx, pool, t.ID)
}

// Renew writes a fresh thesis for an adopted theme (a new version) and
// sets it active again.
func Renew(ctx context.Context, pool *pgxpool.Pool, idOrSlug, by string) (Theme, error) {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return t, err
	}
	switch t.Status {
	case "active", "weakening", "invalidated", "expired":
	default:
		return t, Conflict{fmt.Sprintf("%s is %s; adopt it first.", t.Name, strings.ToLower(StatusWord(t.Status)))}
	}
	if _, err := pool.Exec(ctx, `update themes set status = 'active', status_at = now(), status_reason = $2 where id = $1`, t.ID,
		upperFirst(by)+" asked for a fresh thesis"); err != nil {
		return t, err
	}
	_ = AddEvent(ctx, pool, t.ID, "renewed", map[string]any{"by": by, "line": fmt.Sprintf("%s asked for a fresh thesis on %s.", upperFirst(by), t.Name), "from": t.Status})
	t, _ = Get(ctx, pool, t.ID)
	if _, err := QueueThesis(ctx, pool, t, true); err != nil {
		return t, err
	}
	return t, nil
}

// QueueThesis queues thesis_build for an adopted theme once its coins have
// history: never while one is queued or running, and (unless force) never
// twice in a day or while a thesis exists.
func QueueThesis(ctx context.Context, pool *pgxpool.Pool, t Theme, force bool) (bool, error) {
	if t.Status != "active" && t.Status != "weakening" {
		return false, nil
	}
	// enough history for a 30 day reading: 31 daily bars for coins, 22
	// trading days for stocks, and the same for the benchmark
	need := 31
	if t.Market == "stocks" {
		need = StockLongBars + 1
	}
	var ready bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from theme_members m where m.theme_id = $1 and m.removed_at is null and m.role <> 'excluded'
			and (select count(*) from theme_member_daily d where d.coingecko_id = m.coingecko_id) >= $3)
		and (select count(*) from theme_member_daily d where d.coingecko_id = $2) >= $3`, t.ID, BenchID(t.Market), need).Scan(&ready); err != nil {
		return false, err
	}
	if !ready {
		return false, nil
	}
	b, _ := json.Marshal(map[string]any{"subject_id": t.SubjectID, "status": "active", "reason": "theme_adopted", "force": true,
		"horizon_months": 3, "theme_id": t.ID})
	cond := `and not exists (select 1 from jobs j where j.kind = 'thesis_build' and j.subject_id = $2 and j.status in ('queued', 'running'))`
	if !force {
		cond += ` and not exists (select 1 from thesis x where x.subject_id = $2 and x.status in ('active', 'proposed'))
			and not exists (select 1 from jobs j where j.kind = 'thesis_build' and j.subject_id = $2 and j.created_at > now() - interval '1 day')`
	}
	tag, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by)
		select 'thesis_build', $1::jsonb, 2, $2::uuid, 'you' where true `+cond, b, t.SubjectID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		_ = AddEvent(ctx, pool, t.ID, "thesis_queued", map[string]any{"line": "The thesis and its invalidation are being written."})
		return true, nil
	}
	return false, nil
}

// Coin is one coin the operator named, resolved to CoinGecko.
type Coin struct {
	ID, Symbol, Name string
}

// ResolveCoins matches CoinGecko ids or symbols to coins, from the coin
// list the exchange listings feed keeps (cg_coins) and Mandate's own
// history. An ambiguous symbol is refused with the ids to choose from.
func ResolveCoins(ctx context.Context, q DB, tokens []string) ([]Coin, error) {
	var out []Coin
	seen := map[string]bool{}
	for _, raw := range tokens {
		tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "$"))
		if tok == "" {
			continue
		}
		var c Coin
		err := q.QueryRow(ctx, `select id, symbol, name from cg_coins where id = lower($1)`, tok).Scan(&c.ID, &c.Symbol, &c.Name)
		if errors.Is(err, pgx.ErrNoRows) {
			// by symbol, or (none trading under it) by name: "Hyperliquid"
			rows, err := q.Query(ctx, `with by_symbol as (select * from cg_coins where lower(symbol) = lower($1)),
					pick as (select * from by_symbol union all select * from cg_coins where lower(name) = lower($1) and not exists (select 1 from by_symbol))
				select c.id, c.symbol, c.name, coalesce((select d.market_cap from theme_member_daily d where d.coingecko_id = c.id order by d.day desc limit 1), 0),
					exists (select 1 from subjects s where s.kind = 'coin' and s.identifier = c.id)
				from pick c order by 4 desc, 5 desc, c.id`, tok)
			if err != nil {
				return nil, err
			}
			type m struct {
				c     Coin
				mcap  float64
				known bool
			}
			var ms []m
			for rows.Next() {
				var x m
				if err := rows.Scan(&x.c.ID, &x.c.Symbol, &x.c.Name, &x.mcap, &x.known); err != nil {
					rows.Close()
					return nil, err
				}
				ms = append(ms, x)
			}
			rows.Close()
			switch {
			case len(ms) == 0:
				// a bare CoinGecko id the list has not seen yet (the list may be empty)
				var hist bool
				_ = q.QueryRow(ctx, `select exists (select 1 from theme_member_daily where coingecko_id = lower($1))
					or exists (select 1 from subjects where kind = 'coin' and identifier = lower($1))`, tok).Scan(&hist)
				if !hist {
					return nil, Refusal{fmt.Sprintf("No coin called %s on CoinGecko. Use its CoinGecko id (for example zcash) or its symbol.", tok)}
				}
				// what the operator typed is the id, not the symbol: the symbol and
				// name come from what Mandate stores, or the next CoinGecko read
				c = Coin{ID: strings.ToLower(tok)}
				c.Symbol, c.Name = knownCoinName(ctx, q, c.ID)
			case len(ms) == 1 || ms[0].mcap > 0 || (ms[0].known && !ms[1].known):
				c = ms[0].c
			default:
				var ids []string
				for i, x := range ms {
					if i == 5 {
						break
					}
					ids = append(ids, x.c.ID)
				}
				return nil, Refusal{fmt.Sprintf("%s is the symbol of several coins on CoinGecko (%s); use the one you mean by its id.", strings.ToUpper(tok), strings.Join(ids, ", "))}
			}
		} else if err != nil {
			return nil, err
		}
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// CreateOperator is a theme the operator names: operator-sourced, adopted at
// once (the operator's own idea needs no detector evidence), its coins
// seeded as members; its numbers and thesis follow once the coins have
// history.
func CreateOperator(ctx context.Context, pool *pgxpool.Pool, name string, coins []string, note, by string) (Theme, error) {
	return CreateOperatorIn(ctx, pool, "crypto", name, coins, note, by)
}

// CreateOperatorIn is CreateOperator for a market: crypto takes coins,
// stocks takes US tickers (resolved on EDGAR; ETFs and funds refused).
func CreateOperatorIn(ctx context.Context, pool *pgxpool.Pool, market, name string, coins []string, note, by string) (Theme, error) {
	if market != "stocks" {
		market = "crypto"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Theme{}, Refusal{"Give the theme a name, for example Privacy."}
	}
	if len(name) > 60 {
		return Theme{}, Refusal{"Keep the name under 60 characters."}
	}
	if strings.ContainsAny(name, "\u2014\u2013") {
		name = strings.NewReplacer("\u2014", ",", "\u2013", "-").Replace(name)
	}
	var cs []Coin
	var err error
	if market == "stocks" {
		cs, err = ResolveStocks(ctx, StockResolver(pool), coins)
	} else {
		cs, err = ResolveCoins(ctx, pool, coins)
	}
	if err != nil {
		return Theme{}, err
	}
	if len(cs) == 0 {
		if market == "stocks" {
			return Theme{}, Refusal{"Name at least one US listed stock that expresses the theme, for example CCJ, OKLO."}
		}
		return Theme{}, Refusal{"Name at least one coin that expresses the theme, for example zcash, near."}
	}
	var t Theme
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		terms := []string{name}
		for _, c := range cs {
			if c.Name != "" && len(terms) < 4 {
				terms = append(terms, c.Name)
			}
		}
		var err error
		t, err = Create(ctx, tx, NewTheme{Slug: Slugify(name), Name: name, Source: "operator", Status: "active", CreatedBy: "operator",
			Market: market, Terms: terms, Evidence: map[string]any{"operator": true, "note": note, "coins": cs}})
		if err != nil {
			return err
		}
		for i, c := range cs {
			if _, err := tx.Exec(ctx, `insert into theme_members (theme_id, coingecko_id, symbol, name, role, rank, set_by, reason, subject_id)
				values ($1, $2, nullif($3, ''), nullif($4, ''), 'member', $5, 'seed', 'Named by you.', `+SubjectOfSQL("$2")+`)
				on conflict do nothing`, t.ID, c.ID, c.Symbol, c.Name, i+1); err != nil {
				return err
			}
		}
		var syms []string
		for _, c := range cs {
			syms = append(syms, firstNonEmpty(sym(c.Symbol), c.Name, c.ID))
		}
		line := fmt.Sprintf("You named the %s theme with %s.", name, strings.Join(syms, ", "))
		return AddEvent(ctx, tx, t.ID, "created", map[string]any{"by": by, "note": note, "line": line, "coins": syms})
	})
	if err != nil {
		return t, err
	}
	Narrate(ctx, pool, events.ActorYou, events.Approved, t, fmt.Sprintf("You named the %s theme; it is checked like an adopted one from tonight.", t.Name),
		map[string]any{"market": market})
	_, _ = QueueThesis(ctx, pool, t, false)
	return Get(ctx, pool, t.ID)
}

// Roles the operator may set on a member.
var Roles = []string{"leader", "catch_up", "shovel", "member", "excluded"}

// SetMember sets a coin's role in a theme (adding it when it is not one).
func SetMember(ctx context.Context, pool *pgxpool.Pool, idOrSlug, coin, role, by string) (MemberRow, error) {
	t, err := Get(ctx, pool, idOrSlug)
	if err != nil {
		return MemberRow{}, err
	}
	ok := false
	for _, r := range Roles {
		if r == role {
			ok = true
		}
	}
	if !ok {
		return MemberRow{}, Refusal{"A role is one of leader, catch_up, shovel, member or excluded."}
	}
	var cs []Coin
	if t.Market == "stocks" {
		cs, err = ResolveStocks(ctx, StockResolver(pool), []string{strings.TrimPrefix(coin, stockPrefix)})
	} else {
		cs, err = ResolveCoins(ctx, pool, []string{coin})
	}
	if err != nil {
		return MemberRow{}, err
	}
	if len(cs) == 0 {
		return MemberRow{}, Refusal{"Name a coin."}
	}
	c := cs[0]
	if _, err := pool.Exec(ctx, `insert into theme_members (theme_id, coingecko_id, symbol, name, role, set_by, reason, subject_id)
		values ($1, $2, nullif($3, ''), nullif($4, ''), $5, 'operator', 'Set by you.', `+SubjectOfSQL("$2")+`)
		on conflict (theme_id, coingecko_id) do update set role = excluded.role, set_by = 'operator', removed_at = null,
			reason = case when excluded.role = 'excluded' then 'Excluded by you.' else 'Set by you.' end`, t.ID, c.ID, c.Symbol, c.Name, role); err != nil {
		return MemberRow{}, err
	}
	word := map[string]string{"leader": "a leader", "catch_up": "a catch-up coin", "shovel": "picks and shovels", "member": "a member", "excluded": "excluded"}[role]
	_ = AddEvent(ctx, pool, t.ID, "member_set", map[string]any{"coin": c.ID, "role": role, "by": by,
		"line": fmt.Sprintf("%s set %s as %s.", upperFirst(by), sym(firstNonEmpty(c.Symbol, c.ID)), word)})
	ms, err := Members(ctx, pool, t.ID, true)
	if err != nil {
		return MemberRow{}, err
	}
	for _, m := range ms {
		if m.Coin == c.ID {
			return m, nil
		}
	}
	return MemberRow{}, ErrNotFound
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Pending is the work between scans: themes whose coins lack history get
// it (bounded), and adopted themes with history but no thesis get one
// queued.
func (s *Scanner) Pending(ctx context.Context) error {
	live, err := liveThemes(ctx, s.Pool)
	if err != nil {
		return err
	}
	res := Result{}
	call := func() bool {
		if !s.take(ctx) {
			return false
		}
		res.Calls++
		return true
	}
	// a crypto theme never mapped to its categories (named before the peers
	// build, or a minute ago) gets them now
	if err := s.mapPending(ctx); err != nil {
		s.logf("peers: %v", err)
	}
	for _, t := range live {
		if t.Status != "active" && t.Status != "weakening" {
			continue
		}
		if t.Market == "stocks" {
			if err := s.pendingStocks(ctx, t); err != nil {
				return err
			}
			continue
		}
		ms, err := Members(ctx, s.Pool, t.ID, false)
		if err != nil {
			return err
		}
		ids := []string{BTC}
		for _, m := range ms {
			ids = append(ids, m.Coin)
		}
		if s.backfillUpTo(ctx, ids, call, &res, 10) > 0 {
			// rank them now so the page shows roles before the nightly scan
			names := map[string][2]string{}
			for _, m := range ms {
				names[m.Coin] = [2]string{m.Symbol, m.Name}
			}
			ser, err := LoadSeries(ctx, s.Pool, ids, Day(s.now()).AddDate(0, 0, -400))
			if err == nil {
				btc := ser[BTC]
				delete(ser, BTC)
				if b, ok := btc.Last(); ok {
					_, _ = SetRanked(ctx, s.Pool, t.ID, Rank(ser, btc, b.Day, ThresholdsFrom(ctx, s.Pool), func(id string) string { return names[id][0] }), names)
				}
			}
		}
		if _, err := QueueThesis(ctx, s.Pool, t, false); err != nil {
			return err
		}
	}
	return nil
}

// pendingStocks gives an adopted stock theme's members their history (at
// most 10 Yahoo reads a tick, SPY first), ranks them so the page shows roles
// before the nightly scan, and queues the thesis once they have a month.
func (s *Scanner) pendingStocks(ctx context.Context, t Theme) error {
	if s.Stocks == nil {
		_, err := QueueThesis(ctx, s.Pool, t, false)
		return err
	}
	ms, err := Members(ctx, s.Pool, t.ID, false)
	if err != nil {
		return err
	}
	have, err := HistoryDays(ctx, s.Pool, append([]string{StockKey(SPY)}, memberIDs(ms)...))
	if err != nil {
		return err
	}
	budget := 10
	res := StockResult{}
	read := 0
	if have[StockKey(SPY)] < StockLongBars+1 && s.refreshStock(ctx, SPY, nil, &budget, &res) {
		read++
	}
	metas := map[string]*stockMeta{}
	names := map[string][2]string{}
	var ids []string
	for _, m := range ms {
		tk := TickerOf(m.Coin)
		if tk == "" || m.Role == string(Exclude) {
			continue
		}
		ids = append(ids, m.Coin)
		names[m.Coin] = [2]string{firstNonEmpty(m.Symbol, tk), m.Name}
		if have[m.Coin] >= StockLongBars+1 {
			continue
		}
		metas[tk] = s.metaOf(ctx, tk)
		if s.refreshStock(ctx, tk, metas[tk], &budget, &res) {
			read++
		}
	}
	if read > 0 {
		ser, err := LoadSeries(ctx, s.Pool, append(ids, StockKey(SPY)), Day(s.now()).AddDate(0, 0, -400))
		if err == nil {
			spy := ser[StockKey(SPY)]
			delete(ser, StockKey(SPY))
			for id, x := range ser {
				if len(x) < StockLongBars+1 {
					delete(ser, id)
				}
			}
			if b, ok := spy.Last(); ok {
				ranked := RankBy(StockMeasure, ser, spy, b.Day, ThresholdsFrom(ctx, s.Pool).ForStocks(), func(id string) string { return TickerOf(id) })
				_, _ = SetRanked(ctx, s.Pool, t.ID, ranked, names)
				s.stampStockMeta(ctx, t.ID, ranked, metas)
			}
		}
	}
	_, err = QueueThesis(ctx, s.Pool, t, false)
	return err
}

func memberIDs(ms []MemberRow) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Coin)
	}
	return out
}

// StockLookup is what naming a stock theme needs: EDGAR's ticker table and
// fund list. *equity.Client is the live one.
type StockLookup interface {
	Listing(ctx context.Context, ticker string) (cik, name, exchange string, ok bool, err error)
	Funds(ctx context.Context) (map[string]equity.Fund, error)
}

// StockResolver is the process's lookup; tests replace it.
var StockResolver = func(pool *pgxpool.Pool) StockLookup { return equity.Shared(pool) }

// ResolveStocks matches US tickers to listed companies on EDGAR. A ticker
// EDGAR does not list, one on OTC, an ETF or a fund (the yardsticks, or a
// ticker in EDGAR's fund list) is refused with a sentence: a stock theme's
// members are companies.
func ResolveStocks(ctx context.Context, l StockLookup, tokens []string) ([]Coin, error) {
	var out []Coin
	seen := map[string]bool{}
	var funds map[string]equity.Fund
	for _, raw := range tokens {
		tk := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "$")))
		tk = strings.ReplaceAll(tk, ".", "-")
		if tk == "" {
			continue
		}
		if IsYardstick(tk) {
			return nil, Refusal{fmt.Sprintf("%s is an ETF the themes measure against; name the companies it holds instead.", tk)}
		}
		if funds == nil {
			f, err := l.Funds(ctx)
			if err != nil {
				return nil, Refusal{"SEC EDGAR did not answer, so the tickers cannot be checked; try again in a minute."}
			}
			funds = f
		}
		if _, ok := funds[tk]; ok {
			return nil, Refusal{fmt.Sprintf("%s is a fund, not a company; a stock theme's members are companies.", tk)}
		}
		cik, name, ex, ok, err := l.Listing(ctx, tk)
		if err != nil {
			return nil, Refusal{"SEC EDGAR did not answer, so the tickers cannot be checked; try again in a minute."}
		}
		if !ok {
			return nil, Refusal{fmt.Sprintf("SEC EDGAR lists no company with the ticker %s. Use a US listed ticker, for example CCJ.", tk)}
		}
		if !majorUS(ex) {
			return nil, Refusal{fmt.Sprintf("%s trades on %s; a stock theme takes companies on Nasdaq, NYSE or NYSE American.", tk, firstNonEmpty(ex, "no exchange EDGAR names"))}
		}
		_ = cik
		id := StockKey(tk)
		if !seen[id] {
			seen[id] = true
			out = append(out, Coin{ID: id, Symbol: tk, Name: name})
		}
	}
	return out, nil
}

func majorUS(ex string) bool {
	switch strings.ToUpper(strings.TrimSpace(ex)) {
	case "NASDAQ", "NYSE", "NYSE AMERICAN", "AMEX":
		return true
	}
	return false
}

// knownCoinName is a coin's symbol and name from Mandate's own reads
// (cached CoinGecko answers, then the asset's name); empty when none.
func knownCoinName(ctx context.Context, q DB, id string) (symbol, name string) {
	var body []byte
	if q.QueryRow(ctx, `select body from coingecko_reads where kind = 'coin_categories' and key = $1`, id).Scan(&body) == nil {
		var ci coinInfo
		if json.Unmarshal(body, &ci) == nil && ci.Symbol != "" {
			return ci.Symbol, ci.Name
		}
	}
	if q.QueryRow(ctx, `select e->>'symbol', coalesce(e->>'name', '') from coingecko_reads r, jsonb_array_elements(case when jsonb_typeof(r.body) = 'array' then r.body else '[]'::jsonb end) e
		where r.kind = 'category_members' and e->>'id' = $1 order by r.read_at desc limit 1`, id).Scan(&symbol, &name) == nil && symbol != "" {
		return symbol, name
	}
	_ = q.QueryRow(ctx, `select coalesce(name, '') from subjects where kind = 'coin' and identifier = $1 order by created_at limit 1`, id).Scan(&name)
	return "", name
}
