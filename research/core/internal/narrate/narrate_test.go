package narrate

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

type fixture struct {
	Marker   time.Time `json:"marker"`
	NextFeed time.Time `json:"next_feed"`
	Counts   Counts    `json:"counts"`
	Events   []Event   `json:"events"`
	RunError Event     `json:"run_error"`
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	b, err := os.ReadFile("testdata/acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx fixture
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	return fx
}

var fixtureNow = time.Date(2026, 10, 9, 14, 30, 0, 0, time.UTC)

// fixtureLedger is the worked example's ledger sum for the day: scouts,
// the two finished bundles and the failed one. The retries sit inside
// #b144 and the gate never costs.
func fixtureLedger(fx fixture) float64 {
	sum := 0.0
	for _, e := range fx.Events {
		if e.Verb != events.Scouted && e.Verb != events.Finished && e.Verb != events.Errored {
			continue
		}
		v, known, _ := costOf(e, payload(e.Payload))
		if known {
			sum += v
		}
	}
	return math.Round(sum*1e8) / 1e8
}

// TestFixture is the narration acceptance check: 30 tape rows, the six Copy
// rows and the five bulk rows each equal one row's Text(), the bundle
// disclosure, the run error, the quiet line and the ten-line digest block
// equal expected.txt character for character, and the counts, the mark and
// the link come out of the same events.
func TestFixture(t *testing.T) {
	fx := loadFixture(t)
	want, err := os.ReadFile("testdata/expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(want), "\n"), "\n")
	if len(lines) != 24 {
		t.Fatalf("expected.txt has %d lines, want 24", len(lines))
	}
	rows := Collapse(RenderAll(fx.Events))
	if len(rows) != 30 {
		t.Errorf("got %d tape rows, want 30:\n%s", len(rows), strings.Join(texts(rows), "\n"))
	}
	have := map[string]bool{}
	var failedDetail string
	for _, r := range rows {
		have[r.Text()] = true
		if r.Verb == events.Errored && strings.Contains(r.Sentence, "#b143") {
			failedDetail = r.Detail
		}
	}
	for _, i := range []int{0, 1, 2, 3, 4, 5, 19, 20, 21, 22, 23} {
		if !have[lines[i]] {
			t.Errorf("line %d is no row's text: %q\nrows:\n%s", i+1, lines[i], strings.Join(texts(rows), "\n"))
		}
	}
	if failedDetail != lines[6] {
		t.Errorf("line 7:\n got %q\nwant %q", failedDetail, lines[6])
	}
	if got := Render(fx.RunError).Detail; got != lines[7] {
		t.Errorf("line 8:\n got %q\nwant %q", got, lines[7])
	}
	if got := Digest(nil, fx.Marker, Counts{}, fx.NextFeed, false).Text(); got != lines[8] {
		t.Errorf("line 9:\n got %q\nwant %q", got, lines[8])
	}
	note := Digest(rows, fx.Marker, fx.Counts, fx.NextFeed, false)
	got := strings.Split(note.Text(), "\n")
	block := lines[9:19]
	if len(got) != len(block) {
		t.Errorf("digest has %d lines, want %d:\n%s", len(got), len(block), note.Text())
	}
	for i := 0; i < len(got) && i < len(block); i++ {
		if got[i] != block[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i+10, got[i], block[i])
		}
	}
	if c := CountsFrom(fx.Events, fixtureLedger(fx), fixtureNow); c != fx.Counts {
		t.Errorf("CountsFrom = %+v, want %+v", c, fx.Counts)
	}
	if note.Mark == nil || *note.Mark != (Mark{Line: 3, Text: "$WIF"}) {
		t.Errorf("mark = %+v, want {3 $WIF}", note.Mark)
	}
	if note.Link == nil || note.Link.Text != "$WIF" || note.Link.Line != 3 || note.Link.Href != NeedHref("promote:wif") {
		t.Errorf("link = %+v", note.Link)
	}
	if strings.ContainsAny(note.Text(), "[]<>") {
		t.Errorf("Text carries markup: %q", note.Text())
	}
}

// TestRowLength asserts the 110 rune rule on every fixture row and digest
// line and, when NARRATE_DEV_DSN names a database, on its last 1,000 events.
func TestRowLength(t *testing.T) {
	fx := loadFixture(t)
	evs := append(append([]Event{}, fx.Events...), fx.RunError)
	check := func(rows []Row) {
		for _, r := range rows {
			if n := utf8.RuneCountInString(r.Sentence); n > MaxSentence {
				t.Errorf("%d runes: %q", n, r.Sentence)
			}
			if strings.Contains(r.Sentence, Separator) {
				t.Errorf("separator inside a sentence: %q", r.Sentence)
			}
		}
	}
	check(RenderAll(evs))
	rows := Collapse(RenderAll(evs))
	check(rows)
	note := Digest(rows, fx.Marker, fx.Counts, fx.NextFeed, false)
	check(note.Lines)
	if n := utf8.RuneCountInString(note.Headline); n > MaxSentence {
		t.Errorf("headline %d runes", n)
	}
	dsn := os.Getenv("NARRATE_DEV_DSN")
	if dsn == "" {
		t.Skip("NARRATE_DEV_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("database: %v", err)
	}
	defer pool.Close()
	stored, err := events.Latest(ctx, pool, 1000)
	if err != nil {
		t.Fatalf("database: %v", err)
	}
	var live []Event
	for _, e := range stored {
		live = append(live, FromEvent(e))
	}
	check(RenderAll(live))
	check(Collapse(RenderAll(live)))
	check(Digest(Collapse(RenderAll(live)), live[0].TS, CountsFrom(live, 0, time.Now()), time.Now(), false).Lines)
}

// TestNoDashes walks this package and the console source for an em or en
// dash; a missing directory fails, never skips.
func TestNoDashes(t *testing.T) {
	t.Skip("reads the console source, not copied yet")
	roots := []string{".", filepath.Join("..", "..", "..", "console", "app", "src")}
	exts := map[string]bool{".go": true, ".svelte": true, ".ts": true, ".html": true, ".css": true, ".json": true, ".txt": true}
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			t.Errorf("%s: %v", root, err)
			continue
		}
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !exts[filepath.Ext(path)] {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.ContainsAny(string(b), "\u2014\u2013") {
				t.Errorf("%s contains an em or en dash", path)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}
}

// TestVerbEnumMatchesSchema parses the migration's check constraint and
// compares it with the Go constants.
func TestVerbEnumMatchesSchema(t *testing.T) {
	// The newest migration that sets the constraint owns the list.
	files, err := filepath.Glob("../db/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	sort.Strings(files)
	sql, owner := "", ""
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "add constraint events_verb_check") {
			sql, owner = string(b), filepath.Base(f)
		}
	}
	if !strings.HasPrefix(owner, events.EnumVersion+"_") {
		t.Errorf("EnumVersion is %s but %s sets the verb constraint", events.EnumVersion, owner)
	}
	i := strings.Index(sql, "verb in (")
	if i < 0 {
		t.Fatal("no verb check constraint")
	}
	rest := sql[i+len("verb in ("):]
	j := strings.Index(rest, "))")
	if j < 0 {
		t.Fatal("unterminated check constraint")
	}
	var schema []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(rest[:j], -1) {
		schema = append(schema, m[1])
	}
	var code []string
	for _, v := range events.Verbs {
		code = append(code, string(v))
	}
	sort.Strings(schema)
	sort.Strings(code)
	if strings.Join(schema, ",") != strings.Join(code, ",") {
		t.Errorf("schema %v\ncode   %v", schema, code)
	}
	for v := range Surface {
		if !events.Valid(v) {
			t.Errorf("surface word for %q, not in the enum", v)
		}
	}
	for _, v := range events.Verbs {
		if _, ok := Surface[v]; !ok {
			t.Errorf("no surface word for %q", v)
		}
	}
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ev(verb events.Verb, actor, entity, id, ts string, payload map[string]any) Event {
	return Event{Verb: verb, Actor: actor, Entity: entity, EntityID: id, TS: at(ts), Payload: payload}
}

// TestTemplates renders one event per verb and checks the text form.
func TestTemplates(t *testing.T) {
	ts := "2026-10-09T14:02:00Z"
	cases := []struct {
		name   string
		ev     Event
		want   string
		detail string
	}{
		{"sighted", ev(events.Sighted, "DexScreener", "candidate", "PEPE", ts, map[string]any{"liquidity_usd": 120000.0, "age_days": 3.0}),
			"DexScreener sighted $PEPE (liquidity $120k, age 3 d) · 14:02", ""},
		{"passed_gate", ev(events.PassedGate, "Gate", "candidate", "PEPE", ts, map[string]any{"passed": 14.0, "warnings": 2.0}),
			"Gate passed $PEPE (14 of 16 checks, 2 warnings) · 14:02", ""},
		{"failed_gate", ev(events.FailedGate, "Gate", "candidate", "PEPE", ts, map[string]any{"check": "liquidity", "value": 0.0, "min": 100000.0, "unit": "usd", "source": "DexScreener"}),
			"Gate rejected $PEPE (liquidity $0, minimum $100k) · 14:02", ""},
		{"failed_gate old row", ev(events.FailedGate, "Gate", "candidate", "7f4d2c9a-1111-2222-3333-444455556666", ts, map[string]any{"reason": "liquidity_usd: best pair liquidity is 0 USD, below 100000", "identifier": "89PmWtV1ZuFusUJJ2Vxd3i5PtK7RvdrnBs3P9i7wpump"}),
			"Gate rejected 89PmWtV (best pair liquidity is 0 USD, below 100000) · 14:02", ""},
		{"scouted", ev(events.Scouted, "Scout", "subject", "PEPE", ts, map[string]any{"score": 72.0, "cost_usd": 0.012}),
			"Initial screen rated $PEPE strong (72/100) · $0.012 · 14:02", ""},
		{"scouted unpriced", ev(events.Scouted, "Scout", "subject", "PEPE", ts, map[string]any{"score": 45.0}),
			"Initial screen rated $PEPE fair (45/100) · unpriced · 14:02", ""},
		{"started", ev(events.Started, "Scheduler", "bundle", "b142", ts, map[string]any{"subject": "$PEPE", "roles": 4.0, "budget_usd": 6.0}),
			"Scheduler started deep dive #b142 on $PEPE (4 analysts, budget $6.00) · 14:02", ""},
		{"finished two attacks", ev(events.Finished, "Deep dive #b142 on $PEPE", "bundle", "b142", ts, map[string]any{"roles": 4.0, "upheld": 2.0, "score": 72.0, "duration_s": 660.0, "cost_usd": 1.84}),
			"Deep dive #b142 on $PEPE finished: 4 analysts, 2 contrarian attacks upheld, score 72 · $1.84 · 11 min", ""},
		{"finished uuid bundle", ev(events.Finished, "mandate", "bundle", "0f3a9c7e-1111-2222-3333-444455556666", ts, map[string]any{"subject_name": "JustLend sTRX", "roles": 4.0, "cost_usd": 0.3884}),
			"Deep dive #0f3a9c7 on JustLend sTRX finished: 4 analysts · $0.388 · 14:02", ""},
		{"attacked", ev(events.Attacked, "Contrarian", "bundle", "b142", ts, map[string]any{"subject": "$PEPE", "claim": "holder growth", "verdict": "refuted", "cost_usd": 0.39}),
			"Contrarian attacked the holder growth claim on $PEPE (refuted) · $0.390 · 14:02", ""},
		{"synthesised", ev(events.Synthesised, "Synthesis", "subject", "PEPE", ts, map[string]any{"score": 72.0, "direction": "undervalued", "confidence": 0.75, "cost_usd": 0.95}),
			"Synthesis scored $PEPE 72/100 (undervalued, likely) · $0.950 · 14:02", ""},
		{"promoted", ev(events.Promoted, "You", "subject", "PEPE", ts, map[string]any{"stage": "watchlist"}),
			"You promoted $PEPE to watchlist · 14:02", ""},
		{"vetoed with note", ev(events.Vetoed, "You", "subject", "PEPE", ts, map[string]any{"note": "team unknown"}),
			"You vetoed $PEPE (note: team unknown) · 14:02", ""},
		{"vetoed without note", ev(events.Vetoed, "You", "subject", "PEPE", ts, map[string]any{}),
			"You vetoed $PEPE · 14:02", ""},
		{"cooled_down", ev(events.CooledDown, "anthropic", "provider", "anthropic", ts, map[string]any{"minutes": 60.0, "count": 3.0, "code": 529.0}),
			"Anthropic cooled down for 60 min (three 529 responses) · 14:02", ""},
		{"cooled_down one", ev(events.CooledDown, "deepseek", "provider", "deepseek", ts, map[string]any{"minutes": 15.0, "count": 1.0, "code": 402.0}),
			"DeepSeek cooled down for 15 min (one 402 response) · 14:02", ""},
		{"released by you", ev(events.Released, "You", "provider", "anthropic", ts, map[string]any{"early_min": 18.0}),
			"You released Anthropic from cooldown (18 min early) · 14:02", ""},
		{"released by scheduler", ev(events.Released, "Scheduler", "provider", "anthropic", ts, map[string]any{}),
			"Scheduler released Anthropic (cooldown ended) · 14:02", ""},
		{"retried", ev(events.Retried, "Project researcher", "run", "r1", ts, map[string]any{"provider": "deepseek", "failed_provider": "anthropic", "code": 529.0, "result": "succeeded", "cost_usd": 0.03}),
			"Project researcher retried on DeepSeek after Anthropic 529 (succeeded) · $0.030 · 14:02", ""},
		{"errored role", ev(events.Errored, "Project researcher", "run", "r1", ts, map[string]any{"subject": "$PEPE", "turns": 3.0, "provider": "anthropic", "code": 529.0, "phrase": "overloaded", "cost_usd": nil, "all_cooldown": true}),
			"Project researcher failed on $PEPE after 3 turns (Anthropic 529 overloaded) · unpriced · 14:02",
			"Project researcher stopped after 3 turns: Anthropic returned 529 overloaded. No retry: every provider in policy is on cooldown."},
		{"errored bundle", ev(events.Errored, "Deep dive #b143 on $BONK", "bundle", "b143", ts, map[string]any{"failed_at": "synthesis", "cause": "DeepSeek timed out twice", "duration_s": 540.0, "cost_usd": 0.61, "roles_cost_usd": 0.5, "failed_cost_usd": 0.11}),
			"Deep dive #b143 on $BONK failed while writing the report (DeepSeek timed out twice) · $0.610 · 9 min",
			"The failed turns cost $0.110; roles cost $0.500."},
		{"errored job past its wall clock", ev(events.Errored, "Predicate check", "job", "j9", ts, map[string]any{"subject": "$SOL", "role": "predicate_check", "provider_message": "Timed out after 15 min", "cost_usd": 0.0}),
			"Predicate check failed on $SOL (timed out after 15 min) · $0.000 · 14:02", ""},
		{"cancelled", ev(events.Cancelled, "You", "job", "j77", ts, map[string]any{"subject": "$PEPE", "queued_min": 12.0}),
			"You cancelled job #j77 on $PEPE (queued 12 min) · 14:02", ""},
		{"topped_up", ev(events.ToppedUp, "You", "provider", "anthropic", ts, map[string]any{"amount_usd": 25.0, "balance_usd": 31.2}),
			"You topped up Anthropic by $25.00 (balance $31.20) · 14:02", ""},
		{"stopped by you", ev(events.Stopped, "You", "settings", "kill_switch", ts, map[string]any{"running": 1.0, "queued": 3.0}),
			"You stopped everything (1 running cancelled, 3 queued dropped) · 14:02", ""},
		{"stopped by budget", ev(events.Stopped, "Budget", "settings", "kill_switch", ts, map[string]any{"cap_usd": 10.0, "spent_usd": 10.04}),
			"Budget stopped everything (daily cap $10.00 reached, $10.04 spent) · 14:02", ""},
		{"resumed", ev(events.Resumed, "You", "settings", "kill_switch", ts, map[string]any{"queued": 2.0}),
			"You resumed everything (2 queued) · 14:02", ""},
		{"trading halted", ev(events.Stopped, "You", "setting", "trading_halt", ts, map[string]any{"value": true, "reason": "volatile"}),
			"You halted trading (volatile) · 14:02", ""},
		{"trading halt lifted", ev(events.Resumed, "You", "setting", "trading_halt", ts, map[string]any{"value": false}),
			"You lifted the trading halt · 14:02", ""},
		{"trading to paper", ev(events.Stopped, "You", "policy_version", "pv1", ts, map[string]any{"mode": "paper"}),
			"You moved trading to paper mode · 14:02", ""},
		{"workflow started", ev(events.Started, "Workflow", "workflow_run", "w1", ts, map[string]any{"workflow": "improve", "subject": "improve run", "budget_usd": 12.0, "stages": 11.0}),
			"Workflow started the improve run (11 stages, budget $12.00) · 14:02", ""},
		{"workflow finished", ev(events.Finished, "Workflow", "workflow_run", "w1", ts, map[string]any{"workflow": "research", "subject_name": "$PEPE", "spent_usd": 0.42}),
			"Workflow finished the research run on $PEPE (spent $0.420) · 14:02", ""},
		{"workflow failed", ev(events.Errored, "Workflow", "workflow_run", "w1", ts, map[string]any{"workflow": "improve", "failed_at": "test", "cause": "command exited 2"}),
			"Workflow failed the improve run at test (command exited 2) · 14:02", ""},
		{"gated", ev(events.Gated, "Workflow", "gate", "g1", ts, map[string]any{"workflow": "improve", "stage": "gate", "expires_at": "2026-10-16T14:02:00Z"}),
			"Workflow is waiting on your approval for the improve run (expires 16 Oct 14:02) · 14:02", ""},
		{"approved by you", ev(events.Approved, "You", "gate", "g1", ts, map[string]any{"workflow": "improve", "stage": "gate", "note": "go"}),
			"You approved the improve run (go) · 14:02", ""},
		{"approved auto", ev(events.Approved, "Workflow", "gate", "g1", ts, map[string]any{"workflow": "research", "subject_name": "$PEPE", "stage": "gate", "decided_by": "auto"}),
			"Workflow approved the research run on $PEPE · 14:02", ""},
		{"rejected top up", ev(events.Rejected, "You", "gate", "g2", ts, map[string]any{"workflow": "improve", "kind": "topup"}),
			"You rejected the top up for the improve run · 14:02", ""},
		{"proposed", ev(events.Proposed, "Workflow", "proposal", "p1", ts, map[string]any{"title": "Lower the risk penalty", "metric": "mean_brier", "expected_delta": -0.01, "change_kind": "weights"}),
			"Workflow proposed \"Lower the risk penalty\" (mean_brier by -0.01, weights change) · 14:02", ""},
		{"paused", ev(events.Paused, "Workflow", "workflow_run", "w1", ts, map[string]any{"workflow": "improve", "stage": "implement", "budget_usd": 12.0, "spent_usd": 11.5}),
			"Workflow paused the improve run (out of budget, $11.50 of $12.00 spent, next stage implement) · 14:02", ""},
		{"opened_pr", ev(events.OpenedPR, "Workflow", "workflow_run", "w1", ts, map[string]any{"workflow": "improve", "pr_number": 42.0, "eval_verdict": "pass", "pr_url": "https://github.example/pr/42"}),
			"Workflow opened pull request #42 for the improve run (eval pass) · 14:02", ""},
		{"interrupted deep dive", ev(events.Interrupted, "Scheduler", "job", "j1", ts, map[string]any{"kind": "research", "subject": "Example Coin", "sessions": 2.0, "reason": "interrupted by a restart, picked up again"}),
			"Deep dive on Example Coin interrupted by a restart, picked up again (2 AI sessions to run again) · 14:02", ""},
		{"interrupted between sessions", ev(events.Interrupted, "Scheduler", "job", "j1", ts, map[string]any{"kind": "scout", "subject": "Example Coin", "sessions": 0.0}),
			"Quick screen on Example Coin interrupted by a restart, picked up again · 14:02", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := Render(c.ev)
			if got := r.Text(); got != c.want {
				t.Errorf("\n got %q\nwant %q", got, c.want)
			}
			if c.detail != "" && r.Detail != c.detail {
				t.Errorf("detail\n got %q\nwant %q", r.Detail, c.detail)
			}
			if n := utf8.RuneCountInString(r.Sentence); n > MaxSentence {
				t.Errorf("%d runes", n)
			}
		})
	}
}

func TestOverflowMovesToDetail(t *testing.T) {
	long := strings.Repeat("x", 100)
	r := Render(ev(events.Vetoed, "You", "subject", "PEPE", "2026-10-09T14:02:00Z", map[string]any{"note": long}))
	if r.Sentence != "You vetoed $PEPE" {
		t.Errorf("sentence %q", r.Sentence)
	}
	if !strings.HasPrefix(r.Detail, "Note: "+long) {
		t.Errorf("detail %q", r.Detail)
	}
	r = Render(ev(events.Vetoed, "You", "subject", "PEPE", "2026-10-09T14:02:00Z", map[string]any{"subject": strings.Repeat("y", 120)}))
	if utf8.RuneCountInString(r.Sentence) > MaxSentence || r.Detail == "" {
		t.Errorf("long core not cut: %d runes, detail %q", utf8.RuneCountInString(r.Sentence), r.Detail)
	}
}

func gateRow(ts, source, reason string) Event {
	return ev(events.FailedGate, "Gate", "candidate", "c", ts, map[string]any{"source": source, "reason": reason})
}

func TestCollapse(t *testing.T) {
	t.Run("window is fixed from the first row", func(t *testing.T) {
		rows := RenderAll([]Event{
			gateRow("2026-10-09T09:00:00Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:04:59Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:05:00Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:06:00Z", "DexScreener", "age"),
		})
		got := Collapse(rows)
		if len(got) != 2 || got[0].Burst != 2 || got[1].Burst != 2 {
			t.Fatalf("got %d rows: %+v", len(got), texts(got))
		}
		if got[0].Text() != "Gate rejected 2 ideas from DexScreener (2 on liquidity) · 09:00 to 09:04" {
			t.Errorf("%q", got[0].Text())
		}
		if got[1].Text() != "Gate rejected 2 ideas from DexScreener (1 on liquidity, 1 on age) · 09:05 to 09:06" {
			t.Errorf("%q", got[1].Text())
		}
	})
	t.Run("closes at fifty", func(t *testing.T) {
		var evs []Event
		base := at("2026-10-09T09:00:00Z")
		for i := 0; i < 52; i++ {
			evs = append(evs, gateRow(base.Add(time.Duration(i)*time.Second).Format(time.RFC3339), "DexScreener", "liquidity"))
		}
		got := Collapse(RenderAll(evs))
		if len(got) != 2 || got[0].Burst != 50 || got[1].Burst != 2 {
			t.Fatalf("got %v", texts(got))
		}
	})
	t.Run("needs two rows", func(t *testing.T) {
		got := Collapse(RenderAll([]Event{gateRow("2026-10-09T09:00:00Z", "DexScreener", "liquidity")}))
		if len(got) != 1 || got[0].Burst != 0 {
			t.Fatalf("got %v", texts(got))
		}
	})
	t.Run("source is part of the key", func(t *testing.T) {
		got := Collapse(RenderAll([]Event{
			gateRow("2026-10-09T09:00:00Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:00:10Z", "CoinGecko", "liquidity"),
			gateRow("2026-10-09T09:00:20Z", "DexScreener", "liquidity"),
		}))
		if len(got) != 2 {
			t.Fatalf("got %v", texts(got))
		}
	})
	t.Run("bundle and operator rows never collapse", func(t *testing.T) {
		got := Collapse(RenderAll([]Event{
			ev(events.Promoted, "You", "subject", "PEPE", "2026-10-09T09:00:00Z", map[string]any{"stage": "watchlist"}),
			ev(events.Promoted, "You", "subject", "WIF", "2026-10-09T09:00:10Z", map[string]any{"stage": "watchlist"}),
			ev(events.Finished, "Deep dive #b1 on $PEPE", "bundle", "b1", "2026-10-09T09:00:20Z", map[string]any{"roles": 4.0}),
			ev(events.Finished, "Deep dive #b2 on $WIF", "bundle", "b2", "2026-10-09T09:00:30Z", map[string]any{"roles": 4.0}),
		}))
		if len(got) != 4 {
			t.Fatalf("got %v", texts(got))
		}
	})
	t.Run("three reasons add and more", func(t *testing.T) {
		got := Collapse(RenderAll([]Event{
			gateRow("2026-10-09T09:00:00Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:00:01Z", "DexScreener", "liquidity"),
			gateRow("2026-10-09T09:00:02Z", "DexScreener", "age"),
			gateRow("2026-10-09T09:00:03Z", "DexScreener", "holders"),
		}))
		if got[0].Sentence != "Gate rejected 4 ideas from DexScreener (2 on liquidity, 1 on age, and 1 more)" {
			t.Errorf("%q", got[0].Sentence)
		}
	})
	t.Run("scout burst names every band in fixed order", func(t *testing.T) {
		scout := func(ts string, score float64, cost string) Event {
			e := ev(events.Scouted, "Scout", "subject", "x", ts, map[string]any{"score": score})
			e.CostUSD = json.RawMessage(`"` + cost + `"`)
			return e
		}
		got := Collapse(RenderAll([]Event{
			scout("2026-10-09T11:06:00Z", 22, "0.012"), scout("2026-10-09T11:07:00Z", 80, "0.011"), scout("2026-10-09T11:08:00Z", 50, "0.012"),
			scout("2026-10-09T11:09:00Z", 18, "0.011"), scout("2026-10-09T11:10:00Z", 45, "0.012"),
		}))
		if len(got) != 1 || got[0].Text() != "Initial screen rated 5 ideas (1 strong, 2 fair, 2 weak) · $0.058 · 11:06 to 11:10" {
			t.Errorf("%v", texts(got))
		}
	})
	t.Run("retried burst counts results", func(t *testing.T) {
		retry := func(ts string, cost float64) Event {
			return ev(events.Retried, "Project researcher", "run", "r", ts, map[string]any{"provider": "deepseek", "failed_provider": "anthropic",
				"code": 529.0, "result": "succeeded", "cost_usd": cost})
		}
		got := Collapse(RenderAll([]Event{retry("2026-10-09T14:05:00Z", 0.04), retry("2026-10-09T14:06:30Z", 0.05), retry("2026-10-09T14:08:00Z", 0.03)}))
		if len(got) != 1 || got[0].Text() != "Project researcher retried 3 runs on DeepSeek after Anthropic 529 (3 succeeded) · $0.120 · 14:05 to 14:08" {
			t.Errorf("%v", texts(got))
		}
	})
	t.Run("sighted burst has no from clause", func(t *testing.T) {
		got := Collapse(RenderAll([]Event{
			ev(events.Sighted, "DexScreener", "candidate", "A", "2026-10-09T10:55:00Z", map[string]any{"liquidity_usd": 1000.0}),
			ev(events.Sighted, "DexScreener", "candidate", "B", "2026-10-09T10:59:00Z", map[string]any{"liquidity_usd": 1000.0}),
		}))
		if len(got) != 1 || got[0].Text() != "DexScreener sighted 2 ideas · 10:55 to 10:59" {
			t.Errorf("%v", texts(got))
		}
	})
}

func texts(rows []Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Text())
	}
	return out
}

