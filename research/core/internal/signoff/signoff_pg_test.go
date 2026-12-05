package signoff

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if _, err := db.Migrate(ctx, p); err != nil {
		t.Fatal(err)
	}
	// only this test's finds wait
	if _, err := p.Exec(ctx, `update candidates set status = 'dropped' where status in ('awaiting_signoff', 'signoff_rejected', 'picked')`); err != nil {
		t.Fatal(err)
	}
	_, _ = p.Exec(ctx, `delete from settings where key in ('deep_dive_signoff', 'pause_research', 'pause_all')`)
	return p
}

func find(t *testing.T, p *pgxpool.Pool, status string, scout string) string {
	t.Helper()
	tag := time.Now().UTC().Format("150405.000000000")
	var sid, cid string
	ctx := context.Background()
	if err := p.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, 'Signoff Coin', 'scouted')
		returning id::text`, "SO"+tag).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `insert into candidates (chain, identifier, name, symbol, feed, kind, status, priority, scout, subject_id, signoff_at, picked_at)
		values ('solana', $1, 'Signoff Coin', 'sgn', 'test', 'token', $2, 3, $3::jsonb, $4,
		        case when $2 = 'awaiting_signoff' then now() - interval '2 hours' end,
		        case when $2 = 'picked' then now() - interval '3 days' end)
		returning id::text`, "SO"+tag, status, scout, sid).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	return cid
}

const verdict = `{"one_line": "A lending protocol with real fees", "why": ["fees grow", "audited"], "red_flags": ["young team"],
	"research_questions": ["Who are the developers?"], "confidence": 0.8, "cost_usd": 0.0021}`

func jobsFor(t *testing.T, p *pgxpool.Pool, cid string) (n int, priority int, by string) {
	t.Helper()
	_ = p.QueryRow(context.Background(), `select count(*), coalesce(max(priority), 0), coalesce(max(queued_by), '') from jobs
		where kind = 'research' and subject->>'candidate_id' = $1`, cid).Scan(&n, &priority, &by)
	return
}

// The whole flow: a waiting find is listed with the Scout's reasons and its
// wait; approving queues one deep dive in the operator's lane, once; a
// rejection stays listed with who and when; reopening sends it back; a
// rejected find can still be approved.
func TestSignoffFlow(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	a := find(t, p, Waiting, verdict)
	b := find(t, p, Waiting, verdict)

	if !On(ctx, p) {
		t.Fatal("sign-off is on by default")
	}
	board, err := Read(ctx, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Waiting) != 2 {
		t.Fatalf("waiting %d", len(board.Waiting))
	}
	w := board.Waiting[0]
	if w.Label != "$SGN" || w.Score != 95 || w.Band != "strong" || w.Rating != "very high" || len(w.Why) != 2 || w.OneLine == "" ||
		w.Questions[0] != "Who are the developers?" || w.WaitedS < 7000 || w.State != "waiting" {
		t.Fatalf("row %+v", w)
	}
	if n, _ := Count(ctx, p); n != 2 {
		t.Fatalf("count %d", n)
	}

	out, err := Decide(ctx, p, Approve, []string{a, a}, "you")
	if err != nil || len(out) != 1 || !out[0].OK || out[0].JobID == "" {
		t.Fatalf("approve %+v %v", out, err)
	}
	if n, pr, by := jobsFor(t, p, a); n != 1 || pr != 3 || by != "you" {
		t.Fatalf("research jobs %d priority %d by %q", n, pr, by)
	}
	var status, decision, who string
	if err := p.QueryRow(ctx, `select status, signoff_decision, signoff_by from candidates where id::text = $1`, a).Scan(&status, &decision, &who); err != nil ||
		status != "picked" || decision != "approved" || who != "you" {
		t.Fatalf("after approve %s %s %s %v", status, decision, who, err)
	}
	// approving again does nothing
	out, _ = Decide(ctx, p, Approve, []string{a}, "you")
	if out[0].OK || out[0].Reason == "" {
		t.Fatalf("second approve %+v", out)
	}
	if n, _, _ := jobsFor(t, p, a); n != 1 {
		t.Fatal("a second deep dive was queued")
	}

	if out, err := Decide(ctx, p, Reject, []string{b}, "you"); err != nil || !out[0].OK {
		t.Fatalf("reject %+v %v", out, err)
	}
	board, _ = Read(ctx, p, time.Now())
	if len(board.Waiting) != 0 || len(board.Rejected) != 1 || board.Rejected[0].DecidedBy != "you" || board.Rejected[0].DecidedAt == nil {
		t.Fatalf("after reject: waiting %d rejected %+v", len(board.Waiting), board.Rejected)
	}
	var mine *Row
	for i := range board.Approved {
		if board.Approved[i].ID == a {
			mine = &board.Approved[i]
		}
	}
	if mine == nil || mine.JobID == "" || mine.State != "approved" {
		t.Fatalf("approved %+v", board.Approved)
	}
	if n, _, _ := jobsFor(t, p, b); n != 0 {
		t.Fatal("a rejected find was researched")
	}
	if out, _ := Decide(ctx, p, Reopen, []string{b}, "you"); !out[0].OK {
		t.Fatalf("reopen %+v", out)
	}
	board, _ = Read(ctx, p, time.Now())
	if len(board.Waiting) != 1 || len(board.Rejected) != 0 {
		t.Fatalf("after reopen: waiting %d rejected %d", len(board.Waiting), len(board.Rejected))
	}
	// turned down again, then approved straight from the rejected list
	_, _ = Decide(ctx, p, Reject, []string{b}, "you")
	if out, _ := Decide(ctx, p, Approve, []string{b}, "you"); !out[0].OK {
		t.Fatalf("approve a rejected find %+v", out)
	}
	if _, err := Decide(ctx, p, Decision("maybe"), []string{b}, "you"); err == nil {
		t.Fatal("an unknown decision must be refused")
	}

	// the tape: approve, reject, reopen, reject, approve
	var verbs []string
	rows, _ := p.Query(ctx, `select verb from events where entity = 'candidate' and entity_id in ($1, $2) and topic = 'candidate.signoff' order by seq`, a, b)
	for rows.Next() {
		var v string
		_ = rows.Scan(&v)
		verbs = append(verbs, v)
	}
	rows.Close()
	if len(verbs) != 5 || verbs[0] != "approved" || verbs[1] != "rejected" || verbs[2] != "gated" || verbs[4] != "approved" {
		t.Fatalf("events %v", verbs)
	}
}

// A find picked before sign-off existed, with no deep dive, is listed as
// waiting (nothing moved it) and can be approved or turned down.
func TestStuckPickedWaits(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	c := find(t, p, "picked", verdict)
	board, err := Read(ctx, p, time.Now())
	if err != nil || len(board.Waiting) != 1 || !board.Waiting[0].Stuck {
		t.Fatalf("stuck %+v %v", board.Waiting, err)
	}
	if out, _ := Decide(ctx, p, Reject, []string{c}, "you"); !out[0].OK {
		t.Fatalf("reject stuck %+v", out)
	}
}

// Each new wait is narrated once, by the Scout, with the gated verb.
func TestAnnounceOnce(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	c := find(t, p, Waiting, verdict)
	if _, err := Announce(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := Announce(ctx, p); err != nil {
		t.Fatal(err)
	}
	var n int
	var actor, verb string
	if err := p.QueryRow(ctx, `select count(*), max(actor), max(verb) from events where entity = 'candidate' and entity_id = $1`, c).Scan(&n, &actor, &verb); err != nil ||
		n != 1 || actor != "Scout" || verb != "gated" {
		t.Fatalf("announced %d by %q verb %q %v", n, actor, verb, err)
	}
}

// The quote is what a deep dive usually costs: the median of the last 14
// days' finished deep dives once there are enough of them, with the most one
// may cost beside it, in two decimals.
func TestQuoteUsesRecentActuals(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `update run_bundles set finished_at = now() - interval '30 days' where status = 'done'`); err != nil {
		t.Fatal(err)
	}
	if q := Quote(ctx, p); q.Typical {
		t.Fatalf("typical with no recent deep dives: %+v", q)
	}
	for _, c := range []float64{0.10, 0.12, 0.132, 0.15, 0.25} {
		if _, err := p.Exec(ctx, `insert into run_bundles (status, cost_usd, finished_at) values ('done', $1, now() - interval '1 day')`, c); err != nil {
			t.Fatal(err)
		}
	}
	q := Quote(ctx, p)
	if !q.Typical || q.Samples != 5 || q.USD == nil || *q.USD < 0.131 || *q.USD > 0.133 {
		t.Fatalf("quote %+v", q)
	}
	if q.Text != "usually about $0.13, at most $0.25" && !strings.HasPrefix(q.Text, "usually about $0.13, at most $") {
		t.Fatalf("text %q", q.Text)
	}
	if !strings.HasPrefix(q.Each, "usually about $0.13 each") {
		t.Fatalf("each %q", q.Each)
	}
	_, _ = p.Exec(ctx, `update run_bundles set finished_at = now() - interval '30 days' where status = 'done'`)
}
