package portfolio

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
)

// The daily portfolio review, research and theses from the book, and the
// Portfolio ideas list, against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN).
// Every asset is synthetic and named with a random suffix; the EDGAR read
// is a stand-in, nothing reaches the network.

type nullSender struct{ sent []string }

func (s *nullSender) Send(_ context.Context, text string) alerts.Delivery {
	s.sent = append(s.sent, text)
	return alerts.Delivery{OK: true, Channel: "test"}
}

type reviewBook struct {
	*fixture
	tag     string
	stocks  map[string]string // label -> subject id
	tickers map[string]string // label -> ticker
	sender  *nullSender
}

func rexec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

// newReviewBook makes a book holding three stocks: A never researched, B
// researched 5 days ago with an active thesis (and, from the stand-in EDGAR,
// a 10-Q filed after it), C researched 5 days ago with nothing new. Every
// other open position and review row is cleared first, so the pass sees
// this book alone.
func newReviewBook(t *testing.T) *reviewBook {
	f := newFixture(t)
	ctx := context.Background()
	b := &reviewBook{fixture: f, tag: fmt.Sprintf("%04d", rand.Intn(10000)), stocks: map[string]string{}, tickers: map[string]string{}, sender: &nullSender{}}
	pool := f.pool
	rexec(t, pool, `update portfolio_positions set status = 'closed' where status = 'open'`)
	rexec(t, pool, `delete from portfolio_escalations`)
	rexec(t, pool, `delete from portfolio_ideas`)
	rexec(t, pool, `delete from portfolio_reviews`)
	rexec(t, pool, `delete from watchlist_items where watchlist_id in (select id from watchlists where purpose = 'portfolio_ideas')`)
	rexec(t, pool, `update jobs set status = 'cancelled' where status in ('queued', 'running')`)
	rexec(t, pool, `delete from settings where key in ('kill_switch', 'pause_all', 'pause_portfolio', 'pause_research', 'portfolio_review_daily_dives', 'portfolio_ideas_daily')`)
	rexec(t, pool, `update provider_settings set enabled = true`)
	var oldBudget []byte
	_ = pool.QueryRow(ctx, `select value from settings where key = 'budget_research'`).Scan(&oldBudget)
	var oldDaily *float64
	_ = pool.QueryRow(ctx, `select daily_usd::float8 from budgets where id = 1`).Scan(&oldDaily)
	rexec(t, pool, `insert into settings (key, value) values ('budget_research', '{"usd": 500, "by": "you"}') on conflict (key) do update set value = excluded.value`)
	rexec(t, pool, `insert into budgets (id, daily_usd) values (1, 1000) on conflict (id) do update set daily_usd = 1000`)
	oldFilings, oldSender := FilingsSource, ReviewSender
	t.Cleanup(func() {
		FilingsSource, ReviewSender = oldFilings, oldSender
		if oldBudget != nil {
			_, _ = pool.Exec(ctx, `update settings set value = $1 where key = 'budget_research'`, oldBudget)
		}
		_, _ = pool.Exec(ctx, `update budgets set daily_usd = $1 where id = 1`, oldDaily)
		_, _ = pool.Exec(ctx, `delete from settings where key in ('kill_switch', 'portfolio_review_daily_dives', 'portfolio_ideas_daily', 'pause_research')`)
		_, _ = pool.Exec(ctx, `update jobs set status = 'cancelled' where status in ('queued', 'running')`)
		_, _ = pool.Exec(ctx, `update portfolio_positions set status = 'closed' where status = 'open'`)
	})
	ReviewSender = func(*pgxpool.Pool) alerts.Sender { return b.sender }
	for _, label := range []string{"A", "B", "C"} {
		tk := "RV" + label + b.tag
		var id string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status, meta) values ('stock', $1, $1, $1, 'position',
			'{"sector": "Synthetic Tech", "industry": "Synthetic chips"}') returning id::text`, tk).Scan(&id); err != nil {
			t.Fatal(err)
		}
		b.stocks[label], b.tickers[label] = id, tk
		if _, err := InsertLog(ctx, pool, LogInput{PortfolioID: f.pid, SubjectID: id, QtyDelta: f64(10), Price: 40, Source: "manual"}); err != nil {
			t.Fatal(err)
		}
		rexec(t, pool, `insert into price_history (subject_id, price_usd, source, ts) values ($1, 40, 'test', now() - interval '26 hours'), ($1, 41, 'test', now())`, id)
	}
	for _, label := range []string{"B", "C"} {
		var job, run string
		_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status, created_at) values ('stage', '{}', 'done', now() - interval '6 days') returning id::text`).Scan(&job)
		_ = pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, job).Scan(&run)
		rexec(t, pool, `insert into reports (subject_id, run_id, created_at, direction) values ($1, $2, now() - interval '5 days', 'neutral')`, b.stocks[label], run)
	}
	var th string
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body, valuation)
		values ($1, $2, 1, 'active', 'hold', 12, 'Synthetic claim', 'Synthetic body.', '{"target_low": 35, "target_mid": 50, "target_high": 60}') returning id::text`,
		b.stocks["B"], f.pid).Scan(&th); err != nil {
		t.Fatal(err)
	}
	rexec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values ($1, 'p1', 'hard', 'Synthetic margin holds', '{}', 'watch', 'holding')`, th)
	filed := time.Now().UTC().Add(-48 * time.Hour)
	FilingsSource = func(ctx context.Context, pool *pgxpool.Pool, sid string) []staleFiling {
		if sid == b.stocks["B"] {
			return []staleFiling{{Form: "10-Q", Filed: filed, Accession: "0000000000-26-000001"}}
		}
		return nil
	}
	return b
}

