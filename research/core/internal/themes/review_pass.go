package themes

// The daily theme review's pass: reading each theme's facts, storing the
// review, the notes and the one rebuild (review.go says what and why).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// The review's default slot (UTC), after the thesis checks at 21:30, its
// loop name, its switches and its rebuild limits.
const (
	ReviewHour, ReviewMinute = 21, 45
	ReviewLoopName           = "themes.review"
	ReviewKnob               = "themes_review_enabled"
	ReviewAICapKnob          = "themes_review_ai_cap"
	// RebuildsPerDay is the most thesis rebuilds the review asks for a day
	// (the operator's default, 20 Oct 2026).
	RebuildsPerDay = 1
	// RebuildCooldown keeps the review from asking twice for one theme.
	RebuildCooldown = 7 * 24 * time.Hour
	// RebuildJobReason is the reason a review's thesis_build carries.
	RebuildJobReason = "theme_review"
)

// ErrReviewOff is a pass asked for while the review is switched off.
var ErrReviewOff = errors.New("the daily theme review is off; turn it on in its settings first")

// ReviewResult is what one pass did.
type ReviewResult struct {
	ReviewID string         `json:"review_id"`
	Day      string         `json:"day"`
	Themes   int            `json:"themes"`
	Changed  int            `json:"changed"`
	Notes    int            `json:"notes"`
	Rebuilds int            `json:"rebuilds"`
	Upside   int            `json:"upside"`
	Held     []string       `json:"held,omitempty"`
	Stages   map[string]int `json:"stages"`
	Line     string         `json:"line"`
	Skipped  string         `json:"skipped,omitempty"`
}

var reviewMu sync.Mutex

// ---- reading the facts ----

func ptr(v float64) *float64 { return &v }

// readingOn is the newest reading at or before d.
func readingOn(days []BasketReading, d time.Time) (BasketReading, bool) {
	for i := len(days) - 1; i >= 0; i-- {
		if !days[i].Day.After(d) {
			return days[i], true
		}
	}
	return BasketReading{}, false
}

