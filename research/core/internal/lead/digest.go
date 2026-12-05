package lead

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/themes"
	"github.com/mide-clp/mandate/research/core/internal/validated"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// The daily digest, built in code. It reads the portfolio daily review,
// locked theses and their exit prompts, waiting thesis versions and
// failing conditions, the theme review, the radar and each adopted
// theme's upside picks (themes.LatestUpside, read directly), open
// notifications, budgets and caps, the book, Portfolio ideas, the sign-off
// queue and the research queue, and the lead's own past proposals with
// their decisions and outcomes. Every figure the model may cite is an
// evidence ref (E1, E2, ...) that points at the stored row it came from;
// every asset, thesis, idea, candidate, theme, list and book is a short
// ref (A1, H1, I1, C1, T1, W1, P1). The model never sees or writes an id,
// so it cannot aim an action at anything the digest did not offer.

// Evidence is one citable figure and the stored row behind it.
type Evidence struct {
	Ref    string `json:"ref"`
	Kind   string `json:"kind"`
	Table  string `json:"table"`
	RowID  string `json:"row_id"`
	Figure string `json:"figure"`
	Href   string `json:"href,omitempty"`
}

// Target is one thing the digest offers as an action target.
type Target struct {
	Ref       string `json:"ref"`
	Kind      string `json:"kind"` // asset, thesis, idea, candidate, theme, list, portfolio
	ID        string `json:"id"`
	SubjectID string `json:"subject_id,omitempty"`
	Label     string `json:"label"`
	Extra     string `json:"extra,omitempty"` // a status, a list owner
}

// Digest is what the lead reads. Sections is what the model sees; Index
// and Evidence resolve its refs back to rows and never reach the prompt as
// ids.
type Digest struct {
	Day      string                    `json:"day"`
	AsOf     time.Time                 `json:"as_of"`
	Sections map[string]any            `json:"sections"`
	Evidence []Evidence                `json:"evidence"`
	Index    map[string]Target         `json:"index"`
	Missing  []string                  `json:"missing,omitempty"` // sections that could not be read, and why
	Flags    []string                  `json:"flags,omitempty"`
	Counts   map[string]int            `json:"counts"`
	Quiet    bool                      `json:"quiet"` // nothing that could lead to a proposal
	Validity map[string]string         `json:"validated"`
	Meta     map[string]map[string]any `json:"meta,omitempty"` // per ref facts the validator reads (held, open dive, waiting thesis)
}

type builder struct {
	ctx       context.Context
	pool      *pgxpool.Pool
	now       time.Time
	d         *Digest
	n         map[string]int
	byID      map[string]string // kind:id to ref
	validated map[string]string
}

// UpsideFor reads a theme's newest upside pick (core/internal/themes, the
// table behind GET /api/themes/{id}/upside). A variable so a test can stand
// in for it; themes.ErrNoUpside is a theme with no pick yet.
var UpsideFor = func(ctx context.Context, q Querier, themeID string) (*themes.UpsidePick, error) {
	return themes.LatestUpside(ctx, q, themeID)
}

// BuildDigest reads everything the lead may reason over.
func BuildDigest(ctx context.Context, pool *pgxpool.Pool, now time.Time) (*Digest, error) {
	d := &Digest{Day: now.UTC().Format("2006-01-02"), AsOf: now.UTC(), Sections: map[string]any{}, Index: map[string]Target{},
		Counts: map[string]int{}, Meta: map[string]map[string]any{}}
	b := &builder{ctx: ctx, pool: pool, now: now.UTC(), d: d, n: map[string]int{}, byID: map[string]string{}}
	v, err := validated.Set(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("validated set: %w", err)
	}
	b.validated = v
	d.Validity = map[string]string{}
	steps := []struct {
		name string
		fn   func() error
	}{
		{"budgets", b.budgets},
		{"book", b.book},
		{"review", b.review},
		{"theses", b.theses},
		{"themes", b.themes},
		{"ideas", b.ideas},
		{"signoff", b.signoff},
		{"watchlist", b.watchlist},
		{"notifications", b.notifications},
		{"research_queue", b.researchQueue},
		{"lead_history", b.history},
		{"watching", b.watching},
		{"watchlists", b.lists},
	}
	for _, s := range steps {
		if err := s.fn(); err != nil {
			d.Missing = append(d.Missing, s.name+": "+oneLine(err.Error(), 160))
		}
	}
	b.assets()
	d.Quiet = d.Counts["actionable"] == 0
	return d, nil
}

// Hash is the digest's fingerprint: the same state gives the same hash.
func (d *Digest) Hash() string {
	c := *d
	c.AsOf = time.Time{}
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:24]
}

// ref returns the short ref of a thing, adding it to the index once.
func (b *builder) ref(prefix, kind, id, subjectID, label, extra string) string {
	key := kind + ":" + id
	if r, ok := b.byID[key]; ok {
		return r
	}
	b.n[prefix]++
	r := fmt.Sprintf("%s%d", prefix, b.n[prefix])
	b.byID[key] = r
	b.d.Index[r] = Target{Ref: r, Kind: kind, ID: id, SubjectID: subjectID, Label: label, Extra: extra}
	return r
}

