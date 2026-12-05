package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// WithLedger attaches the reconciliation service the money routes use.
func (s *Server) WithLedger(svc *ledger.Service) *Server {
	s.ledger = svc
	return s
}

func (s *Server) ledgerService() *ledger.Service {
	if s.ledger == nil {
		s.ledger = ledger.NewService(s.pool)
	}
	return s.ledger
}

func (s *Server) ledgerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/money/home", s.moneyHome)
	mux.HandleFunc("GET /api/money/summary", s.moneySummary)
	mux.HandleFunc("GET /api/money/ledger", s.moneyLedger)
	mux.HandleFunc("GET /api/money/reconciliation", s.moneyReconciliation)
	mux.HandleFunc("POST /api/money/reports", s.moneyReport)
	mux.HandleFunc("POST /api/money/reconcile", s.moneyReconcile)
	mux.HandleFunc("POST /api/money/price_unpriced", s.moneyPriceUnpriced)
	mux.HandleFunc("POST /api/money/audit", s.moneyAudit)
	mux.HandleFunc("GET /api/runs/{id}/ledger", s.runLedger)
	mux.HandleFunc("GET /api/prices/current", s.pricesCurrent)
	mux.HandleFunc("GET /api/prices/{version}", s.pricesVersion)
	mux.HandleFunc("GET /api/spend", s.spend)
}

// window reads ?from and ?to as UTC dates; the defaults are the last
// days days ending today.
func window(r *http.Request, days int) (string, string) {
	now := time.Now().UTC()
	to := r.URL.Query().Get("to")
	from := r.URL.Query().Get("from")
	if to == "" {
		to = ledger.Today(now)
	}
	if from == "" {
		from = ledger.Today(now.Add(-time.Duration(days-1) * 24 * time.Hour))
	}
	return from, to
}

