// Package controls is the pause model (F26): three parts the operator can
// pause on their own (watch, investigate, propose) and the kill switch (Stop
// everything). A pause stops a part starting new work; what is already
// running finishes. Every loop and every route that starts work checks here
// first.
//
// Ported from the harness's core/internal/controls/controls.go (commit
// 6053522e, pick H32): the Stage struct, the pause_<stage> setting key
// (Setting), IsPaused (line 213) and Halted (227). Changes: three stages in
// place of nine; reads go through the small Getter interface instead of
// pgx, knobs and the research settings, so the logic is testable without a
// database; Halted is the kill switch alone, because Steward has no Pause
// everything row (Stop everything is the kill switch). Who set a switch and
// when is the store's control_event table.
package controls

import "slices"

// KillSwitch is the settings key of Stop everything (the platform's row).
const KillSwitch = "kill_switch"

// Stage keys.
const (
	Watch       = "watch"
	Investigate = "investigate"
	Propose     = "propose"
)

// Stage is one part the operator can pause.
type Stage struct {
	Key   string `json:"part"`
	Label string `json:"label"`
	Help  string `json:"help"`
	// Stops is what pausing it stops, after "Pausing it stops".
	Stops string `json:"stops"`
	// AI is true when the part spends on AI.
	AI bool `json:"ai"`
}

// Stages in order. Keys are stable.
var Stages = []Stage{
	{Key: Watch, Label: "Watch", Help: "The hourly check of every clause against the vault. Code, no AI.",
		Stops: "new checks of the policy"},
	{Key: Investigate, Label: "Investigate", Help: "The investigation team that looks into a breach and writes a memo.",
		Stops: "new investigations and questions", AI: true},
	{Key: Propose, Label: "Propose", Help: "Filing a proposal in Squads for the signers after the checks pass.",
		Stops: "new proposals being filed; a finished memo waits"},
}

// Find returns one stage.
func Find(key string) (Stage, bool) {
	i := slices.IndexFunc(Stages, func(s Stage) bool { return s.Key == key })
	if i < 0 {
		return Stage{}, false
	}
	return Stages[i], true
}

// Setting is a stage's settings key: "pause_watch".
func Setting(stage string) string { return "pause_" + stage }

// Getter reads one boolean setting; a missing row or a read failure is
// false, so a database blip never stops the app.
type Getter interface {
	Get(key string) bool
}

// IsPaused reads one stage's pause alone.
func IsPaused(g Getter, stage string) bool { return g.Get(Setting(stage)) }

// Halted is true when nothing new may start anywhere: Stop everything is on.
func Halted(g Getter) bool { return g.Get(KillSwitch) }

// Stopped is true when a loop or route for stage must not start new work.
func Stopped(g Getter, stage string) bool { return Halted(g) || IsPaused(g, stage) }

// Reason says why a stage may not start new work, or "" when it may.
func Reason(g Getter, stage string) string {
	if Halted(g) {
		return "Stop everything is on, so nothing new starts."
	}
	if IsPaused(g, stage) {
		s, ok := Find(stage)
		if !ok {
			return "This part is paused, so nothing new starts."
		}
		return s.Label + " is paused, which stops " + s.Stops + "."
	}
	return ""
}

// Map is a Getter over a map, for tests and for a settings snapshot.
type Map map[string]bool

// Get reads one key.
func (m Map) Get(key string) bool { return m[key] }
