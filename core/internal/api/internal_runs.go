package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
)

// runs holds what the investigation routes need.
type runs struct {
	s       *Server
	station *station.Station
	tools   *station.Tools
}

// UseRuns adds the investigation routes (public and internal) and starts
// the station loop, which opens a run for each new breach every
// tickEvery. Call it before Handler.
func UseRuns(ctx context.Context, s *Server, tickEvery time.Duration) *station.Station {
	st := &station.Station{Store: s.Store, Now: s.Now}
	rr := &runs{s: s, station: st}
	if s.Runner != nil {
		rr.tools = &station.Tools{Store: s.Store, CG: s.Runner.CG}
	}
	s.AddPublic(rr.public)
	s.AddInternal(rr.internal)
	if tickEvery > 0 {
		loops.Go(ctx, "station", func(ctx context.Context) {
			t := time.NewTicker(tickEvery)
			defer t.Stop()
			for {
				if _, err := st.Tick(ctx); err != nil {
					log.Printf("station: %v", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		})
	}
	return st
}

func (rr *runs) internal(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/runs/claim", rr.claim)
	mux.HandleFunc("POST /internal/sessions/{id}/start", rr.sessionStart)
	mux.HandleFunc("POST /internal/sessions/{id}/heartbeat", rr.sessionHeartbeat)
	mux.HandleFunc("POST /internal/sessions/{id}/finish", rr.sessionFinish)
	mux.HandleFunc("POST /internal/tool_calls", rr.toolCallBegin)
	mux.HandleFunc("POST /internal/tool_calls/{id}", rr.toolCallEnd)
	mux.HandleFunc("POST /internal/runs/{id}/claims", rr.postClaims)
	mux.HandleFunc("POST /internal/runs/{id}/attacks", rr.postAttacks)
	mux.HandleFunc("POST /internal/runs/{id}/memo", rr.postMemo)
	mux.HandleFunc("POST /internal/costs", rr.postCost)
	mux.HandleFunc("GET /internal/controls", rr.controls)
	mux.HandleFunc("POST /internal/tools/{name}", rr.tool)
}

// runsDecode reads an internal body leniently (the worker may send fields the
// route ignores) and requires its team_id.
func runsDecode(w http.ResponseWriter, r *http.Request, v any) (int64, bool) {
	raw, err := runsReadAll(r)
	if err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "The body could not be read.")
		return 0, false
	}
	var t struct {
		TeamID *int64 `json:"team_id"`
	}
	if err := json.Unmarshal(raw, &t); err != nil || t.TeamID == nil || *t.TeamID <= 0 {
		problem(w, http.StatusBadRequest, "no_team", "Every internal write names its team_id.")
		return 0, false
	}
	if v != nil {
		if err := json.Unmarshal(raw, v); err != nil {
			problem(w, http.StatusBadRequest, "bad_body", "The body is not the expected JSON.")
			return 0, false
		}
	}
	return *t.TeamID, true
}

func runsReadAll(r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(nil, r.Body, 2<<20))
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "bad_id", "The id is a number.")
		return 0, false
	}
	return id, true
}

// teamRun loads a run and checks it belongs to the team.
func (rr *runs) teamRun(w http.ResponseWriter, r *http.Request, teamID, runID int64) (store.RunRow, bool) {
	run, err := rr.s.Store.Run(r.Context(), teamID, runID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			problem(w, http.StatusNotFound, "not_found", "There is no such investigation for this team.")
			return run, false
		}
		internalError(w, err)
		return run, false
	}
	return run, true
}