// moneyApp reads ?app= on the money routes: research by default, meme or
// all; false when it answered 400.
func moneyApp(w http.ResponseWriter, r *http.Request) (string, bool) {
	app, err := events.ParseApp(r.URL.Query().Get("app"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return app, true
}

func (s *Server) moneyHome(w http.ResponseWriter, r *http.Request) {
	app, ok := moneyApp(w, r)
	if !ok {
		return
	}
	out, err := ledger.HomeNumbersApp(r.Context(), s.pool, time.Now(), app)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) moneySummary(w http.ResponseWriter, r *http.Request) {
	app, ok := moneyApp(w, r)
	if !ok {
		return
	}
	from, to := window(r, 1)
	out, err := ledger.SummaryApp(r.Context(), s.pool, from, to, app)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) moneyLedger(w http.ResponseWriter, r *http.Request) {
	app, ok := moneyApp(w, r)
	if !ok {
		return
	}
	from, to := window(r, 14)
	groupBy := strings.Split(r.URL.Query().Get("group_by"), ",")
	rows, err := ledger.GroupedApp(r.Context(), s.pool, from, to, groupBy, app)
	if err != nil {
		if strings.HasPrefix(err.Error(), "unknown group_by") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "app": app, "group_by": groupBy, "rows": rows})
}

func (s *Server) reconciliationRows(r *http.Request, from, to string) ([]ledger.ReconRow, error) {
	svc := s.ledgerService()
	return ledger.Reconciliation(r.Context(), s.pool, from, to, time.Now(), svc.MethodFor)
}

func (s *Server) moneyReconciliation(w http.ResponseWriter, r *http.Request) {
	from, to := window(r, 7)
	rows, err := s.reconciliationRows(r, from, to)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	svc := s.ledgerService()
	stale := map[string]any{}
	for _, p := range []string{"anthropic", "deepseek"} {
		if t := svc.LastFailure(p); t != nil {
			stale[p] = t.UTC().Format(time.RFC3339)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "rows": rows, "last_failure": stale,
		"methods": map[string]string{"anthropic": svc.MethodFor("anthropic"), "deepseek": svc.MethodFor("deepseek"), "google": svc.MethodFor("google")}})
}

func (s *Server) moneyReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider string `json:"provider"`
		DayUTC   string `json:"day_utc"`
		Reported string `json:"reported"`
		Currency string `json:"currency"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Provider == "" || in.DayUTC == "" || in.Reported == "" {
		writeErr(w, http.StatusBadRequest, "body must be {provider, day_utc, reported: decimal string, currency?}")
		return
	}
	if in.Provider != "anthropic" && in.Provider != "deepseek" && in.Provider != "google" {
		writeErr(w, http.StatusBadRequest, "provider must be anthropic, deepseek or google")
		return
	}
	if _, err := time.Parse("2006-01-02", in.DayUTC); err != nil {
		writeErr(w, http.StatusBadRequest, "day_utc must be YYYY-MM-DD")
		return
	}
	amount, err := decimal.NewFromString(in.Reported)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "reported must be a decimal string")
		return
	}
	if err := ledger.ManualReport(r.Context(), s.pool, in.Provider, in.DayUTC, amount, strings.ToUpper(in.Currency)); err != nil {
		writeDBErr(w, err)
		return
	}
	rows, err := s.reconciliationRows(r, in.DayUTC, in.DayUTC)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"stored": true, "rows": rows})
}

func (s *Server) moneyReconcile(w http.ResponseWriter, r *http.Request) {
	svc := s.ledgerService()
	errs := svc.ReconcileNow(r.Context())
	today := ledger.Today(time.Now())
	rows, err := s.reconciliationRows(r, today, today)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	svc.Inbox(r.Context(), rows)
	if errs == nil {
		errs = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "errors": errs})
}

func (s *Server) moneyPriceUnpriced(w http.ResponseWriter, r *http.Request) {
	table := ledger.InForce(r.Context(), s.pool)
	if v := r.URL.Query().Get("version"); v != "" {
		t, ok := ledger.Lookup(r.Context(), s.pool, v)
		if !ok {
			writeErr(w, http.StatusNotFound, "no price table "+v)
			return
		}
		table = t
	}
	visited, priced, err := ledger.PriceUnpriced(r.Context(), s.pool, table)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": table.Version, "visited": visited, "priced": priced})
}

func (s *Server) moneyAudit(w http.ResponseWriter, r *http.Request) {
	drifts, err := ledger.Audit(r.Context(), s.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	if drifts == nil {
		drifts = []ledger.Drift{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"drifts": drifts})
}

func (s *Server) runLedger(w http.ResponseWriter, r *http.Request) {
	rows, err := ledger.RunRows(r.Context(), s.pool, r.PathValue("id"))
	if err != nil {
		writeDBErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	total := decimal.Zero
	priced := 0
	for _, row := range rows {
		out = append(out, row.JSON())
		if row.CostUSD != nil {
			total = total.Add(*row.CostUSD)
			priced++
		}
	}
	var cost *string
	if priced > 0 {
		c := ledger.Money(total)
		cost = &c
	}
	writeJSON(w, http.StatusOK, map[string]any{"run_id": r.PathValue("id"), "rows": out, "cost_usd": cost, "calls": len(rows), "unpriced_calls": len(rows) - priced})
}

func (s *Server) pricesCurrent(w http.ResponseWriter, r *http.Request) {
	t := ledger.InForce(r.Context(), s.pool)
	if t == nil {
		writeErr(w, http.StatusNotFound, "no price table")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) pricesVersion(w http.ResponseWriter, r *http.Request) {
	t, ok := ledger.Lookup(r.Context(), s.pool, r.PathValue("version"))
	if !ok {
		writeErr(w, http.StatusNotFound, "no price table "+r.PathValue("version")+"; versions: "+strings.Join(ledger.Versions(), ", ")+", or db-<id> for a database version")
		return
	}
	writeJSON(w, http.StatusOK, t)
}
