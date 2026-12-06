package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// RegisterRoutes mounts the watchlist and portfolio API, the thesis, book
// review and fact pack endpoints, and the alert rules and feed. Writes need the
// core's write rule (package authz), as everywhere in the core.
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) {
	a := &api{pool: pool, guard: guard, ref: prices.Shared(pool)}

	mux.HandleFunc("GET /api/watchlists", a.listWatchlists)
	mux.HandleFunc("POST /api/watchlists", a.write(a.createWatchlist))
	mux.HandleFunc("DELETE /api/watchlists/{id}", a.write(a.deleteWatchlist))
	mux.HandleFunc("GET /api/watchlists/{id}/items", a.listItems)
	mux.HandleFunc("POST /api/watchlists/{id}/items", a.write(a.addItem))
	mux.HandleFunc("GET /api/watchlists/{id}/prices", a.itemPrices)
	mux.HandleFunc("GET /api/watchlists/{id}/history", a.listHistory)
	mux.HandleFunc("DELETE /api/watchlist-items/{id}", a.write(a.deleteItem))
	mux.HandleFunc("GET /api/watchlist-items/{id}/research", a.researchPreview)
	mux.HandleFunc("POST /api/watchlist-items/{id}/research", a.write(a.researchItem))
	mux.HandleFunc("PUT /api/watchlists/{id}/research-on-add", a.write(a.putResearchOnAdd))
	mux.HandleFunc("GET /api/watchlists/{id}/research-cost", a.researchCost)
	mux.HandleFunc("GET /api/watchlists/{id}/research-preview", a.batchPreview)
	mux.HandleFunc("POST /api/watchlists/{id}/research", a.write(a.batchResearch))
	mux.HandleFunc("GET /api/subjects/{id}/lists", a.subjectLists)
	// the asset page (18 Oct 2026): the position across every book, and a stock's fundamentals
	mux.HandleFunc("GET /api/subjects/{id}/position", a.assetPosition)
	mux.HandleFunc("GET /api/subjects/{id}/fundamentals", a.fundamentals)

	mux.HandleFunc("GET /api/portfolio/portfolios", a.listPortfolios)
	mux.HandleFunc("POST /api/portfolio/portfolios", a.write(a.createPortfolio))
	mux.HandleFunc("DELETE /api/portfolio/portfolios/{id}", a.write(a.deletePortfolio))
	mux.HandleFunc("GET /api/portfolio/holdings", a.holdings)
	mux.HandleFunc("POST /api/portfolio/holdings", a.write(a.postHolding))
	mux.HandleFunc("PUT /api/portfolio/holdings/{subject}/note", a.write(a.putNote))
	mux.HandleFunc("DELETE /api/portfolio/holdings/{subject}", a.write(a.deleteHolding))
	mux.HandleFunc("GET /api/portfolio/holdings/{subject}/log", a.positionLog)
	mux.HandleFunc("GET /api/portfolio/log", a.fullLog)
	mux.HandleFunc("PUT /api/portfolio/log/{id}", a.write(a.putLogNote))
	mux.HandleFunc("PUT /api/portfolio/log/{id}/note", a.write(a.putLogNote))
	mux.HandleFunc("DELETE /api/portfolio/log/{id}", a.write(a.deleteLog))
	mux.HandleFunc("POST /api/portfolio/rebuild", a.write(a.rebuild))
	mux.HandleFunc("GET /api/portfolio/history", a.history)
	mux.HandleFunc("GET /api/portfolio/analytics", a.analytics)
	mux.HandleFunc("GET /api/portfolio/prices", a.latestPrices)
	mux.HandleFunc("GET /api/portfolio/prices/status", a.priceStatus)
	mux.HandleFunc("POST /api/portfolio/prices/refresh", a.write(a.refreshPrices))
	mux.HandleFunc("GET /api/portfolio/price-history/{subject}", a.priceHistory)
	mux.HandleFunc("GET /api/portfolio/assets", a.assets)
	mux.HandleFunc("POST /api/portfolio/assets/{subject}/thesis", a.write(a.setThesisText))
	mux.HandleFunc("GET /api/portfolio/assets/{subject}/thesis-history", a.thesisHistory)
	mux.HandleFunc("POST /api/portfolio/assets/{subject}/invalidation", a.write(a.setInvalidation))
	mux.HandleFunc("POST /api/portfolio/assets/{subject}/exit-ladder", a.write(a.setExitLadder))
	mux.HandleFunc("PUT /api/portfolio/assets/{subject}/meta", a.write(a.putMeta))
	mux.HandleFunc("GET /api/portfolio/assets/{subject}/meta-history", a.metaHistory)
	mux.HandleFunc("POST /api/portfolio/undo/{token}", a.write(a.undo))
	a.thesisRoutes(mux)
	a.positionRoutes(mux)
	a.reviewRoutes(mux)
	a.lockRoutes(mux)
	alerts.RegisterRoutes(mux, pool, guard)
}

