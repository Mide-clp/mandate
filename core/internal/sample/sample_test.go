package sample_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/sample"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/synth"
)

const base = "../../.."

func loadStory(t *testing.T) *story.Story {
	t.Helper()
	s, err := story.Load(filepath.Join(base, story.DefaultPath))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestStoryFile: the story is consistent on its own and with the recorded
// multisig the checks read (members, signatures needed).
func TestStoryFile(t *testing.T) {
	s := loadStory(t)
	b, err := os.ReadFile(filepath.Join(base, s.Fixtures, "chain.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c synth.Chain
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if err := sample.Agrees(s, &c); err != nil {
		t.Fatal(err)
	}
	want := []int{1, 1, 1, 2, 2, 2, 2, 2, 3, 4, 5}
	for i, m := range s.Moments {
		if story.Stages[want[i]-1] != m.Stage {
			t.Errorf("moment %d %q is in stage %q, the design puts it in %q", i+1, m.Title, m.Stage, story.Stages[want[i]-1])
		}
	}
	if s.Moments[1].Title != "Broken 3 checks in a row" || s.Moments[8].Title != "The agent proposes the fix" || s.Moments[10].Title != "Back within limit" {
		t.Error("the moments' titles are not the design's")
	}
	// The words people read never say today or now, and use the product's terms.
	words := []string{s.Team.SampleBanner, s.Fix.Reason, s.Fix.IfNobodySigns}
	for _, c := range s.Fix.Checks {
		words = append(words, c.Sentence)
	}
	for _, m := range s.Moments {
		words = append(append(append(words, m.Title, m.Says), m.Could...), m.Couldnt...)
	}
	for _, text := range words {
		low := " " + strings.ToLower(text) + " "
		for _, w := range []string{"today", " now ", "vault", "breach", "investigation", "memo", "execute"} {
			if strings.Contains(low, w) {
				t.Errorf("%q uses %q", text, strings.TrimSpace(w))
			}
		}
	}
}

type env struct {
	t     *testing.T
	ctx   context.Context
	pool  *pgxpool.Pool
	st    *store.Store
	srv   *api.Server
	h     http.Handler
	story *story.Story
	team  store.Team
	play  func() (store.Team, error)
}

func boot(t *testing.T) *env {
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
	for _, q := range []string{`drop schema if exists mandate cascade`, `delete from console_sessions`} {
		_, _ = pool.Exec(ctx, q)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := loadStory(t)
	dir := filepath.Join(base, s.Fixtures)
	st := store.New(pool)
	cgc := cg.New(func() string { return "" }, dir, st)
	runner := &check.Runner{Store: st, Chain: &chainread.Replay{Dir: dir}, CG: cgc, AgentFor: st.AgentPub, Window: time.Hour, BreachBudgetUSD: 1.5}
	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803").WithCookieName("mandate_session")
	var sampleID int64
	srv := &api.Server{Store: st, Guard: guard, Runner: runner, Chain: &chainread.Replay{Dir: dir}, CheckMinutes: 60,
		Mode:  func(context.Context) api.Mode { return api.Mode{Mode: "replay"} },
		Story: s, SampleTeam: func() int64 { return sampleID }}
	stn := api.UseRuns(ctx, srv, 0)
	api.UseProposals(ctx, srv, func() bool { return false }, 0)
	h := srv.Handler()
	p := &sample.Player{Story: s, Store: st, Runner: runner, Server: srv, Station: stn, Base: base}
	team, err := p.Play(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sampleID = team.ID
	st.Frozen = func(id int64) bool { return id == sampleID }
	return &env{t: t, ctx: ctx, pool: pool, st: st, srv: srv, h: h, story: s, team: team, play: func() (store.Team, error) { return p.Play(ctx) }}
}

func (e *env) get(path string, out any) http.Header {
	e.t.Helper()
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	if rec.Code != 200 {
		e.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		e.t.Fatalf("GET %s: %v", path, err)
	}
	return rec.Header()
}

type moment struct {
	N, StageN       int
	ID, Title, Says string
	Stage           string
	At              *time.Time
	Share           *struct {
		Value   float64
		Display string
	}
}

type storyOut struct {
	Team struct {
		ID   int64
		Name string
	}
	OpensAt int `json:"opens_at"`
	Problem struct {
		ID         int64
		ProposalID int64  `json:"proposal_id"`
		LimitWords string `json:"limit_words"`
		Token      string
	}
	Fix struct {
		Sentence    string
		SellAmount  float64 `json:"sell_amount"`
		MinReceived float64 `json:"min_received"`
	}
	Signatures []struct {
		N           int
		Label, Name string
		Member      string
		At          time.Time
	}
	CarriedOut struct {
		Name string
		At   time.Time
	} `json:"carried_out"`
	ShareAfter struct{ Display string } `json:"share_after"`
	Moments    []moment
	Sample     struct {
		Day      string
		SignChip string `json:"sign_chip"`
	}
}

func near(a, b time.Time) bool { return math.Abs(a.Sub(b).Seconds()) < 2 }

// TestSampleStory boots the sample team from the story and walks every
// route that shows it: the eleven moments are all reached in order with
// the story's times, and the team's name, the share, the limit, the fix's
// amounts and the signatures are the same wherever they appear. A second
// play changes nothing.
func TestSampleStory(t *testing.T) {
	e := boot(t)
	s := e.story

	var so storyOut
	hdr := e.get("/api/story", &so)
	if hdr.Get("Mandate-Sample") != s.Team.RecordedOn {
		t.Errorf("the story route is not marked sample: %q", hdr.Get("Mandate-Sample"))
	}
	if len(so.Moments) != 11 || so.OpensAt != 11 {
		t.Fatalf("%d moments, opens at %d", len(so.Moments), so.OpensAt)
	}
	declared := map[string]time.Time{"over_limit": s.Checks[0], "broken": s.Checks[2], "opened": s.LookingInto.StartsAt,
		"sized": s.Fix.BuiltAt, "checked": s.Fix.CheckedAt, "proposed": s.Fix.ProposedAt, "signed": s.CarriedOut.At, "back": s.CheckAfter}
	var prev time.Time
	for i, m := range so.Moments {
		if m.At == nil {
			t.Fatalf("moment %d %q was never reached", i+1, m.Title)
		}
		if m.At.Before(prev) {
			t.Errorf("moment %d %q at %s is before the one before it (%s)", i+1, m.Title, m.At, prev)
		}
		prev = *m.At
		if !m.At.UTC().Truncate(24 * time.Hour).Equal(s.Day()) {
			t.Errorf("moment %d is on %s, not the story's day", i+1, m.At)
		}
		if want, ok := declared[m.ID]; ok && !near(*m.At, want) {
			t.Errorf("moment %s at %s, the story says %s", m.ID, m.At.UTC(), want.UTC())
		}
		if strings.Contains(m.Says, "{") || strings.Contains(strings.ToLower(m.Says), "today") {
			t.Errorf("moment %d says %q", i+1, m.Says)
		}
	}
	if so.Sample.SignChip != fmt.Sprintf("%d of %d sign", s.SignaturesNeeded, len(s.Members)) {
		t.Errorf("sign chip %q", so.Sample.SignChip)
	}

	// One name everywhere.
	var me struct {
		Team struct {
			Name   string
			Sample bool
		}
	}
	e.get("/api/me", &me)
	var tr struct {
		Name      string
		Members   []struct{ Label, Address string }
		Threshold int
	}
	e.get("/api/treasury", &tr)
	for _, n := range []string{me.Team.Name, tr.Name, so.Team.Name} {
		if n != s.Team.Name {
			t.Errorf("the team is called %q somewhere, %q in the story", n, s.Team.Name)
		}
	}
	if !me.Team.Sample || tr.Threshold != s.SignaturesNeeded {
		t.Errorf("me.sample %v, threshold %d", me.Team.Sample, tr.Threshold)
	}
	for _, m := range s.Members {
		found := false
		for _, x := range tr.Members {
			found = found || (x.Address == m.Address && x.Label == m.Name)
		}
		if !found {
			t.Errorf("member %s is not shown as %s", m.Address, m.Name)
		}
	}

	// The share and the limit: the broken reading and the one after the fix.
	broken := so.Moments[1].Share.Display
	if so.ShareAfter.Display == "" || so.Moments[10].Share.Display != so.ShareAfter.Display {
		t.Errorf("share after: %q and %q", so.ShareAfter.Display, so.Moments[10].Share.Display)
	}
	if !strings.Contains(so.Moments[0].Says, broken) || !strings.Contains(so.Moments[10].Says, so.ShareAfter.Display) {
		t.Errorf("the moments' words and figures differ: %q, %q", so.Moments[0].Says, so.Moments[10].Says)
	}
	var pol struct {
		Lines []struct {
			LineID  string `json:"line_id"`
			State   string
			Reading struct{ Display string }
		}
	}
	e.get("/api/policy", &pol)
	seen := false
	for _, l := range pol.Lines {
		if l.LineID != s.Problem.Rule {
			continue
		}
		seen = true
		if l.Reading.Display != so.ShareAfter.Display || l.State != "holding" {
			t.Errorf("the rule reads %s (%s) on Home, %s in the story", l.Reading.Display, l.State, so.ShareAfter.Display)
		}
	}
	if !seen {
		t.Errorf("the rule %s is not on the policy", s.Problem.Rule)
	}

	// The problem and the fix.
	var probs []struct {
		ID         int64
		Stage      int
		Ending     *string
		ProposalID *int64     `json:"proposal_id"`
		ClosedAt   *time.Time `json:"closed_at"`
	}
	e.get("/api/problems", &probs)
	if len(probs) != 1 || probs[0].ID != so.Problem.ID || probs[0].Stage != 5 || probs[0].Ending == nil || *probs[0].Ending != "fixed" ||
		probs[0].ClosedAt == nil || !near(*probs[0].ClosedAt, s.CheckAfter) {
		t.Errorf("problems: %+v", probs)
	}
	var prop struct {
		Title, Status, Reason string
		Fix                   struct {
			Sentence    string
			SellAmount  float64 `json:"sell_amount"`
			MinReceived float64 `json:"min_received"`
			Kind        string
		}
		Events []struct {
			Kind string
			At   time.Time
		}
	}
	e.get(fmt.Sprintf("/api/proposals/%d", so.Problem.ProposalID), &prop)
	if prop.Status != "executed" || prop.Fix.Kind != "swap" || prop.Fix.Sentence != so.Fix.Sentence {
		t.Errorf("fix: %s %s %q vs %q", prop.Status, prop.Fix.Kind, prop.Fix.Sentence, so.Fix.Sentence)
	}
	if math.Abs(prop.Fix.SellAmount-s.Fix.SellAmount) >= 1 || prop.Fix.MinReceived != s.Fix.MinReceived || so.Fix.MinReceived != s.Fix.MinReceived {
		t.Errorf("amounts: %v %v, story %v %v", prop.Fix.SellAmount, prop.Fix.MinReceived, s.Fix.SellAmount, s.Fix.MinReceived)
	}
	want := fmt.Sprintf("Sell %s %s for at least %s %s", reading.Display(math.Floor(s.Fix.SellAmount), "tokens"), s.Fix.SellSymbol,
		reading.Display(s.Fix.MinReceived, "tokens"), s.Fix.BuySymbol)
	if !strings.HasPrefix(prop.Title, want) {
		t.Errorf("title %q, want %q", prop.Title, want)
	}
	if !strings.Contains(prop.Reason, broken) || !strings.Contains(prop.Reason, so.Problem.LimitWords) {
		t.Errorf("the fix's reason %q does not say %s against %s", prop.Reason, broken, so.Problem.LimitWords)
	}

	// Who signed and when.
	if len(so.Signatures) != s.SignaturesNeeded {
		t.Fatalf("%d signatures", len(so.Signatures))
	}
	for i, g := range so.Signatures {
		m, _ := s.MemberByAddress(s.Signatures[i].Member)
		if g.N != i+1 || g.Name != m.Name || g.Label != fmt.Sprintf("Signature %d of %d", i+1, s.SignaturesNeeded) || !near(g.At, s.Signatures[i].At) {
			t.Errorf("signature %d: %+v", i+1, g)
		}
	}
	by, _ := s.MemberByAddress(s.CarriedOut.By)
	if so.CarriedOut.Name != by.Name || !near(so.CarriedOut.At, s.CarriedOut.At) {
		t.Errorf("carried out: %+v", so.CarriedOut)
	}

	// The timeline, newest first, every entry on the story's day.
	var acts []struct {
		At       time.Time
		Sentence string
	}
	e.get("/api/activity", &acts)
	if len(acts) == 0 {
		t.Fatal("no timeline")
	}
	for i, a := range acts {
		if i > 0 && a.At.After(acts[i-1].At) {
			t.Errorf("timeline entry %q (%s) is newer than the one above it", a.Sentence, a.At)
		}
		if !a.At.UTC().Truncate(24*time.Hour).Equal(s.Day()) || a.At.After(s.End().Add(time.Second)) {
			t.Errorf("timeline entry %q at %s is outside the story", a.Sentence, a.At)
		}
	}

	// The note passed its number check.
	var nc string
	if err := e.pool.QueryRow(e.ctx, `select number_check->>'ok' from mandate.run where team_id = $1`, e.team.ID).Scan(&nc); err != nil || nc != "true" {
		t.Errorf("number check: %q %v", nc, err)
	}

	// A second start plays nothing.
	count := func() string {
		var c string
		_ = e.pool.QueryRow(e.ctx, `select (select count(*) from mandate.team)::text || '/' || (select count(*) from mandate."check") || '/' ||
			(select count(*) from mandate.event) || '/' || (select count(*) from mandate.proposal_event)`).Scan(&c)
		return c
	}
	before := count()
	again, err := e.play()
	if err != nil || again.ID != e.team.ID || count() != before {
		t.Errorf("second play: team %d, %v; rows %s then %s", again.ID, err, before, count())
	}
	// Frozen: the loops leave the sample team out.
	active, err := e.st.ActiveTeams(e.ctx)
	if err != nil || len(active) != 0 {
		t.Errorf("the loops would still check %d teams: %v", len(active), err)
	}
}