func (rr *runs) claim(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if rr.s.Store.ServicePaused(ctx, "kill_switch") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	run, err := rr.s.Store.ClaimRun(ctx, station.StaleAfter, func(teamID int64) bool {
		h, _ := rr.s.Store.Halted(ctx, teamID, "investigate")
		return h
	})
	if err != nil {
		internalError(w, err)
		return
	}
	if run == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	line, err := rr.s.Store.LineByID(ctx, run.TeamID, run.LineID)
	if err != nil {
		internalError(w, err)
		return
	}
	sess, err := rr.s.Store.Sessions(ctx, run.TeamID, run.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	mint, symbol := "", ""
	if plans, err := rr.s.Store.Plans(ctx, run.TeamID, run.ID); err == nil && len(plans) > 0 {
		mint, symbol = plans[0].SellMint, plans[0].SellSymbol
	}
	type sessOut struct {
		ID     int64           `json:"id"`
		Role   string          `json:"role"`
		Status string          `json:"status"`
		Output json.RawMessage `json:"output"`
	}
	var ss []sessOut
	for _, x := range sess {
		ss = append(ss, sessOut{x.ID, x.Role, x.Status, x.Output})
	}
	_, _ = rr.s.Store.Emit(ctx, run.TeamID, "run_changed", fmt.Sprintf("run:%d", run.ID), fmt.Sprintf("Mandate is looking into %s. It checks the price, how easily the token can be sold and who holds it.", reading.Quoted(line.Metric)))
	writeJSON(w, http.StatusOK, map[string]any{
		"team_id": run.TeamID,
		"run": map[string]any{"id": run.ID, "team_id": run.TeamID, "breach_id": run.BreachID, "line_number": line.Number,
			"line_sentence": clauseSentence(line.Sentence, line.Metric, line.Op, line.Threshold, line.Unit), "metric": line.Metric,
			"mint": nilIfEmpty(mint), "symbol": nilIfEmpty(symbol), "model_policy": nil, "attempt": run.Attempt},
		"sessions": ss,
	})
}

// teamSession checks a session belongs to the team.
func (rr *runs) teamSession(w http.ResponseWriter, r *http.Request, teamID int64) (int64, int64, bool) {
	sid, ok := pathID(w, r)
	if !ok {
		return 0, 0, false
	}
	t, runID, _, err := rr.s.Store.SessionOwner(r.Context(), sid)
	if err != nil || t != teamID {
		problem(w, http.StatusNotFound, "not_found", "There is no such session for this team.")
		return 0, 0, false
	}
	return sid, runID, true
}

func (rr *runs) sessionStart(w http.ResponseWriter, r *http.Request) {
	team, ok := runsDecode(w, r, nil)
	if !ok {
		return
	}
	sid, _, ok := rr.teamSession(w, r, team)
	if !ok {
		return
	}
	if h, why := rr.s.Store.Halted(r.Context(), team, "investigate"); h {
		problem(w, http.StatusConflict, "paused", why)
		return
	}
	if err := rr.s.Store.StartSession(r.Context(), team, sid); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (rr *runs) sessionHeartbeat(w http.ResponseWriter, r *http.Request) {
	team, ok := runsDecode(w, r, nil)
	if !ok {
		return
	}
	sid, _, ok := rr.teamSession(w, r, team)
	if !ok {
		return
	}
	if err := rr.s.Store.HeartbeatSession(r.Context(), team, sid); err != nil {
		internalError(w, err)
		return
	}
	h, _ := rr.s.Store.Halted(r.Context(), team, "investigate")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stop": h})
}

func (rr *runs) sessionFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status  string          `json:"status"`
		Output  json.RawMessage `json:"output"`
		Turns   int             `json:"turns"`
		CostUSD float64         `json:"cost_usd"`
		Model   string          `json:"model"`
		Error   *string         `json:"error"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	sid, runID, ok := rr.teamSession(w, r, team)
	if !ok {
		return
	}
	switch in.Status {
	case "done", "failed", "interrupted":
	default:
		problem(w, http.StatusBadRequest, "bad_status", "A session ends done, failed or interrupted.")
		return
	}
	e := ""
	if in.Error != nil {
		e = *in.Error
	}
	if err := rr.s.Store.FinishSession(r.Context(), team, sid, store.SessionFinish{Status: in.Status, Output: in.Output, Turns: in.Turns,
		CostUSD: in.CostUSD, Model: in.Model, Error: e}); err != nil {
		internalError(w, err)
		return
	}
	// A run whose memo session failed, with no memo stored, has failed.
	if in.Status != "done" {
		if run, err := rr.s.Store.Run(r.Context(), team, runID); err == nil && run.Status == "running" {
			sess, _ := rr.s.Store.Sessions(r.Context(), team, runID)
			for _, x := range sess {
				if x.ID == sid && x.Role == "memo" && in.Status == "failed" {
					_ = rr.s.Store.SetRunStatus(r.Context(), team, runID, "failed", "")
					if run.BreachID != nil {
						_ = rr.s.Store.SetBreachStation(r.Context(), team, *run.BreachID, "breached", "failed", "failed")
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type runsRefs struct {
	RunID     *int64 `json:"run_id"`
	SessionID *int64 `json:"session_id"`
	ReviewID  *int64 `json:"review_id"`
}

// checkRefs confirms the run, session or review belongs to the team.
func (rr *runs) checkRefs(w http.ResponseWriter, r *http.Request, team int64, x runsRefs) bool {
	ctx := r.Context()
	switch {
	case x.RunID != nil:
		if _, ok := rr.teamRun(w, r, team, *x.RunID); !ok {
			return false
		}
		if x.SessionID != nil {
			t, run, _, err := rr.s.Store.SessionOwner(ctx, *x.SessionID)
			if err != nil || t != team || run != *x.RunID {
				problem(w, http.StatusNotFound, "not_found", "There is no such session in this investigation.")
				return false
			}
		}
		return true
	case x.ReviewID != nil:
		var t int64
		if err := rr.s.Store.Pool.QueryRow(ctx, `select team_id from mandate.review where id = $1`, *x.ReviewID).Scan(&t); err != nil || t != team {
			problem(w, http.StatusNotFound, "not_found", "There is no such review for this team.")
			return false
		}
		return true
	}
	problem(w, http.StatusBadRequest, "no_ref", "Name the run_id (with session_id) or the review_id.")
	return false
}

func (rr *runs) toolCallBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		runsRefs
		Seq   int             `json:"seq"`
		Tool  string          `json:"tool"`
		Input json.RawMessage `json:"input"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok || !rr.checkRefs(w, r, team, in.runsRefs) {
		return
	}
	var refused any
	if h, why := rr.s.Store.Halted(r.Context(), team, "investigate"); h && in.ReviewID == nil {
		refused = why
	}
	id, err := rr.s.Store.BeginToolCall(r.Context(), team, in.RunID, in.SessionID, in.ReviewID, in.Seq, in.Tool, in.Input)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "refused": refused})
}