func (b *reviewBook) jobs(t *testing.T, kind string) []string {
	rows, err := b.pool.Query(context.Background(), `select coalesce(subject_id::text, '') from jobs where kind = $1 and status = 'queued' order by created_at`, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestReviewEscalatesWithinTheDailyCap(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	rexec(t, b.pool, `insert into settings (key, value) values ('portfolio_review_daily_dives', '1') on conflict (key) do update set value = excluded.value`)
	now := time.Now().UTC()
	res, err := RunReview(ctx, b.pool, "schedule", now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Positions != 3 || res.Notes != 3 || res.Escalated != 1 || res.Waiting != 1 {
		t.Fatalf("result %+v", res)
	}
	// A (no research) came first and is queued; B (a 10-Q since its research) waits
	dives := b.jobs(t, "research")
	if len(dives) != 1 || dives[0] != b.stocks["A"] {
		t.Fatalf("deep dives %v, want A", dives)
	}
	var trigger string
	var prio int
	_ = b.pool.QueryRow(ctx, `select subject->>'trigger', priority from jobs where kind = 'research' and status = 'queued'`).Scan(&trigger, &prio)
	if trigger != TriggerReview || prio != 2 {
		t.Fatalf("trigger %q priority %d", trigger, prio)
	}
	var reason, status string
	_ = b.pool.QueryRow(ctx, `select reason, status from portfolio_escalations where subject_id = $1`, b.stocks["B"]).Scan(&reason, &status)
	if reason != EscFiling || status != "pending" {
		t.Fatalf("B escalation %s %s", reason, status)
	}
	if n := len(b.jobs(t, "position_note")); n != 3 {
		t.Fatalf("notes %d", n)
	}
	if !strings.Contains(res.Line, "3 positions") || !strings.Contains(res.Line, "1 deep dive queued, 1 waiting") {
		t.Fatalf("line %q", res.Line)
	}

	// the review page reads it back
	var v ReviewView
	if code := b.call(t, "GET", "/api/portfolio/review", nil, &v); code != 200 || v.Review == nil || len(v.Items) != 3 {
		t.Fatalf("review %d %+v", code, v.Review)
	}
	byTicker := map[string]ReviewItemView{}
	for _, it := range v.Items {
		byTicker[it.Ticker] = it
	}
	bi := byTicker[b.tickers["B"]]
	if bi.Status != "attention" || bi.Escalation != EscFiling || bi.NoteState != "queued" || !strings.Contains(bi.Action, "it waits for room") {
		t.Fatalf("B item %+v", bi)
	}
	if !strings.Contains(strings.Join(bi.Changes, " "), "22% below the thesis's mid target of $50.00") {
		t.Fatalf("B changes %v", bi.Changes)
	}
	if ai := byTicker[b.tickers["A"]]; ai.Escalation != EscNoResearch || !strings.HasPrefix(ai.Action, "Deep dive queued (no research yet)") {
		t.Fatalf("A item %+v", ai)
	}
	if ci := byTicker[b.tickers["C"]]; ci.Status != "steady" || ci.Escalation != "" {
		t.Fatalf("C item %+v", ci)
	}
	if len(v.Queued) != 1 || len(v.Waiting) != 1 || !strings.Contains(v.WaitingWhy, "limit of 1 deep dive") {
		t.Fatalf("escalations %+v %+v %q", v.Queued, v.Waiting, v.WaitingWhy)
	}
	if v.Settings == nil || v.Settings.At != "22:00" || v.Settings.Enabled {
		t.Fatalf("settings %+v", v.Settings)
	}

	// run again the same day: no second note per position, the cap holds
	res, err = RunReview(ctx, b.pool, "you", now)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(b.jobs(t, "position_note")); n != 3 {
		t.Fatalf("notes after a rerun %d", n)
	}
	if res.Escalated != 0 || res.Waiting != 1 || len(b.jobs(t, "research")) != 1 {
		t.Fatalf("rerun %+v %v", res, b.jobs(t, "research"))
	}
	// the alert was raised once for the day and held (alert_events lacks portfolio_review)
	var n int
	_ = b.pool.QueryRow(ctx, `select count(*) from alerts where dedupe_key = $1`, "portfolio_review:"+now.Format("2006-01-02")).Scan(&n)
	if n != 1 || len(b.sender.sent) != 0 {
		t.Fatalf("alerts %d sent %v", n, b.sender.sent)
	}

	// the next day the waiting one goes first, oldest first
	res, err = RunReview(ctx, b.pool, "schedule", now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	dives = b.jobs(t, "research")
	if res.Escalated != 1 || len(dives) != 2 || dives[1] != b.stocks["B"] {
		t.Fatalf("next day %+v %v", res, dives)
	}
	_ = b.pool.QueryRow(ctx, `select status from portfolio_escalations where subject_id = $1`, b.stocks["B"]).Scan(&status)
	if status != "queued" {
		t.Fatalf("B %s", status)
	}
	// research landing closes the escalation
	var job, run string
	_ = b.pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('stage', '{}', 'done') returning id::text`).Scan(&job)
	_ = b.pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, job).Scan(&run)
	rexec(t, b.pool, `insert into reports (subject_id, run_id) values ($1, $2)`, b.stocks["A"], run)
	if _, _, _, err := ProcessEscalations(ctx, b.pool, 1, now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	_ = b.pool.QueryRow(ctx, `select status from portfolio_escalations where subject_id = $1`, b.stocks["A"]).Scan(&status)
	if status != "done" {
		t.Fatalf("A after its research %s", status)
	}
}

func TestReviewWaitsForTheResearchBudget(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	rexec(t, b.pool, `insert into settings (key, value) values ('pause_research', '{"paused": true, "by": "you"}') on conflict (key) do update set value = excluded.value`)
	res, err := RunReview(ctx, b.pool, "schedule", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Escalated != 0 || res.Waiting != 2 || res.Held != "Deep research is paused" || len(b.jobs(t, "research")) != 0 {
		t.Fatalf("paused research %+v", res)
	}
	// notes still go out: they are the Portfolio jobs stage's
	if len(b.jobs(t, "position_note")) != 3 {
		t.Fatal("notes")
	}
	// the kill switch skips the pass
	rexec(t, b.pool, `insert into settings (key, value) values ('kill_switch', 'true') on conflict (key) do update set value = excluded.value`)
	if _, err := RunReview(ctx, b.pool, "you", time.Now()); err == nil {
		t.Fatal("ran under the kill switch")
	}
	if code := b.call(t, "POST", "/api/portfolio/review/run", map[string]any{}, nil); code != http.StatusConflict {
		t.Fatalf("run under the kill switch %d", code)
	}
	rexec(t, b.pool, `delete from settings where key = 'kill_switch'`)
	// the scheduled pass does nothing while the switch is off
	rexec(t, b.pool, `delete from portfolio_reviews`)
	if err := ReviewPass(ctx, b.pool); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = b.pool.QueryRow(ctx, `select count(*) from portfolio_reviews`).Scan(&n)
	if n != 0 {
		t.Fatal("the scheduled pass ran with the switch off")
	}
	rexec(t, b.pool, `insert into settings (key, value) values ('portfolio_review_enabled', 'true') on conflict (key) do update set value = excluded.value`)
	t.Cleanup(func() { _, _ = b.pool.Exec(ctx, `delete from settings where key = 'portfolio_review_enabled'`) })
	if err := ReviewPass(ctx, b.pool); err != nil {
		t.Fatal(err)
	}
	_ = b.pool.QueryRow(ctx, `select count(*) from portfolio_reviews where trigger = 'schedule' and status = 'done'`).Scan(&n)
	if n != 1 {
		t.Fatal("the scheduled pass did not run with the switch on")
	}
}

func TestReviewSettingsAndAuth(t *testing.T) {
	b := newReviewBook(t)
	var s ReviewSettings
	if code := b.call(t, "GET", "/api/portfolio/review/settings", nil, &s); code != 200 {
		t.Fatal(code)
	}
	if s.At != "22:00" || !strings.Contains(s.After, "21:00") || !strings.Contains(s.After, "21:30") || s.Knobs.ResearchDays != 30 || s.Knobs.DailyDives != 2 ||
		s.Knobs.IdeasDaily != 5 || s.Knobs.MinStockMcap != 2e9 || s.Knobs.MinCryptoMcap != 1e8 || s.Estimate.Positions != 3 || s.AlertOn {
		t.Fatalf("settings %+v", s)
	}
	if s.NextRunAt.Before(time.Now()) || s.NextRunAt.After(time.Now().Add(25*time.Hour)) {
		t.Fatalf("next run %v", s.NextRunAt)
	}
	// every write needs the token
	for _, w := range []struct{ method, path string }{
		{"POST", "/api/portfolio/review/run"},
		{"POST", "/api/portfolio/positions/research"},
		{"POST", "/api/portfolio/positions/theses"},
		{"POST", "/api/portfolio/positions/" + b.stocks["A"] + "/research"},
		{"POST", "/api/portfolio/positions/" + b.stocks["A"] + "/thesis"},
	} {
		req, _ := http.NewRequest(w.method, b.srv.URL+w.path, strings.NewReader(`{"portfolio_id":"`+b.pid+`"}`))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s without the token: %d", w.method, w.path, resp.StatusCode)
		}
	}
	if len(b.jobs(t, "research")) != 0 || len(b.jobs(t, "thesis_build")) != 0 {
		t.Fatal("a refused write queued a job")
	}
}

func TestPositionResearchAndTheses(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	var v PositionsView
	if code := b.call(t, "GET", "/api/portfolio/positions/research?portfolioId="+b.pid, nil, &v); code != 200 || len(v.Positions) != 3 {
		t.Fatalf("positions %d %+v", code, v)
	}
	rows := map[string]PositionRow{}
	for _, r := range v.Positions {
		rows[r.Ticker] = r
	}
	if r := rows[b.tickers["A"]]; !r.Researchable || r.Why != "" || r.Thesis.Action != "build" || r.Thesis.Label != "Build thesis" || r.Thesis.State != ThesisNone {
		t.Fatalf("A %+v", r)
	}
	if r := rows[b.tickers["B"]]; r.Thesis.Action != "rebuild" || r.Thesis.Label != "Rebuild thesis" || r.Thesis.State != ThesisActive || r.Thesis.Scope != "Synthetic book" {
		t.Fatalf("B %+v", r)
	}
	if v.Research.Count != 3 || v.Theses.Count != 3 || v.ResearchBlock != "" || v.ThesisBlock != "" {
		t.Fatalf("batch %+v %+v %q %q", v.Research, v.Theses, v.ResearchBlock, v.ThesisBlock)
	}

	// Research this: the confirm's preview, then one deep dive in your lane
	var p ResearchPreview
	if code := b.call(t, "GET", "/api/portfolio/positions/"+b.stocks["A"]+"/research?portfolioId="+b.pid, nil, &p); code != 200 || !p.Researchable || p.Kind != "stock" {
		t.Fatalf("preview %d %+v", code, p)
	}
	var q QueueResult
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["A"]+"/research", map[string]any{"portfolio_id": b.pid}, &q); code != 201 || q.Job == nil {
		t.Fatalf("research %d %+v", code, q)
	}
	var by, trig string
	_ = b.pool.QueryRow(ctx, `select queued_by, subject->>'trigger' from jobs where id = $1`, q.Job.ID).Scan(&by, &trig)
	if by != "you" || trig != "portfolio" {
		t.Fatalf("lane %q trigger %q", by, trig)
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["A"]+"/research", map[string]any{"portfolio_id": b.pid}, nil); code != 409 {
		t.Fatalf("second deep dive %d", code)
	}
	// an asset not in the book
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.sid+"/research", map[string]any{"portfolio_id": b.pid}, nil); code != 404 {
		t.Fatalf("not held %d", code)
	}

	// Build thesis in the book's scope; Rebuild thesis on B's standing version
	var bt map[string]any
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["A"]+"/thesis", map[string]any{"portfolio_id": b.pid}, &bt); code != 202 || bt["action"] != "build" {
		t.Fatalf("build %d %v", code, bt)
	}
	var pid, status string
	_ = b.pool.QueryRow(ctx, `select coalesce(subject->>'portfolio_id', ''), coalesce(subject->>'status', '') from jobs where id = $1`, bt["job_id"]).Scan(&pid, &status)
	if pid != b.pid || status != "" {
		t.Fatalf("build scope %q status %q", pid, status)
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["A"]+"/thesis", map[string]any{"portfolio_id": b.pid}, nil); code != 409 {
		t.Fatalf("second build %d", code)
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["B"]+"/thesis", map[string]any{"portfolio_id": b.pid}, &bt); code != 202 || bt["action"] != "rebuild" {
		t.Fatalf("rebuild %d %v", code, bt)
	}
	var rebuildOf string
	_ = b.pool.QueryRow(ctx, `select coalesce(subject->>'rebuild_of', ''), coalesce(subject->>'status', '') from jobs where id = $1`, bt["job_id"]).Scan(&rebuildOf, &status)
	if rebuildOf == "" || status != "proposed" {
		t.Fatalf("rebuild %q %q", rebuildOf, status)
	}

	// the batches: what is already on its way is said per row, never twice
	var out struct {
		Queued  int              `json:"queued"`
		Results []PositionResult `json:"results"`
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/research", map[string]any{"portfolio_id": b.pid}, &out); code != 200 || out.Queued != 2 || len(out.Results) != 3 {
		t.Fatalf("research all %d %+v", code, out)
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/theses", map[string]any{"portfolio_id": b.pid}, &out); code != 200 || out.Queued != 1 || len(out.Results) != 3 {
		t.Fatalf("theses all %d %+v", code, out)
	}

	// a spent Deep research budget turns Research this off with the reason
	rexec(t, b.pool, `update jobs set status = 'cancelled' where kind = 'research' and status = 'queued'`)
	rexec(t, b.pool, `update settings set value = '{"usd": 0.0001, "by": "you"}' where key = 'budget_research'`)
	var job string
	_ = b.pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('research', '{}', 'done') returning id::text`).Scan(&job)
	rexec(t, b.pool, `insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd) values ($1, 'project', 'deepseek', 'm', now(), '{}', 0.01)`, job)
	v = PositionsView{}
	b.call(t, "GET", "/api/portfolio/positions/research?portfolioId="+b.pid, nil, &v)
	if !strings.HasPrefix(v.ResearchBlock, "Today's Deep research budget is spent") || v.Research.Count != 0 || v.Positions[0].Why != v.ResearchBlock {
		t.Fatalf("spent %q %+v", v.ResearchBlock, v.Research)
	}
	if code := b.call(t, "POST", "/api/portfolio/positions/"+b.stocks["C"]+"/research", map[string]any{"portfolio_id": b.pid}, nil); code != 409 {
		t.Fatalf("research past the budget %d", code)
	}
}

// seedStockTheme makes an adopted stock theme holding the book's A with
// members of every size, with 40 days of synthetic closes against SPY.
func seedStockTheme(t *testing.T, b *reviewBook) map[string]string {
	ctx := context.Background()
	pool := b.pool
	keys := map[string]string{
		"big":    "us:RVBIG" + b.tag,
		"mid":    "us:RVMID" + b.tag,
		"small":  "us:RVSML" + b.tag,
		"held":   stockKey(b.tickers["C"]),
		"etf":    "us:SMH",
		"reject": "us:RVREJ" + b.tag,
		"self":   stockKey(b.tickers["A"]),
	}
	var sid, tid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('theme', $1, 'Synthetic power', 'theme') returning id::text`, "rv-theme-"+b.tag).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into themes (subject_id, slug, name, market, source, status, benchmark) values ($1, $2, 'Synthetic power', 'stocks', 'operator', 'active', 'SPY') returning id::text`,
		sid, "rv-theme-"+b.tag).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from themes where id = $1`, tid)
		_, _ = pool.Exec(ctx, `delete from theme_member_daily where coingecko_id like '%' || $1`, b.tag)
	})
	mcaps := map[string]float64{"big": 9e10, "mid": 4e9, "small": 8e8, "held": 5e9, "etf": 5e10, "reject": 6e9, "self": 3e9}
	growth := map[string]float64{"big": 0.05, "mid": 0.30, "small": 0.5, "held": 0, "etf": 0, "reject": 0.2, "self": 0.1}
	for label, k := range keys {
		rexec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, name, role) values ($1, $2, $3, $3, 'member') on conflict do nothing`,
			tid, k, strings.TrimPrefix(k, "us:"))
		if label == "etf" {
			continue
		}
		for d := 40; d >= 0; d-- {
			price := 50 * (1 + growth[label]*float64(40-d)/40)
			rexec(t, pool, `insert into theme_member_daily (coingecko_id, day, price_usd, market_cap, volume_usd) values ($1, current_date - $2::int, $3, $4, 1e8)
				on conflict (coingecko_id, day) do update set price_usd = excluded.price_usd, market_cap = excluded.market_cap`, k, d, price, mcaps[label]*price/50)
		}
	}
	for d := 40; d >= 0; d-- {
		rexec(t, pool, `insert into theme_member_daily (coingecko_id, day, price_usd, market_cap) values ('us:SPY', current_date - $1::int, $2, 1)
			on conflict (coingecko_id, day) do update set price_usd = excluded.price_usd`, d, 500*(1+0.05*float64(40-d)/40))
	}
	// the operator rejected one before
	rexec(t, pool, `insert into subjects (kind, identifier, symbol, status) values ('stock', $1, $1, 'dropped')`, strings.TrimPrefix(keys["reject"], "us:"))
	return keys
}

