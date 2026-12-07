package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/mide-clp/mandate/internal/approval"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
)

func (rr *runs) public(mux *http.ServeMux) {
	s := rr.s
	mux.HandleFunc("GET /api/runs", s.read(rr.list))
	mux.HandleFunc("POST /api/runs", s.write(rr.start))
	mux.HandleFunc("GET /api/runs/{id}", s.read(rr.get))
	mux.HandleFunc("POST /api/runs/{id}/approve", s.write(rr.approve))
	mux.HandleFunc("GET /api/runs/{id}/sessions/{sid}", s.read(rr.session))
	mux.HandleFunc("GET /api/facts", s.read(rr.factsOfStep))
	mux.HandleFunc("GET /api/decisions", s.read(rr.decisions))
}

var runsRoleLabels = map[string]string{"market": "Market checker", "token": "Token checker", "challenger": "Doubter", "memo": "Note writer"}

func runsStamp(r store.RunRow) string {
	switch r.Status {
	case "queued":
		return "queued"
	case "waiting":
		return "waiting"
	case "running":
		return "working"
	case "held":
		return "held"
	case "failed":
		return "failed"
	}
	switch runsDeref(r.Decision) {
	case "propose":
		return "proposed"
	case "decline":
		return "declined"
	case "escalate":
		return "escalated"
	}
	return "done"
}

func runsDeref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func runsScoreTotal(raw json.RawMessage) *float64 {
	if len(raw) == 0 {
		return nil
	}
	var s struct {
		Total *float64 `json:"total"`
	}
	_ = json.Unmarshal(raw, &s)
	return s.Total
}

func (rr *runs) row(r *http.Request, run store.RunRow, line store.Line) map[string]any {
	var proposalID *int64
	if run.BreachID != nil {
		var id int64
		if err := rr.s.Store.Pool.QueryRow(r.Context(), `select id from mandate.proposal where team_id = $1 and breach_id = $2 order by id desc limit 1`,
			run.TeamID, *run.BreachID).Scan(&id); err == nil {
			proposalID = &id
		}
	}
	status := run.Status
	return map[string]any{"id": run.ID, "line_number": line.Number,
		"line_sentence": clauseSentence(line.Sentence, line.Metric, line.Op, line.Threshold, line.Unit),
		"status":        status, "stamp": runsStamp(run), "decision": run.Decision, "started_at": run.StartedAt, "finished_at": run.FinishedAt,
		"cost_usd": run.CostUSD, "score_total": runsScoreTotal(run.Score), "suggestion_id": proposalID, "sentence": station.Signature(run, line)}
}

func (rr *runs) list(w http.ResponseWriter, r *http.Request, c Ctx) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	rs, err := rr.s.Store.Runs(r.Context(), c.Team.ID, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	out := []map[string]any{}
	lines := map[int64]store.Line{}
	for _, run := range rs {
		line, ok := lines[run.LineID]
		if !ok {
			line, _ = rr.s.Store.LineByID(r.Context(), c.Team.ID, run.LineID)
			lines[run.LineID] = line
		}
		out = append(out, rr.row(r, run, line))
	}
	writeJSON(w, http.StatusOK, out)
}

func (rr *runs) runOf(w http.ResponseWriter, r *http.Request, c Ctx) (store.RunRow, store.Line, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusBadRequest, "bad_id", "The address needs the number of a problem Mandate looked into.")
		return store.RunRow{}, store.Line{}, false
	}
	run, err := rr.s.Store.Run(r.Context(), c.Team.ID, id)
	if err != nil {
		internalError(w, err)
		return run, store.Line{}, false
	}
	line, err := rr.s.Store.LineByID(r.Context(), c.Team.ID, run.LineID)
	if err != nil {
		internalError(w, err)
		return run, line, false
	}
	return run, line, true
}

var runsFactToken = regexp.MustCompile(`\{fact:(\d+)\}`)

