// Package controls is the operator's pause switches (migration 0032): one
// per section of the pipeline and one for everything. A pause stops a
// section starting new work; what is already running finishes normally,
// which is the difference from the kill switch (Stop everything), whose
// running work is cancelled by default.
//
// Each pause is a settings row pause_<stage> holding {paused, by, at, note},
// with its history in settings_audit (area "pause"). Find new is the knob
// feeds_enabled ("Look for new coins" in Settings): the same switch, so its
// state and history are that knob's.
//
// The stage keys are stable: the console's per stage pages, the worker's
// claim (worker/worker/db.py STAGE_KINDS) and the events carry them.
package controls

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/settings"
	pcontrols "github.com/mide-clp/mandate/research/platform/go/controls"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// All is the key of Pause everything.
const All = "all"

// Stage is one section the operator can pause.
type Stage struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Help  string   `json:"help"`
	Kinds []string `json:"kinds"` // the job kinds the worker stops claiming
	// Stops is what pausing it stops, in a phrase after "Pausing stops".
	Stops string `json:"stops"`
	// AI is true when the section spends on AI services.
	AI bool `json:"ai"`
}

// Stages in pipeline order. Keys are stable.
var Stages = []Stage{
	{Key: "find", Label: "Find new", Help: "The data sources that list new coins, tokens and protocols. The same switch as Look for new coins in Settings.",
		Stops: "every data source checking for new ideas"},
	{Key: "screen", Label: "Safety check", Help: "The safety checks on each new idea: TVL, liquidity, holders, contract. Code, no AI.",
		Stops: "new ideas going through the safety checks"},
	{Key: "scout", Label: "Initial screen", Help: "A quick AI read of each idea that passed the safety checks.",
		Kinds: []string{"scout"}, AI: true, Stops: "new initial screens being queued and started"},
	{Key: "research", Label: "Deep research", Help: "Deep dives: the analysts, the devil's advocate and the final review. The most expensive part.",
		Kinds: []string{"research", "research_single", "synthesis"}, AI: true, Stops: "deep research jobs starting, including the ones you queue"},
	{Key: "verdict", Label: "Verdict", Help: "Scoring each finished report, which is what brings it to your action items. Code, no AI.",
		Stops: "finished reports being scored"},
	{Key: "portfolio", Label: "Portfolio jobs", Help: "Data snapshots, thesis checks, thesis building, book reviews and the daily portfolio review's notes and idea lines for what you hold and watch.",
		Kinds: []string{"fact_pack", "predicate_check", "thesis_build", "book_review", "position_note", "idea_lines"}, AI: true, Stops: "portfolio jobs starting"},
	{Key: "themes", Label: "Themes", Help: "The daily theme scan (no AI), at most a few cheap drafts a day naming a theme and its thesis, and the theme's coins sent on to the safety check. The same switch as Look for themes in Settings, off until you turn it on.",
		Kinds: []string{"theme_draft", "theme_note", "theme_upside"}, AI: true, Stops: "the theme scan, theme drafts, the daily review's theme notes and upside picks, and coins from themes"},
	{Key: "lead", Label: "Lead", Help: "The lead agent's one daily AI call that turns Mandate's own state into proposals you accept or deny. The same switch as Let the lead propose actions, off until you turn it on from the Lead page. What it proposes is paid from the other stages' budgets, and only after you accept.",
		Kinds: []string{"lead_plan"}, AI: true, Stops: "the lead's daily reading and its new proposals; accepted steps already running finish"},
	{Key: "asks", Label: "Asks", Help: "The questions you ask on an asset's page: one AI call each, with at most two web searches when you ask for fresh research. The same switch as Answer my questions about an asset in Settings, off until you turn it on. Nothing runs before you press Ask.",
		Kinds: []string{"asset_ask"}, AI: true, Stops: "answers to the questions you asked; one already being answered finishes"},
}

// knobStages are the stages whose switch is a knob rather than a pause row:
// paused is the knob off. Find new is feeds_enabled; Themes is
// themes_enabled, off by default.
var knobStages = map[string]string{"find": "feeds_enabled", "themes": "themes_enabled", "lead": "lead_enabled", "asks": "asks_enabled"}

// KnobOf is the knob that is a stage's switch, or "".
func KnobOf(stage string) string { return knobStages[stage] }

// Everything is Pause everything as a Stage, for the same views.
var Everything = Stage{Key: All, Label: "Everything", Help: "Every section at once: nothing new starts anywhere, and running sessions finish normally.",
	Stops: "every loop and every job from starting"}

// Find returns a stage by key, Pause everything included.
func Find(key string) (Stage, bool) {
	if key == All {
		return Everything, true
	}
	for _, s := range Stages {
		if s.Key == key {
			return s, true
		}
	}
	return Stage{}, false
}

// Keys lists every stage key, Pause everything first.
func Keys() []string {
	out := []string{All}
	for _, s := range Stages {
		out = append(out, s.Key)
	}
	return out
}

