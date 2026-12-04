package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
)

// isSample reports whether the team is the sample team the story was
// played into.
func (s *Server) isSample(teamID int64) bool {
	return s.Story != nil && s.SampleTeam != nil && teamID != 0 && s.SampleTeam() == teamID
}

// sampleInfo is the "sample" object on the sample team's responses (nil
// for every other team): the web writes dates, never "today", from it.
func (s *Server) sampleInfo(teamID int64) map[string]any {
	if !s.isSample(teamID) {
		return nil
	}
	st := s.Story
	info := map[string]any{"day": st.Team.RecordedOn, "day_words": st.DayWords(),
		"recorded_on": st.Day().Format("2 January 2006"), "clock": st.End(), "banner": st.Team.SampleBanner,
		"members": len(st.Members), "signatures_needed": st.SignaturesNeeded,
		"sign_chip": fmt.Sprintf("%d of %d sign", st.SignaturesNeeded, len(st.Members)), "time_lock_hours": st.TimeLockHours}
	if s.Checkups != nil && s.Checkups.Sample != nil {
		info["checkup_squads"] = s.Checkups.Sample.Multisig
	}
	return info
}

// sampleHeader marks every response about the sample team, so the web can
// switch its wording on any route: Mandate-Sample: 2026-12-03.
func (s *Server) sampleHeader(w http.ResponseWriter, teamID int64) {
	if s.isSample(teamID) {
		w.Header().Set("Mandate-Sample", s.Story.Team.RecordedOn)
	}
}

// storyMoment is one of the eleven moments as GET /api/story serves it.
type storyMoment struct {
	N          int        `json:"n"`
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Stage      string     `json:"stage"`
	StageN     int        `json:"stage_n"`
	StageWords string     `json:"stage_words"`
	At         *time.Time `json:"at"`
	AtWords    string     `json:"at_words"`
	Screen     string     `json:"screen"`
	Says       string     `json:"says"`
	Could      []string   `json:"could"`
	Couldnt    []string   `json:"couldnt"`
	// Share is the rule's reading shown at this moment: the last check
	// at or before it.
	Share *storyFigure `json:"share"`
}

type storyFigure struct {
	Value   float64   `json:"value"`
	Display string    `json:"display"`
	At      time.Time `json:"at"`
	State   string    `json:"state"`
}

// atWords is "06:53 UTC, 3 Dec 2026".
func atWords(t time.Time) string {
	return t.UTC().Format("15:04") + " UTC, " + t.UTC().Format("2 Jan 2006")
}