type api struct {
	pool  *pgxpool.Pool
	guard *authz.Guard
	ref   *prices.Refresher
}

// write applies the core\'s one write rule (package authz) to a handler.
func (a *api) write(next http.HandlerFunc) http.HandlerFunc { return a.guard.Wrap(next) }

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// fail maps the package errors onto status codes.
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrTooLate), errors.Is(err, ErrConflict), errors.Is(err, ErrAlreadyQueued), errors.Is(err, ErrKillSwitch):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrNegative), errors.Is(err, ErrNoQuantity):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// portfolioID accepts a uuid or a legacy integer id (portfolioId=4 keeps
// working after the migration).
func (a *api) portfolioID(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: portfolioId is required", ErrNotFound)
	}
	var id string
	var err error
	if uuidRe.MatchString(raw) {
		err = a.pool.QueryRow(ctx, `select id::text from portfolios where id = $1`, raw).Scan(&id)
	} else if n, convErr := strconv.Atoi(raw); convErr == nil {
		err = a.pool.QueryRow(ctx, `select id::text from portfolios where legacy_id = $1`, n).Scan(&id)
	} else {
		return "", fmt.Errorf("%w: portfolio %s", ErrNotFound, raw)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: portfolio %s", ErrNotFound, raw)
	}
	return id, err
}

func (a *api) portfolioParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	raw := r.URL.Query().Get("portfolioId")
	if raw == "" {
		raw = r.URL.Query().Get("portfolio_id")
	}
	id, err := a.portfolioID(r.Context(), raw)
	if err != nil {
		fail(w, err)
		return "", false
	}
	return id, true
}

// subjectRef accepts a subject uuid, or a ticker matched against the
// subjects the portfolio has logged (then any subject with that symbol).
func (a *api) subjectRef(ctx context.Context, raw, portfolioID string) (string, error) {
	raw = strings.TrimSpace(raw)
	if uuidRe.MatchString(raw) {
		return raw, nil
	}
	var id string
	err := a.pool.QueryRow(ctx, `select s.id::text from subjects s
		where upper(coalesce(s.symbol, s.name, s.identifier)) = upper($1) or upper(s.identifier) = upper($1)
		order by (exists (select 1 from position_log l where l.subject_id = s.id and l.portfolio_id::text = $2)) desc,
		         (exists (select 1 from position_log l where l.subject_id = s.id)) desc, s.created_at
		limit 1`, raw, portfolioID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: subject %s", ErrNotFound, raw)
	}
	return id, err
}

// ---- watchlists ----