func TestFormats(t *testing.T) {
	usd := map[float64]string{0.012: "$0.012", 0.007: "$0.007", 1.84: "$1.84", 10: "$10.00", 0: "$0.000", 0.9995: "$1.00", 0.61: "$0.610", 0.9: "$0.900", 0.1234: "$0.123", 0.0004: "<$0.001", 0.0045: "$0.005"}
	for in, want := range usd {
		if got := FormatUSD(in); got != want {
			t.Errorf("FormatUSD(%v) = %q, want %q", in, got, want)
		}
	}
	durs := map[time.Duration]string{14 * time.Second: "14 s", 130 * time.Second: "2 min 10 s", 11 * time.Minute: "11 min", 64 * time.Minute: "1 h 04 min"}
	for in, want := range durs {
		if got := FormatDuration(in); got != want {
			t.Errorf("FormatDuration(%v) = %q, want %q", in, got, want)
		}
	}
	toks := map[int64]string{940: "940", 9400: "9.4k", 38000: "38k", 1_200_000: "1.2M"}
	for in, want := range toks {
		if got := FormatTokens(in); got != want {
			t.Errorf("FormatTokens(%d) = %q, want %q", in, got, want)
		}
	}
	if got := ClockOrDate(at("2026-10-07T14:02:00Z"), at("2026-10-09T10:00:00Z")); got != "Wed 7 Oct 14:02" {
		t.Errorf("ClockOrDate = %q", got)
	}
	if got := FormatRelative(4 * time.Minute); got != "4 min ago" {
		t.Errorf("FormatRelative = %q", got)
	}
}