func (rr *runs) get(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	st := rr.s.Store
	run, line, ok := rr.runOf(w, r, c)
	if !ok {
		return
	}
	out := rr.row(r, run, line)
	sess, err := st.Sessions(ctx, c.Team.ID, run.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	roles := []map[string]any{}
	for _, x := range sess {
		var summary any
		var o struct {
			Summary string `json:"summary"`
		}
		if len(x.Output) > 0 && json.Unmarshal(x.Output, &o) == nil && o.Summary != "" {
			summary = o.Summary
		}
		wall := 0
		if x.StartedAt != nil && x.FinishedAt != nil {
			wall = int(x.FinishedAt.Sub(*x.StartedAt).Seconds())
		}
		roles = append(roles, map[string]any{"session_id": x.ID, "role": x.Role, "label": runsRoleLabels[x.Role], "status": x.Status,
			"model": x.Model, "turns": x.Turns, "max_turns": x.MaxTurns, "wall_seconds": wall, "cost_usd": x.CostUSD,
			"budget_usd": x.BudgetUSD, "summary": summary})
	}
	steps, err := st.ToolCalls(ctx, c.Team.ID, run.ID, nil, 20)
	if err != nil {
		internalError(w, err)
		return
	}
	claims, _ := st.Claims(ctx, c.Team.ID, run.ID)
	attacks, _ := st.Attacks(ctx, c.Team.ID, run.ID)
	plans, _ := st.Plans(ctx, c.Team.ID, run.ID)
	gate, _ := st.Gate(ctx, c.Team.ID, run.ID)

	ids := map[int64]bool{}
	for _, cl := range claims {
		for _, id := range cl.FactIDs {
			ids[id] = true
		}
	}
	for _, p := range plans {
		for _, id := range p.FactIDs {
			ids[id] = true
		}
	}
	var memo any
	if len(run.Memo) > 0 && string(run.Memo) != "null" {
		memo = json.RawMessage(run.Memo)
		for _, m := range runsFactToken.FindAllStringSubmatch(string(run.Memo), -1) {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				ids[id] = true
			}
		}
	}
	var list []int64
	for id := range ids {
		list = append(list, id)
	}
	facts, err := st.FactRefs(ctx, c.Team.ID, list)
	if err != nil {
		internalError(w, err)
		return
	}
	factsOut := map[string]store.FactRef{}
	for id, f := range facts {
		factsOut[strconv.FormatInt(id, 10)] = f
	}
	var nc, score any
	if len(run.NumberCheck) > 0 && string(run.NumberCheck) != "null" {
		var x map[string]any
		_ = json.Unmarshal(run.NumberCheck, &x)
		if x != nil {
			x["attempt"] = run.MemoAttempts
		}
		nc = x
	}
	if len(run.Score) > 0 && string(run.Score) != "null" {
		score = json.RawMessage(run.Score)
	}
	var gateOut any
	if gate != nil {
		gateOut = gate
	}
	brs, _ := st.OpenBreaches(ctx, c.Team.ID)
	var lifecycle any
	if b, ok := brs[run.LineID]; ok {
		lifecycle = lifecycleOf(line, b)
	} else if run.BreachID != nil {
		if b, err := st.Breach(ctx, c.Team.ID, *run.BreachID); err == nil {
			lc := lifecycleOf(line, store.OpenBreachRow{BreachID: b.ID, RunID: &run.ID, Station: b.Station})
			lc["exit"] = b.Exit
			lifecycle = lc
		}
	}
	rds, _ := st.LatestReadings(ctx, c.Team.ID, line.PolicyID)
	var rd *store.ReadingRow
	if x, ok := rds[line.ID]; ok {
		rd = &x
	}
	out["breach_id"] = run.BreachID
	out["check_id"] = run.CheckID
	out["waiting_for"] = run.WaitingFor
	out["lifecycle"] = lifecycle
	out["line"] = lineOut(line, rd, facts, nil)
	out["gate"] = gateOut
	out["roles"] = roles
	out["steps_live"] = steps
	out["claims"] = claims
	out["attacks"] = attacks
	out["memo"] = memo
	out["number_check"] = nc
	out["score"] = score
	out["plans"] = plans
	out["chosen_plan_id"] = run.ChosenPlanID
	out["model_policy_version"] = run.ModelPolicyVersion
	out["error"] = run.Error
	out["signature"] = station.Signature(run, line)
	out["facts"] = factsOut
	grades, _ := st.Grades(ctx, c.Team.ID, run.ID)
	out["grades"] = gradesOut(grades)
	writeJSON(w, http.StatusOK, out)
}

