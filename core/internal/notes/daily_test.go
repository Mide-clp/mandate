package notes

import (
	"context"
	"testing"
	"time"
)

// countingReader counts full reads.
type countingReader struct{ n int }

func (c *countingReader) Read(ctx context.Context, t Token) ([]Reading, error) {
	c.n++
	return fakeReader{}.Read(ctx, t)
}

func TestDailyCheck(t *testing.T) {
	s := newService(t)
	rd := &countingReader{}
	s.Reader = rd
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	day := now.Truncate(24 * time.Hour)
	p := s.DB.Pool
	mustExec := func(q string, a ...any) {
		t.Helper()
		if _, err := p.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	// Two ready notes written yesterday: A uses only collected measures,
	// B also a history measure the collection does not keep.
	var a, b int64
	for _, x := range []struct {
		mint string
		id   *int64
	}{{mintA, &a}, {"Tok2222222222222222222222222222222222222222", &b}} {
		if err := p.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, written_at, sha256)
			values ($1, 'X', 'ready', $2, md5($1)) returning id`, x.mint, now.Add(-20*time.Hour)).Scan(x.id); err != nil {
			t.Fatal(err)
		}
	}
	addCond := func(note int64, n int, measure, op string, lim float64, unit string) {
		var id int64
		if err := p.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
			values ($1,$2,$3,$4,$5,$6,'s') returning id`, note, n, measure, op, lim, unit).Scan(&id); err != nil {
			t.Fatal(err)
		}
		mustExec(`insert into mandate.analyst_reading (condition_id, state, read_at) values ($1, 'holds', $2)`, id, now.Add(-20*time.Hour))
	}
	addCond(a, 1, "top10_share", "lt", 0.5, "share")
	addCond(a, 2, "pool_money", "gt", 30e6, "usd") // broken on the collected 24.6 million
	addCond(b, 1, "top10_share", "lt", 0.5, "share")
	addCond(b, 2, "holders_change_7d", "gt", 0, "percent")

	mustExec(`insert into mandate.response (hash, source, url, status, fetched_at, bytes, path) values ('h1','coingecko','u',200,$1,1,'p')`, now)
	for _, m := range []string{mintA, "Tok2222222222222222222222222222222222222222"} {
		mustExec(`insert into mandate.collect_reading (day, network, address, measure, value, unit, response_hash, json_path, fetched_at)
			values ($1,'solana',$2,'top10_share',0.3,'share','h1','$.a',$3), ($1,'solana',$2,'pool_money',24600000,'usd','h1','$.b',$3)`, day, m, now)
	}

	// No calls left: A is read from the collection, B's history measure is not read.
	res, err := s.DailyCheck(ctx, func(context.Context) int { return 2 })
	if err != nil {
		t.Fatal(err)
	}
	if rd.n != 0 || res.Conditions != 4 || res.FromCollection != 3 || res.NotRead != 1 || res.States[Broken] != 1 {
		t.Fatalf("%+v reads %d", res, rd.n)
	}
	var why string
	_ = p.QueryRow(ctx, `select r.why from mandate.analyst_reading r join mandate.analyst_condition c on c.id = r.condition_id
		where c.note_id = $1 and c.n = 2 order by r.read_at desc limit 1`, b).Scan(&why)
	if why != NotReadToday {
		t.Fatalf("why %q", why)
	}
	// Once a day: a second pass reads nothing.
	res, err = s.DailyCheck(ctx, nil)
	if err != nil || res.Conditions != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	// The next day, with calls: B's token is read once, A's not at all.
	now = now.Add(24 * time.Hour)
	day = now.Truncate(24 * time.Hour)
	for _, m := range []string{mintA, "Tok2222222222222222222222222222222222222222"} {
		mustExec(`insert into mandate.collect_reading (day, network, address, measure, value, unit, response_hash, json_path, fetched_at)
			values ($1,'solana',$2,'top10_share',0.3,'share','h1','$.a',$3), ($1,'solana',$2,'pool_money',24600000,'usd','h1','$.b',$3)`, day, m, now)
	}
	res, err = s.DailyCheck(ctx, nil)
	if err != nil || rd.n != 1 || res.Called != 1 || res.NotRead != 0 || res.Conditions != 4 {
		t.Fatalf("%+v %v reads %d", res, err, rd.n)
	}
	var state string
	_ = p.QueryRow(ctx, `select r.state from mandate.analyst_reading r join mandate.analyst_condition c on c.id = r.condition_id
		where c.note_id = $1 and c.n = 2 order by r.read_at desc limit 1`, b).Scan(&state)
	if state != Holds { // holders up 6.2% over 7 days, above 0
		t.Fatalf("state %q", state)
	}
}

// The daily check covers a note while its call runs, whoever has the coin,
// and a note on a coin someone still has, whatever its age. A note whose
// call has ended on a coin nobody has is left out.
func TestDueTodayRule(t *testing.T) {
	s := newService(t) // mintA and mintB are on someone's list
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	day := now.Truncate(24 * time.Hour)
	p := s.DB.Pool
	note := func(mint string, age time.Duration) int64 {
		t.Helper()
		var id, cid int64
		if err := p.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, written_at) values ($1, 'X', 'ready', $2) returning id`,
			mint, now.Add(-age)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := p.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
			values ($1, 1, 'top10_share', 'lt', 0.5, 'share', 's') returning id`, id).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at) values ($1, 'holds', $2)`, cid, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const d = 24 * time.Hour
	keptOld := note(mintA, 8*d)                                        // call ended, coin on a list: checked
	openRunning := note(mintC, 2*d)                                    // nobody has the coin, call running: checked
	lastDay := note(mintC+"x", 7*d-time.Hour)                          // the call's last hours: checked
	note("Tok4444444444444444444444444444444444444444", 7*d+time.Hour) // call ended, nobody has it: not checked
	due, err := s.DB.DueToday(ctx, day, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, c := range due {
		got[c.NoteID] = true
	}
	if len(got) != 3 || !got[keptOld] || !got[openRunning] || !got[lastDay] {
		t.Fatalf("in the check: %v", got)
	}
	w := now.Add(-2 * d)
	old := now.Add(-8 * d)
	if !s.DB.InDailyCheck(ctx, mintC, &w, now) || s.DB.InDailyCheck(ctx, mintC, &old, now) || !s.DB.InDailyCheck(ctx, mintA, &old, now) {
		t.Fatal("InDailyCheck does not follow DueToday")
	}
	// a condition read today is not due again
	if _, err := p.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at)
		select c.id, 'holds', $2 from mandate.analyst_condition c where c.note_id = $1`, openRunning, now); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.DB.DueToday(ctx, day, now); len(due) != 2 {
		t.Fatalf("%d due after one was read today", len(due))
	}
}