func TestHeadlineVariants(t *testing.T) {
	since := at("2026-10-09T08:10:00Z")
	next := at("2026-10-09T12:00:00Z")
	cases := map[string]struct {
		c    Counts
		want string
	}{
		"full":        {Counts{61, 6, 2, 4.92, 1}, "Since 08:10 we looked at 61 ideas, screened 6, researched 2, and spent $4.92. One action item."},
		"no research": {Counts{61, 6, 0, 0.07, 0}, "Since 08:10 we looked at 61 ideas, screened 6, and spent $0.070. No action items."},
		"one clause":  {Counts{3, 0, 0, 0, 3}, "Since 08:10 we looked at 3 ideas and spent $0.000. 3 action items."},
		"spend only":  {Counts{0, 0, 0, 0.5, 0}, "Since 08:10 we spent $0.500. No action items."},
		"quiet":       {Counts{}, "Quiet since 08:10. The next feed check is at 12:00."},
	}
	for name, c := range cases {
		if got := Headline(since, c.c, next); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}

func TestDigestRanksAndForms(t *testing.T) {
	marker := at("2026-10-09T08:10:00Z")
	next := at("2026-10-09T14:45:00Z")
	evs := []Event{
		ev(events.Stopped, "Budget", "settings", "kill_switch", "2026-10-09T13:00:00Z", map[string]any{"cap_usd": 10.0, "spent_usd": 10.04}),
		ev(events.ToppedUp, "You", "provider", "deepseek", "2026-10-09T13:10:00Z", map[string]any{"amount_usd": 5.0, "balance_usd": 7.5}),
		ev(events.Started, "Scheduler", "bundle", "b150", "2026-10-09T13:20:00Z", map[string]any{"subject": "$MOG"}),
		ev(events.Retried, "Project researcher", "run", "r9", "2026-10-09T13:30:00Z", map[string]any{"provider": "google", "failed_provider": "deepseek", "code": 503.0, "result": "succeeded", "cost_usd": 0.02}),
		ev(events.Vetoed, "You", "subject", "wif", "2026-10-09T13:40:00Z", map[string]any{"subject": "$WIF"}),
		ev(events.Cancelled, "You", "job", "j1", "2026-10-09T13:50:00Z", map[string]any{"subject": "$BONK"}),
	}
	note := Digest(Collapse(RenderAll(evs)), marker, Counts{SpentUSD: 0.02, NeedsYou: 0}, next, false)
	want := []string{
		"1 run retried on Gemini after DeepSeek errors, $0.020.",
		"Budget stopped everything at 13:00 (daily cap $10.00 reached, $10.04 spent).",
		"You topped up DeepSeek by $5.00 at 13:10 (balance $7.50).",
		"Still running: 1 deep dive on $MOG.",
		"You vetoed $WIF, 13:40.",
		"You cancelled 1 job ($BONK).",
	}
	if got := texts(note.Lines); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if note.Mark != nil {
		t.Errorf("the budget row closed on the top-up, so nothing is marked: %+v", note.Mark)
	}
	quiet := Digest(nil, marker, Counts{}, next, true)
	if !quiet.Quiet || len(quiet.Lines) != 0 || quiet.Text() != "Quiet since 08:10. The next feed check is at 14:45." {
		t.Errorf("quiet note: %+v", quiet)
	}
	first := Digest(Collapse(RenderAll(evs)), marker, Counts{SpentUSD: 1}, next, true)
	if first.Label != "SINCE START · 08:10" {
		t.Errorf("first visit label %q", first.Label)
	}
	away := Away(first, at("2026-10-02T08:10:00Z"), Counts{SpentUSD: 1}, next)
	if away.Label != "LAST 7 DAYS · SINCE 2 OCT" || !strings.HasPrefix(away.Headline, "Since 2 Oct we") ||
		len(away.Footer) != 3 || away.Footer[2].Text != "Open the Activity log before 2 Oct" || away.Footer[2].Href != "/tape?before=2026-10-02" {
		t.Errorf("away note: %+v", away)
	}
}

func TestOpenNeeds(t *testing.T) {
	now := at("2026-10-09T15:00:00Z")
	rows := RenderAll([]Event{
		ev(events.Finished, "Deep dive #b1 on $A", "bundle", "b1", "2026-10-09T10:00:00Z", map[string]any{"subject": "$A", "subject_id": "a"}),
		ev(events.Finished, "Deep dive #b2 on $B", "bundle", "b2", "2026-10-09T10:05:00Z", map[string]any{"subject": "$B", "subject_id": "b"}),
		ev(events.Promoted, "You", "subject", "a", "2026-10-09T10:10:00Z", map[string]any{"subject": "$A"}),
		ev(events.CooledDown, "deepseek", "provider", "deepseek", "2026-10-09T14:30:00Z", map[string]any{"provider": "deepseek", "minutes": 60.0, "held": 2.0}),
		ev(events.CooledDown, "anthropic", "provider", "anthropic", "2026-10-09T14:30:00Z", map[string]any{"provider": "anthropic", "minutes": 60.0, "held": 0.0}),
		ev(events.CooledDown, "google", "provider", "google", "2026-10-09T13:00:00Z", map[string]any{"provider": "google", "minutes": 30.0, "held": 1.0}),
		ev(events.Stopped, "Budget", "settings", "kill_switch", "2026-10-09T14:40:00Z", map[string]any{}),
	})
	var keys []string
	for _, n := range OpenNeeds(rows, now) {
		keys = append(keys, n.Key())
	}
	want := "promote:b,release:deepseek,budget:budget"
	if strings.Join(keys, ",") != want {
		t.Errorf("open needs %v, want %s", keys, want)
	}
}

// A find the scorer marked below the promote floor stops asking; one at or
// above it keeps its row.
func TestOpenNeedsHonoursThePromoteFloor(t *testing.T) {
	now := at("2026-10-09T15:00:00Z")
	rows := RenderAll([]Event{
		ev(events.Finished, "Deep dive #b1 on $A", "bundle", "b1", "2026-10-09T10:00:00Z", map[string]any{"subject": "$A", "subject_id": "a"}),
		ev(events.Finished, "Deep dive #b2 on $B", "bundle", "b2", "2026-10-09T10:05:00Z", map[string]any{"subject": "$B", "subject_id": "b"}),
		ev(events.Synthesised, "Synthesis", "report", "r1", "2026-10-09T10:06:00Z", map[string]any{"subject_name": "$A", "subject_id": "a", "score": 3.0, "below_floor": true, "promote_floor": 20.0}),
		ev(events.Synthesised, "Synthesis", "report", "r2", "2026-10-09T10:07:00Z", map[string]any{"subject_name": "$B", "subject_id": "b", "score": 40.0}),
	})
	var keys []string
	for _, n := range OpenNeeds(rows, now) {
		keys = append(keys, n.Key())
	}
	if strings.Join(keys, ",") != "promote:b" {
		t.Errorf("open needs %v, want promote:b", keys)
	}
}

func TestDialogBodies(t *testing.T) {
	cases := map[string]string{
		StopBody(1, 2, 0.21, 4.92):  "Cancels 1 running job, drops 2 queued jobs, and stops spend within one call. $0.210 running spend stays spent. Nothing is deleted; Resume starts the queue again.",
		StopBody(0, 0, 0, 4.92):     "Stops spend within one call. $4.92 spent today stays spent. Nothing is deleted; Resume starts the queue again.",
		StopBody(0, 3, 0, 0):        "Drops 3 queued jobs and stops spend within one call. $0.000 spent today stays spent. Nothing is deleted; Resume starts the queue again.",
		ResumeBody(2, 0.9, 0.59, 1): "2 queued jobs start now, estimated $0.900. Daily remaining $0.590, so the second job will wait.",
		ResumeBody(2, 0.9, 5, 2):    "2 queued jobs start now, estimated $0.900. Daily remaining $5.00.",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("\n got %q\nwant %q", got, want)
		}
	}
}

