package notes

import (
	"context"
	"testing"
	"time"
)

// A synthetic mint nobody keeps (never a real coin).
const mintC = "Tok3333333333333333333333333333333333333333"

// readyNote stores a written note on mint, as old as written says.
func readyNote(t *testing.T, s *Service, mint, symbol string, written time.Time) int64 {
	t.Helper()
	var id int64
	if err := s.DB.Pool.QueryRow(context.Background(), `insert into mandate.analyst_note (mint, symbol, status, created_at, written_at, call)
		values ($1, $2, 'ready', $3, $3, '{"said":"ahead","benchmark":"SOL","confidence":60,"horizon_days":7}') returning id`,
		mint, symbol, written).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func statusOf(t *testing.T, s *Service, id int64) string {
	t.Helper()
	n, err := s.DB.Note(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return n.Status
}

// A kept coin whose call has ended gets one new note; a call still running,
// a note being written, a note already started today and a day's limit
// reached each start none. The earlier note stays as it was.
func TestRenewEndedCalls(t *testing.T) {
	now := time.Now().UTC() // a note's start is stamped by the database's clock
	s := ownerService(t, &now)
	ctx := context.Background()
	m := &fakeMarket{}
	s.Market = m
	running := readyNote(t, s, mintA, "AAA", now.Add(-3*24*time.Hour))
	ended := readyNote(t, s, mintB, "BBB", now.Add(-8*24*time.Hour))

	// not ended: none, by the pass or by a visit
	if id, err := s.Renew(ctx, mintA); err != nil || id != 0 {
		t.Fatalf("a call still running: %d %v", id, err)
	}
	// ended and kept (on someone's list): one
	n, err := s.RenewKept(ctx)
	if err != nil || n != 1 || noteCount(t, s) != 3 {
		t.Fatalf("started %d, %d notes, %v", n, noteCount(t, s), err)
	}
	w, err := s.DB.Writing(ctx, mintB)
	if err != nil {
		t.Fatal("the ended coin has no note being written:", err)
	}
	if statusOf(t, s, ended) != "ready" || statusOf(t, s, running) != "ready" {
		t.Fatal("the earlier notes are kept as they were")
	}
	if l, err := s.DB.Latest(ctx, mintB); err != nil || l.ID != ended {
		t.Fatalf("the ended note is still the coin's latest while the new one is written: %d %v", l.ID, err)
	}

	// already being written: none
	calls := m.calls
	if n, err := s.RenewKept(ctx); err != nil || n != 0 {
		t.Fatalf("while one is written: %d %v", n, err)
	}
	if id, err := s.Renew(ctx, mintB); err != nil || id != 0 || m.calls != calls {
		t.Fatalf("while one is written, by a visit: %d %v, %d CoinGecko calls", id, err, m.calls-calls)
	}

	// the same UTC day, after that note failed: none; the next day: one
	if err := s.DB.Fail(ctx, w.ID, "failed", "No reply after three tries.", nil, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RenewKept(ctx); err != nil || n != 0 {
		t.Fatalf("a second note the same day: %d %v", n, err)
	}
	if id, err := s.Renew(ctx, mintB); err != nil || id != 0 || m.calls != calls {
		t.Fatalf("a second note the same day, by a visit: %d %v", id, err)
	}
	now = now.Add(24 * time.Hour)
	if n, err := s.RenewKept(ctx); err != nil || n != 1 {
		t.Fatalf("the next day: %d %v", n, err)
	}
	if _, err := s.DB.Pool.Exec(ctx, `update mandate.analyst_note set created_at = $2 where mint = $1 and status = 'writing'`, mintB, now); err != nil {
		t.Fatal(err)
	}

	// a limit reached: none, and nothing is read from CoinGecko
	if _, err := s.DB.Pool.Exec(ctx, `update mandate.analyst_note set written_at = $2 where id = $1`, running, now.Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	calls = m.calls
	s.PerDay = 1 // today's one note is started
	if n, err := s.RenewKept(ctx); err != nil || n != 0 || m.calls != calls {
		t.Fatalf("at the day's count: %d %v, %d CoinGecko calls", n, err, m.calls-calls)
	}
	if id, err := s.Renew(ctx, mintA); err != nil || id != 0 || m.calls != calls {
		t.Fatalf("at the day's count, by a visit: %d %v", id, err)
	}
	s.PerDay, s.DailyUSD = 100, 0
	if n, err := s.RenewKept(ctx); err != nil || n != 0 || m.calls != calls {
		t.Fatalf("with the day's AI limit spent: %d %v", n, err)
	}
	s.DailyUSD = 10
	s.Killed = func(context.Context) bool { return true }
	if n, err := s.RenewKept(ctx); err != nil || n != 0 || m.calls != calls {
		t.Fatalf("with Stop everything on: %d %v", n, err)
	}
	s.Killed = nil
	if n, err := s.RenewKept(ctx); err != nil || n != 1 {
		t.Fatalf("inside the limits again: %d %v", n, err)
	}
	if _, err := s.DB.Writing(ctx, mintA); err != nil {
		t.Fatal("the coin whose week ended has no note being written:", err)
	}
}

// A coin nobody keeps gets no new note from the pass; it gets one when
// someone opens it. A coin in a wallet read in the last 7 days is kept; in
// an older read it is not.
func TestRenewOnlyCoinsInUse(t *testing.T) {
	now := time.Now().UTC()
	s := ownerService(t, &now)
	ctx := context.Background()
	readyNote(t, s, mintC, "CCC", now.Add(-8*24*time.Hour))
	held := []Holding{{Rank: 1, Mint: mintC, Symbol: "CCC", Judged: true}}
	if err := s.DB.SaveHoldings(ctx, WalletHash(ownerOne), ShortAddress(ownerOne), now.Add(-9*24*time.Hour), held, 0); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RenewKept(ctx); err != nil || n != 0 || noteCount(t, s) != 1 {
		t.Fatalf("a coin last read 9 days ago: %d %v", n, err)
	}
	if err := s.DB.SaveHoldings(ctx, WalletHash(ownerTwo), ShortAddress(ownerTwo), now.Add(-24*time.Hour), held, 0); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RenewKept(ctx); err != nil || n != 1 {
		t.Fatalf("a coin read yesterday: %d %v", n, err)
	}

	// a coin with a stored result has ended, whatever its age
	fresh := readyNote(t, s, mintA, "AAA", now.Add(-2*24*time.Hour))
	if _, ended, err := s.DB.CallEnded(ctx, mintA, now); err != nil || ended {
		t.Fatalf("2 days old, no result: ended %v %v", ended, err)
	}
	if _, err := s.DB.Pool.Exec(ctx, `insert into mandate.response (hash, source, endpoint, url, path, status, body, bytes, fetched_at)
		values ('h1', 'coingecko', 'e', 'u', 'p', 200, '{}', 2, $1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Pool.Exec(ctx, `insert into mandate.analyst_grade (note_id, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd, token_usd, token_at,
		token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path) values ($1, $2, 'SOL', 'ahead', 'within', false, 2.6, 1, 1, 1, $2, 'h1', 'x', 1, $2, 'h1', 'x')`,
		fresh, now); err != nil {
		t.Fatal(err)
	}
	if _, ended, err := s.DB.CallEnded(ctx, mintA, now); err != nil || !ended {
		t.Fatalf("with its result: ended %v %v", ended, err)
	}

	// nobody keeps the coin: the pass leaves it, a visit starts its note
	if _, err := s.DB.Pool.Exec(ctx, `delete from mandate.user_list where mint = $1`, mintA); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RenewKept(ctx); err != nil || n != 0 {
		t.Fatalf("a coin nobody keeps: %d %v", n, err)
	}
	if id, err := s.Renew(ctx, mintA); err != nil || id == 0 {
		t.Fatalf("opened by a visitor: %d %v", id, err)
	}
}
