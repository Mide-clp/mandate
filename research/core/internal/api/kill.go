package api

// The kill switch: POST /api/kill stops Mandate and POST /api/resume
// starts it again (forms skill rung K and the resume dialog); GET
// /api/confirm/{action} returns the sentence inputs each dialog names, so
// the dialog and the Money screen read the same ledger figure. PUT
// /api/settings/kill_switch keeps working and narrates the same rows.
//
// The kill switch also halts trading: the promoter and the trader read it
// beside trading_halt (core/internal/trading.ReadHalt). Stop and resume need
// no confirm token, so the emergency path stays one call. The trading
// confirms (halt, budget, live) are served here too and issue a token the
// trading commits require (core/internal/trading/confirm).

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/trading"
	"github.com/mide-clp/mandate/research/platform/go/confirm"
	pcontrols "github.com/mide-clp/mandate/research/platform/go/controls"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// confirms is the process's confirm token store, shared by GET
// /api/confirm/{halt,budget,live} and the trading commits that redeem the
// tokens (trading.RegisterRoutes in server.go).
var confirms = confirm.New(confirm.TTL)

func (s *Server) killRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/kill", s.kill)
	mux.HandleFunc("POST /api/resume", s.resume)
	mux.HandleFunc("GET /api/confirm/{action}", s.confirm)
}

// killBody is the response of both commits: the switch, when it changed,
// and the counts the bar sentence and the paused banner print.
type killBody struct {
	KillSwitch  bool      `json:"kill_switch"`
	At          time.Time `json:"at"`
	Changed     bool      `json:"changed"`
	Running     int       `json:"running"`
	Queued      int       `json:"queued"`
	WhenStopped string    `json:"when_stopped"`
}

// whenStopped is the Tune setting "Running jobs when stopped": abort (the
// worker cancels a running job at its next turn) or finish.
func (s *Server) whenStopped(ctx context.Context) string {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `select value from settings where key = 'running_jobs_when_stopped'`).Scan(&raw); err == nil {
		var v string
		if json.Unmarshal(raw, &v) == nil && (v == "abort" || v == "finish") {
			return v
		}
	}
	return "abort"
}

func (s *Server) jobCounts(ctx context.Context) (running, queued int) {
	_ = s.pool.QueryRow(ctx, `select count(*) filter (where status = 'running'), count(*) filter (where status = 'queued') from jobs`).Scan(&running, &queued)
	return running, queued
}

// setKill writes the switch and, when it changed, narrates it: "You stopped
// everything (1 running cancelled, 2 queued dropped)" or "You resumed the
// Mandate (2 queued)".
func (s *Server) setKill(ctx context.Context, on bool) (killBody, error) {
	was := s.killState(ctx)
	if err := pcontrols.SetKill(ctx, s.pool, on); err != nil {
		return killBody{}, err
	}
	running, queued := s.jobCounts(ctx)
	out := killBody{KillSwitch: on, At: time.Now().UTC(), Changed: was != on, Running: running, Queued: queued, WhenStopped: s.whenStopped(ctx)}
	if out.Changed {
		s.emitKill(ctx, on, running, queued)
	}
	return out, nil
}

func (s *Server) emitKill(ctx context.Context, on bool, running, queued int) {
	payload := map[string]any{"value": on, "actor": "console", "running": running, "queued": queued}
	verb := events.Resumed
	if on {
		verb = events.Stopped
		if home, err := ledger.HomeNumbers(ctx, s.pool, time.Now()); err == nil {
			payload["spent_usd"] = home.SpentToday
		}
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, verb, "kill_switch", "settings", "kill_switch", payload)
}

