package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/longtail-platform/go/events"
)

// Service holds the provider keys and the clients the reconciliation
// methods use. An empty AdminKey makes Anthropic a manual provider: the
// word automatic never appears for it.
type Service struct {
	Pool         *pgxpool.Pool
	AdminKey     string
	DeepSeekKey  string
	HTTP         *http.Client
	AnthropicURL string
	DeepSeekURL  string
	Now          func() time.Time
	mu           sync.Mutex
	lastFailure  map[string]time.Time
}

// NewService reads ANTHROPIC_ADMIN_KEY_FILE and DEEPSEEK_API_KEY_FILE
// (or the bare variables) and builds the service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		Pool:         pool,
		AdminKey:     secret("ANTHROPIC_ADMIN_KEY"),
		DeepSeekKey:  secret("DEEPSEEK_API_KEY"),
		HTTP:         &http.Client{Timeout: 20 * time.Second},
		AnthropicURL: "https://api.anthropic.com",
		DeepSeekURL:  "https://api.deepseek.com",
		Now:          time.Now,
		lastFailure:  map[string]time.Time{},
	}
}

// secret reads <envName>_FILE, then <envName>, trimmed; an empty or missing
// file counts as absent (same rule as clients.SecretValue).
func secret(envName string) string {
	if path := strings.TrimSpace(os.Getenv(envName + "_FILE")); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			if v := strings.TrimSpace(string(b)); v != "" {
				return v
			}
		}
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// MethodFor names the method a provider uses now.
func (s *Service) MethodFor(provider string) string {
	switch provider {
	case "anthropic":
		if s.AdminKey != "" {
			return MethodCostReport
		}
		return MethodManual
	case "deepseek":
		return MethodBalance
	}
	return MethodManual
}

// LastFailure is when an automatic method last failed, for the "Showing
// last-known figures" line.
func (s *Service) LastFailure(provider string) *time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.lastFailure[provider]; ok {
		return &t
	}
	return nil
}

// failed and recovered record the automatic methods' health; the poller
// and the HTTP handlers both touch it.
func (s *Service) failed(provider string) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastFailure == nil {
		s.lastFailure = map[string]time.Time{}
	}
	s.lastFailure[provider] = now
}