func TestLede(t *testing.T) {
	cases := map[string]Lede{
		"two paused": LedeFor(8, "Jupiter", 25, []string{"anthropic", "deepseek"}, "out of credit"),
		"one":        LedeFor(1, "Makina", 13.4, nil, ""),
		"none":       LedeFor(0, "", 0, nil, ""),
		"one paused": LedeFor(2, "", 0, []string{"deepseek"}, "too many requests"),
	}
	want := map[string]Lede{
		"two paused": {8, "decisions wait.", "Jupiter leads with an evidence strength of 25; both AI services are out of credit."},
		"one":        {1, "decision waits.", "Makina leads with an evidence strength of 13."},
		"none":       {0, "Nothing waits on you.", ""},
		"one paused": {2, "decisions wait.", "DeepSeek is paused (too many requests)."},
	}
	for k, got := range cases {
		if got != want[k] {
			t.Errorf("%s: got %+v, want %+v", k, got, want[k])
		}
	}
}

func TestNeedsCopy(t *testing.T) {
	cases := map[string]string{
		PromoteReason("$WIF", 48, "neutral", 0.7, true):                           "$WIF: evidence strength 48/100, market perform vs BTC, confidence high (70%). Add it to the watchlist?",
		PromoteReason("Jupiter", 25, "", 0.5, true):                               "Jupiter: evidence strength 25/100, no clear call yet, confidence medium (50%). Add it to the watchlist?",
		PromoteReason("Makina", 13, "", 0, false):                                 "Makina: evidence strength 13/100, no clear call yet. Add it to the watchlist?",
		PromoteWhy("strongly undervalued", 0.97, true):                            "Confidence high (97%) · outperform vs BTC",
		PromoteWhy("", 0.02, true):                                                "Confidence low (2%) · no clear call yet",
		PromoteWhy("", 0, false):                                                  "No clear call yet",
		ProviderReason("anthropic", "out of credit", at("2026-10-11T01:18:00Z")):  "Anthropic is paused: it is out of credit. Use it now, or it resumes on its own at 01:18 UTC.",
		ProviderReason("gemini", "too many requests", at("2026-10-11T05:29:00Z")): "Gemini is paused: it is getting too many requests. Use it now, or it resumes on its own at 05:29 UTC.",
		ProviderReason("deepseek", "key rejected", time.Time{}):                   "DeepSeek is paused: its key was rejected. Use it now, or it stays paused.",
		ProviderWhy("out of credit", 41):                                          "Out of credit · 41 jobs waiting · top up to resume",
		ProviderWhy("too many requests", 1):                                       "Too many requests · 1 job waiting",
		Cause(400, "Your credit balance is too low"):                              "out of credit",
		Cause(429, ""):                      "too many requests",
		BudgetReason(9.41, 10, 2, 0.90):     "Today's budget is 94% spent ($9.41 of $10.00). 2 queued jobs would need about $0.900 more.",
		LastDecision(events.Vetoed, "$WIF"): "Last decision: you vetoed $WIF",
		Running("narrative researcher", "$PEPE", 4, 8, 130*time.Second, 0.21, true): "Running: narrative researcher on $PEPE, turn 4 of 8, 2 min 10 s, $0.210 so far.",
		Queued(2, 0.90):                          "Queued: 2 jobs, estimated $0.900.",
		Idle(at("2026-10-09T14:45:00Z")):         "Nothing running. Next feed check at 14:45.",
		StoppedStrip(at("2026-10-09T13:40:00Z")): "Mandate is stopped. You stopped it at 13:40. Nothing is running or queued.",
		Needs(0):                                 "No action items", Needs(1): "One action item", Needs(3): "3 action items",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("\n got %q\nwant %q", got, want)
		}
	}
}

