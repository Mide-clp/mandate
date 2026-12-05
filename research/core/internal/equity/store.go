package equity

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/quota"
)

var (
	sharedOnce sync.Once
	shared     *Client
)

// Shared is the process's client: one ticker table and one cache for every
// caller, FMP calls counted in the shared day under quota.FMPCeiling.
func Shared(pool *pgxpool.Pool) *Client {
	sharedOnce.Do(func() {
		c := New()
		if pool != nil {
			c.Quota = func(ctx context.Context) bool {
				ok, _, err := quota.Take(ctx, pool, quota.FMP, quota.FMPCeiling)
				return ok && err == nil
			}
			c.YahooQuota = func(ctx context.Context) bool {
				ok, _, err := quota.Take(ctx, pool, YahooQuotaHost, YahooDailyCeiling)
				return ok && err == nil
			}
		}
		shared = c
	})
	return shared
}

// Meta is the block the resolver merges into subjects.meta.
func (id Identity) Meta(now time.Time) map[string]any {
	m := map[string]any{"cik": id.CIK, "exchange": id.Exchange, "identity_at": now.UTC().Format(time.RFC3339),
		"identity_source": strings.Join(id.Sources, ",")}
	put := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			m[k] = v
		}
	}
	put("sic", id.SIC)
	put("sic_description", id.SICDescription)
	put("sector", id.Sector)
	put("industry", id.Industry)
	put("fiscal_year_end", id.FiscalYearEnd)
	put("legal_name", id.Name)
	return m
}

// Write puts a resolved identity on a stock subject: the MIC in chain, the
// block in meta, and the legal name where the name was only the ticker. A
// second row for the same listing (the unique identity index) keeps its
// chain and gets the meta only, so nothing collides.
func Write(ctx context.Context, pool *pgxpool.Pool, subjectID string, id Identity) error {
	raw, _ := json.Marshal(id.Meta(time.Now()))
	var mic any
	if id.MIC != "" {
		mic = id.MIC
	}
	_, err := pool.Exec(ctx, `update subjects set chain = coalesce($2::text, chain),
		name = case when (name is null or upper(name) = upper(coalesce(identifier, ''))) and $3 <> '' then $3 else name end,
		meta = meta || $4::jsonb, updated_at = now() where id = $1 and kind = 'stock'`, subjectID, mic, id.Name, raw)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		_, err = pool.Exec(ctx, `update subjects set meta = meta || $2::jsonb, updated_at = now() where id = $1 and kind = 'stock'`, subjectID, raw)
	}
	return err
}

// ResolveSubject resolves one stock subject by its ticker and writes it.
func ResolveSubject(ctx context.Context, pool *pgxpool.Pool, c *Client, subjectID string) (Identity, error) {
	var ticker string
	if err := pool.QueryRow(ctx, `select upper(coalesce(identifier, symbol, '')) from subjects where id = $1 and kind = 'stock'`, subjectID).Scan(&ticker); err != nil {
		return Identity{}, err
	}
	id, err := c.Resolve(ctx, ticker)
	if err != nil {
		return id, err
	}
	return id, Write(ctx, pool, subjectID, id)
}

// ResolveLater resolves a newly added stock in the background, so adding it
// to a list never waits on sec.gov. Errors are logged, never shown: the
// backfill tries again at the next start.
func ResolveLater(pool *pgxpool.Pool, subjectID string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if _, err := ResolveSubject(ctx, pool, Shared(pool), subjectID); err != nil {
			log.Printf("equity: identity for %s: %v", subjectID, err)
		}
	}()
}

// NeedsIdentity lists stock subjects that are watched (any list), held or
// at a watched stage and have no CIK yet: the backfill's work list.
const needsIdentity = `select s.id::text, upper(coalesce(s.identifier, s.symbol, '')) from subjects s
	where s.kind = 'stock' and coalesce(s.meta->>'cik', '') = '' and coalesce(s.identifier, s.symbol, '') <> ''
	  and (s.status in ('watchlist', 'promoted', 'position')
	       or exists (select 1 from watchlist_items w where w.subject_id = s.id)
	       or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))
	order by s.created_at`

// BackfillResult is what one backfill did.
type BackfillResult struct {
	Resolved int      `json:"resolved"`
	Failed   []string `json:"failed"`
}

// Backfill resolves every watched or held stock without an identity. It
// runs once at core start (main.go); a ticker EDGAR does not list (a fund,
// a non US listing) is reported and left as it was.
func Backfill(ctx context.Context, pool *pgxpool.Pool, c *Client) (BackfillResult, error) {
	res := BackfillResult{Failed: []string{}}
	rows, err := pool.Query(ctx, needsIdentity)
	if err != nil {
		return res, err
	}
	type todo struct{ id, ticker string }
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.ticker); err != nil {
			rows.Close()
			return res, err
		}
		list = append(list, t)
	}
	rows.Close()
	for _, t := range list {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		id, err := c.Resolve(ctx, t.ticker)
		if err == nil {
			err = Write(ctx, pool, t.id, id)
		}
		if err != nil {
			res.Failed = append(res.Failed, t.ticker+": "+err.Error())
			continue
		}
		res.Resolved++
	}
	return res, nil
}