func TestReviewIdeasGoOnPortfolioIdeas(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	keys := seedStockTheme(t, b)
	k := ReadReviewKnobs(ctx, b.pool)
	found, why, err := FindIdeas(ctx, b.pool, k, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]IdeaCandidate{}
	for _, c := range found {
		got[c.Key] = c
	}
	if _, ok := got[keys["mid"]]; !ok || len(got) < 2 {
		t.Fatalf("found %v (why %v)", found, why)
	}
	if why[keys["small"]] != "below the market cap floor" || why[keys["held"]] != "already held" || why[keys["etf"]] != "an ETF" || why[keys["reject"]] != "rejected" {
		t.Fatalf("filtered %v", why)
	}
	if _, ok := got[keys["self"]]; ok {
		t.Fatal("a held position suggested to itself")
	}
	mid := got[keys["mid"]]
	if mid.Rel30 == nil || *mid.Rel30 < 10 || mid.SourceTicker == "" || !hasStr(mid.Sources, "theme") {
		t.Fatalf("mid %+v", mid)
	}

	// the pass writes them to Portfolio ideas, with the day's one lines job
	res, err := RunReview(ctx, b.pool, "schedule", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Ideas < 2 {
		t.Fatalf("ideas %+v", res)
	}
	var listID, owner, purpose, name string
	if err := b.pool.QueryRow(ctx, `select id::text, owner, purpose, name from watchlists where purpose = 'portfolio_ideas'`).Scan(&listID, &owner, &purpose, &name); err != nil {
		t.Fatal(err)
	}
	if owner != "mandate" || name != IdeasListName {
		t.Fatalf("list %s %s %s", owner, purpose, name)
	}
	items, err := Items(ctx, b.pool, listID)
	if err != nil || len(items) != res.Ideas {
		t.Fatalf("items %d %v", len(items), err)
	}
	items = WithIdeas(ctx, b.pool, items)
	for _, it := range items {
		if it.Idea == nil || it.AddedBy != "mandate" || !strings.HasPrefix(it.Note, "Similar to ") || it.EntryPrice == nil {
			t.Fatalf("item %+v %+v", it, it.Idea)
		}
	}
	lines := b.jobs(t, "idea_lines")
	if len(lines) != 1 {
		t.Fatalf("idea lines jobs %v", lines)
	}
	// the API carries the idea on the row
	var api []WatchItem
	if code := b.call(t, "GET", "/api/watchlists/"+listID+"/items", nil, &api); code != 200 || len(api) == 0 || api[0].Idea == nil || api[0].Idea.SourceTicker == "" {
		t.Fatalf("api items %d %+v", code, api)
	}
	// Mandate picks stays Mandate list everything else finds; ideas sits second
	lists, _ := ListWatchlists(ctx, b.pool)
	if len(lists) < 2 || lists[0].Purpose != "" || lists[0].Owner != "mandate" || lists[1].Purpose != IdeasPurpose {
		t.Fatalf("lists %+v", lists[:2])
	}
	if err := DeleteWatchlist(ctx, b.pool, listID); err == nil {
		t.Fatal("the ideas list was deleted")
	}
	// an idea only on Portfolio ideas gets no nightly fact pack
	rexec(t, b.pool, `update jobs set status = 'cancelled' where kind = 'fact_pack' and status = 'queued'`)
	if _, err := EnqueueFactPacks(ctx, b.pool); err != nil {
		t.Fatal(err)
	}
	var packs int
	_ = b.pool.QueryRow(ctx, `select count(*) from jobs j join watchlist_items i on i.subject_id = j.subject_id where j.kind = 'fact_pack' and j.status = 'queued' and i.watchlist_id = $1`, listID).Scan(&packs)
	if packs != 0 {
		t.Fatalf("fact packs for ideas %d", packs)
	}

	// a rejected idea stays listed, marked, and is never added again
	first := items[0]
	rexec(t, b.pool, `update subjects set status = 'dropped' where id = $1`, first.SubjectID)
	rexec(t, b.pool, `delete from portfolio_ideas where subject_id = $1`, first.SubjectID)
	res, err = RunReview(ctx, b.pool, "you", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var again int
	_ = b.pool.QueryRow(ctx, `select count(*) from portfolio_ideas where subject_id = $1`, first.SubjectID).Scan(&again)
	items2, _ := Items(ctx, b.pool, listID)
	rejected := false
	for _, it := range items2 {
		if it.SubjectID == first.SubjectID && it.RejectedAt != nil {
			rejected = true
		}
	}
	if again != 0 || !rejected || res.Ideas != 0 {
		t.Fatalf("rejected idea: again %d rejected %v ideas %d", again, rejected, res.Ideas)
	}
	if len(b.jobs(t, "idea_lines")) != 1 {
		t.Fatal("a second lines job")
	}
}

// A coin in the book: its CoinGecko category's other coins are ideas, sized
// from the category cache, with a stablecoin and a small coin left out.
func TestCryptoIdeasFromCategories(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	rexec(t, b.pool, `update portfolio_positions set status = 'closed' where status = 'open'`)
	coin := "rv-coin-" + b.tag
	var sid string
	if err := b.pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, $1, 'RVC', 'position') returning id::text`, coin).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if _, err := InsertLog(ctx, b.pool, LogInput{PortfolioID: b.pid, SubjectID: sid, QtyDelta: f64(5), Price: 2, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	cat := "rv-cat-" + b.tag
	peers := map[string]float64{"rv-peer-big-" + b.tag: 4e9, "rv-peer-small-" + b.tag: 5e7, "rv-stable-" + b.tag: 9e9}
	rexec(t, b.pool, `insert into coin_categories (coin_id, category_id) values ($1, $2)`, coin, cat)
	body := "["
	i := 0
	for id, mc := range peers {
		rexec(t, b.pool, `insert into coin_categories (coin_id, category_id) values ($1, $2)`, id, cat)
		if i > 0 {
			body += ","
		}
		body += fmt.Sprintf(`{"id": %q, "symbol": "x%d", "name": "Peer %d", "price": 1.5, "market_cap": %g, "volume": %g}`, id, i, i, mc, mc/10)
		i++
	}
	body += "]"
	rexec(t, b.pool, `insert into coingecko_reads (kind, key, body) values ('category_members', $1, $2::jsonb) on conflict (kind, key) do update set body = excluded.body, read_at = now()`, cat, body)
	rexec(t, b.pool, `insert into coin_categories (coin_id, category_id) values ($1, 'stablecoins') on conflict do nothing`, "rv-stable-"+b.tag)
	t.Cleanup(func() {
		_, _ = b.pool.Exec(ctx, `delete from coin_categories where category_id = $1 or coin_id like 'rv-%'`, cat)
		_, _ = b.pool.Exec(ctx, `delete from coingecko_reads where key = $1`, cat)
	})
	found, why, err := FindIdeas(ctx, b.pool, ReadReviewKnobs(ctx, b.pool), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Key != "rv-peer-big-"+b.tag || found[0].Market != "crypto" || found[0].SourceTicker != "RVC" || !hasStr(found[0].Sources, "category") {
		t.Fatalf("found %+v why %v", found, why)
	}
	if why["rv-peer-small-"+b.tag] != "below the market cap floor" || why["rv-stable-"+b.tag] != "a stablecoin" {
		t.Fatalf("why %v", why)
	}
	res, err := RunReview(ctx, b.pool, "you", time.Now())
	if err != nil || res.Ideas != 1 {
		t.Fatalf("review %+v %v", res, err)
	}
	var kind string
	_ = b.pool.QueryRow(ctx, `select s.kind from portfolio_ideas p join subjects s on s.id = p.subject_id where p.key = $1`, "rv-peer-big-"+b.tag).Scan(&kind)
	if kind != "coin" {
		t.Fatalf("idea subject kind %q", kind)
	}
}
