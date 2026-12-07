package grader

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/testkit"
)

// A memo's 7-day grade with no price near its day stays due and says it is
// tried again tomorrow; once a price and a reading are stored it is graded
// from them; the 30-day grade is untouched until its day.
//
// The story is set a year back: rows the store stamps with the real clock
// then never sit within two days of a grading day.
func TestGradeWaitsForAPriceThenGrades(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir := testkit.Dir()
	sc, err := testkit.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := testkit.Team(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 12, 2, 8, 5, 0, 0, time.UTC)
	r := &check.Runner{Store: s, Chain: &testkit.Chain{Dir: dir}, CG: testkit.CG(dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := r.Run(ctx, team, "scheduled"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
	}
	opened, err := (&station.Station{Store: s}).Tick(ctx)
	if err != nil || len(opened) != 1 {
		t.Fatalf("tick: %v %v", opened, err)
	}
	runID := opened[0]
	written := time.Date(2025, 12, 2, 11, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ { // a second call changes nothing
		if err := s.CreateGrades(ctx, team.ID, runID, written); err != nil {
			t.Fatal(err)
		}
	}
	gs, err := s.Grades(ctx, team.ID, runID)
	if err != nil || len(gs) != 2 {
		t.Fatalf("grades: %v %v", gs, err)
	}
	if gs[0].HorizonDays != 7 || gs[0].Status != "due" || gs[0].DueOn.Format("2006-01-02") != "2025-12-09" || gs[1].DueOn.Format("2006-01-02") != "2026-01-01" {
		t.Fatalf("rows: %+v", gs)
	}

	// Day 7, no price near it: stays due, retried tomorrow.
	day7 := time.Date(2025, 12, 9, 12, 0, 0, 0, time.UTC)
	g := &Grader{Store: s, Now: func() time.Time { return day7 }}
	if n, err := g.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("tick without a price: graded %d, %v", n, err)
	}
	gs, _ = s.Grades(ctx, team.ID, runID)
	if gs[0].Status != "due" || !strings.Contains(gs[0].Sentence, "tried again tomorrow") || gs[0].TokenChangePct != nil {
		t.Fatalf("7-day after a missing price: %+v", gs[0])
	}
	if gs[1].Status != "due" || gs[1].Sentence != "" {
		t.Fatalf("30-day touched early: %+v", gs[1])
	}

	// Store a price on the memo's day and on day 7, and a reading on day 7.
	plans, _ := s.Plans(ctx, team.ID, runID)
	mint := ""
	for _, p := range plans {
		if p.SellMint != "" {
			mint = p.SellMint
			break
		}
	}
	if mint == "" {
		t.Fatal("no plan names a token")
	}
	var hash string
	var checkID, lineID int64
	if err := pool.QueryRow(ctx, `select response_hash from mandate.fact where team_id = $1 and response_hash is not null limit 1`, team.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	run, _ := s.Run(ctx, team.ID, runID)
	lineID = run.LineID
	_ = pool.QueryRow(ctx, `select max(id) from mandate."check" where team_id = $1`, team.ID).Scan(&checkID)
	price := func(v float64, at time.Time) {
		if _, err := s.AddDraft(ctx, store.Scope{TeamID: team.ID}, cg.Draft{Name: "price_usd_market", Label: "price", Subject: mint, Value: &v,
			Unit: "usd", AsOf: at, ResponseHash: hash, JSONPath: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	price(0.50, time.Date(2025, 12, 2, 23, 0, 0, 0, time.UTC))
	price(0.40, time.Date(2025, 12, 9, 9, 0, 0, 0, time.UTC))
	if _, err := pool.Exec(ctx, `insert into mandate.reading (team_id, check_id, policy_line_id, value, unit, state, compared, counted, sentence, at)
		values ($1, $2, $3, 0.35, 'share', 'holding', true, true, 'Read 35%.', $4)`, team.ID, checkID, lineID, time.Date(2025, 12, 9, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if n, err := g.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("tick with a price: graded %d, %v", n, err)
	}
	gs, _ = s.Grades(ctx, team.ID, runID)
	x := gs[0]
	if x.Status != "graded" || x.TokenChangePct == nil || math.Abs(*x.TokenChangePct+20) > 1e-6 || x.InsideLimit == nil || !*x.InsideLimit ||
		x.ReadingThen == nil || *x.ReadingThen != 0.35 || len(x.FactIDs) != 2 || x.GradedAt == nil {
		t.Fatalf("graded: %+v", x)
	}
	if !strings.Contains(x.Sentence, "back within its limit") || !strings.Contains(x.Sentence, "fell 20") {
		t.Fatalf("sentence: %s", x.Sentence)
	}
	if gs[1].Status != "due" {
		t.Fatalf("30-day: %+v", gs[1])
	}
	t.Log(x.Sentence)
}
