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
