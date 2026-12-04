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
	"regexp"
	"slices"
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

// raw is a route's answer as JSON values.
func (e *env) raw(path string) any {
	e.t.Helper()
	var v any
	e.get(path, &v)
	return v
}

// texts are every string inside v.
func texts(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, x)
	case []any:
		for _, y := range x {
			texts(y, out)
		}
	case map[string]any:
		for _, y := range x {
			texts(y, out)
		}
	}
}

var (
	factLine = regexp.MustCompile(`(?m)^- fact:(\d+) (.+?) = (.+) \(as of [^)]*\)$`)
)

// figuresAgree reads every route a sample screen draws from, the run's
// sessions included, and fails on a figure that disagrees with what the
// story stored: a step excerpt whose fact line differs from the fact, a
// share of token other than the ones allowed, or the old "Largest
// position" label.
func (e *env) figuresAgree(runID int64, token string, shares []string) {
	t := e.t
	t.Helper()
	paths := []string{"/api/story", "/api/problems", "/api/proposals", "/api/runs", fmt.Sprintf("/api/runs/%d", runID),
		"/api/activity", "/api/messages", "/api/policy", "/api/treasury", "/api/checks", "/api/decisions"}
	rows, err := e.pool.Query(e.ctx, `select id from mandate.session where team_id = $1 order by id`, e.team.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		paths = append(paths, fmt.Sprintf("/api/runs/%d/sessions/%d", runID, id))
	}
	rows.Close()
	var ps []struct{ ID int64 }
	e.get("/api/proposals", &ps)
	for _, p := range ps {
		paths = append(paths, fmt.Sprintf("/api/proposals/%d", p.ID))
	}
	share := regexp.MustCompile(regexp.QuoteMeta(token) + `(?:: [\d,.]+ tokens,| at| is| read) (\d+(?:\.\d)?%)`)
	type fact struct{ Label, Display string }
	facts := map[string]fact{}
	excerpts := 0
	for _, p := range paths {
		var all []string
		texts(e.raw(p), &all)
		for _, s := range all {
			if strings.Contains(s, "Largest position") {
				t.Errorf("%s still says Largest position: %.120q", p, s)
			}
			for _, m := range share.FindAllStringSubmatch(s, -1) {
				if !slices.Contains(shares, m[1]) {
					t.Errorf("%s shows %s at %s, the story %v: %.160q", p, token, m[1], shares, s)
				}
			}
			for _, m := range factLine.FindAllStringSubmatch(s, -1) {
				excerpts++
				f, ok := facts[m[1]]
				if !ok {
					e.get("/api/facts/"+m[1], &f)
					facts[m[1]] = f
				}
				label, shown := m[2], m[3]
				if i := strings.Index(label, " ["); i > 0 {
					label = label[:i]
				}
				if label != f.Label || (f.Display != "" && shown != f.Display) {
					t.Errorf("%s: a step says %q = %q, the fact is %q = %q", p, label, shown, f.Label, f.Display)
				}
			}
		}
	}
	if excerpts == 0 {
		t.Error("no step excerpt was read")
	}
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
		RunID      int64  `json:"run_id"`
		LimitWords string `json:"limit_words"`
		Limit      float64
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
		Name     string
		At       time.Time
		Received float64
	} `json:"carried_out"`
	ShareAfter struct {
		Value   float64
		Display string
	} `json:"share_after"`
	Moments []moment
	Sample  struct {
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
			ExpectedOut float64 `json:"expected_out"`
			Kind        string
			PriceCheck  struct {
				OK      bool
				Figures struct {
					MinReceivedTokens float64 `json:"min_received_tokens"`
					ShortfallPct      float64 `json:"shortfall_pct"`
					MaxGapPct         float64 `json:"max_gap_pct"`
				}
			} `json:"price_check"`
			Route struct {
				Out         float64
				MinReceived float64 `json:"min_received"`
				SlippageBps int     `json:"slippage_bps"`
			}
		}
		Plan struct {
			ExpectedOut  float64  `json:"expected_out"`
			ReadingAfter *float64 `json:"reading_after"`
		}
		Checks []struct {
			Step     string
			OK       *bool
			Sentence string
		}
	}
	e.get(fmt.Sprintf("/api/proposals/%d", so.Problem.ProposalID), &prop)
	f := prop.Fix
	if prop.Status != "executed" || f.Kind != "swap" || f.Sentence != so.Fix.Sentence {
		t.Errorf("fix: %s %s %q vs %q", prop.Status, f.Kind, f.Sentence, so.Fix.Sentence)
	}
	// One set of figures: the plan's expected amount, the minimum that is
	// it less the policy's slippage, the route, the price check, the title.
	if f.MinReceived <= 0 || f.MinReceived > f.ExpectedOut {
		t.Errorf("the minimum received %v is above the expected %v", f.MinReceived, f.ExpectedOut)
	}
	if f.ExpectedOut != prop.Plan.ExpectedOut || f.Route.Out != f.ExpectedOut {
		t.Errorf("expected out: fix %v, plan %v, route %v", f.ExpectedOut, prop.Plan.ExpectedOut, f.Route.Out)
	}
	if f.Route.SlippageBps != 50 || f.MinReceived != story.MinReceived(f.ExpectedOut, f.Route.SlippageBps) || f.Route.MinReceived != f.MinReceived {
		t.Errorf("minimum %v is not %v less %d bps", f.MinReceived, f.ExpectedOut, f.Route.SlippageBps)
	}
	if !f.PriceCheck.OK || f.PriceCheck.Figures.MinReceivedTokens != f.MinReceived || f.PriceCheck.Figures.ShortfallPct > f.PriceCheck.Figures.MaxGapPct {
		t.Errorf("price check: %+v", f.PriceCheck)
	}
	for _, c := range prop.Checks {
		if c.OK == nil || !*c.OK || c.Sentence == "" {
			t.Errorf("safety check %s: %+v", c.Step, c)
		}
	}
	if math.Abs(f.SellAmount-s.Fix.SellAmount) >= 1 || so.Fix.MinReceived != f.MinReceived {
		t.Errorf("amounts: %v %v, story %v %v", f.SellAmount, f.MinReceived, s.Fix.SellAmount, so.Fix.MinReceived)
	}
	want := fmt.Sprintf("Sell %s %s for at least %s %s", reading.Display(math.Floor(f.SellAmount), "tokens"), s.Fix.SellSymbol,
		reading.Display(f.MinReceived, "tokens"), s.Fix.BuySymbol)
	if !strings.HasPrefix(prop.Title, want) || !strings.HasPrefix(so.Fix.Sentence, want) || !strings.Contains(so.Moments[6].Says, want) {
		t.Errorf("title %q, story %q, moment %q; want %q", prop.Title, so.Fix.Sentence, so.Moments[6].Says, want)
	}
	if so.CarriedOut.Received < f.MinReceived {
		t.Errorf("the swap gave %v, under its minimum %v", so.CarriedOut.Received, f.MinReceived)
	}
	// The fix page's chart: Before is the broken reading, Planned the plan's
	// share after, Checked the reading after; planned and checked both inside.
	if prop.Plan.ReadingAfter == nil || *prop.Plan.ReadingAfter >= so.Problem.Limit || so.ShareAfter.Value >= so.Problem.Limit {
		t.Errorf("after the fix: planned %v, checked %v, limit %v", prop.Plan.ReadingAfter, so.ShareAfter.Value, so.Problem.Limit)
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

	// Seven days of hourly readings for every rule (cross-check finding 4):
	// the week before's checks fill the chart, the broken rule inside its
	// limit until the tokens came in.
	var week struct {
		Lines []struct {
			LineID string     `json:"line_id"`
			Series []*float64 `json:"series"`
		}
	}
	e.get("/api/policy?range=7d", &week)
	for _, l := range week.Lines {
		n := 0
		for _, v := range l.Series {
			if v != nil {
				n++
			}
		}
		if n < 160 {
			t.Errorf("rule %s has %d hourly readings in 7 days, want a week's", l.LineID, n)
		}
		if l.LineID == s.Problem.Rule && len(l.Series) > 0 && (l.Series[0] == nil || *l.Series[0] >= 0.4) {
			t.Errorf("rule %s starts the week at %v, want inside its limit", l.LineID, l.Series[0])
		}
	}

	// The timeline, newest first, every entry on the story's day apart from
	// the week before's checks.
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
		// the week before's hourly checks find every rule holding (cross-check finding 4)
		if w := s.WeekChecks(); len(w) > 0 && a.At.Before(s.Day()) && !a.At.Before(w[0].Add(-time.Second)) && a.Sentence == "Checked your 5 rules. All are within their limits." {
			continue
		}
		if !a.At.UTC().Truncate(24*time.Hour).Equal(s.Day()) || a.At.After(s.End().Add(time.Second)) {
			t.Errorf("timeline entry %q at %s is outside the story", a.Sentence, a.At)
		}
	}

	// No figure a sample screen shows disagrees with the story: every step's
	// excerpt names each fact as the core stores it, the token's share is
	// only ever the broken reading or the one after the fix, and the old
	// label is gone.
	e.figuresAgree(so.Problem.RunID, so.Problem.Token, []string{broken, so.ShareAfter.Display})
	// Controls counts the AI fees on the story's day, as the problem does (copy deck bug 4).
	var ctl struct {
		Limits struct {
			Spent float64 `json:"spent_today_usd"`
		} `json:"limits"`
	}
	e.get("/api/controls", &ctl)
	if ctl.Limits.Spent <= 0 {
		t.Errorf("controls: %v spent on the story's day, want the problem's AI fees", ctl.Limits.Spent)
	}
	// Every share the agent's findings cite is the broken reading (copy deck
	// bug 2: the week before's readings were paired with the recording's).
	var bad []string
	if rows, err := e.pool.Query(e.ctx, `select c.text || ' = ' || coalesce(f.display, '')
		from mandate.claim c join mandate.fact f on f.id = any(c.fact_ids)
		where c.team_id = $1 and f.name = 'largest_position_share' and f.display <> $2`, e.team.ID, broken); err == nil {
		for rows.Next() {
			var b string
			_ = rows.Scan(&b)
			bad = append(bad, b)
		}
		rows.Close()
	} else {
		t.Error(err)
	}
	if len(bad) > 0 {
		t.Errorf("findings cite a share other than the broken %s: %v", broken, bad)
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