func (s *Service) recovered(provider string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.lastFailure, provider)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// FetchAnthropicCostReport asks the Admin API for one UTC day and stores the
// USD sum as a cost_report row. amount is a decimal string in cents.
func (s *Service) FetchAnthropicCostReport(ctx context.Context, day string) error {
	if s.AdminKey == "" {
		return nil
	}
	start, err := time.Parse("2006-01-02", day)
	if err != nil {
		return err
	}
	end := start.Add(24 * time.Hour)
	q := url.Values{}
	q.Set("starting_at", start.UTC().Format("2006-01-02T15:04:05Z"))
	q.Set("ending_at", end.UTC().Format("2006-01-02T15:04:05Z"))
	q.Set("bucket_width", "1d")
	sum := decimal.Zero
	currency := "USD"
	var pages []any
	page := ""
	for i := 0; i < 20; i++ {
		if page != "" {
			q.Set("page", page)
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", s.AnthropicURL+"/v1/organizations/cost_report?"+q.Encode(), nil)
		req.Header.Set("x-api-key", s.AdminKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		resp, err := s.HTTP.Do(req)
		if err != nil {
			s.failed("anthropic")
			return err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			s.failed("anthropic")
			return fmt.Errorf("anthropic cost_report %d: %s", resp.StatusCode, strings.TrimSpace(string(body[:min(len(body), 300)])))
		}
		var out struct {
			Data []struct {
				Results []struct {
					Currency string `json:"currency"`
					Amount   string `json:"amount"`
				} `json:"results"`
			} `json:"data"`
			HasMore  bool   `json:"has_more"`
			NextPage string `json:"next_page"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			s.failed("anthropic")
			return err
		}
		var pageRaw any
		_ = json.Unmarshal(body, &pageRaw)
		pages = append(pages, pageRaw)
		for _, b := range out.Data {
			for _, r := range b.Results {
				cents, err := decimal.NewFromString(r.Amount)
				if err != nil {
					continue
				}
				if r.Currency != "" {
					currency = r.Currency
				}
				sum = sum.Add(cents.Div(decimal.NewFromInt(100)))
			}
		}
		if !out.HasMore || out.NextPage == "" {
			break
		}
		page = out.NextPage
	}
	s.recovered("anthropic")
	return upsertReport(ctx, s.Pool, "anthropic", day, MethodCostReport, sum, currency, s.now().UTC(), map[string]any{"pages": pages})
}

// BalanceSample is one GET /user/balance answer.
type BalanceSample struct {
	Currency string
	Total    decimal.Decimal
	Granted  *decimal.Decimal
	ToppedUp *decimal.Decimal
	At       time.Time
}

// SampleDeepSeekBalance stores one balance sample per currency and then
// recomputes the drift rows the sample touches.
func (s *Service) SampleDeepSeekBalance(ctx context.Context) error {
	if s.DeepSeekKey == "" {
		return nil
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", s.DeepSeekURL+"/user/balance", nil)
	req.Header.Set("Authorization", "Bearer "+s.DeepSeekKey)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		s.failed("deepseek")
		return err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		s.failed("deepseek")
		return fmt.Errorf("deepseek balance %d: %s", resp.StatusCode, strings.TrimSpace(string(body[:min(len(body), 300)])))
	}
	var out struct {
		BalanceInfos []struct {
			Currency        string `json:"currency"`
			TotalBalance    string `json:"total_balance"`
			GrantedBalance  string `json:"granted_balance"`
			ToppedUpBalance string `json:"topped_up_balance"`
		} `json:"balance_infos"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		s.failed("deepseek")
		return err
	}
	now := s.now().UTC()
	for _, b := range out.BalanceInfos {
		total, err := decimal.NewFromString(b.TotalBalance)
		if err != nil {
			continue
		}
		var granted, topped any
		if d, err := decimal.NewFromString(b.GrantedBalance); err == nil {
			granted = d.StringFixed(8)
		}
		if d, err := decimal.NewFromString(b.ToppedUpBalance); err == nil {
			topped = d.StringFixed(8)
		}
		if _, err := s.Pool.Exec(ctx, `insert into provider_balance_samples (provider, sampled_at, currency, total_balance, granted, topped_up)
			values ('deepseek', $1, $2, $3::numeric, $4::numeric, $5::numeric)`, now, b.Currency, total.StringFixed(8), granted, topped); err != nil {
			return err
		}
	}
	s.recovered("deepseek")
	day := Today(now)
	yesterday := Today(now.Add(-24 * time.Hour))
	if err := s.ComputeBalanceDrift(ctx, yesterday); err != nil {
		log.Printf("ledger: drift %s: %v", yesterday, err)
	}
	return s.ComputeBalanceDrift(ctx, day)
}

// ComputeBalanceDrift derives a day's DeepSeek figure: the day's first
// sample minus the next day's first sample (or the newest sample for a
// day still open) plus top-ups recorded on the tape inside the day. Each
// currency gets its own report row; only USD is compared.
func (s *Service) ComputeBalanceDrift(ctx context.Context, day string) error {
	start, err := time.Parse("2006-01-02", day)
	if err != nil {
		return err
	}
	end := start.Add(24 * time.Hour)
	rows, err := s.Pool.Query(ctx, `select distinct currency from provider_balance_samples where provider = 'deepseek'`)
	if err != nil {
		return err
	}
	var currencies []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err == nil {
			currencies = append(currencies, c)
		}
	}
	rows.Close()
	for _, cur := range currencies {
		var firstTotal string
		var firstAt time.Time
		err := s.Pool.QueryRow(ctx, `select total_balance::text, sampled_at from provider_balance_samples
			where provider = 'deepseek' and currency = $1 and sampled_at >= $2 and sampled_at < $3 order by sampled_at limit 1`, cur, start, end).Scan(&firstTotal, &firstAt)
		if err != nil {
			continue // no sample inside the day: nothing to derive
		}
		var lastTotal string
		var lastAt time.Time
		closing := true
		err = s.Pool.QueryRow(ctx, `select total_balance::text, sampled_at from provider_balance_samples
			where provider = 'deepseek' and currency = $1 and sampled_at >= $2 order by sampled_at limit 1`, cur, end).Scan(&lastTotal, &lastAt)
		if err != nil {
			closing = false
			err = s.Pool.QueryRow(ctx, `select total_balance::text, sampled_at from provider_balance_samples
				where provider = 'deepseek' and currency = $1 and sampled_at < $2 order by sampled_at desc limit 1`, cur, end).Scan(&lastTotal, &lastAt)
			if err != nil {
				continue
			}
		}
		if !lastAt.After(firstAt) {
			continue
		}
		first, _ := decimal.NewFromString(firstTotal)
		last, _ := decimal.NewFromString(lastTotal)
		topups := decimal.Zero
		var topupRows []map[string]any
		trows, err := s.Pool.Query(ctx, `select ts, payload from events where verb = 'topped_up' and ts >= $1 and ts < $2
			and (payload->>'provider' is null or lower(payload->>'provider') = 'deepseek')`, start, lastAt)
		if err == nil {
			for trows.Next() {
				var ts time.Time
				var payload []byte
				if err := trows.Scan(&ts, &payload); err != nil {
					continue
				}
				var p map[string]any
				_ = json.Unmarshal(payload, &p)
				if a, ok := p["amount_usd"].(float64); ok {
					topups = topups.Add(decimal.NewFromFloat(a))
					topupRows = append(topupRows, map[string]any{"ts": ts, "amount_usd": a})
				}
			}
			trows.Close()
		}
		reported := first.Sub(last).Add(topups)
		src := map[string]any{"first_sample": map[string]any{"at": firstAt, "total_balance": first.StringFixed(8)},
			"last_sample": map[string]any{"at": lastAt, "total_balance": last.StringFixed(8), "closing": closing},
			"topups":      topupRows, "label": "balance-derived"}
		if err := upsertReport(ctx, s.Pool, "deepseek", day, MethodBalance, reported, cur, lastAt, src); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileNow runs every automatic method once: the Anthropic report for
// today and yesterday when an Admin key exists, and a DeepSeek balance
// sample. Errors are logged and returned joined; the figures already
// stored stay as last-known.
func (s *Service) ReconcileNow(ctx context.Context) []string {
	var errs []string
	now := s.now().UTC()
	if s.AdminKey != "" {
		for _, day := range []string{Today(now), Today(now.Add(-24 * time.Hour))} {
			if err := s.FetchAnthropicCostReport(ctx, day); err != nil {
				errs = append(errs, "anthropic "+day+": "+err.Error())
			}
		}
	}
	if s.DeepSeekKey != "" {
		if err := s.SampleDeepSeekBalance(ctx); err != nil {
			errs = append(errs, "deepseek: "+err.Error())
		}
	}
	for _, e := range errs {
		log.Printf("ledger: reconcile: %s", e)
	}
	return errs
}

// Inbox writes the "Spend mismatch" tape row for an Off by row over the
// inbox threshold, once per (provider, day) per six hours.
func (s *Service) Inbox(ctx context.Context, rows []ReconRow) {
	for _, r := range rows {
		if !r.Inbox || r.Reported == nil {
			continue
		}
		var n int
		_ = s.Pool.QueryRow(ctx, `select count(*) from events where topic = 'spend.mismatch' and entity_id = $1 and ts > now() - interval '6 hours'`,
			r.Provider+"/"+r.DayUTC).Scan(&n)
		if n > 0 {
			continue
		}
		day, _ := time.Parse("2006-01-02", r.DayUTC)
		m, _ := decimal.NewFromString(r.Metered)
		rep, _ := decimal.NewFromString(*r.Reported)
		phrase := fmt.Sprintf("Spend mismatch on %d %s: metered %s, %s reported %s", day.Day(), day.Format("Jan"), FormatUSD(m), events.ProviderName(r.Provider), FormatUSD(rep))
		events.EmitAs(ctx, s.Pool, events.ActorBudget, events.Errored, "spend.mismatch", "money", r.Provider+"/"+r.DayUTC,
			map[string]any{"phrase": phrase, "error": phrase, "provider": r.Provider, "day_utc": r.DayUTC, "metered": r.Metered,
				"reported": *r.Reported, "delta": r.Delta, "subject": "spend"})
	}
}
