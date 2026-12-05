package portfolio

// Research from the Watchlists page: "Research this" on any item of any
// list (a coin, token, protocol, project or stock; a Mandate pick when it
// was never researched or its research is older than RecentDays), a batch
// of ticked items, and the per list switch "Research coins I add to this
// list". Both queue one deep dive (a research job, the kind POST /api/jobs
// already accepts) for the item's subject, with the subject's id on the job
// so its progress and report can be shown on the card. The duplicate rule
// holds everywhere: never a second deep dive for a subject while one is
// queued or running, checked under a lock on the subject row so two clicks
// cannot both queue one. The switch also respects the kill switch and
// today's budget; a press of the button is the operator's own choice and
// only refuses under the kill switch. Nothing here calls an AI service: a
// queued job waits for the worker, and while every AI service is off it
// waits in the queue.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// DeepDiveKind is the job kind of one deep dive (api.JobKinds lists it;
// a test keeps the two in step).
const DeepDiveKind = "research"

var (
	// ErrAlreadyQueued is a deep dive asked for while one is queued or running.
	ErrAlreadyQueued = errors.New("a deep dive for this asset is already queued or running")
	// ErrNotResearchable is a currency or cash: there is nothing to research.
	ErrNotResearchable = errors.New("research works for coins, tokens, protocols, projects and stocks, not currencies or cash")
	// ErrRecentlyResearched is a Mandate pick researched in the last
	// RecentDays: Mandate researches its own picks, so another deep dive
	// waits until that research is old.
	ErrRecentlyResearched = errors.New("Mandate researched this pick less than 14 days ago")
	// ErrKillSwitch is a deep dive asked for while the kill switch is on.
	ErrKillSwitch = errors.New("the kill switch is on, so nothing new is researched")
)

// Researchable says whether the research pipeline can take a subject kind:
// the crypto kinds read the crypto researchers, a stock the equity ones
// (SEC EDGAR filings, XBRL fundamentals, Form 4 insiders).
func Researchable(kind string) bool {
	switch strings.ToLower(kind) {
	case "token", "memecoin", "coin", "project", "protocol", "stock":
		return true
	}
	return false
}

// RecentDays is how old a Mandate pick's research must be before Research
// this offers another deep dive ("Research again").
const RecentDays = 14