func (s *Server) kill(w http.ResponseWriter, r *http.Request) {
	out, err := s.setKill(r.Context(), true)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// resume lifts the kill switch behind the platform's own confirm: the token GET /api/confirm/platform.resume (or the resume dialog's
// GET /api/confirm/resume) issued, sent as X-Confirm-Token or as
// {"confirm": token}. Stopping stays one call.
func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	tok := r.Header.Get(confirm.Header)
	if tok == "" {
		var in struct {
			Confirm string `json:"confirm"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in)
		tok = in.Confirm
	}
	if err := confirms.Redeem(tok, ConfirmResume, ""); err != nil {
		code := http.StatusPreconditionRequired
		if !errors.Is(err, confirm.ErrMissing) {
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"error": "resuming needs the platform.resume confirm: " + err.Error(), "confirm": ConfirmResume})
		return
	}
	out, err := s.setKill(r.Context(), false)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// confirmJob is one job a dialog names.
type confirmJob struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Subject   string     `json:"subject"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	SpentUSD  *string    `json:"spent_usd"`
	Spent     string     `json:"spent"`
}

func (s *Server) confirmJobs(ctx context.Context, status string, limit int) ([]confirmJob, decimal.Decimal, error) {
	rows, err := s.pool.Query(ctx, `select j.id::text, j.kind, coalesce(j.subject->>'name', j.subject->>'identifier', j.subject->>'ticker', 'n/a'),
		j.started_at, j.created_at,
		(select sum(l.cost_usd)::text from cost_ledger l where l.job_id = j.id or l.run_id in (select id from runs where job_id = j.id))
		from jobs j where j.status = $1 order by coalesce(j.started_at, j.created_at) limit $2`, status, limit)
	if err != nil {
		return nil, decimal.Zero, err
	}
	defer rows.Close()
	out := []confirmJob{}
	total := decimal.Zero
	for rows.Next() {
		var j confirmJob
		var spent *string
		if err := rows.Scan(&j.ID, &j.Kind, &j.Subject, &j.StartedAt, &j.CreatedAt, &spent); err != nil {
			return nil, decimal.Zero, err
		}
		j.Spent = "n/a"
		if spent != nil {
			d, _ := decimal.NewFromString(*spent)
			m := ledger.Money(d)
			j.SpentUSD, j.Spent = &m, ledger.FormatUSD(d)
			total = total.Add(d)
		}
		out = append(out, j)
	}
	return out, total, rows.Err()
}

// confirm returns a dialog's sentence inputs and its copy, keyed by the
// forms skill's data-dialog key: stop and resume for the kill switch, and
// halt, budget and live for trading, which also carry the confirm token.
func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	action := r.PathValue("action")
	switch action {
	case confirm.Halt, confirm.Budget, confirm.Live:
		var out map[string]any
		var err error
		switch action {
		case confirm.Halt:
			out, err = trading.ConfirmHalt(ctx, s.pool, confirms)
		case confirm.Budget:
			out, err = trading.ConfirmBudget(ctx, s.pool, confirms, r.URL.Query())
		default:
			out, err = trading.ConfirmLive(ctx, s.pool, confirms)
		}
		if errors.Is(err, trading.ErrBadConfirm) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			writeDBErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, out)
		return
	case ConfirmMemeBudget:
		s.confirmMemeBudget(w, r)
		return
	case ConfirmResume:
		action = "resume"
	case "stop", "resume":
	default:
		if strings.HasPrefix(action, "meme.") {
			// meme-core's own confirms (meme.halt_off, meme.live): its tokens
			// live in its process, so the desk issues and redeems them. meme-core
			// issues them on the bearer only, and a GET skips the platform's
			// write check, so the proxy would send it on bare: the console's
			// session got a 401. A confirm token is the first half of a write, so
			// it is checked as one here (the bearer, or a live session from the
			// console's own page) and then sent on with the operator's bearer.
			s.memeConfirmProxy().ServeHTTP(w, r)
			return
		}
		writeErr(w, http.StatusNotFound, "no confirm inputs for "+action+"; served: stop, resume, platform.resume, halt, budget, live, meme.budget, and meme-core's meme.*")
		return
	}
	home, err := ledger.HomeNumbers(ctx, s.pool, time.Now())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	spent, _ := decimal.NewFromString(home.SpentToday)
	budget, _ := decimal.NewFromString(home.BudgetToday)
	spentF, _ := spent.Float64()
	running, runningSpend, err := s.confirmJobs(ctx, "running", 20)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	queued, _, err := s.confirmJobs(ctx, "queued", 50)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	nRunning, nQueued := s.jobCounts(ctx)
	out := map[string]any{
		"action": action, "kill_switch": s.killState(ctx), "when_stopped": s.whenStopped(ctx),
		"running": nRunning, "queued": nQueued, "running_jobs": running, "queued_jobs": queued,
		"spent_today": home.SpentToday, "spent_today_text": ledger.FormatUSD(spent),
		"budget_today": home.BudgetToday, "budget_today_text": ledger.FormatUSD(budget),
		"estimated": home.Estimated, "unpriced_calls_today": home.UnpricedCallsToday,
	}
	if action == "stop" {
		rs, _ := runningSpend.Float64()
		out["running_spend"] = ledger.Money(runningSpend)
		out["running_spend_text"] = ledger.FormatUSD(runningSpend)
		out["kind"], out["title"], out["back_out"], out["confirm"] = "STOP EVERYTHING", "Stop everything now?", "Keep running", "Stop everything"
		out["body"] = narrate.StopBody(nRunning, nQueued, rs, spentF)
	} else {
		remaining := decimal.Max(decimal.Zero, budget.Sub(spent))
		remF, _ := remaining.Float64()
		perJob := s.averageJobCost(ctx)
		fits := nQueued
		if perJob > 0 {
			fits = int(math.Floor(remF / perJob))
		}
		estimate := perJob * float64(nQueued)
		out["estimate"], out["estimate_text"] = nil, "n/a"
		if perJob > 0 {
			out["estimate"] = ledger.Money(decimal.NewFromFloat(estimate))
			out["estimate_text"] = narrate.FormatUSD(estimate)
		} else {
			estimate = -1
		}
		out["daily_remaining"] = ledger.Money(remaining)
		out["daily_remaining_text"] = ledger.FormatUSD(remaining)
		out["kind"], out["title"], out["back_out"], out["confirm"] = "RESUME", "Resume everything?", "Keep paused", "Resume"
		tok, exp := confirms.Issue(ConfirmResume, "")
		out["token"], out["expires_at"] = tok, exp.UTC()
		w.Header().Set("Cache-Control", "no-store")
		out["body"] = narrate.ResumeBody(nQueued, estimate, remF, fits)
	}
	writeJSON(w, http.StatusOK, out)
}
