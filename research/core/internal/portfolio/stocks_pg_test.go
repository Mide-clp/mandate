package portfolio

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Stock research from any list against a
// throwaway Postgres: a stock previews with its kind, the equity cost and
// the Deep research budget; a Mandate pick researched recently is refused
// and an old one is offered again; a batch previews and queues per item; a
// spent research budget is said in the preview and the deep dive still
// queues for the reset. Every row is synthetic.

func init() { resolveStocks = false }

func seedOn(t *testing.T, f *fixture, list, kind string) (subject, item string) {
	t.Helper()
	ctx := context.Background()
	subject, _ = seedSubject(t, f.pool, kind, "watchlist")
	if err := f.pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price) values ($1, $2, 1) returning id::text`,
		list, subject).Scan(&item); err != nil {
		t.Fatal(err)
	}
	return subject, item
}

func mandateList(t *testing.T, f *fixture) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), `select id::text from watchlists where owner = 'mandate' order by created_at limit 1`).Scan(&id); err == nil {
		return id
	}
	if err := f.pool.QueryRow(context.Background(), `insert into watchlists (owner, name) values ('mandate', 'Mandate picks') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func addReport(t *testing.T, f *fixture, subject string, age time.Duration) {
	t.Helper()
	ctx := context.Background()
	var job, run string
	if err := f.pool.QueryRow(ctx, `insert into jobs (kind, subject, status, subject_id) values ('research', '{}'::jsonb, 'done', $1) returning id::text`, subject).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), $1, 'done', 'recorded', 'synthesis-test', $2)
		returning id::text`, job, subject).Scan(&run); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into reports (subject_id, run_id, summary, thesis, created_at) values ($1, $2, 'synthetic', 'synthetic', now() - $3::interval)`,
		subject, run, fmt.Sprintf("%d seconds", int(age.Seconds()))); err != nil {
		t.Fatal(err)
	}
}

func cancelJobs(f *fixture, subjects ...string) {
	_, _ = f.pool.Exec(context.Background(), `update jobs set status = 'cancelled' where status in ('queued', 'running') and subject_id = any($1::uuid[])`, subjects)
}

func TestStockResearchPreviewAndQueue(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	stock, item := seedOn(t, f, f.list, "stock")
	defer cancelJobs(f, stock)
	var p ResearchPreview
	if code := f.call(t, "GET", "/api/watchlist-items/"+item+"/research", nil, &p); code != 200 {
		t.Fatalf("preview %d", code)
	}
	if !p.Researchable || p.Kind != "stock" || p.Why != "" || p.MandatePick || p.Budget.Fits == 0 && !p.Budget.Spent {
		t.Fatalf("preview %+v", p)
	}
	var q struct {
		Job *JobRef `json:"job"`
	}
	if code := f.call(t, "POST", "/api/watchlist-items/"+item+"/research", map[string]any{}, &q); code != 201 || q.Job == nil {
		t.Fatalf("queue %d %+v", code, q)
	}
	var kind, by string
	var prio int
	_ = f.pool.QueryRow(ctx, `select subject->>'kind', queued_by, priority from jobs where id = $1`, q.Job.ID).Scan(&kind, &by, &prio)
	if kind != "stock" || by != "you" || prio < 3 {
		t.Fatalf("job %s %s %d", kind, by, prio)
	}
	// the items list carries the stock's sector words once its identity is written
	if _, err := f.pool.Exec(ctx, `update subjects set chain = 'XNAS', meta = meta || '{"cik":"1990001","exchange":"Nasdaq","sector":"Technology","sic_description":"Computer Storage Devices"}'::jsonb where id = $1`, stock); err != nil {
		t.Fatal(err)
	}
	var items []WatchItem
	f.call(t, "GET", "/api/watchlists/"+f.list+"/items", nil, &items)
	found := false
	for _, it := range items {
		if it.SubjectID == stock {
			found = it.Sector == "Technology" && it.Exchange == "Nasdaq" && it.SICDescription == "Computer Storage Devices" && it.Chain == "XNAS"
		}
	}
	if !found {
		t.Fatalf("sector not on the item: %+v", items)
	}
	// the cost quote for a stock is sized on four equity researchers
	var cost map[string]any
	if code := f.call(t, "GET", "/api/watchlists/"+f.list+"/research-cost?kind=stock", nil, &cost); code != 200 || cost["cap_usd"] == nil {
		t.Fatalf("cost %d %v", code, cost)
	}
}