func (a *api) listWatchlists(w http.ResponseWriter, r *http.Request) {
	out, err := ListWatchlists(r.Context(), a.pool)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) createWatchlist(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	_ = decode(r, &in)
	if in.Name == "" {
		in.Name = r.URL.Query().Get("name")
	}
	out, err := CreateWatchlist(r.Context(), a.pool, in.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *api) deleteWatchlist(w http.ResponseWriter, r *http.Request) {
	if err := DeleteWatchlist(r.Context(), a.pool, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
}

func (a *api) listItems(w http.ResponseWriter, r *http.Request) {
	out, err := Items(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var purpose string
	_ = a.pool.QueryRow(r.Context(), `select coalesce(purpose, '') from watchlists where id = $1`, r.PathValue("id")).Scan(&purpose)
	if purpose == IdeasPurpose {
		out = WithIdeas(r.Context(), a.pool, out)
	}
	writeJSON(w, http.StatusOK, WithChains(r.Context(), a.pool, WithPlaces(r.Context(), a.pool, out)))
}

func (a *api) addItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TokenAddress string `json:"token_address"`
		Identifier   string `json:"identifier"`
		AssetType    string `json:"asset_type"`
		Chain        string `json:"chain"`
		CoinGeckoID  string `json:"coingecko_id"`
		Symbol       string `json:"symbol"`
		Name         string `json:"name"`
		ListedID     string `json:"listed_id"`
		SubjectID    string `json:"subject_id"`
		Note         string `json:"note"`
		AddedBy      string `json:"added_by"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {token_address|identifier|subject_id, asset_type?, chain?, coingecko_id?, note?}")
		return
	}
	ident := in.Identifier
	if ident == "" {
		ident = in.TokenAddress
	}
	actor := "user"
	if in.AddedBy == "mandate" {
		actor = "mandate"
	}
	it, err := AddItem(r.Context(), a.pool, a.ref, AddItemInput{
		WatchlistID: r.PathValue("id"), SubjectID: in.SubjectID, Actor: actor, Note: in.Note,
		Spec: SubjectSpec{AssetType: in.AssetType, Identifier: ident, Chain: in.Chain, CoinGeckoID: in.CoinGeckoID,
			Symbol: in.Symbol, Name: in.Name, ListedID: in.ListedID},
	})
	if err != nil {
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "asset_type must") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		fail(w, err)
		return
	}
	if it.Created {
		// The list's switch: a new coin gets a deep dive when it is on.
		if job, note := AutoResearch(r.Context(), a.pool, it.ID); job != nil || note != "" {
			if fresh, err := itemByID(r.Context(), a.pool, it.ID); err == nil {
				it = fresh
			}
		}
	}
	writeJSON(w, http.StatusCreated, it)
}

func (a *api) researchPreview(w http.ResponseWriter, r *http.Request) {
	p, err := PreviewResearch(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) researchItem(w http.ResponseWriter, r *http.Request) {
	res, err := ResearchItem(r.Context(), a.pool, r.PathValue("id"))
	switch {
	case errors.Is(err, ErrAlreadyQueued):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "job": res.Job})
		return
	case errors.Is(err, ErrNotResearchable):
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, ErrKillSwitch), errors.Is(err, ErrRecentlyResearched):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// itemIDs reads the ticked items: ?items=a,b,c or {item_ids: [...]}, each
// on the list in the path (an item from another list is refused).
func (a *api) itemIDs(ctx context.Context, listID string, ids []string) ([]string, error) {
	var clean []string
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if !uuidRe.MatchString(id) {
			return nil, fmt.Errorf("%w: item %s", ErrNotFound, id)
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return nil, errors.New("tick at least one item")
	}
	var n int
	if err := a.pool.QueryRow(ctx, `select count(*) from watchlist_items where watchlist_id = $1 and id = any($2::uuid[])`, listID, clean).Scan(&n); err != nil {
		return nil, err
	}
	if n != len(clean) {
		return nil, fmt.Errorf("%w: %d of the ticked items are not on this list", ErrNotFound, len(clean)-n)
	}
	return clean, nil
}

// batchPreview is the batch dialog's preview: GET /api/watchlists/{id}/research-preview?items=a,b.
func (a *api) batchPreview(w http.ResponseWriter, r *http.Request) {
	ids, err := a.itemIDs(r.Context(), r.PathValue("id"), strings.Split(r.URL.Query().Get("items"), ","))
	if err != nil {
		if strings.HasPrefix(err.Error(), "tick") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		fail(w, err)
		return
	}
	out, err := PreviewBatch(r.Context(), a.pool, ids)
	if err != nil {
		if strings.Contains(err.Error(), "at most") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// batchResearch queues one deep dive per ticked item: POST
// /api/watchlists/{id}/research {item_ids: [...]}. Each item answers on its
// own (queued, already_queued, refused); the kill switch refuses the lot.
func (a *api) batchResearch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemIDs []string `json:"item_ids"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {item_ids: [...]}")
		return
	}
	ids, err := a.itemIDs(r.Context(), r.PathValue("id"), in.ItemIDs)
	if err != nil {
		if strings.HasPrefix(err.Error(), "tick") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		fail(w, err)
		return
	}
	out, err := ResearchBatch(r.Context(), a.pool, ids)
	switch {
	case errors.Is(err, ErrKillSwitch):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil && strings.Contains(err.Error(), "at most"):
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		fail(w, err)
		return
	}
	queued := 0
	for _, x := range out {
		if x.Status == "queued" {
			queued++
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"results": out, "queued": queued})
}

func (a *api) putResearchOnAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On *bool `json:"on"`
	}
	if err := decode(r, &in); err != nil || in.On == nil {
		writeErr(w, http.StatusBadRequest, "body must be {on: true|false}")
		return
	}
	was, err := SetResearchOnAdd(r.Context(), a.pool, r.PathValue("id"), *in.On)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "research_on_add": *in.On, "was": was})
}