// ReadFacts reads one theme's facts on now, with its basket's last 90 days.
func ReadFacts(ctx context.Context, q DB, t Theme, now time.Time) (ThemeFacts, []BasketReading, error) {
	f := ThemeFacts{ThemeID: t.ID, Slug: t.Slug, Name: t.Name, Market: t.Market, Benchmark: BenchLabel(t.Market), Status: t.Status,
		Joined: []MemberRef{}, Left: []MemberRef{}, Conditions: []CondRef{}, Missing: []MemberRef{}}
	f.StatusUnchange = now.Sub(t.StatusAt) >= 24*time.Hour
	all, err := Members(ctx, q, t.ID, true)
	if err != nil {
		return f, nil, err
	}
	known := map[string]bool{}
	week := now.Add(-7 * 24 * time.Hour)
	for _, m := range all {
		known[m.Coin] = true
		ref := MemberRef{ID: m.Coin, Symbol: m.Symbol}
		if mc := numF(m.Numbers, "market_cap"); mc != nil {
			ref.MarketCap = mc
		}
		if m.Removed != nil {
			if m.Removed.After(week) {
				f.Left = append(f.Left, ref)
			}
			continue
		}
		if m.Role == string(Exclude) {
			continue
		}
		f.Members++
		if m.Role == string(Leader) && f.LeaderID == "" {
			f.LeaderID, f.Leader = m.Coin, firstNonEmpty(m.Symbol, TickerOf(m.Coin), m.Coin)
		}
		// joined since the theme opened: its founding members are not news
		if m.Added.After(week) && m.Added.After(t.Detected.Add(24*time.Hour)) {
			f.Joined = append(f.Joined, ref)
		}
	}
	// the previous review's reading of the theme
	var prevLeader, prevLeaderSym *string
	_ = q.QueryRow(ctx, `select i.stage, i.facts->>'leader_id', i.facts->>'leader' from theme_review_items i join theme_reviews r on r.id = i.review_id
		where i.theme_id = $1 and r.day < $2 order by r.day desc limit 1`, t.ID, Day(now)).Scan(&f.PrevStage, &prevLeader, &prevLeaderSym)
	if prevLeader != nil {
		f.PrevLeaderID = *prevLeader
	}
	if prevLeaderSym != nil {
		f.PrevLeader = *prevLeaderSym
	}

	// the basket, from Mandate's own history
	ser, bench, last, err := ThemeSeries(ctx, q, t, Day(now).AddDate(0, 0, -130))
	if err != nil {
		return f, nil, err
	}
	var days []BasketReading
	if !last.IsZero() {
		days = BasketDays(t.Market, ser, bench, last, 90)
		f.Day = last.Format("2006-01-02")
	}
	if n := len(days); n > 0 {
		cur := days[n-1]
		if cur.Has30 {
			f.Basket30, f.Breadth = ptr(round(cur.Basket30, 1)), ptr(round(cur.Breadth, 0))
		}
		if cur.Has7 {
			f.Basket7 = ptr(round(cur.Basket7, 1))
		}
		if cur.HasVol {
			f.VolRatio = ptr(round(cur.VolRatio, 2))
		}
		if ago, ok := readingOn(days[:n-1], last.AddDate(0, 0, -7)); ok && ago.Has30 && last.Sub(ago.Day) <= 10*24*time.Hour {
			f.Basket30Ago, f.BreadthAgo = ptr(round(ago.Basket30, 1)), ptr(round(ago.Breadth, 0))
		}
		if n >= 2 && days[n-2].HasVol {
			f.VolRatioPrev = ptr(round(days[n-2].VolRatio, 2))
		}
		var b30 []float64
		for _, r := range days {
			if r.Has30 {
				b30 = append(b30, r.Basket30)
			}
		}
		f.RollingOver, f.FallDays = RollingOver(b30)
	}

	// the category's share of the crypto market
	if t.Market != "stocks" && len(t.Categories) > 0 {
		f.ShareChange, f.ShareDays = shareChange(ctx, q, t.Categories)
	}

	// the thesis and its conditions
	var created time.Time
	var horizon int
	var version int
	if err := q.QueryRow(ctx, `select id::text, created_at, coalesce(horizon_months, 0), version from thesis where subject_id = $1 and status in ('active', 'broken')
		order by version desc limit 1`, t.SubjectID).Scan(&f.ThesisID, &created, &horizon, &version); err == nil {
		age := int(now.Sub(created).Hours() / 24)
		f.ThesisAge, f.HorizonMonths = &age, horizon
		if horizon > 0 {
			end := created.AddDate(0, horizon, 0)
			f.HorizonEnds = end.UTC().Format("2 Jan")
			f.PastHalf = now.After(created.Add(end.Sub(created) / 2))
		}
		_ = q.QueryRow(ctx, `select exists (select 1 from thesis where subject_id = $1 and status = 'proposed' and version > $2)`, t.SubjectID, version).Scan(&f.ProposedWaits)
		ps, err := predicates(ctx, q, f.ThesisID)
		if err != nil {
			return f, days, err
		}
		flags, err := ConditionFlags(ctx, q, f.ThesisID, days)
		if err != nil {
			return f, days, err
		}
		by := map[string]CondFlag{}
		for _, fl := range flags {
			by[fl.ID] = fl
		}
		for _, p := range ps {
			c := CondRef{ID: p.ID, Claim: p.Claim, Severity: p.Severity, State: p.State, Last: shortReading(p.LastValue)}
			if fl, ok := by[p.ID]; ok {
				c.Faulty, c.Loose = fl.Faulty, fl.Loose
			}
			f.Conditions = append(f.Conditions, c)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return f, days, err
	}

	// coins above the floor in the category that the theme does not hold
	if t.Market != "stocks" {
		f.Missing, f.MissingCount = missingMembers(ctx, q, t.Categories, known)
	}

	// news, once GDELT has been read for it in the last week
	var readDay *time.Time
	_ = q.QueryRow(ctx, `select max(day) from theme_news_reads where theme_id = $1 and ok and day > $2`, t.ID, Day(now).AddDate(0, 0, -7)).Scan(&readDay)
	if readDay != nil {
		counts := map[time.Time]float64{}
		if rows, err := q.Query(ctx, `select day, articles from theme_news_daily where theme_id = $1 and day > $2::date - 28 and day <= $2`, t.ID, *readDay); err == nil {
			for rows.Next() {
				var d time.Time
				var n int
				if rows.Scan(&d, &n) == nil {
					counts[Day(d)] = float64(n)
				}
			}
			rows.Close()
		}
		var series []float64
		for k := 27; k >= 0; k-- {
			series = append(series, counts[Day(*readDay).AddDate(0, 0, -k)])
		}
		if r, _, ok := NewsVelocity(series); ok {
			f.NewsRatio = ptr(round(r, 2))
			f.NewsReadAt = readDay.Format("2006-01-02")
		}
	}
	return f, days, nil
}

// shortReading trims a stored reading to a few figures ("0.749").
func shortReading(s string) string {
	s = strings.TrimSpace(s)
	var v float64
	if _, err := fmt.Sscan(s, &v); err == nil && s != "" {
		a := math.Abs(v)
		switch {
		case a >= 100:
			return trim(v, 0)
		case a >= 10:
			return trim(v, 1)
		}
		return trim(v, 3)
	}
	return s
}

// shareChange is the categories' summed market cap over the whole market's,
// from the newest snapshot back as far as 30 days (at least 7).
func shareChange(ctx context.Context, q DB, cats []string) (*float64, int) {
	rows, err := q.Query(ctx, `select c.day, sum(c.market_cap)::float8, max(m.total_market_cap)::float8 from category_snapshots c
		join market_daily m on m.day = c.day where c.category_id = any($1) and c.market_cap is not null and m.total_market_cap > 0
		group by c.day order by c.day`, cats)
	if err != nil {
		return nil, 0
	}
	defer rows.Close()
	type pt struct {
		day   time.Time
		share float64
	}
	var pts []pt
	for rows.Next() {
		var d time.Time
		var mc, tot float64
		if rows.Scan(&d, &mc, &tot) == nil && tot > 0 && mc > 0 {
			pts = append(pts, pt{Day(d), mc / tot})
		}
	}
	if len(pts) < 2 {
		return nil, 0
	}
	last := pts[len(pts)-1]
	var first *pt
	for i := range pts {
		if !pts[i].day.Before(last.day.AddDate(0, 0, -30)) {
			first = &pts[i]
			break
		}
	}
	if first == nil {
		return nil, 0
	}
	n := int(last.day.Sub(first.day).Hours() / 24)
	if n < 7 || first.share <= 0 {
		return nil, 0
	}
	return ptr(round((last.share/first.share-1)*100, 1)), n
}

// missingMembers are the coins of the theme's categories (the newest cached
// CoinGecko read of each) above the member floor that the theme does not
// have, largest first: at most 5 named, all counted.
func missingMembers(ctx context.Context, q DB, cats []string, known map[string]bool) ([]MemberRef, int) {
	out := []MemberRef{}
	seen := map[string]bool{}
	for _, c := range cats {
		if ETFOfCategory(c) != "" {
			continue
		}
		var body []byte
		if q.QueryRow(ctx, `select body from coingecko_reads where kind = 'category_members' and key = $1`, c).Scan(&body) != nil {
			continue
		}
		var ms []cachedMarket
		if json.Unmarshal(body, &ms) != nil {
			continue
		}
		for _, m := range ms {
			if m.ID == "" || m.ID == BTC || known[m.ID] || seen[m.ID] || m.MarketCap < MinMemberMcap {
				continue
			}
			seen[m.ID] = true
			mc := m.MarketCap
			out = append(out, MemberRef{ID: m.ID, Symbol: m.Symbol, MarketCap: &mc})
		}
	}
	sort.Slice(out, func(i, j int) bool { return *out[i].MarketCap > *out[j].MarketCap })
	n := len(out)
	if len(out) > 5 {
		out = out[:5]
	}
	return out, n
}

// ---- the pass ----

// reviewThemes are the themes a review reads: every one not dismissed, and
// the ones that ended in the last week (so the turn to Ended is reported).
func reviewThemes(ctx context.Context, q DB, now time.Time) ([]Theme, error) {
	all, err := List(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []Theme
	for _, t := range all {
		switch t.Status {
		case "candidate", "proposed", "active", "weakening":
			out = append(out, t)
		case "invalidated", "expired":
			if now.Sub(t.StatusAt) < 7*24*time.Hour {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// RunReview runs one pass now. trigger is schedule or you.
func RunReview(ctx context.Context, pool *pgxpool.Pool, trigger string, now time.Time) (*ReviewResult, error) {
	now = now.UTC()
	day := Day(now).Format("2006-01-02")
	if killSwitch(ctx, pool) || controls.Halted(ctx, pool) {
		return &ReviewResult{Day: day, Skipped: "the kill switch or Pause everything is on"}, Conflict{"The kill switch or Pause everything is on; nothing is reviewed until you resume."}
	}
	if controls.Stopped(ctx, pool, "themes") {
		return &ReviewResult{Day: day, Skipped: "Themes is off"}, Conflict{"Themes is off or paused; turn it on in Controls first."}
	}
	reviewMu.Lock()
	defer reviewMu.Unlock()
	var rid string
	if err := pool.QueryRow(ctx, `insert into theme_reviews (day, trigger) values ($1, $2)
		on conflict (day) do update set started_at = now(), finished_at = null, status = 'running', trigger = excluded.trigger, error = null
		returning id::text`, day, trigger).Scan(&rid); err != nil {
		return nil, err
	}
	res, err := runReview(ctx, pool, rid, now)
	if err != nil {
		_, _ = pool.Exec(ctx, `update theme_reviews set status = 'failed', finished_at = now(), error = $2 where id = $1`, rid, err.Error())
		return nil, err
	}
	res.ReviewID, res.Day = rid, day
	sum, _ := json.Marshal(res)
	if _, err := pool.Exec(ctx, `update theme_reviews set status = 'done', finished_at = now(), themes = $2, changed = $3, notes = $4, rebuilds = $5,
		line = $6, summary = $7 where id = $1`, rid, res.Themes, res.Changed, res.Notes, res.Rebuilds, res.Line, sum); err != nil {
		return nil, err
	}
	actor := events.ActorScheduler
	if trigger == "you" {
		actor = events.ActorYou
	}
	events.EmitAs(ctx, pool, actor, events.Finished, "themes.review", "theme_review", rid, map[string]any{
		"line": res.Line, "day": day, "themes": res.Themes, "changed": res.Changed, "notes": res.Notes, "rebuilds": res.Rebuilds})
	if err := reviewDigest(ctx, pool, rid, res, now); err != nil {
		log.Printf("themes: review digest: %v", err)
	}
	return res, nil
}

type reviewItem struct {
	id      string
	theme   Theme
	facts   ThemeFacts
	stage   string
	changes []Change
}

func runReview(ctx context.Context, pool *pgxpool.Pool, rid string, now time.Time) (*ReviewResult, error) {
	res := &ReviewResult{Stages: map[string]int{StageEmerging: 0, StageBuilding: 0, StageLeading: 0, StageFading: 0, StageEnded: 0}}
	ts, err := reviewThemes(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, `delete from theme_review_items where review_id = $1 and note is null and note_job_id is null and rebuild_job_id is null`, rid); err != nil {
		return nil, err
	}
	var items []reviewItem
	for _, t := range ts {
		f, _, err := ReadFacts(ctx, pool, t, now)
		if err != nil {
			return nil, err
		}
		stage := StageOf(f)
		cs := Changes(f, stage)
		it := reviewItem{theme: t, facts: f, stage: stage, changes: cs}
		raw, _ := json.Marshal(f)
		chg, _ := json.Marshal(cs)
		var prev any
		if f.PrevStage != "" {
			prev = f.PrevStage
		}
		if err := pool.QueryRow(ctx, `insert into theme_review_items (review_id, theme_id, stage, prev_stage, changes, facts, line)
			values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (review_id, theme_id) do update set stage = excluded.stage, prev_stage = excluded.prev_stage, changes = excluded.changes,
				facts = excluded.facts, line = excluded.line
			returning id::text`, rid, t.ID, stage, prev, chg, raw, ChangeLine(cs)).Scan(&it.id); err != nil {
			return nil, err
		}
		items = append(items, it)
		res.Stages[stage]++
		if len(cs) > 0 {
			res.Changed++
		}
	}
	res.Themes = len(items)
	notes, held, err := queueNotes(ctx, pool, rid, items, now)
	if err != nil {
		return nil, err
	}
	res.Notes = notes
	res.Held = append(res.Held, held...)
	rb, rheld, err := queueRebuild(ctx, pool, items, now)
	if err != nil {
		return nil, err
	}
	res.Rebuilds = rb
	if rheld != "" {
		res.Held = append(res.Held, rheld)
	}
	// the upside pick for each adopted theme (upside.go), one a theme a day
	up, uheld, err := queueUpside(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	res.Upside = up
	if uheld != "" {
		res.Held = append(res.Held, uheld)
	}
	res.Line = reviewLine(res)
	return res, nil
}

func reviewLine(r *ReviewResult) string {
	if r.Themes == 0 {
		return "Daily theme review: no theme to review."
	}
	var parts []string
	for _, s := range []string{StageEmerging, StageBuilding, StageLeading, StageFading, StageEnded} {
		if n := r.Stages[s]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToLower(StageWordOf(s))))
		}
	}
	line := fmt.Sprintf("Daily theme review: %s (%s)", plural(r.Themes, "theme", "themes"), strings.Join(parts, ", "))
	switch r.Changed {
	case 0:
		line += "; nothing material changed"
	default:
		line += fmt.Sprintf("; %d changed", r.Changed)
	}
	if r.Notes > 0 {
		line += fmt.Sprintf(", %s queued", plural(r.Notes, "note", "notes"))
	}
	if r.Rebuilds > 0 {
		line += ", a thesis rebuild queued as a proposal"
	}
	if r.Upside > 0 {
		line += fmt.Sprintf(", %s queued", plural(r.Upside, "upside pick", "upside picks"))
	}
	return line + "."
}

// ---- the escalations ----

// NoteInTokens and NoteOutTokens size a theme note until enough ran: it
// reads the facts and the changes and writes two sentences.
const NoteInTokens, NoteOutTokens = 2000, 250

// themesHeld says why the Themes stage cannot spend now, or "".
func themesHeld(ctx context.Context, pool *pgxpool.Pool, now time.Time) string {
	if settings.AllOff(ctx, pool) {
		return "every AI service is off"
	}
	l, err := controls.LoadLedger(ctx, pool, now)
	if err != nil {
		return ""
	}
	if _, held := l.Holds()["theme_note"]; held {
		return "today's Themes budget is spent"
	}
	if l.AtCap {
		return "today's AI budget is spent"
	}
	return ""
}

// queueNotes queues a theme note for the themes that changed the most
// (weight ReviewMaterial or more), at most the day's cap counted from what
// was queued since midnight UTC, while the Themes budget has room.
func queueNotes(ctx context.Context, pool *pgxpool.Pool, rid string, items []reviewItem, now time.Time) (int, []string, error) {
	limit := knobs.Int(ctx, pool, ReviewAICapKnob)
	var used int
	if err := pool.QueryRow(ctx, `select count(*)::int from jobs where kind = 'theme_note' and created_at >= $1`, Day(now)).Scan(&used); err != nil {
		return 0, nil, err
	}
	var want []reviewItem
	for _, it := range items {
		if Weight(it.changes) < ReviewMaterial {
			continue
		}
		if it.stage == StageEnded && (it.facts.PrevStage == "" || it.facts.PrevStage == StageEnded) {
			continue
		}
		want = append(want, it)
	}
	if len(want) == 0 {
		return 0, nil, nil
	}
	sort.SliceStable(want, func(i, j int) bool { return Weight(want[i].changes) > Weight(want[j].changes) })
	room := limit - used
	if room <= 0 {
		return 0, []string{fmt.Sprintf("today's limit of %s is reached", plural(limit, "theme note", "theme notes"))}, nil
	}
	if why := themesHeld(ctx, pool, now); why != "" {
		return 0, []string{"notes wait: " + why}, nil
	}
	n := 0
	for _, it := range want {
		if n >= room {
			break
		}
		if err := queueNote(ctx, pool, rid, it); err != nil {
			return n, nil, err
		}
		n++
	}
	var held []string
	if len(want) > n {
		held = append(held, fmt.Sprintf("%s without a note: today's limit of %d", plural(len(want)-n, "theme", "themes"), limit))
	}
	return n, held, nil
}

// queueNote queues the theme's note, or points a note still waiting in the
// queue at today's item, so a theme never has two notes queued.
func queueNote(ctx context.Context, pool *pgxpool.Pool, rid string, it reviewItem) error {
	b, _ := json.Marshal(map[string]any{"review_id": rid, "review_item_id": it.id, "theme_id": it.theme.ID, "subject_id": it.theme.SubjectID, "reason": "daily theme review"})
	var jid string
	err := pool.QueryRow(ctx, `update jobs set subject = $2 where id = (select id from jobs where kind = 'theme_note' and subject_id = $1
		and status = 'queued' order by created_at limit 1) returning id::text`, it.theme.SubjectID, b).Scan(&jid)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ('theme_note', $1, 1, $2, 'mandate') returning id::text`,
			b, it.theme.SubjectID).Scan(&jid)
	}
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `update theme_review_items set note_job_id = $2 where id = $1`, it.id, jid)
	return err
}

// queueRebuild asks for at most RebuildsPerDay fresh theses a day, as
// proposals: the most urgent theme first (it turned Fading, then a new
// leader, then a condition no fair test), never twice for one theme within
// RebuildCooldown, never while a build is on its way or a proposal waits.
func queueRebuild(ctx context.Context, pool *pgxpool.Pool, items []reviewItem, now time.Time) (int, string, error) {
	type cand struct {
		it         reviewItem
		rule, why  string
		rank, wght int
	}
	order := map[string]int{"fading": 0, "leader": 1, "unfair": 2}
	var cs []cand
	for _, it := range items {
		rule, why := RebuildReason(it.facts, it.stage)
		if rule == "" {
			continue
		}
		cs = append(cs, cand{it, rule, why, order[rule], Weight(it.changes)})
	}
	if len(cs) == 0 {
		return 0, "", nil
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].rank != cs[j].rank {
			return cs[i].rank < cs[j].rank
		}
		return cs[i].wght > cs[j].wght
	})
	var used int
	if err := pool.QueryRow(ctx, `select count(*)::int from jobs where kind = 'thesis_build' and subject->>'reason' = $1 and created_at >= $2`,
		RebuildJobReason, Day(now)).Scan(&used); err != nil {
		return 0, "", err
	}
	if used >= RebuildsPerDay {
		return 0, fmt.Sprintf("today's limit of %d thesis rebuild is reached", RebuildsPerDay), nil
	}
	if controls.IsPaused(ctx, pool, "portfolio") {
		return 0, "a thesis rebuild waits: Portfolio jobs are paused", nil
	}
	if l, err := controls.LoadLedger(ctx, pool, now); err == nil {
		if _, held := l.Holds()["thesis_build"]; held || l.AtCap {
			return 0, "a thesis rebuild waits: the Portfolio jobs budget is spent today", nil
		}
	}
	for _, c := range cs {
		t := c.it.theme
		var busy bool
		if err := pool.QueryRow(ctx, `select exists (select 1 from jobs j where j.kind = 'thesis_build' and j.subject_id = $1
				and (j.status in ('queued', 'running') or (j.subject->>'reason' = $2 and j.created_at > $3)))`,
			t.SubjectID, RebuildJobReason, now.Add(-RebuildCooldown)).Scan(&busy); err != nil {
			return 0, "", err
		}
		if busy {
			continue
		}
		user := fmt.Sprintf("The daily theme review asks for a fresh thesis because %s. Write conditions that can fail and that hold "+
			"today with room to spare; this version is a proposal the operator accepts or rejects, and the current thesis stays until then.", c.why)
		b, _ := json.Marshal(map[string]any{"subject_id": t.SubjectID, "status": "proposed", "reason": RebuildJobReason, "force": true,
			"horizon_months": 3, "theme_id": t.ID, "user_reason": user, "rebuild_rule": c.rule})
		var jid string
		if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ('thesis_build', $1, 2, $2, 'mandate') returning id::text`,
			b, t.SubjectID).Scan(&jid); err != nil {
			return 0, "", err
		}
		if _, err := pool.Exec(ctx, `update theme_review_items set rebuild = $2, rebuild_job_id = $3 where id = $1`, c.it.id, c.why, jid); err != nil {
			return 0, "", err
		}
		_ = AddEvent(ctx, pool, t.ID, "thesis_queued", map[string]any{"line": "The daily review asked for a fresh thesis, as a proposal: " + c.why + ".",
			"reason": RebuildJobReason, "rule": c.rule, "job_id": jid})
		Narrate(ctx, pool, "Themes", events.Proposed, t, fmt.Sprintf("The daily review asked for a fresh %s thesis because %s; it comes back as a proposal for you.", t.Name, c.why),
			map[string]any{"job_id": jid, "rule": c.rule})
		return 1, "", nil
	}
	return 0, "", nil
}

// ---- the digest ----

// reviewDigest is the day's one notification (kind theme_review): every
// theme that changed, its stage and what changed. Nothing when nothing did.
func reviewDigest(ctx context.Context, pool *pgxpool.Pool, rid string, res *ReviewResult, now time.Time) error {
	if res.Changed == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `select t.name, i.stage, i.line from theme_review_items i join themes t on t.id = i.theme_id
		where i.review_id = $1 and i.changes <> '[]'::jsonb order by jsonb_array_length(i.changes) desc, t.name`, rid)
	if err != nil {
		return err
	}
	var lines []string
	for rows.Next() {
		var name, stage, line string
		if rows.Scan(&name, &stage, &line) == nil {
			lines = append(lines, fmt.Sprintf("%s (%s): %s", name, StageWordOf(stage), line))
		}
	}
	rows.Close()
	title := fmt.Sprintf("Daily theme review, %s: %d of %s changed", now.Format("2 Jan"), res.Changed, plural(res.Themes, "theme", "themes"))
	body := strings.Join(firstN(lines, 6), "\n")
	if res.Rebuilds > 0 {
		body += "\nA fresh thesis was asked for as a proposal; accept or reject it on the theme's page."
	}
	_, err = notify.Notify(ctx, pool, notify.N{Kind: notify.ThemeReview, Title: title, Body: body, Href: "/themes",
		Entity: "theme_review", EntityID: rid, DedupeKey: notify.Key(notify.ThemeReview, Day(now).Format("2006-01-02")),
		Payload: map[string]any{"review_id": rid, "changed": res.Changed, "themes": res.Themes, "notes": res.Notes, "rebuilds": res.Rebuilds}})
	return err
}

// ---- the schedule ----

// ReviewPass is one scheduled pass: nothing while the switch is off, the
// kill switch, Pause everything or the Themes stage is off.
func ReviewPass(ctx context.Context, pool *pgxpool.Pool) error {
	if !knobs.Bool(ctx, pool, ReviewKnob) {
		return nil
	}
	res, err := RunReview(ctx, pool, "schedule", time.Now())
	if err != nil {
		var c Conflict
		if errors.As(err, &c) {
			log.Printf("themes: review skipped: %s", c.Msg)
			return nil
		}
		log.Printf("themes: review: %v", err)
		return err
	}
	log.Printf("themes: %s", res.Line)
	return nil
}

func reviewLoop(ctx context.Context, pool *pgxpool.Pool) {
	loops.DailyAt(ctx, pool, ReviewLoopName, knobs.SlotOf(pool, "schedule_theme_review", ReviewHour, ReviewMinute),
		func(ctx context.Context) (time.Time, bool) {
			var t *time.Time
			if err := pool.QueryRow(ctx, `select max(started_at) from theme_reviews where trigger = 'schedule'`).Scan(&t); err != nil || t == nil {
				return time.Time{}, false
			}
			return t.UTC(), true
		},
		func(ctx context.Context, _ time.Time) error { return ReviewPass(ctx, pool) })
}
