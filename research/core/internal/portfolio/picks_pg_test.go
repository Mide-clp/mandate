package portfolio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/core/internal/settings"
)

// Mandate picks, the rejected mark, the research path and the one-off,
// against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN). Every row is synthetic;
// prices come from a fixture quoter, never a live source.

func fixedQuoter(p float64) Quoter {
	return func(_ context.Context, ts []prices.Target, _ time.Time) ([]prices.Mark, []string) {
		var out []prices.Mark
		for _, t := range ts {
			out = append(out, prices.Mark{SubjectID: t.SubjectID, Price: p, Source: "fixture"})
		}
		return out, nil
	}
}

func seedSubject(t *testing.T, pool *pgxpool.Pool, kind, status string) (string, string) {
	t.Helper()
	tag := fmt.Sprintf("T%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	var chain any
	if kind == "token" {
		chain = "solana"
	}
	var id string
	if err := pool.QueryRow(context.Background(), `insert into subjects (kind, chain, identifier, name, symbol, status)
		values ($1, $2, $3, $4, $4, $5) returning id::text`, kind, chain, "id"+tag, "Coin"+tag, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, "Coin" + tag
}

func inTx(t *testing.T, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(context.Background(), pool, fn); err != nil {
		t.Fatal(err)
	}
}

func mandateItems(t *testing.T, pool *pgxpool.Pool, sid string) int {
	t.Helper()
	var n int
	_ = pool.QueryRow(context.Background(), `select count(*) from watchlist_items i join watchlists w on w.id = i.watchlist_id
		where w.owner = 'mandate' and i.subject_id = $1`, sid).Scan(&n)
	return n
}

func TestPickRoute(t *testing.T) {
	cases := []struct {
		t        prices.Target
		cg, mint string
		ok       bool
		kind     string
	}{
		{prices.Target{Kind: "coin", Identifier: "sui"}, "", "", true, "coin"},
		{prices.Target{Kind: "token", Chain: "solana", Identifier: "MINT"}, "", "", true, "token"},
		{prices.Target{Kind: "protocol", Identifier: "makina"}, "", "", false, "protocol"},
		{prices.Target{Kind: "protocol", Identifier: "proto"}, "proto-coin", "", true, "coin"},
		{prices.Target{Kind: "project", Identifier: "proj"}, "", "MINT2", true, "token"},
		{prices.Target{Kind: "stock", Identifier: "OKLO"}, "", "", true, "stock"},
	}
	for _, c := range cases {
		got, ok, _ := pickRoute(c.t, c.cg, c.mint)
		if ok != c.ok || got.Kind != c.kind {
			t.Errorf("%+v: got %+v ok %v", c.t, got, ok)
		}
	}
}

func TestAddPickIsIdempotentAndKeepsTheFirstEntry(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, pool, "token", "watchlist")
	first := QuoteEntry(ctx, pool, fixedQuoter(0.5), sid, time.Now())
	if first.Price == nil || *first.Price != 0.5 {
		t.Fatalf("entry = %+v", first)
	}
	var id1, id2 string
	var made1, made2 bool
	inTx(t, pool, func(tx pgx.Tx) (err error) { id1, made1, err = AddPick(ctx, tx, sid, "user", first, ""); return })
	inTx(t, pool, func(tx pgx.Tx) (err error) {
		id2, made2, err = AddPick(ctx, tx, sid, "user", QuoteEntry(ctx, pool, fixedQuoter(9), sid, time.Now()), "")
		return
	})
	if !made1 || made2 || id1 != id2 {
		t.Fatalf("first %s %v, second %s %v", id1, made1, id2, made2)
	}
	if n := mandateItems(t, pool, sid); n != 1 {
		t.Fatalf("%d rows on Mandate picks", n)
	}
	var entry float64
	var by string
	_ = pool.QueryRow(ctx, `select entry_price::float8, added_by from watchlist_items where id = $1`, id1).Scan(&entry, &by)
	if entry != 0.5 || by != "user" {
		t.Fatalf("entry %v by %s", entry, by)
	}
	lists, err := ListsOf(ctx, pool, sid)
	if err != nil || len(lists) != 1 || lists[0].Owner != "mandate" || lists[0].Name == "" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}
}

// An unpriceable subject (a protocol with no token) is still watched, with no entry price.
func TestAddPickWithoutAPrice(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, pool, "protocol", "watchlist")
	e := QuoteEntry(ctx, pool, fixedQuoter(1), sid, time.Now())
	if e.Price != nil {
		t.Fatalf("a protocol with no token was priced: %+v", e)
	}
	inTx(t, pool, func(tx pgx.Tx) error { _, _, err := AddPick(ctx, tx, sid, "user", e, ""); return err })
	if mandateItems(t, pool, sid) != 1 {
		t.Fatal("not on Mandate picks")
	}
}