// Pause is one switch's state.
type Pause struct {
	Paused bool `json:"paused"`
	// Default: a knob stage whose knob was never set (it reads its default;
	// Themes is then off, not paused by anyone).
	Default bool       `json:"default,omitempty"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at,omitempty"`
	Note    string     `json:"note,omitempty"`
}

// Querier is the part of a pool or transaction the readers need.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Setting is the settings key of a stage's pause.
func Setting(stage string) string { return "pause_" + stage }

// Read returns every switch, Pause everything included. A missing row
// reads as running. Find new reads feeds_enabled and its newest change.
func Read(ctx context.Context, q Querier) (map[string]Pause, error) {
	out := map[string]Pause{}
	for _, k := range Keys() {
		out[k] = Pause{}
	}
	rows, err := q.Query(ctx, `select key, value, updated_at from settings where key like 'pause\_%'`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var key string
		var raw []byte
		var updated time.Time
		if err := rows.Scan(&key, &raw, &updated); err != nil {
			rows.Close()
			return out, err
		}
		stage := strings.TrimPrefix(key, "pause_")
		if KnobOf(stage) != "" {
			continue // Find new is feeds_enabled, Themes themes_enabled
		}
		if _, ok := Find(stage); !ok {
			continue
		}
		var p Pause
		if json.Unmarshal(raw, &p) != nil {
			continue
		}
		if p.At == nil {
			u := updated.UTC()
			p.At = &u
		}
		out[stage] = p
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for stage := range knobStages {
		out[stage] = readKnobStage(ctx, q, stage)
	}
	return out, nil
}

// readKnobStage is a stage whose switch is a knob (Find new, Themes): paused
// when the knob is off, with who and when from its newest settings_audit row
// (or the row's own time).
func readKnobStage(ctx context.Context, q Querier, stage string) Pause {
	key := KnobOf(stage)
	p := Pause{Paused: !knobs.Bool(ctx, q, key)}
	var set bool
	_ = q.QueryRow(ctx, `select exists (select 1 from settings where key = $1)`, key).Scan(&set)
	if !set {
		// the knob's default: never switched, so no who or when
		p.Default = true
		return p
	}
	var actor, reason string
	var at time.Time
	err := q.QueryRow(ctx, `select actor, coalesce(reason, ''), created_at from settings_audit
		where area = 'knob' and key = $1 order by id desc limit 1`, key).Scan(&actor, &reason, &at)
	if err == nil {
		at = at.UTC()
		p.At, p.By = &at, Who(actor)
		if !strings.HasPrefix(reason, "Controls:") && reason != "" {
			p.Note = reason
		}
		return p
	}
	if err := q.QueryRow(ctx, `select updated_at from settings where key = $1`, key).Scan(&at); err == nil {
		at = at.UTC()
		p.At, p.By = &at, "mandate"
	}
	return p
}

// Who names an actor the way the console prints it: the console and the
// operator are "you"; anything else (Mandate, a migration) as it is.
func Who(actor string) string {
	switch strings.ToLower(actor) {
	case "", "console", "you", "operator":
		return "you"
	}
	return actor
}

// IsPaused reads one stage alone (not Pause everything): a missing row or a
// read error is running, so a database blip never stops the pipeline.
func IsPaused(ctx context.Context, q Querier, stage string) bool {
	if k := KnobOf(stage); k != "" {
		return !knobs.Bool(ctx, q, k)
	}
	var on bool
	if err := q.QueryRow(ctx, `select coalesce((select (value->>'paused')::boolean from settings where key = $1), false)`,
		Setting(stage)).Scan(&on); err != nil {
		return false
	}
	return on
}

// Halted is true when nothing new may start anywhere: the kill switch is on
// or everything is paused.
func Halted(ctx context.Context, q Querier) bool {
	var on bool
	if err := q.QueryRow(ctx, `select `+pcontrols.KillSwitchSQL+`
		or coalesce((select (value->>'paused')::boolean from settings where key = 'pause_all'), false)`).Scan(&on); err != nil {
		return false
	}
	return on
}

// Stopped is true when a loop for stage must not start new work: the kill
// switch, Pause everything, or the stage's own pause.
func Stopped(ctx context.Context, q Querier, stage string) bool {
	return Halted(ctx, q) || IsPaused(ctx, q, stage)
}

// PausedKinds lists the job kinds the worker must not claim now (every
// paused stage's kinds), and whether everything is paused.
func PausedKinds(ctx context.Context, q Querier) (kinds []string, all bool, err error) {
	ps, err := Read(ctx, q)
	if err != nil {
		return nil, false, err
	}
	for _, s := range Stages {
		if ps[s.Key].Paused {
			kinds = append(kinds, s.Kinds...)
		}
	}
	return kinds, ps[All].Paused, nil
}

// KindStage is the stage whose pause holds a job kind, if any.
func KindStage(kind string) (Stage, bool) {
	for _, s := range Stages {
		for _, k := range s.Kinds {
			if k == kind {
				return s, true
			}
		}
	}
	return Stage{}, false
}

// ErrUnknown is a stage key that is not one of Keys.
var ErrUnknown = errors.New("unknown stage")

// Set pauses or resumes a stage and records who. changed is false when it
// already was in that state (nothing written). note is optional.
func Set(ctx context.Context, pool *pgxpool.Pool, stage string, paused bool, by, note string) (Pause, bool, error) {
	if _, ok := Find(stage); !ok {
		return Pause{}, false, fmt.Errorf("%w %q; the stages are %s", ErrUnknown, stage, strings.Join(Keys(), ", "))
	}
	if by == "" {
		by = "you"
	}
	now := time.Now().UTC()
	if k := KnobOf(stage); k != "" {
		if IsPaused(ctx, pool, stage) == paused {
			return readKnobStage(ctx, pool, stage), false, nil
		}
		st, _ := Find(stage)
		verb := "Controls: resumed " + st.Label
		if paused {
			verb = "Controls: paused " + st.Label
		}
		if _, _, err := settings.PutKnob(ctx, pool, k, json.RawMessage(fmt.Sprint(!paused)), settings.Change{Actor: by, Reason: verb}); err != nil {
			return Pause{}, false, err
		}
		return readKnobStage(ctx, pool, stage), true, nil
	}
	p := Pause{Paused: paused, By: by, At: &now, Note: note}
	changed := false
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var oldRaw []byte
		err := tx.QueryRow(ctx, `select value from settings where key = $1 for update`, Setting(stage)).Scan(&oldRaw)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var old Pause
		if len(oldRaw) > 0 {
			_ = json.Unmarshal(oldRaw, &old)
		}
		if old.Paused == paused {
			p = old
			return nil
		}
		b, _ := json.Marshal(p)
		if _, err := tx.Exec(ctx, `insert into settings (key, value) values ($1, $2)
			on conflict (key) do update set value = excluded.value, updated_at = now()`, Setting(stage), b); err != nil {
			return err
		}
		var oldV any
		if len(oldRaw) > 0 {
			oldV = json.RawMessage(oldRaw)
		}
		changed = true
		return settings.AuditPause(ctx, tx, Setting(stage), oldV, json.RawMessage(b), settings.Change{Actor: by, Reason: note})
	})
	return p, changed, err
}

