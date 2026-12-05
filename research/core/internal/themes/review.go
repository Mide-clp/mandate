package themes

// The daily theme review (operator, 20 Oct 2026: "do you think we can have
// Mandate refresh daily for our theme if anything needs updating").
//
// Once a day at schedule_theme_review (21:45 UTC by default, after the
// thesis checks at 21:30) and only while themes_review_enabled is on and
// the Themes stage is running, the core reads every theme that is not
// dismissed and works out in code, with no AI, what changed (Changes):
//
//   - the leader changed, or 3 or more members joined or left in 7 days;
//   - breadth moved 20 points or more in 7 days;
//   - the basket's 30 day strength against BTC or SPY moved 15 points or
//     more in 7 days;
//   - the category's share of the crypto market moved 25% or more;
//   - the members' volume crossed 0.8 or 1.5 times its month;
//   - a condition is at risk or broken while the status stays where it is;
//   - a condition is faulty or loose (no fair test);
//   - coins above the member floor sit in the category but not the theme;
//   - the thesis is older than 30 days, or past half its horizon;
//   - news ran 2 times or more, or 0.7 times or less, its usual rate.
//
// Each theme gets a stage word (StageOf): emerging, building, leading,
// fading or ended. The status in the database is not touched. The results
// are kept in theme_reviews and theme_review_items, and one worth knowing
// notification (kind theme_review) says what changed across them.
//
// Then it escalates (review_pass.go): a cheap note (job kind theme_note,
// the classify tier, paid from the Themes budget) for the themes that
// changed the most, at most themes_review_ai_cap a day; and at most one
// thesis rebuild a day, when a theme turned Fading, its leader changed or
// a condition is no fair test. The rebuild is an ordinary thesis_build
// that lands as a proposed version for the operator to accept or reject;
// it never replaces the thesis on its own.

import (
	"fmt"
	"math"
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/figures"
)

// The stage words. The database status is unchanged; the stage is the
// review's reading of where the theme is in its life.
const (
	StageEmerging = "emerging"
	StageBuilding = "building"
	StageLeading  = "leading"
	StageFading   = "fading"
	StageEnded    = "ended"
)

// StageWordOf is a stage as the console names it.
func StageWordOf(stage string) string {
	switch stage {
	case StageEmerging:
		return "Emerging"
	case StageBuilding:
		return "Building"
	case StageLeading:
		return "Leading"
	case StageFading:
		return "Fading"
	case StageEnded:
		return "Ended"
	}
	return ""
}

// The review's thresholds (the operator's approved defaults, 20 Oct 2026).
const (
	ReviewMembersMoved  = 3    // members joined or left in 7 days
	ReviewBreadthPoints = 20.0 // breadth points in 7 days
	ReviewStrengthPts   = 15.0 // basket 30 day strength points in 7 days
	ReviewSharePct      = 25.0 // category share change, percent
	ReviewVolLow        = 0.8  // the volume ratio's lines
	ReviewVolHigh       = 1.5
	ReviewThesisDays    = 30
	ReviewNewsHigh      = 2.0
	ReviewNewsLow       = 0.7
	ReviewFadeDays      = 5 // rolling over: the 30 day strength fell on 4 of the last 5 days and is lower than 5 days ago
	ReviewMaterial      = 3 // a note is worth it from this much change (the weights summed)
)

// MemberRef is a coin or stock by id and symbol, with its market cap.
type MemberRef struct {
	ID        string   `json:"id"`
	Symbol    string   `json:"symbol"`
	MarketCap *float64 `json:"market_cap,omitempty"`
}

// CondRef is one condition as the review saw it.
type CondRef struct {
	ID       string `json:"predicate_id"`
	Claim    string `json:"claim"`
	Severity string `json:"severity"`
	State    string `json:"state"`
	Last     string `json:"last_value,omitempty"`
	Faulty   string `json:"faulty,omitempty"`
	Loose    string `json:"loose,omitempty"`
}