// asset is an asset's ref; only validated subjects become asset refs.
func (b *builder) asset(subjectID, label string) string {
	why, ok := b.validated[subjectID]
	if !ok {
		return ""
	}
	r := b.ref("A", TargetAsset, subjectID, subjectID, label, "")
	b.d.Validity[r] = why
	return r
}

func (b *builder) meta(ref, key string, v any) {
	if ref == "" {
		return
	}
	m := b.d.Meta[ref]
	if m == nil {
		m = map[string]any{}
		b.d.Meta[ref] = m
	}
	m[key] = v
}

// ev records one citable figure and returns its ref.
func (b *builder) ev(kind, table, rowID, figure, href string) string {
	b.n["E"]++
	r := fmt.Sprintf("E%d", b.n["E"])
	b.d.Evidence = append(b.d.Evidence, Evidence{Ref: r, Kind: kind, Table: table, RowID: rowID, Figure: oneLine(figure, 220), Href: href})
	return r
}

// quote is Quote with the digest's flag count.
func (b *builder) quote(s string, max int) string {
	q, flagged := Quote(s, max)
	if flagged {
		b.d.Counts["removed_texts"]++
	}
	return q
}

func oneLine(s string, max int) string {
	s = strings.TrimSpace(spaces.ReplaceAllString(noDashes(s), " "))
	if r := []rune(s); max > 0 && len(r) > max {
		return string(r[:max]) + "..."
	}
	return s
}

func days(t *time.Time, now time.Time) any {
	if t == nil {
		return nil
	}
	return int(now.Sub(*t).Hours() / 24)
}

func money(v float64) string { return fmt.Sprintf("$%.2f", v) }

// ---- sections ----

func (b *builder) budgets() error {
	l, err := controls.LoadLedger(b.ctx, b.pool, b.now)
	if err != nil {
		return err
	}
	stages := map[string]any{}
	for k, a := range l.Stages {
		if !a.Has {
			continue
		}
		stages[k] = map[string]any{"budget_usd": round2(a.BudgetUSD), "spent_usd": round2(a.SpentUSD), "left_usd": round2(a.LeftUSD), "at_budget": a.AtBudget}
	}
	pauses, _ := controls.Read(b.ctx, b.pool)
	paused := []string{}
	for k, p := range pauses {
		if p.Paused && k != "lead" && !(p.Default && k == "themes") {
			paused = append(paused, k)
		}
	}
	sort.Strings(paused)
	halted := controls.Halted(b.ctx, b.pool)
	r := b.ev("budget", "settings", "budgets", fmt.Sprintf("Spent %s of the %s daily cap today; a deep dive needs about %s", money(l.Spend.Total), money(l.DailyUSD), money(l.DeepDiveUSD)), "/money")
	b.d.Sections["budgets"] = map[string]any{
		"daily_cap_usd": round2(l.DailyUSD), "spent_today_usd": round2(l.Spend.Total), "at_cap": l.AtCap,
		"deep_dive_usd": round2(l.DeepDiveUSD), "stages": stages, "paused": paused, "halted": halted, "evidence": r,
		"note": "Budgets and caps are the operator's. The lead can never change them; it only says which budget a step would pay from.",
	}
	return nil
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }

func (b *builder) book() error {
	rows, err := b.pool.Query(b.ctx, `select p.id::text, p.name, count(x.subject_id)::int, coalesce(sum(x.invested), 0)::float8,
			(select max(r.created_at) from book_reviews r where r.portfolio_id = p.id)
		from portfolios p left join portfolio_positions x on x.portfolio_id = p.id and x.status = 'open'
		group by p.id, p.name order by p.created_at`)
	if err != nil {
		return err
	}
	type pf struct {
		id, name string
		n        int
		invested float64
		last     *time.Time
	}
	var pfs []pf
	for rows.Next() {
		var p pf
		if err := rows.Scan(&p.id, &p.name, &p.n, &p.invested, &p.last); err != nil {
			rows.Close()
			return err
		}
		pfs = append(pfs, p)
	}
	rows.Close()
	var out []map[string]any
	for _, p := range pfs {
		ref := b.ref("P", TargetPortfolio, p.id, "", p.name, "")
		pos, err := b.positions(p.id, p.invested)
		if err != nil {
			return err
		}
		e := b.ev("book", "portfolios", p.id, fmt.Sprintf("%s: %d open positions, %s invested", p.name, p.n, money(p.invested)), "/portfolio")
		row := map[string]any{"ref": ref, "name": b.quote(p.name, 60), "open_positions": p.n, "invested_usd": round2(p.invested),
			"last_book_review_days": days(p.last, b.now), "positions": pos, "evidence": e}
		b.meta(ref, "last_book_review_days", days(p.last, b.now))
		out = append(out, row)
	}
	b.d.Sections["book"] = out
	return nil
}

