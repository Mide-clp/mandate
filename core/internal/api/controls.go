package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mide-clp/longtail-platform/go/stream"

	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/store"
)

func (s *Server) getActivity(w http.ResponseWriter, r *http.Request, c Ctx) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	evs, err := s.Store.Events(r.Context(), c.Team.ID, -1, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, evs)
}

// teamEvents is the platform stream's store over one team's events, so a
// browser only ever receives its own team's rows.
type teamEvents struct {
	s    *store.Store
	team int64
}

func (t teamEvents) Append(context.Context, string, json.RawMessage) (stream.Row, error) {
	return stream.Row{}, nil // events are written by Store.Emit
}

func (t teamEvents) After(ctx context.Context, id int64, limit int) ([]stream.Row, error) {
	evs, err := t.s.Events(ctx, t.team, id, limit)
	if err != nil {
		return nil, err
	}
	out := make([]stream.Row, 0, len(evs))
	for _, e := range evs {
		b, _ := json.Marshal(e)
		out = append(out, stream.Row{ID: e.ID, Topic: e.Kind, Data: b, At: e.At})
	}
	return out, nil
}

func (t teamEvents) Last(ctx context.Context) (int64, error) { return t.s.LastEventID(ctx, t.team) }

func (s *Server) getEvents(w http.ResponseWriter, r *http.Request, c Ctx) {
	st := stream.New(teamEvents{s: s.Store, team: c.Team.ID})
	st.Handler(stream.Options{Backlog: 50, Render: func(row stream.Row) any { return row.Data }})(w, r)
}

var partHelp = []struct{ part, label, help string }{
	{"watch", "Checks", "The hourly check of your rules and the closer looks at the treasury."},
	{"investigate", "Looking into problems", "The agent looks into a rule that is broken and set to act."},
	{"propose", "Proposing fixes", "Proposing fixes in Squads. Signers still approve or reject every one."},
}