// JobRef is one research job.
type JobRef struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// OpenDeepDive returns the subject's queued or running deep dive, if any.
func OpenDeepDive(ctx context.Context, q rowQuerier, subjectID string) (*JobRef, error) {
	var j JobRef
	err := q.QueryRow(ctx, `select j.id::text, j.status, j.created_at, j.started_at from subjects s join jobs j on `+openJobMatch+`
		where s.id = $1 and j.status in ('queued', 'running') order by j.created_at limit 1`, subjectID).
		Scan(&j.ID, &j.Status, &j.CreatedAt, &j.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// QueueResult is what a queue attempt did.
type QueueResult struct {
	Job      *JobRef `json:"job"`
	Existing bool    `json:"existing"`
}

// QueueDeepDive queues one deep dive for a subject, or answers the open one
// with ErrAlreadyQueued. trigger names who asked (watchlist, list_add).
func QueueDeepDive(ctx context.Context, pool *pgxpool.Pool, subjectID, trigger, actor string) (*QueueResult, error) {
	if killOn(ctx, pool) {
		return nil, ErrKillSwitch
	}
	var res QueueResult
	var name string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var kind string
		var ident *string
		if err := tx.QueryRow(ctx, `select kind, identifier, coalesce(name, symbol, identifier, '') from subjects where id = $1 for update`, subjectID).
			Scan(&kind, &ident, &name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if !Researchable(kind) {
			return ErrNotResearchable
		}
		if (ident == nil || *ident == "") && name == "" {
			return fmt.Errorf("%w: the asset has no address, ticker, id or name to research", ErrNotFound)
		}
		open, err := OpenDeepDive(ctx, tx, subjectID)
		if err != nil {
			return err
		}
		if open != nil {
			res = QueueResult{Job: open, Existing: true}
			return ErrAlreadyQueued
		}
		// The subject exactly as the worker upserts it (kind, chain,
		// identifier, name), so the deep dive lands on this subject.
		var j JobRef
		// Research this coin and a list's research on add are the operator's
		// own asks: they go in the operator's lane (queue.PriorityYou).
		if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by)
			select $2, jsonb_build_object('kind', s.kind, 'chain', s.chain, 'identifier', s.identifier, 'name', s.name, 'url', s.url,
			       'trigger', $3::text), $4::int, s.id, 'you'
			from subjects s where s.id = $1 returning id::text, status, created_at`, subjectID, DeepDiveKind, trigger, queue.PriorityYou).
			Scan(&j.ID, &j.Status, &j.CreatedAt); err != nil {
			return err
		}
		res = QueueResult{Job: &j}
		return nil
	})
	if errors.Is(err, ErrAlreadyQueued) {
		return &res, err
	}
	if err != nil {
		return nil, err
	}
	who := events.ActorYou
	if actor == "mandate" {
		who = events.ActorScheduler
	}
	events.EmitAs(ctx, pool, who, "", "research.queued", "subject", subjectID, map[string]any{
		"subject": name, "job_id": res.Job.ID, "trigger": trigger, "kind": DeepDiveKind})
	return &res, nil
}

func killOn(ctx context.Context, q rowQuerier) bool {
	var on bool
	_ = q.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&on)
	return on
}

// ResearchPreview is what the confirm dialog says before a deep dive is
// queued: the open one, when the asset was last researched, the expected
// cost, whether an AI service is on, and where the Deep research budget and
// pause stand (a deep dive queued while the budget is spent waits for the
// reset).
type ResearchPreview struct {
	ItemID         string                 `json:"item_id"`
	SubjectID      string                 `json:"subject_id"`
	Name           string                 `json:"name"`
	Kind           string                 `json:"kind"`
	Researchable   bool                   `json:"researchable"`
	Why            string                 `json:"why,omitempty"` // why it cannot be queued, when it cannot
	MandatePick    bool                   `json:"mandate_pick"`
	Open           *JobRef                `json:"open"`
	LastResearched *time.Time             `json:"last_researched"`
	LastReportID   string                 `json:"last_report_id,omitempty"`
	Cost           settings.DeepDiveQuote `json:"cost"`
	Budget         ResearchBudget         `json:"budget"`
}

// ResearchBudget is the Deep research stage as a queued deep dive meets it.
type ResearchBudget struct {
	Has       bool    `json:"has_budget"`
	BudgetUSD float64 `json:"budget_usd"`
	SpentUSD  float64 `json:"spent_usd"`
	LeftUSD   float64 `json:"left_usd"`
	// Spent: a new deep dive cannot start today (the stage reached its
	// budget, or has less left than one usually costs, or the daily cap is
	// reached); one queued now starts after the reset.
	Spent bool `json:"spent"`
	// Paused: the operator (or Mandate at the budget, with at_cap stop)
	// paused Deep research; a queued deep dive waits for the resume.
	Paused   bool   `json:"paused"`
	PausedBy string `json:"paused_by,omitempty"`
	// Halted: the kill switch or Pause everything.
	Halted   bool       `json:"halted"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	Until    string     `json:"until,omitempty"` // "00:00 UTC (1:00 pm NZ)"
	Sentence string     `json:"sentence"`
	// Fits is how many deep dives at the expected cost today's budget still
	// starts (the batch dialog says the rest wait for the reset); -1 when it
	// cannot be sized.
	Fits int `json:"fits"`
}

// ReadResearchBudget reads the Deep research stage's budget, pause and the
// daily cap now, in the controls words.
func ReadResearchBudget(ctx context.Context, pool *pgxpool.Pool, perDive *decimal.Decimal) ResearchBudget {
	rb := ResearchBudget{Fits: -1}
	now := time.Now().UTC()
	ps, _ := controls.Read(ctx, pool)
	if p := ps["research"]; p.Paused {
		rb.Paused, rb.PausedBy = true, p.By
	}
	rb.Halted = ps[controls.All].Paused || killOn(ctx, pool)
	l, err := controls.LoadLedger(ctx, pool, now)
	if err == nil {
		a := l.Stages["research"]
		rb.Has, rb.BudgetUSD, rb.SpentUSD, rb.LeftUSD = a.Has, a.BudgetUSD, a.SpentUSD, a.LeftUSD
		reset := l.ResetsAt
		rb.ResetsAt, rb.Until = &reset, controls.ResetWords(reset)
		_, held := l.Holds()["research"]
		rb.Spent = held || l.AtCap
		left := math.Inf(1)
		if a.Has {
			left = a.LeftUSD
		}
		if l.DailyUSD > 0 {
			left = math.Min(left, math.Max(0, l.DailyUSD-l.Counted))
		}
		if perDive != nil && perDive.IsPositive() && !math.IsInf(left, 1) {
			per, _ := perDive.Float64()
			rb.Fits = int(math.Floor(left/per + 1e-9))
			if rb.Spent {
				rb.Fits = 0
			}
		}
	}
	switch {
	case rb.Halted:
		rb.Sentence = "Nothing new starts while the kill switch or Pause everything is on, so it waits in the queue until you resume."
	case rb.Paused:
		by := "you"
		if rb.PausedBy != "" && rb.PausedBy != "you" {
			by = "the desk, at its budget"
		}
		rb.Sentence = "Deep research is paused (by " + by + "), so it waits in the queue until you resume it in Controls."
	case rb.Spent && rb.Has:
		rb.Sentence = fmt.Sprintf("Today's Deep research budget is spent (%s of %s), so it is queued now and starts after the reset at %s.",
			controls.Money(rb.SpentUSD), controls.Money(rb.BudgetUSD), rb.Until)
	case rb.Spent:
		rb.Sentence = "Today's AI budget is spent, so it is queued now and starts after the reset at " + rb.Until + "."
	case rb.Has:
		rb.Sentence = fmt.Sprintf("Deep research has %s of its %s left today.", controls.Money(rb.LeftUSD), controls.Money(rb.BudgetUSD))
	}
	return rb
}

// PreviewResearch builds the preview for one list item.
func PreviewResearch(ctx context.Context, pool *pgxpool.Pool, itemID string) (*ResearchPreview, error) {
	p := ResearchPreview{ItemID: itemID}
	var rid *string
	var owner string
	err := pool.QueryRow(ctx, `select i.subject_id::text, s.kind, coalesce(s.symbol, s.name, s.identifier, ''), w.owner,
			(select max(r.created_at) from reports r where r.subject_id = s.id),
			(select r.id::text from reports r where r.subject_id = s.id order by r.created_at desc limit 1)
		from watchlist_items i join subjects s on s.id = i.subject_id join watchlists w on w.id = i.watchlist_id where i.id = $1`, itemID).
		Scan(&p.SubjectID, &p.Kind, &p.Name, &owner, &p.LastResearched, &rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if rid != nil {
		p.LastReportID = *rid
	}
	p.MandatePick = owner == "mandate"
	p.Researchable = Researchable(p.Kind)
	if !p.Researchable {
		p.Why = "Research works for coins, tokens, protocols, projects and stocks, not currencies or cash."
	} else if p.MandatePick && recent(p.LastResearched, time.Now()) {
		p.Researchable = false
		p.Why = fmt.Sprintf("We researched this pick %s; Research again opens %d days after its last report.",
			daysAgo(*p.LastResearched, time.Now()), RecentDays)
	}
	if p.Open, err = OpenDeepDive(ctx, pool, p.SubjectID); err != nil {
		return nil, err
	}
	if p.Cost, err = settings.DeepDiveCostFor(ctx, pool, p.Kind); err != nil {
		return nil, err
	}
	p.Budget = ReadResearchBudget(ctx, pool, p.Cost.USD)
	return &p, nil
}

// recent is a report inside the RecentDays window.
func recent(at *time.Time, now time.Time) bool {
	return at != nil && now.Sub(*at) < RecentDays*24*time.Hour
}

func daysAgo(at, now time.Time) string {
	d := int(now.Sub(at).Hours() / 24)
	switch {
	case d <= 0:
		return "today"
	case d == 1:
		return "yesterday"
	}
	return fmt.Sprintf("%d days ago", d)
}

// ResearchItem queues a deep dive for one list item's subject. A Mandate
// pick researched in the last RecentDays is refused (Mandate keeps its
// own picks researched); an item the operator added can always be
// researched again.
func ResearchItem(ctx context.Context, pool *pgxpool.Pool, itemID string) (*QueueResult, error) {
	var sid, owner string
	var last *time.Time
	if err := pool.QueryRow(ctx, `select i.subject_id::text, w.owner, (select max(r.created_at) from reports r where r.subject_id = i.subject_id)
		from watchlist_items i join watchlists w on w.id = i.watchlist_id where i.id = $1`, itemID).Scan(&sid, &owner, &last); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if owner == "mandate" && recent(last, time.Now()) {
		return nil, ErrRecentlyResearched
	}
	return QueueDeepDive(ctx, pool, sid, "watchlist", "user")
}

// BatchPreview is the batch dialog's preview: each ticked item's own
// preview, what the queueable ones cost together and the budget they meet.
type BatchPreview struct {
	Items    []ResearchPreview `json:"items"`
	Count    int               `json:"count"`     // how many would be queued
	TotalUSD *decimal.Decimal  `json:"total_usd"` // their expected cost together
	Skipped  int               `json:"skipped"`   // ticked but not queueable (open, recent, not researchable)
	Budget   ResearchBudget    `json:"budget"`
}

// MaxBatch is the most items one batch takes.
const MaxBatch = 25

// PreviewBatch previews a batch of list items.
func PreviewBatch(ctx context.Context, pool *pgxpool.Pool, itemIDs []string) (*BatchPreview, error) {
	if len(itemIDs) == 0 {
		return nil, fmt.Errorf("%w: tick at least one item", ErrNotFound)
	}
	if len(itemIDs) > MaxBatch {
		return nil, fmt.Errorf("a batch takes at most %d items", MaxBatch)
	}
	out := BatchPreview{Items: []ResearchPreview{}}
	total := decimal.Zero
	sized := false
	var per *decimal.Decimal
	for _, id := range itemIDs {
		p, err := PreviewResearch(ctx, pool, id)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, *p)
		if !p.Researchable || p.Open != nil {
			out.Skipped++
			continue
		}
		out.Count++
		if p.Cost.USD != nil {
			total = total.Add(*p.Cost.USD)
			sized = true
			if per == nil {
				per = p.Cost.USD
			}
		}
	}
	if sized {
		t := total.Round(4)
		out.TotalUSD = &t
	}
	out.Budget = ReadResearchBudget(ctx, pool, per)
	return &out, nil
}

// BatchResult is one item's outcome in a batch.
type BatchResult struct {
	ItemID string  `json:"item_id"`
	Name   string  `json:"name"`
	Job    *JobRef `json:"job,omitempty"`
	Status string  `json:"status"` // queued, already_queued, refused
	Why    string  `json:"why,omitempty"`
}

// ResearchBatch queues a deep dive for each ticked item, in the order given,
// through the same rules as one: the operator's lane, never twice at once,
// a recent Mandate pick refused. A refusal of one never stops the others.
func ResearchBatch(ctx context.Context, pool *pgxpool.Pool, itemIDs []string) ([]BatchResult, error) {
	if len(itemIDs) == 0 {
		return nil, fmt.Errorf("%w: tick at least one item", ErrNotFound)
	}
	if len(itemIDs) > MaxBatch {
		return nil, fmt.Errorf("a batch takes at most %d items", MaxBatch)
	}
	if killOn(ctx, pool) {
		return nil, ErrKillSwitch
	}
	out := []BatchResult{}
	for _, id := range itemIDs {
		r := BatchResult{ItemID: id}
		_ = pool.QueryRow(ctx, `select coalesce(s.symbol, s.name, s.identifier, '') from watchlist_items i join subjects s on s.id = i.subject_id
			where i.id = $1`, id).Scan(&r.Name)
		res, err := ResearchItem(ctx, pool, id)
		switch {
		case errors.Is(err, ErrAlreadyQueued):
			r.Status, r.Why = "already_queued", err.Error()
			if res != nil {
				r.Job = res.Job
			}
		case err != nil:
			r.Status, r.Why = "refused", err.Error()
		default:
			r.Status, r.Job = "queued", res.Job
		}
		out = append(out, r)
	}
	return out, nil
}

// AutoResearch is the list switch's step after a new item lands: queue a
// deep dive when the switch is on, the coin can be researched, nothing is
// open for it, the kill switch is off and today's budget has room for one
// more at the expected cost. Otherwise the reason is kept on the row
// (research_note) so the card can say why. Returns the job or nil.
func AutoResearch(ctx context.Context, pool *pgxpool.Pool, itemID string) (*JobRef, string) {
	var on bool
	var sid, kind string
	if err := pool.QueryRow(ctx, `select w.research_on_add, i.subject_id::text, s.kind from watchlist_items i
		join watchlists w on w.id = i.watchlist_id join subjects s on s.id = i.subject_id where i.id = $1`, itemID).Scan(&on, &sid, &kind); err != nil || !on {
		return nil, ""
	}
	var quote *settings.DeepDiveQuote
	if q, err := settings.DeepDiveCostFor(ctx, pool, kind); err == nil {
		quote = &q
	}
	note := autoNote(kind, killOn(ctx, pool), quote)
	var job *JobRef
	if note == "" {
		res, err := QueueDeepDive(ctx, pool, sid, "list_add", "mandate")
		switch {
		case errors.Is(err, ErrAlreadyQueued):
			note = "A deep dive for it was already queued, so no second one was."
		case err != nil:
			note = "Not researched: " + err.Error() + "."
		default:
			job = res.Job
		}
	}
	var noteArg any
	if note != "" {
		noteArg = note
	}
	_, _ = pool.Exec(ctx, `update watchlist_items set research_note = $2 where id = $1`, itemID, noteArg)
	return job, note
}

// autoNote is why the switch would not queue a deep dive, or "" when it
// may: research reads crypto sources, the kill switch stops new work, and
// the day's budget must have room for one more at the expected cost.
func autoNote(kind string, kill bool, q *settings.DeepDiveQuote) string {
	switch {
	case !Researchable(kind):
		return "Not researched: research works for coins, tokens, protocols, projects and stocks."
	case kill:
		return "Not researched: the kill switch is on."
	case q != nil && q.DailyUSD != nil:
		need := decimal.Zero
		if q.USD != nil {
			need = *q.USD
		}
		if q.SpentToday.Add(need).GreaterThan(*q.DailyUSD) {
			return "Not researched: today's budget has no room for another deep dive."
		}
	}
	return ""
}

// SetResearchOnAdd turns a list's switch on or off and answers the old
// value, so the console can offer Undo. The switch is the operator's; the
// change is on the tape.
func SetResearchOnAdd(ctx context.Context, pool *pgxpool.Pool, listID string, on bool) (bool, error) {
	var was bool
	var name string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select research_on_add, name from watchlists where id = $1 for update`, listID).Scan(&was, &name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		_, err := tx.Exec(ctx, `update watchlists set research_on_add = $2 where id = $1`, listID, on)
		return err
	})
	if err != nil {
		return false, err
	}
	if was != on {
		events.EmitAs(ctx, pool, events.ActorYou, "", "watchlist.research_on_add", "watchlist", listID, map[string]any{
			"list": name, "from": was, "to": on})
	}
	return was, nil
}