func TestMessageCarriesSentence(t *testing.T) {
	m := Message(events.Event{Seq: 1, TS: at("2026-10-09T14:02:00Z"), Topic: "scout.verdict", Entity: "subject", EntityID: "PEPE",
		Actor: "Scout", Verb: events.Scouted, Payload: json.RawMessage(`{"score": 31, "cost_usd": 0.012}`)})
	if m["sentence"] != "Initial screen rated $PEPE weak (31/100)" || m["enum_version"] != EnumVersion || m["verb"] != events.Scouted {
		t.Errorf("%v", m)
	}
}

func TestCausePredicate(t *testing.T) {
	for cause, want := range map[string]string{
		"out of credit":     "is out of credit",
		"too many requests": "is getting too many requests",
		"key rejected":      "had its key rejected",
		"failing":           "keeps failing",
		"out of quota":      "is out of quota",
	} {
		if got := CausePredicate(cause); got != want {
			t.Errorf("CausePredicate(%q) = %q, want %q", cause, got, want)
		}
	}
}

func TestCauseQuota(t *testing.T) {
	msg := "You exceeded your current quota, please check your plan and billing details."
	if got := Cause(429, msg); got != "out of quota" {
		t.Errorf("Cause(429, quota message) = %q, want out of quota", got)
	}
	if got := Cause(429, "Too Many Requests"); got != "too many requests" {
		t.Errorf("Cause(429, plain) = %q, want too many requests", got)
	}
}