func (rr *runs) toolCallEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OK            bool    `json:"ok"`
		ResultExcerpt string  `json:"result_excerpt"`
		FactIDs       []int64 `json:"fact_ids"`
		MS            *int    `json:"ms"`
		RefusedReason *string `json:"refused_reason"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	refused := ""
	if in.RefusedReason != nil {
		refused = *in.RefusedReason
	}
	if err := rr.s.Store.EndToolCall(r.Context(), team, id, in.OK, in.ResultExcerpt, in.FactIDs, in.MS, refused); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			problem(w, http.StatusNotFound, "not_found", "There is no such step for this team.")
			return
		}
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var runsClaimKinds = map[string]bool{"price": true, "depth": true, "holders": true, "flow": true, "context": true}

func (rr *runs) postClaims(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SessionID *int64          `json:"session_id"`
		Claims    []store.ClaimIn `json:"claims"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	runID, ok := pathID(w, r)
	if !ok || !rr.checkRefs(w, r, team, runsRefs{RunID: &runID, SessionID: in.SessionID}) {
		return
	}
	allowed, err := rr.s.Store.RunFactIDs(r.Context(), team, runID)
	if err != nil {
		internalError(w, err)
		return
	}
	kept := []int64{}
	dropped := 0
	for _, c := range in.Claims {
		c.Text = strings.TrimSpace(c.Text)
		if c.Text == "" || !runsClaimKinds[c.Kind] {
			dropped++
			continue
		}
		status := "kept"
		if len(c.FactIDs) == 0 {
			status = "dropped_unknown_fact"
		}
		for _, id := range c.FactIDs {
			if !allowed[id] {
				status = "dropped_unknown_fact"
			}
		}
		id, err := rr.s.Store.AddClaim(r.Context(), team, runID, in.SessionID, c, status)
		if err != nil {
			internalError(w, err)
			return
		}
		if status == "kept" {
			kept = append(kept, id)
		} else {
			dropped++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"kept": kept, "dropped": dropped})
}