func andList(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func countWords(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// getStory is GET /api/story: the sample team's one problem from found to
// back within the limit, as eleven moments in order, each with its stage
// (one of five), its time and what the screens show then, all read from
// what the story stored. 404 for any other team.
func (s *Server) getStory(w http.ResponseWriter, r *http.Request, c Ctx) {
	if !s.isSample(c.Team.ID) {
		problem(w, http.StatusNotFound, "no_story", "Only the sample team has an example to step through.")
		return
	}
	out, err := s.storyOf(r, c.Team)
	if err != nil {
		internalError(w, err)
		return
	}
	s.sampleHeader(w, c.Team.ID)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) storyOf(r *http.Request, team store.Team) (map[string]any, error) {
	ctx := r.Context()
	st, sto := s.Store, s.Story
	runs, err := st.Runs(ctx, team.ID, 1)
	if err != nil || len(runs) == 0 {
		return nil, fmt.Errorf("story: no run stored: %v", err)
	}
	run, err := st.Run(ctx, team.ID, runs[0].ID)
	if err != nil {
		return nil, err
	}
	line, err := st.LineByID(ctx, team.ID, run.LineID)
	if err != nil {
		return nil, err
	}
	var prop *store.ProposalRow
	ps, err := st.Proposals(ctx, team.ID, "")
	if err != nil {
		return nil, err
	}
	for i := range ps {
		if ps[i].RunID != nil && *ps[i].RunID == run.ID {
			prop = &ps[i]
		}
	}
	if prop == nil {
		return nil, fmt.Errorf("story: no fix stored")
	}
	fix, err := st.ProposalFixOf(ctx, team.ID, prop.ID)
	if err != nil {
		return nil, err
	}
	evs, err := st.ProposalEvents(ctx, team.ID, prop.ID)
	if err != nil {
		return nil, err
	}
	sessions, err := st.Sessions(ctx, team.ID, run.ID)
	if err != nil {
		return nil, err
	}
	claims, err := st.Claims(ctx, team.ID, run.ID)
	if err != nil {
		return nil, err
	}
	attacks, err := st.Attacks(ctx, team.ID, run.ID)
	if err != nil {
		return nil, err
	}
	lineEvs, err := st.LineEvents(ctx, team.ID, line.ID, 100)
	if err != nil {
		return nil, err
	}
	rds, err := st.LineReadings(ctx, team.ID, line.ID, 100)
	if err != nil {
		return nil, err
	}
	sort.Slice(rds, func(i, j int) bool { return rds[i].At.Before(rds[j].At) })
	labels := st.MemberLabels(ctx, team.ID)
	name := func(a string) string {
		if l, ok := labels[a]; ok && l.Name != "" {
			return l.Name
		}
		return a
	}

	firstEvent := func(kind string) *time.Time {
		var t *time.Time
		for _, e := range lineEvs {
			if e.Kind == kind && (t == nil || e.At.Before(*t)) {
				at := e.At
				t = &at
			}
		}
		return t
	}
	propEvent := func(kind string) (*time.Time, json.RawMessage) {
		for _, e := range evs {
			if e.Kind == kind {
				at := e.At
				return &at, e.Detail
			}
		}
		return nil, nil
	}
	sessionDone := func(roles ...string) *time.Time {
		var t *time.Time
		for _, x := range sessions {
			for _, role := range roles {
				if x.Role == role && x.FinishedAt != nil && (t == nil || x.FinishedAt.After(*t)) {
					t = x.FinishedAt
				}
			}
		}
		return t
	}
	shareAt := func(t *time.Time) *storyFigure {
		if t == nil {
			return nil
		}
		var f *storyFigure
		for _, rd := range rds {
			if rd.Value != nil && !rd.At.After(*t) {
				f = &storyFigure{Value: *rd.Value, Display: reading.Display(*rd.Value, line.Unit), At: rd.At, State: rd.State}
			}
		}
		return f
	}

	// Signatures, in order, from the "signed" events.
	type sigOut struct {
		N       int       `json:"n"`
		Of      int       `json:"of"`
		Label   string    `json:"label"`
		Member  string    `json:"member"`
		Name    string    `json:"name"`
		Role    string    `json:"role"`
		At      time.Time `json:"at"`
		AtWords string    `json:"at_words"`
	}
	sigs := []sigOut{}
	for _, e := range evs {
		var d struct {
			Member string `json:"member"`
			N      int    `json:"n"`
		}
		if e.Kind != "signed" || json.Unmarshal(e.Detail, &d) != nil {
			continue
		}
		sigs = append(sigs, sigOut{N: d.N, Of: sto.SignaturesNeeded, Label: fmt.Sprintf("Signature %d of %d", d.N, sto.SignaturesNeeded),
			Member: d.Member, Name: name(d.Member), Role: labels[d.Member].Role, At: e.At, AtWords: atWords(e.At)})
	}
	var signers []string
	for _, g := range sigs {
		signers = append(signers, g.Name)
	}
	executedAt, execDetail := propEvent("executed")
	var carried map[string]any
	carriedBy := ""
	if executedAt != nil {
		var d struct {
			By string `json:"by"`
		}
		_ = json.Unmarshal(execDetail, &d)
		carriedBy = name(d.By)
		carried = map[string]any{"by": d.By, "name": carriedBy, "role": labels[d.By].Role, "at": executedAt, "at_words": atWords(*executedAt),
			"received": nil, "received_words": nil}
		if fix.ExpectedOut != nil {
			got := story.Received(*fix.ExpectedOut) // the sample swap fills at the plan's expected amount
			carried["received"], carried["received_words"] = got, fmt.Sprintf("%s %s", reading.Display(got, "tokens"), fix.BuySymbol)
		}
	}
	checkedAgain, _ := propEvent("checked_again")
	checkedAt, _ := propEvent("checked")

	tripped, broken := firstEvent("tripped"), firstEvent("breached")
	var brokenChecks []string
	for _, rd := range rds {
		if rd.State != "holding" && broken != nil && !rd.At.After(*broken) {
			brokenChecks = append(brokenChecks, rd.At.UTC().Format("15:04"))
		}
	}
	refuted, weakened := 0, 0
	for _, a := range attacks {
		switch a.Verdict {
		case "refuted":
			refuted++
		case "weakened":
			weakened++
		}
	}
	kept := 0
	for _, cl := range claims {
		if cl.Status == "kept" && (cl.Role == "market" || cl.Role == "token") {
			kept++
		}
	}
	var nc struct {
		Checked int `json:"checked"`
	}
	_ = json.Unmarshal(run.NumberCheck, &nc)
	var daily float64 = 5
	_, _, _ = st.Setting(ctx, team.ID, "daily_ai_usd", &daily)
	after := shareAt(checkedAgain)
	afterWords := ""
	if after != nil {
		afterWords = after.Display
	}
	first := shareAt(tripped)
	firstWords := ""
	if first != nil {
		firstWords = first.Display
	}
	fixWords := fixSentence(&fix)
	words := strings.NewReplacer(
		"{rule}", reading.Quoted(line.Metric), "{token}", fix.SellSymbol, "{limit}", reading.Value(line.Threshold, line.Unit),
		"{share_first}", firstWords, "{share_after}", afterWords, "{need_checks}", fmt.Sprint(line.ConsecutiveChecks),
		"{check_times}", andList(brokenChecks)+" UTC", "{cost}", reading.Cost(run.CostUSD), "{daily_budget}", reading.Cost(daily),
		"{claims}", fmt.Sprint(kept), "{refuted}", countWords(refuted, "claim", "claims"), "{weakened}", fmt.Sprint(weakened),
		"{figures}", fmt.Sprint(nc.Checked), "{fix}", fixWords, "{need}", fmt.Sprint(sto.SignaturesNeeded),
		"{members}", fmt.Sprint(len(sto.Members)), "{signed_by}", andList(signers), "{carried_by}", carriedBy)

	when := map[string]*time.Time{
		"over_limit": tripped, "broken": broken, "opened": run.StartedAt, "looked_into": sessionDone("market", "token"),
		"argued": sessionDone("challenger"), "note": run.FinishedAt, "sized": &prop.CreatedAt, "checked": checkedAt,
		"proposed": prop.FiledAt, "signed": executedAt, "back": checkedAgain,
	}
	moments := make([]storyMoment, 0, len(sto.Moments))
	for i, m := range sto.Moments {
		n := 0
		for k, stg := range story.Stages {
			if stg == m.Stage {
				n = k + 1
			}
		}
		at := when[m.ID]
		mo := storyMoment{N: i + 1, ID: m.ID, Title: m.Title, Stage: m.Stage, StageN: n,
			StageWords: fmt.Sprintf("Stage %d of %d: %s", n, len(story.Stages), m.Stage), At: at, Screen: m.Screen,
			Says: words.Replace(m.Says), Could: m.Could, Couldnt: m.Couldnt, Share: shareAt(at)}
		if at != nil {
			mo.AtWords = atWords(*at)
		}
		moments = append(moments, mo)
	}
	readings := make([]storyFigure, 0, len(rds))
	for _, rd := range rds {
		if rd.Value != nil {
			readings = append(readings, storyFigure{Value: *rd.Value, Display: reading.Display(*rd.Value, line.Unit), At: rd.At, State: rd.State})
		}
	}
	return map[string]any{
		"sample":   s.sampleInfo(team.ID),
		"team":     map[string]any{"id": team.ID, "name": team.Name},
		"title":    "Example: one problem, found and fixed",
		"stages":   story.Stages,
		"opens_at": len(moments),
		"problem": map[string]any{"id": run.BreachID, "run_id": run.ID, "proposal_id": prop.ID, "line_id": line.LineID,
			"rule": reading.RuleName(line.Metric), "token": fix.SellSymbol, "limit": line.Threshold,
			"limit_words": reading.Value(line.Threshold, line.Unit), "unit": line.Unit},
		"fix": map[string]any{"sentence": fixWords, "title": prop.Title, "sell_amount": fix.SellAmount, "sell_symbol": fix.SellSymbol,
			"min_received": fix.MinReceived, "buy_symbol": fix.BuySymbol, "proposed_at": prop.FiledAt, "expires_at": prop.ExpiresAt},
		"signatures":  sigs,
		"carried_out": carried,
		"share_after": after,
		"readings":    readings,
		"moments":     moments,
	}, nil
}