func (s *Server) controls(ctx context.Context, teamID int64) (map[string]any, error) {
	st := s.Store
	var killed bool
	killBy, killAt, err := st.Setting(ctx, teamID, "kill_switch", &killed)
	if err != nil {
		return nil, err
	}
	service := st.ServicePaused(ctx, "kill_switch")
	parts := []map[string]any{}
	for _, p := range partHelp {
		var paused bool
		pBy, pAt, err := st.Setting(ctx, teamID, "pause_"+p.part, &paused)
		if err != nil {
			return nil, err
		}
		servicePaused := st.ServicePaused(ctx, "pause_"+p.part)
		parts = append(parts, map[string]any{"part": p.part, "label": p.label, "help": p.help, "paused": paused || servicePaused,
			"by_service": servicePaused, "by": nilIfEmpty(pBy), "at": pAt})
	}
	var approval struct {
		On  bool    `json:"on"`
		USD float64 `json:"usd"`
	}
	aBy, aAt, err := st.Setting(ctx, teamID, "approval", &approval)
	if err != nil {
		return nil, err
	}
	var dailyAI float64
	var maxProposals int
	if _, _, err := st.Setting(ctx, teamID, "daily_ai_usd", &dailyAI); err != nil {
		return nil, err
	}
	if _, _, err := st.Setting(ctx, teamID, "max_proposals_per_day", &maxProposals); err != nil {
		return nil, err
	}
	var maxProposalUSD float64
	if _, _, err := st.Setting(ctx, teamID, "max_proposal_usd", &maxProposalUSD); err != nil {
		return nil, err
	}
	expiry := 72
	if _, _, err := st.Setting(ctx, teamID, "expiry_hours", &expiry); err != nil {
		return nil, err
	}
	var tradingAccount string
	if _, _, err := st.Setting(ctx, teamID, "trading_account", &tradingAccount); err != nil {
		return nil, err
	}
	var liveMovePct float64
	if _, _, err := st.Setting(ctx, teamID, "live_move_pct", &liveMovePct); err != nil {
		return nil, err
	}
	// The day the spend is counted on: now, or on the sample team the
	// story's own moment (copy deck bug 4: the problem's $0.02 on 3 December
	// read $0.00 on Controls, counted on the real day).
	clock := s.now()
	if s.isSample(teamID) {
		clock = s.Story.End()
	}
	var today, month float64
	var proposalsToday, runsCounted int
	var avg *float64
	if err := st.Pool.QueryRow(ctx, `select
		coalesce((select sum(usd) from mandate.ai_cost where team_id = $1 and at >= date_trunc('day', $2::timestamptz at time zone 'utc') at time zone 'utc'), 0)::float8,
		coalesce((select sum(usd) from mandate.ai_cost where team_id = $1 and at >= date_trunc('month', $2::timestamptz at time zone 'utc') at time zone 'utc'), 0)::float8,
		(select count(*) from mandate.proposal where team_id = $1 and created_at >= date_trunc('day', $2::timestamptz at time zone 'utc') at time zone 'utc'),
		(select count(distinct run_id) from mandate.ai_cost where team_id = $1 and run_id is not null),
		(select avg(t)::float8 from (select sum(usd) t from mandate.ai_cost where team_id = $1 and run_id is not null group by run_id) x)`,
		teamID, clock).Scan(&today, &month, &proposalsToday, &runsCounted, &avg); err != nil {
		return nil, err
	}
	byRole := []map[string]any{}
	rows, err := st.Pool.Query(ctx, `select role, sum(usd)::float8, count(*) from mandate.ai_cost where team_id = $1
		and at >= date_trunc('month', $2::timestamptz at time zone 'utc') at time zone 'utc' group by role order by 2 desc`, teamID, clock)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var role string
		var usd float64
		var calls int
		if err := rows.Scan(&role, &usd, &calls); err != nil {
			rows.Close()
			return nil, err
		}
		byRole = append(byRole, map[string]any{"role": role, "label": roleLabel(role), "usd": usd, "calls": calls})
	}
	rows.Close()
	byDay := []map[string]any{}
	rows, err = st.Pool.Query(ctx, `select to_char(date_trunc('day', at at time zone 'utc'), 'YYYY-MM-DD'), sum(usd)::float8 from mandate.ai_cost
		where team_id = $1 and at >= $2::timestamptz - interval '30 days' group by 1 order by 1`, teamID, clock)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var usd float64
		if err := rows.Scan(&day, &usd); err != nil {
			rows.Close()
			return nil, err
		}
		byDay = append(byDay, map[string]any{"day": day, "usd": usd})
	}
	rows.Close()
	limits := budgetsteps.Limits{DailyUSD: dailyAI}.Normalised()
	step := budgetsteps.StepOf(today, limits)
	var mpv *int
	_ = st.Pool.QueryRow(ctx, `select version from mandate.model_policy where active`).Scan(&mpv)
	return map[string]any{
		"killed": killed || service, "killed_by_service": service, "killed_by": nilIfEmpty(killBy), "killed_at": killAt,
		"parts":    parts,
		"approval": map[string]any{"on": approval.On, "usd": approval.USD, "by": nilIfEmpty(aBy), "at": aAt},
		"limits": map[string]any{"daily_ai_usd": dailyAI, "spent_today_usd": today, "max_proposals_per_day": maxProposals, "max_proposal_usd": maxProposalUSD,
			"proposals_today": proposalsToday, "check_minutes": s.CheckMinutes, "expiry_hours": expiry,
			"trading_account": nilIfEmpty(tradingAccount), "live_move_pct": liveMovePct, "live_sentence": liveSentence(liveMovePct)},
		"costs": map[string]any{"today_usd": today, "month_usd": month, "daily_budget_usd": dailyAI, "step": string(step),
			"step_sentence": budgetsteps.Sentence(step, limits), "by_role": byRole, "by_day": byDay,
			"avg_per_run_usd": avg, "runs_counted": runsCounted,
			"note": "Each AI cost is worked out when the work is done, from the AI provider's prices on that date."},
		"model_policy_version": mpv,
	}, nil
}

func roleLabel(role string) string {
	switch role {
	case "market":
		return "Market checker"
	case "token":
		return "Token checker"
	case "challenger":
		return "Doubter"
	case "memo":
		return "Note writer"
	case "reviewer":
		return "Closer look"
	case "drafter":
		return "Suggested rules"
	case "case":
		return "Practice runs"
	}
	return role
}