// A rejected coin stays on the list, marked, with its entry price; the mark goes when it is watched again.
func TestRejectedItemsStayMarked(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, pool, "token", "watchlist")
	var listID, itemID string
	inTx(t, pool, func(tx pgx.Tx) (err error) {
		itemID, _, err = AddPick(ctx, tx, sid, "user", QuoteEntry(ctx, pool, fixedQuoter(2), sid, time.Now()), "")
		if err == nil {
			listID, _, err = MandateList(ctx, tx)
		}
		return
	})
	find := func() WatchItem {
		items, err := Items(ctx, pool, listID)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.ID == itemID {
				return it
			}
		}
		t.Fatal("item gone from the list")
		return WatchItem{}
	}
	if it := find(); it.RejectedAt != nil || it.RejectedBy != "" {
		t.Fatalf("watched item marked: %+v", it)
	}
	if _, err := pool.Exec(ctx, `update subjects set status = 'dropped' where id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, 'watchlist', 'dropped', '', 'console')`, sid)
	it := find()
	if it.RejectedAt == nil || it.RejectedBy != "you" || it.EntryPrice == nil || *it.EntryPrice != 2 {
		t.Fatalf("rejected item = %+v", it)
	}
	if _, err := pool.Exec(ctx, `update subjects set status = 'watchlist' where id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	if it := find(); it.RejectedAt != nil {
		t.Fatalf("mark kept after watching again: %+v", it)
	}
}

func TestResearchStage(t *testing.T) {
	cases := map[[3]string]string{
		{"queued", "", ""}:                       "queued",
		{"queued", "waiting: no AI service", ""}: "waiting",
		{"running", "", "project"}:               "researching",
		{"running", "", "contrarian"}:            "testing",
		{"running", "", "synthesis"}:             "writing",
		{"done", "", ""}:                         "done",
		{"failed", "boom", ""}:                   "failed",
		{"", "", ""}:                             "none",
	}
	for in, want := range cases {
		if got := researchStage(in[0], in[1], in[2]); got != want {
			t.Errorf("%v: %s, want %s", in, got, want)
		}
	}
}

func TestAutoNote(t *testing.T) {
	d := func(s string) *decimal.Decimal { v := decimal.RequireFromString(s); return &v }
	room := &settings.DeepDiveQuote{USD: d("0.11"), DailyUSD: d("1"), SpentToday: decimal.RequireFromString("0.5")}
	full := &settings.DeepDiveQuote{USD: d("0.11"), DailyUSD: d("1"), SpentToday: decimal.RequireFromString("0.95")}
	if n := autoNote("token", false, room); n != "" {
		t.Errorf("room: %q", n)
	}
	if n := autoNote("token", false, full); !strings.Contains(n, "budget") {
		t.Errorf("full: %q", n)
	}
	if n := autoNote("token", true, room); !strings.Contains(n, "kill switch") {
		t.Errorf("kill: %q", n)
	}
	if n := autoNote("stock", false, room); n != "" {
		t.Errorf("a stock is researched now: %q", n)
	}
	if n := autoNote("fx", false, room); !strings.Contains(n, "Not researched") {
		t.Errorf("currency: %q", n)
	}
	if n := autoNote("coin", false, nil); n != "" {
		t.Errorf("no quote: %q", n)
	}
}

// Never a second deep dive while one is queued or running; a currency is
// refused, a stock is researched (the equity researchers).
func TestQueueDeepDiveDuplicateRule(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, pool, "token", "watchlist")
	res, err := QueueDeepDive(ctx, pool, sid, "watchlist", "user")
	if err != nil || res.Job == nil || res.Existing {
		t.Fatalf("first: %+v %v", res, err)
	}
	var kind, trig, jsid string
	_ = pool.QueryRow(ctx, `select kind, subject->>'trigger', subject_id::text from jobs where id = $1`, res.Job.ID).Scan(&kind, &trig, &jsid)
	if kind != DeepDiveKind || trig != "watchlist" || jsid != sid {
		t.Fatalf("job %s %s %s", kind, trig, jsid)
	}
	again, err := QueueDeepDive(ctx, pool, sid, "watchlist", "user")
	if !errors.Is(err, ErrAlreadyQueued) || again == nil || again.Job.ID != res.Job.ID {
		t.Fatalf("second: %+v %v", again, err)
	}
	// A job the console queued without a subject_id still counts.
	sid2, _ := seedSubject(t, pool, "token", "watchlist")
	if _, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority) select 'research', jsonb_build_object('kind', kind, 'chain', chain,
		'identifier', identifier, 'name', name), 2 from subjects where id = $1`, sid2); err != nil {
		t.Fatal(err)
	}
	if _, err := QueueDeepDive(ctx, pool, sid2, "watchlist", "user"); !errors.Is(err, ErrAlreadyQueued) {
		t.Fatalf("by identity: %v", err)
	}
	fx, _ := seedSubject(t, pool, "fx", "watchlist")
	if _, err := QueueDeepDive(ctx, pool, fx, "watchlist", "user"); !errors.Is(err, ErrNotResearchable) {
		t.Fatalf("currency: %v", err)
	}
	stock, _ := seedSubject(t, pool, "stock", "watchlist")
	sres, err := QueueDeepDive(ctx, pool, stock, "watchlist", "user")
	if err != nil || sres.Job == nil {
		t.Fatalf("stock: %+v %v", sres, err)
	}
	var skind string
	_ = pool.QueryRow(ctx, `select subject->>'kind' from jobs where id = $1`, sres.Job.ID).Scan(&skind)
	if skind != "stock" {
		t.Fatalf("stock job subject kind %q", skind)
	}
	_, _ = pool.Exec(ctx, `update jobs set status = 'cancelled' where subject_id in ($1, $2, $3) or subject->>'identifier' in
		(select identifier from subjects where id in ($1, $2))`, sid, sid2, stock)
}