func TestMandatePickRecentRefusedOldOffered(t *testing.T) {
	f := newFixture(t)
	hl := mandateList(t, f)
	fresh, freshItem := seedOn(t, f, hl, "token")
	old, oldItem := seedOn(t, f, hl, "stock")
	never, neverItem := seedOn(t, f, hl, "coin")
	defer cancelJobs(f, fresh, old, never)
	addReport(t, f, fresh, 3*24*time.Hour)
	addReport(t, f, old, 20*24*time.Hour)
	var p ResearchPreview
	f.call(t, "GET", "/api/watchlist-items/"+freshItem+"/research", nil, &p)
	if p.Researchable || !p.MandatePick || !strings.Contains(p.Why, "14 days") {
		t.Fatalf("recent pick preview %+v", p)
	}
	var e map[string]any
	if code := f.call(t, "POST", "/api/watchlist-items/"+freshItem+"/research", map[string]any{}, &e); code != 409 {
		t.Fatalf("recent pick queued: %d %v", code, e)
	}
	f.call(t, "GET", "/api/watchlist-items/"+oldItem+"/research", nil, &p)
	if !p.Researchable || p.LastResearched == nil {
		t.Fatalf("old pick %+v", p)
	}
	if code := f.call(t, "POST", "/api/watchlist-items/"+oldItem+"/research", map[string]any{}, nil); code != 201 {
		t.Fatalf("old pick: %d", code)
	}
	if code := f.call(t, "POST", "/api/watchlist-items/"+neverItem+"/research", map[string]any{}, nil); code != 201 {
		t.Fatalf("never researched pick: %d", code)
	}
}

func TestBatchResearch(t *testing.T) {
	f := newFixture(t)
	a, ai := seedOn(t, f, f.list, "stock")
	b, bi := seedOn(t, f, f.list, "token")
	c, ci := seedOn(t, f, f.list, "fx")
	defer cancelJobs(f, a, b, c)
	var bp BatchPreview
	if code := f.call(t, "GET", "/api/watchlists/"+f.list+"/research-preview?items="+ai+","+bi+","+ci, nil, &bp); code != 200 {
		t.Fatalf("batch preview %d", code)
	}
	if bp.Count != 2 || bp.Skipped != 1 || len(bp.Items) != 3 {
		t.Fatalf("batch preview %+v", bp)
	}
	var out struct {
		Results []BatchResult `json:"results"`
		Queued  int           `json:"queued"`
	}
	if code := f.call(t, "POST", "/api/watchlists/"+f.list+"/research", map[string]any{"item_ids": []string{ai, bi, ci}}, &out); code != 201 {
		t.Fatalf("batch %d", code)
	}
	if out.Queued != 2 || out.Results[2].Status != "refused" || out.Results[0].Status != "queued" {
		t.Fatalf("batch %+v", out)
	}
	// again: both are already queued, nothing new
	f.call(t, "POST", "/api/watchlists/"+f.list+"/research", map[string]any{"item_ids": []string{ai, bi}}, &out)
	if out.Queued != 0 || out.Results[0].Status != "already_queued" {
		t.Fatalf("second batch %+v", out)
	}
	// an item from another list is refused
	other := mandateList(t, f)
	_, oi := seedOn(t, f, other, "coin")
	if code := f.call(t, "POST", "/api/watchlists/"+f.list+"/research", map[string]any{"item_ids": []string{oi}}, nil); code != 404 {
		t.Fatalf("foreign item: %d", code)
	}
	if code := f.call(t, "POST", "/api/watchlists/"+f.list+"/research", map[string]any{"item_ids": []string{}}, nil); code != 400 {
		t.Fatalf("empty batch: %d", code)
	}
}

func TestResearchBudgetSpentSaysSoAndStillQueues(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var old []byte
	_ = f.pool.QueryRow(ctx, `select value from settings where key = 'budget_research'`).Scan(&old)
	defer func() {
		if old != nil {
			_, _ = f.pool.Exec(ctx, `update settings set value = $1 where key = 'budget_research'`, old)
		} else {
			_, _ = f.pool.Exec(ctx, `delete from settings where key = 'budget_research'`)
		}
	}()
	zero, _ := json.Marshal(map[string]any{"usd": 0, "by": "test"})
	if _, err := f.pool.Exec(ctx, `insert into settings (key, value) values ('budget_research', $1) on conflict (key) do update set value = excluded.value`, zero); err != nil {
		t.Fatal(err)
	}
	stock, item := seedOn(t, f, f.list, "stock")
	defer cancelJobs(f, stock)
	var p ResearchPreview
	f.call(t, "GET", "/api/watchlist-items/"+item+"/research", nil, &p)
	if !p.Budget.Spent || !strings.Contains(p.Budget.Sentence, "starts after the reset") || p.Budget.Until == "" {
		t.Fatalf("budget %+v", p.Budget)
	}
	if code := f.call(t, "POST", "/api/watchlist-items/"+item+"/research", map[string]any{}, nil); code != 201 {
		t.Fatalf("queue with the budget spent: %d", code)
	}
}

func TestEnsureStockFindsTheTickerWhateverItsExchange(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	tk := fmt.Sprintf("ZQ%04d", rand.Intn(10000))
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, symbol, status, meta) values ('stock', 'XNYS', $1, 'Synthetic Corp', $1, 'watchlist',
		'{"cik":"1990009"}'::jsonb) returning id::text`, tk).Scan(&id); err != nil {
		t.Fatal(err)
	}
	got, err := EnsureSubject(ctx, pool, nil, SubjectSpec{AssetType: "stock", Identifier: strings.ToLower(tk)}, "watchlist")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id {
		t.Fatalf("a second stock row was made for %s: %s, want %s", tk, got.ID, id)
	}
}