// BackfillAtStart is the core start's one pass, logged.
func BackfillAtStart(ctx context.Context, pool *pgxpool.Pool) {
	c := Shared(pool)
	if strings.TrimSpace(c.UA) == "" {
		log.Printf("equity: no SEC_USER_AGENT; stock identities are not resolved")
		return
	}
	res, err := Backfill(ctx, pool, c)
	if err != nil {
		log.Printf("equity: backfill: %v", err)
		return
	}
	if res.Resolved > 0 || len(res.Failed) > 0 {
		log.Printf("equity: resolved %d stock identities; %d not resolved %v", res.Resolved, len(res.Failed), res.Failed)
	}
}

// RegisterRoutes mounts GET /api/subjects/{id}/filings: a stock's newest
// EDGAR filings (type, date, link), for the asset page.
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	mux.HandleFunc("GET /api/subjects/{id}/filings", func(w http.ResponseWriter, r *http.Request) {
		filingsHandler(w, r, pool, Shared(pool))
	})
}

// FilingsView is what the asset page reads.
type FilingsView struct {
	SubjectID string `json:"subject_id"`
	Ticker    string `json:"ticker"`
	CIK       string `json:"cik"`
	EdgarURL  string `json:"edgar_url"`
	// The company as the resolver stored it (subjects.meta, migration 0036).
	LegalName      string   `json:"legal_name,omitempty"`
	Exchange       string   `json:"exchange,omitempty"`
	MIC            string   `json:"mic,omitempty"`
	Sector         string   `json:"sector,omitempty"`
	Industry       string   `json:"industry,omitempty"`
	SIC            string   `json:"sic,omitempty"`
	SICDescription string   `json:"sic_description,omitempty"`
	FiscalYearEnd  string   `json:"fiscal_year_end,omitempty"`
	Filings        []Filing `json:"filings"`
	Error          string   `json:"error,omitempty"`
}

func (v *FilingsView) fill(mic string, meta map[string]any) {
	str := func(k string) string {
		if s, ok := meta[k].(string); ok {
			return s
		}
		return ""
	}
	v.MIC, v.LegalName, v.Exchange, v.Sector, v.Industry = mic, str("legal_name"), str("exchange"), str("sector"), str("industry")
	v.SIC, v.SICDescription, v.FiscalYearEnd = str("sic"), str("sic_description"), str("fiscal_year_end")
	if v.Exchange == "" {
		v.Exchange = ExchangeName(mic)
	}
	if c := TrimCIK(str("cik")); c != "" {
		v.CIK = c
	}
}

// FilingForms are the forms the asset page lists: the reports, the current
// reports, insider and ownership filings, proxies and registrations.
var FilingForms = []string{"10-K", "10-K/A", "10-Q", "10-Q/A", "8-K", "8-K/A", "20-F", "6-K", "40-F", "4", "SC 13D", "SC 13D/A",
	"SC 13G", "SC 13G/A", "SCHEDULE 13D", "SCHEDULE 13G", "SCHEDULE 13D/A", "SCHEDULE 13G/A", "DEF 14A", "S-1", "S-3", "424B4"}

func filingsHandler(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, c *Client) {
	ctx := r.Context()
	var kind, ticker, mic string
	var meta map[string]any
	err := pool.QueryRow(ctx, `select kind, upper(coalesce(identifier, symbol, '')), coalesce(chain, ''), meta from subjects where id = $1`, r.PathValue("id")).
		Scan(&kind, &ticker, &mic, &meta)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if kind != "stock" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "filings are read for stocks only"})
		return
	}
	v := FilingsView{SubjectID: r.PathValue("id"), Ticker: ticker, Filings: []Filing{}}
	v.fill(mic, meta)
	if v.CIK == "" {
		id, err := c.Resolve(ctx, ticker)
		if err != nil {
			v.Error = "The company's SEC record was not found: " + err.Error()
			writeJSON(w, http.StatusOK, v)
			return
		}
		_ = Write(ctx, pool, v.SubjectID, id)
		v.fill(id.MIC, id.Meta(time.Now()))
	}
	v.EdgarURL = "https://www.sec.gov/edgar/browse/?CIK=" + v.CIK
	n := 12
	fs, err := c.Filings(ctx, v.CIK, FilingForms, n)
	if err != nil {
		v.Error = "SEC EDGAR did not answer: " + err.Error()
	} else {
		v.Filings = fs
	}
	writeJSON(w, http.StatusOK, v)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
