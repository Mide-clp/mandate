package controls

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The worker skips claiming a paused section's kinds from its own table
// (worker/worker/db.py STAGE_KINDS); it must name the same kinds as Stages.
func TestStageKindsMatchTheWorker(t *testing.T) {
	src, err := os.ReadFile("../../../worker/worker/db.py")
	if err != nil {
		t.Skip("worker tree not checked out here")
	}
	m := regexp.MustCompile(`(?s)STAGE_KINDS: dict\[str, tuple\[str, \.\.\.\]\] = \{(.*?)\n\}`).FindSubmatch(src)
	if m == nil {
		t.Fatal("STAGE_KINDS not found in worker/worker/db.py")
	}
	worker := map[string]string{}
	for _, line := range regexp.MustCompile(`"([a-z_]+)": \(([^)]*)\)`).FindAllSubmatch(m[1], -1) {
		var kinds []string
		for _, q := range regexp.MustCompile(`"([a-z_]+)"`).FindAllSubmatch(line[2], -1) {
			kinds = append(kinds, string(q[1]))
		}
		sort.Strings(kinds)
		worker[string(line[1])] = strings.Join(kinds, ",")
	}
	core := map[string]string{}
	for _, s := range Stages {
		if len(s.Kinds) == 0 {
			continue
		}
		k := append([]string(nil), s.Kinds...)
		sort.Strings(k)
		core[s.Key] = strings.Join(k, ",")
	}
	if len(worker) != len(core) {
		t.Fatalf("worker %v, core %v", worker, core)
	}
	for k, v := range core {
		if worker[k] != v {
			t.Fatalf("stage %s: worker %q, core %q", k, worker[k], v)
		}
	}
}

// Stage keys are a contract with the console's per stage pages.
func TestStageKeysAreStable(t *testing.T) {
	if got := strings.Join(Keys(), ","); got != "all,find,screen,scout,research,verdict,portfolio,themes,lead,asks" {
		t.Fatalf("keys %s", got)
	}
	if st, ok := KindStage("synthesis"); !ok || st.Key != "research" {
		t.Fatalf("synthesis belongs to %+v", st)
	}
	if _, ok := KindStage("retro"); ok {
		t.Fatal("retro has no section of its own; only Pause everything holds it")
	}
}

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
	reset := func() {
		_, _ = p.Exec(ctx, `delete from settings where key like 'pause\_%' or key in ('feeds_enabled', 'kill_switch', 'themes_enabled', 'lead_enabled', 'asks_enabled')`)
	}
	reset()
	t.Cleanup(reset)
	return p
}