// The HTTP surface: preview, queue, the 409 on a second ask, the switch with its old value, and the lists of a subject.
func TestResearchEndpoints(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	sid, _ := seedSubject(t, f.pool, "coin", "watchlist")
	var item string
	if err := f.pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price) values ($1, $2, 1) returning id::text`, f.list, sid).Scan(&item); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, f.srv.URL+path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+testToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		return resp.StatusCode, b.String()
	}
	if code, body := call("GET", "/api/watchlist-items/"+item+"/research", ""); code != 200 || !strings.Contains(body, `"researchable":true`) || !strings.Contains(body, `"open":null`) {
		t.Fatalf("preview %d %s", code, body)
	}
	if code, body := call("POST", "/api/watchlist-items/"+item+"/research", "{}"); code != 201 {
		t.Fatalf("queue %d %s", code, body)
	}
	if code, body := call("POST", "/api/watchlist-items/"+item+"/research", "{}"); code != 409 || !strings.Contains(body, "already queued") {
		t.Fatalf("second %d %s", code, body)
	}
	if code, body := call("GET", "/api/watchlists/"+f.list+"/items", ""); code != 200 || !strings.Contains(body, `"stage":"queued"`) {
		t.Fatalf("items %d %s", code, body)
	}
	if code, body := call("PUT", "/api/watchlists/"+f.list+"/research-on-add", `{"on": true}`); code != 200 || !strings.Contains(body, `"was":false`) {
		t.Fatalf("switch %d %s", code, body)
	}
	if code, _ := call("PUT", "/api/watchlists/"+f.list+"/research-on-add", `{}`); code != 400 {
		t.Fatalf("bad switch %d", code)
	}
	if code, body := call("GET", "/api/watchlists/"+f.list+"/research-cost", ""); code != 200 || !strings.Contains(body, `"cap_usd"`) {
		t.Fatalf("cost %d %s", code, body)
	}
	if code, body := call("GET", "/api/subjects/"+sid+"/lists", ""); code != 200 || !strings.Contains(body, "Synthetic list") {
		t.Fatalf("lists %d %s", code, body)
	}
	_, _ = f.pool.Exec(ctx, `update jobs set status = 'cancelled' where subject_id = $1`, sid)
}

// The switch queues a deep dive for a new coin, and only one.
func TestAutoResearchOnAdd(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	if killOn(ctx, pool) {
		t.Skip("the test database has the kill switch on")
	}
	var list string
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name, research_on_add) values ('user', 'Synthetic auto list', true) returning id::text`).Scan(&list); err != nil {
		t.Fatal(err)
	}
	sid, _ := seedSubject(t, pool, "token", "watchlist")
	var item string
	_ = pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2) returning id::text`, list, sid).Scan(&item)
	job, note := AutoResearch(ctx, pool, item)
	if job == nil {
		if strings.Contains(note, "budget") {
			t.Skip("the test database's budget is spent: " + note)
		}
		t.Fatalf("nothing queued: %q", note)
	}
	if job2, note2 := AutoResearch(ctx, pool, item); job2 != nil || !strings.Contains(note2, "already queued") {
		t.Fatalf("second: %+v %q", job2, note2)
	}
	_, _ = pool.Exec(ctx, `update jobs set status = 'cancelled' where subject_id = $1`, sid)
	// Off by default: a list without the switch queues nothing.
	var off string
	_ = pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Synthetic plain list') returning id::text`).Scan(&off)
	_ = pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2) returning id::text`, off, sid).Scan(&item)
	if job, note := AutoResearch(ctx, pool, item); job != nil || note != "" {
		t.Fatalf("switch off queued: %+v %q", job, note)
	}
}

// The one-off: dry run writes nothing, apply adds the watched ones (dated by the Watch, priced from the stored
// mark), leaves the ones only on the operator's own list, and a second run finds nothing more to add.
func TestBackfillPicks(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	watched, _ := seedSubject(t, pool, "protocol", "promoted")
	at := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
	_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor, ts) values ($1, 'researched', 'watchlist', '', 'console', $2)`, watched, at)
	priced, _ := seedSubject(t, pool, "token", "watchlist")
	_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor, ts) values ($1, 'researched', 'watchlist', '', 'console', $2)`, priced, at)
	_, _ = pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, 0.25, 'dexscreener', $2)`, priced, at.Add(10*time.Minute))
	userOnly, _ := seedSubject(t, pool, "stock", "watchlist")
	var ulist string
	_ = pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Synthetic own list') returning id::text`).Scan(&ulist)
	_, _ = pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, ulist, userOnly)

	byID := func(rows []BackfillRow) map[string]BackfillRow {
		m := map[string]BackfillRow{}
		for _, r := range rows {
			m[r.SubjectID] = r
		}
		return m
	}
	dry, err := BackfillPicks(ctx, pool, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	m := byID(dry)
	if m[watched].Action != "added" || m[priced].Action != "added" || m[userOnly].Action != "left" {
		t.Fatalf("dry run: %+v", m)
	}
	if mandateItems(t, pool, watched)+mandateItems(t, pool, priced) != 0 {
		t.Fatal("the dry run wrote")
	}
	var out bytes.Buffer
	PrintBackfill(&out, dry, false)
	if !strings.Contains(out.String(), "DRY RUN") {
		t.Fatalf("report: %s", out.String())
	}
	if _, err := BackfillPicks(ctx, pool, nil, true); err != nil {
		t.Fatal(err)
	}
	if mandateItems(t, pool, watched) != 1 || mandateItems(t, pool, priced) != 1 || mandateItems(t, pool, userOnly) != 0 {
		t.Fatal("apply did not add exactly the watched ones")
	}
	var entry *float64
	var added time.Time
	var by string
	_ = pool.QueryRow(ctx, `select i.entry_price::float8, i.added_at, i.added_by from watchlist_items i join watchlists w on w.id = i.watchlist_id
		where w.owner = 'mandate' and i.subject_id = $1`, priced).Scan(&entry, &added, &by)
	if entry == nil || *entry != 0.25 || !added.Equal(at) || by != "user" {
		t.Fatalf("priced row: %v %v %s", entry, added, by)
	}
	again, _ := BackfillPicks(ctx, pool, nil, false)
	if r, ok := byID(again)[priced]; ok {
		t.Fatalf("second run looked at %+v again", r)
	}
}