func (rr *runs) postAttacks(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Attacks []store.AttackRow `json:"attacks"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	runID, ok := pathID(w, r)
	if !ok || !rr.checkRefs(w, r, team, runsRefs{RunID: &runID}) {
		return
	}
	allowed, err := rr.s.Store.RunFactIDs(r.Context(), team, runID)
	if err != nil {
		internalError(w, err)
		return
	}
	kept := []int64{}
	dropped := 0
	for _, a := range in.Attacks {
		good := a.Verdict == "refuted" || a.Verdict == "weakened" || a.Verdict == "unverifiable"
		for _, id := range a.FactIDs {
			if !allowed[id] {
				good = false
			}
		}
		if !good || strings.TrimSpace(a.Reason) == "" {
			dropped++
			continue
		}
		id, err := rr.s.Store.AddAttack(r.Context(), team, runID, a)
		if errors.Is(err, store.ErrNotFound) {
			dropped++
			continue
		}
		if err != nil {
			internalError(w, err)
			return
		}
		kept = append(kept, id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"kept": kept, "dropped": dropped})
}

func (rr *runs) postMemo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Memo station.MemoIn `json:"memo"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	runID, ok := pathID(w, r)
	if !ok || !rr.checkRefs(w, r, team, runsRefs{RunID: &runID}) {
		return
	}
	out, err := rr.station.Memo(r.Context(), team, runID, in.Memo)
	if errors.Is(err, station.ErrNotRunning) {
		problem(w, http.StatusConflict, "not_running", err.Error())
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (rr *runs) postCost(w http.ResponseWriter, r *http.Request) {
	var in struct {
		runsRefs
		DraftID   *int64  `json:"draft_id"`
		CaseRunID *int64  `json:"case_run_id"`
		CaseID    *int64  `json:"case_id"`
		Role      string  `json:"role"`
		Model     string  `json:"model"`
		TokensIn  int     `json:"tokens_in"`
		TokensOut int     `json:"tokens_out"`
		USD       float64 `json:"usd"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok {
		return
	}
	if in.USD < 0 || in.USD > 100 || in.Role == "" {
		problem(w, http.StatusBadRequest, "bad_cost", "A cost names its role and is from $0 to $100.")
		return
	}
	if in.RunID != nil || in.ReviewID != nil {
		if !rr.checkRefs(w, r, team, in.runsRefs) {
			return
		}
	}
	if err := rr.s.Store.AddCost(r.Context(), team, store.CostIn{RunID: in.RunID, SessionID: in.SessionID, ReviewID: in.ReviewID,
		DraftID: in.DraftID, CaseRunID: in.CaseRunID, CaseID: in.CaseID, Role: in.Role, Model: in.Model,
		TokensIn: in.TokensIn, TokensOut: in.TokensOut, USD: in.USD}); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (rr *runs) controls(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	killed := rr.s.Store.ServicePaused(ctx, "kill_switch")
	tid := r.URL.Query().Get("team_id")
	if tid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"killed": killed, "investigate_paused": rr.s.Store.ServicePaused(ctx, "pause_investigate"), "budget_left_usd": nil})
		return
	}
	team, err := strconv.ParseInt(tid, 10, 64)
	if err != nil || team <= 0 {
		problem(w, http.StatusBadRequest, "bad_team", "team_id is a number.")
		return
	}
	if _, err := rr.s.Store.Team(ctx, team); err != nil {
		problem(w, http.StatusNotFound, "not_found", "There is no such team.")
		return
	}
	killed = killed || rr.s.Store.Bool(ctx, team, "kill_switch")
	paused, _ := rr.s.Store.Halted(ctx, team, "investigate")
	var daily float64
	_, _, _ = rr.s.Store.Setting(ctx, team, "daily_ai_usd", &daily)
	spent, _ := rr.s.Store.SpentTodayUSD(ctx, team)
	left := daily - spent
	if left < 0 {
		left = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{"killed": killed, "investigate_paused": paused, "budget_left_usd": left})
}

func (rr *runs) tool(w http.ResponseWriter, r *http.Request) {
	var in struct {
		runsRefs
		Args map[string]any `json:"args"`
	}
	team, ok := runsDecode(w, r, &in)
	if !ok || !rr.checkRefs(w, r, team, in.runsRefs) {
		return
	}
	if rr.tools == nil {
		problem(w, http.StatusServiceUnavailable, "no_tools", "The tools are not available.")
		return
	}
	name := r.PathValue("name")
	if !runsHas(station.ToolNames, name) {
		problem(w, http.StatusNotFound, "no_tool", fmt.Sprintf("There is no tool called %q.", name))
		return
	}
	if in.RunID != nil {
		if h, why := rr.s.Store.Halted(r.Context(), team, "investigate"); h {
			problem(w, http.StatusConflict, "paused", why)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, err := rr.tools.Call(ctx, station.Scope{TeamID: team, RunID: in.RunID, ReviewID: in.ReviewID}, name, in.Args)
	_ = rr.s.Store.AddUsage(r.Context(), team, 1, 0, 0)
	if err != nil {
		if station.IsRefused(err) {
			problem(w, http.StatusUnprocessableEntity, "refused", err.Error())
			return
		}
		problem(w, http.StatusBadGateway, "source", "The data source did not answer: "+runsRedact(err))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func runsHas(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// runsRedact keeps an upstream error's words short and free of URLs.
func runsRedact(err error) string {
	s := err.Error()
	if i := strings.Index(s, "http"); i >= 0 {
		s = s[:i] + "(address withheld)"
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