// start is POST /api/runs {line_id}: investigate a clause now. The clause
// must be tripping or breached; an open breach is reused.
func (rr *runs) start(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	var in struct {
		LineID json.RawMessage `json:"line_id"`
	}
	if err := readJSON(r, &in); err != nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send the rule's line_id.")
		return
	}
	if h, why := rr.s.Store.Halted(ctx, c.Team.ID, "investigate"); h {
		problem(w, http.StatusConflict, "paused", why+" No investigation starts.")
		return
	}
	p, err := rr.s.Store.ActivePolicy(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	var want string
	if err := json.Unmarshal(in.LineID, &want); err != nil {
		var n int64
		if json.Unmarshal(in.LineID, &n) == nil {
			want = strconv.FormatInt(n, 10)
		}
	}
	var line *store.Line
	for i := range p.Lines {
		if p.Lines[i].LineID == want || strconv.FormatInt(p.Lines[i].ID, 10) == want {
			line = &p.Lines[i]
		}
	}
	if line == nil {
		problem(w, http.StatusNotFound, "not_found", "There is no such rule among the rules in force.")
		return
	}
	if line.State != "tripping" && line.State != "breached" {
		problem(w, http.StatusConflict, "holding", fmt.Sprintf("%s holds, so there is nothing to look into.", capFirst(reading.Quoted(line.Metric))))
		return
	}
	last, err := rr.s.Store.LastCheck(ctx, c.Team.ID)
	if err != nil || last == nil {
		problem(w, http.StatusConflict, "no_check", "The treasury has not been checked yet.")
		return
	}
	breachID, _, err := rr.s.Store.OpenBreach(ctx, c.Team.ID, p.TreasuryID, line.ID, last.ID, 1.50)
	if err != nil {
		internalError(w, err)
		return
	}
	var existing int64
	if err := rr.s.Store.Pool.QueryRow(ctx, `select id from mandate.run where team_id = $1 and breach_id = $2 order by id desc limit 1`,
		c.Team.ID, breachID).Scan(&existing); err == nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"run_id": existing})
		return
	}
	id, err := rr.station.Open(ctx, store.BreachToStart{BreachID: breachID, TeamID: c.Team.ID, TreasuryID: p.TreasuryID, LineID: line.ID, CheckID: &last.ID})
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run_id": id})
}

func (rr *runs) approve(w http.ResponseWriter, r *http.Request, c Ctx) {
	var in struct {
		Approve *bool `json:"approve"`
	}
	if err := readJSON(r, &in); err != nil || in.Approve == nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send {approve: true} or {approve: false}.")
		return
	}
	run, _, ok := rr.runOf(w, r, c)
	if !ok {
		return
	}
	if err := rr.station.Approve(r.Context(), c.Team.ID, run.ID, *in.Approve, by(c)); err != nil {
		if errors.Is(err, approval.ErrNotOpen) {
			problem(w, http.StatusConflict, "not_open", err.Error())
			return
		}
		internalError(w, err)
		return
	}
	rr.get(w, r, c)
}

func (rr *runs) session(w http.ResponseWriter, r *http.Request, c Ctx) {
	run, line, ok := rr.runOf(w, r, c)
	if !ok {
		return
	}
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil {
		problem(w, http.StatusBadRequest, "bad_id", "A session id is a number.")
		return
	}
	sess, err := rr.s.Store.Sessions(r.Context(), c.Team.ID, run.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, x := range sess {
		if x.ID != sid {
			continue
		}
		steps, err := rr.s.Store.ToolCalls(r.Context(), c.Team.ID, run.ID, &sid, 500)
		if err != nil {
			internalError(w, err)
			return
		}
		var output any
		cannot := []string{}
		if len(x.Output) > 0 && string(x.Output) != "null" {
			output = json.RawMessage(x.Output)
			var o struct {
				Unknowns []string `json:"unknowns"`
			}
			if json.Unmarshal(x.Output, &o) == nil && o.Unknowns != nil {
				cannot = o.Unknowns
			}
		}
		role := map[string]any{"session_id": x.ID, "role": x.Role, "label": runsRoleLabels[x.Role], "status": x.Status, "model": x.Model,
			"turns": x.Turns, "max_turns": x.MaxTurns, "cost_usd": x.CostUSD, "budget_usd": x.BudgetUSD}
		writeJSON(w, http.StatusOK, map[string]any{"run_id": run.ID, "role": role, "steps": steps, "cannot": cannot, "output": output,
			"line_number": line.Number})
		return
	}
	problem(w, http.StatusNotFound, "not_found", "There is no such session in this investigation.")
}

func (rr *runs) factsOfStep(w http.ResponseWriter, r *http.Request, c Ctx) {
	tc, err := strconv.ParseInt(r.URL.Query().Get("tool_call"), 10, 64)
	if err != nil || tc <= 0 {
		problem(w, http.StatusBadRequest, "bad_query", "Name the step: ?tool_call=<id>.")
		return
	}
	ids, err := rr.s.Store.ToolCallFactIDs(r.Context(), c.Team.ID, tc)
	if err != nil {
		internalError(w, err)
		return
	}
	out := []store.Fact{}
	for _, id := range ids {
		f, err := rr.s.Store.GetFact(r.Context(), c.Team.ID, id)
		if err == nil {
			out = append(out, f)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (rr *runs) decisions(w http.ResponseWriter, r *http.Request, c Ctx) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	ds, err := rr.s.Store.Decisions(r.Context(), c.Team.ID, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}