// The live shape on 11 Oct 2026: the legacy migration wrote candidate to watchlist (actor migration, 10 Oct 00:53)
// for every coin it put on the operator's lists, and the operator pressed Watch on one protocol. Only the Watch counts:
// the migrated coins stay on their own lists, and only the watched protocol goes on Mandate picks.
func TestBackfillPicksIgnoresMigrationEvents(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	migratedAt := time.Date(2026, 10, 10, 0, 53, 0, 0, time.UTC)
	var ulist string
	_ = pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Synthetic legacy list') returning id::text`).Scan(&ulist)
	var migrated []string
	for _, kind := range []string{"stock", "coin", "token"} {
		sid, _ := seedSubject(t, pool, kind, "watchlist")
		_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor, ts) values ($1, 'candidate', 'watchlist', 'legacy migration', 'migration', $2)`, sid, migratedAt)
		_, _ = pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, ulist, sid)
		migrated = append(migrated, sid)
	}
	watched, _ := seedSubject(t, pool, "protocol", "promoted")
	_, _ = pool.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor, ts) values ($1, 'researched', 'watchlist', '', 'console', $2), ($1, 'watchlist', 'promoted', '', 'console', $3)`,
		watched, migratedAt.Add(36*time.Hour+27*time.Minute), migratedAt.Add(37*time.Hour+6*time.Minute))
	rows, err := BackfillPicks(ctx, pool, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]BackfillRow{}
	for _, r := range rows {
		got[r.SubjectID] = r
	}
	for _, sid := range migrated {
		if r := got[sid]; r.Action != "left" || !strings.Contains(r.Why, "Synthetic legacy list") {
			t.Errorf("migrated coin %s: %+v", sid, r)
		}
	}
	if r := got[watched]; r.Action != "added" || r.AddedBy != "user" || r.AddedAt == nil || !strings.Contains(r.Why, "watched with Watch") {
		t.Errorf("watched protocol: %+v", r)
	}
}