func (b *builder) positions(pid string, invested float64) ([]map[string]any, error) {
	rows, err := b.pool.Query(b.ctx, `select x.subject_id::text, coalesce(s.symbol, s.name, s.identifier, ''), x.qty::float8, coalesce(x.avg_cost, 0)::float8,
			coalesce(x.invested, 0)::float8,
			(select h.price_usd from price_history h where h.subject_id = x.subject_id order by h.ts desc limit 1)
		from portfolio_positions x join subjects s on s.id = x.subject_id
		where x.portfolio_id = $1 and x.status = 'open' order by x.invested desc nulls last limit 25`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var sid, sym string
		var qty, avg, inv float64
		var mark *float64
		if err := rows.Scan(&sid, &sym, &qty, &avg, &inv, &mark); err != nil {
			return nil, err
		}
		ref := b.asset(sid, sym)
		if ref == "" {
			continue
		}
		b.meta(ref, "held", true)
		b.meta(ref, "portfolio_id", pid)
		row := map[string]any{"asset": ref, "weight_pct": nil, "gain_pct": nil}
		if invested > 0 {
			row["weight_pct"] = round2(inv / invested * 100)
		}
		if mark != nil && avg > 0 {
			row["gain_pct"] = round2((*mark/avg - 1) * 100)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (b *builder) review() error {
	var rid, line, status string
	var day time.Time
	err := b.pool.QueryRow(b.ctx, `select id::text, day, coalesce(line, ''), status from portfolio_reviews order by day desc limit 1`).Scan(&rid, &day, &line, &status)
	if err != nil {
		b.d.Sections["review"] = map[string]any{"note": "no daily review has run yet"}
		return nil
	}
	rows, err := b.pool.Query(b.ctx, `select i.id::text, i.subject_id::text, coalesce(s.symbol, s.name, ''), i.status, i.thesis_state, i.changes,
			coalesce(i.escalation, ''), coalesce(i.note, '')
		from portfolio_review_items i join subjects s on s.id = i.subject_id where i.review_id = $1
		order by case i.status when 'attention' then 0 when 'watch' then 1 else 2 end, s.symbol limit 30`, rid)
	if err != nil {
		return err
	}
	var items []map[string]any
	for rows.Next() {
		var id, sid, sym, st, ts, esc, note string
		var changes []string
		if err := rows.Scan(&id, &sid, &sym, &st, &ts, &changes, &esc, &note); err != nil {
			rows.Close()
			return err
		}
		ref := b.asset(sid, sym)
		if ref == "" {
			continue
		}
		cl := []string{}
		for i, c := range changes {
			if i >= 4 {
				break
			}
			cl = append(cl, b.quote(c, 140))
		}
		e := b.ev("review", "portfolio_review_items", id, fmt.Sprintf("Review %s: %s is %s, thesis %s", day.Format("2 Jan"), sym, st, stateWord(ts)), "/portfolio/review")
		item := map[string]any{"asset": ref, "status": st, "thesis_state": ts, "changes": cl, "evidence": e}
		if note != "" {
			item["note"] = map[string]any{"quoted": b.quote(note, 300)}
		}
		if esc != "" {
			item["escalation"] = esc
		}
		if st != "steady" {
			b.d.Counts["actionable"]++
		}
		items = append(items, item)
	}
	rows.Close()
	var escs []map[string]any
	erows, err := b.pool.Query(b.ctx, `select e.id::text, e.subject_id::text, coalesce(s.symbol, s.name, ''), e.reason, e.status, e.created_at
		from portfolio_escalations e join subjects s on s.id = e.subject_id where e.status in ('pending', 'queued') order by e.created_at limit 12`)
	if err == nil {
		for erows.Next() {
			var id, sid, sym, reason, st string
			var at time.Time
			if erows.Scan(&id, &sid, &sym, &reason, &st, &at) != nil {
				continue
			}
			ref := b.asset(sid, sym)
			if ref == "" {
				continue
			}
			e := b.ev("escalation", "portfolio_escalations", id, fmt.Sprintf("%s flagged for research (%s) on %s, now %s", sym, strings.ReplaceAll(reason, "_", " "), at.Format("2 Jan"), st), "/portfolio/review")
			escs = append(escs, map[string]any{"asset": ref, "reason": reason, "status": st, "evidence": e})
			if st == "pending" {
				b.meta(ref, "escalation_pending", true)
			}
		}
		erows.Close()
	}
	b.d.Sections["review"] = map[string]any{"day": day.Format("2006-01-02"), "status": status, "line": b.quote(line, 240), "items": items, "open_escalations": escs}
	return nil
}

func (b *builder) theses() error {
	out := map[string]any{}
	// locked trades and their exit prompts
	rows, err := b.pool.Query(b.ctx, `select l.id::text, l.subject_id::text, coalesce(s.symbol, s.name, ''), l.portfolio_id::text,
			count(*) filter (where p.state in ('failing', 'broken'))::int, count(*) filter (where p.state = 'tripping')::int, count(p.id)::int,
			exists (select 1 from notifications n where n.dedupe_key = 'exit_prompt:' || l.id::text and n.resolved_at is null and n.acted_at is null)
		from trade_theses l join subjects s on s.id = l.subject_id left join trade_thesis_predicates p on p.lock_id = l.id and p.state <> 'faulty'
		where l.released_at is null group by l.id, l.subject_id, s.symbol, s.name, l.portfolio_id order by 5 desc, 6 desc limit 20`)
	if err != nil {
		return err
	}
	var locks []map[string]any
	for rows.Next() {
		var id, sid, sym, pid string
		var failing, tripping, total int
		var exit bool
		if err := rows.Scan(&id, &sid, &sym, &pid, &failing, &tripping, &total, &exit); err != nil {
			rows.Close()
			return err
		}
		ref := b.asset(sid, sym)
		if ref == "" {
			continue
		}
		e := b.ev("locked_thesis", "trade_theses", id, fmt.Sprintf("%s locked thesis: %d of %d conditions failing, %d at risk%s", sym, failing, total, tripping, map[bool]string{true: "; the close prompt is open", false: ""}[exit]), "/portfolio")
		locks = append(locks, map[string]any{"asset": ref, "failing": failing, "tripping": tripping, "conditions": total, "exit_prompt_open": exit, "evidence": e})
		b.meta(ref, "lock_id", id)
		b.meta(ref, "exit_prompt_open", exit)
		if failing > 0 || tripping > 0 || exit {
			b.d.Counts["actionable"]++
		}
	}
	rows.Close()
	out["locked_trades"] = locks
	// waiting thesis versions
	rows, err = b.pool.Query(b.ctx, `select t.id::text, t.subject_id::text, coalesce(s.symbol, s.name, ''), t.version, coalesce(t.stance, ''), coalesce(t.conviction, 0),
			coalesce(t.headline, ''), t.created_at
		from thesis t join subjects s on s.id = t.subject_id where t.status = 'proposed' order by t.created_at desc limit 10`)
	if err != nil {
		return err
	}
	var waiting []map[string]any
	for rows.Next() {
		var id, sid, sym, stance, head string
		var ver, conv int
		var at time.Time
		if err := rows.Scan(&id, &sid, &sym, &ver, &stance, &conv, &head, &at); err != nil {
			rows.Close()
			return err
		}
		ar := b.asset(sid, sym)
		if ar == "" {
			continue
		}
		h := b.ref("H", TargetThesis, id, sid, fmt.Sprintf("%s thesis v%d", sym, ver), "proposed")
		e := b.ev("thesis_waiting", "thesis", id, fmt.Sprintf("%s thesis v%d (%s, conviction %d) waits for you since %s", sym, ver, stance, conv, at.Format("2 Jan")), "/assets/"+sid)
		waiting = append(waiting, map[string]any{"ref": h, "asset": ar, "version": ver, "stance": stance, "conviction": conv,
			"headline": map[string]any{"quoted": b.quote(head, 200)}, "evidence": e})
		b.meta(ar, "thesis_waiting", h)
		b.d.Counts["actionable"]++
	}
	rows.Close()
	out["waiting_versions"] = waiting
	// conditions that trip or broke in the last 7 days on standing theses
	rows, err = b.pool.Query(b.ctx, `select p.id::text, t.id::text, t.subject_id::text, coalesce(s.symbol, s.name, ''), p.predicate_id, p.claim, p.state, p.severity,
			p.trip_count, coalesce(p.last_value, ''), t.status
		from thesis_predicate p join thesis t on t.id = p.thesis_id join subjects s on s.id = t.subject_id
		where t.status in ('active', 'broken') and p.state in ('tripping', 'breached')
		order by case p.severity when 'fatal' then 0 when 'structural' then 1 else 2 end, p.trip_count desc limit 15`)
	if err != nil {
		return err
	}
	var conds []map[string]any
	for rows.Next() {
		var pid, tid, sid, sym, pred, claim, state, sev, last, tstatus string
		var trips int
		if err := rows.Scan(&pid, &tid, &sid, &sym, &pred, &claim, &state, &sev, &trips, &last, &tstatus); err != nil {
			rows.Close()
			return err
		}
		ar := b.asset(sid, sym)
		if ar == "" {
			continue
		}
		e := b.ev("thesis_condition", "thesis_predicate", pid, fmt.Sprintf("%s condition %s is %s (%s), at risk on %d checks, last read %s", sym, pred, stateWord(state), sev, trips, oneLine(last, 40)), "/assets/"+sid)
		conds = append(conds, map[string]any{"asset": ar, "claim": map[string]any{"quoted": b.quote(claim, 160)}, "state": state, "severity": sev,
			"trips": trips, "thesis_status": tstatus, "evidence": e})
		b.meta(ar, "thesis_id", tid)
		b.meta(ar, "thesis_status", tstatus)
		b.d.Counts["actionable"]++
	}
	rows.Close()
	out["failing_conditions"] = conds
	// standing theses, for rebuild targets
	rows, err = b.pool.Query(b.ctx, `select t.id::text, t.subject_id::text, t.status, t.version, t.created_at from thesis t
		where t.status in ('active', 'broken') order by t.created_at`)
	if err == nil {
		for rows.Next() {
			var tid, sid, st string
			var ver int
			var at time.Time
			if rows.Scan(&tid, &sid, &st, &ver, &at) != nil {
				continue
			}
			if r, ok := b.byID[TargetAsset+":"+sid]; ok {
				b.meta(r, "thesis_id", tid)
				b.meta(r, "thesis_status", st)
				b.meta(r, "thesis_age_days", int(b.now.Sub(at).Hours()/24))
			}
		}
		rows.Close()
	}
	b.d.Sections["theses"] = out
	return nil
}

func (b *builder) themes() error {
	out := map[string]any{}
	var rid string
	var day time.Time
	if err := b.pool.QueryRow(b.ctx, `select id::text, day from theme_reviews where status = 'done' order by day desc limit 1`).Scan(&rid, &day); err == nil {
		rows, err := b.pool.Query(b.ctx, `select i.id::text, t.id::text, coalesce(t.subject_id::text, ''), t.name, t.status, i.stage, coalesce(i.prev_stage, ''), i.line,
				coalesce(i.note, '')
			from theme_review_items i join themes t on t.id = i.theme_id where i.review_id = $1 order by t.name limit 15`, rid)
		if err != nil {
			return err
		}
		var items []map[string]any
		for rows.Next() {
			var id, tid, tsid, name, status, stage, prev, line, note string
			if err := rows.Scan(&id, &tid, &tsid, &name, &status, &stage, &prev, &line, &note); err != nil {
				rows.Close()
				return err
			}
			tr := b.ref("T", TargetTheme, tid, tsid, name, status)
			e := b.ev("theme_review", "theme_review_items", id, fmt.Sprintf("Theme %s (%s) is %s%s on %s", name, status, stage,
				map[bool]string{true: ", was " + prev, false: ""}[prev != "" && prev != stage], day.Format("2 Jan")), "/themes/"+tid)
			it := map[string]any{"ref": tr, "status": status, "stage": stage, "prev_stage": prev, "line": map[string]any{"quoted": b.quote(line, 200)}, "evidence": e}
			if note != "" {
				it["note"] = map[string]any{"quoted": b.quote(note, 300)}
			}
			if prev != "" && prev != stage {
				b.d.Counts["actionable"]++
			}
			items = append(items, it)
		}
		rows.Close()
		out["review"] = map[string]any{"day": day.Format("2006-01-02"), "items": items}
	}
	// proposed themes wait for adoption; adopted ones carry upside picks
	rows, err := b.pool.Query(b.ctx, `select id::text, coalesce(subject_id::text, ''), name, status, coalesce(score, 0)::float8, created_by, first_detected_at
		from themes where status in ('proposed', 'active', 'weakening') order by status, score desc nulls last limit 20`)
	if err != nil {
		return err
	}
	type th struct {
		id, sid, name, status, by string
		score                     float64
		at                        *time.Time
	}
	var ths []th
	for rows.Next() {
		var t th
		if err := rows.Scan(&t.id, &t.sid, &t.name, &t.status, &t.score, &t.by, &t.at); err != nil {
			rows.Close()
			return err
		}
		ths = append(ths, t)
	}
	rows.Close()
	var proposed, adopted []map[string]any
	upsideMissing := ""
	for _, t := range ths {
		tr := b.ref("T", TargetTheme, t.id, t.sid, t.name, t.status)
		b.meta(tr, "theme_status", t.status)
		if t.status == "proposed" {
			e := b.ev("theme", "themes", t.id, fmt.Sprintf("Theme %s proposed by %s, score %.0f, waiting since %s", t.name, t.by, t.score, fmtDay(t.at)), "/themes/"+t.id)
			proposed = append(proposed, map[string]any{"ref": tr, "name": b.quote(t.name, 80), "score": round2(t.score), "evidence": e})
			b.d.Counts["actionable"]++
			continue
		}
		row := map[string]any{"ref": tr, "name": b.quote(t.name, 80), "status": t.status}
		if upsideMissing == "" {
			up, err := UpsideFor(b.ctx, b.pool, t.id)
			switch {
			case errors.Is(err, themes.ErrNoUpside):
				row["upside"] = []map[string]any{}
				row["upside_line"] = "no upside pick yet: the first comes after the daily theme review"
			case err != nil:
				upsideMissing = "theme upside picks could not be read (" + oneLine(err.Error(), 80) + ")"
			default:
				row["upside"] = b.upside(t.id, up)
				row["upside_day"] = up.Day
			}
		}
		adopted = append(adopted, row)
	}
	out["proposed"] = proposed
	out["adopted"] = adopted
	if upsideMissing != "" {
		out["upside_note"] = upsideMissing
		b.d.Missing = append(b.d.Missing, "theme upside: "+upsideMissing)
	}
	// the radar
	rows, err = b.pool.Query(b.ctx, `select id::text, key, name, kind, days_seen, persistent, now_score, next_score, coalesce(theme_id::text, '')
		from trend_radar where day = (select max(day) from trend_radar) order by persistent desc, greatest(now_score, next_score) desc limit 8`)
	if err == nil {
		var radar []map[string]any
		for rows.Next() {
			var id, key, name, kind, tid string
			var seen int
			var persistent bool
			var ns, xs float64
			if rows.Scan(&id, &key, &name, &kind, &seen, &persistent, &ns, &xs, &tid) != nil {
				continue
			}
			e := b.ev("radar", "trend_radar", id, fmt.Sprintf("Radar: %s (%s) seen %d of the last 5 days%s", name, kind, seen, map[bool]string{true: ", persistent", false: ""}[persistent]), "/themes")
			r := map[string]any{"name": b.quote(name, 80), "kind": kind, "days_seen": seen, "persistent": persistent, "evidence": e}
			if tid != "" {
				if t, ok := b.byID[TargetTheme+":"+tid]; ok {
					r["theme"] = t
				}
			}
			radar = append(radar, r)
		}
		rows.Close()
		out["radar"] = radar
	}
	b.d.Sections["themes"] = out
	return nil
}

// upside is a theme's picks as the digest carries them: each pick's
// score (ranked in code, 0 to 100), its analogues base rate with n, and the
// reasoning's bull case, quoted; validated members only.
func (b *builder) upside(themeID string, up *themes.UpsidePick) []map[string]any {
	var picks []struct {
		CoinGeckoID string  `json:"coingecko_id"`
		SubjectID   string  `json:"subject_id"`
		Symbol      string  `json:"symbol"`
		Score       float64 `json:"score"`
		Figures     struct {
			BaseMedian *float64 `json:"base_median_30d"`
			BaseN      int      `json:"base_n"`
		} `json:"figures"`
	}
	_ = json.Unmarshal(up.Picks, &picks)
	var reasons []struct {
		CoinGeckoID string `json:"coingecko_id"`
		BullCase    string `json:"bull_case"`
	}
	_ = json.Unmarshal(up.Reasoning, &reasons)
	var out []map[string]any
	for i, p := range picks {
		if i >= 5 {
			break
		}
		ref := b.asset(p.SubjectID, p.Symbol)
		if ref == "" {
			continue
		}
		base := "no base rate"
		if p.Figures.BaseMedian != nil {
			base = fmt.Sprintf("base rate median %+.1f%% over 30 days (n=%d)", *p.Figures.BaseMedian, p.Figures.BaseN)
		}
		e := b.ev("theme_upside", "themes", themeID, fmt.Sprintf("Upside pick %s on %s: score %.1f of 100, %s", p.Symbol, up.Day, p.Score, base), "/themes/"+themeID)
		item := map[string]any{"asset": ref, "score": round2(p.Score), "base_rate": base, "evidence": e}
		for _, r := range reasons {
			if r.CoinGeckoID == p.CoinGeckoID && r.BullCase != "" {
				item["case"] = map[string]any{"quoted": b.quote(r.BullCase, 160)}
			}
		}
		out = append(out, item)
	}
	return out
}

// stateWord is a condition state in the console's words.
func stateWord(s string) string {
	switch s {
	case "tripping":
		return "at risk"
	case "breached":
		return "broken"
	}
	return s
}

func fmtDay(t *time.Time) string {
	if t == nil {
		return "unknown"
	}
	return t.UTC().Format("2 Jan")
}

func (b *builder) ideas() error {
	rows, err := b.pool.Query(b.ctx, `select i.id::text, w.id::text, i.subject_id::text, coalesce(s.symbol, s.name, ''), coalesce(p.why_line, p.reason, ''),
			coalesce(p.score, 0)::float8, i.added_at
		from watchlist_items i join watchlists w on w.id = i.watchlist_id and w.purpose = 'portfolio_ideas'
		join subjects s on s.id = i.subject_id left join portfolio_ideas p on p.watchlist_item_id = i.id
		order by i.added_at limit 15`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var item, list, sid, sym, why string
		var score float64
		var at time.Time
		if err := rows.Scan(&item, &list, &sid, &sym, &why, &score, &at); err != nil {
			return err
		}
		r := b.ref("I", TargetIdea, item, sid, sym, list)
		age := int(b.now.Sub(at).Hours() / 24)
		e := b.ev("idea", "watchlist_items", item, fmt.Sprintf("Portfolio idea %s, score %.2f, on the list for %d days", sym, score, age), "/watchlist")
		out = append(out, map[string]any{"ref": r, "symbol": b.quote(sym, 20), "why": map[string]any{"quoted": b.quote(why, 200)}, "score": round2(score), "age_days": age, "evidence": e})
	}
	b.d.Sections["ideas"] = map[string]any{"note": "Ideas are not validated: only accept onto a watchlist or dismiss; never research them.", "items": out}
	return rows.Err()
}

func (b *builder) signoff() error {
	rows, err := b.pool.Query(b.ctx, `select c.id::text, coalesce(c.subject_id::text, ''), coalesce(c.symbol, c.name, c.identifier, ''), coalesce(c.priority, 0), coalesce(c.signoff_at, c.scouted_at, c.first_seen),
			coalesce(c.scout->>'one_line', c.scout->>'why', '')
		from candidates c where c.status = 'awaiting_signoff' order by c.priority desc nulls last, c.signoff_at limit 10`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, sid, sym, line string
		var pr int
		var at time.Time
		if err := rows.Scan(&id, &sid, &sym, &pr, &at, &line); err != nil {
			return err
		}
		r := b.ref("C", TargetCandidate, id, sid, sym, "awaiting_signoff")
		e := b.ev("signoff", "candidates", id, fmt.Sprintf("%s waits in Research approvals since %s, initial screen priority %d", sym, at.Format("2 Jan"), pr), "/signoff")
		out = append(out, map[string]any{"ref": r, "symbol": b.quote(sym, 20), "priority": pr, "waiting_days": int(b.now.Sub(at).Hours() / 24),
			"scout_line": map[string]any{"quoted": b.quote(line, 200)}, "evidence": e})
		b.d.Counts["actionable"]++
	}
	b.d.Sections["signoff"] = map[string]any{"note": "Ideas waiting in Research approvals are not validated: the only actions are approve or pass.", "items": out}
	return rows.Err()
}

// watchlist offers the validated watched assets whose research is oldest
// (or missing), so a stale read can be proposed for a refresh.
func (b *builder) watchlist() error {
	rows, err := b.pool.Query(b.ctx, `select s.id::text, coalesce(s.symbol, s.name, s.identifier, ''), max(i.added_at),
			(select max(r.created_at) from reports r where r.subject_id = s.id), (array_agg(i.id::text order by i.added_at))[1],
			(array_agg(w.name order by i.added_at))[1]
		from watchlist_items i join watchlists w on w.id = i.watchlist_id and w.purpose is distinct from 'portfolio_ideas'
		join subjects s on s.id = i.subject_id where s.kind not in ('fx', 'cash')
		group by s.id order by 4 nulls first, 3 desc limit 40`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var sid, sym, item, list string
		var added time.Time
		var last *time.Time
		if err := rows.Scan(&sid, &sym, &added, &last, &item, &list); err != nil {
			return err
		}
		if len(out) >= 12 {
			continue
		}
		ref := b.asset(sid, sym)
		if ref == "" {
			continue
		}
		b.meta(ref, "watched", true)
		onList := int(b.now.Sub(added).Hours() / 24)
		read := "never researched"
		if last != nil {
			read = fmt.Sprintf("last researched %d days ago", int(b.now.Sub(*last).Hours()/24))
		}
		e := b.ev("watchlist", "watchlist_items", item, fmt.Sprintf("%s on %s for %d days, %s", sym, oneLine(list, 40), onList, read), "/watchlist")
		out = append(out, map[string]any{"asset": ref, "on_list_days": onList, "last_research_days": days(last, b.now), "evidence": e})
	}
	b.d.Sections["watchlist"] = map[string]any{"note": "The watched assets with the oldest research, oldest first.", "items": out}
	return rows.Err()
}

func (b *builder) notifications() error {
	rows, err := b.pool.Query(b.ctx, `select id::text, kind, severity, title, coalesce(subject_id::text, ''), last_at from notifications
		where resolved_at is null and acted_at is null and severity in ('needs_you', 'worth_knowing') and kind <> 'lead_chain'
		order by case severity when 'needs_you' then 0 else 1 end, last_at desc limit 12`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, kind, sev, title, sid string
		var at time.Time
		if err := rows.Scan(&id, &kind, &sev, &title, &sid, &at); err != nil {
			return err
		}
		row := map[string]any{"kind": kind, "severity": sev, "title": map[string]any{"quoted": b.quote(title, 140)}, "days": int(b.now.Sub(at).Hours() / 24)}
		if sid != "" {
			if r, ok := b.byID[TargetAsset+":"+sid]; ok {
				row["asset"] = r
			}
		}
		row["evidence"] = b.ev("notification", "notifications", id, fmt.Sprintf("Open %s notification (%s) from %s", strings.ReplaceAll(kind, "_", " "), strings.ReplaceAll(sev, "_", " "), at.Format("2 Jan")), "/notifications")
		out = append(out, row)
	}
	var counts = map[string]int{}
	crow, err := b.pool.Query(b.ctx, `select severity, count(*)::int from notifications where resolved_at is null and acted_at is null group by 1`)
	if err == nil {
		for crow.Next() {
			var s string
			var n int
			if crow.Scan(&s, &n) == nil {
				counts[s] = n
			}
		}
		crow.Close()
	}
	b.d.Sections["notifications"] = map[string]any{"open": counts, "top": out}
	return rows.Err()
}

func (b *builder) researchQueue() error {
	var queued, running int
	if err := b.pool.QueryRow(b.ctx, `select count(*) filter (where status = 'queued')::int, count(*) filter (where status = 'running')::int
		from jobs where kind in ('research', 'research_single', 'thesis_build', 'book_review')`).Scan(&queued, &running); err != nil {
		return err
	}
	rows, err := b.pool.Query(b.ctx, `select distinct subject_id::text, kind from jobs where status in ('queued', 'running') and subject_id is not null
		and kind in ('research', 'research_single', 'thesis_build')`)
	if err != nil {
		return err
	}
	var open []string
	for rows.Next() {
		var sid, kind string
		if rows.Scan(&sid, &kind) != nil {
			continue
		}
		if r, ok := b.byID[TargetAsset+":"+sid]; ok {
			b.meta(r, "open_"+kind, true)
			open = append(open, r)
		}
	}
	rows.Close()
	// last research per validated asset seen so far
	for ref, t := range b.d.Index {
		if t.Kind != TargetAsset {
			continue
		}
		var at time.Time
		var dir, word string
		var id string
		if err := b.pool.QueryRow(b.ctx, `select id::text, created_at, coalesce(direction, ''), coalesce(value_word, '') from reports where subject_id = $1 order by created_at desc limit 1`, t.ID).
			Scan(&id, &at, &dir, &word); err == nil {
			d := int(b.now.Sub(at).Hours() / 24)
			b.meta(ref, "last_research_days", d)
			b.meta(ref, "last_direction", dir)
			b.meta(ref, "last_report_evidence", b.ev("report", "reports", id, fmt.Sprintf("%s last researched %d days ago (%s, %s)", t.Label, d, firstNonEmpty(dir, "no direction"), firstNonEmpty(word, "no value word")), "/assets/"+t.ID))
		} else {
			b.meta(ref, "last_research_days", nil)
		}
	}
	sort.Strings(open)
	b.d.Sections["research_queue"] = map[string]any{"queued": queued, "running": running, "assets_with_open_jobs": open}
	return nil
}

func (b *builder) history() error {
	var made, acc, den, exp int
	if err := b.pool.QueryRow(b.ctx, `select count(*)::int, count(*) filter (where status in ('accepted', 'queued', 'running', 'waiting_review', 'done', 'failed', 'undone'))::int,
			count(*) filter (where status = 'denied')::int, count(*) filter (where status = 'expired')::int
		from lead_proposals where created_at > $1`, b.now.Add(-30*24*time.Hour)).Scan(&made, &acc, &den, &exp); err != nil {
		return err
	}
	rows, err := b.pool.Query(b.ctx, `select p.action_type, coalesce(p.subject_id::text, ''), p.status, p.created_at, p.outcome
		from lead_proposals p where p.created_at > $1 order by p.created_at desc limit 20`, b.now.Add(-30*24*time.Hour))
	if err != nil {
		return err
	}
	defer rows.Close()
	var recent []map[string]any
	for rows.Next() {
		var at, sid, st string
		var t time.Time
		var outcome map[string]any
		if err := rows.Scan(&at, &sid, &st, &t, &outcome); err != nil {
			return err
		}
		row := map[string]any{"action": at, "decision": st, "days_ago": int(b.now.Sub(t).Hours() / 24)}
		if r, ok := b.byID[TargetAsset+":"+sid]; ok {
			row["asset"] = r
		}
		if line, ok := outcome["line"].(string); ok {
			row["outcome"] = oneLine(line, 120)
		}
		recent = append(recent, row)
	}
	b.d.Sections["lead_history"] = map[string]any{"last_30_days": map[string]int{"proposed": made, "accepted": acc, "denied": den, "expired": exp}, "recent": recent}
	return rows.Err()
}

func (b *builder) watching() error {
	rows, err := b.pool.Query(b.ctx, `select coalesce(subject_id::text, ''), coalesce(theme_id::text, ''), why, since from lead_watch where cleared_at is null order by since limit 15`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var sid, tid, why string
		var since time.Time
		if err := rows.Scan(&sid, &tid, &why, &since); err != nil {
			return err
		}
		row := map[string]any{"why": map[string]any{"quoted": b.quote(why, 200)}, "since_days": int(b.now.Sub(since).Hours() / 24)}
		if r, ok := b.byID[TargetAsset+":"+sid]; ok {
			row["asset"] = r
		} else if r, ok := b.byID[TargetTheme+":"+tid]; ok {
			row["theme"] = r
		} else {
			continue
		}
		out = append(out, row)
	}
	b.d.Sections["watching"] = out
	return rows.Err()
}

func (b *builder) lists() error {
	rows, err := b.pool.Query(b.ctx, `select id::text, name, owner from watchlists where purpose is distinct from 'portfolio_ideas' order by created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, name, owner string
		if err := rows.Scan(&id, &name, &owner); err != nil {
			return err
		}
		r := b.ref("W", "list", id, "", name, owner)
		out = append(out, map[string]any{"ref": r, "name": b.quote(name, 60), "owner": owner})
	}
	b.d.Sections["watchlists"] = out
	return rows.Err()
}

// assets lists every asset ref with what the validator and the model need.
func (b *builder) assets() {
	var out []map[string]any
	refs := make([]string, 0)
	for r, t := range b.d.Index {
		if t.Kind == TargetAsset {
			refs = append(refs, r)
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refNum(refs[i]) < refNum(refs[j]) })
	for _, r := range refs {
		t := b.d.Index[r]
		row := map[string]any{"ref": r, "symbol": b.quote(t.Label, 24), "validated": b.d.Validity[r]}
		for k, v := range b.d.Meta[r] {
			switch k {
			case "portfolio_id", "lock_id", "thesis_id":
				continue // ids stay out of the prompt
			}
			row[k] = v
		}
		out = append(out, row)
	}
	b.d.Sections["assets"] = out
}

func refNum(r string) int {
	n := 0
	fmt.Sscanf(strings.TrimLeft(r, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"), "%d", &n)
	return n
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// knobInt reads an integer knob.
func knobInt(ctx context.Context, q knobs.Querier, key string) int { return knobs.Int(ctx, q, key) }

// evidenceTables are the tables evidence may point at, and their key.
var evidenceTables = map[string]string{
	"portfolio_review_items": "id", "portfolio_escalations": "id", "trade_theses": "id", "thesis": "id", "thesis_predicate": "id",
	"theme_review_items": "id", "themes": "id", "trend_radar": "id", "watchlist_items": "id", "candidates": "id",
	"notifications": "id", "reports": "id", "portfolios": "id",
}

// movedEvidence lists evidence whose stored row is gone since the
// proposal was made. Budget evidence is a reading, not a row.
func movedEvidence(ctx context.Context, q Querier, ev []Evidence) []string {
	var out []string
	for _, e := range ev {
		col, ok := evidenceTables[e.Table]
		if !ok {
			continue
		}
		var exists bool
		cast := "::uuid"
		if e.Table == "thesis_predicate" || e.Table == "trend_radar" {
			cast = "::bigint"
		}
		if err := q.QueryRow(ctx, `select exists (select 1 from `+e.Table+` where `+col+` = $1`+cast+`)`, e.RowID).Scan(&exists); err != nil || !exists {
			out = append(out, e.Ref+" ("+e.Kind+")")
		}
	}
	return out
}