func (s *Server) getControls(w http.ResponseWriter, r *http.Request, c Ctx) {
	out, err := s.controls(r.Context(), c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putControl is PUT /api/controls/{part}: {paused} for watch, investigate
// and propose; {on, usd} for approval; for limits any of {daily_ai_usd,
// max_proposals_per_day, max_proposal_usd, trading_account, live_move_pct}.
func (s *Server) putControl(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	part := r.PathValue("part")
	switch part {
	case "watch", "investigate", "propose":
		var in struct {
			Paused *bool `json:"paused"`
		}
		if err := readJSON(r, &in); err != nil || in.Paused == nil {
			problem(w, http.StatusBadRequest, "bad_body", "Send {paused: true} or {paused: false}.")
			return
		}
		if err := s.Store.SetSetting(ctx, c.Team.ID, "pause_"+part, *in.Paused, by(c)); err != nil {
			internalError(w, err)
			return
		}
		word := "resumed"
		if *in.Paused {
			word = "paused"
		}
		s.emitControl(ctx, c, "control:"+part, partWord(part)+" is "+word+".")
	case "approval":
		var in struct {
			On  *bool    `json:"on"`
			USD *float64 `json:"usd"`
		}
		if err := readJSON(r, &in); err != nil || in.On == nil || in.USD == nil || *in.USD < 0 || *in.USD > 100 {
			problem(w, http.StatusBadRequest, "bad_body", "Send {on, usd} with usd from 0 to 100.")
			return
		}
		if err := s.Store.SetSetting(ctx, c.Team.ID, "approval", map[string]any{"on": *in.On, "usd": *in.USD}, by(c)); err != nil {
			internalError(w, err)
			return
		}
		s.emitControl(ctx, c, "control:approval", "Approval before spending was changed.")
	case "limits":
		var in struct {
			DailyAIUSD     *float64 `json:"daily_ai_usd"`
			MaxProposals   *int     `json:"max_proposals_per_day"`
			MaxProposalUSD *float64 `json:"max_proposal_usd"`
			TradingAccount *string  `json:"trading_account"`
			LiveMovePct    *float64 `json:"live_move_pct"`
		}
		bad := "Send any of {daily_ai_usd} from 0 to the service's limit of $" + strconv.FormatFloat(MaxDailyAIUSD, 'f', 2, 64) +
			", {max_proposals_per_day} from 0 to " + strconv.Itoa(MaxProposalsPerDay) + ", {max_proposal_usd} above 0" +
			", {trading_account} a Solana address (or \"\" to clear it), {live_move_pct} from 0 (off) to " + strconv.FormatFloat(MaxLiveMovePct, 'f', 0, 64) + "."
		if err := readJSON(r, &in); err != nil || (in.DailyAIUSD == nil && in.MaxProposals == nil && in.MaxProposalUSD == nil &&
			in.TradingAccount == nil && in.LiveMovePct == nil) ||
			(in.DailyAIUSD != nil && (*in.DailyAIUSD < 0 || *in.DailyAIUSD > MaxDailyAIUSD)) ||
			(in.MaxProposals != nil && (*in.MaxProposals < 0 || *in.MaxProposals > MaxProposalsPerDay)) ||
			(in.MaxProposalUSD != nil && *in.MaxProposalUSD <= 0) ||
			(in.TradingAccount != nil && *in.TradingAccount != "" && !base58Address(*in.TradingAccount)) ||
			(in.LiveMovePct != nil && (*in.LiveMovePct < 0 || *in.LiveMovePct > MaxLiveMovePct)) {
			problem(w, http.StatusBadRequest, "bad_body", bad)
			return
		}
		set := func(key string, v any, sentence string) bool {
			if err := s.Store.SetSetting(ctx, c.Team.ID, key, v, by(c)); err != nil {
				internalError(w, err)
				return false
			}
			s.emitControl(ctx, c, "control:limits", sentence)
			return true
		}
		if in.DailyAIUSD != nil && !set("daily_ai_usd", *in.DailyAIUSD, "The daily AI budget was changed.") {
			return
		}
		if in.MaxProposals != nil && !set("max_proposals_per_day", *in.MaxProposals, "The most fixes a day was changed.") {
			return
		}
		if in.MaxProposalUSD != nil && !set("max_proposal_usd", *in.MaxProposalUSD, "The largest single fix was changed.") {
			return
		}
		if in.TradingAccount != nil && !set("trading_account", *in.TradingAccount, "The trading account was changed.") {
			return
		}
		if in.LiveMovePct != nil && !set("live_move_pct", *in.LiveMovePct, liveSentence(*in.LiveMovePct)) {
			return
		}
	default:
		problem(w, http.StatusNotFound, "not_found", "The parts are watch, investigate, propose, approval and limits.")
		return
	}
	s.getControls(w, r, c)
}

// MaxDailyAIUSD is the service's ceiling on one team's daily AI budget
// (fair use of the shared AI key).
const MaxDailyAIUSD = 10.0

// MaxProposalsPerDay is the most proposals a team may allow in a day.
const MaxProposalsPerDay = 10

// MaxLiveMovePct is the largest move a team may set before a live check.
const MaxLiveMovePct = 50.0

// liveSentence says what the live move setting does (F18).
func liveSentence(pct float64) string {
	if pct <= 0 {
		return "Early checks are off: a sharp price move waits for the next hourly check."
	}
	return "If a token you hold moves " + strconv.FormatFloat(pct, 'f', -1, 64) + "% or more since the last check, Mandate checks again straight away, at most once an hour."
}

// base58Address reports whether s has the shape of a Solana address: 32 to
// 44 characters of the base58 alphabet (no 0, O, I or l).
func base58Address(s string) bool {
	if len(s) < 32 || len(s) > 44 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz", r) {
			return false
		}
	}
	return true
}

