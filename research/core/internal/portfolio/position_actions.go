package portfolio

// Research and theses from the book (operator, 14 Oct 2026: "there's no way
// to run research/thesis from my portfolio, it only shows when the thesis has
// been run with link to position"). Every open position offers Research
// this (one deep dive in the operator's lane, the same queue rule as the
// watchlists: never two at once) and Build thesis or Rebuild thesis (a
// thesis_build for the book's own scope), each with what it costs and where
// its budget stands; the book offers both for every position at once. An
// action that cannot run says why in a plain sentence: the asset cannot be
// researched, one is already on its way, or the kill switch, a pause, the
// stage's budget or every AI service's cap stops it today. Nothing here
// calls an AI service: a queued job waits for the worker.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// PositionThesis is a position's thesis as its row shows it: the chip, and
// whether Build thesis or Rebuild thesis can run now, or why not.
type PositionThesis struct {
	State    string `json:"state"`
	Word     string `json:"word"`
	ThesisID string `json:"thesis_id,omitempty"`
	Version  int    `json:"version,omitempty"`
	Scope    string `json:"scope,omitempty"`
	// Stale is why the standing version is out of date, short.
	Stale string `json:"stale,omitempty"`
	// Action is build (nothing stands in this book), rebuild (a standing
	// version gets a proposed successor) or "" (nothing can be queued).
	Action string `json:"action,omitempty"`
	Label  string `json:"label"`
	// Why is the plain reason the action is off, when it is.
	Why   string       `json:"why,omitempty"`
	Build *ThesisBuild `json:"build,omitempty"`
}

// PositionRow is one open position with its research and thesis state.
type PositionRow struct {
	SubjectID      string         `json:"subject_id"`
	Ticker         string         `json:"ticker"`
	Kind           string         `json:"kind"`
	Researchable   bool           `json:"researchable"`
	Why            string         `json:"why,omitempty"` // why Research this is off, when it is
	Open           *JobRef        `json:"open"`
	LastResearched *time.Time     `json:"last_researched"`
	LastReportID   string         `json:"last_report_id,omitempty"`
	CostUSD        *float64       `json:"cost_usd"` // one deep dive of this kind
	Thesis         PositionThesis `json:"thesis"`
}

// BatchTotals is what a batch would queue and cost.
type BatchTotals struct {
	Count    int      `json:"count"`
	TotalUSD *float64 `json:"total_usd"`
	Skipped  int      `json:"skipped"`
}

// PositionsView is GET /api/portfolio/positions/research.
type PositionsView struct {
	PortfolioID    string         `json:"portfolio_id"`
	Book           string         `json:"book"`
	Positions      []PositionRow  `json:"positions"`
	ResearchBudget ResearchBudget `json:"research_budget"`
	// ResearchBlock is why no deep dive can start now (the kill switch, a
	// pause, the budget or every AI service at its cap), "" when one can.
	ResearchBlock  string         `json:"research_block,omitempty"`
	ThesisBudget   ThesisBudget   `json:"thesis_budget"`
	ThesisBlock    string         `json:"thesis_block,omitempty"`
	ThesisEstimate ThesisEstimate `json:"thesis_estimate"`
	Research       BatchTotals    `json:"research"`
	Theses         BatchTotals    `json:"theses"`
}