// researchCost is what one deep dive costs now, for the switch's confirm.
func (a *api) researchCost(w http.ResponseWriter, r *http.Request) {
	q, err := settings.DeepDiveCostFor(r.Context(), a.pool, r.URL.Query().Get("kind"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (a *api) subjectLists(w http.ResponseWriter, r *http.Request) {
	out, err := ListsOf(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) itemPrices(w http.ResponseWriter, r *http.Request) {
	out, err := ItemPrices(r.Context(), a.pool, a.ref, r.PathValue("id"), r.URL.Query().Get("asset_type"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) deleteItem(w http.ResponseWriter, r *http.Request) {
	actor := "user"
	if r.URL.Query().Get("actor") == "mandate" {
		actor = "mandate"
	}
	t, err := RemoveItem(r.Context(), a.pool, r.PathValue("id"), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success", "undo_token": t.Token, "undo_ms": t.UndoMS, "undo_until": t.UndoUntil})
}

// ---- portfolios ----

func (a *api) listPortfolios(w http.ResponseWriter, r *http.Request) {
	rows, err := a.pool.Query(r.Context(), `select p.id::text, p.name, coalesce(p.description, ''), p.created_at, p.legacy_id,
		(select count(*) from portfolio_positions x where x.portfolio_id = p.id and x.status = 'open')
		from portfolios p order by p.created_at`)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, desc string
		var created time.Time
		var legacy *int
		var open int
		if err := rows.Scan(&id, &name, &desc, &created, &legacy, &open); err != nil {
			fail(w, err)
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "description": desc, "created_at": created, "legacy_id": legacy, "open_positions": open})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) createPortfolio(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decode(r, &in); err != nil || strings.TrimSpace(in.Name) == "" {
		writeErr(w, http.StatusBadRequest, "portfolio name is required")
		return
	}
	var id string
	var created time.Time
	if err := a.pool.QueryRow(r.Context(), `insert into portfolios (name, description) values ($1, $2) returning id::text, created_at`,
		strings.TrimSpace(in.Name), in.Description).Scan(&id, &created); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": strings.TrimSpace(in.Name), "description": in.Description, "created_at": created})
}

func (a *api) deletePortfolio(w http.ResponseWriter, r *http.Request) {
	id, err := a.portfolioID(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var n int
	_ = a.pool.QueryRow(r.Context(), `select count(*) from position_log where portfolio_id = $1`, id).Scan(&n)
	if n > 0 {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("portfolio has %d log entries; delete its positions first", n))
		return
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		for _, q := range []string{`delete from portfolio_value_history where portfolio_id = $1`, `delete from position_note where portfolio_id = $1`,
			`delete from portfolio_positions where portfolio_id = $1`, `delete from portfolios where id = $1`} {
			if _, err := tx.Exec(r.Context(), q, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (a *api) holdings(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	out, err := Holdings(r.Context(), a.pool, pid)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// postHolding is the quantity first entry point: a new total or a delta,
// priced live server side unless overridden, written with the cache, the
// promotion and thesis adoption in one transaction.
func (a *api) postHolding(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PortfolioID   json.RawMessage `json:"portfolio_id"`
		SubjectID     string          `json:"subject_id"`
		Ticker        string          `json:"ticker"`
		AssetType     string          `json:"asset_type"`
		CoinGeckoID   string          `json:"coingecko_id"`
		Chain         string          `json:"chain"`
		QtyTotal      *float64        `json:"qty_total"`
		QtyDelta      *float64        `json:"qty_delta"`
		Note          string          `json:"note"`
		PriceOverride *float64        `json:"price_override"`
		Source        string          `json:"source"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if in.QtyTotal == nil && in.QtyDelta == nil {
		writeErr(w, http.StatusBadRequest, ErrNoQuantity.Error())
		return
	}
	ctx := r.Context()
	pid, err := a.portfolioID(ctx, strings.Trim(string(in.PortfolioID), `"`))
	if err != nil {
		fail(w, err)
		return
	}
	var subj SubjectInfo
	if in.SubjectID != "" {
		infos, err := SubjectInfos(ctx, a.pool, []string{in.SubjectID})
		if err != nil {
			fail(w, err)
			return
		}
		s, ok := infos[in.SubjectID]
		if !ok {
			writeErr(w, http.StatusNotFound, "asset not found")
			return
		}
		subj = s
	} else {
		ticker := strings.TrimSpace(in.Ticker)
		if ticker == "" {
			writeErr(w, http.StatusBadRequest, "ticker or subject_id is required")
			return
		}
		// An existing subject the book knows by this ticker wins.
		if id, err := a.subjectRef(ctx, ticker, pid); err == nil && in.AssetType == "" {
			infos, _ := SubjectInfos(ctx, a.pool, []string{id})
			subj = infos[id]
		} else {
			at := in.AssetType
			if at == "" {
				at = "crypto"
			}
			if prices.KnownFX[strings.ToUpper(ticker)] && at == "crypto" {
				at = "fx"
			}
			if strings.EqualFold(ticker, "USD") {
				at = "cash"
			}
			s, err := EnsureSubject(ctx, a.pool, a.ref.Sources(), SubjectSpec{AssetType: at, Identifier: ticker, Chain: in.Chain,
				CoinGeckoID: in.CoinGeckoID, Symbol: strings.ToUpper(ticker)}, "candidate")
			if err != nil {
				fail(w, err)
				return
			}
			subj = *s
		}
	}
	if err := FXOverrideCheck(subj, in.PriceOverride); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	price, source := 0.0, "manual"
	var asOf *time.Time
	if in.PriceOverride != nil {
		price = *in.PriceOverride
	} else {
		price, source, asOf, err = a.ref.Live(ctx, subj.Target())
		if err != nil {
			writeErr(w, http.StatusBadGateway, fmt.Sprintf("no live price available for %s; pass price_override to log it manually", subj.Ticker()))
			return
		}
	}
	src := "manual"
	if in.Source == "exit" {
		src = "exit"
	}
	// The warning at entry: a position about to open whose thesis says
	// avoid, or that has none to lock. A warning only; the change is logged.
	var warn *EntryWarning
	var wasOpen bool
	_ = a.pool.QueryRow(ctx, `select exists (select 1 from portfolio_positions where portfolio_id = $1 and subject_id = $2 and status = 'open' and qty > 0)`,
		pid, subj.ID).Scan(&wasOpen)
	if !wasOpen {
		warn, _ = EntryCheck(ctx, a.pool, pid, subj.ID, "")
	}
	res, err := InsertLog(ctx, a.pool, LogInput{PortfolioID: pid, SubjectID: subj.ID, QtyTotal: in.QtyTotal, QtyDelta: in.QtyDelta,
		Price: price, Source: src, Note: in.Note})
	if err != nil {
		fail(w, err)
		return
	}
	// A live quote refreshes what the whole book sees; a manual price only
	// seeds a subject with no mark at all.
	var hasMark bool
	_ = a.pool.QueryRow(ctx, `select exists(select 1 from price_history where subject_id = $1)`, subj.ID).Scan(&hasMark)
	if source == "live" || (source == "manual" && !hasMark) {
		_ = prices.Store(ctx, a.pool, []prices.Mark{{SubjectID: subj.ID, Price: price, Source: source}}, res.Entry.TS)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"entry": res.Entry, "ticker": subj.Ticker(), "position": res.Position,
		"price_source": source, "price_as_of": asOf, "opened": res.Opened, "exited": res.Exited,
		"adopted_thesis": res.AdoptedThesis, "retro_job_id": res.RetroJobID, "subject_status": res.SubjectStatus,
		"promoted_lists": res.PromotedLists, "lock_id": res.LockID, "entry_warning": warn})
}

// FXOverrideCheck refuses an FX override entered the way a rate is spoken
// ("1400 to the dollar"): the override is the USD value of one unit, so a
// number above 50 is the inverse.
func FXOverrideCheck(s SubjectInfo, override *float64) error {
	if override == nil {
		return nil
	}
	if *override < 0 || math.IsNaN(*override) {
		return errors.New("price_override must be a positive number")
	}
	if s.Kind == "fx" && *override > 50 {
		return fmt.Errorf("%g looks like %s per $1, not the USD value of one %s; send price_override=%.10f (1 / %g) instead",
			*override, s.Ticker(), s.Ticker(), 1 / *override, *override)
	}
	return nil
}

func (a *api) putNote(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), pid)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	_ = decode(r, &in)
	if err := SetNote(r.Context(), a.pool, pid, sid, in.Note); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"portfolio_id": pid, "subject_id": sid, "note": strings.TrimSpace(in.Note)})
}

func (a *api) deleteHolding(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), pid)
	if err != nil {
		fail(w, err)
		return
	}
	n, t, err := DeletePosition(r.Context(), a.pool, pid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	if n == 0 || t == nil {
		writeErr(w, http.StatusNotFound, "no position history for that asset in this portfolio")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed_entries": n, "subject_id": sid, "portfolio_id": pid,
		"undo_token": t.Token, "undo_ms": t.UndoMS, "undo_until": t.UndoUntil})
}

func (a *api) positionLog(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), pid)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := LogRows(r.Context(), a.pool, pid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	if out == nil {
		out = []LogRow{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) fullLog(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	out, err := LogRows(r.Context(), a.pool, pid, "")
	if err != nil {
		fail(w, err)
		return
	}
	if out == nil {
		out = []LogRow{}
	}
	writeJSON(w, http.StatusOK, out)
}

func logID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "log id must be an integer")
		return 0, false
	}
	return id, true
}

// putLogNote edits a log row's note, the only field of the log that may
// change in place; quantities change by appending.
func (a *api) putLogNote(w http.ResponseWriter, r *http.Request) {
	id, ok := logID(w, r)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	_ = decode(r, &in)
	tag, err := a.pool.Exec(r.Context(), `update position_log set note = $2 where id = $1`, id, strings.TrimSpace(in.Note))
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "log entry not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "note": strings.TrimSpace(in.Note)})
}

func (a *api) deleteLog(w http.ResponseWriter, r *http.Request) {
	id, ok := logID(w, r)
	if !ok {
		return
	}
	out, err := DeleteLogEntry(r.Context(), a.pool, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) rebuild(w http.ResponseWriter, r *http.Request) {
	n, err := RebuildAll(r.Context(), a.pool)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"positions": n})
}

func (a *api) history(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	read := ValueHistory
	switch q.Get("by") {
	case "":
	case "asset":
		read = ValueHistoryByAsset
	default:
		writeErr(w, http.StatusBadRequest, "by must be asset or left out")
		return
	}
	out, err := read(r.Context(), a.pool, pid, q.Get("assetType"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) analytics(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	out, err := AnalyticsFor(r.Context(), a.pool, pid, r.URL.Query().Get("assetType"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) latestPrices(w http.ResponseWriter, r *http.Request) {
	marks, err := AllLatestMarks(r.Context(), a.pool)
	if err != nil {
		fail(w, err)
		return
	}
	ids := make([]string, 0, len(marks))
	for id := range marks {
		ids = append(ids, id)
	}
	infos, err := SubjectInfos(r.Context(), a.pool, ids)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{}
	for id, m := range marks {
		out[id] = map[string]any{"price": m.Price, "timestamp": m.TS, "ticker": infos[id].Ticker(), "kind": infos[id].Kind}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) priceStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.ref.StatusAt(time.Now()))
}

func (a *api) refreshPrices(w http.ResponseWriter, r *http.Request) {
	st := a.ref.StatusAt(time.Now())
	if st.IsRefreshing {
		writeErr(w, http.StatusConflict, prices.ErrBusy.Error())
		return
	}
	if !st.CanRefresh {
		writeJSON(w, http.StatusOK, map[string]any{"cached": true, "lastRefresh": st.LastRefresh,
			"message": fmt.Sprintf("refreshed recently; next manual refresh in %ds", st.SecondsUntilNext)})
		return
	}
	loops.Safe("prices.refresh", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, _ = a.ref.RefreshNow(ctx)
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"success": true, "message": "price refresh started in background"})
}

func (a *api) priceHistory(w http.ResponseWriter, r *http.Request) {
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), "")
	if err != nil {
		fail(w, err)
		return
	}
	q, err := parseHistoryQuery(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pts, err := PriceSeries(r.Context(), a.pool, sid, q)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pts)
}

// listHistory is every item's stored prices for one list in one call, each
// from the day it was added, thinned to ?points= (64 by default).
func (a *api) listHistory(w http.ResponseWriter, r *http.Request) {
	n := 64
	if raw := r.URL.Query().Get("points"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 2 || v > maxPoints {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("points must be a whole number from 2 to %d", maxPoints))
			return
		}
		n = v
	}
	out, err := WatchlistHistory(r.Context(), a.pool, r.PathValue("id"), n)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) undo(w http.ResponseWriter, r *http.Request) {
	out, err := Undo(r.Context(), a.pool, r.PathValue("token"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- research meta (the human fields on subjects.meta) ----

func (a *api) assets(w http.ResponseWriter, r *http.Request) {
	rows, err := a.pool.Query(r.Context(), `select s.id::text, s.kind, coalesce(s.symbol, s.name, s.identifier, ''), coalesce(s.identifier, ''),
		s.status, s.invalidated, s.meta from subjects s
		where exists (select 1 from position_log l where l.subject_id = s.id) or exists (select 1 from watchlist_items i where i.subject_id = s.id)
		order by 3`)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, kind, ticker, ident, status string
		var inval bool
		var meta json.RawMessage
		if err := rows.Scan(&id, &kind, &ticker, &ident, &status, &inval, &meta); err != nil {
			fail(w, err)
			return
		}
		out = append(out, map[string]any{"subject_id": id, "ticker": ticker, "kind": kind, "asset_type": AssetClass(kind),
			"identifier": ident, "status": status, "invalidated": inval, "meta": meta})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) metaSubject(w http.ResponseWriter, r *http.Request) (string, bool) {
	sid, err := a.subjectRef(r.Context(), r.PathValue("subject"), "")
	if err != nil {
		fail(w, err)
		return "", false
	}
	return sid, true
}

// setThesisText keeps the operator's own thesis line, and its history, on
// the subject.
func (a *api) setThesisText(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var in struct {
		ThesisText string `json:"thesis_text"`
	}
	_ = decode(r, &in)
	entry, _ := json.Marshal([]map[string]any{{"thesis_text": in.ThesisText, "ts": time.Now().UTC()}})
	_, err := a.pool.Exec(r.Context(), `update subjects set meta = jsonb_set(jsonb_set(meta, '{thesis_text}', to_jsonb($2::text)),
		'{thesis_history}', coalesce(meta->'thesis_history', '[]'::jsonb) || $3::jsonb), updated_at = now() where id = $1`, sid, in.ThesisText, entry)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject_id": sid, "thesis_text": in.ThesisText})
}

func (a *api) thesisHistory(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var hist json.RawMessage
	if err := a.pool.QueryRow(r.Context(), `select coalesce(meta->'thesis_history', '[]'::jsonb) from subjects where id = $1`, sid).Scan(&hist); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(hist)
}

func (a *api) setInvalidation(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var in struct {
		State int `json:"state"`
	}
	_ = decode(r, &in)
	if _, err := a.pool.Exec(r.Context(), `update subjects set invalidated = $2, updated_at = now() where id = $1`, sid, in.State != 0); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "status updated", "subject_id": sid, "state": in.State})
}

func (a *api) setExitLadder(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var in struct {
		ExitLadder json.RawMessage `json:"exit_ladder"`
	}
	if err := decode(r, &in); err != nil || len(in.ExitLadder) == 0 {
		writeErr(w, http.StatusBadRequest, "body must be {exit_ladder: [...]}")
		return
	}
	if _, err := a.pool.Exec(r.Context(), `update subjects set meta = jsonb_set(meta, '{exit_ladder}', $2::jsonb), updated_at = now() where id = $1`, sid, in.ExitLadder); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "exit plan updated", "subject_id": sid})
}