// A pause is stored with who and when, audited, read back, and a second
// pause is no change. Pause everything halts every stage; the kill switch
// does too. Find new is feeds_enabled.
func TestSetReadAndHalt(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	for _, k := range Keys() {
		// Themes and the lead are off until the operator switches them on
		// (themes_enabled, lead_enabled)
		if (IsPaused(ctx, p, k) || Stopped(ctx, p, k)) != (k == "themes" || k == "lead" || k == "asks") {
			t.Fatalf("%s paused %v with no rows", k, IsPaused(ctx, p, k))
		}
	}
	// its switch is the knob, audited like Find new's, and its kinds are held while it is off
	if kinds, _, _ := PausedKinds(ctx, p); strings.Join(kinds, ",") != "theme_draft,theme_note,theme_upside,lead_plan,asset_ask" {
		t.Fatalf("paused kinds with themes off %v", kinds)
	}
	if got, changed, err := Set(ctx, p, "themes", false, "you", ""); err != nil || !changed || got.Paused || got.By != "you" {
		t.Fatalf("themes on: %+v %v %v", got, changed, err)
	}
	var on bool
	if err := p.QueryRow(ctx, `select value = 'true'::jsonb from settings where key = 'themes_enabled'`).Scan(&on); err != nil || !on {
		t.Fatalf("themes_enabled %v %v", on, err)
	}
	if IsPaused(ctx, p, "themes") {
		t.Fatal("themes must run once switched on")
	}
	// the lead the same way (lead_enabled)
	if got, changed, err := Set(ctx, p, "lead", false, "you", ""); err != nil || !changed || got.Paused {
		t.Fatalf("lead on: %+v %v %v", got, changed, err)
	}
	// and Asks (asks_enabled)
	if got, changed, err := Set(ctx, p, "asks", false, "you", ""); err != nil || !changed || got.Paused {
		t.Fatalf("asks on: %+v %v %v", got, changed, err)
	}
	var before int64
	_ = p.QueryRow(ctx, `select coalesce(max(id), 0) from settings_audit`).Scan(&before)
	got, changed, err := Set(ctx, p, "research", true, "you", "too expensive this week")
	if err != nil || !changed || !got.Paused || got.By != "you" || got.At == nil {
		t.Fatalf("pause: %+v %v %v", got, changed, err)
	}
	if _, changed, _ := Set(ctx, p, "research", true, "you", ""); changed {
		t.Fatal("pausing a paused stage changed it")
	}
	if !IsPaused(ctx, p, "research") || IsPaused(ctx, p, "scout") || Halted(ctx, p) {
		t.Fatal("only research should be paused")
	}
	kinds, all, err := PausedKinds(ctx, p)
	if err != nil || all || strings.Join(kinds, ",") != "research,research_single,synthesis" {
		t.Fatalf("paused kinds %v all %v err %v", kinds, all, err)
	}
	var n int
	if err := p.QueryRow(ctx, `select count(*) from settings_audit where area = 'pause' and key = 'pause_research' and actor = 'you' and id > $1`, before).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows %d %v", n, err)
	}
	ps, err := Read(ctx, p)
	if err != nil || !ps["research"].Paused || ps["research"].Note != "too expensive this week" || ps["scout"].Paused {
		t.Fatalf("read %+v %v", ps, err)
	}

	if _, _, err := Set(ctx, p, All, true, "you", ""); err != nil {
		t.Fatal(err)
	}
	if !Halted(ctx, p) || !Stopped(ctx, p, "screen") || IsPaused(ctx, p, "screen") {
		t.Fatal("pause everything must stop every stage without pausing each")
	}
	if _, _, err := Set(ctx, p, All, false, "you", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `insert into settings (key, value) values ('kill_switch', 'true') on conflict (key) do update set value = 'true'`); err != nil {
		t.Fatal(err)
	}
	if !Halted(ctx, p) {
		t.Fatal("the kill switch halts every loop")
	}
	if _, err := p.Exec(ctx, `update settings set value = 'false' where key = 'kill_switch'`); err != nil {
		t.Fatal(err)
	}

	// Find new is the knob: pausing it writes feeds_enabled false with the audit row
	if _, changed, err := Set(ctx, p, "find", true, "you", ""); err != nil || !changed {
		t.Fatalf("find: %v %v", changed, err)
	}
	var raw string
	if err := p.QueryRow(ctx, `select value::text from settings where key = 'feeds_enabled'`).Scan(&raw); err != nil || raw != "false" {
		t.Fatalf("feeds_enabled %q %v", raw, err)
	}
	ps, _ = Read(ctx, p)
	if !ps["find"].Paused || ps["find"].By != "you" || ps["find"].At == nil {
		t.Fatalf("find read %+v", ps["find"])
	}
	if _, _, err := Set(ctx, p, "find", false, "you", ""); err != nil || IsPaused(ctx, p, "find") {
		t.Fatalf("resume find: %v", err)
	}
	if _, _, err := Set(ctx, p, "nope", true, "you", ""); err == nil {
		t.Fatal("an unknown stage must be refused")
	}
}

// What waits behind a paused section is counted from the queue.
func TestBehindCountsQueuedKinds(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `update jobs set status = 'cancelled' where status = 'queued'`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `insert into jobs (kind, subject) values ('research', '{}'), ('synthesis', '{}'), ('scout', '{}')`); err != nil {
		t.Fatal(err)
	}
	n, words := Behind(ctx, p, "research")
	if n != 2 || words != "2 deep research jobs queued" {
		t.Fatalf("research behind %d %q", n, words)
	}
	if n, _ := Behind(ctx, p, "find"); n != -1 {
		t.Fatalf("find behind %d", n)
	}
	if n, words := Behind(ctx, p, All); n != 3 || words != "3 jobs queued" {
		t.Fatalf("all behind %d %q", n, words)
	}
}
