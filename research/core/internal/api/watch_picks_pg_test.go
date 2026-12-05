package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/prices"
)

// Watch puts the coin on Mandate picks (the bug: Watch only changed the
// lifecycle status). Against a throwaway Postgres; prices come from a
// fixture quoter.

const watchToken = "test-token-placeholder"

func watchServer(t *testing.T, pool *pgxpool.Pool, price float64) (*Server, *httptest.Server) {
	t.Helper()
	q := func(_ context.Context, ts []prices.Target, _ time.Time) ([]prices.Mark, []string) {
		var out []prices.Mark
		for _, tg := range ts {
			out = append(out, prices.Mark{SubjectID: tg.SubjectID, Price: price, Source: "fixture"})
		}
		return out, nil
	}
	s := New(pool, watchToken, t.TempDir()).WithQuoter(q)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return s, srv
}

func seedResearched(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	var id string
	if err := pool.QueryRow(context.Background(), `insert into subjects (kind, chain, identifier, name, status)
		values ('token', 'solana', $1, $2, 'researched') returning id::text`, "MINTW"+tag, "Watch"+tag).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func putStatus(t *testing.T, srv *httptest.Server, id, status string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/subjects/"+id+"/status", bytes.NewBufferString(`{"status":"`+status+`"}`))
	req.Header.Set("Authorization", "Bearer "+watchToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status %d: %v", resp.StatusCode, out)
	}
	return out
}

func postUndo(t *testing.T, srv *httptest.Server, token string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/undo/"+token, nil)
	req.Header.Set("Authorization", "Bearer "+watchToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

type pickRow struct {
	n       int
	entry   *float64
	addedBy string
}

func pickOf(t *testing.T, pool *pgxpool.Pool, sid string) pickRow {
	t.Helper()
	var r pickRow
	_ = pool.QueryRow(context.Background(), `select count(*), max(i.entry_price)::float8, coalesce(max(i.added_by), '')
		from watchlist_items i join watchlists w on w.id = i.watchlist_id where w.owner = 'mandate' and i.subject_id = $1`, sid).
		Scan(&r.n, &r.entry, &r.addedBy)
	return r
}

func statusOf(t *testing.T, pool *pgxpool.Pool, sid string) string {
	var s string
	_ = pool.QueryRow(context.Background(), `select status from subjects where id = $1`, sid).Scan(&s)
	return s
}

// The live bug, replayed: Watch on a researched coin lands it on Mandate picks with the price at the press,
// in the same settle as the status change; a second Watch adds no duplicate.
func TestWatchAddsToMandatePicks(t *testing.T) {
	pool := testPool(t)
	s, srv := watchServer(t, pool, 0.0123)
	sid := seedResearched(t, pool)
	out := putStatus(t, srv, sid, "watchlist")
	list, _ := out["list"].(map[string]any)
	if list == nil || list["name"] != portfolio.MandateListName || list["already_on"] != false || list["entry_price"] != 0.0123 {
		t.Fatalf("answer = %v", out)
	}
	if pickOf(t, pool, sid).n != 0 {
		t.Fatal("added before the undo window closed")
	}
	s.SettleUndo(context.Background(), true)
	got := pickOf(t, pool, sid)
	if got.n != 1 || got.entry == nil || *got.entry != 0.0123 || got.addedBy != "user" || statusOf(t, pool, sid) != "watchlist" {
		t.Fatalf("after settle: %+v status %s", got, statusOf(t, pool, sid))
	}
	var item *string
	_ = pool.QueryRow(context.Background(), `select pick_item_id::text from undo_tickets where token = $1`, out["undo_token"]).Scan(&item)
	if item == nil {
		t.Fatal("the ticket does not name the row it made")
	}
	// Watch again (after a promote and back): still one row, still the first entry price.
	if _, err := pool.Exec(context.Background(), `update subjects set status = 'researched' where id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	out = putStatus(t, srv, sid, "watchlist")
	if l, _ := out["list"].(map[string]any); l["already_on"] != true {
		t.Fatalf("second answer = %v", out)
	}
	s.SettleUndo(context.Background(), true)
	if got := pickOf(t, pool, sid); got.n != 1 || *got.entry != 0.0123 {
		t.Fatalf("second watch: %+v", got)
	}
}

// Undo inside the window: neither the status nor the list changes.
func TestUndoWatchLeavesNoPick(t *testing.T) {
	pool := testPool(t)
	s, srv := watchServer(t, pool, 2)
	sid := seedResearched(t, pool)
	out := putStatus(t, srv, sid, "watchlist")
	if code := postUndo(t, srv, out["undo_token"].(string)); code != http.StatusOK {
		t.Fatalf("undo %d", code)
	}
	s.SettleUndo(context.Background(), true)
	if got := pickOf(t, pool, sid); got.n != 0 || statusOf(t, pool, sid) != "researched" {
		t.Fatalf("after undo: %+v %s", got, statusOf(t, pool, sid))
	}
}

// Reject a watched coin: it stays on Mandate picks, marked rejected, with its entry price; Undo of the reject
// inside its window leaves no mark.
func TestRejectKeepsThePickMarked(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s, srv := watchServer(t, pool, 3)
	sid := seedResearched(t, pool)
	putStatus(t, srv, sid, "watchlist")
	s.SettleUndo(ctx, true)
	var listID string
	_ = pool.QueryRow(ctx, `select id::text from watchlists where owner = 'mandate'`).Scan(&listID)
	mark := func() *portfolio.WatchItem {
		items, err := portfolio.Items(ctx, pool, listID)
		if err != nil {
			t.Fatal(err)
		}
		for i := range items {
			if items[i].SubjectID == sid {
				return &items[i]
			}
		}
		return nil
	}

	out := putStatus(t, srv, sid, "vetoed")
	if code := postUndo(t, srv, out["undo_token"].(string)); code != http.StatusOK {
		t.Fatalf("undo reject %d", code)
	}
	s.SettleUndo(ctx, true)
	if it := mark(); it == nil || it.RejectedAt != nil {
		t.Fatalf("undone reject left a mark: %+v", it)
	}

	putStatus(t, srv, sid, "vetoed")
	s.SettleUndo(ctx, true)
	it := mark()
	if it == nil || it.RejectedAt == nil || it.RejectedBy != "you" || it.EntryPrice == nil || *it.EntryPrice != 3 {
		t.Fatalf("rejected: %+v", it)
	}
	if statusOf(t, pool, sid) != "dropped" {
		t.Fatal("not dropped")
	}
}

func TestDeepDiveKindIsAKnownJobKind(t *testing.T) {
	if !knownJobKind(portfolio.DeepDiveKind) {
		t.Fatalf("%q is not in JobKinds", portfolio.DeepDiveKind)
	}
}