// historied are the meta fields whose every edit is kept in
// meta.meta_history, oldest first, as {field, from, to, ts}.
var historied = map[string]bool{"moon_target": true, "invalidation_price": true}

// putMeta merges the human fields (invalidation_price, moon_target, color)
// into subjects.meta; unknown keys are refused so meta stays a known shape.
// A change to the moon target or the invalidation text is appended to
// meta.meta_history in the same statement.
func (a *api) putMeta(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var in map[string]any
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be an object")
		return
	}
	allowed := map[string]bool{"invalidation_price": true, "moon_target": true, "color": true, "thesis_text": true, "exit_ladder": true}
	for k, v := range in {
		if !allowed[k] {
			writeErr(w, http.StatusBadRequest, "unknown meta field "+k)
			return
		}
		if historied[k] {
			switch t := v.(type) {
			case string:
				in[k] = strings.TrimSpace(t)
			case float64:
				if t < 0 || math.IsNaN(t) || math.IsInf(t, 0) {
					writeErr(w, http.StatusBadRequest, k+" must be a positive number or text")
					return
				}
				// Stored as text: the holdings read meta into string fields (a
				// target like "$25" or "8x from entry" is text too).
				in[k] = strconv.FormatFloat(t, 'f', -1, 64)
			case nil:
				in[k] = ""
			default:
				writeErr(w, http.StatusBadRequest, k+" must be a number or text")
				return
			}
		}
	}
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		var cur map[string]any
		if err := tx.QueryRow(r.Context(), `select meta from subjects where id = $1 for update`, sid).Scan(&cur); err != nil {
			return err
		}
		now := time.Now().UTC()
		var hist []map[string]any
		for k, v := range in {
			if !historied[k] {
				continue
			}
			from := cur[k]
			if fmt.Sprint(from) == fmt.Sprint(v) || (from == nil && v == "") {
				continue
			}
			hist = append(hist, map[string]any{"field": k, "from": from, "to": v, "ts": now})
		}
		b, _ := json.Marshal(in)
		h, _ := json.Marshal(hist)
		if hist == nil {
			h = []byte("[]")
		}
		_, err := tx.Exec(r.Context(), `update subjects set meta = jsonb_set(meta || $2::jsonb, '{meta_history}',
			coalesce(meta->'meta_history', '[]'::jsonb) || $3::jsonb), updated_at = now() where id = $1`, sid, b, h)
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject_id": sid, "meta": in})
}

// metaHistory lists the edits to the moon target and the invalidation text,
// newest first.
func (a *api) metaHistory(w http.ResponseWriter, r *http.Request) {
	sid, ok := a.metaSubject(w, r)
	if !ok {
		return
	}
	var hist []map[string]any
	if err := a.pool.QueryRow(r.Context(), `select coalesce(meta->'meta_history', '[]'::jsonb) from subjects where id = $1`, sid).Scan(&hist); err != nil {
		fail(w, err)
		return
	}
	out := make([]map[string]any, 0, len(hist))
	for i := len(hist) - 1; i >= 0; i-- {
		out = append(out, hist[i])
	}
	writeJSON(w, http.StatusOK, out)
}