// Behind is what waits behind a stage while it is paused: a count and the
// sentence that names it. n is -1 when nothing queues behind it (Find new:
// the feeds simply do not check).
func Behind(ctx context.Context, q Querier, stage string) (int, string) {
	count := func(sql string, args ...any) int {
		var n int
		if err := q.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			return 0
		}
		return n
	}
	jobs := func(kinds []string) int {
		return count(`select count(*) from jobs where status = 'queued' and kind = any($1)`, kinds)
	}
	switch stage {
	case All:
		n := count(`select count(*) from jobs where status = 'queued'`)
		return n, upperFirst(plural(n, "job", "jobs") + " queued")
	case "find":
		return -1, "Nothing queues behind it: the data sources simply stop checking."
	case "screen":
		n := count(`select count(*) from candidates where status = 'new'`)
		return n, upperFirst(plural(n, "new find", "new finds") + " waiting for the safety check")
	case "scout":
		n := count(`select (select count(*) from candidates c where c.status = 'gated' and c.scout is null
			and not exists (select 1 from jobs j where j.kind = 'scout' and j.status = 'queued' and j.subject->>'candidate_id' = c.id::text))
			+ (select count(*) from jobs where status = 'queued' and kind = 'scout')`)
		return n, upperFirst(plural(n, "find", "finds") + " waiting to be scouted")
	case "verdict":
		n := count(`select count(*) from reports where score_total is null`)
		return n, upperFirst(plural(n, "report", "reports") + " waiting for a verdict")
	case "themes":
		n := count(`select count(*) from themes where status = 'candidate'`)
		return n, upperFirst(plural(n, "detected theme", "detected themes") + " waiting to be drafted")
	case "lead":
		n := count(`select count(*) from lead_chains where status = 'pending'`)
		return n, upperFirst(plural(n, "chain", "chains") + " of proposals waiting for you")
	case "asks":
		n := count(`select count(*) from jobs where status = 'queued' and kind = 'asset_ask'`)
		return n, upperFirst(plural(n, "question", "questions") + " waiting to be answered")
	}
	if s, ok := Find(stage); ok && len(s.Kinds) > 0 {
		n := jobs(s.Kinds)
		word := strings.TrimSuffix(strings.ToLower(s.Label), " jobs")
		return n, upperFirst(plural(n, word+" job", word+" jobs") + " queued")
	}
	return 0, ""
}

func plural(n int, one, many string) string {
	if n == 0 {
		return "no " + many
	}
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