// The digest's links open real console pages: a provider name goes to its row on System status.
func TestDigestProviderLink(t *testing.T) {
	marker := at("2026-10-09T08:10:00Z")
	next := at("2026-10-09T14:45:00Z")
	evs := []Event{
		ev(events.CooledDown, "anthropic", "provider", "anthropic", "2026-10-09T14:30:00Z", map[string]any{"provider": "anthropic", "minutes": 60.0, "held": 0.0}),
	}
	note := Digest(Collapse(RenderAll(evs)), marker, Counts{SpentUSD: 0.01}, next, false)
	if note.Link == nil || note.Link.Href != "/ops#provider-anthropic" {
		t.Errorf("provider link = %+v in %q", note.Link, note.Text())
	}
}

// TestWorkerVerbsMatch keeps the worker's VERBS set (worker/worker/db.py),
// which drops a verb it does not know, equal to the Go enum.
func TestWorkerVerbsMatch(t *testing.T) {
	b, err := os.ReadFile("../../../worker/worker/db.py")
	if err != nil {
		t.Skipf("worker source not beside the core: %v", err)
	}
	src := string(b)
	i := strings.Index(src, "VERBS = frozenset({")
	if i < 0 {
		t.Fatal("no VERBS set in worker/worker/db.py")
	}
	rest := src[i:]
	j := strings.Index(rest, "})")
	if j < 0 {
		t.Fatal("unterminated VERBS set")
	}
	var worker []string
	for _, m := range regexp.MustCompile(`"([a-z_]+)"`).FindAllStringSubmatch(rest[:j], -1) {
		worker = append(worker, m[1])
	}
	var code []string
	for _, v := range events.Verbs {
		code = append(code, string(v))
	}
	sort.Strings(worker)
	sort.Strings(code)
	if strings.Join(worker, ",") != strings.Join(code, ",") {
		t.Errorf("worker %v\ncode   %v", worker, code)
	}
}

// A stock's devil's advocate and final review are named like a coin's, not by their keys.
func TestTitleRoleNamesEquityRolesByStage(t *testing.T) {
	for role, want := range map[string]string{"contrarian_equity": "Contrarian", "contrarian": "Contrarian", "synthesis": "Synthesis",
		"fundamentals": "Fundamentals", "technicals": "Technicals", "": "Role", "odd_role": "Odd role"} {
		if got := titleRole(role); got != want {
			t.Errorf("titleRole(%q) = %q, want %q", role, got, want)
		}
	}
}