// ThemeFacts is everything the review reads about one theme, in code. It
// is stored on the review item and is all the note's AI call sees.
type ThemeFacts struct {
	ThemeID   string `json:"theme_id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Market    string `json:"market"`
	Benchmark string `json:"benchmark"`
	Status    string `json:"status"`
	Day       string `json:"day"` // the newest day the numbers are read on
	Members   int    `json:"members"`

	LeaderID       string      `json:"leader_id,omitempty"`
	Leader         string      `json:"leader,omitempty"`
	PrevLeaderID   string      `json:"prev_leader_id,omitempty"`
	PrevLeader     string      `json:"prev_leader,omitempty"`
	Joined         []MemberRef `json:"joined"`
	Left           []MemberRef `json:"left"`
	PrevStage      string      `json:"prev_stage,omitempty"`
	Basket30       *float64    `json:"basket_30d"`
	Basket30Ago    *float64    `json:"basket_30d_7d_ago"`
	Basket7        *float64    `json:"basket_7d"`
	Breadth        *float64    `json:"breadth_30d"`
	BreadthAgo     *float64    `json:"breadth_30d_7d_ago"`
	VolRatio       *float64    `json:"volume_ratio"`
	VolRatioPrev   *float64    `json:"volume_ratio_day_before"`
	ShareChange    *float64    `json:"share_change"`
	ShareDays      int         `json:"share_days,omitempty"`
	FallDays       int         `json:"fall_days"` // of the last 5, the days the 30 day strength fell
	RollingOver    bool        `json:"rolling_over"`
	Conditions     []CondRef   `json:"conditions"`
	ThesisID       string      `json:"thesis_id,omitempty"`
	ThesisAge      *int        `json:"thesis_age_days"`
	HorizonMonths  int         `json:"horizon_months,omitempty"`
	PastHalf       bool        `json:"past_half_horizon"`
	HorizonEnds    string      `json:"horizon_ends,omitempty"`
	ProposedWaits  bool        `json:"proposed_waits"`
	Missing        []MemberRef `json:"missing"`
	MissingCount   int         `json:"missing_count"`
	NewsRatio      *float64    `json:"news_ratio_7v28"`
	NewsReadAt     string      `json:"news_read,omitempty"`
	StatusUnchange bool        `json:"status_unchanged"` // the status did not move today
}

// Change is one thing the review found, in a sentence, with a weight (3 a
// turn in the theme, 2 a large move, 1 worth knowing).
type Change struct {
	Rule   string `json:"rule"`
	Line   string `json:"line"`
	Weight int    `json:"weight"`
}

func f1(p *float64) float64 {
	if p == nil {
		return math.NaN()
	}
	return *p
}

func signedPct(x float64) string { return pct(x) }

// xWord is a multiple as the figures say it: 0.75x, 1.6x.
func xWord(v float64) string { return figures.Value(v, "ratio") }

func symOr(r MemberRef) string {
	if r.Symbol != "" {
		return sym(r.Symbol)
	}
	if t := TickerOf(r.ID); t != "" {
		return t
	}
	return r.ID
}

func refList(rs []MemberRef, n int) string {
	var out []string
	for i, r := range rs {
		if i == n {
			out = append(out, "and more")
			break
		}
		out = append(out, symOr(r))
	}
	return strings.Join(out, ", ")
}

// StageOf is a theme's stage word from its status and its numbers:
// emerging while a candidate or proposal, ended once invalidated, expired,
// closed or dismissed, fading while weakening or rolling over for 5 days,
// leading with the basket ahead of its benchmark and more than half the
// members up, else building.
func StageOf(f ThemeFacts) string {
	switch f.Status {
	case "candidate", "proposed":
		return StageEmerging
	case "invalidated", "expired", "dismissed":
		return StageEnded
	case "weakening":
		return StageFading
	}
	if f.RollingOver {
		return StageFading
	}
	if f.Basket30 != nil && *f.Basket30 > 0 && f.Breadth != nil && *f.Breadth > 50 {
		return StageLeading
	}
	return StageBuilding
}

// RollingOver reads the last readings of the basket's 30 day strength
// (oldest first): it fell on at least 4 of the last 5 days and ends lower
// than 5 days ago. It returns how many of the 5 fell.
func RollingOver(b30 []float64) (bool, int) {
	if len(b30) < ReviewFadeDays+1 {
		return false, 0
	}
	w := b30[len(b30)-ReviewFadeDays-1:]
	fell := 0
	for i := 1; i < len(w); i++ {
		if w[i] < w[i-1] {
			fell++
		}
	}
	return fell >= ReviewFadeDays-1 && w[len(w)-1] < w[0], fell
}

// Changes are what changed for a theme, most important first, computed in
// code from its facts and its stage today.
func Changes(f ThemeFacts, stage string) []Change {
	var out []Change
	add := func(rule, line string, w int) { out = append(out, Change{rule, line, w}) }
	b := f.Benchmark
	if b == "" {
		b = BenchLabel(f.Market)
	}
	if f.PrevStage != "" && f.PrevStage != stage {
		add("stage", fmt.Sprintf("Stage moved from %s to %s.", StageWordOf(f.PrevStage), StageWordOf(stage)), 3)
	}
	if f.PrevLeaderID != "" && f.LeaderID != f.PrevLeaderID {
		switch {
		case f.LeaderID == "":
			add("leader", fmt.Sprintf("%s no longer leads, and no member took its place.", firstNonEmpty(sym(f.PrevLeader), f.PrevLeaderID)), 3)
		default:
			add("leader", fmt.Sprintf("%s took the lead from %s.", firstNonEmpty(sym(f.Leader), f.LeaderID), firstNonEmpty(sym(f.PrevLeader), f.PrevLeaderID)), 3)
		}
	}
	if n := len(f.Joined) + len(f.Left); n >= ReviewMembersMoved {
		var parts []string
		if len(f.Joined) > 0 {
			parts = append(parts, fmt.Sprintf("%s joined (%s)", plural(len(f.Joined), "member", "members"), refList(f.Joined, 4)))
		}
		if len(f.Left) > 0 {
			parts = append(parts, fmt.Sprintf("%s left (%s)", plural(len(f.Left), "member", "members"), refList(f.Left, 4)))
		}
		add("members", upperFirst(strings.Join(parts, " and "))+" in 7 days.", 2)
	}
	if now, ago := f1(f.Breadth), f1(f.BreadthAgo); !math.IsNaN(now) && !math.IsNaN(ago) && math.Abs(now-ago) >= ReviewBreadthPoints {
		verb := "widened"
		if now < ago {
			verb = "narrowed"
		}
		add("breadth", fmt.Sprintf("Breadth %s from %s%% to %s%% of members up in 7 days.", verb, trim(ago, 0), trim(now, 0)), 2)
	}
	if now, ago := f1(f.Basket30), f1(f.Basket30Ago); !math.IsNaN(now) && !math.IsNaN(ago) && math.Abs(now-ago) >= ReviewStrengthPts {
		verb := "strengthened"
		if now < ago {
			verb = "weakened"
		}
		add("strength", fmt.Sprintf("The basket %s against %s: %s over 30 days, from %s a week ago.", verb, b, signedPct(now), signedPct(ago)), 2)
	}
	if s := f1(f.ShareChange); !math.IsNaN(s) && math.Abs(s) >= ReviewSharePct {
		verb := "rose"
		if s < 0 {
			verb = "fell"
		}
		add("share", fmt.Sprintf("The category's share of the crypto market %s %s%% over %s.", verb, trim(math.Abs(s), 0), plural(f.ShareDays, "day", "days")), 2)
	}
	if now, prev := f1(f.VolRatio), f1(f.VolRatioPrev); !math.IsNaN(now) && !math.IsNaN(prev) {
		switch {
		case prev >= ReviewVolLow && now < ReviewVolLow:
			add("volume", fmt.Sprintf("Volume fell below %sx its month (%s): attention is leaving.", trim(ReviewVolLow, 1), xWord(now)), 2)
		case prev < ReviewVolLow && now >= ReviewVolLow:
			add("volume", fmt.Sprintf("Volume recovered above %sx its month (%s).", trim(ReviewVolLow, 1), xWord(now)), 1)
		case prev < ReviewVolHigh && now >= ReviewVolHigh:
			add("volume", fmt.Sprintf("Volume rose past %sx its month (%s): attention is arriving.", trim(ReviewVolHigh, 1), xWord(now)), 2)
		case prev >= ReviewVolHigh && now < ReviewVolHigh:
			add("volume", fmt.Sprintf("Volume eased back under %sx its month (%s).", trim(ReviewVolHigh, 1), xWord(now)), 1)
		}
	}
	for _, c := range f.Conditions {
		claim := strings.TrimSuffix(strings.TrimSpace(c.Claim), ".")
		if (c.State == "tripping" || c.State == "breached") && f.StatusUnchange && (f.Status == "active" || f.Status == "weakening") {
			w, verb := 2, "is at risk"
			if c.State == "breached" {
				w, verb = 3, "is broken"
			}
			line := fmt.Sprintf("\"%s\" %s", claim, verb)
			if c.Last != "" {
				line += " (last read " + c.Last + ")"
			}
			add("condition", line+fmt.Sprintf(", and the theme stays %s.", strings.ToLower(StatusWord(f.Status))), w)
		}
	}
	for _, c := range f.Conditions {
		claim := strings.TrimSuffix(strings.TrimSpace(c.Claim), ".")
		switch {
		case c.Loose != "":
			add("unfair", fmt.Sprintf("\"%s\" can hardly fail: %s.", claim, lowerFirst(looseWhy(c.Loose))), 2)
		case c.Faulty != "":
			add("unfair", fmt.Sprintf("\"%s\" is a faulty condition: %s.", claim, lowerFirst(strings.TrimSuffix(c.Faulty, "."))), 2)
		}
	}
	if f.MissingCount > 0 {
		unit := "coin"
		if f.Market == "stocks" {
			unit = "stock"
		}
		add("missing", fmt.Sprintf("%s above %s in the category %s not in the theme: %s.", plural(f.MissingCount, unit, unit+"s"), usd(MinMemberMcap),
			map[bool]string{true: "is", false: "are"}[f.MissingCount == 1], refList(f.Missing, 3)), 1)
	}
	switch {
	case f.ThesisAge != nil && *f.ThesisAge > ReviewThesisDays:
		add("thesis_age", fmt.Sprintf("The thesis is %d days old.", *f.ThesisAge), 1)
	case f.PastHalf:
		add("thesis_age", fmt.Sprintf("The thesis is past half its %d month horizon (it ends %s).", f.HorizonMonths, f.HorizonEnds), 1)
	}
	if r := f1(f.NewsRatio); !math.IsNaN(r) {
		switch {
		case r >= ReviewNewsHigh:
			add("news", fmt.Sprintf("News ran %sx its usual rate this week.", trim(r, 1)), 1)
		case r <= ReviewNewsLow:
			add("news", fmt.Sprintf("News ran at %sx its usual rate this week: it has gone quiet.", trim(r, 1)), 1)
		}
	}
	return out
}

// Weight is the change's total weight.
func Weight(cs []Change) int {
	n := 0
	for _, c := range cs {
		n += c.Weight
	}
	return n
}

// ChangeLine is the theme card's "What changed today" sentence.
func ChangeLine(cs []Change) string {
	if len(cs) == 0 {
		return "Nothing material changed today."
	}
	best := []Change{}
	for _, c := range cs {
		if len(best) < 2 {
			best = append(best, c)
		}
	}
	var parts []string
	for _, c := range best {
		parts = append(parts, strings.TrimSuffix(c.Line, "."))
	}
	line := strings.Join(parts, "; ") + "."
	if len(cs) > 2 {
		more := "changes"
		if len(cs)-2 == 1 {
			more = "change"
		}
		line = strings.TrimSuffix(line, ".") + fmt.Sprintf("; and %d more %s.", len(cs)-2, more)
	}
	return line
}

// RebuildReason is why the review asks for a fresh thesis, or "": the
// theme turned Fading, its leader changed, or a condition is no fair test.
func RebuildReason(f ThemeFacts, stage string) (rule, why string) {
	if f.Status != "active" && f.Status != "weakening" {
		return "", ""
	}
	if f.ThesisID == "" || f.ProposedWaits {
		return "", ""
	}
	if stage == StageFading && f.PrevStage != "" && f.PrevStage != StageFading {
		return "fading", fmt.Sprintf("the theme turned Fading (from %s)", StageWordOf(f.PrevStage))
	}
	if f.PrevLeaderID != "" && f.LeaderID != f.PrevLeaderID && f.LeaderID != "" {
		return "leader", fmt.Sprintf("%s took the lead from %s", firstNonEmpty(sym(f.Leader), f.LeaderID), firstNonEmpty(sym(f.PrevLeader), f.PrevLeaderID))
	}
	for _, c := range f.Conditions {
		claim := strings.TrimSuffix(strings.TrimSpace(c.Claim), ".")
		if c.Loose != "" {
			return "unfair", fmt.Sprintf("\"%s\" can hardly fail (%s)", claim, lowerFirst(looseWhy(c.Loose)))
		}
		if c.Faulty != "" {
			return "unfair", fmt.Sprintf("\"%s\" is a faulty condition (%s)", claim, lowerFirst(c.Faulty))
		}
	}
	return "", ""
}

// looseWhy is a loose reason without its own "so it can hardly fail" ending,
// for a sentence that already says so.
func looseWhy(reason string) string {
	r := strings.TrimSuffix(strings.TrimSpace(reason), ".")
	return strings.TrimSuffix(r, ", so it can hardly fail")
}