func partWord(p string) string {
	for _, x := range partHelp {
		if x.part == p {
			return x.label
		}
	}
	return p
}

func (s *Server) getKill(w http.ResponseWriter, r *http.Request, c Ctx) {
	var on bool
	who, at, err := s.Store.Setting(r.Context(), c.Team.ID, "kill_switch", &on)
	if err != nil {
		internalError(w, err)
		return
	}
	service := s.Store.ServicePaused(r.Context(), "kill_switch")
	writeJSON(w, http.StatusOK, map[string]any{"killed": on || service, "by_service": service, "by": nilIfEmpty(who), "at": at})
}

func (s *Server) putKill(w http.ResponseWriter, r *http.Request, c Ctx) {
	var in struct {
		On *bool `json:"on"`
	}
	if err := readJSON(r, &in); err != nil || in.On == nil {
		problem(w, http.StatusBadRequest, "bad_body", "Send {on: true} or {on: false}.")
		return
	}
	if err := s.Store.SetSetting(r.Context(), c.Team.ID, "kill_switch", *in.On, by(c)); err != nil {
		internalError(w, err)
		return
	}
	sentence := "Everything is stopped. Mandate checks nothing, looks into no problem and proposes nothing until it is turned back on."
	if !*in.On {
		sentence = "Everything is turned back on."
	}
	s.emitControl(r.Context(), c, "control:everything", sentence)
	s.getKill(w, r, c)
}

// emitControl records a change to the team's controls, naming who made it
// in the ref ("control:watch by:<wallet>"), so "Who changed what" can say.
func (s *Server) emitControl(ctx context.Context, c Ctx, ref, sentence string) {
	_, _ = s.Store.Emit(ctx, c.Team.ID, "switch_set", ref+" by:"+by(c), sentence)
}

// getControlLog is GET /api/controls/log: who changed what, newest first.
// Each row names the person by their label in the multisig ("Member 2"),
// "the operator", or "Mandate" for changes the service made itself.
func (s *Server) getControlLog(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	evs, err := s.Store.Events(ctx, c.Team.ID, -1, 300)
	if err != nil {
		internalError(w, err)
		return
	}
	labels := map[string]string{}
	if t, err := s.Store.TreasuryOf(ctx, c.Team.ID); err == nil {
		var ms []struct {
			Address string `json:"address"`
		}
		_ = json.Unmarshal(t.Members, &ms)
		for i, m := range ms {
			labels[m.Address] = fmt.Sprintf("Member %d", i+1) // the same labels as GET /api/treasury
		}
	}
	out := []map[string]any{}
	for _, e := range evs {
		if e.Kind != "switch_set" {
			continue
		}
		ref, who, _ := strings.Cut(e.Ref, " by:")
		part := strings.TrimPrefix(ref, "control:")
		name := "Mandate"
		switch {
		case who == "operator":
			name = "The operator"
		case who != "":
			name = labels[who]
			if name == "" {
				name = "A member"
			}
		}
		out = append(out, map[string]any{"at": e.At, "who": name, "you": who != "" && who == c.Subject, "part": part, "what": e.Sentence})
	}
	writeJSON(w, http.StatusOK, out)
}