// openPositions lists a book's open positions, largest first.
func openPositions(ctx context.Context, pool *pgxpool.Pool, pid string) ([]PositionRow, error) {
	rows, err := pool.Query(ctx, `select s.id::text, coalesce(s.symbol, s.name, s.identifier, ''), s.kind,
			(select max(r.created_at) from reports r where r.subject_id = s.id),
			coalesce((select r.id::text from reports r where r.subject_id = s.id order by r.created_at desc limit 1), '')
		from portfolio_positions p join subjects s on s.id = p.subject_id
		where p.portfolio_id = $1 and p.status = 'open' and p.qty > 0
		order by p.invested desc, s.symbol`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PositionRow{}
	for rows.Next() {
		var r PositionRow
		if err := rows.Scan(&r.SubjectID, &r.Ticker, &r.Kind, &r.LastResearched, &r.LastReportID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// researchBlock is why a deep dive cannot start today, "" when it can: the
// kill switch or Pause everything, Deep research paused, its budget (or the
// daily cap) spent, or every AI service for its steps capped or off.
func researchBlock(ctx context.Context, pool *pgxpool.Pool, rb ResearchBudget, now time.Time) string {
	switch {
	case rb.Halted:
		return "Nothing new starts while the kill switch or Pause everything is on."
	case rb.Paused:
		return "Deep research is paused; resume it in Controls first."
	case rb.Spent:
		if rb.Has {
			return fmt.Sprintf("Today's Deep research budget is spent (%s of %s); it opens again after the reset at %s.",
				controls.Money(rb.SpentUSD), controls.Money(rb.BudgetUSD), rb.Until)
		}
		return "Today's AI budget is spent; it opens again after the reset at " + rb.Until + "."
	}
	if b, err := controls.LoadServiceBoard(ctx, pool, now); err == nil {
		if bl, _, held := b.StageBlock("research"); held {
			return "Every AI service deep dives can use is stopped: " + bl.Short + "."
		}
	}
	return ""
}

// thesisBlock is the same for a thesis build on the Portfolio jobs stage.
func thesisBlock(ctx context.Context, pool *pgxpool.Pool, tb ThesisBudget, holds map[string]controls.Hold, now time.Time) string {
	switch {
	case tb.Halted:
		return "Nothing new starts while the kill switch or Pause everything is on."
	case tb.Paused:
		return "Portfolio jobs are paused; resume them in Controls first."
	case holds["thesis_build"].Sentence != "":
		return holds["thesis_build"].Sentence
	}
	if b, err := controls.LoadServiceBoard(ctx, pool, now); err == nil {
		if bl, ok := b.Blocks["thesis_build"]; ok {
			return "Every AI service thesis builds can use is stopped: " + bl.Short + "."
		}
	}
	return ""
}

// positionThesis decides a position's thesis chip and action for the book
// it sits in: Build thesis when nothing stands in this book's scope, Rebuild
// thesis on the book's standing version, nothing while a build is on its way
// or a proposed version waits.
func positionThesis(ctx context.Context, pool *pgxpool.Pool, sid, pid string, now time.Time) (PositionThesis, error) {
	v, err := SubjectThesis(ctx, pool, sid, now)
	if err != nil {
		return PositionThesis{}, err
	}
	pt := PositionThesis{State: v.State, Word: v.Word, Build: v.Build}
	building := v.Build != nil && (v.Build.Status == "queued" || v.Build.Status == "running")
	var mine *ThesisVersion
	for _, t := range append(append([]ThesisVersion{}, ptrList(v.Current)...), v.Others...) {
		if t.PortfolioID != nil && *t.PortfolioID == pid && (t.Status == "active" || t.Status == "broken") {
			tt := t
			mine = &tt
			break
		}
	}
	if v.Current != nil {
		pt.ThesisID, pt.Version, pt.Scope = v.Current.ID, v.Current.Version, v.Current.Scope
		if v.Current.Stale != nil {
			pt.Stale = v.Current.Stale.Short
		}
	}
	waiting := false
	for _, t := range v.Versions {
		if t.Status == "proposed" && t.PortfolioID != nil && *t.PortfolioID == pid {
			waiting = true
		}
	}
	switch {
	case v.State == ThesisNotApplicable:
		pt.Label, pt.Why = "Build thesis", v.Why
	case building:
		pt.Label, pt.Why = "Build thesis", "A thesis build for it is already "+v.Build.Status+"."
	case waiting:
		pt.Label, pt.Why = "Rebuild thesis", "A proposed version waits for you on the asset page; accept or reject it first."
	case mine != nil:
		pt.Action, pt.Label, pt.ThesisID, pt.Version, pt.Scope = "rebuild", "Rebuild thesis", mine.ID, mine.Version, mine.Scope
		if mine.Stale != nil {
			pt.Stale = mine.Stale.Short
		}
	default:
		pt.Action, pt.Label = "build", "Build thesis"
		if v.State == ThesisFailed {
			pt.Label = "Build again"
		}
	}
	return pt, nil
}

func ptrList(t *ThesisVersion) []ThesisVersion {
	if t == nil {
		return nil
	}
	return []ThesisVersion{*t}
}

// PositionsResearch reads a book's positions with their research and thesis
// state, both budgets and what each batch would queue.
func PositionsResearch(ctx context.Context, pool *pgxpool.Pool, pid string, now time.Time) (*PositionsView, error) {
	out := PositionsView{PortfolioID: pid}
	if err := pool.QueryRow(ctx, `select name from portfolios where id = $1`, pid).Scan(&out.Book); err != nil {
		return nil, fmt.Errorf("%w: portfolio %s", ErrNotFound, pid)
	}
	rows, err := openPositions(ctx, pool, pid)
	if err != nil {
		return nil, err
	}
	quotes := map[string]settings.DeepDiveQuote{}
	quote := func(kind string) settings.DeepDiveQuote {
		k := "crypto"
		if kind == "stock" {
			k = "stock"
		}
		if q, ok := quotes[k]; ok {
			return q
		}
		q, _ := settings.DeepDiveCostFor(ctx, pool, kind)
		quotes[k] = q
		return q
	}
	var per *decimal.Decimal
	for _, r := range rows {
		if Researchable(r.Kind) {
			per = quote(r.Kind).USD
			break
		}
	}
	out.ResearchBudget = ReadResearchBudget(ctx, pool, per)
	out.ResearchBlock = researchBlock(ctx, pool, out.ResearchBudget, now)
	tb, holds := thesisBudget(ctx, pool, now)
	out.ThesisBudget, out.ThesisEstimate = tb, thesisEstimate(ctx, pool)
	out.ThesisBlock = thesisBlock(ctx, pool, tb, holds, now)
	rTotal, tTotal := 0.0, 0.0
	rSized, tSized := false, false
	for i := range rows {
		r := &rows[i]
		r.Researchable = Researchable(r.Kind)
		if r.Researchable {
			if q := quote(r.Kind); q.USD != nil {
				f, _ := q.USD.Float64()
				r.CostUSD = &f
			}
		}
		if r.Open, err = OpenDeepDive(ctx, pool, r.SubjectID); err != nil {
			return nil, err
		}
		switch {
		case !r.Researchable:
			r.Why = "Research works for coins, tokens, protocols, projects and stocks, not currencies or cash."
		case r.Open != nil:
			r.Why = "A deep dive for it is already " + map[bool]string{true: "running", false: "queued"}[r.Open.Status == "running"] + "."
		case out.ResearchBlock != "":
			r.Why = out.ResearchBlock
		}
		if r.Why == "" {
			out.Research.Count++
			if r.CostUSD != nil {
				rTotal += *r.CostUSD
				rSized = true
			}
		} else {
			out.Research.Skipped++
		}
		if r.Thesis, err = positionThesis(ctx, pool, r.SubjectID, pid, now); err != nil {
			return nil, err
		}
		if r.Thesis.Action != "" && out.ThesisBlock != "" {
			r.Thesis.Why = out.ThesisBlock
			r.Thesis.Action = ""
		}
		if r.Thesis.Action != "" {
			out.Theses.Count++
			if out.ThesisEstimate.USD != nil {
				tTotal += *out.ThesisEstimate.USD
				tSized = true
			}
		} else {
			out.Theses.Skipped++
		}
	}
	if rSized {
		out.Research.TotalUSD = &rTotal
	}
	if tSized {
		out.Theses.TotalUSD = &tTotal
	}
	out.Positions = rows
	return &out, nil
}

// heldIn checks the asset is an open position of the book.
func heldIn(ctx context.Context, pool *pgxpool.Pool, pid, sid string) error {
	var ok bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from portfolio_positions where portfolio_id = $1 and subject_id = $2 and status = 'open' and qty > 0)`,
		pid, sid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: no open position of that asset in this book", ErrNotFound)
	}
	return nil
}

// PreviewPositionResearch is the confirm's preview for one position: the
// watchlists' preview, by subject (ItemID is the subject's id).
func PreviewPositionResearch(ctx context.Context, pool *pgxpool.Pool, pid, sid string, now time.Time) (*ResearchPreview, error) {
	if err := heldIn(ctx, pool, pid, sid); err != nil {
		return nil, err
	}
	p := ResearchPreview{ItemID: sid, SubjectID: sid}
	var rid *string
	if err := pool.QueryRow(ctx, `select s.kind, coalesce(s.symbol, s.name, s.identifier, ''),
			(select max(r.created_at) from reports r where r.subject_id = s.id),
			(select r.id::text from reports r where r.subject_id = s.id order by r.created_at desc limit 1)
		from subjects s where s.id = $1`, sid).Scan(&p.Kind, &p.Name, &p.LastResearched, &rid); err != nil {
		return nil, err
	}
	if rid != nil {
		p.LastReportID = *rid
	}
	p.Researchable = Researchable(p.Kind)
	if !p.Researchable {
		p.Why = "Research works for coins, tokens, protocols, projects and stocks, not currencies or cash."
	}
	var err error
	if p.Open, err = OpenDeepDive(ctx, pool, sid); err != nil {
		return nil, err
	}
	if p.Cost, err = settings.DeepDiveCostFor(ctx, pool, p.Kind); err != nil {
		return nil, err
	}
	p.Budget = ReadResearchBudget(ctx, pool, p.Cost.USD)
	if p.Researchable && p.Open == nil {
		if why := researchBlock(ctx, pool, p.Budget, now); why != "" {
			p.Researchable, p.Why = false, why
		}
	}
	return &p, nil
}

// ResearchPosition queues one deep dive for a held asset in the operator's
// lane, refused with the plain reason when a budget or cap stops it today.
func ResearchPosition(ctx context.Context, pool *pgxpool.Pool, pid, sid, trigger string, now time.Time) (*QueueResult, error) {
	if err := heldIn(ctx, pool, pid, sid); err != nil {
		return nil, err
	}
	if killOn(ctx, pool) {
		return nil, ErrKillSwitch
	}
	open, err := OpenDeepDive(ctx, pool, sid)
	if err != nil {
		return nil, err
	}
	if open != nil {
		return &QueueResult{Job: open, Existing: true}, ErrAlreadyQueued
	}
	if why := researchBlock(ctx, pool, ReadResearchBudget(ctx, pool, nil), now); why != "" {
		return nil, conflict(why)
	}
	return QueueDeepDive(ctx, pool, sid, trigger, "user")
}

// PositionResult is one position's outcome in a batch.
type PositionResult struct {
	SubjectID string  `json:"subject_id"`
	Name      string  `json:"name"`
	JobID     string  `json:"job_id,omitempty"`
	Job       *JobRef `json:"job,omitempty"`
	Status    string  `json:"status"` // queued, already_queued, refused
	Why       string  `json:"why,omitempty"`
}

// ResearchPositions is Research all positions: one deep dive per open
// position that can take one now, in order; a refusal of one never stops
// the others.
func ResearchPositions(ctx context.Context, pool *pgxpool.Pool, pid string, only []string, now time.Time) ([]PositionResult, error) {
	if killOn(ctx, pool) {
		return nil, ErrKillSwitch
	}
	rows, err := openPositions(ctx, pool, pid)
	if err != nil {
		return nil, err
	}
	pick := map[string]bool{}
	for _, s := range only {
		pick[s] = true
	}
	out := []PositionResult{}
	for _, r := range rows {
		if len(pick) > 0 && !pick[r.SubjectID] {
			continue
		}
		res := PositionResult{SubjectID: r.SubjectID, Name: r.Ticker}
		q, err := ResearchPosition(ctx, pool, pid, r.SubjectID, "portfolio_batch", now)
		switch {
		case errors.Is(err, ErrAlreadyQueued):
			res.Status, res.Why = "already_queued", err.Error()
			if q != nil {
				res.Job = q.Job
			}
		case err != nil:
			res.Status, res.Why = "refused", err.Error()
		default:
			res.Status, res.Job = "queued", q.Job
		}
		out = append(out, res)
	}
	return out, nil
}

// BuildPositionThesis queues Build thesis or Rebuild thesis for one held
// asset, in the book's scope.
func BuildPositionThesis(ctx context.Context, pool *pgxpool.Pool, pid, sid, trigger string, now time.Time) (string, PositionThesis, error) {
	if err := heldIn(ctx, pool, pid, sid); err != nil {
		return "", PositionThesis{}, err
	}
	if killOn(ctx, pool) {
		return "", PositionThesis{}, ErrKillSwitch
	}
	pt, err := positionThesis(ctx, pool, sid, pid, now)
	if err != nil {
		return "", pt, err
	}
	if pt.Action == "" {
		return "", pt, conflict(pt.Why)
	}
	tb, holds := thesisBudget(ctx, pool, now)
	if why := thesisBlock(ctx, pool, tb, holds, now); why != "" {
		return "", pt, conflict(why)
	}
	req := ThesisBuildRequest{SubjectID: sid, PortfolioID: &pid, Trigger: trigger,
		UserReason: "built from the book: the operator asked for this position's thesis"}
	if pt.Action == "rebuild" {
		req.RebuildOf = pt.ThesisID
		req.UserReason = ""
	}
	id, err := QueueThesisBuild(ctx, pool, req)
	if err != nil {
		return "", pt, err
	}
	var name string
	_ = pool.QueryRow(ctx, `select coalesce(symbol, name, identifier, '') from subjects where id = $1`, sid).Scan(&name)
	events.EmitAs(ctx, pool, events.ActorYou, "", "thesis.queued", "subject", sid, map[string]any{
		"subject": name, "job_id": id, "reason": pt.Action, "portfolio_id": pid, "trigger": trigger})
	return id, pt, nil
}

// BuildPositionTheses is Refresh all theses: Build thesis or Rebuild thesis
// for every open position that can take one now.
func BuildPositionTheses(ctx context.Context, pool *pgxpool.Pool, pid string, only []string, now time.Time) ([]PositionResult, error) {
	if killOn(ctx, pool) {
		return nil, ErrKillSwitch
	}
	rows, err := openPositions(ctx, pool, pid)
	if err != nil {
		return nil, err
	}
	pick := map[string]bool{}
	for _, s := range only {
		pick[s] = true
	}
	out := []PositionResult{}
	for _, r := range rows {
		if len(pick) > 0 && !pick[r.SubjectID] {
			continue
		}
		res := PositionResult{SubjectID: r.SubjectID, Name: r.Ticker}
		id, _, err := BuildPositionThesis(ctx, pool, pid, r.SubjectID, "portfolio_batch", now)
		if err != nil {
			res.Status, res.Why = "refused", err.Error()
		} else {
			res.Status, res.JobID = "queued", id
		}
		out = append(out, res)
	}
	return out, nil
}

// ---- handlers ----

func (a *api) positionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/portfolio/positions/research", a.positionsResearch)
	mux.HandleFunc("POST /api/portfolio/positions/research", a.write(a.researchPositions))
	mux.HandleFunc("POST /api/portfolio/positions/theses", a.write(a.buildPositionTheses))
	mux.HandleFunc("GET /api/portfolio/positions/{subject}/research", a.positionResearchPreview)
	mux.HandleFunc("POST /api/portfolio/positions/{subject}/research", a.write(a.researchPosition))
	mux.HandleFunc("POST /api/portfolio/positions/{subject}/thesis", a.write(a.buildPositionThesis))
}

func (a *api) positionsResearch(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	out, err := PositionsResearch(r.Context(), a.pool, pid, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// bookBody reads {portfolio_id, subject_ids?} (portfolioId in the query works too).
func (a *api) bookBody(w http.ResponseWriter, r *http.Request) (string, []string, bool) {
	var in struct {
		PortfolioID string   `json:"portfolio_id"`
		SubjectIDs  []string `json:"subject_ids"`
	}
	_ = decode(r, &in)
	raw := strings.TrimSpace(in.PortfolioID)
	if raw == "" {
		raw = r.URL.Query().Get("portfolioId")
	}
	pid, err := a.portfolioID(r.Context(), raw)
	if err != nil {
		fail(w, err)
		return "", nil, false
	}
	for _, s := range in.SubjectIDs {
		if !uuidRe.MatchString(s) {
			writeErr(w, http.StatusBadRequest, "subject_ids must be asset ids")
			return "", nil, false
		}
	}
	return pid, in.SubjectIDs, true
}

func (a *api) positionResearchPreview(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	p, err := PreviewPositionResearch(r.Context(), a.pool, pid, r.PathValue("subject"), time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) researchPosition(w http.ResponseWriter, r *http.Request) {
	pid, _, ok := a.bookBody(w, r)
	if !ok {
		return
	}
	res, err := ResearchPosition(r.Context(), a.pool, pid, r.PathValue("subject"), "portfolio", time.Now().UTC())
	switch {
	case errors.Is(err, ErrAlreadyQueued):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "job": res.Job})
		return
	case errors.Is(err, ErrNotResearchable):
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (a *api) researchPositions(w http.ResponseWriter, r *http.Request) {
	pid, only, ok := a.bookBody(w, r)
	if !ok {
		return
	}
	out, err := ResearchPositions(r.Context(), a.pool, pid, only, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	n := 0
	for _, x := range out {
		if x.Status == "queued" {
			n++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": n, "results": out})
}

func (a *api) buildPositionThesis(w http.ResponseWriter, r *http.Request) {
	pid, _, ok := a.bookBody(w, r)
	if !ok {
		return
	}
	id, pt, err := BuildPositionThesis(r.Context(), a.pool, pid, r.PathValue("subject"), "portfolio", time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "kind": "thesis_build", "subject_id": r.PathValue("subject"), "action": pt.Action})
}

func (a *api) buildPositionTheses(w http.ResponseWriter, r *http.Request) {
	pid, only, ok := a.bookBody(w, r)
	if !ok {
		return
	}
	out, err := BuildPositionTheses(r.Context(), a.pool, pid, only, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	n := 0
	for _, x := range out {
		if x.Status == "queued" {
			n++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": n, "results": out})
}
