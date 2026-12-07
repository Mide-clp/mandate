package notes

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

const billingErr = `The analyst gave no usable note: google 403: [{"error": {"code": 403, "message": "Your billing account has an outstanding balance."}}]`

// addFailed adds a failed note claimed at `at` (synthetic mints only).
func addFailed(t *testing.T, s *Service, mint, errText string, at time.Time) int64 {
	t.Helper()
	var id int64
	if err := s.DB.Pool.QueryRow(context.Background(), `insert into mandate.analyst_note (mint, symbol, status, error, created_at, claimed_at)
		values ($1, 'X', 'failed', $2, $3, $3) returning id`, mint, errText, at).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// A refused note is tried again once, after the provider answers: a check
// opens one retry, a written note the rest; never twice, never yesterday's,
// never a retry's own failure, and never while the caps say no.
func TestRetryRefusedNotes(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	p := s.DB.Pool
	a := addFailed(t, s, mintA, billingErr, now.Add(-3*time.Hour))
	b := addFailed(t, s, mintB, billingErr, now.Add(-3*time.Hour))
	addFailed(t, s, "Tok3333333333333333333333333333333333333333", "No reply after three tries.", now.Add(-3*time.Hour))
	addFailed(t, s, "Tok4444444444444444444444444444444444444444", billingErr, now.Add(-13*time.Hour)) // yesterday

	if pending, err := s.DB.RetryPending(ctx, now); err != nil || !pending {
		t.Fatalf("pending: %v %v", pending, err)
	}
	checks, answers := 0, false
	check := func(context.Context) (bool, error) { checks++; return answers, nil }

	// still refusing: nothing is started
	res, err := s.RetryRefused(ctx, check, nil)
	if err != nil || res.Due != 2 || res.Back || res.Started != 0 || checks != 1 {
		t.Fatalf("refusing: %+v %v checks %d", res, err, checks)
	}
	// asked again within 15 minutes: no second check
	now = now.Add(10 * time.Minute)
	if res, _ = s.RetryRefused(ctx, check, nil); checks != 1 || res.Back {
		t.Fatalf("checked too often: %d %+v", checks, res)
	}
	// not enough CoinGecko calls left: no check, nothing started
	now = now.Add(10 * time.Minute)
	answers = true
	if res, _ = s.RetryRefused(ctx, check, func(context.Context) int { return CallsPerToken }); checks != 1 || res.Started != 0 {
		t.Fatalf("calls left: %d %+v", checks, res)
	}
	// it answers the check: one retry only
	res, err = s.RetryRefused(ctx, check, func(context.Context) int { return 100 })
	if err != nil || !res.Back || res.Started != 1 || checks != 2 {
		t.Fatalf("one retry: %+v %v %d", res, err, checks)
	}
	var retried *time.Time
	var retryID *int64
	_ = p.QueryRow(ctx, `select retried_at, retry_note_id from mandate.analyst_note where id = $1`, a).Scan(&retried, &retryID)
	if retried == nil || retryID == nil {
		t.Fatalf("retry not recorded: %v %v", retried, retryID)
	}
	// the retry is written: the rest follow, with no check
	now = now.Add(time.Minute)
	if _, err := p.Exec(ctx, `update mandate.analyst_note set status = 'ready', written_at = $2 where id = $1`, *retryID, now); err != nil {
		t.Fatal(err)
	}
	res, err = s.RetryRefused(ctx, check, nil)
	if err != nil || !res.Back || res.Started != 1 || checks != 2 || !strings.Contains(res.How, "written") {
		t.Fatalf("the rest: %+v %v %d", res, err, checks)
	}
	var bRetry int64
	_ = p.QueryRow(ctx, `select coalesce(retry_note_id, 0) from mandate.analyst_note where id = $1`, b).Scan(&bRetry)
	// that retry is turned away too: it is not retried, and nothing waits
	if _, err := p.Exec(ctx, `update mandate.analyst_note set status = 'failed', error = $2, claimed_at = $3 where id = $1`, bRetry, billingErr, now); err != nil {
		t.Fatal(err)
	}
	if pending, _ := s.DB.RetryPending(ctx, now); pending {
		t.Fatal("a retry is never retried, and each note is retried once")
	}
	if res, _ = s.RetryRefused(ctx, check, nil); res.Due != 0 || res.Started != 0 {
		t.Fatalf("nothing more: %+v", res)
	}
}

// The two-refusals guard and the daily AI limit stop retries before any check.
func TestRetryRespectsCaps(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	addFailed(t, s, mintA, billingErr, now.Add(-2*time.Minute))
	addFailed(t, s, mintB, billingErr, now.Add(-time.Minute))
	checks := 0
	check := func(context.Context) (bool, error) { checks++; return true, nil }
	res, err := s.RetryRefused(ctx, check, nil)
	if err != nil || res.Started != 0 || checks != 0 || !strings.Contains(res.Why, "refused") {
		t.Fatalf("guard: %+v %v %d", res, err, checks)
	}
	now = now.Add(RefusalWindow + time.Minute)
	if err := s.DB.AddCost(ctx, nil, "check", "m", 1, 1, 5); err != nil {
		t.Fatal(err)
	}
	res, _ = s.RetryRefused(ctx, check, nil)
	if res.Started != 0 || checks != 0 || !strings.Contains(res.Why, "limit") {
		t.Fatalf("daily AI limit: %+v %d", res, checks)
	}
}

// One log line per batch whose notes failed, with counts only.
func TestBatchFailureLogLine(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := s.DB.Pool.Exec(ctx, `insert into mandate.watchset_batch (day, started_at, finished_at, ranks) values (1, $1, $2, 'ranks 1 to 20')`,
		now.Add(-30*time.Minute), now); err != nil {
		t.Fatal(err)
	}
	addFailed(t, s, mintA, billingErr, now.Add(-20*time.Minute))
	addFailed(t, s, mintB, "No reply after three tries.", now.Add(-10*time.Minute))
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	for i := 0; i < 2; i++ {
		if err := s.SayBatchFailures(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := buf.String()
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, "batch of day 1: 2 of its 2 notes could not be written (1 turned away by the AI provider)") {
		t.Fatalf("log: %q", got)
	}
	if strings.Contains(got, mintA) || strings.Contains(got, "billing") {
		t.Fatalf("no address or error text: %q", got)
	}
}

// A note nobody wrote in 20 minutes is ended, its coin is free again, and it
// gets the one retry; a younger one is left alone.
func TestStuckNoteIsEndedAndRetried(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	p := s.DB.Pool
	add := func(mint string, at time.Time) (id int64) {
		if err := p.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, created_at) values ($1, 'X', $2) returning id`, mint, at).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := add(mintA, now.Add(-21*time.Minute))
	young := add(mintB, now.Add(-19*time.Minute))
	status := func(id int64) (st string) {
		if err := p.QueryRow(ctx, `select status from mandate.analyst_note where id = $1`, id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	res, err := s.RetryRefused(ctx, func(context.Context) (bool, error) { return true, nil }, nil)
	if err != nil || res.Due != 1 || res.Started != 1 {
		t.Fatalf("retry: %+v %v", res, err)
	}
	if status(old) != "failed" || status(young) != "writing" {
		t.Fatalf("old %s, young %s", status(old), status(young))
	}
	var again int
	if err := p.QueryRow(ctx, `select count(*) from mandate.analyst_note where mint = $1 and status = 'writing' and id <> $2`, mintA, old).Scan(&again); err != nil || again != 1 {
		t.Fatalf("the ended note's retry: %d %v", again, err)
	}
	// the retry was asked for now (the database's own clock stamped it)
	if _, err := p.Exec(ctx, `update mandate.analyst_note set created_at = $2 where mint = $1 and status = 'writing'`, mintA, now); err != nil {
		t.Fatal(err)
	}
	// an hour on, the younger one is ended and retried; the first note's
	// retry, stuck too, is ended and not tried a third time
	now = now.Add(time.Hour)
	if res, err = s.RetryRefused(ctx, func(context.Context) (bool, error) { return true, nil }, nil); err != nil || res.Due != 1 || res.Started != 1 {
		t.Fatalf("second pass: %+v %v", res, err)
	}
	var all, writing int
	if err := p.QueryRow(ctx, `select count(*), count(*) filter (where status = 'writing') from mandate.analyst_note where mint = $1`, mintA).Scan(&all, &writing); err != nil || all != 2 || writing != 0 {
		t.Fatalf("the first coin's notes: %d, %d waiting, %v", all, writing, err)
	}
}

// A note the provider was too busy for is tried once more, but only after
// BusyWait, and it does not count as a refusal.
func TestBusyNoteIsRetriedLater(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	busy := `The doubter gave no usable case against: google 503: [{"error": {"code": 503, "message": "This model is currently experiencing high demand."}}]`
	addFailed(t, s, mintA, busy, now.Add(-10*time.Minute))
	if ref, err := s.DB.RefusedToday(ctx, now); err != nil || len(ref.Due) != 0 || !ref.Latest.IsZero() {
		t.Fatalf("too soon: %+v %v", ref, err)
	}
	if _, refused, err := s.DB.ProviderRefused(ctx, now.Add(-time.Hour)); err != nil || refused {
		t.Fatalf("a busy provider read as a refusal: %v %v", refused, err)
	}
	now = now.Add(25 * time.Minute)
	ref, err := s.DB.RefusedToday(ctx, now)
	if err != nil || len(ref.Due) != 1 || ref.Due[0].Token.Mint != mintA {
		t.Fatalf("after the wait: %+v %v", ref, err)
	}
}
